package rules

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
)

type object = map[string]any

// Template starts with a disabled policy for the default branch.
func Template(s Scope) json.RawMessage {
	match := func(pattern string) object {
		return object{"include": []string{pattern}, "exclude": []string{}}
	}
	conditions := object{"ref_name": match("~DEFAULT_BRANCH")}
	if s.Kind == "org" || s.Kind == "enterprise" {
		conditions["repository_name"] = match("~ALL")
	}
	if s.Kind == "enterprise" {
		conditions["organization_name"] = match("~ALL")
	}
	data, _ := json.MarshalIndent(object{
		"name":        "Protect default branch",
		"target":      "branch",
		"enforcement": "disabled",
		"conditions":  conditions,
		"rules":       []object{{"type": "deletion"}, {"type": "non_fast_forward"}},
	}, "", "  ")
	return data
}

func decode(data json.RawMessage) (object, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber() // Actor and repository IDs must survive the round trip exactly.
	var policy object
	if err := dec.Decode(&policy); err != nil {
		if syntax, ok := err.(*json.SyntaxError); ok {
			line := 1 + bytes.Count(data[:syntax.Offset], []byte("\n"))
			return nil, fmt.Errorf("invalid JSON at line %d: %w", line, err)
		}
		return nil, fmt.Errorf("expected a ruleset JSON object: %w", err)
	}
	if policy == nil || dec.Decode(new(any)) != io.EOF {
		return nil, errors.New("expected exactly one ruleset JSON object")
	}
	return policy, nil
}

var writeFields = []string{"name", "target", "enforcement", "bypass_actors", "conditions", "rules"}

// Writable removes response-only metadata. GitHub can hide bypass actors from
// readers. Never synthesize an empty list, which would clear existing bypasses.
func Writable(full json.RawMessage) (json.RawMessage, error) {
	policy, err := decode(full)
	if err != nil {
		return nil, err
	}
	for key, value := range policy {
		if value == nil || !slices.Contains(writeFields, key) {
			delete(policy, key)
		}
	}
	rules, _ := policy["rules"].([]any)
	for _, value := range rules {
		rule, _ := value.(object)
		for key, field := range rule {
			if field == nil || (key != "type" && key != "parameters") {
				delete(rule, key)
			}
		}
	}
	return json.MarshalIndent(policy, "", "  ")
}

// Validate checks the editable envelope, leaving plan-specific rules and
// evolving rule parameters for GitHub to validate.
func Validate(data json.RawMessage, s Scope) (json.RawMessage, error) {
	return ValidateUpdate(nil, data, s)
}

// ValidateUpdate checks a draft against the writable policy originally fetched
// from GitHub. A nil original denotes a new policy.
func ValidateUpdate(original, data json.RawMessage, s Scope) (json.RawMessage, error) {
	policy, err := decode(data)
	if err != nil {
		return nil, err
	}
	for key := range policy {
		if !slices.Contains(writeFields, key) {
			return nil, fmt.Errorf("unknown or read-only field %q", key)
		}
	}
	name, _ := policy["name"].(string)
	if strings.TrimSpace(name) == "" {
		return nil, errors.New("enter a non-empty ruleset name")
	}
	switch policy["enforcement"] {
	case "disabled", "active", "evaluate":
	default:
		return nil, errors.New("enforcement must be disabled, active or evaluate")
	}
	if target, present := policy["target"]; present {
		switch target {
		case "branch", "tag", "push":
		case "repository":
			if s.Kind == "repo" {
				return nil, errors.New("repository policies require organization or enterprise scope")
			}
			if s.Kind == "enterprise" && policy["enforcement"] == "evaluate" {
				return nil, errors.New("enterprise repository policies cannot use evaluate")
			}
		default:
			return nil, errors.New("target must be branch, tag, push or repository")
		}
	}
	if conditions, present := policy["conditions"]; present {
		if _, ok := conditions.(object); !ok {
			return nil, errors.New("conditions must be an object")
		}
	}
	if err := validateObjects(policy, "rules", "type"); err != nil {
		return nil, err
	}
	if err := validateObjects(policy, "bypass_actors", "actor_type"); err != nil {
		return nil, err
	}
	// GitHub leaves bypasses unchanged when the field is omitted. Only
	// require the field if the user could see it in the original policy.
	if _, present := policy["bypass_actors"]; !present && original != nil {
		before, err := decode(original)
		if err != nil {
			return nil, fmt.Errorf("read original ruleset: %w", err)
		}
		if _, visible := before["bypass_actors"]; visible {
			return nil, errors.New("keep bypass_actors or set it to [] to clear all bypasses")
		}
	}
	return json.MarshalIndent(policy, "", "  ")
}

func validateObjects(policy object, field, kind string) error {
	value, present := policy[field]
	if !present {
		return nil
	}
	entries, ok := value.([]any)
	if !ok {
		return fmt.Errorf("%s must be an array", field)
	}
	for i, entry := range entries {
		item, _ := entry.(object)
		name, _ := item[kind].(string)
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("%s[%d] needs a non-empty %s", field, i, kind)
		}
		if params, present := item["parameters"]; present {
			if _, ok := params.(object); !ok {
				return fmt.Errorf("%s[%d].parameters must be an object", field, i)
			}
		}
	}
	return nil
}

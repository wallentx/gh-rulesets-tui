package rules

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
)

// Targets describes which repositories a policy selects. Ref conditions
// affect which branches or tags are covered inside each selected repository.
type Targets struct {
	organization, repository selector
}

type selector struct {
	names struct {
		Include   []string `json:"include"`
		Exclude   []string `json:"exclude"`
		Protected bool     `json:"protected"`
	}
	ids        []int64
	properties PropertyFilters
}

func ParseTargets(payload json.RawMessage) (Targets, error) {
	var policy struct {
		Conditions map[string]json.RawMessage `json:"conditions"`
	}
	var t Targets
	if err := json.Unmarshal(payload, &policy); err != nil {
		return t, fmt.Errorf("read ruleset conditions: %w", err)
	}
	var foundRepo, foundOrg bool
	for key, raw := range policy.Conditions {
		if key == "ref_name" {
			continue
		}
		level, kind, _ := strings.Cut(key, "_")
		var target *selector
		switch level {
		case "repository":
			if foundRepo {
				return t, errors.New("conflicting repository selectors")
			}
			target, foundRepo = &t.repository, true
		case "organization":
			if foundOrg {
				return t, errors.New("conflicting organization selectors")
			}
			target, foundOrg = &t.organization, true
		default:
			return t, fmt.Errorf("unsupported targeting condition %q", key)
		}
		if err := target.parse(raw, level, kind); err != nil {
			return t, fmt.Errorf("%s: %w", key, err)
		}
	}
	if !foundRepo {
		return t, errors.New("ruleset has no repository selector")
	}
	return t, nil
}

func (s *selector) parse(raw json.RawMessage, level, kind string) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	switch kind {
	case "name":
		if err := dec.Decode(&s.names); err != nil {
			return err
		}
		if len(s.names.Include) == 0 {
			return errors.New("missing include patterns")
		}
		for _, patterns := range [][]string{s.names.Include, s.names.Exclude} {
			for i, pattern := range patterns {
				normalized, err := namePattern(pattern)
				if err != nil {
					return fmt.Errorf("unsupported name pattern %q: %w", pattern, err)
				}
				patterns[i] = normalized
			}
		}
	case "id":
		var ids map[string][]int64
		if err := dec.Decode(&ids); err != nil {
			return err
		}
		s.ids = ids[level+"_ids"]
		if len(ids) != 1 || len(s.ids) == 0 || slices.ContainsFunc(s.ids, func(id int64) bool { return id <= 0 }) {
			return errors.New("expected positive IDs")
		}
	case "property":
		if err := dec.Decode(&s.properties); err != nil {
			return err
		}
		if s.properties.Include == nil && s.properties.Exclude == nil {
			return errors.New("missing property filters")
		}
		for _, group := range [][]PropertyFilter{s.properties.Include, s.properties.Exclude} {
			for i := range group {
				p := &group[i]
				if strings.TrimSpace(p.Name) == "" || len(p.Values) == 0 {
					return errors.New("expected a property name and values")
				}
				if p.Source == "" {
					p.Source = "custom"
				}
				if p.Source != "custom" && (level != "repository" || p.Source != "system") {
					return fmt.Errorf("unsupported property source %q", p.Source)
				}
			}
		}
	default:
		return errors.New("unsupported selector")
	}
	return nil
}

// GitHub uses Ruby fnmatch with FNM_PATHNAME. Names are a single path
// component, so a leading **/ can only match zero directories.
func namePattern(pattern string) (string, error) {
	if pattern == "~ALL" {
		return pattern, nil
	}
	for strings.HasPrefix(pattern, "**/") {
		pattern = pattern[3:]
	}
	if pattern == "" || strings.HasPrefix(pattern, "~") {
		return "", path.ErrBadPattern
	}
	// path.Match uses ^ for class negation. Translate ! only at the start
	// of an unescaped class, preserving literal brackets and exclamations.
	p := []byte(strings.ToLower(pattern))
	inClass := false
	for i := 0; i < len(p); i++ {
		switch p[i] {
		case '\\':
			i++
		case '[':
			if !inClass && i+1 < len(p) && p[i+1] == '!' {
				p[i+1] = '^'
			}
			inClass = true
		case ']':
			inClass = false
		}
	}
	normalized := string(p)
	_, err := path.Match(normalized, "")
	return normalized, err
}

// Needs allows clients to skip inventory requests for unused property sources.
func (t Targets) Needs() (repoCustom, repoSystem, orgCustom bool) {
	for _, group := range [][]PropertyFilter{t.repository.properties.Include, t.repository.properties.Exclude} {
		for _, p := range group {
			repoCustom = repoCustom || p.Source == "custom"
			repoSystem = repoSystem || p.Source == "system"
		}
	}
	orgCustom = len(t.organization.properties.Include)+len(t.organization.properties.Exclude) > 0
	return repoCustom, repoSystem, orgCustom
}

func (t Targets) MatchOrganization(org Organization) ([]Evidence, bool, error) {
	return t.organization.match(org.Login, org.ID, org.Custom, nil)
}

func (t Targets) MatchRepository(repo Repository) ([]Evidence, bool, error) {
	_, name, ok := strings.Cut(repo.FullName, "/")
	if !ok || name == "" {
		return nil, false, fmt.Errorf("invalid repository name %q", repo.FullName)
	}
	return t.repository.match(name, repo.ID, repo.Custom, repo.System)
}

func (s selector) match(name string, id int64, custom, system map[string][]string) ([]Evidence, bool, error) {
	if s.ids != nil {
		if id <= 0 {
			return nil, false, fmt.Errorf("missing ID for %s", name)
		}
		if !slices.Contains(s.ids, id) {
			return nil, false, nil
		}
		return []Evidence{{Name: "id", Source: "system", Values: []string{strconv.FormatInt(id, 10)}}}, true, nil
	}
	if s.names.Include != nil {
		lower := strings.ToLower(name)
		matches := func(pattern string) bool {
			if pattern == "~ALL" {
				return true
			}
			// fnmatch requires an explicit leading dot for names like .github.
			if strings.HasPrefix(lower, ".") && !strings.HasPrefix(pattern, ".") && !strings.HasPrefix(pattern, `\.`) {
				return false
			}
			ok, _ := path.Match(pattern, lower)
			return ok
		}
		if !slices.ContainsFunc(s.names.Include, matches) || slices.ContainsFunc(s.names.Exclude, matches) {
			return nil, false, nil
		}
		return []Evidence{{Name: "name", Source: "system", Values: []string{name}}}, true, nil
	}
	return s.properties.match(name, custom, system)
}

// Every include must match. A single matching exclusion vetoes the repository.
func (filters PropertyFilters) match(name string, custom, system map[string][]string) ([]Evidence, bool, error) {
	var evidence []Evidence
	for group, properties := range [][]PropertyFilter{filters.Include, filters.Exclude} {
		exclude := group == 1
		for _, p := range properties {
			actual := custom[p.Name]
			if p.Source == "system" {
				var available bool
				actual, available = system[p.Name]
				if !available {
					return nil, false, fmt.Errorf("system property %q unavailable for %s", p.Name, name)
				}
			} else if custom == nil {
				return nil, false, fmt.Errorf("custom properties unavailable for %s", name)
			}
			values := p.intersection(actual)
			if exclude && len(values) > 0 || !exclude && len(values) == 0 {
				return nil, false, nil
			}
			if exclude {
				values = actual
			}
			evidence = append(evidence, Evidence{Name: p.Name, Source: p.Source, Values: values, Exclusion: exclude})
		}
	}
	return evidence, true, nil
}

// Keep only values actually present on the repository, in their original case.
func (p PropertyFilter) intersection(actual []string) []string {
	var matched []string
	for _, value := range actual {
		for _, want := range p.Values {
			if value == want || (p.Source == "system" && strings.EqualFold(value, want)) {
				if !slices.Contains(matched, value) {
					matched = append(matched, value)
				}
				break
			}
		}
	}
	return matched
}

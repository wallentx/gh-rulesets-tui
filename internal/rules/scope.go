// Package rules describes GitHub rulesets and prepares their editable policies.
package rules

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
)

// Scope identifies the GitHub resource being browsed.
type Scope struct {
	Kind string
	Name string
}

func (s Scope) String() string { return s.Kind + ":" + s.Name }

var pathPart = regexp.MustCompile(`^[a-zA-Z0-9_.-]+$`)

// ParseScope accepts a typed scope or a bare repository owner/name. Names
// become URL path segments in gh api, so disallow query strings and traversal.
func ParseScope(input string) (Scope, error) {
	input = strings.TrimSpace(input)
	kind, name, typed := strings.Cut(input, ":")
	if !typed {
		kind, name = "repo", input
	}
	kind = strings.ToLower(kind)
	parts := strings.Split(name, "/")
	switch kind {
	case "repo":
		if len(parts) != 2 {
			return Scope{}, errors.New("expected a repository as owner/name")
		}
	case "org", "enterprise":
		if len(parts) != 1 {
			return Scope{}, errors.New("provide a single organization name or enterprise slug")
		}
	default:
		return Scope{}, errors.New("use repo:owner/name, org:name or enterprise:slug")
	}
	for _, part := range parts {
		if !pathPart.MatchString(part) || part == "." || part == ".." {
			return Scope{}, errors.New("invalid scope name, use letters, numbers, dots, underscores or hyphens")
		}
	}
	return Scope{Kind: kind, Name: name}, nil
}

// Ruleset holds a list entry and, once fetched, the full API response.
type Ruleset struct {
	ID          int64           `json:"id"`
	Name        string          `json:"name"`
	Target      string          `json:"target"`
	Enforcement string          `json:"enforcement"`
	Source      string          `json:"source"`
	SourceType  string          `json:"source_type"`
	UpdatedAt   string          `json:"updated_at"`
	Payload     json.RawMessage `json:"-"`
}

// Inherited reports whether GitHub identified a different owner for this policy.
func (r Ruleset) Inherited(s Scope) bool {
	ownerType := map[string]string{"repo": "Repository", "org": "Organization", "enterprise": "Enterprise"}
	return (r.SourceType != "" && !strings.EqualFold(r.SourceType, ownerType[s.Kind])) ||
		(r.Source != "" && !strings.EqualFold(r.Source, s.Name))
}

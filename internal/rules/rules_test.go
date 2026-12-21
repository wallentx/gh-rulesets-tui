package rules

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestParseScope(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  Scope
	}{
		{"owner/repo", Scope{"repo", "owner/repo"}},
		{"repo:octo/.github", Scope{"repo", "octo/.github"}},
		{"org:example-org", Scope{"org", "example-org"}},
		{" Enterprise:My-company ", Scope{"enterprise", "My-company"}},
	} {
		got, err := ParseScope(tc.input)
		if err != nil || got != tc.want {
			t.Errorf("ParseScope(%q) = %v, %v, want %v", tc.input, got, err, tc.want)
		}
		if roundTrip, err := ParseScope(got.String()); err != nil || roundTrip != got {
			t.Errorf("failed to round trip %q", tc.input)
		}
	}
	for _, bad := range []string{
		"", "x", "org:", "team:a", "repo:a/b/c", "org:a/b", "/name", "../repo",
		"foo/.", "x/%2f", "org:bad?query", "a/b#x", "a/b\nx", "a/{repo}", "enterprise:a b",
	} {
		if scope, err := ParseScope(bad); err == nil {
			t.Errorf("ParseScope(%q) accepted invalid scope %v", bad, scope)
		}
	}
}

func TestInherited(t *testing.T) {
	for _, tc := range []struct {
		scope  Scope
		source string
		kind   string
		want   bool
	}{
		{Scope{"repo", "GH/cli"}, "gh/cli", "Repository", false},
		{Scope{"repo", "gh/cli"}, "gh", "Organization", true},
		{Scope{"org", "gh"}, "gh", "Enterprise", true},
		{Scope{"org", "gh"}, "gh", "Organization", false},
		{Scope{"enterprise", "gh"}, "gh", "Enterprise", false},
		{Scope{"repo", "gh/fork"}, "gh/upstream", "Repository", true},
	} {
		r := Ruleset{Source: tc.source, SourceType: tc.kind}
		if got := r.Inherited(tc.scope); got != tc.want {
			t.Errorf("%s:%s inherited by %s = %v", tc.kind, tc.source, tc.scope, got)
		}
	}
}

func TestTemplates(t *testing.T) {
	for _, tc := range []struct {
		kind string
		want map[string]string
	}{
		{"repo", map[string]string{"ref_name": "~DEFAULT_BRANCH"}},
		{"org", map[string]string{"ref_name": "~DEFAULT_BRANCH", "repository_name": "~ALL"}},
		{"enterprise", map[string]string{
			"ref_name": "~DEFAULT_BRANCH", "repository_name": "~ALL", "organization_name": "~ALL",
		}},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			scope := Scope{Kind: tc.kind}
			draft, err := Validate(Template(scope), scope)
			if err != nil {
				t.Fatal(err)
			}
			var policy struct {
				Target, Enforcement string
				Conditions          map[string]struct{ Include []string }
			}
			if err := json.Unmarshal(draft, &policy); err != nil {
				t.Fatal(err)
			}
			if policy.Target != "branch" || policy.Enforcement != "disabled" {
				t.Errorf("expected a disabled branch policy, got %s", draft)
			}
			if len(policy.Conditions) != len(tc.want) {
				t.Errorf("unexpected conditions: %v", policy.Conditions)
			}
			for key, pattern := range tc.want {
				if !slices.Equal(policy.Conditions[key].Include, []string{pattern}) {
					t.Errorf("got %v, want %s to include %s", policy.Conditions, key, pattern)
				}
			}
		})
	}
}

func TestWritable(t *testing.T) {
	full := json.RawMessage(`{
		"id": 99, "name": "Tag policy", "source_type": "Repository", "source": "owner/repo",
		"target": "tag", "enforcement": "active", "updated_at": "yesterday", "_links": {},
		"current_user_can_bypass": "never",
		"rules": [{"ruleset_id": 99, "ruleset_source": "owner/repo",
			"type": "future", "parameters": {"ids": [9007199254740993]}}]
	}`)
	got, err := Writable(full)
	if err != nil {
		t.Fatal(err)
	}
	want := json.RawMessage(`{
		"name":"Tag policy","target":"tag","enforcement":"active",
		"rules":[{"type":"future","parameters":{"ids":[9007199254740993]}}]
	}`)
	if diff := Diff(want, got); len(diff) != 0 {
		t.Errorf("unexpected writable fields or values:\n%s", strings.Join(diff, "\n"))
	}
	if !strings.Contains(string(got), "9007199254740993") {
		t.Error("lost precision in rule parameters")
	}
}

func TestBypassActorRoundTrip(t *testing.T) {
	for _, actors := range []string{"[]", `[{"actor_type":"Team","actor_id":9007199254740993}]`} {
		raw := json.RawMessage(`{"name":"test","enforcement":"active","bypass_actors":` + actors + `}`)
		got, err := Writable(raw)
		if err != nil {
			t.Fatal(err)
		}
		got, err = Validate(got, Scope{Kind: "org"})
		if err != nil {
			t.Fatal(err)
		}
		if diff := Diff(raw, got); diff != nil {
			t.Errorf("actor data changed for %s: %v", actors, diff)
		}
	}
}

func TestValidateUpdateBypassVisibility(t *testing.T) {
	s := Scope{Kind: "repo"}
	hidden := json.RawMessage(`{"name":"test","enforcement":"active"}`)
	empty := json.RawMessage(`{"name":"test","enforcement":"active","bypass_actors":[]}`)
	populated := json.RawMessage(`{"name":"test","enforcement":"active","bypass_actors":[{"actor_type":"Team","actor_id":42}]}`)
	for _, original := range []json.RawMessage{nil, hidden} {
		got, err := ValidateUpdate(original, hidden, s)
		if err != nil || strings.Contains(string(got), "bypass_actors") {
			t.Fatalf("expected omitted actors to stay omitted, got %s, %v", got, err)
		}
	}
	for _, original := range []json.RawMessage{empty, populated} {
		_, err := ValidateUpdate(original, hidden, s)
		if err == nil || !strings.Contains(err.Error(), "bypass_actors") || !strings.Contains(err.Error(), "[]") {
			t.Fatalf("missing instructions for omitted bypass_actors: %v", err)
		}
		got, err := ValidateUpdate(original, empty, s)
		if err != nil || len(Diff(empty, got)) != 0 {
			t.Fatalf("expected explicit empty actors, got %s, %v", got, err)
		}
	}
}

func TestValidateInvalid(t *testing.T) {
	for _, raw := range []string{
		"", "null", "[]", "{}", "{", `{"name":"test","enforcement":"active"} {}`,
		`{"name":" ","enforcement":"active"}`, `{"name":"test","enforcement":"on"}`,
		`{"name":"test","enforcement":"active","target":"repository"}`,
		`{"name":"test","enforcement":"active","id":4}`,
		`{"name":"test","enforcement":"active","rules":[],"conditions":false}`,
		`{"name":"test","enforcement":"active","rules":{}}`,
		`{"name":"test","enforcement":"active","rules":[null]}`,
		`{"name":"test","enforcement":"active","rules":[{"type":"x","parameters":true}]}`,
		`{"name":"test","enforcement":"active","bypass_actors":null}`,
		`{"name":"test","enforcement":"active","bypass_actors":[{"actor_id":1}]}`,
	} {
		if _, err := Validate(json.RawMessage(raw), Scope{Kind: "repo"}); err == nil {
			t.Errorf("accepted invalid draft %q", raw)
		}
	}
}

func TestRepositoryTarget(t *testing.T) {
	data := json.RawMessage(`{"name":"test","enforcement":"evaluate","target":"repository"}`)
	if _, err := Validate(data, Scope{Kind: "enterprise"}); err == nil {
		t.Error("accepted evaluate on enterprise repository policy")
	}
	if _, err := Validate(data, Scope{Kind: "org"}); err != nil {
		t.Errorf("org repository policy: %v", err)
	}
}

func TestDiff(t *testing.T) {
	before := json.RawMessage(`{"name":"old","rules":[{"type":"b"},{"type":"a"}],
		"bypass_actors":[{"actor_type":"User","actor_id":7},{"actor_type":"OrganizationAdmin"}]}`)
	reordered := json.RawMessage(`{"rules":[{"type":"a"},{"type":"b"}],"name":"old",
		"bypass_actors":[{"actor_type":"OrganizationAdmin"},{"actor_id":7,"actor_type":"User"}]}`)
	if got := Diff(before, reordered); got != nil {
		t.Errorf("unexpected changes after reorder: %v", got)
	}
	after := json.RawMessage(strings.Replace(string(reordered), "old", "new", 1))
	var changed []string
	for _, line := range Diff(before, after) {
		if !strings.HasPrefix(line, "  ") {
			changed = append(changed, line)
		}
	}
	if !slices.Equal(changed, []string{`-   "name": "old",`, `+   "name": "new",`}) {
		t.Errorf("unexpected change lines: %q", changed)
	}
	added := Diff(nil, after)
	if len(added) < 2 {
		t.Fatalf("expected a full draft, got %v", added)
	}
	for _, line := range added {
		if !strings.HasPrefix(line, "+ ") {
			t.Errorf("creation includes a non-addition %q", line)
		}
	}
}

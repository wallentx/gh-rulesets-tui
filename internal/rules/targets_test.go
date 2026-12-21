package rules

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func mustTargets(t *testing.T, conditions string) Targets {
	t.Helper()
	got, err := ParseTargets(json.RawMessage(`{"conditions":{` + conditions + `}}`))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestPropertyTargetEvidence(t *testing.T) {
	targets := mustTargets(t, `"ref_name":{"include":["refs/heads/main"]},
	"repository_property":{
		"include":[{"name":"visibility","property_values":["restricted","open","private"]},
		{"source":"system","name":"visibility","property_values":["private"]},
		{"source":"system","name":"language","property_values":["go"]}],
		"exclude":[{"name":"stage","property_values":["retired","archive"]},
		{"name":"block","property_values":["true"]}]
	}`)
	if c, s, o := targets.Needs(); !c || !s || o {
		t.Fatalf("wrong inventories %t %t %t", c, s, o)
	}
	repo := Repository{FullName: "orbit/atlas", Custom: map[string][]string{
		"visibility": {"open", "other", "restricted", "open"}, "stage": {"active"}},
		System: map[string][]string{"visibility": {"private"}, "language": {"Go"}}}
	want := []Evidence{
		{Name: "visibility", Source: "custom", Values: []string{"open", "restricted"}},
		{Name: "visibility", Source: "system", Values: []string{"private"}},
		{Name: "language", Source: "system", Values: []string{"Go"}},
		{Name: "stage", Source: "custom", Values: []string{"active"}, Exclusion: true},
		{Name: "block", Source: "custom", Exclusion: true},
	}
	got, ok, err := targets.MatchRepository(repo)
	if err != nil || !ok || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, match %v, error %v", got, ok, err)
	}
	for _, tc := range []struct{ key, value string }{
		{"visibility", "unknown"}, {"stage", "archive"}, {"block", "true"},
	} {
		previous := repo.Custom[tc.key]
		repo.Custom[tc.key] = []string{tc.value}
		if evidence, match, err := targets.MatchRepository(repo); err != nil || match || len(evidence) > 0 {
			t.Errorf("unexpected %s match: %+v, %v, %v", tc.key, evidence, match, err)
		}
		repo.Custom[tc.key] = previous
	}
}

func TestExclusionsNeedVisibleData(t *testing.T) {
	targets := mustTargets(t, `"repository_property":{"exclude":[{"source":"system","name":"language","property_values":["java"]}]}`)
	if c, s, o := targets.Needs(); c || !s || o {
		t.Fatalf("wrong inventories %t %t %t", c, s, o)
	}
	repo := Repository{FullName: "orbit/atlas"}
	if _, ok, err := targets.MatchRepository(repo); err == nil || ok || !strings.Contains(err.Error(), "language") {
		t.Fatalf("missing system field matched: %v, %v", ok, err)
	}
	repo.System = map[string][]string{"language": nil}
	if e, ok, err := targets.MatchRepository(repo); err != nil || !ok || len(e) != 1 || !e[0].Exclusion || len(e[0].Values) != 0 {
		t.Fatalf("unset system field: %+v, %v, %v", e, ok, err)
	}
	targets = mustTargets(t, `"repository_property":{"exclude":[{"name":"region","property_values":["eu"]}]}`)
	if _, ok, err := targets.MatchRepository(repo); err == nil || ok {
		t.Fatal("treated missing custom data as an empty set")
	}
	repo.Custom = map[string][]string{}
	if _, ok, err := targets.MatchRepository(repo); err != nil || !ok {
		t.Fatal("missing custom property should not trigger exclusion")
	}
}

func TestEnterpriseTargets(t *testing.T) {
	target := mustTargets(t, `"organization_property":{"include":[{"name":"unit","property_values":["web","ops"]}]},
	"repository_name":{"include":["api-*","worker"],"exclude":["*-old"],"protected":true}`)
	if c, s, o := target.Needs(); c || s || !o {
		t.Fatalf("wrong inventories %t %t %t", c, s, o)
	}
	org := Organization{Login: "orbit", Custom: map[string][]string{"unit": {"ops", "other"}}}
	if e, ok, err := target.MatchOrganization(org); err != nil || !ok || len(e) != 1 || !reflect.DeepEqual(e[0].Values, []string{"ops"}) {
		t.Fatalf("org evidence: %+v %v %v", e, ok, err)
	}
	for name, want := range map[string]bool{"api-v1": true, "Worker": true, "api-old": false, "foo": false} {
		if _, ok, err := target.MatchRepository(Repository{FullName: "orbit/" + name}); err != nil || ok != want {
			t.Errorf("%s: got %t, %v", name, ok, err)
		}
	}
	target = mustTargets(t, `"organization_name":{"include":["~ALL"],"exclude":["orb*"]},"repository_id":{"repository_ids":[9007199254740993]}`)
	if _, ok, err := target.MatchOrganization(org); err != nil || ok {
		t.Fatalf("excluded org matched: %v", err)
	}
	repo := Repository{FullName: "orbit/app", ID: 9007199254740993}
	if e, ok, err := target.MatchRepository(repo); err != nil || !ok || e[0].Values[0] != "9007199254740993" {
		t.Fatalf("imprecise ID %+v %v %v", e, ok, err)
	}
	repo.ID--
	if _, ok, err := target.MatchRepository(repo); err != nil || ok {
		t.Fatalf("unlisted repo matched: %v", err)
	}
	target = mustTargets(t, `"organization_id":{"organization_ids":[8]},"repository_name":{"include":["~ALL"]}`)
	org.ID = 8
	if _, ok, err := target.MatchOrganization(org); err != nil || !ok {
		t.Fatalf("listed org did not match: %v", err)
	}
	target = mustTargets(t, `"repository_name":{"include":["~ALL"]}`)
	if e, ok, err := target.MatchOrganization(org); err != nil || !ok || len(e) != 0 {
		t.Fatal("absent org filter must allow the org")
	}
}

func TestRejectUnknownTargets(t *testing.T) {
	for _, conditions := range []string{
		`"ref_name":{"include":["~ALL"]}`,
		`"repository_property":{"include":[{"name":"tier","source":"other","property_values":["x"]}]}`,
		`"repository_property":{"include":[{"name":"tier"}]}`,
		`"repository_property":{"exclude":[{}]}`,
		`"repository_property":{"future_selector":[]}`,
		`"repository_name":{"include":["["]}`,
		`"repository_name":{"include":["[!x"]}`,
		`"repository_name":{"include":["~ALL"],"exclude":["[!]"]}`,
		`"repository_id":{"repository_ids":[]}`,
		`"repository_name":{"include":["~ALL"]},"organization_name":{"include":["~EMUS"]}`,
		`"repository_name":{"include":["~ALL"]},"repository_id":{"repository_ids":[1]}`,
		`"repository_new":{"include":[]}`,
	} {
		if _, err := ParseTargets(json.RawMessage(`{"conditions":{` + conditions + `}}`)); err == nil {
			t.Errorf("accepted %s", conditions)
		}
	}
}

func TestFnmatchNameTargets(t *testing.T) {
	for _, tc := range []struct {
		pattern, name string
		want          bool
	}{
		{"[!x]*", "api", true},
		{"[!x]*", "x-app", false},
		{"[^x]*", "x-app", false},
		{"v[!0-9][!ab]", "vzc", true},
		{"v[!0-9][!ab]", "v7c", false},
		{"v[!0-9][!ab]", "vza", false},
		{"[a!]*", "api", true},
		{"[a!]*", "x-app", false},
		{`\[!x]`, "[!x]", true},
		{`[\!x]`, "x", true},
		{`[\!x]`, "y", false},
		{"[[]!x]", "[!x]", true},
		{"[[!x]", "!", true},
		{"**/app", "app", true},
		{"*", ".github", false},
		{"~ALL", ".github", true},
		{".*", ".github", true},
		{`\.*`, ".github", true},
	} {
		pattern, err := json.Marshal(tc.pattern)
		if err != nil {
			t.Fatal(err)
		}
		targets := mustTargets(t, `"repository_name":{"include":[`+string(pattern)+`]}`)
		if _, ok, err := targets.MatchRepository(Repository{FullName: "org/" + tc.name}); err != nil || ok != tc.want {
			t.Errorf("pattern %q, name %q: got %t, %v, want %t", tc.pattern, tc.name, ok, err, tc.want)
		}
	}
	targets := mustTargets(t, `"organization_name":{"include":["[!x]*"]},"repository_name":{"include":["~ALL"],"exclude":["[!x]*"]}`)
	for name, want := range map[string]bool{"api": true, "x-app": false} {
		if _, ok, err := targets.MatchOrganization(Organization{Login: name}); err != nil || ok != want {
			t.Errorf("organization include %q: got %t, %v", name, ok, err)
		}
		if _, ok, err := targets.MatchRepository(Repository{FullName: "org/" + name}); err != nil || ok == want {
			t.Errorf("repository exclude %q: got %t, %v", name, ok, err)
		}
	}
}

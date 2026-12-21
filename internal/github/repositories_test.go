package github

import (
	"slices"
	"strings"
	"testing"

	"github.com/wallentx/gh-rulesets-tui/internal/rules"
)

func TestRepositoryCustomProperties(t *testing.T) {
	call := fakeGH(t, `[
		[{"repository_id":42,"repository_full_name":"Acme/sdk","properties":[
			{"property_name":"tier","value":"Critical"},
			{"property_name":"owners","value":["API","Web"]},
			{"property_name":"unset","value":null},
			{"property_name":"stable","value":true}
		]}],
		[{"repository_id":43,"repository_full_name":"Acme/docs","properties":[]}]
	]`)
	repos, err := (Client{}).Repositories(t.Context(), "Acme", true, false)
	if err != nil || len(repos) != 2 {
		t.Fatalf("inventory: %v, %v", repos, err)
	}
	p := repos[0].Custom
	if unset, ok := p["unset"]; !ok || unset != nil || !slices.Equal(p["tier"], []string{"Critical"}) ||
		!slices.Equal(p["owners"], []string{"API", "Web"}) || !slices.Equal(p["stable"], []string{"true"}) ||
		repos[1].Custom == nil || repos[0].System != nil {
		t.Fatalf("unexpected values: %+v", repos)
	}
	for _, arg := range []string{"GET", "orgs/Acme/properties/values?per_page=100", "--paginate", "--slurp", "git.example.org"} {
		if !slices.Contains(call().Args, arg) {
			t.Errorf("missing %q in %v", arg, call().Args)
		}
	}
}

func TestRepositoryNamesOnly(t *testing.T) {
	call := fakeGH(t, `[{"id":1,"full_name":"org/docs"}]`)
	repos, err := (Client{}).Repositories(t.Context(), "org", false, false)
	if err != nil || len(repos) != 1 || repos[0].FullName != "org/docs" || repos[0].System != nil || !slices.Contains(call().Args, "map({id,full_name})") {
		t.Fatalf("names-only request: %+v, %v, %v", repos, err, call().Args)
	}
}

func TestRepositoryMetadata(t *testing.T) {
	call := fakeGH(t, `[{"id":123,"full_name":"org/app","system":{"visibility":"private","language":"Go","fork":false,"topics":["one","two"]}}]
[{"id":124,"full_name":"org/docs","system":{"language":null,"visibility":null,"archived":true}}]`)
	repos, err := (Client{}).Repositories(t.Context(), "org", false, true)
	if err != nil || len(repos) != 2 {
		t.Fatalf("inventory: %+v, %v", repos, err)
	}
	system := repos[0].System
	if repos[0].ID != 123 || repos[0].FullName != "org/app" || !slices.Equal(system["fork"], []string{"false"}) ||
		!slices.Equal(system["language"], []string{"Go"}) || !slices.Equal(system["topic"], []string{"one", "two"}) ||
		!slices.Equal(system["topics"], system["topic"]) {
		t.Fatalf("wrong system properties: %+v", repos)
	}
	if _, ok := repos[1].System["visibility"]; ok {
		t.Fatal("invented missing visibility")
	}
	if v, ok := repos[1].System["language"]; !ok || v != nil {
		t.Fatal("missing null language")
	}
	for _, arg := range []string{"GET", "orgs/org/repos?type=all&per_page=100", "--paginate", "--jq", repositoryProjection} {
		if !slices.Contains(call().Args, arg) {
			t.Errorf("missing %q in %v", arg, call().Args)
		}
	}
}

func TestMergeRepositoryData(t *testing.T) {
	repos := []rules.Repository{
		{ID: 12, FullName: "org/api", Custom: map[string][]string{"visibility": {"beta"}}},
		{ID: 99, FullName: "org/web", Custom: map[string][]string{}},
	}
	meta := []rules.Repository{
		{ID: 99, FullName: "org/web", System: map[string][]string{"visibility": {"public"}}},
		{ID: 12, FullName: "Org/api", System: map[string][]string{"visibility": {"internal"}}},
	}
	got, err := mergeRepositoryData("org", repos, meta)
	if err != nil || got[0].System["visibility"][0] != "internal" || got[0].Custom["visibility"][0] != "beta" ||
		got[1].System["visibility"][0] != "public" {
		t.Fatalf("wrong merge: %+v, %v", got, err)
	}
	for _, partial := range [][]rules.Repository{meta[:1], {meta[0], {ID: 12, FullName: "org/renamed"}}, {meta[0], {ID: 13, FullName: "org/api"}}} {
		if _, err := mergeRepositoryData("org", repos, partial); err == nil {
			t.Fatal("accepted incomplete or inconsistent inventory")
		}
	}
}

func TestRepositoryInventoryErrors(t *testing.T) {
	fakeGH(t, `[[{"repository_id":1,"repository_full_name":"org/repo","properties":[]}]]`)
	for _, org := range []string{"org/repo", "a?bad=1", "..", "org "} {
		if _, err := (Client{}).Repositories(t.Context(), org, true, false); err == nil {
			t.Fatalf("accepted invalid org %q", org)
		}
	}
	for _, invalid := range []string{`[[{"repository_id":1,"repository_full_name":"org/repo"}]]`, `[[{"repository_id":1,"repository_full_name":"org/api","properties":[{"property_name":"owner","value":{}}]}]]`, "null", "[null]"} {
		t.Setenv("RULESETS_TEST_OUTPUT", invalid)
		if _, err := (Client{}).Repositories(t.Context(), "org", true, false); err == nil {
			t.Errorf("accepted invalid data %s", invalid)
		}
	}
	t.Setenv("RULESETS_TEST_ERROR", "HTTP 403")
	if _, err := (Client{}).Repositories(t.Context(), "org", true, true); err == nil || !strings.Contains(err.Error(), "HTTP 403") {
		t.Fatalf("lost permission error: %v", err)
	}
}

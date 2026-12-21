package github

import (
	"slices"
	"strings"
	"testing"
)

func TestOrganizations(t *testing.T) {
	call := fakeGH(t, `[
		{"data":{"enterprise":{"organizations":{"nodes":[{"id":456,"login":"studio"}]}}}},
		{"data":{"enterprise":{"organizations":{"nodes":[{"id":789,"login":"labs"}]}}}}
	]`)
	orgs, err := (Client{}).Organizations(t.Context(), "northstar", false)
	if err != nil || len(orgs) != 2 || orgs[0].ID != 456 || orgs[1].Login != "labs" {
		t.Fatalf("unexpected organizations: %+v, %v", orgs, err)
	}
	args := strings.Join(call().Args, " ")
	for _, want := range []string{"api graphql", "--hostname git.example.org", "--paginate", "--slurp", "slug=northstar", "organizations(first: 100, after: $endCursor)", "id: databaseId login", "pageInfo { hasNextPage endCursor }"} {
		if !strings.Contains(args, want) {
			t.Fatalf("missing %q in %s", want, args)
		}
	}
}

func TestOrganizationsWithProperties(t *testing.T) {
	call := fakeGH(t, `[
		[{"organization_id":456,"organization_login":"studio","properties":[] }],
		[{"organization_id":789,"organization_login":"labs","properties":[
			{"property_name":"team","value":"mobile"},
			{"property_name":"regions","value":["us","uk"]},
			{"property_name":"active","value":null}
		]}]
	]`)
	orgs, err := (Client{}).Organizations(t.Context(), "northstar", true)
	if err != nil || len(orgs) != 2 || orgs[0].Login != "studio" || orgs[1].ID != 789 {
		t.Fatalf("unexpected organizations: %+v, %v", orgs, err)
	}
	props := orgs[1].Custom
	if !slices.Equal(props["team"], []string{"mobile"}) ||
		!slices.Equal(props["regions"], []string{"us", "uk"}) || len(props["active"]) != 0 {
		t.Fatalf("unexpected values: %v", props)
	}
	args := call().Args
	for _, want := range []string{"enterprises/northstar/org-properties/values?per_page=100", "git.example.org", "--paginate", "--slurp", "GET"} {
		if !slices.Contains(args, want) {
			t.Fatalf("missing %q in %v", want, args)
		}
	}
}

func TestOrganizationInventoryErrors(t *testing.T) {
	for _, tc := range []struct {
		response   string
		needCustom bool
	}{
		{`[{"data":{"enterprise":null}}]`, false},
		{`[{"errors":[{"message":"insufficient scopes"}]}]`, false},
		{`[{"data":{"enterprise":{"organizations":{"nodes":[{"id":10,"login":"bad/path"}]}}}}]`, false},
		{`[[{"organization_id":10,"organization_login":"sample"}]]`, true},
		{`[[{"organization_login":"sample","properties":[]}]]`, true},
	} {
		t.Run(tc.response, func(t *testing.T) {
			fakeGH(t, tc.response)
			if _, err := (Client{}).Organizations(t.Context(), "northstar", tc.needCustom); err == nil {
				t.Fatal("accepted inaccessible or incomplete organization inventory")
			}
		})
	}
	fakeGH(t, `[[]]`)
	for _, bad := range []string{"", "../other", "slug?filter=bad", "slug "} {
		if _, err := (Client{}).Organizations(t.Context(), bad, true); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	t.Setenv("RULESETS_TEST_ERROR", "HTTP 403")
	if _, err := (Client{}).Organizations(t.Context(), "northstar", true); err == nil || !strings.Contains(err.Error(), "403") {
		t.Errorf("expected permission details, got %v", err)
	}
}

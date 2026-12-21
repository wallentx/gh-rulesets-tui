package github

import (
	"slices"
	"strings"
	"testing"

	"github.com/wallentx/gh-rulesets-tui/internal/rules"
)

func TestSuites(t *testing.T) {
	client := Client{}
	for _, tc := range []struct {
		scope rules.Scope
		base  string
	}{
		{rules.Scope{Kind: "repo", Name: "acme/app"}, "repos/acme/app/rulesets/rule-suites"},
		{rules.Scope{Kind: "org", Name: "acme"}, "orgs/acme/rulesets/rule-suites"},
	} {
		t.Run(tc.scope.Kind, func(t *testing.T) {
			call := fakeGH(t, `[{
				"id":123,"repository_name":"app","ref":"refs/heads/main","actor_name":"octo",
				"pushed_at":"2026-01-02T12:00:00Z","result":"pass","evaluation_result":"fail"
			}]`)
			suites, err := client.Suites(t.Context(), tc.scope, "month", 2)
			if err != nil || len(suites) != 1 {
				t.Fatalf("got %+v, %v", suites, err)
			}
			row := suites[0]
			if row.ID != 123 || row.Repository != "app" || row.Actor != "octo" || row.Ref != "refs/heads/main" ||
				row.PushedAt != "2026-01-02T12:00:00Z" || row.Result != "pass" || row.Evaluation != "fail" {
				t.Fatalf("unexpected suite %+v", row)
			}
			list := call()
			path := tc.base + "?time_period=month&evaluate_status=all&per_page=12&page=2"
			if !slices.Contains(list.Args, path) || !slices.Contains(list.Args, "GET") || slices.Contains(list.Args, "--paginate") || list.Body != "" {
				t.Fatalf("unexpected list request %+v", list)
			}
			t.Setenv("RULESETS_TEST_OUTPUT", `{"id":123,"rule_evaluations":[
				{"rule_source":{"type":"ruleset","id":42,"name":"Protect main"},
				"enforcement":"evaluate","result":"fail","rule_type":"pull_request","details":"No approval"},
				{"rule_source":{"type":"protected_branch"},"enforcement":"active","result":"pass"}
			]}`)
			got, err := client.Suite(t.Context(), tc.scope, 123)
			if err != nil || len(got.Rules) != 2 {
				t.Fatalf("got %+v, %v", got, err)
			}
			want := rules.Evaluation{Source: rules.RuleSource{Type: "ruleset", ID: 42, Name: "Protect main"},
				Enforcement: "evaluate", Result: "fail", Type: "pull_request", Details: "No approval"}
			if got.Rules[0] != want || got.Rules[1].Source.Type != "protected_branch" {
				t.Fatalf("unexpected evaluations %+v", got.Rules)
			}
			detail := call()
			if !slices.Contains(detail.Args, tc.base+"/123?include_metadata=true") || !slices.Contains(detail.Args, "GET") || detail.Body != "" {
				t.Fatalf("unexpected detail request %+v", detail)
			}
		})
	}
}

func TestSuiteErrors(t *testing.T) {
	client := Client{}
	ctx := t.Context()
	org := rules.Scope{Kind: "org", Name: "acme"}
	fakeGH(t, `[]`)
	for _, s := range []rules.Scope{{Kind: "enterprise", Name: "acme"}, {Kind: "org", Name: "acme/other"}} {
		if _, err := client.Suites(ctx, s, "day", 1); err == nil {
			t.Errorf("accepted scope %s for list", s)
		}
		if _, err := client.Suite(ctx, s, 1); err == nil {
			t.Errorf("accepted scope %s for detail", s)
		}
	}
	if _, err := client.Suites(ctx, org, "week&actor=bad", 1); err == nil {
		t.Error("accepted invalid period")
	}
	if _, err := client.Suites(ctx, org, "day", 0); err == nil {
		t.Error("accepted invalid page")
	}
	if _, err := client.Suite(ctx, org, 0); err == nil {
		t.Error("accepted invalid suite ID")
	}
	if rows, err := client.Suites(ctx, org, "hour", 1); err != nil || len(rows) != 0 {
		t.Errorf("empty page: %+v %v", rows, err)
	}
	t.Setenv("RULESETS_TEST_OUTPUT", `{"id":55}`)
	if _, err := client.Suite(ctx, org, 123); err == nil {
		t.Error("accepted mismatched ID")
	}
	t.Setenv("RULESETS_TEST_ERROR", "HTTP 403")
	if _, err := client.Suites(ctx, org, "week", 1); err == nil || !strings.Contains(err.Error(), "403") {
		t.Errorf("expected permission details, got %v", err)
	}
}

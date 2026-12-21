package rules_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/wallentx/gh-rulesets-tui/internal/demo"
	"github.com/wallentx/gh-rulesets-tui/internal/rules"
)

func TestMatchingInheritedPolicy(t *testing.T) {
	client := demo.New()
	policy, err := client.Get(t.Context(), demo.Repository, 105)
	if err != nil {
		t.Fatal(err)
	}
	report, err := rules.MatchingRepositories(t.Context(), client, demo.Repository, policy)
	if err != nil {
		t.Fatal(err)
	}
	if report.Owner != demo.Organization || report.Checked != 5 || len(report.Warnings) != 0 {
		t.Fatalf("unexpected scan: %+v", report)
	}
	// The legacy repository otherwise qualifies but its retired lifecycle vetoes it.
	want := []rules.Match{
		{FullName: "orbit/atlas", Repository: []rules.Evidence{
			{Name: "tier", Source: "custom", Values: []string{"critical"}},
			{Name: "visibility", Source: "system", Values: []string{"private"}},
			{Name: "lifecycle", Source: "custom", Values: []string{"active"}, Exclusion: true},
		}},
		{FullName: "orbit/relay", Repository: []rules.Evidence{
			{Name: "tier", Source: "custom", Values: []string{"high"}},
			{Name: "visibility", Source: "system", Values: []string{"private"}},
			{Name: "lifecycle", Source: "custom", Values: []string{"beta"}, Exclusion: true},
		}},
	}
	if !reflect.DeepEqual(report.Matches, want) {
		t.Fatalf("unexpected matches: %+v", report.Matches)
	}
}

type partialInventory struct{ *demo.Client }

func (c partialInventory) Repositories(ctx context.Context, org string, custom, system bool) ([]rules.Repository, error) {
	if org == "nova" {
		return nil, errors.New("access denied")
	}
	items, err := c.Client.Repositories(ctx, org, custom, system)
	if len(items) > 0 {
		items[0].System = nil
	}
	return items, err
}

func TestEnterpriseMatchesAndPartialAccess(t *testing.T) {
	client := demo.New()
	policy := rules.Ruleset{Source: demo.Enterprise.Name, SourceType: "Enterprise", Payload: json.RawMessage(`{
		"conditions":{
			"organization_property":{"include":[{"name":"region","property_values":["east","west"]}]},
			"repository_property":{"include":[{"source":"system","name":"visibility","property_values":["private"]}]}
		}}`)}
	report, err := rules.MatchingRepositories(t.Context(), client, demo.Organization, policy)
	if err != nil || report.Checked != 6 || len(report.Matches) != 5 || len(report.Warnings) != 0 {
		t.Fatalf("enterprise scan: %+v, %v", report, err)
	}
	if first := report.Matches[0]; first.FullName != "nova/gateway" || !reflect.DeepEqual(first.Organization, []rules.Evidence{
		{Name: "region", Source: "custom", Values: []string{"east"}},
	}) {
		t.Fatalf("wrong order or org evidence: %+v", first)
	}

	report, err = rules.MatchingRepositories(t.Context(), partialInventory{client}, demo.Organization, policy)
	if err != nil || report.Checked != 4 || len(report.Matches) != 3 || len(report.Warnings) != 2 {
		t.Fatalf("partial scan: %+v, %v", report, err)
	}
	warnings := strings.Join(report.Warnings, " ")
	for _, want := range []string{"nova", "access denied", "visibility", "unchecked"} {
		if !strings.Contains(warnings, want) {
			t.Errorf("missing %q in %q", want, warnings)
		}
	}
}

type suiteReader struct{}

func (suiteReader) Suites(_ context.Context, _ rules.Scope, _ string, _ int) ([]rules.Suite, error) {
	return []rules.Suite{
		{ID: 4},
		{ID: 3, Rules: []rules.Evaluation{{Source: rules.RuleSource{ID: 101, Type: "protected_branch"}}}},
		{ID: 2},
		{ID: 1, Rules: []rules.Evaluation{{Source: rules.RuleSource{ID: 999, Type: "ruleset"}}}},
	}, nil
}
func (suiteReader) Suite(_ context.Context, _ rules.Scope, id int64) (rules.Suite, error) {
	if id != 4 {
		return rules.Suite{}, errors.New("access denied")
	}
	match := rules.Evaluation{Source: rules.RuleSource{ID: 101, Type: "ruleset"}}
	return rules.Suite{ID: id, Rules: []rules.Evaluation{match, match}}, nil
}

func TestReadSuitesFiltersBySourceTypeAndID(t *testing.T) {
	all, err := rules.ReadSuites(t.Context(), suiteReader{}, demo.Repository, "day", 1, 0)
	if err != nil || all.Scanned != 4 || len(all.Items) != 4 || all.Items[0].Rules != nil || len(all.Warnings) != 0 {
		t.Fatalf("unexpected unfiltered page: %+v, %v", all, err)
	}
	page, err := rules.ReadSuites(t.Context(), suiteReader{}, demo.Repository, "day", 1, 101)
	if err != nil || page.Scanned != 4 || len(page.Items) != 1 || page.Items[0].ID != 4 || len(page.Warnings) != 1 || !strings.Contains(page.Warnings[0], "access denied") {
		t.Fatalf("expected only the matching suite and a warning: %+v, %v", page, err)
	}
}

func TestCanceledReports(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	client := demo.New()
	policy := rules.Ruleset{Payload: rules.Template(demo.Organization)}
	if _, err := rules.MatchingRepositories(ctx, client, demo.Organization, policy); !errors.Is(err, context.Canceled) {
		t.Fatalf("scan: %v", err)
	}
	if _, err := rules.ReadSuites(ctx, client, demo.Organization, "day", 1, 105); !errors.Is(err, context.Canceled) {
		t.Fatalf("suites: %v", err)
	}
}

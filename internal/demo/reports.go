package demo

import (
	"context"
	"fmt"

	"github.com/wallentx/gh-rulesets-tui/internal/rules"
)

func (*Client) Organizations(_ context.Context, enterprise string, _ bool) ([]rules.Organization, error) {
	if enterprise != Enterprise.Name {
		return nil, nil
	}
	return []rules.Organization{
		{ID: 1, Login: Organization.Name, Custom: map[string][]string{"region": {"west"}}},
		{ID: 2, Login: "nova", Custom: map[string][]string{"region": {"east"}}},
	}, nil
}

func (*Client) Repositories(_ context.Context, org string, _, _ bool) ([]rules.Repository, error) {
	repo := func(id int64, name, tier, visibility, lifecycle string) rules.Repository {
		return rules.Repository{ID: id, FullName: org + "/" + name,
			Custom: map[string][]string{"tier": {tier}, "lifecycle": {lifecycle}, "team": {"platform", "core"}},
			System: map[string][]string{"visibility": {visibility}, "language": {"Go"}, "archived": {"false"}, "fork": {"false"}},
		}
	}
	switch org {
	case "orbit":
		return []rules.Repository{
			repo(1, "atlas", "critical", "private", "active"),
			repo(2, "relay", "high", "private", "beta"),
			repo(3, "legacy", "high", "private", "retired"),
			repo(4, "docs", "high", "public", "active"),
			repo(5, "tools", "low", "private", "active"),
		}, nil
	case "nova":
		return []rules.Repository{repo(6, "gateway", "critical", "private", "active")}, nil
	default:
		return nil, nil
	}
}

func demoSuites(s rules.Scope) []rules.Suite {
	signature := rules.RuleSource{ID: 105, Type: "ruleset", Name: "Signed commits"}
	main := rules.RuleSource{ID: 101, Type: "ruleset", Name: "Protect main"}
	release := rules.RuleSource{ID: 102, Type: "ruleset", Name: "Release branches"}
	all := []rules.Suite{
		{ID: 34, Repository: "atlas", Actor: "mira", Ref: "refs/heads/main", PushedAt: "2026-12-20T10:42:00Z", Result: "fail", Rules: []rules.Evaluation{
			{Source: signature, Type: "required_signatures", Enforcement: "active", Result: "fail", Details: "One commit has no verified signature."},
			{Source: main, Type: "pull_request", Enforcement: "active", Result: "pass"},
		}},
		{ID: 33, Repository: "atlas", Actor: "devon", Ref: "refs/heads/release/v2", PushedAt: "2026-12-20T10:31:00Z", Result: "pass", Evaluation: "fail", Rules: []rules.Evaluation{
			{Source: release, Type: "pull_request", Enforcement: "evaluate", Result: "fail", Details: "One approval required. This rule is in evaluate mode."},
		}},
		{ID: 32, Repository: "relay", Actor: "ada", Ref: "refs/heads/main", PushedAt: "2026-12-20T10:28:00Z", Result: "pass", Rules: []rules.Evaluation{
			{Source: signature, Type: "required_signatures", Enforcement: "active", Result: "pass"},
		}},
		{ID: 31, Repository: "atlas", Actor: "release-bot", Ref: "refs/heads/main", PushedAt: "2026-12-20T10:17:00Z", Result: "bypass", Rules: []rules.Evaluation{
			{Source: main, Type: "required_status_checks", Enforcement: "active", Result: "bypass", Details: "Release team bypassed the build check."},
		}},
	}
	var result []rules.Suite
	for _, suite := range all {
		if s == Organization || s.Name == "orbit/"+suite.Repository {
			result = append(result, suite)
		}
	}
	return result
}

func (*Client) Suites(_ context.Context, s rules.Scope, _ string, page int) ([]rules.Suite, error) {
	if page != 1 {
		return nil, nil
	}
	items := demoSuites(s)
	for i := range items {
		items[i].Rules = nil
	}
	return items, nil
}

func (*Client) Suite(_ context.Context, s rules.Scope, id int64) (rules.Suite, error) {
	for _, item := range demoSuites(s) {
		if item.ID == id {
			return item, nil
		}
	}
	return rules.Suite{}, fmt.Errorf("unknown demo suite #%d in %s", id, s.Name)
}

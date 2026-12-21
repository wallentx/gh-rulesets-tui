package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/wallentx/gh-rulesets-tui/internal/rules"
)

func suiteEndpoint(s rules.Scope) (string, error) {
	if s.Kind != "org" && s.Kind != "repo" {
		return "", errors.New("open an organization or repository to view rule insights")
	}
	path, err := endpoint(s)
	if err != nil {
		return "", err
	}
	return path + "/rule-suites", nil
}

// Suites fetches one bounded page, including both active and evaluate results.
func (Client) Suites(ctx context.Context, s rules.Scope, period string, page int) ([]rules.Suite, error) {
	path, err := suiteEndpoint(s)
	if err != nil {
		return nil, err
	}
	switch period {
	case "hour", "day", "week", "month":
	default:
		return nil, errors.New("time period must be hour, day, week or month")
	}
	if page < 1 {
		return nil, errors.New("expected a positive rule suite page")
	}
	path += fmt.Sprintf("?time_period=%s&evaluate_status=all&per_page=%d&page=%d", period, rules.SuitePageSize, page)
	data, err := rest(ctx, "GET", path, nil)
	if err != nil {
		return nil, fmt.Errorf("list rule suites: %w", err)
	}
	var suites []rules.Suite
	if err := json.Unmarshal(data, &suites); err != nil {
		return nil, fmt.Errorf("decode rule suites: %w", err)
	}
	for _, suite := range suites {
		if suite.ID <= 0 {
			return nil, errors.New("GitHub returned an invalid rule suite ID")
		}
	}
	return suites, nil
}

// Suite returns the individual rule evaluations for one push.
func (Client) Suite(ctx context.Context, s rules.Scope, id int64) (rules.Suite, error) {
	path, err := suiteEndpoint(s)
	if err != nil {
		return rules.Suite{}, err
	}
	if id <= 0 {
		return rules.Suite{}, errors.New("expected a positive rule suite ID")
	}
	data, err := rest(ctx, "GET", fmt.Sprintf("%s/%d?include_metadata=true", path, id), nil)
	if err != nil {
		return rules.Suite{}, fmt.Errorf("read rule suite %d: %w", id, err)
	}
	var suite rules.Suite
	if err := json.Unmarshal(data, &suite); err != nil {
		return rules.Suite{}, fmt.Errorf("decode rule suite: %w", err)
	}
	if suite.ID != id {
		return rules.Suite{}, errors.New("GitHub returned an unexpected rule suite ID")
	}
	return suite, nil
}

package rules

import "context"

// SuitePageSize also bounds the number of detail lookups when focusing a page
// on a particular ruleset. List responses usually omit individual evaluations.
const SuitePageSize = 12

type Suite struct {
	ID         int64        `json:"id"`
	Repository string       `json:"repository_name"`
	Ref        string       `json:"ref"`
	Actor      string       `json:"actor_name"`
	PushedAt   string       `json:"pushed_at"`
	Result     string       `json:"result"`
	Evaluation string       `json:"evaluation_result"`
	Rules      []Evaluation `json:"rule_evaluations"`
}

type SuiteUser struct {
	Login string `json:"login"`
}

type EvaluationMetadata struct {
	PullRequest *struct {
		Number  int       `json:"number"`
		User    SuiteUser `json:"user"`
		Reviews []struct {
			User  SuiteUser `json:"user"`
			State string    `json:"state"`
		} `json:"reviews"`
	} `json:"pull_request"`
	Checks []struct {
		Context string `json:"context"`
		State   string `json:"state"`
	} `json:"checks"`
}

type Evaluation struct {
	Metadata    *EvaluationMetadata `json:"metadata"`
	Source      RuleSource          `json:"rule_source"`
	Enforcement string              `json:"enforcement"`
	Result      string              `json:"result"`
	Type        string              `json:"rule_type"`
	Details     string              `json:"details"`
}

func (e Evaluation) FromRuleset(id int64) bool {
	return id > 0 && e.Source.Type == "ruleset" && e.Source.ID == id
}

type RuleSource struct {
	Type string `json:"type"`
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type SuiteReader interface {
	Suites(ctx context.Context, scope Scope, period string, page int) ([]Suite, error)
	Suite(ctx context.Context, scope Scope, id int64) (Suite, error)
}

// SuitePage holds a page of scope activity. GitHub's list response does not
// associate a suite with a specific policy. Only detail records can do that.
type SuitePage struct {
	Items    []Suite
	Scanned  int
	Warnings []string
}

func ReadSuites(ctx context.Context, client SuiteReader, scope Scope, period string, page int, focusID int64) (SuitePage, error) {
	items, err := client.Suites(ctx, scope, period, page)
	if err != nil {
		return SuitePage{}, err
	}
	result := SuitePage{Scanned: len(items)}
	if focusID == 0 {
		result.Items = items
		return result, nil
	}
	failures := make([]error, len(items))
	parallel(ctx, len(items), func(i int) {
		if items[i].Rules == nil {
			items[i], failures[i] = client.Suite(ctx, scope, items[i].ID)
		}
	})
	if err := ctx.Err(); err != nil {
		return SuitePage{}, err
	}
	for i, s := range items {
		if failures[i] != nil {
			result.Warnings = append(result.Warnings, failures[i].Error())
			continue
		}
		for _, e := range s.Rules {
			if e.FromRuleset(focusID) {
				result.Items = append(result.Items, s)
				break
			}
		}
	}
	return result, nil
}

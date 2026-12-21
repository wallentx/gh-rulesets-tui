package rules

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
)

// Inventory returns the resources visible to the current account.
type Inventory interface {
	Organizations(ctx context.Context, enterprise string, needCustom bool) ([]Organization, error)
	Repositories(ctx context.Context, org string, needCustom, needSystem bool) ([]Repository, error)
}

type Match struct {
	FullName                 string
	Organization, Repository []Evidence
}

type MatchReport struct {
	Owner    Scope
	Checked  int
	Matches  []Match
	Warnings []string
}

// Owner resolves an inherited policy to the same source for editing and previewing.
func (r Ruleset) Owner(current Scope) (Scope, error) {
	if !r.Inherited(current) {
		return current, nil
	}
	kind := map[string]string{"organization": "org", "enterprise": "enterprise", "repository": "repo"}[strings.ToLower(r.SourceType)]
	return ParseScope(kind + ":" + r.Source)
}

// MatchingRepositories previews repository targeting, independent of branch
// or tag patterns and enforcement. Never count an unreadable org as empty.
func MatchingRepositories(ctx context.Context, client Inventory, current Scope, r Ruleset) (MatchReport, error) {
	owner, err := r.Owner(current)
	report := MatchReport{Owner: owner}
	if err != nil {
		return report, err
	}
	if owner.Kind == "repo" {
		report.Checked = 1
		report.Matches = []Match{{FullName: owner.Name}}
		return report, nil
	}
	targets, err := ParseTargets(r.Payload)
	if err != nil {
		return report, err
	}
	custom, system, orgCustom := targets.Needs()
	orgs := []Organization{{Login: owner.Name}}
	if owner.Kind == "enterprise" {
		orgs, err = client.Organizations(ctx, owner.Name, orgCustom)
		if err != nil {
			return report, err
		}
	}
	parts := make([]MatchReport, len(orgs))
	parallel(ctx, len(orgs), func(i int) {
		org := orgs[i]
		part := &parts[i]
		why, ok, err := targets.MatchOrganization(org)
		if err == nil && !ok {
			return
		}
		var repos []Repository
		if err == nil {
			repos, err = client.Repositories(ctx, org.Login, custom, system)
		}
		if err != nil {
			part.Warnings = []string{fmt.Sprintf("%s · %v", org.Login, err)}
			return
		}
		var skipped int
		for _, repo := range repos {
			values, match, err := targets.MatchRepository(repo)
			if err != nil {
				if skipped == 0 {
					part.Warnings = []string{fmt.Sprintf("%s · %v", org.Login, err)}
				}
				skipped++
				continue
			}
			part.Checked++
			if match {
				part.Matches = append(part.Matches, Match{FullName: repo.FullName, Organization: why, Repository: values})
			}
		}
		if skipped != 0 {
			part.Warnings[0] += fmt.Sprintf(" (%d unchecked)", skipped)
		}
	})
	if err := ctx.Err(); err != nil {
		return report, err
	}
	for _, p := range parts {
		report.Checked += p.Checked
		report.Matches = append(report.Matches, p.Matches...)
		report.Warnings = append(report.Warnings, p.Warnings...)
	}
	slices.SortFunc(report.Matches, func(a, b Match) int { return strings.Compare(a.FullName, b.FullName) })
	return report, nil
}

// Bound concurrent gh subprocesses even for very large enterprises. Each worker
// writes to a distinct slot and the caller collects results in input order.
func parallel(ctx context.Context, n int, work func(int)) {
	var group sync.WaitGroup
	const workers = 3
	for start := range min(n, workers) {
		group.Go(func() {
			for i := start; i < n && ctx.Err() == nil; i += workers {
				work(i)
			}
		})
	}
	group.Wait()
}

package tui

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/wallentx/gh-rulesets-tui/internal/demo"
	"github.com/wallentx/gh-rulesets-tui/internal/rules"
)

func TestInheritedMatchesToFocusedEvaluation(t *testing.T) {
	m, client := newFlow(t, demo.Repository)
	enter, back := flowKey(tea.KeyEnter), flowKey(tea.KeyEscape)
	sendFlow(m, flowKey('/'), tea.PasteMsg{Content: "Signed commits"}, enter, enter)
	policy := m.selected()
	sendFlow(m, flowKey('m'))
	if m.screen != matches || m.report.targets.Owner != demo.Organization || m.reportCount() != 2 {
		t.Fatal("expected the inherited policy to match both atlas and relay at its source")
	}
	if view := ansi.Strip(m.View().Content); !strings.Contains(view, "orbit/atlas") || !strings.Contains(view, "critical") {
		t.Fatalf("missing repository or matching property in %s", view)
	}
	sendFlow(m, flowKey('/'), tea.PasteMsg{Content: "ATLAS"}, enter)
	repos := m.report
	if m.screen != matches || repos.searching || len(repos.filtered) != 1 || repos.filtered[0].FullName != demo.Repository.Name {
		t.Fatal("first Enter should accept the repository filter without leaving matches")
	}
	sendFlow(m, enter)
	if m.screen != insights || m.report.scope != demo.Repository || m.reportCount() <= 1 {
		t.Fatal("expected all pushes for the selected repository")
	}
	sendFlow(m, flowKey('f'))
	pushes := m.report
	if !pushes.focused || m.reportCount() != 1 || pushes.suites.Items[0].Rules == nil {
		t.Fatal("focus should load evaluations and retain only pushes involving Signed commits")
	}
	sendFlow(m, enter)
	if m.screen != evaluation || m.report.suite.ID != pushes.suites.Items[0].ID ||
		len(m.report.suite.Rules) == 0 || m.report.suite.Rules[0].Source.ID != policy.ID {
		t.Fatal("wrong policy evaluation opened")
	}
	if view := ansi.Strip(m.View().Content); !strings.Contains(view, policy.Name) || !strings.Contains(view, "no verified signature") {
		t.Fatalf("missing rule or failure reason in %s", view)
	}
	sendFlow(m, back)
	if m.screen != insights || m.report != pushes || !m.report.focused {
		t.Fatal("lost focused insights when returning from an evaluation")
	}
	sendFlow(m, back)
	if m.screen != matches || m.report != repos || m.reportCount() != 1 || m.report.query != "ATLAS" {
		t.Fatal("lost the repository filter when returning from insights")
	}
	sendFlow(m, back)
	if m.screen != inspect || m.report != nil || m.selected().ID != policy.ID || client.writes != 0 {
		t.Fatal("expected the original policy inspector without any writes")
	}
}

func TestEnterpriseInsightsChooseOrganization(t *testing.T) {
	m, _ := newFlow(t, demo.Enterprise)
	enter, back := flowKey(tea.KeyEnter), flowKey(tea.KeyEscape)
	sendFlow(m, flowKey('i'))
	if m.screen != orgPicker || m.reportCount() != 2 {
		t.Fatal("enterprise insights should ask for an organization")
	}
	sendFlow(m, enter, flowKey(tea.KeyEnd))
	if m.screen != insights || m.report.scope != demo.Organization || m.report.index == 0 {
		t.Fatal("expected an organization insights list with multiple pushes")
	}
	index := m.report.index
	push := m.report.suites.Items[index]
	sendFlow(m, enter)
	if m.screen != evaluation || m.report.suite.ID != push.ID || len(m.report.suite.Rules) == 0 {
		t.Fatal("opening a push should fetch its rule evaluations")
	}
	sendFlow(m, back)
	if m.screen != insights || m.report.index != index {
		t.Fatal("lost the selected push")
	}
	sendFlow(m, back, back)
	if m.screen != browse || m.scope != demo.Enterprise || m.report != nil {
		t.Fatal("expected to return to enterprise rulesets")
	}
}

func TestReportRetryAndLateReplies(t *testing.T) {
	m, _ := newFlow(t, demo.Organization)
	_, load := m.Update(flowKey('i'))
	failure := load().(reportResult)
	failure.err = errors.New("permission denied")
	sendFlow(m, failure)
	if !errors.Is(m.report.err, failure.err) {
		t.Fatal("report error was lost")
	}

	_, retry := m.Update(flowKey('r'))
	late := retry().(reportResult)
	sendFlow(m, flowKey(tea.KeyEscape), flowKey('m'), late)
	if m.screen != matches || m.report.err != nil || m.reportCount() != 2 {
		t.Fatal("late insight results replaced a new match report")
	}
	_, refresh := m.Update(flowKey('r'))
	sendFlow(m, flowKey(tea.KeyEscape))
	cancelled := refresh().(reportResult)
	if !errors.Is(cancelled.err, context.Canceled) {
		t.Fatalf("leaving the report did not cancel the scan: %v", cancelled.err)
	}
	sendFlow(m, cancelled)
	if m.screen != browse || m.report != nil {
		t.Fatal("cancelled refresh reopened the report")
	}
}

func TestInsightsPeriodAndPaging(t *testing.T) {
	m, _ := newFlow(t, demo.Organization)
	_, load := m.Update(flowKey('i'))
	first := load().(reportResult)
	// Simulate a full API page so next-page navigation is available.
	first.suites.Scanned = rules.SuitePageSize
	sendFlow(m, first, flowKey('n'))
	if m.report.page != 2 || m.reportCount() != 0 {
		t.Fatal("expected the empty next page")
	}
	sendFlow(m, flowKey('n'))
	if m.report.page != 2 {
		t.Fatal("advanced past the end of the available pages")
	}
	sendFlow(m, flowKey('p'))
	if m.report.page != 1 || m.reportCount() == 0 {
		t.Fatal("previous page did not restore the first page")
	}
	m.report.suites.Scanned = rules.SuitePageSize
	period := m.report.period
	sendFlow(m, flowKey('n'), flowKey('t'))
	if m.report.period == period || m.report.page != 1 || m.reportCount() == 0 {
		t.Fatal("changing the period should start a new query on page one")
	}
}

func TestPartialMatchesWarnings(t *testing.T) {
	m, _ := newFlow(t, demo.Organization)
	_, load := m.Update(flowKey('m'))
	partial := load().(reportResult)
	partial.targets.Warnings = []string{"Could not read a repository"}
	sendFlow(m, partial, flowKey('w'))
	if !strings.Contains(ansi.Strip(m.View().Content), partial.targets.Warnings[0]) {
		t.Fatal("access warning should be visible on demand")
	}
	sendFlow(m, flowKey(tea.KeyEscape))
	if m.screen != matches || m.report.showWarnings || m.reportCount() == 0 {
		t.Fatal("closing warnings should restore the partial results")
	}
}

func TestReportRefreshDiscardsOldWarnings(t *testing.T) {
	for _, key := range []rune{'m', 'i'} {
		t.Run(string(key), func(t *testing.T) {
			m, _ := newFlow(t, demo.Organization)
			_, load := m.Update(flowKey(key))
			partial := load().(reportResult)
			if key == 'm' {
				partial.targets.Warnings = []string{"unreadable repository"}
			} else {
				partial.suites.Warnings = []string{"unreadable push"}
			}
			sendFlow(m, partial, flowKey('w'))
			if !m.report.showWarnings {
				t.Fatal("could not open initial warnings")
			}

			_, refresh := m.Update(flowKey('r'))
			sendFlow(m, flowKey('w'))
			runFlow(m, refresh)
			if m.report.showWarnings || strings.Contains(ansi.Strip(m.View().Content), "Incomplete results") {
				t.Fatal("pressing w during refresh hid the replacement report")
			}
		})
	}
}

func TestFailedRefreshDiscardsOldWarnings(t *testing.T) {
	m, _ := newFlow(t, demo.Organization)
	_, load := m.Update(flowKey('m'))
	partial := load().(reportResult)
	partial.targets.Warnings = []string{"unreadable repository"}
	sendFlow(m, partial)

	_, retry := m.Update(flowKey('r'))
	failure := retry().(reportResult)
	failure.err = errors.New("access denied")
	sendFlow(m, failure, flowKey('w'), flowKey(tea.KeyEscape))
	if m.screen != browse {
		t.Fatal("stale warnings intercepted Escape after a failed refresh")
	}
}

func TestReportSelectionAndEvaluationDisplay(t *testing.T) {
	m, _ := newFlow(t, demo.Organization)
	sendFlow(m, tea.WindowSizeMsg{Width: 96, Height: 27}, flowKey('m'))
	require := func(parts ...string) {
		t.Helper()
		view := ansi.Strip(m.View().Content)
		for _, part := range parts {
			if !strings.Contains(view, part) {
				t.Fatalf("missing %q:\n%s", part, view)
			}
		}
	}
	require("› orbit/atlas", "critical", "private", "active", "2 matched", "5 checked")
	sendFlow(m, flowKey(tea.KeyDown))
	require("› orbit/relay", "high", "beta")
	sendFlow(m, flowKey(tea.KeyEscape), flowKey('i'))
	require("› FAIL", "PASS · evaluate FAIL", "BYPASS", "@mira")
	sendFlow(m, flowKey('j'))
	require("› PASS · evaluate FAIL", "@devon")
	sendFlow(m, flowKey(tea.KeyEnter))
	require("Release branches", "One approval required", "evaluate", "Require a pull request")
	sendFlow(m, flowKey(tea.KeyEscape), flowKey('f'))
	require("Signed commits", "2 of 4 pushes")
	sendFlow(m, flowKey(tea.KeyEnter))
	require("One commit has no verified signature.", "◆ Signed commits", "Protect main")
}

type ownerOnly struct{ *demo.Client }

func (c ownerOnly) Get(ctx context.Context, s rules.Scope, id int64) (rules.Ruleset, error) {
	if id == 106 && s != demo.Enterprise {
		return rules.Ruleset{}, errors.New("enterprise policy not found under organization")
	}
	return c.Client.Get(ctx, s, id)
}

func TestEnterpriseMatchesFromOrg(t *testing.T) {
	m, _ := newFlow(t, demo.Organization)
	m.client = ownerOnly{demo.New()}
	sendFlow(m, flowKey('j'), flowKey('m'))
	if m.screen != matches || m.report.targets.Owner != demo.Enterprise || m.reportCount() != 6 {
		t.Fatalf("expected enterprise inventory, got %d / %s", m.screen, m.problem)
	}
}

func TestSuiteMetadata(t *testing.T) {
	var s rules.Suite
	err := json.Unmarshal([]byte(`{"id":120,"rule_evaluations":[
        {"rule_type":"pull_request","metadata":{"pull_request":{"number":44,"user":{"login":"ava"},"reviews":[{"user":{"login":"lee"},"state":"approved"}]}}},
        {"rule_type":"required_status_checks","metadata":{"checks":[{"context":"CI - tests","state":"failure"}]}},
        {"rule_type":"deletion","metadata":null}
    ]}`), &s)
	if err != nil {
		t.Fatal(err)
	}
	view := ansi.Strip(strings.Join(suiteDetail(s, rules.Ruleset{}, 64), "\n"))
	for _, want := range []string{"PR #44", "@ava", "@lee", "approved", "CI - tests", "FAILURE"} {
		if !strings.Contains(view, want) {
			t.Fatalf("missing %q in %s", want, view)
		}
	}
}

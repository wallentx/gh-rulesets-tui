package tui

import (
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/wallentx/gh-rulesets-tui/internal/rules"
)

// Reports are loaded only on request. A child preserves its parent's page,
// selection and search so inspecting a push never reloads a repository scan.
type report struct {
	showWarnings   bool
	parent         *report
	previous       screen
	previousOffset int
	scope          rules.Scope
	policy         rules.Ruleset
	request        *reportRequest
	err            error
	index          int

	targets   rules.MatchReport
	filtered  []rules.Match
	query     string
	searching bool

	orgs         []rules.Organization
	period, page int
	focused      bool
	suites       rules.SuitePage
	suite        rules.Suite
}

type reportRequest struct{ cancel context.CancelFunc }
type reportResult struct {
	request *reportRequest
	targets rules.MatchReport
	orgs    []rules.Organization
	suites  rules.SuitePage
	suite   rules.Suite
	err     error
}

var periods = []string{"hour", "day", "week", "month"}

func (m *Model) openReport(mode screen, s rules.Scope, policy rules.Ruleset, suite rules.Suite) tea.Cmd {
	m.report = &report{parent: m.report, previous: m.screen, previousOffset: m.offset,
		scope: s, policy: policy, suite: suite, page: 1, period: 2}
	m.screen, m.offset = mode, 0
	if mode == evaluation && suite.Rules != nil {
		return nil
	}
	return m.fetchReport()
}

func (m *Model) cancelReport() {
	if m.report != nil && m.report.request != nil {
		m.report.request.cancel()
		m.report.request = nil
	}
}

func (m *Model) fetchReport() tea.Cmd {
	m.cancelReport()
	r := m.report
	r.err, r.index, m.offset = nil, 0, 0
	// Warnings belong to one response. Discard them before accepting keys
	// during a refresh, including when the next request fails.
	r.showWarnings = false
	r.targets.Warnings, r.suites.Warnings = nil, nil
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	req := &reportRequest{cancel}
	r.request = req
	mode, client, s, policy := m.screen, m.client, r.scope, r.policy
	period, page, id := periods[r.period], r.page, r.suite.ID
	var focusID int64
	if r.focused {
		focusID = policy.ID
	}
	return func() tea.Msg {
		defer cancel()
		out := reportResult{request: req}
		switch mode {
		case matches:
			out.targets, out.err = rules.MatchingRepositories(ctx, client, s, policy)
		case orgPicker:
			out.orgs, out.err = client.Organizations(ctx, s.Name, false)
		case insights:
			out.suites, out.err = rules.ReadSuites(ctx, client, s, period, page, focusID)
		case evaluation:
			out.suite, out.err = client.Suite(ctx, s, id)
		}
		return out
	}
}

func (m *Model) finishReport(msg reportResult) {
	r := m.report
	if r == nil || r.request != msg.request {
		return
	}
	r.request, r.err = nil, msg.err
	if msg.err != nil {
		return
	}
	switch m.screen {
	case matches:
		r.targets = msg.targets
		r.filter(r.query)
	case orgPicker:
		r.orgs = msg.orgs
	case insights:
		r.suites = msg.suites
	case evaluation:
		r.suite = msg.suite
	}
}

func (r *report) filter(value string) {
	r.query, r.index = value, 0
	r.filtered = r.filtered[:0]
	needle := strings.ToLower(strings.TrimSpace(value))
	for _, item := range r.targets.Matches {
		if needle == "" || strings.Contains(strings.ToLower(item.FullName), needle) {
			r.filtered = append(r.filtered, item)
		}
	}
}

func (m *Model) reportKey(key tea.KeyPressMsg) tea.Cmd {
	r, k := m.report, key.String()
	if r.searching {
		switch k {
		case "enter":
			r.searching = false
		case "esc":
			r.searching = false
			r.filter("")
			m.offset = 0
		default:
			return m.typeInput(key)
		}
		return nil
	}
	if len(r.warnings()) != 0 && (k == "w" || r.showWarnings && k == "esc") {
		r.showWarnings = !r.showWarnings
		m.offset = 0
		return nil
	}
	if k == "esc" || k == "q" {
		m.cancelReport()
		m.screen, m.offset, m.report = r.previous, r.previousOffset, r.parent
		return nil
	}
	if k == "r" {
		return m.fetchReport()
	}
	if r.request != nil {
		return nil
	}
	if r.showWarnings {
		m.scroll(k)
		return nil
	}
	if m.screen == insights {
		switch k {
		case "t":
			r.period = (r.period + 1) % len(periods)
			r.page = 1
			return m.fetchReport()
		case "f":
			if r.policy.ID == 0 {
				m.notice = "Select a ruleset first"
				return nil
			}
			r.focused = !r.focused
			return m.fetchReport()
		case "n", "right":
			if r.err == nil && r.suites.Scanned == rules.SuitePageSize {
				r.page++
				return m.fetchReport()
			}
		case "p", "left":
			if r.page > 1 {
				r.page--
				return m.fetchReport()
			}
		}
	}
	if r.err != nil || m.screen == evaluation {
		m.scroll(k)
		return nil
	}
	if m.screen == matches && k == "/" {
		m.prompt(search)
		m.screen = matches
		m.input.SetWidth(max(1, m.width-10))
		m.input.Placeholder = "Find a repository"
		m.input.SetValue(r.query)
		r.searching = true
		return nil
	}
	count := m.reportCount()
	if count == 0 {
		m.scroll(k)
		return nil
	}
	if k == "enter" || k == "i" {
		switch m.screen {
		case orgPicker:
			return m.openReport(insights, rules.Scope{Kind: "org", Name: r.orgs[r.index].Login}, r.policy, rules.Suite{})
		case matches:
			return m.openReport(insights, rules.Scope{Kind: "repo", Name: r.filtered[r.index].FullName}, r.policy, rules.Suite{})
		case insights:
			return m.openReport(evaluation, r.scope, r.policy, r.suites.Items[r.index])
		}
	}
	// For long values on narrow screens, scroll within the selected item
	// before moving on. Page keys always jump across items.
	h := m.bodyHeight() - 2
	if k == "down" || k == "j" {
		if len(m.reportItem(r.index, m.contentWidth()-2)) > m.offset+h {
			m.offset++
			return nil
		}
	} else if (k == "up" || k == "k") && m.offset > 0 {
		m.offset--
		return nil
	}
	next := move(k, r.index, max(1, h/3), count-1)
	if next != r.index || k == "home" || k == "g" {
		r.index, m.offset = next, 0
	}
	return nil
}

func (m *Model) reportCount() int {
	switch m.screen {
	case orgPicker:
		return len(m.report.orgs)
	case matches:
		return len(m.report.filtered)
	case insights:
		return len(m.report.suites.Items)
	}
	return 0
}

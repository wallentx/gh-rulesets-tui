package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/wallentx/gh-rulesets-tui/internal/rules"
)

func (m *Model) reportSubtitle(w int) string {
	r := m.report
	if r.searching {
		return m.input.View()
	}
	switch m.screen {
	case matches:
		return bright.Render("  "+clean(r.policy.Name)) + muted.Render("  ·  repository targets")
	case orgPicker:
		return muted.Render("  Select an organization to view rule insights")
	case insights:
		label := fmt.Sprintf("  %s  ·  page %d", periods[r.period], r.page)
		if r.focused {
			label += "  ·  " + clean(r.policy.Name)
		} else {
			label += "  ·  all rulesets"
		}
		return fit(lilac.Render(label), w)
	case evaluation:
		return lilac.Render(fmt.Sprintf("  Rule suite #%d", r.suite.ID))
	}
	return ""
}

func (m *Model) reportStatus() string {
	r := m.report
	if r.request != nil {
		return muted.Render("  Esc cancels the request")
	}
	if r.err != nil {
		return coral.Render("  Request failed · r retry")
	}
	if len(r.warnings()) != 0 {
		return gold.Render(fmt.Sprintf("  Partial results · w issues (%d)", len(r.warnings())))
	}
	switch m.screen {
	case matches:
		if r.query != "" {
			return mint.Render("  / " + clean(r.query))
		}
		return muted.Render(fmt.Sprintf("  %d matched · %d checked · visible repositories", len(r.targets.Matches), r.targets.Checked))
	case insights:
		if r.focused {
			return muted.Render(fmt.Sprintf("  %d of %d pushes on this page involve #%d · results are push-wide", len(r.suites.Items), r.suites.Scanned, r.policy.ID))
		}
		counts := map[string]int{}
		for _, s := range r.suites.Items {
			counts[s.Result]++
		}
		return muted.Render("  Page  ") + mint.Render(fmt.Sprintf("%d pass  ", counts["pass"])) + coral.Render(fmt.Sprintf("%d fail  ", counts["fail"])) + gold.Render(fmt.Sprintf("%d bypass", counts["bypass"]))
	case evaluation:
		return muted.Render("  Rule results include enforcement mode")
	default:
		return muted.Render("  GitHub reports insights by organization or repository")
	}
}

func (m *Model) reportKeys(w int) []string {
	r := m.report
	if r.searching {
		return []string{"enter accept", "esc clear"}
	}
	if r.request != nil {
		return []string{"esc cancel", "r restart"}
	}
	if r.showWarnings {
		return []string{"w back", "↕ scroll", "r retry"}
	}
	if r.err != nil {
		return []string{"esc back", "r retry", "↕ scroll"}
	}
	switch m.screen {
	case matches:
		if w < 52 {
			return []string{"↵ insights", "/ find", "esc back"}
		}
		return []string{"↑↓ move", "enter insights", "/ find", "r refresh", "esc back"}
	case insights:
		if w < 46 {
			return []string{"↵ view", "f focus", "t time", "n/p"}
		}
		if w < 66 {
			return []string{"↵ view", "f focus", "t time", "n/p pages", "esc back"}
		}
		return []string{"↵ details", "f focus", "t time", "n/p pages", "esc back", "r refresh", "↑↓ move"}
	case orgPicker:
		return []string{"↵ insights", "↑↓ move", "esc back"}
	default:
		return []string{"esc back", "↕ scroll", "r refresh"}
	}
}

func (r *report) warnings() []string {
	if r.targets.Warnings != nil {
		return r.targets.Warnings
	}
	return r.suites.Warnings
}

func (m *Model) reportDocument(w int) (string, []string, string) {
	r := m.report
	title := map[screen]string{matches: "Matching repos", insights: "Rule insights", orgPicker: "Organizations", evaluation: "Push details"}[m.screen]
	if r.request != nil {
		message := "Loading " + strings.ToLower(title) + "…"
		if r.focused {
			message = "Checking rule sources for this page…"
		}
		return title, wrap(muted.Render(message), w), ""
	}
	if r.err != nil {
		return title, wrap(coral.Render(clean(r.err.Error())), w), ""
	}
	if r.showWarnings {
		var rows []string
		for _, warning := range r.warnings() {
			rows = append(rows, wrap(gold.Render("! "+clean(warning)), w)...)
		}
		return "Incomplete results", rows, ""
	}
	if m.screen == evaluation {
		return title, suiteDetail(r.suite, r.policy, w), ""
	}
	count := m.reportCount()
	if count == 0 {
		text := "No matching repositories"
		switch {
		case len(r.warnings()) != 0:
			text = "No verified matches. Press w for details."
		case m.screen == orgPicker:
			text = "No visible organizations"
		case m.screen == insights && r.focused && r.suites.Scanned != 0:
			text = "This ruleset did not appear on this page."
		case m.screen == insights:
			text = "No pushes on this page for the selected period."
		case r.query != "":
			text = "No names match. Press / to change the search."
		}
		return title, wrap(muted.Render(text), w), ""
	}
	// Keep context above the selection when it fits. Formatting is bounded
	// by the terminal height, even for very large repository inventories.
	h := m.bodyHeight() - 2
	current := m.reportItem(r.index, w-2)
	current = current[min(m.offset, max(0, len(current)-1)):]
	var above [][]string
	space := min(h/2, h-len(current))
	for i := r.index - 1; i >= 0 && space > 0; i-- {
		item := m.reportItem(i, w-2)
		if m.screen == matches {
			item = append(item, "")
		}
		if len(item) > space {
			break
		}
		above = append(above, item)
		space -= len(item)
	}
	rows := make([]string, 0, h)
	for i := len(above) - 1; i >= 0; i-- {
		for _, line := range above[i] {
			rows = append(rows, "  "+line)
		}
	}
	for i := r.index; i < count && len(rows) < h; i++ {
		lines := current
		if i != r.index {
			lines = m.reportItem(i, w-2)
		}
		for j, line := range lines {
			marker := "  "
			if i == r.index {
				marker = mint.Render("│ ")
				if j == 0 {
					marker = mint.Bold(true).Render("› ")
				}
			}
			rows = append(rows, marker+line)
			if len(rows) == h {
				break
			}
		}
		if m.screen == matches && len(rows) < h {
			rows = append(rows, "")
		}
	}
	return title, rows, fmt.Sprintf("%d / %d", r.index+1, count)
}

func (m *Model) reportItem(i, w int) []string {
	r := m.report
	switch m.screen {
	case orgPicker:
		return wrap(bright.Render(clean(r.orgs[i].Login)), w)
	case matches:
		item := r.filtered[i]
		rows := wrap(bright.Render(clean(item.FullName)), w)
		rows = append(rows, evidenceRows("org · ", item.Organization, w)...)
		rows = append(rows, evidenceRows("", item.Repository, w)...)
		if len(item.Organization)+len(item.Repository) == 0 {
			rows = append(rows, muted.Render("Direct target"))
		}
		return rows
	default:
		s := r.suites.Items[i]
		rows := wrap(outcome(s)+"  "+bright.Render(clean(s.Repository))+"  "+clean(s.Ref), w)
		rows = append(rows, wrap(muted.Render(pushInfo(s)), w)...)
		if r.focused {
			for _, rule := range s.Rules {
				if rule.FromRuleset(r.policy.ID) {
					rows = append(rows, wrap(mint.Render("◆ ")+resultLabel(rule.Result)+"  "+muted.Render(clean(rule.Enforcement))+"  "+ruleName(rule.Type), w)...)
				}
			}
		}
		return rows
	}
}

func evidenceRows(prefix string, fields []rules.Evidence, w int) []string {
	var rows []string
	for _, e := range fields {
		marker := mint.Render("✓ ")
		if e.Exclusion {
			marker = muted.Render("Not excluded · ")
		}
		values := clean(strings.Join(e.Values, ", "))
		if len(e.Values) == 0 {
			values = "unset"
		}
		label := clean(prefix+e.Name) + " " + muted.Render("("+clean(e.Source)+")")
		rows = append(rows, wrap(marker+label+"  "+bright.Render(values), w)...)
	}
	return rows
}

func outcome(s rules.Suite) string {
	value := resultLabel(s.Result)
	if s.Evaluation != "" {
		value += muted.Render(" · evaluate ") + resultLabel(s.Evaluation)
	}
	return value
}

func resultLabel(result string) string {
	style := muted
	switch result {
	case "pass", "success":
		style = mint
	case "fail", "failure", "error":
		style = coral
	case "bypass", "pending":
		style = gold
	}
	return style.Bold(true).Render(strings.ToUpper(clean(result)))
}

func pushInfo(s rules.Suite) string {
	stamp := s.PushedAt
	if t, err := time.Parse(time.RFC3339, stamp); err == nil {
		stamp = t.UTC().Format("2006-01-02 15:04 UTC")
	}
	return clean(fmt.Sprintf("@%s  ·  %s  ·  #%d", s.Actor, stamp, s.ID))
}

func suiteDetail(s rules.Suite, policy rules.Ruleset, w int) []string {
	rows := wrap(outcome(s), w)
	rows = append(rows, wrap(bright.Render(clean(s.Repository+"  "+s.Ref)), w)...)
	rows = append(rows, wrap(muted.Render(pushInfo(s)), w)...)
	if len(s.Rules) == 0 {
		return append(rows, wrap(muted.Render("No individual evaluations returned."), w)...)
	}
	for _, rule := range s.Rules {
		source := rule.Source.Name
		if source == "" {
			source = human(rule.Source.Type)
		}
		if rule.Source.ID != 0 {
			source += fmt.Sprintf(" #%d", rule.Source.ID)
		}
		marker := ""
		if rule.FromRuleset(policy.ID) {
			marker = mint.Render("◆ ")
		}
		rows = append(rows, "")
		rows = append(rows, wrap(marker+bright.Render(clean(source)), w)...)
		rows = append(rows, wrap(resultLabel(rule.Result)+"  "+muted.Render(clean(rule.Enforcement))+"  "+ruleName(rule.Type), w)...)
		if rule.Details != "" {
			rows = append(rows, wrap(clean(rule.Details), w)...)
		}
		if rule.Metadata == nil {
			continue
		}
		if pr := rule.Metadata.PullRequest; pr != nil {
			label := fmt.Sprintf("PR #%d", pr.Number)
			if pr.User.Login != "" {
				label += "  ·  @" + clean(pr.User.Login)
			}
			rows = append(rows, wrap(lilac.Render(label), w)...)
			for _, review := range pr.Reviews {
				rows = append(rows, wrap(clean("  @"+review.User.Login+"  ·  "+review.State), w)...)
			}
		}
		for _, check := range rule.Metadata.Checks {
			rows = append(rows, wrap("  "+clean(check.Context)+"  ·  "+resultLabel(check.State), w)...)
		}
	}
	return rows
}

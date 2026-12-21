package tui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/wallentx/gh-rulesets-tui/internal/rules"
)

func state(enforcement string) lipgloss.Style {
	switch enforcement {
	case "active":
		return mint
	case "evaluate":
		return gold
	default:
		return muted
	}
}
func mark(enforcement string) string {
	switch enforcement {
	case "active":
		return "●"
	case "evaluate":
		return "◐"
	default:
		return "○"
	}
}

func (m *Model) listPage() int {
	n := m.bodyHeight() - 2
	if n < 6 {
		return n
	}
	return n / 2
}

func (m *Model) browser(w, h int) []string {
	if m.listing || m.listErr != nil || len(m.visible) == 0 {
		var rows []string
		switch {
		case m.listing:
			rows = []string{muted.Render("  Loading " + clean(m.scope.String()) + "…")}
		case m.listErr != nil:
			rows = wrap(coral.Render(clean(m.listErr.Error())), w-4)
		case m.query() != "":
			rows = []string{bright.Render("No matching rulesets"), muted.Render("Change the filter or press Esc.")}
		default:
			rows = []string{bright.Render("No rulesets yet"), mint.Render("n  Create a ruleset"), muted.Render("s  Switch scope")}
		}
		return panel("Rulesets", "", rows, w, h, true)
	}
	left := w
	if w >= 74 {
		left = min(47, w*42/100)
	}
	page := m.listPage()
	start := max(0, min(m.cursor-page/2, len(m.visible)-page))
	var rows []string
	for i := start; i < min(start+page, len(m.visible)); i++ {
		r := m.visible[i]
		marker := "  "
		if i == m.cursor {
			marker = "› "
		}
		if m.isPinned(r) {
			marker = "◆ "
		}
		name := clean(marker + r.Name)
		label := state(r.Enforcement).Render(mark(r.Enforcement))
		style := bright
		if i == m.cursor {
			style = selected
		}
		rows = append(rows, style.Render(pad(name, left-6))+" "+label)
		if h-2 >= 6 {
			source := clean(r.Target)
			if r.Inherited(m.scope) {
				source += "  ↑ " + clean(r.Source)
			}
			rows = append(rows, muted.Render("  "+source+"  ·  ")+state(r.Enforcement).Render(clean(r.Enforcement)))
		}
	}
	listing := panel("Rulesets", fmt.Sprintf("%d / %d", m.cursor+1, len(m.visible)), rows, left, h, true)
	if left == w {
		return listing
	}
	right := w - left - 1
	summary := m.detailRows(right-4, false)
	meta := fmt.Sprintf("#%d", m.selected().ID)
	if len(summary) > h-2 {
		summary[h-3] = lilac.Render("…  Enter to see all")
	}
	info := panel("Overview", meta, summary, right, h, false)
	for i, row := range info {
		listing[i] += " " + row
	}
	return listing
}

func wrap(line string, w int) []string {
	return strings.Split(ansi.Wrap(line, max(1, w), ""), "\n")
}

func (m *Model) detailRows(w int, raw bool) []string {
	if m.detailErr != nil {
		return wrap(coral.Render(clean(m.detailErr.Error())), w)
	}
	r, ok := m.cache[m.selected().ID]
	if !ok {
		return []string{muted.Render("Reading policy…")}
	}
	if raw {
		var b bytes.Buffer
		if err := json.Indent(&b, r.Payload, "", "  "); err != nil {
			return []string{coral.Render(clean(err.Error()))}
		}
		var rows []string
		for _, line := range strings.Split(b.String(), "\n") {
			line = clean(line)
			if label, rest, ok := strings.Cut(line, "\": "); ok {
				line = lilac.Render(label+"\"") + ": " + mint.Render(rest)
			}
			rows = append(rows, strings.Split(ansi.Hardwrap(line, max(w, 1), true), "\n")...)
		}
		return rows
	}
	return summary(r, m.scope, w)
}

type details struct {
	Conditions map[string]json.RawMessage `json:"conditions"`
	Rules      []struct {
		Type   string                     `json:"type"`
		Params map[string]json.RawMessage `json:"parameters"`
	} `json:"rules"`
	Bypass []struct {
		Type string      `json:"actor_type"`
		ID   json.Number `json:"actor_id"`
		Mode string      `json:"bypass_mode"`
	} `json:"bypass_actors"`
}

func summary(r rules.Ruleset, s rules.Scope, w int) []string {
	var d details
	rows := wrap(bright.Render(clean(r.Name)), w)
	add := func(line string) { rows = append(rows, wrap(line, w)...) }
	add(state(r.Enforcement).Render(mark(r.Enforcement)+" "+clean(r.Enforcement)) + muted.Render("  ·  "+clean(r.Target)))
	source := clean(r.SourceType + " / " + r.Source)
	if r.Inherited(s) {
		add(gold.Render("↑ " + source + " · inherited"))
	} else {
		add(muted.Render(source))
	}
	if r.UpdatedAt != "" {
		add(muted.Render("Updated " + clean(strings.Split(r.UpdatedAt, "T")[0])))
	}
	if err := json.Unmarshal(r.Payload, &d); err != nil {
		add(coral.Render("Press v for the complete JSON"))
		return rows
	}
	if len(d.Conditions) > 0 {
		rows = append(rows, "", lilac.Bold(true).Render("TARGETS"))
		for _, key := range sortedKeys(d.Conditions) {
			if key == "repository_property" {
				rows = append(rows, repositoryProperties(d.Conditions[key], w)...)
				continue
			}
			var patterns struct{ Include, Exclude []string }
			if json.Unmarshal(d.Conditions[key], &patterns) == nil && len(patterns.Include) > 0 {
				add(muted.Render(human(key)+"  ") + bright.Render(clean(strings.Join(patterns.Include, ", "))))
				if len(patterns.Exclude) > 0 {
					add(muted.Render("Except  ") + clean(strings.Join(patterns.Exclude, ", ")))
				}
			} else {
				add(muted.Render(human(key)+"  ") + clean(string(d.Conditions[key])))
			}
		}
	}
	rows = append(rows, "", lilac.Bold(true).Render(fmt.Sprintf("RULES  %d", len(d.Rules))))
	for _, rule := range d.Rules {
		add(mint.Render("✓ ") + bright.Render(ruleName(rule.Type)))
		for _, key := range sortedKeys(rule.Params) {
			value := string(rule.Params[key])
			if key == "required_status_checks" {
				var checks []struct{ Context string }
				if json.Unmarshal(rule.Params[key], &checks) == nil {
					var names []string
					for _, check := range checks {
						names = append(names, check.Context)
					}
					value = strings.Join(names, ", ")
				}
			}
			add(muted.Render("  "+human(key)+"  ") + clean(value))
		}
	}
	rows = append(rows, "", lilac.Bold(true).Render("BYPASS"))
	switch {
	case d.Bypass == nil:
		add(muted.Render("Not returned by GitHub"))
	case len(d.Bypass) == 0:
		add(muted.Render("No bypass actors"))
	default:
		for _, a := range d.Bypass {
			actor := a.Type
			if a.ID != "" {
				actor += " #" + a.ID.String()
			}
			add(bright.Render(clean(actor)) + muted.Render("  ·  "+human(a.Mode)))
		}
	}
	return rows
}

func repositoryProperties(raw json.RawMessage, width int) []string {
	rows := wrap(bright.Render("Repository properties"), width)
	var filters rules.PropertyFilters
	if json.Unmarshal(raw, &filters) != nil || (filters.Include == nil && filters.Exclude == nil) {
		return append(rows, wrap(muted.Render("Press v for property details"), width)...)
	}
	if len(filters.Include)+len(filters.Exclude) == 0 {
		return append(rows, muted.Render("  No property filters"))
	}

	groups := []struct {
		heading string
		items   []rules.PropertyFilter
	}{
		{mint.Render("+ Include") + muted.Render(" · match all"), filters.Include},
		{coral.Render("− Exclude") + muted.Render(" · match any"), filters.Exclude},
	}
	// Align short names without letting one long property crowd out the values.
	nameWidth := 0
	for _, group := range groups {
		for _, p := range group.items {
			nameWidth = max(nameWidth, min(width/3, lipgloss.Width(clean(p.Name))))
		}
	}
	for _, group := range groups {
		if len(group.items) == 0 {
			continue
		}
		rows = append(rows, group.heading)
		for _, p := range group.items {
			if p.Source == "" {
				p.Source = "custom"
			}
			name := clean(p.Name)
			gap := strings.Repeat(" ", max(1, nameWidth-lipgloss.Width(name)+1))
			label := bright.Render(name) + gap + muted.Render("("+clean(p.Source)+")")
			values := clean(strings.Join(p.Values, ", "))
			if values == "" {
				values = muted.Render("—")
			}
			line := "  " + label + "  " + values
			if lipgloss.Width(line) <= width {
				rows = append(rows, line)
				continue
			}
			for _, part := range wrap(label, width-2) {
				rows = append(rows, "  "+part)
			}
			for _, part := range wrap(values, width-4) {
				rows = append(rows, "    "+part)
			}
		}
	}
	return rows
}

func sortedKeys(fields map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

func human(s string) string {
	s = clean(strings.ReplaceAll(s, "_", " "))
	if s == "" {
		return s
	}
	r := []rune(s)
	return strings.ToUpper(string(r[0])) + string(r[1:])
}

func ruleName(name string) string {
	switch name {
	case "deletion":
		return "Restrict deletions"
	case "creation":
		return "Restrict creations"
	case "update":
		return "Restrict updates"
	case "non_fast_forward":
		return "Block force pushes"
	case "required_linear_history":
		return "Require linear history"
	case "required_signatures":
		return "Require signed commits"
	case "pull_request":
		return "Require a pull request"
	case "required_status_checks":
		return "Require status checks"
	default:
		return human(name)
	}
}

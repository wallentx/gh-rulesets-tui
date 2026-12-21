package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

type documentPage struct {
	title string
	rows  []string
	meta  string
	mode  screen
}

func scrollKey(key string) bool {
	switch key {
	case "up", "down", "k", "j", "pgdown", "pgup", "ctrl+u", "ctrl+d", "home", "end", "g", "G":
		return true
	}
	return false
}

func (m *Model) document(w int) (string, []string, string) {
	// Report lists render only the current viewport and must move with the selection.
	if m.report != nil {
		return m.reportDocument(w)
	}
	if m.page == nil || m.page.mode != m.screen {
		title, rows, meta := m.buildDocument(w)
		m.page = &documentPage{title, rows, meta, m.screen}
	}
	return m.page.title, m.page.rows, m.page.meta
}

func (m *Model) buildDocument(w int) (string, []string, string) {
	switch m.screen {
	case inspect:
		title := "Policy"
		if m.raw {
			title = "API JSON"
		}
		return title, m.detailRows(w, m.raw), fmt.Sprintf("#%d", m.selected().ID)
	case help:
		var rows []string
		for _, entry := range shortcuts {
			if entry[1] == "" {
				rows = append(rows, lilac.Bold(true).Render(entry[0]))
				continue
			}
			rows = append(rows, wrap(mint.Render(pad(entry[0], 13))+entry[1], w)...)
		}
		return "Shortcuts", rows, "?"
	case invalidJSON:
		rows := wrap(coral.Render(clean(m.problem)), w)
		rows = append(rows, wrap("Enter reopens your JSON. Esc returns to the previous form.", w)...)
		return "Invalid draft", rows, ""
	default:
		return m.diffRows(w)
	}
}

func (m *Model) diffRows(w int) (string, []string, string) {
	var rows []string
	title := "Review changes"
	if m.screen == compare {
		title = "Compare"
		a, b := m.pin.policy, m.cache[m.selected().ID]
		rows = append(rows, wrap(coral.Render("− "+clean(a.Name+"  ·  "+m.pin.scope.String())), w)...)
		rows = append(rows, wrap(mint.Render("+ "+clean(b.Name+"  ·  "+m.scope.String())), w)...)
		rows = append(rows, "")
	} else {
		destination := m.host
		if m.offline {
			destination = "Demo"
		}
		destination += " / " + m.original.scope.String()
		if id := m.original.policy.ID; id != 0 {
			destination += fmt.Sprintf(" / #%d", id)
		}
		rows = append(rows, wrap(bright.Render(clean(destination)), w)...)
		rows = append(rows, "")
	}
	if m.problem != "" {
		rows = append(rows, wrap(coral.Render("! "+clean(m.problem)), w)...)
	}
	if len(m.diff) == 0 {
		rows = append(rows, mint.Render("No policy differences"))
	}
	plus, minus := 0, 0
	for _, line := range m.diff {
		style := muted
		switch {
		case strings.HasPrefix(line, "+ "):
			style = mint
			plus++
		case strings.HasPrefix(line, "- "):
			style = coral
			minus++
		}
		for _, part := range strings.Split(ansi.Hardwrap(clean(line), max(1, w), true), "\n") {
			rows = append(rows, style.Render(part))
		}
	}
	return fmt.Sprintf("%s  +%d −%d", title, plus, minus), rows, ""
}

var shortcuts = [][2]string{
	{"BROWSE", ""},
	{"↑↓  j/k", "Move selection or scroll a document"},
	{"PgUp/PgDn", "Move by a page · g/G jumps to top/bottom"},
	{"enter", "Open the complete policy overview"},
	{"v", "View API JSON or switch back to the overview"},
	{"/", "Filter by name, state, source or target"},
	{"s", "Switch scope · Tab cycles recent scopes"},
	{"o", "Open an inherited policy at its owning scope"},
	{"r", "Refresh list and cached details"},
	{"esc", "Clear filter, then pinned snapshot"},
	{"q", "Quit from list · Ctrl+C exits from any idle view"},
	{"REPORTS", ""},
	{"m", "List matching repositories and property values"},
	{"i", "Read push insights for the current scope"},
	{"enter", "Open repository insights or a push’s evaluations"},
	{"t / n / p", "Change period / next page / previous page"},
	{"f", "Check page for selected ruleset (up to 12 reads)"},
	{"COMPARE", ""},
	{"space", "Pin or unpin the selected policy"},
	{"c", "Compare with pin, including across scopes"},
	{"EDIT", ""},
	{"n / e", "New policy / edit a policy at its source"},
	{"↑↓  tab", "Move field · ←→ or Space changes a choice"},
	{"ctrl+u", "Clear text before the cursor"},
	{"ctrl+e", "Edit full JSON in your terminal editor"},
	{"ctrl+s", "Review changes · y applies only from review"},
	{"esc", "Back to form from review · discard from form"},
}

package tui

import (
	"fmt"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func ink(hex string) lipgloss.Style { return lipgloss.NewStyle().Foreground(lipgloss.Color(hex)) }

var (
	mint     = ink("#5DE4C7")
	lilac    = ink("#B4A1FF")
	bright   = ink("#E3EAF5").Bold(true)
	muted    = ink("#8B99B0")
	faint    = ink("#45566F")
	gold     = ink("#FFCA7A")
	coral    = ink("#FF8498")
	selected = bright.Background(lipgloss.Color("#24344B"))
	brand    = ink("#122339").Background(lipgloss.Color("#5DE4C7")).Bold(true)
)

// Remote names, gh diagnostics and JSON strings are untrusted terminal text.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return ' '
		}
		return r
	}, s)
}

func fit(line string, width int) string {
	if width <= 0 {
		return ""
	}
	return ansi.Truncate(line, width, "…")
}
func pad(line string, width int) string {
	line = fit(line, width)
	return line + strings.Repeat(" ", max(0, width-lipgloss.Width(line)))
}
func sides(left, right string, width int) string {
	spare := width - lipgloss.Width(right)
	if spare < 10 {
		return fit(left, width)
	}
	return pad(left, spare-1) + " " + right
}

func panel(title, meta string, lines []string, w, h int, focus bool) []string {
	edge, heading := faint, lilac
	if focus {
		edge, heading = lilac, mint
	}
	left := edge.Render("╭─ ") + heading.Bold(true).Render(fit(title, w-8)) + edge.Render(" ")
	right := edge.Render("─╮")
	if meta != "" && lipgloss.Width(left)+lipgloss.Width(meta)+6 <= w {
		right = " " + muted.Render(meta) + " " + right
	}
	border := edge.Render("│")
	rows := []string{left + edge.Render(strings.Repeat("─", max(0, w-lipgloss.Width(left+right)))) + right}
	for i := 0; i < h-2; i++ {
		line := ""
		if i < len(lines) {
			line = lines[i]
		}
		rows = append(rows, border+" "+pad(line, w-4)+" "+border)
	}
	return append(rows, edge.Render("╰"+strings.Repeat("─", w-2)+"╯"))
}

func (m *Model) contentWidth() int { return max(1, m.width-6) }
func (m *Model) bodyHeight() int   { return max(4, m.height-5) }
func (m *Model) fitsScreen() bool  { return m.width >= 32 && m.height >= 10 }

func (m *Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	return v
}

func (m *Model) render() string {
	if !m.fitsScreen() {
		return fit("Resize to 32×10 · Ctrl+C quits", m.width)
	}
	w, h := m.width-2, m.bodyHeight()
	host := muted.Render(clean(m.host))
	if m.offline {
		host = gold.Bold(true).Render("◇ DEMO")
	}
	heading := brand.Render(" ◈ RULESETS ")
	scope := m.scope
	if m.report != nil {
		scope = m.report.scope
		if m.screen == matches && m.report.targets.Owner.Kind != "" {
			scope = m.report.targets.Owner
		}
	}
	if scope.Kind != "" {
		heading += "  " + lilac.Bold(true).Render(strings.ToUpper(scope.Kind)) + " " + bright.Render(clean(scope.Name))
	}
	lines := []string{sides(heading, host, w), m.subtitle(w)}
	var body []string
	switch m.screen {
	case browse, search:
		body = m.browser(w, h)
	case edit:
		title := "New ruleset"
		if m.original.policy.ID != 0 {
			title = fmt.Sprintf("Edit #%d", m.original.policy.ID)
		}
		fields := m.draft.View(w-4, h-2)
		body = panel(title, "Guided editor", strings.Split(fields, "\n"), w, h, true)
	case switchScope:
		body = panel("Switch scope", "", m.scopePicker(w-4), w, h, true)
	default:
		title, rows, meta := m.document(w - 4)
		start := max(0, min(m.offset, len(rows)-h+2))
		if m.report != nil && m.reportCount() != 0 && !m.report.showWarnings && m.report.err == nil {
			start = 0
		} else if len(rows) > h-2 {
			meta = fmt.Sprintf("%d–%d / %d", start+1, start+h-2, len(rows))
		}
		body = panel(title, meta, rows[start:], w, h, true)
	}
	lines = append(lines, body...)
	lines = append(lines, m.status(w), m.shortcuts(w), faint.Render(strings.Repeat("─", w)))
	for i, line := range lines {
		lines[i] = " " + fit(line, w)
	}
	return strings.Join(lines, "\n")
}

func (m *Model) subtitle(w int) string {
	if m.report != nil {
		return m.reportSubtitle(w)
	}
	switch m.screen {
	case edit:
		return muted.Render("  Draft   ›   Review   ›   Confirm")
	case review:
		action := "CREATE"
		if m.original.policy.ID > 0 {
			action = fmt.Sprintf("UPDATE #%d", m.original.policy.ID)
		}
		return gold.Bold(true).Render("  "+action+"  ") + bright.Render(clean(m.scope.String()))
	case switchScope:
		return muted.Render("  Choose a repository, organization or enterprise")
	case compare:
		return lilac.Render("  Pinned snapshot  →  Current selection")
	case help:
		return muted.Render("  Keyboard shortcuts")
	case invalidJSON:
		return coral.Render("  JSON needs attention")
	case search:
		return m.input.View()
	}
	if m.listing {
		return muted.Render("  Fetching rulesets…")
	}
	if m.listErr != nil {
		return coral.Render("  Unable to list rulesets")
	}
	if m.filter != "" {
		return mint.Render("  / ") + bright.Render(clean(m.filter)) + muted.Render(fmt.Sprintf("  ·  %d matches", len(m.visible)))
	}
	counts := map[string]int{}
	for _, r := range m.items {
		counts[r.Enforcement]++
	}
	labels := []string{}
	for _, name := range []string{"active", "evaluate", "disabled"} {
		if n := counts[name]; n != 0 {
			labels = append(labels, state(name).Render(fmt.Sprintf("%s %d %s", mark(name), n, name)))
		}
	}
	if len(labels) == 0 {
		return ""
	}
	return fit("  "+strings.Join(labels, "    "), w)
}

func (m *Model) status(w int) string {
	switch {
	case m.saving:
		return gold.Render("  Saving…")
	case m.problem != "":
		return coral.Render(fit("! "+clean(m.problem), w))
	case m.notice != "":
		return mint.Render("  " + clean(m.notice))
	case m.report != nil:
		return m.reportStatus()
	case m.screen == review:
		if m.offline {
			return gold.Render("  Apply to demo data only?")
		}
		return gold.Bold(true).Render("  Apply to GitHub?  ") + bright.Render(clean(m.host+" / "+m.scope.String()))
	case m.screen == search:
		return muted.Render("  Filter by name, source, target or enforcement")
	case m.screen == edit:
		return muted.Render("  Ctrl+E opens the complete policy in your editor")
	case m.screen == switchScope:
		return muted.Render("  Tab cycles through recent scopes")
	case m.screen == compare:
		return muted.Render("  Changes in writable fields · bypass actors may be hidden by GitHub")
	case m.pinRequest != nil:
		return lilac.Render(" ◇ Pinning " + clean(m.pinRequest.item.Name) + "…")
	case (m.screen == inspect || m.screen == browse) && m.selected().Inherited(m.scope) && m.pin == nil:
		return gold.Render(" ↑ Inherited  o owner  m repos  i insights")
	case m.screen == inspect:
		return muted.Render("  m matches   i insights   ↑↓ scroll")
	case m.screen == help:
		return muted.Render("  Use ↑↓ or PgUp/PgDn to scroll")
	case m.pin != nil:
		return lilac.Render(" ◆ ") + bright.Render(clean(m.pin.policy.Name)) + muted.Render("  ·  c compare  ·  esc clear")
	case m.filter != "":
		return muted.Render("  esc clears filter")
	case m.listErr != nil:
		return muted.Render("  r retry   s change scope")
	case w < 60:
		return muted.Render(" m repos  i insights  s scope")
	default:
		return muted.Render("  m matching repos  ·  i insights  ·  Space pin  ·  s scope  ·  r refresh")
	}
}

func (m *Model) shortcuts(w int) string {
	var values []string
	switch m.screen {
	case matches, orgPicker, insights, evaluation:
		values = m.reportKeys(w)
	case browse:
		values = []string{"↕ move", "enter view", "/ filter", "n new", "e edit", "? help", "q quit"}
		if w < 65 {
			values = []string{"↵ view", "n new", "e edit", "s scope", "? help", "q quit"}
		}
		if w < 46 {
			values = []string{"↵ view", "n new", "? help", "q quit"}
		}
	case search, switchScope:
		values = []string{"enter accept", "esc cancel"}
	case inspect:
		values = []string{"v JSON", "e edit", "space pin", "c compare", "esc back"}
	case review:
		if m.saving {
			return ""
		}
		values = []string{"y confirm", "esc edit", "↕ scroll"}
	case edit:
		if w < 61 {
			values = []string{"^S review", "^E JSON", "esc cancel"}
		} else {
			values = strings.Split(m.draft.Help(), "  ")
		}
	case invalidJSON:
		values = []string{"enter fix JSON", "esc use form"}
	default:
		values = []string{"esc back", "↕ scroll", "g top", "G end"}
	}
	for i, pair := range values {
		key, desc, _ := strings.Cut(pair, " ")
		values[i] = mint.Bold(true).Render(key) + " " + muted.Render(desc)
	}
	return fit(" "+strings.Join(values, "  "), w)
}

func (m *Model) scopePicker(w int) []string {
	rows := []string{m.input.View(), "", mint.Render("repo:") + bright.Render("owner/name"), mint.Render("org:") + bright.Render("name"), mint.Render("enterprise:") + bright.Render("slug")}
	if len(m.recent) > 0 {
		rows = append(rows, "", lilac.Render("RECENT"))
		for i, s := range m.recent {
			row := muted.Render("  " + s.String())
			if i == m.suggestion {
				row = selected.Render(pad("› "+s.String(), w))
			}
			rows = append(rows, row)
		}
	}
	return rows
}

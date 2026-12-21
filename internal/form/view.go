package form

import (
	"strings"

	"charm.land/lipgloss/v2"
)

var (
	mint     = lipgloss.NewStyle().Foreground(lipgloss.Color("#5DE4C7"))
	accent   = lipgloss.NewStyle().Foreground(lipgloss.Color("#B4A1FF")).Bold(true)
	subtle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#8B99B0"))
	normal   = lipgloss.NewStyle().Foreground(lipgloss.Color("#E3EAF5"))
	selected = mint.Bold(true).Background(lipgloss.Color("#24344B"))
)

func (m *Model) Help() string {
	return "↑↓ move  ←→ change  ctrl+s review  ctrl+e JSON  esc cancel"
}

func (m *Model) hint() string {
	switch m.fields[m.cursor].id {
	case "name":
		return "Type to edit  ·  Ctrl+U clears the text before the cursor"
	case "organization_name.include", "organization_name.exclude":
		return "Separate organization names with spaces  ·  ~ALL includes every organization"
	case "repository_name.include", "repository_name.exclude":
		return "Separate repository names with spaces  ·  ~ALL includes every repository"
	case "ref_name.include", "ref_name.exclude":
		if m.target == "tag" {
			return "Separate refs with spaces  ·  refs/tags/v*  ~ALL"
		}
		return "Separate refs with spaces  ·  refs/heads/main  ~DEFAULT_BRANCH  ~ALL"
	case "pull_request":
		return "0 requires a pull request with no approvals. Off removes the entire rule."
	case "enforcement":
		return "Disabled saves a draft. Evaluate tracks violations where supported."
	case "target":
		return "Switching to tag selects all tags by default. Edit the refs below."
	default:
		return "Space toggles this rule  ·  Ctrl+E edits all settings as JSON"
	}
}

func (f field) display(active bool, width int) string {
	if f.input != nil {
		if active {
			t := *f.input
			t.SetWidth(max(1, width-1))
			// Recompute horizontal scrolling after a terminal resize.
			t.CursorEnd()
			t.SetCursor(f.input.Position())
			return t.View()
		}
		if f.value == "" {
			return subtle.Render("—")
		}
		return normal.Render(f.value)
	}
	value := clean(f.value)
	switch value {
	case "on":
		return mint.Render("✓ on")
	case "off":
		return subtle.Render("○ off")
	}
	if f.id == "pull_request" {
		if value == "1" {
			value += " approval"
		} else {
			value += " approvals"
		}
	}
	if active {
		return mint.Render("‹ " + value + " ›")
	}
	return normal.Render(value)
}

func (m *Model) View(width, height int) string {
	if width < 1 || height < 1 {
		return ""
	}
	fields := m.visible()
	header := height >= len(fields)+5
	showHint := height >= 4
	labelWidth := min(22, width/2)
	trim := lipgloss.NewStyle().MaxWidth(width).Render
	var lines []string
	if header {
		lines = append(lines, trim(accent.Render("  POLICY")+"  "+subtle.Render(clean(m.target))))
	}
	focusLine := 0
	for i, f := range fields {
		if header && f.id == "deletion" {
			lines = append(lines, "", trim(accent.Render("  PROTECTIONS")))
		}
		active := i == m.cursor
		prefix, style := "  ", subtle
		if active {
			prefix, style = "› ", selected
			focusLine = len(lines)
		}
		label := style.Width(labelWidth).MaxWidth(labelWidth).Inline(true).Render(prefix + f.label)
		// Inline suppresses Lip Gloss padding, so align values explicitly.
		padding := strings.Repeat(" ", max(1, labelWidth-lipgloss.Width(label)+1))
		lines = append(lines, trim(label+padding+f.display(active, width-labelWidth-1)))
	}
	rows := height
	if showHint {
		rows--
	}
	start := max(0, focusLine-rows+1)
	lines = lines[start:min(len(lines), start+rows)]
	if showHint {
		if len(lines) < rows {
			lines = append(lines, "")
		}
		lines = append(lines, trim(subtle.Render("  "+m.hint())))
	}
	return strings.Join(lines, "\n")
}

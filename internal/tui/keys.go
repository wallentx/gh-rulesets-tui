package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/wallentx/gh-rulesets-tui/internal/rules"
)

func (m *Model) handleKey(key tea.KeyPressMsg) tea.Cmd {
	k := key.String()
	m.notice, m.pending = "", ""
	if m.screen != invalidJSON && m.screen != review {
		m.problem = ""
	}
	if m.report != nil {
		return m.reportKey(key)
	}
	if (m.screen == browse || m.screen == inspect) && k == "i" {
		mode := insights
		if m.scope.Kind == "enterprise" {
			mode = orgPicker
		}
		return m.openReport(mode, m.scope, m.selected(), rules.Suite{})
	}
	switch m.screen {
	case search, switchScope:
		return m.inputKey(key)
	case edit:
		return m.formKey(key)
	case invalidJSON:
		if k == "enter" {
			return m.openEditor(m.proposed)
		}
		if k == "esc" {
			m.screen, m.problem = edit, ""
		}
		return nil
	case review:
		switch k {
		case "y":
			if !key.IsRepeat && m.fitsScreen() {
				return m.save()
			}
		case "esc", "n":
			m.screen, m.problem = edit, ""
		default:
			m.scroll(k)
		}
		return nil
	case inspect, compare, help:
		if k == "esc" || k == "q" || k == "enter" || k == "?" {
			m.screen, m.offset = browse, 0
			return nil
		}
		if m.screen == inspect {
			switch k {
			case "v":
				m.raw = !m.raw
				m.offset = 0
				return nil
			case "e", " ", "space", "c", "o", "m":
				return m.policyAction(k)
			}
		}
		m.scroll(k)
		return nil
	}
	switch k {
	case "q":
		return tea.Quit
	case "?":
		m.screen, m.offset = help, 0
	case "s":
		m.prompt(switchScope)
	case "/":
		m.prompt(search)
	case "esc":
		if m.filter != "" {
			m.filter = ""
			return m.applyFilter("", m.selected().ID)
		}
		m.clearPin()
	case "r":
		return m.load(m.scope, m.selected().ID)
	case "n":
		m.startEdit(snapshot{scope: m.scope})
	case "enter", "right", "v":
		if m.selected().ID != 0 {
			m.screen, m.raw, m.offset = inspect, k == "v", 0
		}
	case "e", " ", "space", "c", "o", "m":
		return m.policyAction(k)
	case "j", "down", "k", "up", "pgup", "pgdown", "home", "end", "g", "G":
		old := m.cursor
		m.cursor = move(k, m.cursor, m.listPage(), len(m.visible)-1)
		if old != m.cursor {
			return m.preview()
		}
	}
	return nil
}

func (m *Model) policyAction(k string) tea.Cmd {
	item := m.selected()
	if item.ID == 0 {
		return nil
	}
	togglePin := k == " " || k == "space"
	if togglePin && m.isPinned(item) {
		m.clearPin()
		return nil
	}
	newPin := togglePin || (k == "c" && m.pin == nil && m.pinRequest == nil)
	if newPin && m.previewRequest != nil {
		m.clearPin()
		m.pinRequest = m.previewRequest
		return nil
	}
	detail, ok := m.cache[item.ID]
	if !ok || (k == "c" && m.pinRequest != nil) {
		if m.detailErr != nil {
			m.problem = "Press r in the list to retry loading this policy"
		} else {
			m.pending, m.notice = k, "Loading policy…"
		}
		return nil
	}
	if k == "m" {
		return m.openReport(matches, m.scope, detail, rules.Suite{})
	}
	data, err := rules.Writable(detail.Payload)
	if err != nil {
		m.problem = err.Error()
		return nil
	}
	selected := snapshot{m.scope, detail, data}
	switch k {
	case "o":
		if !detail.Inherited(m.scope) {
			m.notice = "Already at the owning scope"
			return nil
		}
		owner, err := detail.Owner(m.scope)
		if err != nil {
			m.problem = "Cannot identify owner · switch scope with s"
			return nil
		}
		m.screen, m.filter = browse, ""
		return m.load(owner, detail.ID)
	case "e":
		if item.Inherited(m.scope) || detail.Inherited(m.scope) {
			m.problem = "Inherited · press o to open " + detail.Source
			return nil
		}
		m.startEdit(selected)
	case " ", "space":
		m.clearPin()
		m.pin = &selected
	case "c":
		if m.pin == nil {
			m.pin = &selected
			m.notice = "Pinned · select a second policy and press c"
			return nil
		}
		m.diff = rules.Diff(m.pin.data, data)
		m.screen, m.offset = compare, 0
	}
	return nil
}

func (m *Model) isPinned(r rules.Ruleset) bool {
	if req := m.pinRequest; req != nil {
		return req.scope == m.scope && req.item.ID == r.ID
	}
	return m.pin != nil && m.pin.scope == m.scope && m.pin.policy.ID == r.ID
}

func move(key string, position, page, limit int) int {
	switch key {
	case "up", "k":
		position--
	case "down", "j":
		position++
	case "pgup", "ctrl+u":
		position -= page
	case "pgdown", "ctrl+d", "space", " ":
		position += page
	case "g", "home":
		position = 0
	case "G", "end":
		position = limit
	}
	return max(0, min(limit, position))
}

func (m *Model) scroll(key string) {
	_, body, _ := m.document(m.contentWidth())
	height := m.bodyHeight() - 2
	m.offset = move(key, m.offset, height, len(body)-height)
}

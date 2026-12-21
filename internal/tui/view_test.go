package tui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/wallentx/gh-rulesets-tui/internal/demo"
	"github.com/wallentx/gh-rulesets-tui/internal/rules"
)

func TestScreenBounds(t *testing.T) {
	m, _ := newFlow(t, demo.Repository)
	check := func() {
		t.Helper()
		for _, sz := range [][2]int{{120, 35}, {80, 24}, {70, 14}, {39, 18}, {32, 10}, {8, 3}} {
			w, h := sz[0], sz[1]
			sendFlow(m, tea.WindowSizeMsg{Width: w, Height: h})
			view := m.View()
			lines := strings.Split(view.Content, "\n")
			if !view.AltScreen || len(lines) > h {
				t.Fatalf("view %d, %dx%d: %d lines", m.screen, w, h, len(lines))
			}
			for _, line := range lines {
				if ansi.StringWidth(line) > w {
					t.Fatalf("view %d wider than %d: %q", m.screen, w, ansi.Strip(line))
				}
			}
		}
	}
	check()
	for _, k := range []rune{'?', tea.KeyEscape, 's', tea.KeyEscape, '/', tea.KeyEscape, 'v', 'v', tea.KeyEscape, ' ', 'j', 'c', tea.KeyEscape, 'n'} {
		sendFlow(m, flowKey(k))
		check()
	}
	sendFlow(m, flowCtrl('s'))
	check()
}

func TestBrowserPreviewAndCompactLayout(t *testing.T) {
	m, _ := newFlow(t, demo.Repository)
	wide := ansi.Strip(m.View().Content)
	for _, label := range []string{"Protect main", "DEMO", "Overview", "Block force pushes", "~DEFAULT_BRANCH"} {
		if !strings.Contains(wide, label) {
			t.Errorf("missing %s in %s", label, wide)
		}
	}
	sendFlow(m, tea.WindowSizeMsg{Width: 40, Height: 20})
	narrow := ansi.Strip(m.View().Content)
	if !strings.Contains(narrow, "Protect main") || strings.Contains(narrow, "Overview") {
		t.Fatal(narrow)
	}
	sendFlow(m, flowKey(tea.KeyEnter))
	if !strings.Contains(ansi.Strip(m.View().Content), "Restrict deletions") {
		t.Fatal("compact layout did not open summary")
	}
}

func TestDiagnosticsDoNotControlTerminal(t *testing.T) {
	m, _ := newFlow(t, demo.Repository)
	m.listErr = errors.New("\x1b[2J\x1b]52;c;xyz\x07\n\u202edetails")
	view := m.View().Content
	if strings.Contains(view, "\x1b[2J") || strings.ContainsAny(view, "\a\u202e") || !strings.Contains(view, "details") {
		t.Fatal("unsafe diagnostic")
	}
}

func TestPendingActionAndOwnerNavigation(t *testing.T) {
	m, c := newFlow(t, demo.Repository)
	_, detail := m.Update(flowKey('j'))
	sendFlow(m, flowKey('e'))
	runFlow(m, detail)
	if m.screen != edit || m.original.policy.ID != m.selected().ID {
		t.Fatal("edit was lost while reading the selection")
	}
	sendFlow(m, flowKey(tea.KeyEscape), flowKey('G'))
	current := m.selected()
	sendFlow(m, flowKey('o'))
	if m.scope != demo.Enterprise || m.selected().ID != current.ID || c.writes != 0 {
		t.Fatal("did not follow inherited rule to enterprise")
	}
	sendFlow(m, flowKey('e'))
	if m.screen != edit {
		t.Fatal("owning scope should allow editing")
	}
}

func TestAdvancedEditorValidation(t *testing.T) {
	m, c := newFlow(t, demo.Repository)
	sendFlow(m, flowKey('n'), edited{data: []byte("{invalid")})
	if m.screen != invalidJSON || string(m.proposed) != "{invalid" {
		t.Fatal("invalid JSON draft lost")
	}
	sendFlow(m, edited{data: rules.Template(m.scope)})
	if m.screen != review || c.writes != 0 {
		t.Fatal("JSON editor skipped review")
	}
}

func BenchmarkBrowse(b *testing.B) {
	m := New(demo.New(), demo.Repository, "", true)
	defer m.Close()
	runFlow(m, m.Init())
	sendFlow(m, tea.WindowSizeMsg{Width: 100, Height: 30})
	for b.Loop() {
		_ = m.View()
	}
}

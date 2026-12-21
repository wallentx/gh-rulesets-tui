//go:build linux

package tui

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/wallentx/gh-rulesets-tui/internal/demo"
)

// The clipboard package looks up its external helper at process startup.
// Exercise the real Bubbles command and its private reply without reading
// or changing the developer's clipboard.
func TestClipboardPaste(t *testing.T) {
	if os.Getenv("RULESETS_FAKE_CLIPBOARD") != "1" {
		dir := t.TempDir()
		shell, err := exec.LookPath("sh")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "xclip"), []byte("#!"+shell+"\nprintf %s \"$RULESETS_PASTE_TEXT\"\n"), 0700); err != nil {
			t.Fatal(err)
		}
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestClipboardPaste$")
		cmd.Env = append(os.Environ(), "PATH="+dir, "RULESETS_FAKE_CLIPBOARD=1", "WAYLAND_DISPLAY=")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("clipboard helper failed: %v\n%s", err, out)
		}
		return
	}
	paste := func(t *testing.T, m *Model, text string) {
		t.Helper()
		t.Setenv("RULESETS_PASTE_TEXT", text)
		_, cmd := m.Update(flowCtrl('v'))
		if cmd == nil {
			t.Fatal("missing clipboard command")
		}
		result := cmd()
		if err, ok := result.(error); ok {
			t.Fatalf("clipboard failed: %v", err)
		}
		sendFlow(m, result)
	}
	t.Run("scope", func(t *testing.T) {
		m, _ := newFlow(t, demo.Repository)
		sendFlow(m, flowKey('s'))
		paste(t, m, "org:orbit")
		sendFlow(m, flowKey(tea.KeyEnter))
		if m.scope != demo.Organization {
			t.Fatal("scope picker ignored clipboard")
		}
	})
	t.Run("policy filter", func(t *testing.T) {
		m, _ := newFlow(t, demo.Repository)
		sendFlow(m, flowKey('/'))
		paste(t, m, "release")
		if len(m.visible) != 1 || m.selected().Name != "Release branches" {
			t.Fatal("filter ignored clipboard")
		}
	})
	t.Run("matches", func(t *testing.T) {
		m, _ := newFlow(t, demo.Organization)
		sendFlow(m, flowKey('m'), flowKey('/'))
		paste(t, m, "relay")
		if m.reportCount() != 1 || m.report.filtered[0].FullName != "orbit/relay" {
			t.Fatal("repository search ignored clipboard")
		}
	})
	t.Run("form", func(t *testing.T) {
		m, _ := newFlow(t, demo.Repository)
		sendFlow(m, flowKey('n'), flowCtrl('u'))
		paste(t, m, "Alpha\nBeta\u202e\x1b[2J")
		raw, err := m.draft.Payload()
		if err != nil {
			t.Fatal(err)
		}
		var draft struct{ Name string }
		if err := json.Unmarshal(raw, &draft); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(draft.Name, "Alpha Beta") || strings.ContainsAny(draft.Name, "\n\u202e\x1b") {
			t.Fatalf("missing or unsafe paste: %q", draft.Name)
		}
	})
	t.Run("late clipboard reply", func(t *testing.T) {
		m, _ := newFlow(t, demo.Repository)
		t.Setenv("RULESETS_PASTE_TEXT", "previous filter")
		sendFlow(m, flowKey('/'))
		_, read := m.Update(flowCtrl('v'))
		sendFlow(m, flowKey(tea.KeyEscape), flowKey('s'))
		runFlow(m, read)
		if m.input.Value() != "" {
			t.Fatal("clipboard reply went to a different prompt")
		}
	})
}

package tui

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/wallentx/gh-rulesets-tui/internal/demo"
	"github.com/wallentx/gh-rulesets-tui/internal/rules"
)

// Count attempts, including writes the backend would have rejected.
type flowClient struct {
	*demo.Client
	writes int
}

func (c *flowClient) Save(ctx context.Context, scope rules.Scope, id int64, payload json.RawMessage) (rules.Ruleset, error) {
	c.writes++
	return c.Client.Save(ctx, scope, id, payload)
}

func newFlow(t *testing.T, scope rules.Scope) (*Model, *flowClient) {
	t.Helper()
	client := &flowClient{Client: demo.New()}
	m := New(client, scope, "", true)
	t.Cleanup(m.Close)
	runFlow(m, m.Init())
	return m, client
}

// Execute the same command/result loop as Bubble Tea, without a TTY.
func runFlow(m *Model, cmd tea.Cmd) {
	for cmd != nil {
		_, cmd = m.Update(cmd())
	}
}

func sendFlow(m *Model, messages ...tea.Msg) {
	for _, msg := range messages {
		_, cmd := m.Update(msg)
		runFlow(m, cmd)
	}
}

func flowKey(code rune) tea.KeyPressMsg {
	key := tea.KeyPressMsg{Code: code}
	if code >= ' ' && code <= '~' {
		key.Text = string(code)
	}
	return key
}

func flowCtrl(code rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: code, Mod: tea.ModCtrl}
}

func TestCompareAcrossScopes(t *testing.T) {
	m, client := newFlow(t, demo.Repository)
	first := m.selected()
	sendFlow(m, flowKey(tea.KeySpace))
	for _, scope := range []rules.Scope{demo.Organization, demo.Enterprise} {
		sendFlow(m, flowKey('s'), tea.PasteMsg{Content: scope.String()}, flowKey(tea.KeyEnter), flowKey('c'))
		if m.screen != compare || m.scope != scope || m.pin == nil ||
			m.pin.scope != demo.Repository || m.pin.policy.ID != first.ID {
			t.Fatalf("comparison lost pinned policy after switching to %s", scope)
		}
		diff := strings.Join(m.diff, "\n")
		if !strings.Contains(diff, first.Name) || !strings.Contains(diff, m.selected().Name) {
			t.Fatalf("expected both policy names in diff for %s: %s", scope, diff)
		}
		sendFlow(m, flowKey(tea.KeyEscape))
	}
	if client.writes != 0 {
		t.Fatalf("comparison attempted %d writes", client.writes)
	}
}

func TestGuidedCreateAndEdit(t *testing.T) {
	for _, scope := range []rules.Scope{demo.Repository, demo.Organization, demo.Enterprise} {
		t.Run(scope.Kind, func(t *testing.T) {
			m, client := newFlow(t, scope)
			initial := len(m.items)
			sendFlow(m, flowKey('n'), flowCtrl('u'), tea.PasteMsg{Content: "Draft"},
				flowKey(tea.KeyTab), flowKey(tea.KeyLeft), flowCtrl('s'))
			if m.screen != review || len(m.diff) == 0 || client.writes != 0 {
				t.Fatalf("expected create review without writes, got screen %d, %d writes, %s", m.screen, client.writes, m.problem)
			}
			sendFlow(m, tea.KeyPressMsg{Code: 'y', Text: "y", IsRepeat: true}, flowKey(tea.KeyEscape))
			if m.screen != edit || client.writes != 0 {
				t.Fatal("repeated y or cancel wrote changes")
			}
			sendFlow(m, flowCtrl('s'))
			_, save := m.Update(flowKey('y'))
			if save == nil || !m.saving {
				t.Fatal("confirmation did not initiate save")
			}
			sendFlow(m, flowKey('y'))
			runFlow(m, save)
			created := m.selected()
			if m.screen != browse || client.writes != 1 || len(m.items) != initial+1 ||
				created.Name != "Draft" || created.Source != scope.Name || created.Enforcement != "active" {
				t.Fatalf("expected one new active policy, got %+v, writes %d, %s", created, client.writes, m.problem)
			}

			sendFlow(m, flowKey('e'), flowCtrl('s'))
			if m.screen != edit || client.writes != 1 {
				t.Fatal("unchanged draft advanced to review or wrote a policy")
			}
			sendFlow(m, flowCtrl('u'), tea.PasteMsg{Content: "Renamed"}, flowCtrl('s'))
			if m.screen != review || client.writes != 1 {
				t.Fatal("edit must enter review before writing")
			}
			sendFlow(m, flowKey('y'))
			updated := m.selected()
			if m.screen != browse || client.writes != 2 || len(m.items) != initial+1 ||
				updated.ID != created.ID || updated.Name != "Renamed" || updated.Enforcement != "active" {
				t.Fatalf("unexpected edit result: %+v, writes %d, %s", updated, client.writes, m.problem)
			}
		})
	}
}

func TestInheritedPolicyIsReadOnly(t *testing.T) {
	m, client := newFlow(t, demo.Repository)
	sendFlow(m, flowKey('/'), tea.PasteMsg{Content: "Organization"}, flowKey(tea.KeyEnter))
	if !m.selected().Inherited(m.scope) {
		t.Fatal("expected an inherited organization policy")
	}
	for _, mode := range []screen{browse, inspect} {
		if mode == inspect {
			sendFlow(m, flowKey(tea.KeyEnter))
		}
		sendFlow(m, flowKey('e'))
		if m.screen != mode || m.draft != nil || m.problem == "" || client.writes != 0 {
			t.Fatalf("expected edit to be blocked in mode %d", mode)
		}
	}
}

func TestConcurrentChangeBlocksWrite(t *testing.T) {
	m, client := newFlow(t, demo.Repository)
	id := m.selected().ID
	sendFlow(m, flowKey('e'), flowCtrl('u'), tea.PasteMsg{Content: "My change"}, flowCtrl('s'))
	if m.screen != review {
		t.Fatalf("expected review, got %d: %s", m.screen, m.problem)
	}
	// Another administrator changes the policy after review, before confirmation.
	other, err := client.Client.Save(t.Context(), m.scope, id, rules.Template(m.scope))
	if err != nil {
		t.Fatal(err)
	}
	sendFlow(m, flowKey('y'))
	if m.screen != review || m.saving || m.problem == "" || client.writes != 0 {
		t.Fatalf("stale draft was not blocked: %s, %d writes", m.problem, client.writes)
	}
	sendFlow(m, flowKey(tea.KeyEscape), flowKey(tea.KeyEscape), flowKey('r'))
	if m.selected().Name != other.Name || m.selected().ID != other.ID {
		t.Fatal("refresh did not load the other administrator's change")
	}
}

func TestLateResponsesCannotChangeNewScope(t *testing.T) {
	m, _ := newFlow(t, demo.Repository)
	_, detail := m.Update(flowKey('j'))
	previous := m.selected().ID
	_, list := m.Update(flowKey('r'))
	if detail == nil || list == nil {
		t.Fatal("expected pending detail and list requests")
	}
	sendFlow(m, flowKey('s'), tea.PasteMsg{Content: demo.Enterprise.String()}, flowKey(tea.KeyEnter))
	current := m.selected()
	runFlow(m, list)
	runFlow(m, detail)
	if m.scope != demo.Enterprise || m.selected().ID != current.ID || m.cache[previous].ID != 0 {
		t.Fatal("late repository responses changed the enterprise selection or cache")
	}
}

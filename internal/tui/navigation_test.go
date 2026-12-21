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

func TestReviewNeedsUsableTerminal(t *testing.T) {
	m, c := newFlow(t, demo.Repository)
	sendFlow(m, flowKey('n'), flowCtrl('s'))
	for _, size := range []tea.WindowSizeMsg{{Width: 22, Height: 6}, {Width: 31, Height: 12}, {Width: 80, Height: 9}} {
		sendFlow(m, size)
		if !strings.Contains(m.View().Content, "Resize") {
			t.Fatalf("expected resize warning at %v", size)
		}
		sendFlow(m, flowKey('y'))
		if m.saving || m.screen != review || c.writes != 0 {
			t.Fatalf("accepted confirmation at %v", size)
		}
	}
	sendFlow(m, tea.WindowSizeMsg{Width: 32, Height: 10})
	if !strings.Contains(ansi.Strip(m.View().Content), "y confirm") {
		t.Fatal("missing confirmation prompt")
	}
	sendFlow(m, flowKey('y'))
	if c.writes != 1 {
		t.Fatal("unable to confirm after resizing")
	}
}

func TestReviewWrapsFullDestination(t *testing.T) {
	scope := rules.Scope{Kind: "repo", Name: "acme/platform-services-production-us-east-1"}
	m, _ := newFlow(t, scope)
	m.offline = false
	m.host = "github.internal.example.org"
	sendFlow(m, tea.WindowSizeMsg{Width: 32, Height: 20}, flowKey('n'), flowCtrl('s'))
	var body strings.Builder
	for _, line := range strings.Split(ansi.Strip(m.View().Content), "\n") {
		if strings.HasPrefix(line, " │ ") {
			body.WriteString(strings.Trim(line, " │"))
		}
	}
	target := strings.ReplaceAll(body.String(), " ", "")
	if !strings.Contains(target, m.host+"/"+scope.String()) {
		t.Fatalf("destination clipped in %q", target)
	}
}

// Leave both Get commands in flight while the user pins, moves and compares.
// This exercises both response orders without relying on wall-clock sleeps.
func TestCompareWhilePinLoads(t *testing.T) {
	for _, order := range []string{"pin first", "selection first"} {
		t.Run(order, func(t *testing.T) {
			m, c := newFlow(t, demo.Repository)
			_, pin := m.Update(flowKey('j'))
			a := m.selected()
			sendFlow(m, flowKey(' '))
			_, selection := m.Update(flowKey('j'))
			b := m.selected()
			sendFlow(m, flowKey('c'))
			if order == "selection first" {
				pin, selection = selection, pin
			}
			runFlow(m, pin)
			if m.screen == compare {
				t.Fatal("compared before both policies loaded")
			}
			runFlow(m, selection)
			if m.screen != compare || m.pin == nil || m.pin.policy.ID != a.ID || m.selected().ID != b.ID || c.writes != 0 {
				t.Fatalf("lost pin %d or compared wrong policies, screen %d, selection %d", a.ID, m.screen, m.selected().ID)
			}
		})
	}
}

func TestPinBeforeDebounceAndAcrossScopes(t *testing.T) {
	m, _ := newFlow(t, demo.Repository)
	m.offline = false
	_, delayed := m.Update(flowKey('j'))
	a := m.selected()
	sendFlow(m, flowKey(' '))
	m.offline = true
	sendFlow(m, flowKey('s'), tea.PasteMsg{Content: demo.Organization.String()}, flowKey(tea.KeyEnter), flowKey('c'))
	runFlow(m, delayed)
	if m.screen != compare || m.pin == nil || m.pin.scope != demo.Repository || m.pin.policy.ID != a.ID {
		t.Fatal("switching scopes dropped the pending pin")
	}
	if _, exists := m.cache[a.ID]; exists {
		t.Fatal("cached the pinned repository policy under the organization")
	}
}

func TestFailedPinDoesNotRepinSelection(t *testing.T) {
	m, _ := newFlow(t, demo.Repository)
	_, pin := m.Update(flowKey('j'))
	result := pin().(detailResult)
	result.err = errors.New("unable to read pin")
	sendFlow(m, flowKey(' '), flowKey('j'), flowKey('c'), result)
	if m.pin != nil || m.screen != browse || !strings.Contains(m.problem, "unable to read pin") {
		t.Fatalf("failed pin replaced or ignored, screen %d, problem %q", m.screen, m.problem)
	}
}

func TestClearedPinIgnoresLateResponse(t *testing.T) {
	m, _ := newFlow(t, demo.Repository)
	_, pin := m.Update(flowKey('j'))
	sendFlow(m, flowKey(' '), flowKey('j'), flowKey(tea.KeyEscape))
	runFlow(m, pin)
	if m.pin != nil {
		t.Fatal("cleared pin was restored by a late response")
	}
}

func TestRefreshWhilePinLoads(t *testing.T) {
	for _, order := range []string{"before list", "before preview", "after preview"} {
		t.Run(order, func(t *testing.T) {
			m, client := newFlow(t, demo.Repository)
			_, read := m.Update(flowKey('j'))
			old := read().(detailResult)
			sendFlow(m, flowKey(' '))
			fresh, err := client.Client.Save(t.Context(), m.scope, old.policy.ID, rules.Template(m.scope))
			if err != nil {
				t.Fatal(err)
			}
			_, reload := m.Update(flowKey('r'))
			if order == "before list" {
				sendFlow(m, old)
			}
			_, preview := m.Update(reload())
			if preview == nil {
				t.Fatal("refresh did not request fresh details")
			}
			sendFlow(m, flowKey('c'))
			if order == "before preview" {
				sendFlow(m, old)
			}
			runFlow(m, preview)
			if order == "after preview" {
				sendFlow(m, old)
			}
			if m.pin == nil || m.pin.policy.Name != old.policy.Name {
				t.Fatal("refresh lost or replaced the pinned version")
			}
			if m.selected().Name != fresh.Name || m.cache[fresh.ID].Name != fresh.Name {
				t.Fatal("an older response overwrote the refreshed preview")
			}
			if m.screen != compare || len(m.diff) == 0 {
				t.Fatal("comparison did not show the updated policy")
			}
		})
	}
}

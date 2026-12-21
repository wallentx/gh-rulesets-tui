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

type recheckClient struct {
	*flowClient
	current rules.Ruleset
}

func (c recheckClient) Get(context.Context, rules.Scope, int64) (rules.Ruleset, error) {
	return c.current, nil
}

func TestSaveRechecksPolicy(t *testing.T) {
	const original = `{"name":"Main","enforcement":"active","target":"branch",
		"rules":[{"type":"deletion"},{"type":"non_fast_forward"}],
		"bypass_actors":[{"actor_type":"Team","actor_id":7},{"actor_type":"OrganizationAdmin"}]}`
	const reordered = `{"name":"Main","enforcement":"active","target":"branch",
		"rules":[{"type":"non_fast_forward"},{"type":"deletion"}],
		"bypass_actors":[{"actor_type":"OrganizationAdmin"},{"actor_type":"Team","actor_id":7}]}`

	for _, tc := range []struct {
		name   string
		change func(*rules.Ruleset)
	}{
		{"order only", nil},
		{"different owner", func(r *rules.Ruleset) { r.Source = "another/repo" }},
		{"different ID", func(r *rules.Ruleset) { r.ID++ }},
		{"different rule", func(r *rules.Ruleset) {
			r.Payload = json.RawMessage(strings.Replace(reordered, "deletion", "creation", 1))
		}},
		{"different bypass", func(r *rules.Ruleset) {
			r.Payload = json.RawMessage(strings.Replace(reordered, "7", "8", 1))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, client := newFlow(t, demo.Repository)
			r := m.selected()
			r.Payload = json.RawMessage(original)
			m.cache[r.ID] = r
			sendFlow(m, flowKey('e'), flowCtrl('u'), tea.PasteMsg{Content: "Renamed"}, flowCtrl('s'))
			if m.screen != review {
				t.Fatalf("could not review draft: %s", m.problem)
			}

			r.Payload = json.RawMessage(reordered)
			if tc.change != nil {
				tc.change(&r)
			}
			m.client = recheckClient{client, r}
			sendFlow(m, flowKey('y'))
			if tc.change == nil {
				if client.writes != 1 || m.screen != browse || m.selected().Name != "Renamed" {
					t.Fatalf("order-only change blocked save: %s", m.problem)
				}
			} else if client.writes != 0 || m.screen != review || !strings.Contains(m.problem, "policy changed") {
				t.Fatalf("expected conflict, got %d writes and %q", client.writes, m.problem)
			}
		})
	}
}

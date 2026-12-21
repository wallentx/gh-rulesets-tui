package tui

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/wallentx/gh-rulesets-tui/internal/demo"
)

func TestAdvancedEditorRequiresExplicitBypassRemoval(t *testing.T) {
	m, client := newFlow(t, demo.Repository)
	sendFlow(m, flowKey('e'))
	var draft map[string]json.RawMessage
	if err := json.Unmarshal(m.original.data, &draft); err != nil {
		t.Fatal(err)
	}
	delete(draft, "bypass_actors")
	data, err := json.Marshal(draft)
	if err != nil {
		t.Fatal(err)
	}
	sendFlow(m, edited{data: data}, flowKey('y'))
	if m.screen != invalidJSON || !strings.Contains(m.problem, "[]") || client.writes != 0 {
		t.Fatalf("omission should keep the draft for correction, got screen %d, %s, %d writes", m.screen, m.problem, client.writes)
	}
	draft["bypass_actors"] = json.RawMessage(`[]`)
	data, err = json.Marshal(draft)
	if err != nil {
		t.Fatal(err)
	}
	sendFlow(m, edited{data: data})
	if m.screen != review || client.writes != 0 {
		t.Fatalf("explicit removal should enter review, got screen %d, %s", m.screen, m.problem)
	}
	sendFlow(m, flowKey('y'))
	var saved struct {
		Actors []json.RawMessage `json:"bypass_actors"`
	}
	if err := json.Unmarshal(m.cache[m.selected().ID].Payload, &saved); err != nil {
		t.Fatal(err)
	}
	if client.writes != 1 || saved.Actors == nil || len(saved.Actors) != 0 {
		t.Fatalf("expected one write clearing actors, got %d writes, %#v", client.writes, saved.Actors)
	}
}

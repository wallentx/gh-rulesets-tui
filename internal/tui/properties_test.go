package tui

import (
	"encoding/json"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/wallentx/gh-rulesets-tui/internal/demo"
	"github.com/wallentx/gh-rulesets-tui/internal/rules"
)

func TestRepositoryPropertiesInOverviewAndInspector(t *testing.T) {
	m, _ := newFlow(t, demo.Organization)
	sendFlow(m, tea.WindowSizeMsg{Width: 120, Height: 45})
	check := func() {
		t.Helper()
		view := strings.ToLower(ansi.Strip(m.View().Content))
		for _, want := range []string{
			"repository properties", "~default_branch",
			"include", "tier", "critical", "high", "custom", "visibility", "private", "system",
			"exclude", "lifecycle", "retired",
		} {
			if !strings.Contains(view, want) {
				t.Fatalf("missing %q in summary:\n%s", want, view)
			}
		}
		if strings.Contains(view, "property_values") {
			t.Fatalf("raw property JSON in summary:\n%s", view)
		}
	}
	check()
	sendFlow(m, flowKey(tea.KeyEnter))
	check()
	sendFlow(m, flowKey('v'))
	raw := ansi.Strip(m.View().Content)
	if !strings.Contains(raw, `"repository_property"`) || !strings.Contains(raw, `"property_values"`) {
		t.Fatalf("missing API property fields in JSON view:\n%s", raw)
	}
	sendFlow(m, flowKey('v'))
	check()
}

func TestRepositoryPropertiesWrapAndSanitize(t *testing.T) {
	r := rules.Ruleset{Payload: json.RawMessage(`{"conditions":{"repository_property":{
        "exclude":[{"name":"region\u001b[2J","property_values":["northwest\ncoast","long-value-without-spaces-terminus\u202e"]}]
    }}}`)}
	const width = 26
	rows := summary(r, demo.Organization, width)
	for _, row := range rows {
		if ansi.StringWidth(row) > width || strings.ContainsAny(row, "\n\u202e") || strings.Contains(row, "\x1b[2J") {
			t.Fatalf("unsafe or oversized row %q", row)
		}
	}
	view := strings.Join(strings.Fields(ansi.Strip(strings.Join(rows, ""))), "")
	if !strings.Contains(view, "northwestcoast") || !strings.Contains(view, "long-value-without-spaces-terminus") {
		t.Fatalf("lost excluded values in narrow summary:\n%s", view)
	}
}

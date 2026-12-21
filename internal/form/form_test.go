package form

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/wallentx/gh-rulesets-tui/internal/rules"
)

func press(m *Model, code rune) {
	m.Update(tea.KeyPressMsg{Code: code})
}

func selectField(t *testing.T, m *Model, id string) {
	t.Helper()
	for range m.visible() {
		if m.fields[m.cursor].id == id {
			return
		}
		press(m, tea.KeyDown)
	}
	t.Fatalf("field %s not found", id)
}

func payload(t *testing.T, m *Model) object {
	t.Helper()
	raw, err := m.Payload()
	if err != nil {
		t.Fatal(err)
	}
	doc, err := decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestNewPolicy(t *testing.T) {
	m := New(rules.Template(rules.Scope{Kind: "enterprise", Name: "example"}), true)
	m.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	m.Paste("Release tags")
	selectField(t, m, "enforcement")
	press(m, tea.KeyLeft)
	selectField(t, m, "pull_request")
	press(m, tea.KeyRight)
	selectField(t, m, "target")
	press(m, tea.KeyRight)
	doc := payload(t, m)
	if doc["target"] != "tag" || doc["enforcement"] != "active" || doc["name"] != "Release tags" {
		t.Fatalf("unexpected settings: %v", doc)
	}
	refs := doc["conditions"].(object)["ref_name"].(object)
	if patterns(refs, "include") != "~ALL" || len(doc["rules"].([]any)) != 2 {
		t.Fatalf("invalid tag settings: %v", doc)
	}
	selectField(t, m, "organization_name.include")
	m.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	m.Paste("tools web")
	selectField(t, m, "repository_name.exclude")
	m.Paste("docs")
	selectField(t, m, "ref_name.include")
	m.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	m.Paste("refs/tags/v* refs/tags/rc-*")
	selectField(t, m, "deletion")
	press(m, tea.KeySpace)
	selectField(t, m, "required_signatures")
	press(m, tea.KeySpace)
	doc = payload(t, m)
	cond := doc["conditions"].(object)
	refs = cond["ref_name"].(object)
	if len(refs["include"].([]any)) != 2 || patterns(cond["organization_name"].(object), "include") != "tools web" ||
		patterns(cond["repository_name"].(object), "exclude") != "docs" {
		t.Fatalf("unexpected conditions: %v", cond)
	}
	items := doc["rules"].([]any)
	if len(items) != 2 || items[0].(object)["type"] != "non_fast_forward" || items[1].(object)["type"] != "required_signatures" {
		t.Fatalf("unexpected rules: %v", items)
	}
	selectField(t, m, "target")
	press(m, tea.KeyLeft)
	branch := payload(t, m)
	branchRefs := branch["conditions"].(object)["ref_name"].(object)
	if patterns(branchRefs, "include") != "~DEFAULT_BRANCH" || len(branch["rules"].([]any)) != 3 {
		t.Fatalf("branch settings lost: %v", branch)
	}
	press(m, tea.KeyRight)
	if got := payload(t, m); !reflect.DeepEqual(got, doc) {
		t.Fatalf("tag settings lost: %v", got)
	}
}

func TestEditingNestedPRPreservesOtherSettings(t *testing.T) {
	raw := json.RawMessage(`{
        "name":"sample", "target":"branch", "enforcement":"active",
        "bypass_actors":[{"actor_type":"Team","actor_id":9007199254740993}],
        "conditions":{"ref_name":{"include":["refs/heads/a,b"],"exclude":[]}},
        "rules":[{"type":"future_rule","parameters":{"size":9007199254740995}},
          {"type":"pull_request","parameters":{"required_approving_review_count":2,
          "require_last_push_approval":true,"require_code_owner_review":false,
          "required_review_thread_resolution":false,"dismiss_stale_reviews_on_push":true,
          "new_parameter":["a",42]}}]
    }`)
	want, _ := decode(raw)
	m := New(raw, false)
	if got := payload(t, m); !reflect.DeepEqual(got, want) {
		t.Fatalf("unmodified policy changed: %v", got)
	}
	selectField(t, m, "pull_request")
	press(m, tea.KeyRight)
	want["rules"].([]any)[1].(object)["parameters"].(object)["required_approving_review_count"] = json.Number("3")
	for range 2 {
		if got := payload(t, m); !reflect.DeepEqual(got, want) {
			t.Fatalf("unexpected change: %v", got)
		}
	}
}

func TestNewPullRequest(t *testing.T) {
	m := New(rules.Template(rules.Scope{Kind: "repo"}), true)
	selectField(t, m, "pull_request")
	press(m, tea.KeyRight)
	item := payload(t, m)["rules"].([]any)[2].(object)
	params := item["parameters"].(object)
	if item["type"] != "pull_request" || len(params) != 5 || params["required_approving_review_count"] != json.Number("0") {
		t.Fatalf("missing PR settings: %v", item)
	}
}

func TestPushPolicyAndActions(t *testing.T) {
	m := New(json.RawMessage(`{"name":"Test","enforcement":"active","target":"push"}`), false)
	if len(m.visible()) != 2 {
		t.Fatal("unexpected branch controls on push ruleset")
	}
	for _, tc := range []struct {
		key  tea.KeyPressMsg
		want Action
	}{
		{tea.KeyPressMsg{Code: tea.KeyEscape}, Cancel},
		{tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}, Review},
		{tea.KeyPressMsg{Code: 'e', Mod: tea.ModCtrl}, Advanced},
	} {
		if got, _ := m.Update(tc.key); got != tc.want {
			t.Errorf("key %v returned %v, want %v", tc.key, got, tc.want)
		}
	}
}

func TestViewFitsAndSanitizes(t *testing.T) {
	m := New(json.RawMessage(`{"name":"\u001b[2J\n名🚀","enforcement":"active","target":"branch"}`), true)
	m.Paste(" long value with unicode ✓\x1b[2J\r\n")
	for _, w := range []int{1, 20, 40, 80, 110} {
		for _, h := range []int{1, 4, 8, 20} {
			for range m.visible() {
				view := m.View(w, h)
				if lipgloss.Width(view) > w || lipgloss.Height(view) > h || strings.Contains(view, "\x1b[2J") || strings.HasSuffix(view, "\n") {
					t.Fatalf("bad view for %dx%d: %q", w, h, view)
				}
				press(m, tea.KeyDown)
			}
		}
	}
}

func TestMaximumApprovals(t *testing.T) {
	raw := json.RawMessage(`{"name":"Review","target":"branch","enforcement":"active",
        "rules":[{"type":"pull_request","parameters":{"required_approving_review_count":10}}]}`)
	m := New(raw, false)
	selectField(t, m, "pull_request")
	press(m, tea.KeyLeft)
	if got := m.fields[m.cursor].value; got != "9" {
		t.Errorf("got %q approvals, want 9", got)
	}
	press(m, tea.KeyRight)
	if got := m.fields[m.cursor].value; got != "10" {
		t.Errorf("got %q approvals, want 10", got)
	}
}

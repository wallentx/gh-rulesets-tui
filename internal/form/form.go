// Package form provides a guided editor for common ruleset settings.
package form

import (
	"bytes"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
)

type Action int

const (
	None Action = iota
	Cancel
	Review
	Advanced
)

type field struct {
	id, label      string
	initial, value string
	input          *textinput.Model
	choices        []string
	otherTarget    string // Draft ref patterns for the other target.
}

type Model struct {
	original json.RawMessage
	fields   []field
	cursor   int
	target   string
}

func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return ' '
		}
		return r
	}, s)
}

func (m *Model) text(id, label, value string) {
	t := textinput.New()
	t.Prompt = ""
	styles := t.Styles()
	styles.Cursor.Blink = false
	t.SetStyles(styles)
	t.SetValue(clean(value))
	m.fields = append(m.fields, field{id: id, label: label, input: &t, initial: t.Value(), value: t.Value()})
}

func (m *Model) choice(id, label, value string, choices ...string) {
	m.fields = append(m.fields, field{id: id, label: label, initial: value, value: value, choices: choices})
}

type object = map[string]any

func decode(raw json.RawMessage) (object, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var doc object
	err := dec.Decode(&doc)
	return doc, err
}

func patterns(refs object, key string) string {
	arr, _ := refs[key].([]any)
	var values []string
	for _, v := range arr {
		if str, ok := v.(string); ok {
			values = append(values, str)
		}
	}
	return strings.Join(values, " ")
}

// New accepts a validated, writable ruleset. Unknown parameters remain in the
// original document, so a guided edit only changes the fields the user touched.
func New(payload json.RawMessage, creating bool) *Model {
	doc, _ := decode(payload)
	target, _ := doc["target"].(string)
	if target == "" {
		target = "branch"
	}
	m := &Model{original: payload, target: target}
	name, _ := doc["name"].(string)
	m.text("name", "Name", name)
	m.fields[0].input.Focus()
	enforcement, _ := doc["enforcement"].(string)
	m.choice("enforcement", "Enforcement", enforcement, "disabled", "evaluate", "active")
	conditions, _ := doc["conditions"].(object)
	for _, selector := range []struct{ key, label string }{
		{"organization_name", "orgs"},
		{"repository_name", "repos"},
	} {
		if names, ok := conditions[selector.key].(object); ok {
			m.text(selector.key+".include", "Include "+selector.label, patterns(names, "include"))
			m.text(selector.key+".exclude", "Exclude "+selector.label, patterns(names, "exclude"))
		}
	}
	if target != "branch" && target != "tag" {
		return m
	}

	refs, _ := conditions["ref_name"].(object)
	include, exclude := patterns(refs, "include"), patterns(refs, "exclude")
	rules, _ := doc["rules"].([]any)
	byType := make(map[string]object)
	// Only allow switching a simple new policy. A custom JSON draft may
	// already contain target-specific rules or references.
	switchable := creating && exclude == "" && (include == "~DEFAULT_BRANCH" || include == "~ALL")
	type toggle struct{ id, label string }
	toggles := []toggle{
		{"deletion", "Block deletions"},
		{"non_fast_forward", "Block force pushes"},
		{"required_linear_history", "Linear history"},
		{"required_signatures", "Signed commits"},
	}
	for _, item := range rules {
		rule, _ := item.(object)
		id, _ := rule["type"].(string)
		byType[id] = rule
		if !slices.ContainsFunc(toggles, func(t toggle) bool { return t.id == id }) {
			switchable = false
		}
	}
	if switchable {
		m.choice("target", "Target", target, "branch", "tag")
	}
	m.text("ref_name.include", "Include refs", include)
	if target == "branch" {
		m.fields[len(m.fields)-1].otherTarget = "~ALL"
	} else {
		m.fields[len(m.fields)-1].otherTarget = "~DEFAULT_BRANCH"
	}
	m.text("ref_name.exclude", "Exclude refs", exclude)
	for _, toggle := range toggles {
		value := "off"
		if byType[toggle.id] != nil {
			value = "on"
		}
		m.choice(toggle.id, toggle.label, value, "off", "on")
	}
	if target == "branch" || switchable {
		value := "off"
		if pr := byType["pull_request"]; pr != nil {
			params, _ := pr["parameters"].(object)
			count, _ := params["required_approving_review_count"].(json.Number)
			value = count.String()
			if value == "" {
				value = "0"
			}
		}
		m.choice("pull_request", "Pull request", value, "off", "0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "10")
	}
	return m
}

// Pull requests are only available for branches. Keep the field last so
// switching back to a branch recovers the user's previous selection.
func (m *Model) visible() []field {
	n := len(m.fields)
	if m.target == "tag" && m.fields[n-1].id == "pull_request" {
		n--
	}
	return m.fields[:n]
}

func (m *Model) move(step int) {
	if t := m.fields[m.cursor].input; t != nil {
		t.Blur()
	}
	n := len(m.visible())
	m.cursor = (m.cursor + n + step) % n
	if t := m.fields[m.cursor].input; t != nil {
		t.Focus()
	}
}

func (m *Model) cycle(f *field, direction int) {
	idx := slices.Index(f.choices, f.value)
	n := len(f.choices)
	f.value = f.choices[(idx+n+direction)%n]
	if f.id != "target" {
		return
	}
	m.target = f.value
	for i := range m.fields {
		refs := &m.fields[i]
		if refs.id != "ref_name.include" && refs.id != "ref_name.exclude" {
			continue
		}
		refs.value, refs.otherTarget = refs.otherTarget, refs.value
		refs.input.SetValue(refs.value)
		refs.input.CursorEnd()
	}
}

func (m *Model) Update(key tea.KeyPressMsg) (Action, tea.Cmd) {
	f := &m.fields[m.cursor]
	switch key.String() {
	case "ctrl+s":
		return Review, nil
	case "ctrl+e":
		return Advanced, nil
	case "esc":
		return Cancel, nil
	case "up", "shift+tab":
		m.move(-1)
	case "down", "tab", "enter":
		m.move(1)
	default:
		if f.input != nil {
			return None, m.UpdateInput(key)
		}
		switch key.String() {
		case " ", "space", "right":
			m.cycle(f, 1)
		case "left":
			m.cycle(f, -1)
		}
	}
	return None, nil
}

// A slow clipboard read must not paste into a different field or prompt.
type clipboardReply struct {
	input *textinput.Model
	msg   tea.Msg
}

// UpdateText routes keys and both paste formats through the same text input.
func UpdateText(input *textinput.Model, msg tea.Msg) tea.Cmd {
	switch v := msg.(type) {
	case tea.KeyPressMsg:
		v.Text = clean(v.Text)
		var cmd tea.Cmd
		*input, cmd = input.Update(v)
		if v.String() == "ctrl+v" && cmd != nil {
			return func() tea.Msg { return clipboardReply{input, cmd()} }
		}
		return cmd
	case tea.PasteMsg:
		v.Content = clean(v.Content)
		msg = v
	case clipboardReply:
		if v.input != input {
			return nil
		}
		msg = v.msg
	}
	var cmd tea.Cmd
	*input, cmd = input.Update(msg)
	// Bubbles' private clipboard replies expose their text only after Update.
	text := input.Value()
	if safe := clean(text); safe != text {
		input.SetValue(safe)
	}
	return cmd
}

func (m *Model) UpdateInput(msg tea.Msg) tea.Cmd {
	f := &m.fields[m.cursor]
	if f.input == nil {
		return nil
	}
	cmd := UpdateText(f.input, msg)
	f.value = f.input.Value()
	return cmd
}

func (m *Model) Paste(text string) {
	m.UpdateInput(tea.PasteMsg{Content: text})
}

func child(doc object, key string) object {
	value, _ := doc[key].(object)
	if value == nil {
		value = object{}
		doc[key] = value
	}
	return value
}

func applyRule(doc object, f field) {
	rules, _ := doc["rules"].([]any)
	idx := slices.IndexFunc(rules, func(v any) bool {
		rule, _ := v.(object)
		return rule["type"] == f.id
	})
	if f.value == "off" {
		if idx >= 0 {
			doc["rules"] = slices.Delete(rules, idx, idx+1)
		}
		return
	}
	var rule object
	if idx >= 0 {
		rule = rules[idx].(object)
	} else {
		rule = object{"type": f.id}
		doc["rules"] = append(rules, rule)
	}
	if f.id == "pull_request" {
		params := child(rule, "parameters")
		for _, key := range []string{"dismiss_stale_reviews_on_push", "require_code_owner_review",
			"require_last_push_approval", "required_review_thread_resolution"} {
			if _, exists := params[key]; !exists {
				params[key] = false
			}
		}
		params["required_approving_review_count"], _ = strconv.Atoi(f.value)
	}
}

func (m *Model) Payload() (json.RawMessage, error) {
	doc, err := decode(m.original)
	if err != nil {
		return nil, err
	}
	for _, f := range m.visible() {
		if f.value == f.initial {
			continue
		}
		if group, key, ok := strings.Cut(f.id, "."); ok {
			condition := child(child(doc, "conditions"), group)
			condition[key] = strings.Fields(f.value)
			continue
		}
		switch f.id {
		case "name", "enforcement", "target":
			doc[f.id] = f.value
		default:
			applyRule(doc, f)
		}
	}
	return json.MarshalIndent(doc, "", "  ")
}

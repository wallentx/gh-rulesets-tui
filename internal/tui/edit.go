package tui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/wallentx/gh-rulesets-tui/internal/form"
	"github.com/wallentx/gh-rulesets-tui/internal/rules"
)

func (m *Model) startEdit(original snapshot) {
	m.original = original
	data := original.data
	if original.policy.ID == 0 {
		data = rules.Template(original.scope)
	}
	m.draft = form.New(data, original.policy.ID == 0)
	m.screen, m.offset = edit, 0
}

func (m *Model) formKey(key tea.KeyPressMsg) tea.Cmd {
	action, cmd := m.draft.Update(key)
	switch action {
	case form.Cancel:
		m.screen, m.draft = browse, nil
		m.notice = "Draft discarded"
	case form.Advanced, form.Review:
		payload, err := m.draft.Payload()
		if err != nil {
			m.problem = err.Error()
			return nil
		}
		if action == form.Advanced {
			return m.openEditor(payload)
		}
		m.review(payload)
	}
	return cmd
}

func (m *Model) review(payload json.RawMessage) {
	proposed, err := rules.ValidateUpdate(m.original.data, payload, m.original.scope)
	if err != nil {
		m.problem = err.Error()
		return
	}
	m.reviewValidated(proposed)
}

func (m *Model) reviewValidated(proposed json.RawMessage) {
	m.diff = rules.Diff(m.original.data, proposed)
	if len(m.diff) == 0 {
		m.notice = "No changes to review"
		return
	}
	m.proposed, m.screen, m.offset = proposed, review, 0
}

type edited struct {
	data json.RawMessage
	err  error
}

// The editor receives a private file with writable fields only. Never send
// terminal input or GitHub values to a shell.
func (m *Model) openEditor(payload json.RawMessage) tea.Cmd {
	editor := os.Getenv("GH_EDITOR")
	if editor == "" {
		editor = os.Getenv("VISUAL")
	}
	if editor == "" {
		editor = os.Getenv("EDITOR")
	}
	if editor == "" {
		editor = "vi"
		if runtime.GOOS == "windows" {
			editor = "notepad"
		}
	}
	args, err := parseEditor(editor)
	if err != nil || len(args) == 0 {
		m.problem = "Invalid editor command · set GH_EDITOR"
		return nil
	}
	dir, err := os.MkdirTemp("", "gh-rulesets-*")
	if err != nil {
		m.problem = err.Error()
		return nil
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		_ = os.Remove(dir)
		m.problem = err.Error()
		return nil
	}
	cleanup := func() {
		_ = root.Close()
		_ = os.RemoveAll(dir)
	}
	const name = "policy.json"
	if err := root.WriteFile(name, payload, 0600); err != nil {
		cleanup()
		m.problem = err.Error()
		return nil
	}
	// #nosec G204 G702 -- The user selects the editor locally. The only appended argument is our private file path.
	cmd := exec.Command(args[0], append(args[1:], filepath.Join(dir, name))...)
	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		defer cleanup()
		if err != nil {
			return edited{err: fmt.Errorf("editor: %w", err)}
		}
		data, err := root.ReadFile(name)
		return edited{data, err}
	})
}

func (m *Model) finishEditor(msg edited) tea.Cmd {
	if msg.err != nil {
		m.problem = msg.err.Error()
		return nil
	}
	data, err := rules.ValidateUpdate(m.original.data, msg.data, m.original.scope)
	if err != nil {
		m.screen, m.problem, m.proposed = invalidJSON, err.Error(), msg.data
		return nil
	}
	m.screen, m.problem = edit, ""
	m.draft = form.New(data, m.original.policy.ID == 0)
	m.reviewValidated(data)
	return nil
}

type saved struct {
	policy rules.Ruleset
	err    error
}

func (m *Model) save() tea.Cmd {
	m.saving, m.problem = true, ""
	original, payload, client := m.original, m.proposed, m.client
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		id := original.policy.ID
		if id != 0 {
			// Detect edits by another administrator since the preview was read.
			current, err := client.Get(ctx, original.scope, id)
			if err != nil {
				return saved{err: fmt.Errorf("could not recheck policy: %w", err)}
			}
			data, err := rules.Writable(current.Payload)
			if err != nil {
				return saved{err: err}
			}
			if current.Inherited(original.scope) || current.ID != id || !rules.Equal(data, original.data) {
				return saved{err: errors.New("policy changed since opening · cancel draft and refresh with r")}
			}
		}
		policy, err := client.Save(ctx, original.scope, id, payload)
		return saved{policy, err}
	}
}

func (m *Model) finishSave(msg saved) tea.Cmd {
	m.saving = false
	if msg.err != nil {
		m.problem = msg.err.Error()
		m.offset = 0
		return nil
	}
	m.screen, m.draft, m.filter, m.problem = browse, nil, "", ""
	m.notice = "Saved " + msg.policy.Name
	if m.offline {
		m.notice += " · demo only"
	}
	return m.load(m.scope, msg.policy.ID)
}

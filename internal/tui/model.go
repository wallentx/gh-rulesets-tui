// Package tui implements the asynchronous ruleset browser and review flow.
package tui

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/wallentx/gh-rulesets-tui/internal/demo"
	"github.com/wallentx/gh-rulesets-tui/internal/form"
	"github.com/wallentx/gh-rulesets-tui/internal/rules"
)

// Client returns summaries from List and complete policies from Get and Save.
type Client interface {
	rules.Inventory
	rules.SuiteReader
	List(context.Context, rules.Scope) ([]rules.Ruleset, error)
	Get(context.Context, rules.Scope, int64) (rules.Ruleset, error)
	Save(context.Context, rules.Scope, int64, json.RawMessage) (rules.Ruleset, error)
}

type screen int

const (
	browse screen = iota
	search
	switchScope
	inspect
	compare
	edit
	review
	help
	invalidJSON
	matches
	orgPicker
	insights
	evaluation
)

type snapshot struct {
	scope  rules.Scope
	policy rules.Ruleset
	data   json.RawMessage
}

type Model struct {
	client  Client
	scope   rules.Scope
	host    string
	offline bool

	width, height int
	screen        screen
	notice        string
	problem       string

	// The preview and pin can share an in-flight read. Keep the pinned
	// request alive when the cursor moves or the scope changes.
	listGen                    int
	cancelList                 context.CancelFunc
	previewRequest, pinRequest *detailRequest
	listing                    bool
	listErr, detailErr         error
	items, visible             []rules.Ruleset
	cache                      map[int64]rules.Ruleset
	cursor, offset             int
	raw                        bool
	filter                     string
	pending                    string
	input                      *textinput.Model
	recent                     []rules.Scope
	suggestion                 int

	pin      *snapshot
	draft    *form.Model
	original snapshot
	proposed json.RawMessage
	diff     []string
	saving   bool
	page     *documentPage
	report   *report
}

func New(client Client, s rules.Scope, host string, offline bool) *Model {
	m := &Model{client: client, scope: s, host: host, offline: offline, width: 80, height: 24}
	if offline {
		m.recent = []rules.Scope{demo.Repository, demo.Organization, demo.Enterprise}
	}
	if s.Kind == "" {
		m.prompt(switchScope)
	}
	return m
}

func (m *Model) Init() tea.Cmd {
	if m.scope.Kind == "" {
		return nil
	}
	return m.load(m.scope, 0)
}

func (m *Model) Close() {
	m.cancelReport()
	m.clearPin()
	m.cancelBrowse()
}

func (m *Model) cancelBrowse() {
	if m.cancelList != nil {
		m.cancelList()
	}
	m.stopPreview()
}

type listResult struct {
	generation int
	selectID   int64
	items      []rules.Ruleset
	err        error
}

func (m *Model) load(s rules.Scope, selectID int64) tea.Cmd {
	m.cancelBrowse()
	m.listGen++
	m.scope, m.listing, m.listErr, m.detailErr = s, true, nil, nil
	m.cursor, m.offset = 0, 0
	m.items, m.visible = nil, nil
	m.cache = make(map[int64]rules.Ruleset)
	m.recent = slices.DeleteFunc(m.recent, func(other rules.Scope) bool { return other == s })
	m.recent = append([]rules.Scope{s}, m.recent[:min(len(m.recent), 7)]...)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	m.cancelList = cancel
	gen, client := m.listGen, m.client
	return func() tea.Msg {
		defer cancel()
		items, err := client.List(ctx, s)
		return listResult{gen, selectID, items, err}
	}
}

func (m *Model) selected() rules.Ruleset {
	if len(m.visible) == 0 {
		return rules.Ruleset{}
	}
	return m.visible[m.cursor]
}

func (m *Model) applyFilter(query string, selectID int64) tea.Cmd {
	m.visible = m.visible[:0]
	m.cursor = 0
	query = strings.ToLower(strings.TrimSpace(query))
	for _, r := range m.items {
		if query != "" && !strings.Contains(strings.ToLower(strings.Join([]string{r.Name, r.Source, r.SourceType, r.Target, r.Enforcement}, " ")), query) {
			continue
		}
		if r.ID == selectID {
			m.cursor = len(m.visible)
		}
		m.visible = append(m.visible, r)
	}
	return m.preview()
}

type detailRequest struct {
	generation int
	scope      rules.Scope
	item       rules.Ruleset
	cancel     context.CancelFunc
}

type detailResult struct {
	request *detailRequest
	policy  rules.Ruleset
	err     error
}

func (m *Model) stopPreview() {
	if req := m.previewRequest; req != nil && req != m.pinRequest && req.cancel != nil {
		req.cancel()
	}
	m.previewRequest = nil
	m.pending = ""
}

func (m *Model) clearPin() {
	if req := m.pinRequest; req != nil && req != m.previewRequest && req.cancel != nil {
		req.cancel()
	}
	m.pinRequest, m.pin = nil, nil
}

// Wait for fast scrolling to settle before starting a gh subprocess.
func (m *Model) preview() tea.Cmd {
	m.stopPreview()
	m.offset, m.detailErr = 0, nil
	item := m.selected()
	if item.ID == 0 || m.cache[item.ID].ID != 0 {
		return nil
	}
	if m.pinRequest != nil && m.pinRequest.generation == m.listGen && m.isPinned(item) {
		m.previewRequest = m.pinRequest
		return nil
	}
	req := &detailRequest{generation: m.listGen, scope: m.scope, item: item}
	m.previewRequest = req
	if m.offline {
		return req.fetch(m.client)
	}
	return tea.Tick(130*time.Millisecond, func(time.Time) tea.Msg { return req })
}

func (req *detailRequest) fetch(client Client) tea.Cmd {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	req.cancel = cancel
	return func() tea.Msg {
		defer cancel()
		// Organization lists include enterprise policies, but the organization
		// detail endpoint only serves its own rulesets. Repository GETs support parents.
		scope := req.scope
		if scope.Kind == "org" && req.item.Inherited(scope) {
			owner, err := req.item.Owner(scope)
			if err != nil {
				return detailResult{request: req, err: err}
			}
			scope = owner
		}
		r, err := client.Get(ctx, scope, req.item.ID)
		return detailResult{req, r, err}
	}
}

func (m *Model) finishDetail(msg detailResult) tea.Cmd {
	req := msg.request
	current, pinning := req == m.previewRequest, req == m.pinRequest
	if !current && !pinning {
		return nil
	}
	if current {
		m.previewRequest = nil
		m.detailErr = msg.err
	}
	// An older read may still complete a pin, never the refreshed preview.
	if msg.err == nil && req.generation == m.listGen && req.scope == m.scope {
		m.cache[msg.policy.ID] = msg.policy
	}
	if pinning {
		m.pinRequest = nil
	}
	if pinning && msg.err == nil {
		data, err := rules.Writable(msg.policy.Payload)
		if err == nil {
			m.pin = &snapshot{req.scope, msg.policy, data}
		}
		msg.err = err
	}
	if msg.err != nil {
		if current || m.pending == "c" {
			m.pending, m.notice = "", ""
		}
		if m.screen == browse || m.screen == inspect {
			m.problem = msg.err.Error()
		}
		return nil
	}
	if m.pending == "" || m.previewRequest != nil || (m.pending == "c" && m.pinRequest != nil) {
		return nil
	}
	key := m.pending
	m.pending, m.notice = "", ""
	return m.policyAction(key)
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// Keep wrapped, styled lines while scrolling. A new request, edit,
	// navigation or resize can change the document and invalidates it.
	if key, ok := msg.(tea.KeyPressMsg); !ok || !scrollKey(key.String()) {
		m.page = nil
	}
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		if m.input != nil {
			m.input.SetWidth(max(1, m.width-12))
		}
	case listResult:
		if msg.generation != m.listGen {
			break
		}
		m.listing, m.listErr, m.items = false, msg.err, msg.items
		return m, m.applyFilter(m.query(), msg.selectID)
	case *detailRequest:
		if msg == m.previewRequest || msg == m.pinRequest {
			return m, msg.fetch(m.client)
		}
	case detailResult:
		return m, m.finishDetail(msg)
	case reportResult:
		m.finishReport(msg)
	case saved:
		return m, m.finishSave(msg)
	case edited:
		return m, m.finishEditor(msg)
	case tea.KeyPressMsg:
		if m.saving {
			return m, nil
		}
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		return m, m.handleKey(msg)
	default:
		// Bubbles emits private clipboard messages in addition to terminal
		// paste events. Let the active input interpret both kinds of reply.
		if m.screen == edit {
			return m, m.draft.UpdateInput(msg)
		}
		if m.screen == search || m.screen == switchScope || (m.report != nil && m.report.searching) {
			return m, m.typeInput(msg)
		}
	}
	return m, nil
}

func (m *Model) query() string {
	if m.screen == search {
		return m.input.Value()
	}
	return m.filter
}

func (m *Model) prompt(mode screen) {
	m.screen = mode
	input := textinput.New()
	m.input = &input
	m.input.SetWidth(max(1, m.width-12))
	m.input.Prompt = "› "
	m.input.CharLimit = 256
	styles := m.input.Styles()
	styles.Cursor.Blink = false
	m.input.SetStyles(styles)
	m.input.Focus()
	if mode == search {
		m.input.Placeholder = "Filter by name, source, target or state"
		m.input.SetValue(m.filter)
	} else {
		m.input.Placeholder = "owner/repo, org:name or enterprise:slug"
		m.suggestion = -1
	}
}

func (m *Model) typeInput(msg tea.Msg) tea.Cmd {
	old := m.input.Value()
	cmd := form.UpdateText(m.input, msg)
	if old == m.input.Value() {
		return cmd
	}
	if m.screen == search {
		return m.applyFilter(m.input.Value(), 0)
	}
	if m.report != nil && m.report.searching {
		m.report.filter(m.input.Value())
		m.offset = 0
	}
	return cmd
}

func (m *Model) inputKey(key tea.KeyPressMsg) tea.Cmd {
	switch key.String() {
	case "esc":
		if m.scope.Kind == "" {
			return tea.Quit
		}
		mode := m.screen
		m.screen = browse
		if mode == search {
			return m.applyFilter(m.filter, m.selected().ID)
		}
		return nil
	case "tab", "down", "up", "shift+tab":
		if m.screen == switchScope && len(m.recent) > 0 {
			d := 1
			if key.String() == "up" || key.String() == "shift+tab" {
				d = -1
			}
			if m.suggestion < 0 && d < 0 {
				m.suggestion = 0
			}
			m.suggestion = (m.suggestion + d + len(m.recent)) % len(m.recent)
			m.input.SetValue(m.recent[m.suggestion].String())
			m.input.CursorEnd()
		}
		return nil
	case "enter":
		if m.screen == search {
			m.filter = m.input.Value()
			m.screen = browse
			return nil
		}
		s, err := rules.ParseScope(m.input.Value())
		if err != nil {
			m.problem = err.Error()
			return nil
		}
		m.screen, m.filter = browse, ""
		return m.load(s, 0)
	}
	return m.typeInput(key)
}

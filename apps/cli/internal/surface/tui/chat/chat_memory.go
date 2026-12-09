package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/memory"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
)

// memoryView is GET /v1/memory: the memories that match and the proposals waiting.
type memoryView struct {
	Memories   []memory.Memory `json:"memories"`
	Proposals  []memory.Memory `json:"proposals"`
	PinnedOver bool            `json:"pinned_over"`
}

// memoryAPI is the daemon's /v1/memory routes /memory uses.
type memoryAPI interface {
	Memories(ctx context.Context, dir, q string) (memoryView, error)
	EditMemory(ctx context.Context, id int64, body, tags string) error
	ForgetMemory(ctx context.Context, id int64) error
	ReviewMemory(ctx context.Context, id int64, approve bool) error
	PinMemory(ctx context.Context, id int64, pin bool) error
}

// daemonRequester is the part of the daemon client that builds and sends a request.
type daemonRequester interface {
	NewRequest(ctx context.Context, method, path string, body []byte) (*http.Request, error)
	HTTPClient() *http.Client
}

// memoryClient is memoryAPI over a daemon client.
type memoryClient struct{ c daemonRequester }

func (c memoryClient) call(ctx context.Context, method, path string, body, out any) error {
	var b []byte
	if body != nil {
		b, _ = json.Marshal(body)
	}
	r, err := c.c.NewRequest(ctx, method, path, b)
	if err != nil {
		return err
	}
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	res, err := c.c.HTTPClient().Do(r)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		var e struct{ Error string }
		_ = json.NewDecoder(io.LimitReader(res.Body, 4<<10)).Decode(&e)
		if e.Error != "" {
			return fmt.Errorf("%s", e.Error)
		}
		return fmt.Errorf("daemon %s: %s", path, res.Status)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(res.Body).Decode(out)
}

func (c memoryClient) Memories(ctx context.Context, dir, q string) (memoryView, error) {
	var v memoryView
	err := c.call(ctx, "GET", "/v1/memory?dir="+url.QueryEscape(dir)+"&q="+url.QueryEscape(q), nil, &v)
	return v, err
}

func (c memoryClient) EditMemory(ctx context.Context, id int64, body, tags string) error {
	return c.call(ctx, "PUT", fmt.Sprintf("/v1/memory/%d", id), map[string]string{"body": body, "tags": tags}, nil)
}

func (c memoryClient) ForgetMemory(ctx context.Context, id int64) error {
	return c.call(ctx, "DELETE", fmt.Sprintf("/v1/memory/%d", id), nil, nil)
}

func (c memoryClient) ReviewMemory(ctx context.Context, id int64, approve bool) error {
	verb := "reject"
	if approve {
		verb = "approve"
	}
	return c.call(ctx, "POST", fmt.Sprintf("/v1/memory/%d/%s", id, verb), map[string]string{}, nil)
}

func (c memoryClient) PinMemory(ctx context.Context, id int64, pin bool) error {
	verb := "unpin"
	if pin {
		verb = "pin"
	}
	return c.call(ctx, "POST", fmt.Sprintf("/v1/memory/%d/%s", id, verb), map[string]string{}, nil)
}

// memoryPanel is /memory's state.
type memoryPanel struct {
	view      *memoryView // nil while it loads
	err       string
	query     string
	searching bool
	sel       int
	edit      *textarea.Model
	forget    bool // asking to confirm forgetting the selected memory
	note      string
}

// memoryMsg carries a /memory list or the outcome of a change; note says what changed.
type memoryMsg struct {
	v    memoryView
	err  error
	note string
}

func (m chatView) memoryAPI() (memoryAPI, bool) {
	if a, ok := m.cfg.(memoryAPI); ok {
		return a, true
	}
	if r, ok := m.cfg.(daemonRequester); ok {
		return memoryClient{r}, true
	}
	return nil, false
}

// memoryDir is the folder whose project memories /memory lists: the open session's, else the chat's.
func (m chatView) memoryDir() string {
	if s, ok := m.session(); ok && s.dir != "" {
		return s.dir
	}
	return m.dir
}

// openMemory is /memory: the project's and the user's memories, and the proposals waiting.
func (m chatView) openMemory() (tea.Model, tea.Cmd) {
	if _, ok := m.memoryAPI(); !ok {
		m.system("/memory needs a daemon this chat can reach")
		return m, nil
	}
	m.mem, m.overlay = memoryPanel{}, overlayMemory
	return m, m.memoryDo("", nil)
}

// memoryDo runs change (when set), then reloads the list with the panel's query.
func (m chatView) memoryDo(note string, change func(context.Context, memoryAPI) error) tea.Cmd {
	a, _ := m.memoryAPI()
	dir, q := m.memoryDir(), m.mem.query
	if m.allProj {
		dir = ""
	}
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		if change != nil {
			if err := change(ctx, a); err != nil {
				return memoryMsg{err: err}
			}
		}
		v, err := a.Memories(ctx, dir, q)
		return memoryMsg{v: v, err: err, note: note}
	}
}

func (m chatView) memoryLoaded(msg memoryMsg) chatView {
	if msg.err != nil {
		m.mem.err = msg.err.Error()
		return m
	}
	cur, had := m.memSelected()
	m.mem.err, m.mem.note = "", msg.note
	m.mem.view = &msg.v
	m.mem.sel = min(m.mem.sel, max(len(m.memRows())-1, 0))
	if i := slices.IndexFunc(m.memRows(), func(x memory.Memory) bool { return x.ID == cur.ID }); had && i >= 0 {
		m.mem.sel = i // a pin reorders the list; the selection stays on the same memory
	}
	return m
}

// memRows is every selectable memory: the proposals first, then the memories.
func (m chatView) memRows() []memory.Memory {
	if m.mem.view == nil {
		return nil
	}
	return slices.Concat(m.mem.view.Proposals, m.mem.view.Memories)
}

func (m chatView) memSelected() (memory.Memory, bool) {
	rows := m.memRows()
	if m.mem.sel < 0 || m.mem.sel >= len(rows) {
		return memory.Memory{}, false
	}
	return rows[m.mem.sel], true
}

func (m chatView) memoryKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	p := &m.mem
	if p.edit != nil {
		switch k {
		case "esc":
			p.edit = nil
		case "enter":
			body := strings.TrimSpace(p.edit.Value())
			mm, ok := m.memSelected()
			if body == "" || !ok {
				return m, nil
			}
			p.edit = nil
			return m, m.memoryDo(fmt.Sprintf("#%d saved", mm.ID), func(ctx context.Context, a memoryAPI) error {
				return a.EditMemory(ctx, mm.ID, body, mm.Tags)
			})
		default:
			return m.memoryInput(msg)
		}
		return m, nil
	}
	if p.searching {
		switch k {
		case "esc":
			p.searching, p.query = false, ""
			return m, m.memoryDo("", nil)
		case "enter":
			p.searching, p.sel = false, 0
			return m, m.memoryDo("", nil)
		case "backspace":
			if r := []rune(p.query); len(r) > 0 {
				p.query = string(r[:len(r)-1])
			}
		default:
			if msg.Text != "" {
				p.query += msg.Text
			}
		}
		return m, nil
	}
	if p.forget {
		p.forget = false
		if mm, ok := m.memSelected(); ok && k == "y" {
			return m, m.memoryDo(fmt.Sprintf("#%d forgotten", mm.ID), func(ctx context.Context, a memoryAPI) error {
				return a.ForgetMemory(ctx, mm.ID)
			})
		}
		return m, nil
	}
	rows := m.memRows()
	mm, ok := m.memSelected()
	proposal := ok && mm.Status == memory.Proposed
	switch k {
	case "esc", "q":
		if p.query != "" {
			p.query = ""
			return m, m.memoryDo("", nil)
		}
		m.overlay, m.mem = overlayNone, memoryPanel{}
	case "/":
		p.searching = true
	case "up", "k":
		if len(rows) > 0 {
			p.sel = wrapStep(p.sel, -1, len(rows))
		}
	case "down", "j":
		if len(rows) > 0 {
			p.sel = wrapStep(p.sel, 1, len(rows))
		}
	case "a", "r":
		if proposal {
			note := fmt.Sprintf("#%d approved", mm.ID)
			if k == "r" {
				note = fmt.Sprintf("#%d rejected", mm.ID)
			}
			return m, m.memoryDo(note, func(ctx context.Context, a memoryAPI) error {
				return a.ReviewMemory(ctx, mm.ID, k == "a")
			})
		}
	case "e", "enter":
		if ok && !proposal {
			in := newComposer(m.th)
			in.CharLimit = memory.MaxBody
			in.Placeholder = "What to remember"
			in.SetValue(mm.Body)
			in.CursorEnd()
			p.edit = &in
		}
	case "p":
		if ok && !proposal {
			note := fmt.Sprintf("#%d pinned", mm.ID)
			if mm.Pinned {
				note = fmt.Sprintf("#%d unpinned", mm.ID)
			}
			return m, m.memoryDo(note, func(ctx context.Context, a memoryAPI) error {
				return a.PinMemory(ctx, mm.ID, !mm.Pinned)
			})
		}
	case "x", "delete":
		if ok && !proposal {
			p.forget = true
		}
	}
	return m, nil
}

func (m chatView) memoryInput(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.mem.edit == nil {
		return m, nil
	}
	in := m.memoryEditor(m.width, m.height)
	in, cmd := in.Update(msg)
	m.mem.edit = &in
	return m, cmd
}

func (m chatView) memoryEditor(w, h int) textarea.Model {
	bw, bh := m.boxSize(w, h)
	in := *m.mem.edit
	in.MaxHeight = max(min(h-7, bh-5, 10), 1)
	in.SetWidth(bw - 4)
	return in
}

// memoryHint is a memory's details: scope, the agent that wrote it, its uses, topic and tags.
func memoryHint(mm memory.Memory) string {
	parts := []string{mm.Scope}
	if mm.Pinned {
		parts = append([]string{"pinned"}, parts...)
	}
	if mm.Agent != "" {
		parts = append(parts, "by "+mm.Agent)
	}
	if mm.Status != memory.Proposed {
		parts = append(parts, fmt.Sprintf("%d use%s", mm.Uses, plural(mm.Uses)))
	}
	if mm.Topic != "" {
		parts = append(parts, mm.Topic)
	}
	if mm.Tags != "" {
		parts = append(parts, "["+mm.Tags+"]")
	}
	return strings.Join(parts, " · ")
}

// memoryBox is /memory: proposals to approve or reject, then the memories, with search, edit and forget.
func (m chatView) memoryBox(screen []string, w, h int) []string {
	bw, bh := m.boxSize(w, h)
	t := m.th
	p := m.mem
	mm, ok := m.memSelected()
	if p.edit != nil && ok {
		foot := "  " + keyHints(t, "enter", "save", "shift+enter", "newline", "esc", "cancel")
		box := m.floatBox(bw, bh, fmt.Sprintf("Edit memory #%d", mm.ID), "", nil, 0, foot)
		in := m.memoryEditor(w, h)
		var rows []string
		for _, line := range strings.Split(in.View(), "\n") {
			rows = append(rows, fill(on(t.Focus), bw, "  "+line))
		}
		box = slices.Insert(box, 3, rows...)
		return m.overBox(screen, box, w)
	}
	var items []boxItem
	switch {
	case p.err != "":
		items = append(items, boxItem{glyph: t.G.Fail, color: t.Err, label: p.err, static: true})
	case p.view == nil:
		items = append(items, boxItem{label: "reading memories…", static: true})
	}
	item := func(mm memory.Memory) boxItem {
		c := t.Info
		if mm.Scope == memory.User {
			c = t.Accent
		}
		return boxItem{glyph: fmt.Sprintf("#%d", mm.ID), color: c, label: kit.Clean(mm.Body), hint: memoryHint(mm)}
	}
	if v := p.view; v != nil {
		if len(v.Proposals) > 0 {
			items = append(items, boxItem{group: "Proposals: agents asked to remember these about you"})
			for _, mm := range v.Proposals {
				it := item(mm)
				it.color, it.key = t.Warn, "a/r"
				items = append(items, it)
			}
		}
		items = append(items, boxItem{group: "Memories: this project and you"})
		if v.PinnedOver {
			items = append(items, boxItem{glyph: "!", color: t.Warn, label: "Pinned memories take over half the block; the extra ones compete with the rest", static: true})
		}
		for _, mm := range v.Memories {
			items = append(items, item(mm))
		}
		if len(v.Memories) == 0 {
			empty := "No memories yet: agents add them as they work, or run smithy memory add"
			if p.query != "" {
				empty = "No memory matches " + p.query
			}
			items = append(items, boxItem{label: empty, static: true})
		}
		items = append(items, boxItem{label: "smithy memory export saves them as markdown", static: true})
	}
	title := "Memory · " + m.scopeTag()
	if p.query != "" || p.searching {
		title = "/" + p.query
	}
	if p.note != "" && !p.searching {
		title += "   " + p.note
	}
	pin := "pin"
	if ok && mm.Pinned {
		pin = "unpin"
	}
	pairs := []string{"↑↓", "select", "/", "search", "e", "edit", "p", pin, "x", "forget", "esc", "close"}
	if ok && mm.Status == memory.Proposed {
		pairs = []string{"↑↓", "select", "a", "approve", "r", "reject", "/", "search", "esc", "close"}
	}
	switch {
	case p.searching:
		pairs = []string{"enter", "search", "esc", "clear"}
	case p.forget && ok:
		title = fmt.Sprintf("Forget memory #%d?", mm.ID)
		pairs = []string{"y", "forget", "esc", "cancel"}
	}
	return m.overBox(screen, m.floatBox(bw, bh, title, "", items, p.sel, "  "+keyHints(t, pairs...)), w)
}

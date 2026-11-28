//go:build harness

package chat

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/internal/tui/kit"
	"github.com/charmbracelet/x/ansi"
)

// maxQueue caps the messages waiting for one session's turn to end.
const maxQueue = 20

// busy reports whether session id is in a turn: working or waiting on a question.
func (m chatView) busy(id string) bool {
	if id == "" {
		return false
	}
	for _, s := range m.sessions {
		if s.id == id {
			return s.state == "running" || s.state == "waiting"
		}
	}
	return false
}

// enqueue keeps text for when session id's turn ends; a message taken back with up goes back
// to the head of the queue.
func (m *chatView) enqueue(id, text string) {
	if m.queues == nil {
		m.queues = map[string][]string{}
	}
	q := m.queues[id]
	if len(q) >= maxQueue {
		m.status("the queue is full; wait for the turn to end")
		return
	}
	if m.qEdit {
		q = append([]string{text}, q...)
	} else {
		q = append(q, text)
	}
	m.queues[id], m.qEdit = q, false
}

// takeQueued puts the next queued message of the open session in the input to edit; an empty
// input then drops it.
func (m *chatView) takeQueued() {
	q := m.queues[m.current]
	m.input.SetValue(q[0])
	m.input.CursorEnd()
	m.queues[m.current], m.qEdit = q[1:], true
}

// drain sends the next queued message of every session whose turn has ended.
func (m *chatView) drain() tea.Cmd {
	if !m.busy(m.current) {
		m.stopAsked = false
	}
	if m.sess == nil {
		return nil
	}
	var cmds []tea.Cmd
	for id, q := range m.queues {
		if len(q) == 0 || m.busy(id) || (id == m.current && (m.qEdit || m.overlay == overlayQueue)) {
			continue
		}
		text, api := q[0], m.sess
		m.queues[id] = q[1:]
		m.track(id, "working")
		cmds = append(cmds, func() tea.Msg {
			ctx, cancel := daemonCtx()
			defer cancel()
			if err := api.SendSession(ctx, id, text); err != nil {
				return sessionErrMsg{what: "send", err: err}
			}
			return nil
		})
	}
	return tea.Batch(cmds...)
}

type queuePanel struct {
	sel          int
	edit         *textarea.Model
	confirmClear bool
}

func (m chatView) openQueue() chatView {
	m.queue = queuePanel{}
	m.overlay = overlayQueue
	return m
}

func (m chatView) queueLabel(w int) string {
	_, left, right := m.grid(w)
	label := fmt.Sprintf("%d queued · /queue to manage", len(m.queues[m.current]))
	return ansi.Truncate(label, max(right-left-1, 0), "…")
}

func (m chatView) queueKey(msg tea.KeyPressMsg) (chatView, tea.Cmd) {
	q := m.queues[m.current]
	k := msg.String()
	if m.queue.edit != nil {
		switch k {
		case "esc":
			m.queue.edit = nil
		case "enter":
			if text := strings.TrimSpace(m.queue.edit.Value()); text != "" {
				q[m.queue.sel] = text
				m.queue.edit = nil
			}
		default:
			return m.queueInput(msg)
		}
		return m, nil
	}
	if m.queue.confirmClear {
		m.queue.confirmClear = false
		if k == "y" {
			delete(m.queues, m.current)
			m.queue.sel = 0
		}
		return m, nil
	}
	if k == "esc" || k == "q" {
		m.overlay = overlayNone
		return m, m.drain()
	}
	if len(q) == 0 {
		return m, nil
	}
	i := m.queue.sel
	switch k {
	case "up":
		m.queue.sel = wrapStep(i, -1, len(q))
	case "down":
		m.queue.sel = wrapStep(i, 1, len(q))
	case "left", "right":
		j := max(i-1, 0)
		if k == "right" {
			j = min(i+1, len(q)-1)
		}
		q[i], q[j] = q[j], q[i]
		m.queue.sel = j
	case "enter":
		in := newComposer(m.th)
		in.CharLimit = 0
		in.Placeholder = "Enter a message"
		in.SetValue(q[i])
		in.CursorEnd()
		m.queue.edit = &in
	case "x", "delete":
		m.queues[m.current] = slices.Delete(q, i, i+1)
		m.queue.sel = min(i, max(len(q)-2, 0))
	case "c":
		m.queue.confirmClear = true
	}
	return m, nil
}

func (m chatView) queueInput(msg tea.Msg) (chatView, tea.Cmd) {
	if m.queue.edit == nil {
		return m, nil
	}
	in := m.queueEditor(m.width, m.height)
	in, cmd := in.Update(msg)
	m.queue.edit = &in
	return m, cmd
}

func (m chatView) queueEditor(w, h int) textarea.Model {
	bw, bh := m.boxSize(w, h)
	in := *m.queue.edit
	in.MaxHeight = max(min(h-7, bh-5, 10), 1)
	in.SetWidth(bw - 4)
	return in
}

func (m chatView) queueBox(screen []string, w, h int) []string {
	bw, bh := m.boxSize(w, h)
	t := m.th
	if m.queue.edit != nil {
		foot := "  " + keyHints(t, "enter", "save", "shift+enter", "newline", "esc", "cancel")
		box := m.floatBox(bw, bh, "Edit queued message", "", nil, 0, foot)
		in := m.queueEditor(w, h)
		var rows []string
		for _, line := range strings.Split(in.View(), "\n") {
			rows = append(rows, fill(on(t.Focus), bw, "  "+line))
		}
		box = slices.Insert(box, 3, rows...)
		return m.overBox(screen, box, w)
	}
	q := m.queues[m.current]
	var items []boxItem
	for i, text := range q {
		label := strings.TrimSpace(kit.Clean(text))
		if label == "" {
			label = "(empty)"
		}
		items = append(items, boxItem{glyph: fmt.Sprint(i + 1), color: t.Dim, label: label})
	}
	if len(items) == 0 {
		items = append(items, boxItem{label: "No queued messages", static: true})
	}
	title := "Queue"
	foot := "  " + keyHints(t, "↑↓", "select", "←→", "move", "enter", "edit", "x", "delete", "c", "clear")
	if len(q) == 0 {
		foot = "  " + keyHints(t, "esc", "close")
	}
	if m.queue.confirmClear {
		title = "Clear all queued messages?"
		foot = "  " + keyHints(t, "y", "clear", "esc", "cancel")
	}
	return m.overBox(screen, m.floatBox(bw, bh, title, "", items, m.queue.sel, foot), w)
}

// switchTab opens the tab d steps away in the tab strip, the unsent new session counting as one.
func (m *chatView) switchTab(d int) {
	var ids []string
	for _, s := range m.listed() {
		ids = append(ids, s.id)
	}
	if m.current == "" {
		ids = append(ids, "")
	}
	if len(ids) < 2 {
		return
	}
	i := 0
	for j, id := range ids {
		if id == m.current {
			i = j
		}
	}
	m.open(ids[(i+d+len(ids))%len(ids)])
}

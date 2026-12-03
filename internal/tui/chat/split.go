//go:build harness

package chat

import (
	"strings"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// splitMin is the narrowest terminal that shows two sessions side by side.
const splitMin = 160

// splitOn reports whether the screen shows two panes: a second session is open beside the
// focused one and the terminal is wide enough. The focused pane is always m.current, so every key,
// command and overlay acts on it; the other pane's session is m.pair with its own composer.
func (m chatView) splitOn() bool { return m.pair != "" && m.width >= splitMin }

// paneW is one pane's width; a divider column sits between the two.
func (m chatView) paneW() int { return (max(m.width, 20) - 1) / 2 }

// pairLeft is the session in the left pane.
func (m chatView) pairLeft() string {
	if m.pairRight {
		return m.current
	}
	return m.pair
}

// openPair shows session id in the pane beside the focused one (or replaces what it shows).
func (m *chatView) openPair(id string) {
	if id == "" || id == m.current || m.width < splitMin {
		return
	}
	if m.pair == "" {
		m.pairIn, m.pairRight = newComposer(m.th), true
		m.pairIn.Blur()
	}
	m.pair = id
	m.sizeInputs()
}

// swapPane moves focus to the other pane; the panes keep their places.
func (m *chatView) swapPane() {
	if m.pair == "" {
		return
	}
	other, to := m.current, m.pair
	m.pair = ""
	m.open(to)
	m.pair = other
	m.input, m.pairIn = m.pairIn, m.input
	m.runEdit, m.pairRunEdit = m.pairRunEdit, m.runEdit
	m.input.Focus()
	m.pairIn.Blur()
	m.pairRight = !m.pairRight
}

// closePane closes the focused pane; the other one fills the screen.
func (m *chatView) closePane() {
	if m.pair == "" {
		return
	}
	m.swapPane()
	m.pair, m.pairIn, m.pairRunEdit = "", textarea.Model{}, false
	m.sizeInputs()
}

// splitKey handles the split's keys: alt+1 and alt+2 (ctrl+] and ctrl+\ on any terminal) focus a pane, ctrl+x closes the focused one.
func (m *chatView) splitKey(k string) bool {
	if !m.splitOn() {
		return false
	}
	switch k {
	case "alt+1", "alt+2", "ctrl+]", "ctrl+\\":
		if (paneN(k) == 1) == m.pairRight {
			return true
		}
		m.swapPane()
		return true
	case "ctrl+x":
		m.closePane()
		return true
	}
	return false
}

// splitClick focuses the pane a click lands in; false when the click is for the focused pane,
// with x moved into that pane's columns.
func (m *chatView) splitClick(msg tea.MouseClickMsg) (tea.MouseClickMsg, bool) {
	if !m.splitOn() || msg.Y < headRows || msg.Y >= m.height-1 {
		return msg, false
	}
	pw := m.paneW()
	right := msg.X > pw
	if right != m.pairRight {
		if right {
			msg.X -= pw + 1
		}
		return msg, false
	}
	m.swapPane()
	return msg, true
}

func (m *chatView) sizeInputs() {
	w := m.width
	if m.splitOn() || m.btwOn() {
		w = m.tw()
	}
	m.input.SetWidth(max(w-2*m.pad()-4, 1))
	if m.pair != "" {
		m.pairIn.SetWidth(max(w-2*m.pad()-4, 1))
	}
}

// pairView is the other pane's session drawn through a copy of the chat, so it renders like
// the focused one without touching its state.
func (m chatView) pairView() chatView {
	o := m
	o.at = &anchor{}
	o.current, o.pair, o.msgs = m.pair, m.current, m.convs[m.pair]
	o.offset, o.focus, o.overlay, o.shimmer, o.images = 0, -1, overlayNone, 0, nil
	o.input = m.pairIn
	o.th.Accent = o.th.Dim
	o.context = nil
	if r, ok := m.contexts[m.pair]; ok {
		o.context = &r
	}
	return o
}

// paneTitle is a pane's top row: its key, title and state, bright on the focused pane.
func (m chatView) paneTitle(id, key string, on bool, w int) string {
	t := m.th
	title, state := id, ""
	for _, s := range m.sessions {
		if s.id == id {
			title, state = s.title, s.state
		}
	}
	if id == "" {
		title = "new session"
	}
	st := t.Fg(t.Dim)
	mark := " "
	if on {
		st, mark = t.Fg(t.Text), m.railMark(true)
	}
	lead := strings.Repeat(" ", m.pad()-1) + t.Fg(t.Accent).Render(mark) + " " + t.Fg(t.Muted).Render(key) + "  "
	tail := ""
	if state != "" {
		tail = "  " + t.Fg(t.Dim).Render(state)
	}
	room := max(w-ansi.StringWidth(lead)-ansi.StringWidth(tail)-1, 1)
	return padTo(lead+st.Render(ansi.Truncate(title, room, "…"))+tail, w)
}

func padTo(s string, w int) string {
	s = ansi.Truncate(s, w, "")
	return s + strings.Repeat(" ", max(w-ansi.StringWidth(s), 0))
}

// splitBody lays the two panes side by side under the header.
func (m chatView) splitBody() []string {
	pw := m.paneW()
	f, o := m.body(), m.pairView().body()
	for len(f) < len(o) {
		f = append([]string{""}, f...)
	}
	for len(o) < len(f) {
		o = append([]string{""}, o...)
	}
	l, r := f, o
	lid, rid := m.current, m.pair
	if !m.pairRight {
		l, r, lid, rid = o, f, m.pair, m.current
	}
	div := m.th.Fg(m.th.Dim).Render(m.railMark(false))
	out := []string{m.paneTitle(lid, paneKey(1), lid == m.current, pw) + div + m.paneTitle(rid, paneKey(2), rid == m.current, pw)}
	for i := range l {
		out = append(out, padTo(l[i], pw)+div+padTo(r[i], pw))
	}
	return out
}

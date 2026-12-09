package chat

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
)

type sessionForkAPI interface {
	ForkSession(ctx context.Context, id string, at int64) (api.Session, error)
}

type sessionForkedMsg struct {
	s   api.Session
	err error
}

// forkPoint is one message of a session a fork can start from: its event seq and a short line.
type forkPoint struct {
	seq       int64
	who, text string
}

// maxForkPoints caps the messages the /fork pick list keeps per session (the newest).
const maxForkPoints = 200

// notePoint records a session_message of session id as a place to fork from.
func (m *chatView) notePoint(id, role, text string) {
	if m.evSeq == 0 {
		return
	}
	if m.forkPts == nil {
		m.forkPts = map[string][]forkPoint{}
	}
	who := "you"
	if role != "user" {
		who = "agent"
	}
	m.forkPts[id] = append(m.forkPts[id], forkPoint{seq: m.evSeq, who: who, text: kit.Short(strings.Join(strings.Fields(kit.Clean(text)), " "), 120)})
	if pts := m.forkPts[id]; len(pts) > maxForkPoints {
		m.forkPts[id] = pts[len(pts)-maxForkPoints:]
	}
}

// forkCommand is /fork: the open session from its last message, or /fork pick to choose one.
func (m chatView) forkCommand(arg string) (tea.Model, tea.Cmd) {
	s := m.openSession()
	if s == nil {
		m.system("open a session first to fork it")
		return m, nil
	}
	if _, ok := m.sess.(sessionForkAPI); !ok {
		m.system("this daemon cannot fork sessions")
		return m, nil
	}
	switch arg {
	case "":
		return m, m.fork(s.id, 0)
	case "pick":
		if len(m.forkPts[s.id]) == 0 {
			m.system("no message to fork from yet")
			return m, nil
		}
		m.overlay, m.forkSel = overlayFork, 0
		return m, nil
	}
	m.system("usage: /fork [pick]")
	return m, nil
}

func (m chatView) fork(id string, at int64) tea.Cmd {
	client := m.sess.(sessionForkAPI)
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		s, err := client.ForkSession(ctx, id, at)
		return sessionForkedMsg{s: s, err: err}
	}
}

func (m *chatView) forked(msg sessionForkedMsg) {
	if msg.err != nil {
		m.system(m.th.G.Fail + " could not fork: " + msg.err.Error())
		return
	}
	m.meta(msg.s.ID, msg.s)
	m.open(msg.s.ID)
	m.status("forked " + msg.s.ForkOf + " into " + msg.s.ID + ": the parent is unchanged")
}

// forkList is the open session's fork points, newest first.
func (m chatView) forkList() []forkPoint {
	pts := m.forkPts[m.current]
	out := make([]forkPoint, len(pts))
	for i, p := range pts {
		out[len(pts)-1-i] = p
	}
	return out
}

func (m chatView) forkKey(k string) (chatView, tea.Cmd) {
	pts := m.forkList()
	switch k {
	case "esc", "q":
		m.overlay = overlayNone
	case "up":
		m.forkSel = wrapStep(m.forkSel, -1, len(pts))
	case "down":
		m.forkSel = wrapStep(m.forkSel, 1, len(pts))
	case "enter":
		if m.forkSel < len(pts) {
			m.overlay = overlayNone
			return m, m.fork(m.current, pts[m.forkSel].seq)
		}
	}
	return m, nil
}

func (m chatView) forkBox(screen []string, w, h int) []string {
	bw, bh := m.boxSize(w, h)
	t := m.th
	var items []boxItem
	for _, p := range m.forkList() {
		c := t.Dim
		if p.who == "agent" {
			c = t.Info
		}
		items = append(items, boxItem{glyph: p.who, color: c, label: p.text})
	}
	foot := "  " + keyHints(t, "↑↓", "select", "enter", "fork", "esc", "close")
	return m.overBox(screen, m.floatBox(bw, bh, "Fork from a message", "", items, m.forkSel, foot), w)
}

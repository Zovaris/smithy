package chat

import (
	"context"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

type sessionCutAPI interface {
	CutSession(ctx context.Context, id string) (api.Session, error)
}

type sessionCutMsg struct {
	id  string
	s   api.Session
	err error
}

// cutCommand is /cut: the open session continues in a new one that starts from its compact
// summary, so a long history stops weighing on the screen and the daemon. The old session keeps
// its history and says where it went on.
func (m chatView) cutCommand(arg string) (tea.Model, tea.Cmd) {
	if arg != "" {
		m.system("usage: /cut")
		return m, nil
	}
	s := m.openSession()
	if s == nil {
		m.system("open a session first to cut it")
		return m, nil
	}
	client, ok := m.sess.(sessionCutAPI)
	if !ok {
		m.system("this daemon cannot cut sessions")
		return m, nil
	}
	id := s.id
	m.status("cutting " + id + ": summarizing first if it has no summary yet")
	return m, func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		out, err := client.CutSession(ctx, id)
		return sessionCutMsg{id: id, s: out, err: err}
	}
}

func (m *chatView) cut(msg sessionCutMsg) {
	if msg.err != nil {
		m.system(m.th.G.Fail + " could not cut: " + msg.err.Error())
		return
	}
	m.meta(msg.s.ID, msg.s)
	m.open(msg.s.ID)
	m.status("cut " + msg.id + ": continuing in " + msg.s.ID + " from the summary; the old session keeps its history")
}

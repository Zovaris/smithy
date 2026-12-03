//go:build harness

package chat

import (
	"context"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/internal/api"
)

type sessionArchiveAPI interface {
	SetSessionArchived(ctx context.Context, id string, archived bool) (api.Session, error)
}

type sessionArchivedMsg struct {
	s   api.Session
	err error
}

// archiveSelected is x in the agents panel: it archives the selected session, or brings it back
// when the panel lists the archived ones.
func (m chatView) archiveSelected() (tea.Model, tea.Cmd) {
	l := m.listed()
	if m.agentSel >= len(l) {
		return m, nil
	}
	a, ok := m.sess.(sessionArchiveAPI)
	if !ok {
		m.status("this daemon does not archive sessions")
		return m, nil
	}
	id, on := l[m.agentSel].id, !l[m.agentSel].archived
	return m, func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		s, err := a.SetSessionArchived(ctx, id, on)
		return sessionArchivedMsg{s: s, err: err}
	}
}

// archiveStale is X in the agents panel: it archives every finished or failed session the panel
// folds as older, the same archive x does one at a time.
func (m chatView) archiveStale() (tea.Model, tea.Cmd) {
	ids := m.staleIDs()
	a, ok := m.sess.(sessionArchiveAPI)
	if len(ids) == 0 || !ok {
		if !ok {
			m.status("this daemon does not archive sessions")
		}
		return m, nil
	}
	cmds := make([]tea.Cmd, len(ids))
	for i, id := range ids {
		cmds[i] = func() tea.Msg {
			ctx, cancel := daemonCtx()
			defer cancel()
			s, err := a.SetSessionArchived(ctx, id, true)
			return sessionArchivedMsg{s: s, err: err}
		}
	}
	return m, tea.Batch(cmds...)
}

func (m *chatView) sessionArchived(msg sessionArchivedMsg) {
	if msg.err != nil {
		m.status("archive: " + msg.err.Error())
		return
	}
	if s := m.sessionByID(msg.s.ID); s != nil {
		s.archived = msg.s.Archived
	}
	m.agentSel = min(m.agentSel, max(len(m.listed())-1, 0))
	if msg.s.Archived {
		m.status("archived " + msg.s.ID + ": v lists archived sessions")
	} else {
		m.status("unarchived " + msg.s.ID)
	}
}

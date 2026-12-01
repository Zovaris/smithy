//go:build harness

package chat

import (
	"context"

	tea "charm.land/bubbletea/v2"
)

type sessionCompactAPI interface {
	CompactSession(context.Context, string) error
}

type sessionCompactMsg struct {
	id  string
	err error
}

func (m chatView) compactCommand() (tea.Model, tea.Cmd) {
	s := m.openSession()
	if s == nil {
		m.system("open a session first to compact its context")
		return m, nil
	}
	client, ok := m.sess.(sessionCompactAPI)
	if !ok {
		m.system("this daemon does not support compaction")
		return m, nil
	}
	id := s.id
	return m, func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		return sessionCompactMsg{id: id, err: client.CompactSession(ctx, id)}
	}
}

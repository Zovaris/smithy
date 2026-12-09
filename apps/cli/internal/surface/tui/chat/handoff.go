package chat

import (
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

type handoffAPI interface {
	Handoff(ctx context.Context, id, to, path string) (api.Handoff, error)
}

type handoffMsg struct {
	id  string
	h   api.Handoff
	err error
}

const handoffWait = 4*time.Minute + 30*time.Second

// handoffArgs splits /handoff's argument into the harness after "to" and the path; the web's
// features/chat/handoff.ts reads it the same way.
func handoffArgs(arg string) (to, path string) {
	f := strings.Fields(arg)
	var rest []string
	for i := 0; i < len(f); i++ {
		if f[i] == "to" && i+1 < len(f) && to == "" {
			to = f[i+1]
			i++
			continue
		}
		rest = append(rest, f[i])
	}
	return to, strings.Join(rest, " ")
}

// handoffCommand is /handoff [to <harness>] [path]: a subagent writes the open session's handoff
// file; with to, a session on that harness starts from it and opens here.
func (m chatView) handoffCommand(arg string) (tea.Model, tea.Cmd) {
	s := m.openSession()
	if s == nil {
		m.system("open a session first: /handoff writes the open session's handoff")
		return m, nil
	}
	a, ok := m.sess.(handoffAPI)
	if !ok {
		m.system("this daemon does not write handoffs")
		return m, nil
	}
	to, path := handoffArgs(arg)
	id := s.id
	if to != "" {
		m.status("writing the handoff for " + to + "…")
	} else {
		m.status("writing the handoff…")
	}
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), handoffWait)
		defer cancel()
		h, err := a.Handoff(ctx, id, to, path)
		return handoffMsg{id: id, h: h, err: err}
	}
}

func (m *chatView) handoffDone(msg handoffMsg) {
	if msg.err != nil {
		m.into(msg.id, chatMsg{who: "daemon", kind: "system", text: "could not write the handoff: " + msg.err.Error()})
		return
	}
	if msg.h.Migrated == "" {
		m.status("handoff written: " + msg.h.Path + " · /handoff to <agent> starts a session from a new one")
		return
	}
	m.open(msg.h.Migrated)
	m.status("continued in session " + msg.h.Migrated + " on " + strings.TrimSpace(msg.h.Agent+" "+msg.h.Model) + " from " + msg.h.Path)
}

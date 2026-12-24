package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
)

// KindSessionCut records on a session that /cut continued it in another ({to}).
const KindSessionCut = "session_cut"

// cutWait is how long a /cut waits for the compact summary it starts when there is none.
const cutWait = 5 * time.Minute

// CutSession continues session id in a new one: the new session starts from the latest compact
// summary and the messages after it, on the same agent, model, effort and folder, so it loads
// without the long history. The old session keeps every event and gets CutTo; the new one has
// CutFrom, so a chain can be cut again and walked either way. With no summary yet, the session is
// compacted first.
func (sv *Server) CutSession(ctx context.Context, id string) (Session, error) {
	sv.mu.Lock()
	l := sv.sessions[id]
	if l == nil {
		sv.mu.Unlock()
		return Session{}, errNoSession
	}
	if l.s.CutTo != "" {
		to := l.s.CutTo
		sv.mu.Unlock()
		return Session{}, fmt.Errorf("%w: the session was already cut into %s", errBadRequest, to)
	}
	have := l.compaction.State == "done" && l.compaction.Summary != ""
	sv.mu.Unlock()
	if !have {
		if err := sv.CompactSession(id); err != nil {
			return Session{}, err
		}
		if err := sv.waitCompaction(ctx, id); err != nil {
			return Session{}, err
		}
	}

	sv.mu.Lock()
	l = sv.sessions[id]
	p, c, n := l.s, l.compaction, len(l.history)
	sv.mu.Unlock()
	if c.State != "done" || c.Summary == "" {
		return Session{}, fmt.Errorf("%w: there is no summary to continue from; try /compact first", errBadRequest)
	}
	evs, err := sv.st.SessionEvents(id, 1<<62)
	if err != nil {
		return Session{}, err
	}
	through, seen := min(c.Through, n), 0
	start := len(evs)
	for i, e := range evs {
		if e.Kind != KindSessionMessage {
			continue
		}
		if seen == through {
			start = i
			break
		}
		seen++
	}

	fid := newSessionID()
	if err := os.MkdirAll(filepath.Join(SessionsDir(), fid), 0o700); err != nil {
		return Session{}, err
	}
	now := time.Now().UTC()
	s := Session{ID: fid, Agent: p.Agent, Model: p.Model, Role: p.Role, Provider: p.Provider, Effort: p.Effort, Dir: p.Dir, Instructions: p.Instructions, Bot: p.Bot,
		Title: p.Title, Status: StatusDone, Created: now, Updated: now, Active: now, CutFrom: id}
	f := &live{s: s}
	sv.mu.Lock()
	defer sv.mu.Unlock()
	if l.s.CutTo != "" {
		return Session{}, fmt.Errorf("%w: the session was already cut into %s", errBadRequest, l.s.CutTo)
	}
	if _, err := sv.appendLocked(KindSessionStarted, fid, s); err != nil {
		return Session{}, err
	}
	sv.sessions[fid] = f
	for _, e := range evs[start:] {
		if !forkKinds[e.Kind] {
			continue
		}
		if _, err := sv.appendLocked(e.Kind, fid, e.Data); err != nil {
			return Session{}, err
		}
		if e.Kind == KindSessionMessage {
			var m struct{ Role, Text string }
			if json.Unmarshal(e.Data, &m) == nil {
				f.history = append(f.history, Exchange{m.Role, m.Text})
			}
		}
	}
	_ = sv.writeCompactionLocked(fid, compactionRecord{State: "done", Summary: c.Summary})
	note := fmt.Sprintf("Continued from %s (“%s”), cut after %d earlier messages. %s gets the summary of them and everything after it as context with your next message.", p.ID, line1(p.Title, 60), through, agentWho(p.Agent))
	_, _ = sv.appendLocked(KindSessionNotice, fid, map[string]string{"text": note})
	if _, err := sv.appendLocked(KindSessionCut, id, map[string]string{"to": fid}); err != nil {
		return Session{}, err
	}
	l.s.CutTo = fid
	return f.s, nil
}

// waitCompaction waits until session id's compaction ends, and fails when it did not produce a summary.
func (sv *Server) waitCompaction(ctx context.Context, id string) error {
	ctx, cancel := context.WithTimeout(ctx, cutWait)
	defer cancel()
	for {
		sv.mu.Lock()
		c := sv.sessions[id].compaction
		sv.mu.Unlock()
		switch c.State {
		case "done":
			return nil
		case "failed":
			return fmt.Errorf("%w: could not summarize the session: %s", errBadRequest, c.Detail)
		}
		select {
		case <-ctx.Done():
			return errors.New("timed out waiting for the session's summary")
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func (sv *Server) cutSession(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	s, err := sv.CutSession(r.Context(), r.PathValue("id"))
	if err != nil {
		sessionErr(w, err)
		return
	}
	writeJSON(w, 201, s)
}

func agentWho(agent string) string {
	if who := agents.DisplayName(agent); who != "" {
		return who
	}
	return "The agent"
}

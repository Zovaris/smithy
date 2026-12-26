package daemon

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/limits"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

// forkKinds are the events a fork copies from its parent: the conversation as it reads, not its
// status, usage, diffs or decisions.
var forkKinds = map[string]bool{
	KindSessionMessage: true,
	KindSessionText:    true,
	KindSessionTool:    true,
	KindSessionNotice:  true,
	KindSessionShell:   true,
}

// ForkSession starts a new session from session id's conversation up to its message at (the
// session_message event's seq; 0 for the last message). The fork keeps the parent's agent, model,
// effort and folder, records ForkOf and ForkAt, and never writes to the parent. Every runner gets
// the conversation replayed as context each turn, so the fork's next turn picks up from there;
// a conversation over the agent's prompt cap is summarized first when the agent can.
func (sv *Server) ForkSession(id string, at int64) (Session, error) {
	sv.mu.Lock()
	l := sv.sessions[id]
	var p Session
	var parentSummary compactionRecord
	if l != nil {
		p, parentSummary = l.s, l.compaction
	}
	sv.mu.Unlock()
	if l == nil {
		return Session{}, errNoSession
	}
	through := at
	if through <= 0 {
		through = math.MaxInt64
	}
	evs, err := sv.st.SessionEvents(id, through)
	if err != nil {
		return Session{}, err
	}
	cut := -1
	for i, e := range evs {
		if e.Kind == KindSessionMessage && (at <= 0 || e.Seq == at) {
			cut = i
		}
	}
	if cut < 0 {
		if at > 0 {
			return Session{}, fmt.Errorf("%w: at: not a message of session %s", errBadRequest, id)
		}
		return Session{}, fmt.Errorf("%w: the session has no message to fork from yet", errBadRequest)
	}
	at = evs[cut].Seq
	evs = evs[:cut+1]

	fid := newSessionID()
	if err := os.MkdirAll(filepath.Join(SessionsDir(), fid), 0o700); err != nil {
		return Session{}, err
	}
	now := time.Now().UTC()
	s := Session{ID: fid, Agent: p.Agent, Model: p.Model, Role: p.Role, Provider: p.Provider, Effort: p.Effort, Dir: p.Dir, Instructions: p.Instructions, Bot: p.Bot,
		Title: p.Title, Status: StatusDone, Created: now, Updated: now, Active: now, ForkOf: id, ForkAt: at}
	f := &live{s: s}
	sv.mu.Lock()
	if _, err := sv.appendLocked(KindSessionStarted, fid, s); err != nil {
		sv.mu.Unlock()
		return Session{}, err
	}
	sv.sessions[fid] = f
	for _, e := range evs {
		if !forkKinds[e.Kind] {
			continue
		}
		if _, err := sv.appendLocked(e.Kind, fid, e.Data); err != nil {
			sv.mu.Unlock()
			return Session{}, err
		}
		if e.Kind == KindSessionMessage {
			var m struct{ Role, Text string }
			if json.Unmarshal(e.Data, &m) == nil {
				f.history = append(f.history, Exchange{m.Role, m.Text})
			}
		}
	}
	if parentSummary.State == "done" && parentSummary.Summary != "" && parentSummary.Through <= len(f.history) {
		_ = sv.writeCompactionLocked(fid, compactionRecord{State: "done", Summary: parentSummary.Summary, Through: parentSummary.Through})
	}
	note, compact := forkNote(p, len(f.history), sv.effectiveHistoryLocked(f))
	_, _ = sv.appendLocked(KindSessionNotice, fid, map[string]string{"text": note})
	s = f.s
	sv.mu.Unlock()
	if compact {
		_ = sv.CompactSession(fid)
	}
	return s, nil
}

// forkNote tells how the fork's agent gets the conversation, and whether smithy should summarize
// it first: a runner replays it each turn, up to the agent's prompt cap.
func forkNote(p Session, n int, h []Exchange) (string, bool) {
	note := fmt.Sprintf("Forked from %s (“%s”) at message %d.", p.ID, line1(p.Title, 60), n)
	who := agents.DisplayName(p.Agent)
	if who == "" {
		who = "The agent"
	}
	limit := transcriptCap(p.Agent, p.Model)
	if strings.HasPrefix(p.Agent, "api:") || transcriptBytes(h) <= limit {
		return note + " " + who + " gets the conversation up to here as context with your next message.", false
	}
	note += fmt.Sprintf(" The conversation is longer than %s takes in one prompt (%d KiB)", who, limit>>10)
	if canCompact(p.Agent) {
		return note + ", so smithy summarizes the earlier part before your next message.", true
	}
	return note + ": only the newest part reaches it.", false
}

// transcriptCap is how much earlier conversation a CLI turn's prompt carries for agent (an API
// session keeps its messages instead).
// A context limit keeps it within the cap (about 4 bytes a token).
func transcriptCap(agent, model string) int {
	c := MaxTranscript
	if agent == "codex" {
		c = max(codexMaxTranscript, int(limits.Context("codex", model))*4)
	}
	if limit, _ := config.ContextLimit(agent, model); limit > 0 {
		c = min(c, int(limit)*4)
	}
	return c
}

// transcriptBytes is about what cliPrompt writes for h.
func transcriptBytes(h []Exchange) int {
	n := 0
	for _, x := range h {
		n += len(x.Text) + 8
	}
	return n
}

// canCompact reports whether agent's runner can summarize a conversation (cliRunner.Compact, apiRunner).
func canCompact(agent string) bool {
	switch agent {
	case "claude", "codex", "opencode":
		return true
	}
	return strings.HasPrefix(agent, "api:")
}

func (sv *Server) forkSession(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	var req struct {
		At int64 `json:"at"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		writeJSON(w, 400, map[string]string{"error": "body must be {\"at\":<message seq>} or empty"})
		return
	}
	s, err := sv.ForkSession(r.PathValue("id"), req.At)
	if err != nil {
		sessionErr(w, err)
		return
	}
	writeJSON(w, 201, s)
}

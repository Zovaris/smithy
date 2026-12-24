package daemon

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// This file is what happens when a person says in a chat which model does the work: this conversation, the
// idea of this thread or everything from now on.

// KindSessionBuilds is the model a person named in a conversation for the idea it becomes.
const KindSessionBuilds = "session_builds"

const (
	useModel  = "Use it"
	keepModel = "Leave it"
)

// NameModel is the MCP tool model of the chat session that holds key. What it returns is for that session
// to tell the person, also when the words fit no model or several.
func (sv *Server) NameModel(ctx context.Context, key string, q api.ModelReq) (string, error) {
	sv.mu.Lock()
	l, err := sv.senderLocked(key)
	var s Session
	if err == nil {
		s = l.s
	}
	sv.mu.Unlock()
	switch {
	case err != nil:
		return "", err
	case s.Instructions == "": // only a chat's own session has them, no child of it
		return "", fmt.Errorf("%w: only the session of a chat thread changes the model", errBusDenied)
	case !slices.Contains([]string{"conversation", "idea", "default"}, q.Scope):
		return "", fmt.Errorf("%w: scope must be conversation, idea or default", errBadRequest)
	}
	f := sv.findModel(ctx, q, s.Agent)
	if f.Pick == nil {
		return f.Say + " Nothing changed. Ask the person which one they mean; do not choose for them.", nil
	}
	said := ""
	switch q.Scope {
	case "conversation":
		sv.mu.Lock()
		l.next = f.Pick
		sv.mu.Unlock()
		said = "After this answer, this conversation goes on with " + f.Pick.Text() + ". The thread gets a line about it then."
	case "idea":
		said, err = sv.nameForIdea(s.ID, *f.Pick, f.Note)
	default:
		ask := "Use " + f.Pick.Text() + " from now on?\nIt counts for new conversations here and for every build that names no model."
		if f.Pick.Effort != "" {
			ask += " Effort " + f.Pick.Effort + " becomes the default of every agent."
		}
		said, err = sv.askModel("default", s.ID, ask, *f.Pick, f.Note)
	}
	return strings.TrimSpace(said + " " + f.Note), err
}

// askModel asks with a button in the chat thread of session whether of (an idea, or default) uses p.
func (sv *Server) askModel(of, session, question string, p agents.Pick, note string) (string, error) {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	err := sv.askDecision(Decision{ID: "model:" + of + "/" + url.QueryEscape(p.String()) + "/" + hex.EncodeToString(b), Question: strings.TrimSpace(question + " " + note), Options: []string{useModel, keepModel}, Session: session})
	return "Asked with a button in the chat. It counts only when a person presses it.", err
}

// modelOf reads the id of an askModel decision.
func modelOf(id string) (of string, p agents.Pick, ok bool) {
	rest, ok := strings.CutPrefix(id, "model:")
	f := strings.Split(rest, "/")
	if !ok || len(f) != 3 {
		return "", p, false
	}
	s, err := url.QueryUnescape(f[1])
	if err == nil {
		p, err = agents.ParsePick(s)
	}
	return f[0], p, err == nil
}

// answerModel carries out a person's answer to askModel and says in the thread what came of it.
func (sv *Server) answerModel(d Decision, o Outcome) {
	of, p, ok := modelOf(d.ID)
	if !ok || o.Answer != useModel {
		return
	}
	var err error
	said := "New conversations and builds use " + p.Text() + "."
	if of == "default" {
		err = sv.setDefaultPick(p)
	} else {
		said = "Tasks of this idea that start from now on use " + p.Text() + "."
		if err = auto.SetPick(of, p); err == nil {
			_, _, err = sv.changeIdea(of, ideaDone, func(x *idea) { x.Pick, x.PickNote = &p, "" })
		}
	}
	if err != nil {
		said = "The model was not changed: " + line1(err.Error(), 300)
	}
	sv.mu.Lock()
	defer sv.mu.Unlock()
	sv.tellChatLocked(d.Session, said)
}

// tellChatLocked says s in the chat thread of a session; sv.mu is held.
func (sv *Server) tellChatLocked(session, s string) {
	_, _ = sv.appendLocked(KindSessionNotice, session, map[string]string{"text": s, "chat": "true"})
}

func (sv *Server) setDefaultPick(p agents.Pick) error {
	if err := sv.SetDefault(p.Agent, p.Model); err != nil {
		return err
	}
	if p.Effort != "" {
		if _, _, _, err := config.Apply(false, "agent.effort", p.Effort); err != nil {
			return err
		}
	}
	_, _, _, err := config.Apply(false, "auto.model", p.String())
	return err
}

// threadIdeaLocked is the newest idea in the chat thread of session, nil for none; sv.mu is held.
func (sv *Server) threadIdeaLocked(session string) *idea {
	id := session
	var hit *idea
	if l := sv.sessions[session]; l != nil && sv.ideas[l.s.Thread] != nil {
		id, hit = l.s.Thread, sv.ideas[l.s.Thread]
	}
	for {
		var next *idea
		for _, x := range sv.ideas {
			if x.From == id && (next == nil || x.seq > next.seq) {
				next = x
			}
		}
		if next == nil {
			return hit
		}
		id, hit = next.ID, next
	}
}

// nameForIdea makes p the model that builds the idea of session's thread: in its plan while that waits for
// a yes, with a button once it was approved, and in the plan to come when there is none yet.
func (sv *Server) nameForIdea(session string, p agents.Pick, note string) (string, error) {
	sv.mu.Lock()
	it := sv.threadIdeaLocked(session)
	switch {
	case it == nil || it.State == ideaDropped || it.State == ideaFailed:
		defer sv.mu.Unlock()
		if _, err := sv.appendLocked(KindSessionBuilds, session, p); err != nil {
			return "", err
		}
		sv.sessions[session].builds = &p
		return "Kept: when #smithy makes this a plan, it says it builds with " + p.Text() + ".", nil
	case it.State == ideaDone:
		id := it.ID
		sv.mu.Unlock()
		return sv.askModel(id, session, "Build with "+p.Text()+"?\nIt counts for the tasks of this idea that have not started, for "+againButton+" and for later changes.", p, note)
	case it.State != ideaPlanned || it.Rev == 0 || it.Change != "":
		sv.mu.Unlock()
		return "", errors.New("the plan in this thread is being worked on; try again when it is there")
	case it.Pick != nil && *it.Pick == p:
		sv.mu.Unlock()
		return "The plan says so already.", nil
	}
	c := *it
	c.Pick, c.PickNote, c.Rev = &p, note, it.Rev+1
	old := sv.decisions[it.planID()]
	if err := sv.saveIdea(&c); err != nil {
		sv.mu.Unlock()
		return "", err
	}
	if old != nil && old.Outcome == nil {
		if _, err := sv.recordLocked(old, "changed, the new plan is below", "smithy"); err == nil {
			sv.markRoutedLocked(old.ID)
		}
	}
	sv.mu.Unlock()
	return "The plan now builds with " + p.Text() + " and was posted again for a yes.", sv.askIdea(c)
}

// planPick takes the MODEL line of a plan: which model its author wants, in their words. The planner reads
// files and issues too, so a model that is not in what the people of the chat wrote does not count.
func (sv *Server) planPick(ctx context.Context, it *idea, line string) {
	f := append(strings.Split(line, "|"), "", "")
	for i := range f {
		if f[i] = strings.TrimSpace(f[i]); is(f[i], "none") {
			f[i] = ""
		}
	}
	switch {
	case is(line, "usual"):
		it.Pick, it.PickNote = nil, ""
		return
	case f[0]+f[1] == "":
		return
	}
	said := []string{it.Text, it.Answers, it.Change}
	if it.Pick == nil { // else the conversation settled it already
		said = append(said, personSaid(it.Talk))
	}
	wrote := tokens(strings.Join(said, "\n"))
	if named := append(tokens(f[0]), tokens(f[1])...); slices.ContainsFunc(named, func(w string) bool { return !slices.Contains(wrote, w) }) {
		return
	}
	got := sv.findModel(ctx, api.ModelReq{Agent: f[0], Model: f[1], Effort: f[2]}, auto.DefaultAgent())
	if got.Pick == nil {
		it.PickNote = "Model not set. " + got.Say + " Reply with the one you mean."
		return
	}
	it.Pick, it.PickNote = got.Pick, got.Note
}

// personSaid is what the person wrote of a transcript.
func personSaid(talk string) string {
	var out []string
	person := false
	for _, p := range strings.Split(talk, "\n\n") {
		if who, _, ok := strings.Cut(p, ": "); ok && slices.Contains([]string{"Person", "smithy", "Summary"}, who) {
			person = who == "Person"
		}
		if person {
			out = append(out, p)
		}
	}
	return strings.Join(out, "\n")
}

// buildsWith is the line of a plan about its model, "" when nobody named one.
func (it *idea) buildsWith() string {
	if it.Pick == nil {
		return it.PickNote
	}
	return strings.TrimSpace("Builds with: " + it.Pick.Text() + ". " + it.PickNote)
}

func samePick(a, b *agents.Pick) bool { return a == b || a != nil && b != nil && *a == *b }

// talkModelLocked is the model a person named for the conversation in the thread of idea it, from the
// newest session there that has one; zero for none. sv.mu is held.
func (sv *Server) talkModelLocked(it *idea) (p agents.Pick) {
	for it != nil {
		l := sv.sessions[it.From]
		if l == nil {
			l = sv.talkLocked(it.From)
		}
		if l != nil && l.picked {
			return agents.Pick{Agent: l.s.Agent, Model: l.s.Model, Effort: l.s.Effort}
		}
		it = sv.ideas[it.From]
	}
	return p
}

// newRunner makes the runner for session s as it stands.
func (sv *Server) newRunner(s Session) (Runner, error) {
	rf := sv.Runners
	if rf == nil {
		rf = DefaultRunner
	}
	r, err := rf(s.Agent, s.Model, s.Dir, filepath.Join(SessionsDir(), s.ID))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errBadRequest, text.Clean(err.Error()))
	}
	if es, ok := r.(effortSetter); ok && s.Effort != "" {
		es.SetEffort(s.Effort)
	}
	sv.setBus(r, s.ID)
	sv.attachRole(r, s.ID, s)
	instruct(r, s.Instructions, s.Bot)
	return r, nil
}

// switchModel moves l to the model a person named during the turn that just ended, and gives the runner of
// the next one, nil when nothing changes. Every runner gets the conversation so far, so any agent can go on
// with it.
func (sv *Server) switchModel(ctx context.Context, l *live) Runner {
	sv.mu.Lock()
	p, s := l.next, l.s
	l.next = nil
	skip := p == nil || l.stopped || ctx.Err() != nil
	sv.mu.Unlock()
	if skip {
		return nil
	}
	s.Agent, s.Model, s.Effort, s.Provider, s.Role = p.Agent, p.Model, p.Effort, "", ""
	r, err := sv.newRunner(s)
	sv.mu.Lock()
	defer sv.mu.Unlock()
	if err != nil {
		sv.tellChatLocked(s.ID, "The model was not changed: "+line1(strings.TrimPrefix(err.Error(), errBadRequest.Error()+": "), 300))
		return nil
	}
	if l.stopped {
		r.Close()
		return nil
	}
	if _, err := sv.appendLocked(KindSessionModel, s.ID, map[string]string{"model": s.Model, "effort": s.Effort, "agent": s.Agent, "picked": "true"}); err != nil {
		r.Close()
		return nil
	}
	l.s.Agent, l.s.Model, l.s.Effort, l.s.Provider, l.s.Role = s.Agent, s.Model, s.Effort, "", ""
	l.runner, l.context, l.picked = r, nil, true
	sv.tellChatLocked(s.ID, "This conversation now runs on "+p.Text()+".")
	return r
}

// busModel is POST /v1/bus/model: the tool model for the session whose key the request holds.
func (sv *Server) busModel(w http.ResponseWriter, r *http.Request) {
	var q api.ModelReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&q); err != nil {
		writeJSON(w, 400, map[string]string{"error": "body must be {\"agent\":…,\"model\":…,\"effort\":…,\"scope\":…}"})
		return
	}
	said, err := sv.NameModel(r.Context(), r.Header.Get(api.BusKeyHeader), q)
	if err != nil {
		busErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"text": said})
}

// Model is the tool model for an API session in the daemon itself.
func (l localTasker) Model(ctx context.Context, q api.ModelReq) (string, error) {
	return l.sv.NameModel(ctx, l.key, q)
}

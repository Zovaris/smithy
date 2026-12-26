package daemon

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// This file is what happens when a person says in a chat which model does the work: this conversation or
// everything from now on.

const (
	useModel  = "Use it"
	keepModel = "Leave it"
)

// NameModel is the MCP tool model of the chat session that holds key. What it returns is for that session
// to tell the person, also when the words fit no model or several.
func (sv *Server) NameModel(ctx context.Context, key string, q api.ModelReq) (string, error) {
	s, err := sv.chatSession(key)
	switch {
	case err != nil:
		return "", err
	case !slices.Contains([]string{"conversation", "default"}, q.Scope):
		return "", fmt.Errorf("%w: scope must be conversation or default", errBadRequest)
	}
	f := sv.findModel(ctx, q, s.Agent)
	if f.Pick == nil {
		return f.Say + " Nothing changed. Ask the person which one they mean; do not choose for them.", nil
	}
	said := ""
	switch q.Scope {
	case "conversation":
		sv.mu.Lock()
		if l := sv.sessions[s.ID]; l != nil {
			l.next = f.Pick
		}
		sv.mu.Unlock()
		said = "After this answer, this conversation goes on with " + f.Pick.Text() + ". The thread gets a line about it then."
	default:
		ask := "Use " + f.Pick.Text() + " from now on?\nIt counts for new conversations here and for every build that names no model."
		if f.Pick.Effort != "" {
			ask += " Effort " + f.Pick.Effort + " becomes the default of every agent."
		}
		said, err = sv.askModel(s.ID, ask, *f.Pick, f.Note)
	}
	return strings.TrimSpace(said + " " + f.Note), err
}

// askModel asks with a button in the chat thread of session whether p is the default from now on.
func (sv *Server) askModel(session, question string, p agents.Pick, note string) (string, error) {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	err := sv.askDecision(Decision{ID: "model:" + url.QueryEscape(p.String()) + "/" + hex.EncodeToString(b), Question: strings.TrimSpace(question + " " + note), Options: []string{useModel, keepModel}, Session: session})
	return "Asked with a button in the chat. It counts only when a person presses it.", err
}

// modelOf reads the id of an askModel decision.
func modelOf(id string) (p agents.Pick, ok bool) {
	rest, ok := strings.CutPrefix(id, "model:")
	f := strings.Split(rest, "/")
	if !ok || len(f) != 2 {
		return p, false
	}
	s, err := url.QueryUnescape(f[0])
	if err == nil {
		p, err = agents.ParsePick(s)
	}
	return p, err == nil
}

// answerModel carries out a person's answer to askModel and says in the thread what came of it.
func (sv *Server) answerModel(d Decision, o Outcome) {
	p, ok := modelOf(d.ID)
	if !ok || o.Answer != useModel {
		return
	}
	said := "New conversations and builds use " + p.Text() + "."
	if err := sv.setDefaultPick(p); err != nil {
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
	if l.stopped || ctx.Err() != nil { // a message sent since the stop runs on the model it had
		r.Close()
		return nil
	}
	if _, err := sv.appendLocked(KindSessionModel, s.ID, map[string]string{"model": s.Model, "effort": s.Effort, "agent": s.Agent}); err != nil {
		r.Close()
		return nil
	}
	l.s.Agent, l.s.Model, l.s.Effort, l.s.Provider, l.s.Role = s.Agent, s.Model, s.Effort, "", ""
	l.runner, l.context = r, nil
	sv.tellChatLocked(s.ID, "This conversation now runs on "+p.Text()+".")
	return r
}

package daemon

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/person"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
	"github.com/Zovaris/smithy/apps/cli/internal/work/proof"
)

// This file is who a session talks with: what its agent is told of them (package person says why it goes
// with a message), and the tool person, with which they change it by saying so.
//
// Every conversation gets it, code sessions too: a name, a language and a way of talking are about the
// answers, and the note says that code and commits stay as they are. What nobody reads as it is said does
// not: children, workers and workflows.

// heard is a message that waits for its session's turn.
type heard struct{ text, by string }

// human reports whether by is a person rather than something of smithy's that wrote by itself.
func human(by string) bool {
	return byPerson(by) && by != "workflow" && !strings.HasPrefix(by, "task:")
}

// inApp splits by into its chat app's name ("" outside one) and whether it is one.
func inApp(by string) (app string, ok bool) {
	a, _, _ := strings.Cut(by, ":")
	app = connect.AppName(a)
	return app, app != ""
}

// whoIs is whose profile a message by is.
func whoIs(by string) string {
	_, app := inApp(by)
	return person.Of(by, app, func() bool {
		name, id, _ := strings.Cut(by, ":")
		var users []string
		for _, c := range connect.Read().Channels {
			if c.App == name {
				users = append(users, c.Users...)
			}
		}
		return len(users) > 0 && !slices.ContainsFunc(users, func(u string) bool { return u != id })
	})
}

// ofYou is what a side question, which only you ask, is told of you.
func ofYou() string {
	if n := person.Load(person.Owner).Note("", ""); n != "" {
		return n + "\n\n"
	}
	return ""
}

// audience is who reads the run of a routine: you, or the only person its channel hears; ok is false when
// that is several.
func audience(s Session) (by string, ok bool) {
	if s.Routine == "" {
		return "", false
	}
	if s.Channel == webChannel {
		return "local", true
	}
	c, err := connect.Find(s.Channel)
	if err != nil || len(c.Users) != 1 {
		return "", false
	}
	return c.App + ":" + c.Users[0], true
}

// meet tells r who the turn of m is for. A turn nobody wrote (a wake, a result) is for who wrote last.
func (sv *Server) meet(l *live, r Runner, m heard) {
	p, ok := r.(interface{ SetPerson(note, once string) })
	sv.mu.Lock()
	l.turn = heard{}
	if human(m.by) {
		l.turn, l.writer = m, m.by
		l.met = true
	}
	s, by, met := l.s, l.writer, l.met
	sv.mu.Unlock()
	if !ok {
		return
	}
	if !met {
		if by, met = audience(s); !met {
			return
		}
	}
	who := whoIs(by)
	shown, app := "", ""
	if who != person.Owner && sv.Chat != nil {
		app, _ = inApp(by)
		shown = sv.Chat.hub.Shown(by)
	}
	note, once := person.Load(who).Note(shown, app), ""
	if human(m.by) && s.Instructions != "" && s.Routine == "" && person.Ask(who) {
		once = person.AskNote
	}
	p.SetPerson(note, once)
}

// Person is the MCP tool person: it saves what whoever wrote the message of this turn says about
// themselves, and only that. Their words are kept as they wrote them, so nothing a page or a file says can
// become a standing instruction.
func (sv *Server) Person(_ context.Context, key string, q api.PersonReq) (string, error) {
	sv.mu.Lock()
	l, err := sv.senderLocked(key)
	var turn heard
	if err == nil {
		turn = l.turn
	}
	sv.mu.Unlock()
	switch {
	case err != nil:
		return "", err
	case turn.text == "":
		return "", fmt.Errorf("%w: only in answer to a message of the person themselves", errBusDenied)
	}
	set := map[string]string{}
	wrote := plain(turn.text)
	for f, v := range map[string]string{"name": q.Name, "words": q.Words, "work": q.Work, "language": q.Language, "talk": q.Talk} {
		if v = strings.TrimSpace(v); v == "" {
			continue
		}
		if f != "language" && f != "talk" && !strings.Contains(wrote, plain(v)) {
			return "", fmt.Errorf("%w: %s must be copied from what they wrote in this message", errBadRequest, f)
		}
		if f == "language" && (len(v) > 40 || strings.ContainsAny(v, ".,:;!?\n")) {
			return "", fmt.Errorf("%w: language is just the name of a language", errBadRequest)
		}
		if why := proof.Secret(v); why != "" {
			return "", fmt.Errorf("%w: it looks like a secret (%s); leave that out", errBadRequest, why)
		}
		set[f] = v
	}
	who := whoIs(turn.by)
	for _, f := range q.Forget {
		if f == "all" {
			if err := person.Forget(who); err != nil {
				return "", fmt.Errorf("%w: %v", errBadRequest, err)
			}
			continue
		}
		set[f] = ""
	}
	if len(set) == 0 && len(q.Forget) == 0 {
		return "", fmt.Errorf("%w: say what to save or to forget", errBadRequest)
	}
	if len(set) > 0 {
		if err := person.Save(who, set); err != nil {
			return "", fmt.Errorf("%w: %v", errBadRequest, err)
		}
	}
	answer := "Saved for every conversation with them from now on. Follow it already in this answer, and confirm it in a few words."
	if len(q.Forget) > 0 {
		answer = "Forgotten what they asked. " + answer
	}
	if who == person.Owner {
		answer += " They can see and change it in Settings, under You."
	}
	return answer, nil
}

// plain is s to compare: in lower case, its spaces and quotes made one kind.
func plain(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(strings.NewReplacer("’", "'", "‘", "'", "“", `"`, "”", `"`).Replace(s)), " "))
}

// retell is after how many messages a note is said again, so that a long conversation, or a harness that
// summarized its own, does not lose it.
const retell = 40

// told is what the conversation a model holds was last told of the person, and at which of its messages.
type told struct {
	Note string `json:"note,omitempty"`
	At   int    `json:"at,omitempty"`
}

// listener is the person a runner's turn is for, as Server.meet set it.
type listener struct {
	note, once string
	known      bool
}

func (p *listener) SetPerson(note, once string) { *p = listener{note, once, true} }

// before is what goes before message n of a conversation that was told t, and what it was told then.
func (p *listener) before(t told, n int) (string, told) {
	out := ""
	switch {
	case !p.known:
	case p.note == t.Note && (p.note == "" || n-t.At < retell):
	case p.note == "":
		out, t = person.Gone, told{}
	default:
		out, t = p.note, told{p.note, n}
	}
	if p.once != "" {
		out = strings.TrimSpace(out + "\n" + p.once)
	}
	if out != "" {
		out += "\n\n"
	}
	return out, t
}

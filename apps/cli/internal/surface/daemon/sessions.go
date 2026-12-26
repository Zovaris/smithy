package daemon

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop/tools"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/roles"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
	"github.com/Zovaris/smithy/apps/cli/internal/work/proof"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

const (
	KindSessionStarted    = "session_started"
	KindSessionMessage    = "session_message"
	KindSessionText       = "session_text"
	KindSessionTool       = "session_tool"
	KindSessionToolStart  = "session_tool_start" // a call began: a ToolEvent with its name and short arguments
	KindSessionDiff       = "session_diff"
	KindSessionUsage      = "session_usage"
	KindSessionCache      = "session_cache"
	KindSessionStatus     = "session_status"
	KindSessionModel      = "session_model"
	KindSessionMail       = "session_mail"
	KindSessionShell      = "session_shell"
	KindSessionCompaction = "session_compaction"
	KindSessionNotice     = "session_notice"
	KindRoutine           = "routine" // a routine's run ended: what it posts in its channel
)

const (
	StatusWorking  = "working"
	StatusNeedsYou = "needs_you"
	StatusDone     = "done"
	StatusFailed   = "failed"
)

const (
	defaultMaxSessions = 20
	MaxMessage         = 64 << 10
	MaxQueued          = 8
	MaxToolField       = 16 << 10
	MaxQuestion        = 4 << 10
	MaxDiff            = 64 << 10
	permitWait         = 24 * time.Hour
	sessionIDPrefix    = "s-"
)

// ToolEvent is one finished tool call of a session.
type ToolEvent struct {
	ID      string          `json:"id,omitempty"`
	Name    string          `json:"name"`
	Args    json.RawMessage `json:"args,omitempty"`
	Output  string          `json:"output,omitempty"`
	IsError bool            `json:"is_error,omitempty"`
	Took    string          `json:"took,omitempty"`
}

// Exchange is one past message, oldest first, given to a runner that keeps no history itself.
type Exchange struct{ Role, Text string }

// Emit is how a runner reports a turn. Ask blocks until a person answers a decision (or ctx ends).
type Emit interface {
	Text(t string)
	Tool(t ToolEvent)
	Usage(u usage.Usage)
	Ask(ctx context.Context, question string, options []string) (string, error)
}

// Runner runs the turns of one session, one at a time. Close ends it.
type Runner interface {
	Turn(ctx context.Context, msg string, history []Exchange, e Emit) (string, error)
	Close()
}

// RunnerFor makes the runner for a validated agent in dir; sessionDir is the session's own folder.
type RunnerFor func(agent, model, dir, sessionDir string) (Runner, error)

type live struct {
	owner            int
	ownerStart       string
	slot             chan struct{}
	s                Session
	runner           Runner
	inbox            chan heard
	cancel           context.CancelFunc
	done             chan struct{}
	history          []Exchange
	asks             int
	stopped          bool
	cut              bool // no turn runs: a restart cut it, and a question it left can still be answered
	lastDiff         string
	links            *SessionLinks
	hidden           []string // links removed by hand (session_unlink)
	mail             []Mail
	sent             []time.Time
	goalBase         float64
	by               string // who wrote the last message it got
	writer           string // the last person who wrote to it, once met
	met              bool
	turn             heard // the message a person wrote for the running turn; empty in any other
	woke             int   // how many times it came back by itself since a person wrote
	compaction       compactionRecord
	compactRequested bool
	compactWake      chan struct{}
	context          *ContextReport
	pmu              sync.Mutex // guards partial; taken without sv.mu so a streamed chunk never waits on a store write
	partial          []byte     // the running turn's reply so far (its last btwPartial bytes), for /btw; empty between turns
	changes          *SessionChanges
	next             *agents.Pick // the model a person named in the running turn, for the ones after it
}

var (
	modelChars = regexp.MustCompile(`^[A-Za-z0-9._:/@+-]{1,128}$`)
)

// ValidAgent reports whether agent names something smithy agent can run: "" (the default CLI),
// a CLI name, acp:<cli> or api:<provider>/<model>. Nothing else reaches a command line.
func ValidAgent(agent string) error {
	switch {
	case agent == "":
		return nil
	case strings.HasPrefix(agent, "api:"):
		if !modelChars.MatchString(strings.TrimPrefix(agent, "api:")) {
			return errors.New("agent: api:<provider>/<model> with letters, digits and ._:/@+- only")
		}
		_, _, err := apiloop.ParseTarget(agent)
		return err
	case slices.Contains(agents.CLIs, strings.TrimPrefix(agent, "acp:")):
		return nil
	}
	return errors.New("agent: want a CLI name (claude, codex, …), acp:<cli> or api:<provider>/<model>")
}

func cleanDir(dir string) (string, error) {
	if dir == "" || !filepath.IsAbs(dir) {
		return "", errors.New("dir: an absolute path to an existing folder")
	}
	d, err := filepath.EvalSymlinks(filepath.Clean(dir))
	if err != nil {
		return "", errors.New("dir: no such folder")
	}
	fi, err := os.Stat(d)
	if err != nil || !fi.IsDir() {
		return "", errors.New("dir: not a folder")
	}
	return d, nil
}

func newSessionID() string {
	b := make([]byte, 6)
	rand.Read(b)
	return sessionIDPrefix + hex.EncodeToString(b)
}

func titleOf(msg string) string {
	if h, ok := strings.CutPrefix(strings.TrimSpace(msg), "# "); ok {
		msg, _, _ = strings.Cut(h, "\n")
	}
	msg, _, _ = strings.Cut(msg, "\n\nAttached images:")
	t := text.Clean(msg)
	if t == "" {
		return "New session"
	}
	if short := line1(t, 80); short != t {
		return strings.TrimSpace(short) + "…"
	}
	return t
}

func (sv *Server) applySession(e store.Event) {
	switch e.Kind {
	case KindSessionStarted:
		var s Session
		if json.Unmarshal(e.Data, &s) == nil && s.ID != "" {
			var o struct {
				PID   int    `json:"pid"`
				Start string `json:"start"`
			}
			_ = json.Unmarshal(e.Data, &o)
			s.Created, s.Updated, s.Active = e.Time, e.Time, e.Time
			sv.sessions[s.ID] = &live{s: s, owner: o.PID, ownerStart: o.Start}
			sv.usedLocked(s, s.Agent, s.Model)
		}
	case KindSessionModel:
		var c struct{ Model, Effort, Agent, Provider string }
		if l := sv.sessions[e.Session]; l != nil && json.Unmarshal(e.Data, &c) == nil {
			l.s.Model, l.s.Effort, l.s.Updated = c.Model, c.Effort, e.Time
			if c.Agent != "" {
				l.s.Agent, l.s.Provider = c.Agent, c.Provider
			}
			l.context = nil
		}
	case KindSessionGoal:
		if l := sv.sessions[e.Session]; l != nil {
			sv.applyGoal(l, e.Data)
		}
	case KindSessionWakes:
		if l := sv.sessions[e.Session]; l != nil {
			applyWakes(l, e.Data)
		}
	case KindSessionArchive:
		var a struct{ Archived bool }
		if l := sv.sessions[e.Session]; l != nil && json.Unmarshal(e.Data, &a) == nil {
			l.s.Archived = a.Archived
			if !a.Archived {
				l.s.Updated = e.Time
			}
		}
	case KindSessionCut:
		var c struct{ To string }
		if l := sv.sessions[e.Session]; l != nil && json.Unmarshal(e.Data, &c) == nil {
			l.s.CutTo = c.To
		}
	case KindSessionStatus:
		var st struct{ Status, Detail string }
		if l := sv.sessions[e.Session]; l != nil && json.Unmarshal(e.Data, &st) == nil {
			l.s.Status, l.s.Detail, l.s.Updated = st.Status, st.Detail, e.Time
		}
	case KindSessionMessage:
		var m struct{ Role, Text, By string }
		if l := sv.sessions[e.Session]; l != nil && json.Unmarshal(e.Data, &m) == nil {
			if m.Role == "user" && m.By != "" && human(m.By) {
				l.writer, l.met = m.By, true
			}
			l.history = append(l.history, Exchange{m.Role, m.Text})
			l.s.Updated, l.s.Active = e.Time, e.Time
		}
	case KindSessionCompaction:
		if l := sv.sessions[e.Session]; l != nil {
			var c compactionRecord
			if json.Unmarshal(e.Data, &c) == nil {
				l.compaction = c
			}
		}
	case KindSessionTool:
		var t ToolEvent
		if json.Unmarshal(e.Data, &t) == nil {
			sv.uses.add(t, e.Time)
			sv.notePRsLocked(e.Session, t)
		}
	case KindSessionLink, KindSessionLinks, KindSessionUnlink:
		sv.applyLinks(e)
	case KindSessionMail:
		sv.applyMailLocked(e)
	case KindSessionContext:
		var report ContextReport
		if l := sv.sessions[e.Session]; l != nil && json.Unmarshal(e.Data, &report) == nil {
			l.context = &report
		}
	case KindSessionUsage:
		var u usage.Usage
		if l := sv.sessions[e.Session]; l != nil && json.Unmarshal(e.Data, &u) == nil {
			t := u
			if l.s.Usage != nil {
				t = l.s.Usage.Add(u)
			}
			l.s.Usage = &t
		}
	}
}

const (
	cutDetail = "the daemon restarted during the turn; send a message to go on"
	cutAnswer = "closed: smithy restarted, so nobody waits for this answer"
)

// failOrphans settles what an earlier daemon left. A question whose asker went with it is closed with the
// reason. One that smithy carries out itself (a merge, a model, a mode, a routine, a bot) still works, so
// the session it came from needs the person, not a retry.
func (sv *Server) failOrphans() {
	open := map[string]*Decision{}
	for id, d := range sv.decisions {
		if d.Outcome != nil {
			continue
		}
		kind, _, _ := strings.Cut(id, ":")
		if l := sv.sessions[d.Session]; kind == "perm" || kind == "workflow" || kind == "ask" && l != nil && l.orphan() {
			if _, err := sv.recordLocked(d, cutAnswer, "smithy"); err == nil {
				sv.markRoutedLocked(id)
			}
		} else if first := open[d.Session]; d.Session != "" && (first == nil || d.Asked.Before(first.Asked)) {
			open[d.Session] = d
		}
	}
	for id, l := range sv.sessions {
		if l.compaction.State == "queued" || l.compaction.State == "running" {
			_ = sv.writeCompactionLocked(id, compactionRecord{State: "failed", Detail: "compaction was interrupted; retry with /compact"})
		}
		if !l.orphan() {
			continue
		}
		if d := open[id]; d != nil {
			sv.setStatusLocked(id, StatusNeedsYou, d.Question)
			l.cut = true
			continue
		}
		sv.setStatusLocked(id, StatusFailed, cutDetail)
	}
}

// orphan reports whether a restart cut the session's turn, now or before.
func (l *live) orphan() bool {
	if l.owner > 0 && ownerAlive(l.owner, l.ownerStart) {
		return false
	}
	return l.s.Status == StatusWorking || l.s.Status == StatusNeedsYou || l.s.Status == StatusFailed && l.s.Detail == cutDetail
}

// midTurn reports whether the session works or waits for an answer inside a turn.
func (l *live) midTurn() bool {
	return l.s.Status == StatusWorking || l.s.Status == StatusNeedsYou && !l.cut
}

var ownerAlive = auto.AliveAs

func (sv *Server) setStatusLocked(id, status, detail string) {
	l := sv.sessions[id]
	if l == nil || (l.s.Status == status && l.s.Detail == detail) {
		return
	}
	if _, err := sv.appendLocked(KindSessionStatus, id, map[string]string{"status": status, "detail": detail}); err == nil {
		l.s.Status, l.s.Detail, l.s.Updated = status, detail, time.Now().UTC()
		l.cut = l.cut && status == StatusNeedsYou
		if status == StatusWorking {
			sv.kickChanges(id)
		} else if status != StatusNeedsYou {
			sv.promoteLocked()
		}
	}
}

func (sv *Server) setStatus(id, status, detail string) {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	sv.setStatusLocked(id, status, detail)
}

// ValidModel reports whether model may reach a CLI's --model flag.
func ValidModel(model string) error {
	if model != "" && (!modelChars.MatchString(model) || strings.HasPrefix(model, "-")) {
		return errors.New("model: letters, digits and ._:/@+- only, not starting with -")
	}
	return nil
}

// Defaults is the agent and model a session starts with when none is named, the one answer every
// client shows: roles.main's primary (kept equal to session.agent / session.model), else the
// last used, else those settings.
func (sv *Server) Defaults() (agent, model string) {
	agent, model, _, _ = sv.defaults()
	return agent, model
}

// mainChain is roles.main when set: its primary starts every new session that names no agent,
// over the last used, and its fallbacks take over on a usage limit.
func mainChain() []roles.Entry {
	c, err := roles.ParseChain(config.Get(roles.Key("main"), ""))
	if err != nil {
		return nil
	}
	var out []roles.Entry
	for _, e := range c {
		if e.Agent != roles.Session {
			out = append(out, e)
		}
	}
	return out
}

func (sv *Server) defaults() (agent, model, provider string, role bool) {
	if c := mainChain(); len(c) > 0 {
		agent, provider = roles.Resolve(c[0], roleSource)
		return agent, c[0].Model, provider, true
	}
	sv.mu.Lock()
	agent, model = sv.lastAgent, sv.lastModel
	sv.mu.Unlock()
	if agent == "" {
		agent, model = config.Get("session.agent", ""), config.Get("session.model", "")
	}
	return agent, model, "", false
}

// usedLocked makes agent and model the last used, when s is one a person started to work in: what a bot or
// a helper runs on is not what your next session starts with.
func (sv *Server) usedLocked(s Session, agent, model string) {
	if s.Bot == "" && s.Parent == "" {
		sv.lastAgent, sv.lastModel = agent, model
	}
}

// botDefaults is defaults for a bot whose file names no model: what the settings say, never the last
// used, or the same bot would answer with another model after you try one in a session.
func (sv *Server) botDefaults() (agent, model, provider string, role bool) {
	if len(mainChain()) > 0 {
		return sv.defaults()
	}
	agent, model = config.Get("session.agent", ""), config.Get("session.model", "")
	if agent == "" {
		agent = agents.DefaultCLI(os.Getenv)
	}
	return agent, model, "", false
}

// roleRunner is a runner that can follow a role's chain (cliRunner).
type roleRunner interface {
	SetRole(role string, chain []roles.Entry, pos int, onSwitch func(agent, model, provider, note string))
}

// attachRole puts a role session's runner on its chain, at the entry the session runs now; a
// session whose agent and model no longer match an entry (a /model pick) follows no chain.
func (sv *Server) attachRole(r Runner, id string, s Session) {
	rr, ok := r.(roleRunner)
	if !ok || s.Role == "" {
		return
	}
	c := mainChain()
	for i, e := range c {
		if a, p := roles.Resolve(e, roleSource); a == s.Agent && e.Model == s.Model && p == s.Provider {
			rr.SetRole(s.Role, c, i, func(agent, model, provider, note string) { sv.roleSwitched(id, agent, model, provider, note) })
			return
		}
	}
}

// chainRunner makes the runner for chain[pos] (resolved through its provider), moving along the
// chain past an API entry with no key as a turn moves past a rejected one; moved hears of each
// move and pos is the entry the runner is on.
func (sv *Server) chainRunner(role string, chain []roles.Entry, pos int, dir, sdir string, moved func(agent, model, provider, note string)) (Runner, int, error) {
	rf := sv.Runners
	if rf == nil {
		rf = DefaultRunner
	}
	var tried []roles.Tried
	for ; pos < len(chain); pos++ {
		e := chain[pos]
		agent, _ := roles.Resolve(e, roleSource)
		r, err := rf(agent, e.Model, dir, sdir)
		if err == nil {
			return r, pos, nil
		}
		if !errors.Is(err, agents.ErrNoKey) || role == "" {
			return nil, pos, err
		}
		tried = append(tried, roles.Tried{Entry: e, Reason: "auth"})
		if pos+1 < len(chain) && moved != nil {
			next := chain[pos+1]
			a, p := roles.Resolve(next, roleSource)
			moved(a, next.Model, p, roles.Note(role, e, next, "auth"))
		}
	}
	return nil, pos, roles.Exhausted(role, tried)
}

// roleSwitched records a fallback: a transcript notice (fallback: the clients also toast it), the
// session's new agent and model, and a role_fallback event in smithy's own log.
func (sv *Server) roleSwitched(id, agent, model, provider, note string) {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	l := sv.sessions[id]
	if l == nil {
		return
	}
	_, _ = sv.appendLocked(KindSessionNotice, id, map[string]string{"text": note, "fallback": "true"})
	_, _ = sv.appendLocked(KindSessionModel, id, map[string]string{"model": model, "effort": l.s.Effort, "agent": agent, "provider": provider})
	l.s.Agent, l.s.Model, l.s.Provider = agent, model, provider
	l.context = nil
	sv.usedLocked(l.s, agent, model)
	_ = events.Append(events.Event{Kind: "role_fallback", Agent: agent, Model: model, Detail: note})
}

// StartSession starts a session with agent ("" for the last used, else the default CLI) in dir
// and sends msg first when it is not empty.
func (sv *Server) StartSession(agent, dir, msg, by string) (Session, error) {
	return sv.StartSessionWith(agent, "", dir, msg, by)
}

// StartSessionWith is StartSession with a model for a CLI agent ("" with agent "": the default's).
func (sv *Server) StartSessionWith(agent, model, dir, msg, by string) (Session, error) {
	return sv.StartSessionEffort(agent, model, "", dir, msg, by)
}

// StartSessionEffort is StartSessionWith with an effort for a CLI that takes one ("": agent.effort).
func (sv *Server) StartSessionEffort(agent, model, effort, dir, msg, by string) (Session, error) {
	return sv.newSession("", agent, model, effort, dir, msg, by, "")
}

// newSession starts a session; instructions are the standing ones of the chat channel it came from.
func (sv *Server) newSession(parent, agent, model, effort, dir, msg, by, instructions string) (Session, error) {
	return sv.newSessionIn(seat{}, parent, agent, model, effort, dir, msg, by, instructions)
}

// seat is a chat session's place: the bot it is, its channel and the routine that started it ("": none).
type seat struct{ bot, channel, routine string }

// newSessionIn is newSession for one that sits in a chat channel.
func (sv *Server) newSessionIn(in seat, parent, agent, model, effort, dir, msg, by, instructions string) (Session, error) {
	if len(msg) > MaxMessage {
		return Session{}, fmt.Errorf("%w: message over %d bytes", errBadRequest, MaxMessage)
	}
	if dir == "" {
		dir = Projects().Default
	}
	d, err := cleanDir(dir)
	if err != nil {
		return Session{}, fmt.Errorf("%w: %v", errBadRequest, err)
	}
	role, provider := "", ""
	if agent == "" {
		def := sv.defaults
		if in.bot != "" {
			def = sv.botDefaults
		}
		da, dm, dp, isRole := def()
		agent = da
		if model == "" {
			model = dm
			if isRole {
				role, provider = "main", dp
			}
		}
	}
	if err := ValidAgent(agent); err != nil {
		return Session{}, fmt.Errorf("%w: %v", errBadRequest, err)
	}
	if strings.HasPrefix(agent, "api:") {
		model = ""
	}
	if err := ValidModel(model); err != nil {
		return Session{}, fmt.Errorf("%w: %v", errBadRequest, err)
	}
	if err := ValidEffort(agent, effort); err != nil {
		return Session{}, fmt.Errorf("%w: %v", errBadRequest, err)
	}
	id := newSessionID()
	sdir := filepath.Join(SessionsDir(), id)
	if err := os.MkdirAll(sdir, 0o700); err != nil {
		return Session{}, err
	}
	rf := sv.Runners
	if rf == nil {
		rf = DefaultRunner
	}
	sv.mu.Lock()
	wait := sv.mustWaitLocked()
	if wait {
		sv.waitStarts++
	} else {
		sv.starting++
	}
	sv.mu.Unlock()
	unstart := func() {
		if wait {
			sv.waitStarts--
		} else {
			sv.starting--
		}
	}
	var notes []string
	var r Runner
	if role != "" {
		r, _, err = sv.chainRunner(role, mainChain(), 0, d, sdir, func(a, m, p, note string) {
			agent, model, provider = a, m, p
			notes = append(notes, note)
		})
	} else {
		r, err = rf(agent, model, d, sdir)
	}
	if err != nil {
		sv.mu.Lock()
		unstart()
		sv.mu.Unlock()
		os.RemoveAll(sdir)
		return Session{}, fmt.Errorf("%w: %v", errBadRequest, text.Clean(err.Error()))
	}
	if es, ok := r.(effortSetter); ok && effort != "" {
		es.SetEffort(effort)
	}
	sv.setBus(r, id)
	msg = sv.takePastes(id, msg)
	now := time.Now().UTC()
	s := Session{ID: id, Agent: agent, Model: model, Role: role, Provider: provider, Effort: effort, Dir: d, Instructions: instructions, Bot: in.bot, Channel: in.channel, Routine: in.routine, Title: titleOf(msg), Status: StatusDone, Created: now, Updated: now, Parent: parent}
	sv.attachRole(r, id, s)
	instruct(r, instructions, in.bot)
	ctx, cancel := context.WithCancel(sv.ctx())
	l := &live{s: s, runner: r, inbox: make(chan heard, MaxQueued), cancel: cancel, done: make(chan struct{}), compactWake: make(chan struct{}, 1)}
	sv.mu.Lock()
	unstart()
	if _, err := sv.appendLocked(KindSessionStarted, id, s); err != nil {
		sv.promoteLocked()
		sv.mu.Unlock()
		cancel()
		r.Close()
		return Session{}, err
	}
	sv.sessions[id] = l
	for _, n := range notes {
		_, _ = sv.appendLocked(KindSessionNotice, id, map[string]string{"text": n, "fallback": "true"})
		_ = events.Append(events.Event{Kind: "role_fallback", Agent: agent, Model: model, Detail: n})
	}
	sv.usedLocked(s, agent, model)
	var qerr error
	if strings.TrimSpace(msg) != "" {
		qerr = sv.queueLocked(l, msg, by)
		if wait {
			sv.enqueueLocked(l)
		}
		s = l.s
	}
	sv.promoteLocked()
	sv.mu.Unlock()
	go sv.loop(ctx, l, l.inbox, r, l.done)
	if qerr != nil {
		return s, qerr
	}
	return s, nil
}

func (sv *Server) liveCountLocked() int {
	n := sv.starting
	for _, l := range sv.sessions {
		if l.slot != nil { // it waits for a slot itself, also to be summed up
			continue
		}
		if (l.compaction.State == "queued" || l.compaction.State == "running") || l.runner != nil && !l.stopped && (l.s.Status == StatusWorking || l.s.Status == StatusNeedsYou) {
			n++
		}
	}
	return n
}

// MaxSessions is session.max: how many sessions may work at once (20 to 100).
func MaxSessions() int {
	n, err := strconv.Atoi(config.Get("session.max", strconv.Itoa(defaultMaxSessions)))
	if err != nil || n < 1 {
		return defaultMaxSessions
	}
	return min(n, 100)
}

const queuedDetail = "queued: waiting for a free session slot (session.max)"

func (sv *Server) mustWaitLocked() bool {
	return sv.waitStarts > 0 || len(sv.waitq) > 0 || sv.liveCountLocked() >= MaxSessions()
}

func (sv *Server) enqueueLocked(l *live) {
	if l.slot == nil {
		l.slot = make(chan struct{})
		sv.waitq = append(sv.waitq, l)
	}
	sv.setStatusLocked(l.s.ID, StatusWorking, queuedDetail)
}

func (sv *Server) dequeueLocked(l *live) {
	if l.slot == nil {
		return
	}
	l.slot = nil
	sv.waitq = slices.DeleteFunc(sv.waitq, func(x *live) bool { return x == l })
}

func (sv *Server) promoteLocked() {
	for len(sv.waitq) > 0 && sv.liveCountLocked() < MaxSessions() {
		l := sv.waitq[0]
		sv.waitq = sv.waitq[1:]
		if l.slot != nil {
			close(l.slot)
			l.slot = nil
		}
	}
}

func (sv *Server) awaitSlot(ctx context.Context, l *live) bool {
	sv.mu.Lock()
	ch := l.slot
	sv.mu.Unlock()
	if ch == nil {
		return true
	}
	select {
	case <-ch:
		return true
	case <-ctx.Done():
		return false
	}
}

// SessionSlots is N/max for /v1/state: sessions working, the cap and how many wait.
func (sv *Server) SessionSlots() api.SessionSlots {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	return api.SessionSlots{Live: sv.liveCountLocked(), Max: MaxSessions(), Queued: len(sv.waitq)}
}

// SendSession queues msg as the next user message of session id. A session whose runner is gone
// (stopped, or left by an earlier daemon) gets a new one and goes on with its history.
func (sv *Server) SendSession(id, msg, by string) error {
	if strings.TrimSpace(msg) == "" || len(msg) > MaxMessage {
		return fmt.Errorf("%w: text must be 1 to %d bytes", errBadRequest, MaxMessage)
	}
	sv.mu.Lock()
	l := sv.sessions[id]
	if l == nil {
		sv.mu.Unlock()
		return errNoSession
	}
	if l.runner == nil || l.stopped {
		snap := l.s
		sv.mu.Unlock()
		r, err := sv.newRunner(snap)
		if err != nil {
			return err
		}
		sv.mu.Lock()
		if l.runner == nil || l.stopped {
			ctx, cancel := context.WithCancel(sv.ctx())
			l.next = nil
			l.runner, l.inbox, l.cancel, l.stopped, l.done = r, make(chan heard, MaxQueued), cancel, false, make(chan struct{})
			if l.compactWake == nil {
				l.compactWake = make(chan struct{}, 1)
			}
			go sv.loop(ctx, l, l.inbox, r, l.done)
		} else {
			r.Close()
		}
	}
	wait := !l.midTurn() && sv.mustWaitLocked()
	err := sv.queueLocked(l, sv.takePastes(id, msg), by)
	if err == nil && wait {
		sv.enqueueLocked(l)
	}
	sv.mu.Unlock()
	return err
}

func (sv *Server) queueLocked(l *live, msg, by string) error {
	sv.goalResumeLocked(l, by)
	if l.woke > 0 && byPerson(by) {
		_ = sv.setWakesLocked(l, l.s.Wakes, 0)
	}
	select {
	case l.inbox <- heard{msg, by}:
	default:
		return fmt.Errorf("%w: %d messages already wait for this session", errBusy, MaxQueued)
	}
	_, err := sv.appendLocked(KindSessionMessage, l.s.ID, map[string]string{"role": "user", "text": msg, "by": by})
	if err == nil {
		l.history = append(l.history, Exchange{"user", msg})
		l.s.Active, l.by = time.Now().UTC(), by
	}
	if (l.s.Status != StatusNeedsYou || l.cut) && l.slot == nil { // else it still waits, for an answer or for its turn
		sv.setStatusLocked(l.s.ID, StatusWorking, "")
	}
	return err
}

// ValidEffort reports whether effort may be set on a session of agent: "" (the agent.effort
// setting) or a level agents.ClampEffort keeps as it is, and only for a CLI that takes an effort flag.
func ValidEffort(agent, effort string) error {
	if effort == "" {
		return nil
	}
	if e, capped := agents.ClampEffort(effort); capped || e != effort {
		return fmt.Errorf("effort must be one of %s (smithy caps effort at %s)", strings.Join(agents.Efforts, ", "), agents.MaxEffort)
	}
	if !agents.EffortFlags[agent] {
		return fmt.Errorf("%s takes no effort setting; it keeps its own", agent)
	}
	return nil
}

// modelSwitchNote is the transcript line a session's model change leaves, so no switch is silent.
func modelSwitchNote(from, to string) string {
	name := func(m string) string {
		if m == "" {
			return "the agent default"
		}
		return m
	}
	return "model: " + name(from) + " → " + name(to) + " for the next turns"
}

// SetSessionModel sets the model and effort a session's next turns run with. A CLI agent's
// runner is ended so the next message starts one with them; a session mid-turn is refused.
func (sv *Server) SetSessionModel(id, model, effort string) (Session, error) {
	if err := ValidModel(model); err != nil {
		return Session{}, fmt.Errorf("%w: %v", errBadRequest, err)
	}
	sv.mu.Lock()
	defer sv.mu.Unlock()
	l := sv.sessions[id]
	if l == nil {
		return Session{}, errNoSession
	}
	if strings.HasPrefix(l.s.Agent, "api:") {
		return Session{}, fmt.Errorf("%w: an API session's model is part of its agent; start a new session", errBadRequest)
	}
	if err := ValidEffort(l.s.Agent, effort); err != nil {
		return Session{}, fmt.Errorf("%w: %v", errBadRequest, err)
	}
	if l.midTurn() {
		return Session{}, fmt.Errorf("%w: the session is mid-turn; wait for it or /stop it first", errBusy)
	}
	if _, err := sv.appendLocked(KindSessionModel, id, map[string]string{"model": model, "effort": effort}); err != nil {
		return Session{}, err
	}
	if model != l.s.Model {
		_, _ = sv.appendLocked(KindSessionNotice, id, map[string]string{"text": modelSwitchNote(l.s.Model, model)})
	}
	l.s.Model, l.s.Effort = model, effort
	l.context = nil
	if l.runner != nil && !l.stopped {
		l.stopped = true
		l.cancel()
	}
	return l.s, nil
}

func (sv *Server) setSessionModel(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	var req struct {
		Model  string `json:"model"`
		Effort string `json:"effort"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]string{"error": "body must be {\"model\":…,\"effort\":…}"})
		return
	}
	s, err := sv.SetSessionModel(r.PathValue("id"), req.Model, req.Effort)
	if err != nil {
		sessionErr(w, err)
		return
	}
	writeJSON(w, 200, s)
}

// StopSession cancels the running turn, drops queued messages and ends the runner. The session
// stays listed (done) and a later message starts a new runner with the same history.
func (sv *Server) StopSession(id string) error {
	sv.mu.Lock()
	l := sv.sessions[id]
	if l == nil {
		sv.mu.Unlock()
		return errNoSession
	}
	running := l.runner != nil && !l.stopped
	sv.dequeueLocked(l)
	var done chan struct{}
	if running {
		l.stopped = true
		l.cancel()
		done = l.done
	}
	if l.compaction.State == "queued" || l.compaction.State == "running" {
		failed := l.compaction
		failed.State, failed.Detail = "failed", "compaction was stopped; retry with /compact"
		_ = sv.writeCompactionLocked(id, failed)
	}
	sv.setStatusLocked(id, StatusDone, "stopped")
	sv.mu.Unlock()
	if done != nil {
		select {
		case <-done:
		case <-time.After(stopWait):
		}
	}
	return nil
}

// stopWait bounds how long StopSession waits for the runner's last writes before it returns.
const stopWait = 10 * time.Second

// Sessions lists every session, the most recently updated first.
func (sv *Server) Sessions() []Session {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	ps := sv.sortedLocked()
	out := make([]Session, len(ps))
	for i, p := range ps {
		out[i] = *p
	}
	return out
}

// sortedLocked is every session newest first (ties by id), as pointers so a page copies only its
// own rows; valid while sv.mu is held, and not to be changed. The order is kept between calls: a
// call checks it in one pass and sorts again only when a session was added or moved.
func (sv *Server) sortedLocked() []*Session {
	if len(sv.sorted) != len(sv.sessions) {
		sv.sorted = sv.sorted[:0]
		for _, l := range sv.sessions {
			sv.sorted = append(sv.sorted, &l.s)
		}
	}
	if !slices.IsSortedFunc(sv.sorted, newestFirst) {
		slices.SortFunc(sv.sorted, newestFirst)
	}
	return sv.sorted
}

func newestFirst(a, b *Session) int {
	if c := b.Updated.Compare(a.Updated); c != 0 {
		return c
	}
	return strings.Compare(a.ID, b.ID)
}

func (sv *Server) ctx() context.Context {
	if sv.Ctx != nil {
		return sv.Ctx
	}
	return context.Background()
}

func (sv *Server) loop(ctx context.Context, l *live, inbox <-chan heard, r Runner, done chan struct{}) {
	defer close(done)
	defer func() { r.Close() }()
	wake := l.compactWake
	for {
		if ctx.Err() != nil {
			return
		}
		sv.maybeAutoCompact(l)
		if sv.takeCompactRequest(l) {
			sv.doCompact(ctx, l, r)
		}
		idle, stopIdle := sv.idleTimer(l)
		select {
		case <-ctx.Done():
			return
		case msg := <-inbox:
			if !sv.awaitSlot(ctx, l) {
				return
			}
			sv.runTurn(ctx, l, r, msg)
			if nr := sv.switchModel(ctx, l); nr != nil {
				r.Close()
				r = nr
			}
		case <-wake:
		case <-idle:
			sv.idleCompact(l)
		}
		stopIdle()
	}
}

func (sv *Server) runTurn(ctx context.Context, l *live, r Runner, m heard) {
	id, msg := l.s.ID, m.text
	sv.meet(l, r, m)
	sv.mu.Lock()
	if ctx.Err() != nil { // stopped before it began, which the stop has said already
		sv.mu.Unlock()
		return
	}
	hist := sv.effectiveHistoryLocked(l)
	if n := len(hist); n > 0 && hist[n-1].Role == "user" && hist[n-1].Text == msg {
		hist = hist[:n-1]
	}
	if l.s.Goal != "" && l.s.GoalState == "" {
		msg = goalPrompt(l.s.Goal, msg)
	}
	l.resetPartial()
	sv.setStatusLocked(id, StatusWorking, "")
	sv.mu.Unlock()
	e := &emitter{sv: sv, id: id, l: l}
	reply, err := r.Turn(tools.WithJobs(ctx, agentJobs{sv: sv, session: id}), msg, hist, e)
	e.flush()
	l.resetPartial()
	if reply = strings.TrimSpace(reply); reply != "" {
		sv.mu.Lock()
		if _, aerr := sv.appendLocked(KindSessionMessage, id, map[string]string{"role": "agent", "text": reply}); aerr == nil {
			l.history = append(l.history, Exchange{"agent", reply})
			l.s.Active = time.Now().UTC()
		}
		sv.mu.Unlock()
	}
	sv.mu.Lock()
	report := sessionContext(l.s, sv.effectiveHistoryLocked(l))
	if d, ok := r.(interface{ describeContext(*ContextReport) }); ok {
		d.describeContext(&report)
	}
	if e.contextTokens > 0 {
		report.Used, report.Estimated = e.contextTokens, false
	}
	sv.writeContextLocked(l, report)
	_, _ = sv.appendLocked(KindSessionCache, id, e.turnUsage)
	sv.mu.Unlock()
	sv.emitDiff(id, l.s.Dir)
	if sv.Changes != nil {
		go sv.refreshChanges(id, true)
	}
	back, ended := reply, false
	sv.mu.Lock() // so no stop comes between the look and what it decides
	switch {
	case ctx.Err() != nil:
		// A message sent since the stop has a turn of its own by now, and the status is that one's.
		if l.stopped || sv.ctx().Err() != nil {
			sv.setStatusLocked(id, StatusDone, "stopped")
		}
	case err != nil:
		why := line1(text.Clean(err.Error()), 300)
		sv.setStatusLocked(id, StatusFailed, why)
		back, ended = "I could not answer: "+why, true
	case len(l.inbox) == 0 && !sv.goalNextLocked(l, reply):
		sv.setStatusLocked(id, StatusDone, "")
		ended = true
	}
	sv.mu.Unlock()
	if ended {
		sv.answerBack(id, back)
	}
}

var textBatch = 40 * time.Millisecond

type emitter struct {
	sv            *Server
	id            string
	l             *live // the session's live entry, when known: its partial is set without sv.mu
	tmu           sync.Mutex
	pending       strings.Builder
	timer         *time.Timer
	contextTokens int64
	turnUsage     usage.Usage
}

func (e *emitter) Text(t string) {
	if t == "" {
		return
	}
	t = proof.Redact(t)
	e.tmu.Lock()
	e.pending.WriteString(t)
	if e.timer == nil {
		e.timer = time.AfterFunc(textBatch, e.flush)
	}
	e.tmu.Unlock()
	l := e.l
	if l == nil {
		e.sv.mu.Lock()
		l = e.sv.sessions[e.id]
		e.sv.mu.Unlock()
	}
	if l != nil {
		l.pmu.Lock()
		l.partial = appendTail(l.partial, t, btwPartial)
		l.pmu.Unlock()
	}
}

// resetPartial clears the running reply's tail at a turn's start and end.
func (l *live) resetPartial() {
	l.pmu.Lock()
	l.partial = l.partial[:0]
	l.pmu.Unlock()
}

// partialText is the running reply's tail, for /btw and handoffs.
func (l *live) partialText() string {
	l.pmu.Lock()
	defer l.pmu.Unlock()
	return string(l.partial)
}

func (e *emitter) flush() {
	e.tmu.Lock()
	defer e.tmu.Unlock()
	if e.timer != nil {
		e.timer.Stop()
		e.timer = nil
	}
	if e.pending.Len() == 0 {
		return
	}
	_, _ = e.sv.Append(KindSessionText, e.id, map[string]string{"text": e.pending.String()})
	e.pending.Reset()
}

// appendTail is tailBytes(string(b)+t, n) that reuses b's array: it appends t, then drops the
// front so only the last n bytes remain, cut at a rune boundary, without copying the whole tail
// for every chunk.
func appendTail(b []byte, t string, n int) []byte {
	b = append(b, t...)
	if len(b) <= n {
		return b
	}
	cut := len(b) - n
	for cut < len(b) && !utf8.RuneStart(b[cut]) {
		cut++
	}
	return b[:copy(b, b[cut:])]
}

// tailBytes is the last n bytes of s, cut at a rune boundary.
func tailBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[len(s)-n:]
	for len(s) > 0 && !utf8.RuneStart(s[0]) {
		s = s[1:]
	}
	return s
}

// Limits records the plan's usage windows claude reported during the turn.
func (e *emitter) Limits(p PlanLimits) {
	e.flush()
	_, _ = e.sv.Append(KindSessionLimits, e.id, p)
	e.sv.keepLimits(p, time.Now())
}

// Notice is a CLI's note about the run (not the reply), shown muted in the conversation.
func (e *emitter) Notice(t string) {
	e.flush()
	_, _ = e.sv.Append(KindSessionNotice, e.id, map[string]string{"text": proof.Redact(t)})
}

func (e *emitter) Diagnostic(line string) {
	_, _ = e.sv.Append("log", "", map[string]string{"line": proof.Redact(line)})
}

func (e *emitter) Tool(t ToolEvent) {
	e.flush()
	t.Args = json.RawMessage(proof.Redact(string(t.Args)))
	t.Output = proof.Redact(t.Output)
	if len(t.Args) > MaxToolField || !json.Valid(t.Args) {
		t.Args, _ = json.Marshal(clipBytes(string(t.Args), MaxToolField))
	}
	t.Output = clipBytes(t.Output, MaxToolField)
	sv := e.sv
	sv.mu.Lock()
	defer sv.mu.Unlock()
	if _, err := sv.appendLocked(KindSessionTool, e.id, t); err == nil {
		sv.uses.add(t, time.Now())
		sv.notePRsLocked(e.id, t)
		sv.kickChanges(e.id)
	}
}

// ToolStart says that a call began, so a client shows what runs now and not only what ended. A
// harness that reports a call only at its end sends none.
func (e *emitter) ToolStart(t ToolEvent) {
	e.flush()
	_, _ = e.sv.Append(KindSessionToolStart, e.id, ToolEvent{ID: t.ID, Name: t.Name, Args: shortArgs(t.Args)})
}

func toolStart(e Emit, t ToolEvent) {
	if s, ok := e.(interface{ ToolStart(ToolEvent) }); ok {
		s.ToolStart(t)
	}
}

// maxStartArg is the longest argument a call's start carries; its end brings them whole.
const maxStartArg = 200

// shortArgs keeps the text arguments of a call, each cut to one short piece.
func shortArgs(raw json.RawMessage) json.RawMessage {
	var all map[string]any
	if json.Unmarshal(raw, &all) != nil {
		return nil
	}
	short := map[string]string{}
	for k, v := range all {
		if s, ok := v.(string); ok {
			short[k] = clipBytes(proof.Redact(s), maxStartArg)
		}
	}
	b, _ := json.Marshal(short)
	return b
}

func (e *emitter) Usage(u usage.Usage) {
	e.flush()
	sv := e.sv
	sv.mu.Lock()
	e.turnUsage = e.turnUsage.Add(u)
	if u.Context > 0 {
		e.contextTokens = u.Context
	} else if input := u.Input + u.CacheRead + u.CacheWrite; input > 0 {
		e.contextTokens = input
	}
	if _, err := sv.appendLocked(KindSessionUsage, e.id, u); err != nil {
		sv.mu.Unlock()
		return
	}
	ev := events.Event{Kind: "usage", Usage: &u, Session: e.id}
	if l := sv.sessions[e.id]; l != nil {
		t := u
		if l.s.Usage != nil {
			t = l.s.Usage.Add(u)
		}
		l.s.Usage = &t
		ev.Agent, ev.Model = l.s.Agent, l.s.Model
	}
	sv.mu.Unlock()
	if ev.Agent == "" {
		ev.Agent = agents.DefaultCLI(os.Getenv) // what DefaultRunner ran
	}
	_ = events.Append(ev)
}

// Ask records a decision perm:<session>/<n> and waits for its answer; the session shows
// needs_you meanwhile. Any connector or client that answers decisions can answer it.
func (e *emitter) Ask(ctx context.Context, question string, options []string) (string, error) {
	e.flush()
	sv := e.sv
	sv.mu.Lock()
	l := sv.sessions[e.id]
	if l == nil {
		sv.mu.Unlock()
		return "", errNoSession
	}
	if ctx.Err() != nil { // a stopped turn that has not ended yet asks nobody
		sv.mu.Unlock()
		return "", ctx.Err()
	}
	l.asks++
	id := "perm:" + e.id + "/" + strconv.Itoa(l.asks)
	d := Decision{ID: id, Question: line1(question, MaxQuestion), Options: options, Asked: time.Now().UTC(), Session: e.id}
	if _, err := sv.appendLocked(KindAsked, e.id, d); err != nil {
		sv.mu.Unlock()
		return "", err
	}
	sv.decisions[id] = &d
	sv.setStatusLocked(e.id, StatusNeedsYou, d.Question)
	sv.mu.Unlock()
	defer func(turn context.Context) {
		if turn.Err() == nil { // else the stop has set the status, and the next turn may be asking by now
			sv.backToWork(e.id)
		}
	}(ctx)
	ctx, cancel := context.WithTimeout(ctx, permitWait)
	defer cancel()
	for {
		sv.mu.Lock()
		wake := sv.wake
		o := d.Outcome
		if cur := sv.decisions[id]; cur != nil {
			o = cur.Outcome
		}
		sv.mu.Unlock()
		if o != nil {
			return o.Answer, nil
		}
		select {
		case <-ctx.Done():
			sv.closeAnswered(id, "deny", "smithy")
			return "", ctx.Err()
		case <-wake:
		}
	}
}

// backToWork takes a session back to work after a question. A turn that ended while the question was open
// left another status, which stays.
func (sv *Server) backToWork(id string) {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	if l := sv.sessions[id]; l != nil && l.s.Status == StatusNeedsYou {
		sv.setStatusLocked(id, StatusWorking, "")
	}
}

func clipBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	r := []rune(s[:n])
	return string(r[:max(len(r)-1, 0)]) + "…"
}

var (
	errNoSession = errors.New("no such session")
	errBusy      = errors.New("busy")
)

// SessionsDir holds each session's folder (CLI turn logs).
func SessionsDir() string { return filepath.Join(layout.Home(), "sessions") }

func sessionErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errUnknownFolder):
		writeJSON(w, 403, map[string]string{"error": err.Error()})
	case errors.Is(err, errNoSession):
		writeJSON(w, 404, map[string]string{"error": err.Error()})
	case errors.Is(err, errBadRequest):
		writeJSON(w, 400, map[string]string{"error": strings.TrimPrefix(err.Error(), errBadRequest.Error()+": ")})
	case errors.Is(err, errBusy):
		writeJSON(w, 429, map[string]string{"error": strings.TrimPrefix(err.Error(), errBusy.Error()+": ")})
	default:
		writeJSON(w, 500, map[string]string{"error": "store failed"})
	}
}

func (sv *Server) startSession(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	var req struct {
		Bot     string `json:"bot"` // a conversation with this bot, on the model it runs on
		Agent   string `json:"agent"`
		Model   string `json:"model"`
		Effort  string `json:"effort"`
		Dir     string `json:"dir"`
		Message string `json:"message"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxMessage+4<<10)).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]string{"error": "body must be {\"agent\":…,\"dir\":…,\"message\":…}"})
		return
	}
	var s Session
	var err error
	if who := r.Header.Get("X-Smithy-Who"); req.Bot != "" {
		s, err = sv.StartBot(req.Bot, req.Dir, req.Message, who)
	} else {
		s, err = sv.StartSessionEffort(req.Agent, req.Model, req.Effort, req.Dir, req.Message, who)
	}
	if err != nil && s.ID == "" {
		sessionErr(w, err)
		return
	}
	writeJSON(w, 201, s)
}

func (sv *Server) sendSession(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	var req struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxMessage+4<<10)).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]string{"error": "body must be {\"text\":…}"})
		return
	}
	if err := sv.SendSession(r.PathValue("id"), req.Text, r.Header.Get("X-Smithy-Who")); err != nil {
		sessionErr(w, err)
		return
	}
	writeJSON(w, 202, map[string]string{"id": r.PathValue("id"), "status": StatusWorking})
}

func (sv *Server) stopSession(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	if err := sv.StopSession(r.PathValue("id")); err != nil {
		sessionErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"id": r.PathValue("id"), "status": StatusDone})
}

func (sv *Server) listSessions(w http.ResponseWriter, r *http.Request) {
	var l SessionList
	if q := r.URL.Query(); q.Has("limit") || q.Has("cursor") {
		if p := q.Get("project"); p != "" {
			if real, err := filepath.EvalSymlinks(p); err == nil {
				q.Set("project", real)
			}
		}
		sv.mu.Lock()
		l.Sessions, l.Next, l.Total = pageSessions(sv.sortedLocked(), q)
		sv.mu.Unlock()
		l.LastAgent, l.LastModel = sv.Defaults()
		writeJSON(w, 200, l)
		return
	}
	l.Sessions = sv.Sessions()
	if d := r.URL.Query().Get("dir"); d != "" {
		if real, err := filepath.EvalSymlinks(d); err == nil {
			d = real
		}
		var in []Session
		for _, s := range l.Sessions {
			if InProject(s.Dir, d) {
				in = append(in, s)
			}
		}
		l.Sessions = in
	}
	l.LastAgent, l.LastModel = sv.Defaults()
	writeJSON(w, 200, l)
}

func (sv *Server) sessionMail(w http.ResponseWriter, r *http.Request) {
	sv.mu.Lock()
	ok := sv.sessions[r.PathValue("id")] != nil
	sv.mu.Unlock()
	if !ok {
		sessionErr(w, errNoSession)
		return
	}
	writeJSON(w, 200, sv.Mail(r.PathValue("id")))
}

func (sv *Server) getSession(w http.ResponseWriter, r *http.Request) {
	sv.mu.Lock()
	l := sv.sessions[r.PathValue("id")]
	var s Session
	if l != nil {
		s = l.s
	}
	sv.mu.Unlock()
	if l == nil {
		sessionErr(w, errNoSession)
		return
	}
	writeJSON(w, 200, s)
}

// SessionsWorking reports whether any session has a turn running or waits on a person.
func (sv *Server) SessionsWorking() bool {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	return sv.liveCountLocked() > 0
}

// InProject reports whether a session started in dir belongs to the project folder root.
func InProject(dir, root string) bool {
	if dir == "" || root == "" {
		return false
	}
	dir, root = filepath.Clean(dir), filepath.Clean(root)
	return dir == root || strings.HasPrefix(dir, strings.TrimSuffix(root, string(filepath.Separator))+string(filepath.Separator))
}

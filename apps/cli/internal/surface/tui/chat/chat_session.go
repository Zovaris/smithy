package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/daemon"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
)

// sessionAPI is the part of the daemon client the chat drives sessions with.
type sessionAPI interface {
	StartSession(ctx context.Context, agent, dir, msg string) (api.Session, error)
	SendSession(ctx context.Context, id, text string) error
	StopSession(ctx context.Context, id string) error
}

type sessionStartedMsg struct {
	s   api.Session
	err error
}

type sessionErrMsg struct {
	what string
	err  error
}

// noise is one daemon event kept out of the transcript: the status line shows the latest, /log
// all of them.
type noise struct {
	at    time.Time
	text  string
	quiet bool // only in /log: what another part of the screen already shows
}

const maxNoise = 500

// send is enter on a message: the first one starts a session with the last used agent, later
// ones go to the open session. With no daemon behind the chat it only shows the text.
func (m chatView) send(text string) (chatView, tea.Cmd) {
	m.offset = 0
	if m.sess == nil {
		m.push(chatMsg{who: "you", text: text})
		return m, nil
	}
	if m.current != "" && (m.busy(m.current) || len(m.queues[m.current]) > 0) {
		m.enqueue(m.current, text)
		return m, m.drain()
	}
	m.qEdit = false
	api, dir, id, bot := m.sess, m.dir, m.current, m.toBot
	if id == "" && m.proj.dir == "" {
		if pa, ok := api.(projectAPI); ok {
			return m.askProject(pa, text)
		}
	}
	if m.proj.dir != "" {
		dir = m.proj.dir
	}
	if id == "" {
		m.status("starting a session…")
		return m, func() tea.Msg {
			ctx, cancel := daemonCtx()
			defer cancel()
			if b, ok := api.(botAPI); ok && bot != "" {
				s, err := b.StartBot(ctx, bot, dir, text)
				return sessionStartedMsg{s: s, err: err}
			}
			s, err := api.StartSession(ctx, "", dir, text)
			return sessionStartedMsg{s: s, err: err}
		}
	}
	return m, func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		if err := api.SendSession(ctx, id, text); err != nil {
			return sessionErrMsg{what: "send", err: err}
		}
		return nil
	}
}

func (m chatView) stopSession() (chatView, tea.Cmd) {
	if m.current == "" || m.sess == nil {
		m.system("no session is open; /sessions lists them")
		return m, nil
	}
	api, id := m.sess, m.current
	return m, func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		if err := api.StopSession(ctx, id); err != nil {
			return sessionErrMsg{what: "stop", err: err}
		}
		return nil
	}
}

// open shows session id's conversation, keeping the one on screen for when it comes back.
func (m *chatView) open(id string) {
	if id == m.current {
		return
	}
	if id != "" && id == m.pair {
		m.swapPane()
		return
	}
	if m.convs == nil {
		m.convs = map[string][]*chatMsg{}
	}
	if m.current != "" || len(m.msgs) > 0 {
		m.convs[m.current] = m.msgs
	}
	if m.overlay == overlayQueue {
		m.overlay, m.queue = overlayNone, queuePanel{}
	}
	m.current, m.msgs, m.offset, m.focus, m.toBot = id, m.convs[id], 0, -1, ""
	if s, ok := m.session(); ok && s.dir != "" && !m.hereDir(s.dir) {
		m.switchProject(daemon.ProjectRoot(s.dir))
	}
	m.context = nil
	if r, ok := m.contexts[id]; ok {
		m.context = &r
	}
	m.proj = projectPick{}
	delete(m.convs, id)
	for _, c := range m.msgs {
		c.lines = nil
	}
	*m.at = anchor{}
}

// newSession clears the screen; the next message starts a session.
func (m *chatView) newSession() {
	m.open("")
	m.toBot = ""
	m.msgs, m.offset = nil, 0
	*m.at = anchor{}
}

// into appends c to session id's conversation, on screen when it is the open one.
func (m *chatView) into(id string, c chatMsg) {
	if id == m.current {
		m.push(c)
		return
	}
	if m.convs == nil {
		m.convs = map[string][]*chatMsg{}
	}
	if cv := m.convs[id]; len(cv) > 0 && repeats(cv[len(cv)-1], &c) {
		p := cv[len(cv)-1]
		p.times, p.lines = max(p.times, 1)+1, nil
		return
	}
	m.convs[id] = append(m.convs[id], &c)
}

// sessionEvent handles the session_* kinds; false for any other kind.
func (m *chatView) sessionEvent(kind, id string, data json.RawMessage) bool {
	m.list.drop()
	switch kind {
	case daemon.KindSessionStarted:
		var s api.Session
		if json.Unmarshal(data, &s) == nil {
			if s.Created.IsZero() {
				s.Created = m.evAt
			}
			if s.Active.IsZero() {
				s.Active = s.Created
			}
			m.meta(id, s)
		}
	case daemon.KindSessionLinks:
		var l api.SessionLinks
		if json.Unmarshal(data, &l) == nil {
			if s := m.sessionByID(id); s != nil {
				for _, n := range linkChanges(s.links, l) {
					m.into(id, chatMsg{who: "daemon", kind: "system", text: m.th.G.Dot + " " + n})
				}
				m.maybeOfferTend(m.since(m.evAt) < offerFresh && gainedPR(s.links, l))
				if s = m.sessionByID(id); s != nil {
					s.links = &l
				}
			}
		}
	case daemon.KindSessionChanges:
		var c api.SessionChanges
		if json.Unmarshal(data, &c) == nil {
			if s := m.sessionByID(id); s != nil {
				s.changes = &c
			}
			if m.prv != nil && m.prv.session == id {
				m.prv.stale = true
			}
		}
	case daemon.KindSessionGoal:
		var g struct{ Goal, State string }
		if json.Unmarshal(data, &g) == nil {
			m.goalSeen(id, g.Goal, g.State)
		}
	case daemon.KindSessionModel:
		var change struct{ Model, Effort, Agent string }
		if json.Unmarshal(data, &change) == nil {
			for i := range m.sessions {
				if s := &m.sessions[i]; s.id == id {
					if s.model != change.Model {
						m.clearModelContext(id)
					}
					s.model, s.effort = change.Model, change.Effort
					if change.Agent != "" {
						s.agent = change.Agent
					}
					break
				}
			}
		}
		return true
	case daemon.KindSessionArchive:
		var a struct{ Archived bool }
		if json.Unmarshal(data, &a) == nil {
			if s := m.sessionByID(id); s != nil {
				s.archived = a.Archived
			}
		}
		return true
	case daemon.KindSessionCut:
		var c struct{ To string }
		if json.Unmarshal(data, &c) == nil && c.To != "" {
			if s := m.sessionByID(id); s != nil {
				s.cut = true
			}
			m.into(id, chatMsg{who: "daemon", kind: "system", text: m.th.G.Dot + " cut: this session continues in " + c.To + "; its history stays here"})
		}
		return true
	case daemon.KindSessionCache:
		var u usage.Usage
		if json.Unmarshal(data, &u) == nil {
			if m.turnCache == nil {
				m.turnCache = map[string]usage.Usage{}
			}
			m.turnCache[id] = u
		}
		return true
	case daemon.KindSessionContext:
		var report usage.ContextReport
		if json.Unmarshal(data, &report) == nil {
			if m.contexts == nil {
				m.contexts = map[string]usage.ContextReport{}
			}
			m.contexts[id] = report
			if report.Estimated {
				delete(m.ctx, id)
			}
			if id == m.current {
				m.context = &report
				m.ver++
			}
		}
		return true
	case daemon.KindSessionNotice:
		var n struct{ Text, Fallback string }
		if json.Unmarshal(data, &n) == nil && strings.TrimSpace(n.Text) != "" {
			m.into(id, chatMsg{who: "daemon", kind: "system", text: kit.Clean(n.Text)})
			if n.Fallback == "true" {
				m.status(kit.Clean(n.Text))
			}
		}
	case daemon.KindSessionCompaction:
		var c struct{ State, Detail string }
		if json.Unmarshal(data, &c) != nil {
			return true
		}
		var label string
		switch c.State {
		case "queued":
			label = "context compaction queued"
		case "running":
			label = "compacting context"
		case "done":
			label = "context compacted"
		case "failed":
			label = "could not compact context"
		}
		if label != "" {
			if c.Detail != "" {
				label += " · " + kit.Clean(c.Detail)
			}
			m.into(id, chatMsg{who: "daemon", kind: "system", text: label})
		}
	case daemon.KindSessionStatus:
		var d struct{ Status, Detail string }
		if json.Unmarshal(data, &d) == nil {
			m.track(id, d.Status)
			if d.Status != daemon.StatusWorking {
				m.now(id, "")
			}
			if d.Status == daemon.StatusFailed && d.Detail != "" {
				m.into(id, chatMsg{who: "daemon", kind: "system", text: m.th.G.Fail + " " + d.Detail})
			}
		}
	case daemon.KindSessionMessage:
		var d struct{ Role, Text, By string }
		if json.Unmarshal(data, &d) != nil || strings.TrimSpace(d.Text) == "" {
			return true
		}
		m.touch(id)
		m.notePoint(id, d.Role, d.Text)
		if note, ok := m.unwritten(id, d.By, d.Text); ok && d.Role == "user" {
			if note != "" {
				m.into(id, chatMsg{who: "daemon", kind: "system", text: note})
			}
			m.now(id, "")
			return true
		}
		if d.Role == "user" {
			c := chatMsg{who: "you", text: kit.Clean(d.Text)}
			if !m.evAt.IsZero() {
				c.at = m.evAt.Local().Format("15:04")
			}
			m.into(id, c)
			m.now(id, "")
			return true
		}
		if !m.adoptReply(id, d.Text) && m.lastText(id) != strings.TrimSpace(d.Text) {
			m.into(id, chatMsg{who: "agent", text: strings.TrimSpace(d.Text)})
			m.addStreamed(id, len(d.Text))
		}
		if s := m.sessionByID(id); s != nil && s.bot != "" {
			m.hushed(id)
		}
	case daemon.KindSessionMail:
		var ml api.Mail
		if json.Unmarshal(data, &ml) == nil && ml.From != "" && ml.To != "" {
			m.into(ml.To, chatMsg{who: "daemon", kind: "system", text: "← " + m.nameOf(ml.From) + ": " + kit.Clean(ml.Text)})
			m.into(ml.From, chatMsg{who: "daemon", kind: "system", text: "→ " + m.nameOf(ml.To) + ": " + kit.Clean(ml.Text)})
		}
	case daemon.KindSessionText:
		var d struct{ Text string }
		if json.Unmarshal(data, &d) != nil || strings.TrimSpace(d.Text) == "" {
			return true
		}
		if txt := strings.TrimSpace(d.Text); strings.HasPrefix(txt, "{") && json.Valid([]byte(txt)) {
			m.status("agent output: " + kit.Short(txt, 200))
			return true
		}
		m.into(id, chatMsg{who: "daemon", text: strings.TrimSpace(d.Text)})
		m.addStreamed(id, len(d.Text))
	case daemon.KindSessionTool:
		var t daemon.ToolEvent
		if json.Unmarshal(data, &t) == nil && t.Name != "" {
			t.Output, t.Args = m.rel(t.Output), json.RawMessage(m.rel(string(t.Args)))
			ct := toolOf(t)
			m.into(id, chatMsg{who: "daemon", tool: &ct})
			m.now(id, "")
		}
	case daemon.KindSessionToolStart:
		var t daemon.ToolEvent
		if json.Unmarshal(data, &t) == nil && t.Name != "" {
			m.now(id, strings.TrimSpace(t.Name+" "+toolArg(json.RawMessage(m.rel(string(t.Args))))))
		}
	case daemon.KindSessionShell:
		var r daemon.ShellRun
		if json.Unmarshal(data, &r) == nil && r.Cmd != "" {
			m.shellEvent(id, r)
		}
	case daemon.KindSessionDiff:
		var d struct {
			Stat, Patch string
		}
		if json.Unmarshal(data, &d) == nil && d.Patch != "" {
			ct := chatTool{Name: "Diff", Arg: diffFiles(d.Stat), Stat: diffStat(d.Patch), Status: "ok", Lines: patchLines(d.Patch)}
			m.into(id, chatMsg{who: "daemon", tool: &ct})
		}
	case daemon.KindSessionUsage:
		var u usage.Usage
		if json.Unmarshal(data, &u) == nil {
			if m.toks == nil {
				m.toks = map[string]int64{}
			}
			m.toks[id] += u.Input + u.Output
			if m.turnOut == nil {
				m.turnOut = map[string]int64{}
			}
			m.turnOut[id] += u.Output
			if m.ctx == nil {
				m.ctx = map[string]int64{}
			}
			m.ctx[id] = u.Context
			if u.Context == 0 {
				m.ctx[id] = u.Input + u.CacheRead + u.CacheWrite
			}
		}
		if u.CostUSD != nil {
			if m.cost == nil {
				m.cost = map[string]float64{}
			}
			m.cost[id] += *u.CostUSD
		}
	default:
		return false
	}
	return true
}

// lastText is the text of session id's last message, "" when it is not agent text.
// adoptReply marks the text streamed since your last message as the agent's answer when the
// final reply is that same text, so an answer streamed in parts shows once, as the agent's.
func (m *chatView) adoptReply(id, reply string) bool {
	msgs := m.convs[id]
	if id == m.current {
		msgs = m.msgs
	}
	var parts []*chatMsg
	for i := len(msgs) - 1; i >= 0 && msgs[i].who != "you"; i-- {
		if c := msgs[i]; c.who == "daemon" && c.kind == "" && c.tool == nil && c.sh == nil {
			parts = append(parts, c)
		}
	}
	if len(parts) == 0 {
		return false
	}
	var got []string
	for i := len(parts) - 1; i >= 0; i-- {
		got = append(got, parts[i].text)
	}
	if strings.Join(strings.Fields(strings.Join(got, " ")), " ") != strings.Join(strings.Fields(reply), " ") {
		return false
	}
	for _, c := range parts {
		c.who, c.lines = "agent", nil
	}
	return true
}

func (m chatView) lastText(id string) string {
	msgs := m.convs[id]
	if id == m.current {
		msgs = m.msgs
	}
	if n := len(msgs); n > 0 && msgs[n-1].tool == nil && msgs[n-1].who != "you" {
		return msgs[n-1].text
	}
	return ""
}

func (m *chatView) clearModelContext(id string) {
	delete(m.ctx, id)
	delete(m.turnCache, id)
	delete(m.contexts, id)
	if m.current == id {
		m.context = nil
	}
}

func (m *chatView) meta(id string, s api.Session) {
	m.list.drop()
	m.track(id, s.Status)
	if i := m.sessionAt(id); i >= 0 {
		if m.sessions[i].model != s.Model {
			m.clearModelContext(id)
		}
		m.sessions[i].title, m.sessions[i].agent, m.sessions[i].model, m.sessions[i].effort = s.Title, s.Agent, s.Model, s.Effort
		if s.Dir != "" {
			m.sessions[i].dir = s.Dir
		}
		m.sessions[i].prs = s.PRs
		m.sessions[i].archived = s.Archived
		if s.Parent != "" {
			m.sessions[i].parent = s.Parent
		}
		if s.Role != "" {
			m.sessions[i].role = s.Role
		}
		m.sessions[i].bot, m.sessions[i].channel, m.sessions[i].routine, m.sessions[i].cut = s.Bot, s.Channel, s.Routine, s.CutTo != ""
		m.sessions[i].goal, m.sessions[i].goalState = s.Goal, s.GoalState
		if !s.Created.IsZero() {
			m.sessions[i].since = s.Created
		}
		if !s.Active.IsZero() {
			m.sessions[i].active = s.Active
		}
	}
}

// touch moves session id's last activity to the event being applied.
func (m *chatView) touch(id string) {
	m.list.drop()
	at := m.evAt
	if at.IsZero() {
		at = m.clockNow()
	}
	if i := m.sessionAt(id); i >= 0 && at.After(m.sessions[i].active) {
		m.sessions[i].active = at
	}
}

// here reports whether s belongs to the folder the chat runs in.
func (m chatView) here(s chatSession) bool { return m.hereDir(s.dir) }

// hereDir reports whether a session started in dir belongs to this chat's folder.
func (m *chatView) hereDir(dir string) bool {
	return dir == "" || daemon.InProject(dir, m.dir) || daemon.InProject(dir, m.root) || daemon.InProject(dir, m.projDir)
}

// staleAfter is how long a finished or failed session stays in the agents panel before it folds
// into one "older finished or failed" row.
const staleAfter = 24 * time.Hour

// stale reports a done or failed session with no activity for staleAfter; the open one never is.
func (m *chatView) stale(s *chatSession) bool {
	if s.archived || s.id == m.current || (s.state != "done" && s.state != "failed") {
		return false
	}
	at := s.active
	if at.IsZero() {
		at = s.since
	}
	return !at.IsZero() && m.clockNow().Sub(at) > staleAfter
}

// staleIDs is the sessions listed() folds away, in panel scope (this folder, or all with allProj).
func (m *chatView) staleIDs() []string {
	key := listKey{dir: m.dir, root: m.root, current: m.current, allProj: m.allProj}
	if c := m.list; c != nil && c.staleOK && c.fresh(m, key, c.staleKey) {
		return c.staleIDs
	}
	var ids []string
	for i := range m.sessions {
		if s := &m.sessions[i]; m.stale(s) && (m.allProj || m.hereDir(s.dir)) {
			ids = append(ids, s.id)
		}
	}
	if c := m.list; c != nil {
		c.keep(m)
		c.staleOK, c.staleKey, c.staleIDs = true, key, slices.Clip(ids)
	}
	return ids
}

// listed is the agents panel's rows: this folder's sessions, then the other projects' when
// allProj is on; old finished and failed ones only when showStale is on.
func (m *chatView) listed() []chatSession {
	key := listKey{m.dir, m.root, m.current, m.sessStatus, m.sessAgent, m.sessQuery, m.showArchived, m.showStale, m.allProj}
	if c := m.list; c != nil && c.rowsOK && c.fresh(m, key, c.rowsKey) {
		return c.rows
	}
	var in, out []chatSession
	for i := range m.sessions {
		s := &m.sessions[i]
		if s.archived != m.showArchived || (!m.showStale && m.stale(s)) || !m.sessMatch(s) {
			continue
		}
		c := *s
		c.waits = m.needs(s.id) != ""
		if m.hereDir(s.dir) {
			in = append(in, c)
		} else if m.allProj {
			out = append(out, c)
		}
	}
	rows := tree(in)
	if m.allProj {
		rows = append(rows, tree(out)...)
	}
	if c := m.list; c != nil {
		c.keep(m)
		c.rowsOK, c.rowsKey, c.rows = true, key, slices.Clip(rows)
	}
	return rows
}

// listMemo caches listed() and staleIDs() between session changes, so a frame or a keypress
// does not filter and sort every session again. drop clears it; every write to a session calls it.
type listMemo struct {
	first    *chatSession
	n        int
	until    time.Time // the next moment a done or failed session turns stale
	rowsOK   bool
	rowsKey  listKey
	rows     []chatSession
	staleOK  bool
	staleKey listKey
	staleIDs []string
	stats    *sessStats
	recentOK bool
	recentAt listKey
	recent   []chatSession
}

// sessStats is what a frame counts over every session, kept in listMemo until a session changes.
type sessStats struct {
	running, active int
	shelved         map[bool]int // sessions per archived flag
	parent          map[string]string
	hasKid          map[string]bool
}

// stats counts the sessions once per change instead of once per frame.
func (m *chatView) stats() *sessStats {
	c := m.list
	if c != nil && c.stats != nil && c.fresh(m, listKey{}, listKey{}) {
		return c.stats
	}
	st := &sessStats{shelved: map[bool]int{}, parent: make(map[string]string, len(m.sessions)), hasKid: map[string]bool{}}
	for i := range m.sessions {
		s := &m.sessions[i]
		if s.state == "running" {
			st.running++
		}
		if !s.archived {
			st.active++
		}
		st.shelved[s.archived]++
		st.parent[s.id] = s.parent
		if s.parent != "" {
			st.hasKid[s.parent] = true
		}
	}
	if c != nil {
		c.keep(m)
		c.stats = st
	}
	return st
}

type listKey struct {
	dir, root, current, status, agent, query string
	showArchived, showStale, allProj         bool
}

func (c *listMemo) drop() {
	if c != nil {
		*c = listMemo{}
	}
}

// fresh reports whether a cached result made under had still holds for want.
func (c *listMemo) fresh(m *chatView, want, had listKey) bool {
	return want == had && c.n == len(m.sessions) && c.first == firstOf(m.sessions) && !m.clockNow().After(c.until)
}

// keep records the sessions a result is computed from; a different slice drops the old results.
func (c *listMemo) keep(m *chatView) {
	if c.n != len(m.sessions) || c.first != firstOf(m.sessions) || m.clockNow().After(c.until) {
		*c = listMemo{first: firstOf(m.sessions), n: len(m.sessions), until: m.staleFlip()}
	}
}

func firstOf(ss []chatSession) *chatSession {
	if len(ss) == 0 {
		return nil
	}
	return &ss[0]
}

// staleFlip is the next moment a done or failed session turns stale; far ahead when none will.
func (m *chatView) staleFlip() time.Time {
	until := time.Unix(1<<62, 0)
	for i := range m.sessions {
		s := &m.sessions[i]
		if s.archived || (s.state != "done" && s.state != "failed") {
			continue
		}
		if sink := s.doneAt.Add(doneSettle); !s.doneAt.IsZero() && sink.After(m.clockNow()) && sink.Before(until) {
			until = sink
		}
		at := s.active
		if at.IsZero() {
			at = s.since
		}
		if !at.IsZero() && at.Add(staleAfter).Before(until) {
			until = at.Add(staleAfter)
		}
	}
	return until
}

// lastActivity is a session's last turn or message, else when it started.
func lastActivity(s chatSession) time.Time {
	if s.active.After(s.since) {
		return s.active
	}
	return s.since
}

// tree puts each child under its parent; tops and siblings run by last activity across their
// subtree, the most recent first, so a just-created session leads the list.
// doneSettle is how long a session that just finished keeps its place before it drops below
// the active ones.
const doneSettle = 4 * time.Second

// settled reports a finished session past its doneSettle moment: it sorts below active work.
func settled(s chatSession) bool {
	return s.finished() && !s.waits && (s.doneAt.IsZero() || time.Since(s.doneAt) > doneSettle)
}

func tree(ss []chatSession) []chatSession {
	has := map[string]bool{}
	for _, s := range ss {
		has[s.id] = true
	}
	kids := map[string][]chatSession{}
	var tops []chatSession
	for _, s := range ss {
		if s.parent != "" && has[s.parent] && s.parent != s.id {
			kids[s.parent] = append(kids[s.parent], s)
		} else {
			tops = append(tops, s)
		}
	}
	latest := map[string]time.Time{}
	var last func(s chatSession, depth int) time.Time
	last = func(s chatSession, depth int) time.Time {
		if t, ok := latest[s.id]; ok || depth > len(ss) {
			return t
		}
		t := lastActivity(s)
		latest[s.id] = t
		for _, k := range kids[s.id] {
			if kt := last(k, depth+1); kt.After(t) {
				t = kt
			}
		}
		latest[s.id] = t
		return t
	}
	newest := func(a, b chatSession) int {
		if ra, rb := settled(a), settled(b); ra != rb {
			if ra {
				return 1
			}
			return -1
		}
		return last(b, 0).Compare(last(a, 0))
	}
	slices.SortStableFunc(tops, newest)
	for id := range kids {
		slices.SortStableFunc(kids[id], newest)
	}
	out := make([]chatSession, 0, len(ss))
	seen := map[string]bool{}
	var walk func(s chatSession)
	walk = func(s chatSession) {
		if seen[s.id] {
			return
		}
		seen[s.id] = true
		out = append(out, s)
		for _, k := range kids[s.id] {
			walk(k)
		}
	}
	for _, s := range tops {
		walk(s)
	}
	for _, s := range ss {
		walk(s)
	}
	return out
}

func (m chatView) depth(id string) int {
	return depthIn(m.parents(), id)
}

// parents maps each session to its parent, for depthIn.
func (m chatView) parents() map[string]string {
	return m.stats().parent
}

func depthIn(parent map[string]string, id string) int {
	n := 0
	for p := parent[id]; p != "" && n < 64; p = parent[p] {
		if _, ok := parent[p]; !ok {
			break
		}
		n++
	}
	return n
}

func projHint(all bool) string {
	if all {
		return "here"
	}
	return "all"
}

// listedAt is the index of session id in the agents panel's rows, -1 when not listed.
func (m chatView) listedAt(id string) int {
	for i, s := range m.listed() {
		if s.id == id && id != "" {
			return i
		}
	}
	return -1
}

func (m *chatView) now(id, what string) {
	if s := m.sessionByID(id); s != nil {
		s.now = what
	}
}

// toolOf turns a session tool call into a transcript block: its main argument, its output's
// first lines and a line count.
func toolOf(t daemon.ToolEvent) chatTool {
	ct := chatTool{Name: t.Name, Arg: toolArg(t.Args), Status: "ok", Took: t.Took}
	if t.IsError {
		ct.Status = "failed"
	}
	if out := strings.TrimRight(t.Output, "\n"); strings.TrimSpace(out) != "" {
		lines := strings.Split(out, "\n")
		for i, l := range lines {
			lines[i] = kit.Clean(strings.ReplaceAll(l, "\t", "  "))
		}
		ct.Stat = fmt.Sprintf("%d lines", len(lines))
		if len(lines) == 1 {
			ct.Stat = kit.Short(lines[0], 24)
		}
		if len(lines) > 12 {
			lines = append(lines[:12], fmt.Sprintf("… %d more lines", len(lines)-12))
		}
		ct.Lines = lines
	}
	return ct
}

// toolArg is the argument a person reads first: the command, the path or the pattern.
func toolArg(raw json.RawMessage) string {
	var args map[string]any
	if json.Unmarshal(raw, &args) != nil {
		return kit.Short(kit.Clean(string(raw)), 80)
	}
	for _, k := range []string{"command", "cmd", "file_path", "path", "pattern", "query", "url", "description"} {
		if s, ok := args[k].(string); ok && s != "" {
			return kit.Short(kit.Clean(s), 80)
		}
	}
	keys := make([]string, 0, len(args))
	for k := range args {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if s, ok := args[k].(string); ok && s != "" {
			return kit.Short(kit.Clean(s), 80)
		}
	}
	return ""
}

func diffFiles(stat string) string {
	var files []string
	for _, l := range strings.Split(stat, "\n") {
		if f, _, ok := strings.Cut(l, "|"); ok {
			files = append(files, filepath.Base(strings.TrimSpace(f)))
		}
	}
	if len(files) > 3 {
		return strings.Join(files[:3], " ") + fmt.Sprintf(" +%d", len(files)-3)
	}
	return strings.Join(files, " ")
}

func diffStat(patch string) string {
	add, del := 0, 0
	for _, l := range strings.Split(patch, "\n") {
		switch {
		case strings.HasPrefix(l, "+++"), strings.HasPrefix(l, "---"):
		case strings.HasPrefix(l, "+"):
			add++
		case strings.HasPrefix(l, "-"):
			del++
		}
	}
	return fmt.Sprintf("+%d −%d", add, del)
}

// status puts text on the status line and in the log.
func (m *chatView) status(text string) { m.logNoise(noise{at: m.clockNow(), text: text}) }

// logNoise keeps n for /log, once per text; the status line shows it unless it is quiet.
func (m *chatView) logNoise(n noise) {
	for _, o := range m.noise {
		if o.text == n.text {
			return
		}
	}
	m.noise = append(m.noise, n)
	if len(m.noise) > maxNoise {
		m.noise = m.noise[len(m.noise)-maxNoise:]
	}
}

// patchLines is a patch without its git header lines: file names, hunks and changes only.
func patchLines(patch string) []string {
	var out []string
	for _, l := range strings.Split(strings.TrimRight(patch, "\n"), "\n") {
		if strings.HasPrefix(l, "diff --git") || strings.HasPrefix(l, "index ") || strings.HasPrefix(l, "--- ") {
			continue
		}
		out = append(out, l)
	}
	return out
}

// rel shows paths under the chat's folder relative to it.
func (m chatView) rel(s string) string {
	if m.dir == "" {
		return s
	}
	dirs := []string{m.dir}
	if r, err := filepath.EvalSymlinks(m.dir); err == nil && r != m.dir {
		dirs = append(dirs, r)
	}
	for _, d := range dirs {
		s = strings.ReplaceAll(s, strings.TrimSuffix(d, "/")+"/", "")
	}
	return s
}

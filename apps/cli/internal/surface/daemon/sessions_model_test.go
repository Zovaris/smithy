package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
)

// modelTurn is one turn the model holds open: it ends when told to, and a stopped one may take its time.
type modelTurn struct {
	id, msg string
	ctx     context.Context
	e       Emit
	do      chan string
	asking  bool
	over    bool
}

// modelRunner is a fakeRunner that takes an effort and sums up a conversation.
type modelRunner struct {
	fakeRunner
	effort string
}

func (r *modelRunner) SetEffort(e string) { r.effort = e }
func (r *modelRunner) Compact(context.Context, []Exchange, Emit) (string, error) {
	return "so far", nil
}

// model drives a real Server over a real store with random calls and says what must hold at rest.
type model struct {
	t     *testing.T
	r     *rand.Rand
	st    *store.Store
	sv    *Server
	stop  context.CancelFunc
	ids   []string
	queue map[string][]string // the messages a session took and has not begun
	turns []*modelTurn
	log   []string
	n     int
	wrong string
}

func (m *model) boot() {
	sv, err := New(m.st, testToken, nil, nil)
	if err != nil {
		m.t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	sv.Ctx, m.stop = ctx, cancel
	sv.Runners = func(_, name, _, sdir string) (Runner, error) {
		id := filepath.Base(sdir)
		mr := &modelRunner{}
		mr.fn = func(ctx context.Context, msg string, _ []Exchange, e Emit) (string, error) {
			t := &modelTurn{id: id, msg: msg, ctx: ctx, e: e, do: make(chan string)}
			m.sv.mu.Lock()
			m.turns = append(m.turns, t)
			if s := m.sv.sessions[id].s; s.Model != name || s.Effort != mr.effort {
				m.wrong = fmt.Sprintf("%s runs on %q %q, and it is set to %q %q", id, name, mr.effort, s.Model, s.Effort)
			}
			if !strings.HasSuffix(msg, goalContinue) {
				if q := m.queue[id]; len(q) == 0 || !strings.HasSuffix(msg, q[0]) {
					m.wrong = fmt.Sprintf("%s began %q, and what waits is %q", id, msg, q)
				} else {
					m.queue[id] = q[1:]
				}
			}
			m.sv.mu.Unlock()
			defer func() { t.over = true }()
			for {
				switch <-t.do {
				case "ask":
					t.asking = true
					_, err := e.Ask(ctx, "May I?", []string{"allow", "deny"})
					t.asking = false
					if err != nil {
						return "", err
					}
				case "fail":
					return "", errors.New("it broke")
				default:
					return "re:" + msg, ctx.Err()
				}
			}
		}
		return mr, nil
	}
	m.sv = sv
}

func (m *model) running() []*modelTurn {
	return slices.DeleteFunc(slices.Clone(m.turns), func(t *modelTurn) bool { return t.over })
}

func (m *model) tell(t *modelTurn, what string) {
	if !t.asking {
		t.do <- what
	}
}

func (m *model) say(f string, a ...any) { m.log = append(m.log, fmt.Sprintf(f, a...)) }

// send writes in session id; what it takes is known to wait before the turn can begin.
func (m *model) send(id string) {
	m.n++
	msg := fmt.Sprintf("m%03d", m.n)
	m.sv.mu.Lock()
	m.queue[id] = append(m.queue[id], msg)
	m.sv.mu.Unlock()
	err := m.sv.SendSession(id, msg, "local")
	if err != nil {
		m.queue[id] = m.queue[id][:len(m.queue[id])-1]
	}
	m.say("send %s %s: %v", id, msg, err)
	synctest.Wait()
}

// halt stops session id without waiting for its turn, which may go on for a while.
func (m *model) halt(id string) {
	m.say("stop %s", id)
	m.sv.mu.Lock()
	m.queue[id] = nil
	m.sv.mu.Unlock()
	go func(sv *Server) { _ = sv.StopSession(id) }(m.sv)
	synctest.Wait()
}

// talk has n turns with session id.
func (m *model) talk(id string, n int) {
	for range n {
		m.send(id)
		m.tell(m.running()[0], "end")
		synctest.Wait()
	}
}

func (m *model) step() {
	id := m.ids[m.r.IntN(len(m.ids))]
	op, run := m.r.IntN(18), m.running()
	switch {
	case op < 3:
		m.send(id)
	case op == 3:
		m.halt(id)
	case op == 4:
		m.say("restart")
		m.restart()
	case op == 5:
		m.say("model %s", id)
		_, _ = m.sv.SetSessionModel(id, []string{"a", "b"}[m.r.IntN(2)], []string{"", "low"}[m.r.IntN(2)])
	case op == 8:
		m.say("compact %s: %v", id, m.sv.CompactSession(id))
	case op == 9:
		m.say("archive %s", id)
		_, _ = m.sv.SetSessionArchived(id, m.r.IntN(2) == 0)
	case op == 10:
		if len(run) > 0 {
			t := run[m.r.IntN(len(run))]
			m.say("name a model in %s", t.id)
			m.sv.mu.Lock()
			if t.ctx.Err() == nil {
				m.sv.sessions[t.id].next = &agents.Pick{Agent: "claude", Model: "c", Effort: "high"}
			}
			m.sv.mu.Unlock()
		}
	case op == 11:
		m.say("crash")
		m.crash()
	case op == 6:
		goal := []string{"", "win"}[m.r.IntN(2)]
		m.say("goal %s %q", id, goal)
		_, _ = m.sv.SetSessionGoal(id, goal)
	case op == 7:
		if p := m.sv.Pending(); len(p) > 0 {
			d := p[m.r.IntN(len(p))]
			o, err := m.sv.Answer(d.ID, "allow", "local")
			m.say("answer %s: %v %v", d.ID, o.Won, err)
		}
	case len(run) > 0:
		t := run[m.r.IntN(len(run))]
		what := []string{"ask", "fail", "end", "end"}[m.r.IntN(4)]
		m.say("turn %s %s: %s", t.id, t.msg, what)
		m.tell(t, what)
	}
}

// drain ends every turn that is still open, so nothing of a daemon outlives it.
func (m *model) drain() {
	m.stop()
	synctest.Wait()
	for len(m.running()) > 0 {
		for _, t := range m.running() {
			m.tell(t, "end")
		}
		synctest.Wait()
	}
}

func (m *model) restart() {
	m.drain()
	m.turns, m.queue = nil, map[string][]string{}
	m.boot()
}

// crash is a restart where the old daemon wrote nothing after this moment; what it knew comes back.
func (m *model) crash() {
	m.t.Helper()
	keep := func(sv *Server) (out []string) {
		for _, id := range m.ids {
			s, _ := sv.session(id)
			s.Status, s.Detail, s.Updated, s.Active, s.Created = "", "", time.Time{}, time.Time{}, time.Time{}
			b, _ := json.Marshal(s)
			sv.mu.Lock()
			l := sv.sessions[id]
			out = append(out, fmt.Sprintf("%s %q %q %d", b, l.history, l.compaction.Summary, l.compaction.Through))
			sv.mu.Unlock()
		}
		return out
	}
	was, last := keep(m.sv), m.sv.lastSeq
	m.drain()
	if _, err := m.st.DB().Exec("DELETE FROM events WHERE seq > ?", last); err != nil {
		m.t.Fatal(err)
	}
	m.turns, m.queue = nil, map[string][]string{}
	m.boot()
	if is := keep(m.sv); !slices.Equal(was, is) {
		m.wrong = fmt.Sprintf("a crash lost something\nwas %s\nis  %s", strings.Join(was, "\n    "), strings.Join(is, "\n    "))
	}
}

func (m *model) check() {
	m.t.Helper()
	fail := func(f string, a ...any) {
		m.t.Helper()
		_ = m.st.Each(0, func(e store.Event) error {
			m.log = append(m.log, fmt.Sprint(e.Seq, " ", e.Kind, " ", e.Session, " ", string(e.Data)[:min(len(e.Data), 90)]))
			return nil
		})
		m.t.Fatalf("%s\nafter:\n%s", fmt.Sprintf(f, a...), strings.Join(m.log, "\n"))
	}
	if m.wrong != "" {
		fail("%s", m.wrong)
	}
	now := map[string]*modelTurn{}
	for _, t := range m.running() {
		if t.ctx.Err() == nil {
			if now[t.id] != nil {
				fail("%s runs two turns at once", t.id)
			}
			now[t.id] = t
		}
	}
	// What a client that only reads the events has open is what the daemon has open.
	open, ever := map[string]bool{}, map[string]bool{}
	if err := m.st.Each(0, func(e store.Event) error {
		var d struct{ ID string }
		_ = json.Unmarshal(e.Data, &d)
		switch e.Kind {
		case KindAsked:
			open[d.ID] = !ever[d.ID]
			ever[d.ID] = true
		case KindAnswered:
			open[d.ID] = false
		}
		return nil
	}); err != nil {
		m.t.Fatal(err)
	}
	asked := map[string]bool{}
	for _, d := range m.sv.Pending() {
		if asked[d.Session] = true; !open[d.ID] {
			fail("the question %s is open and no client shows it", d.ID)
		}
	}
	for _, s := range m.sv.Sessions() {
		t := now[s.ID]
		want := []string{StatusDone, StatusFailed}
		if t != nil {
			want = []string{StatusWorking}
			if t.asking {
				want = []string{StatusNeedsYou}
			}
		}
		waits := s.Status == StatusWorking && s.Detail == queuedDetail
		if waits && len(now) < MaxSessions() {
			fail("%s waits for a slot and %d run", s.ID, len(now))
		}
		if t == nil && !waits && len(m.queue[s.ID]) > 0 {
			fail("%s runs nothing and %q wait", s.ID, m.queue[s.ID])
		}
		if !slices.Contains(want, s.Status) && !waits {
			fail("%s is %s (%s), want %v; turn %+v", s.ID, s.Status, s.Detail, want, t)
		}
		if asked[s.ID] != (t != nil && t.asking) {
			fail("%s has an open question: %v; turn %+v", s.ID, asked[s.ID], t)
		}
	}
}

// play runs f on a daemon with three idle sessions and max slots, in virtual time.
func play(t *testing.T, seed uint64, max string, f func(*model)) {
	t.Helper()
	t.Setenv("SMITHY_HOME", t.TempDir())
	st, err := store.Open(filepath.Join(t.TempDir(), "s.db")) // outside the bubble: its goroutines outlive it
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := config.Set(config.UserFile(), "session.max", max); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		m := &model{t: t, r: rand.New(rand.NewPCG(seed, 0)), st: st, queue: map[string][]string{}}
		m.boot()
		defer func() { m.drain(); time.Sleep(time.Hour); synctest.Wait() }()
		for range 3 {
			s, err := m.sv.StartSession("claude", dir, "", "local")
			if err != nil {
				t.Fatal(err)
			}
			m.ids = append(m.ids, s.ID)
		}
		f(m)
	})
}

// TestSessionsModel sends, stops, answers, compacts, restarts and crashes at random, with turns that end late,
// and checks after each step that what a session says of itself agrees with what runs. A failure prints the
// calls that led to it; the same seed makes them again. To look for more, raise seeds and steps.
func TestSessionsModel(t *testing.T) {
	const seeds, steps = 9, 120
	for seed := range uint64(seeds) {
		t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) {
			play(t, seed, []string{"1", "2", "20"}[seed%3], func(m *model) {
				for range steps {
					m.step()
					synctest.Wait()
					m.check()
				}
			})
		})
	}
}

// TestSessionsModelFound is what the model found, each as the few calls it takes.
func TestSessionsModelFound(t *testing.T) {
	for _, c := range []struct {
		name, max string
		f         func(m *model, a, b string)
	}{
		{"a question asked after a restart is a new one", "20", func(m *model, a, _ string) {
			m.send(a)
			m.tell(m.running()[0], "ask")
			synctest.Wait()
			_, _ = m.sv.Answer(m.sv.Pending()[0].ID, "allow", "local")
			synctest.Wait()
			m.restart()
			m.send(a)
			m.tell(m.running()[0], "ask")
		}},
		{"a message leaves an open question open", "20", func(m *model, a, _ string) {
			m.send(a)
			m.tell(m.running()[0], "ask")
			synctest.Wait()
			m.send(a)
		}},
		{"a stopped turn that ends late leaves the next one alone", "20", func(m *model, a, _ string) {
			m.send(a)
			m.halt(a)
			m.send(a)
			m.tell(m.running()[0], "end")
		}},
		{"a stopped turn that has not ended asks nobody", "20", func(m *model, a, _ string) {
			m.send(a)
			m.halt(a)
			m.send(a)
			m.tell(m.running()[1], "ask")
			synctest.Wait()
			m.tell(m.running()[0], "ask")
		}},
		{"a second message still says it waits for a slot", "1", func(m *model, a, b string) {
			m.send(a)
			m.send(b)
			m.send(b)
		}},
		{"one that waits for a slot can be compacted", "1", func(m *model, a, b string) {
			m.talk(b, 9)
			m.send(a)
			m.send(b)
			if err := m.sv.CompactSession(b); err != nil {
				m.t.Fatal(err)
			}
			m.tell(m.running()[0], "end")
		}},
		{"compacting a stopped session keeps its effort", "20", func(m *model, a, _ string) {
			m.talk(a, 9)
			_, _ = m.sv.SetSessionModel(a, "b", "low")
			synctest.Wait()
			if err := m.sv.CompactSession(a); err != nil {
				m.t.Fatal(err)
			}
			synctest.Wait()
			m.send(a)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			play(t, 0, c.max, func(m *model) {
				c.f(m, m.ids[0], m.ids[1])
				synctest.Wait()
				m.check()
			})
		})
	}
}

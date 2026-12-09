package tasktree

import (
	"context"
	"database/sql"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/roster"
)

func TestSpawnUnderTerminalParentIsRejected(t *testing.T) {
	tr, f := newTree(t)
	ctx := context.Background()
	b, _ := tr.Spawn(ctx, Req{Role: "build", Prompt: "x"})
	tr.Cancel(b)
	id, err := tr.Spawn(ctx, Req{Parent: b, Role: "explore", Prompt: "x"})
	got, _ := tr.Get(id)
	if err == nil || got.State != Rejected || !strings.Contains(got.Reason, "cancelled") {
		t.Fatalf("child of cancelled parent: %+v %v", got, err)
	}
	for _, s := range f.started {
		if s == id {
			t.Fatal("launched a child of a cancelled parent")
		}
	}
}

func TestConcurrentSpawnRespectsMaxRunning(t *testing.T) {
	for range 5 {
		tr, f := newTree(t)
		ctx := context.Background()
		var wg sync.WaitGroup
		for range 8 {
			wg.Go(func() { tr.Spawn(ctx, Req{Role: "build", Prompt: "x"}) })
		}
		wg.Wait()
		seen := map[string]bool{}
		for _, id := range f.started {
			if seen[id] {
				t.Fatalf("task %s launched twice: %v", id, f.started)
			}
			seen[id] = true
		}
		if len(f.started) > 2 {
			t.Fatalf("max_running 2 but %d launched", len(f.started))
		}
	}
}

func TestDeadRunnerFreesSlotWithoutAwait(t *testing.T) {
	tr, f := newTree(t)
	ctx := context.Background()
	a, _ := tr.Spawn(ctx, Req{Role: "build", Prompt: "x"})
	b, _ := tr.Spawn(ctx, Req{Role: "build", Prompt: "x"})
	c, _ := tr.Spawn(ctx, Req{Role: "build", Prompt: "x"})
	tr.S.Move(a, Working, nil)
	tr.S.Move(b, Working, nil)
	f.dead = true
	if err := tr.Drain(); err != nil {
		t.Fatal(err)
	}
	if got, _ := tr.Get(c); got.PID == 0 {
		t.Fatal("queued task never starts while both runners are dead")
	}
	if got, _ := tr.Get(a); got.State != Failed || !strings.Contains(got.Reason, "runner") {
		t.Fatalf("dead runner not reaped: %+v", got)
	}
}

func TestLaunchDoesNotRewindARunningTask(t *testing.T) {
	tr, _ := newTree(t)
	tr.Launch = startHook{func(t Task) { tr.S.Move(t.ID, Working, func(x *Task) { x.PID = 99 }) }}
	id, _ := tr.Spawn(context.Background(), Req{Role: "build", Prompt: "x"})
	if got, _ := tr.Get(id); got.State != Working || got.PID != 99 {
		t.Fatalf("launch rewound the task: %+v", got)
	}
}

type startHook struct{ f func(Task) }

func (s startHook) Start(t Task) (int, error) { s.f(t); return 4242, nil }
func (startHook) Stop(Task) error             { return nil }
func (startHook) Alive(int) bool              { return true }

func TestBadAttemptsAreAnError(t *testing.T) {
	s, p := openStore(t)
	s.Insert(Task{ID: "x", Depth: 1, State: Submitted})
	db, err := sql.Open("sqlite", "file:"+p)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`UPDATE agent_tasks SET attempts = 'not json' WHERE id = 'x'`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get("x"); err == nil {
		t.Fatal("corrupt attempts read without an error")
	}
}

func TestRosterMissIsLogged(t *testing.T) {
	tr, _ := newTree(t)
	var model, note string
	tr.Resolved = func(m, n string) { model, note = m, n }
	id, err := tr.Spawn(context.Background(), Req{Role: "docs", Prompt: "x"})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := tr.Get(id)
	if got.Model != "" || model != "" || !strings.Contains(note, "harness default") || !strings.Contains(note, "nobody to ask") {
		t.Fatalf("model %q note %q task %+v", model, note, got)
	}
}

func TestTitleIsTheBriefsFirstLine(t *testing.T) {
	for in, want := range map[string]string{"\n# Fix the login\nbody": "Fix the login", "  plain words\n": "plain words", "": "t-1"} {
		if got := Title(in, "t-1"); got != want {
			t.Errorf("%q = %q, want %q", in, got, want)
		}
	}
}

func TestStaleClaimFreesItsSlot(t *testing.T) {
	tr, _ := newTree(t)
	tr.S.Insert(Task{ID: "stuck", Depth: 1, Role: "build", State: Submitted, PID: -1})
	db := tr.S.db
	if _, err := db.Exec(`UPDATE agent_tasks SET updated_at = '2000-01-01T00:00:00Z' WHERE id = 'stuck'`); err != nil {
		t.Fatal(err)
	}
	if err := tr.Drain(); err != nil {
		t.Fatal(err)
	}
	if got, _ := tr.Get("stuck"); got.State != Failed {
		t.Fatalf("a claim whose launcher died holds its slot: %+v", got)
	}
}

func TestExplicitTopModelOnlyForDecide(t *testing.T) {
	s, _ := openStore(t)
	r, _ := roster.Load(func(k string) (string, bool) {
		return `{"models":[{"id":"claude:anthropic/fable","tier":"top","roles":["decide","build"]}]}`, k == "roster"
	})
	tr := &Tree{S: s, Roster: func() (roster.Roster, error) { return r, nil }, Launch: &fakeLaunch{}, Poll: 5 * time.Millisecond}
	id, err := tr.Spawn(context.Background(), Req{Role: "build", Model: "claude:anthropic/fable", Prompt: "x"})
	got, _ := tr.Get(id)
	if err == nil || !strings.Contains(got.Reason, "top") {
		t.Fatalf("top model for build: %+v %v", got, err)
	}
}

func TestReusedRunnerPidDoesNotRefuseASession(t *testing.T) {
	tr, _ := newTree(t)
	tr.Same = func(pid int, start string) bool { return start == "now" }
	id, _ := tr.Spawn(context.Background(), Req{Role: "build", Prompt: "x"})
	tr.S.Move(id, Working, func(x *Task) { x.PID, x.Start = 777, "before reboot" })
	if me, err := tr.Caller("", []int{777}); err != nil || me.ID != "" {
		t.Fatalf("a reused pid refused a session: %v", err)
	}
	tr.S.Move(id, Working, func(x *Task) { x.Start = "now" })
	if _, err := tr.Caller("", []int{777}); err == nil {
		t.Fatal("a live runner's child became root")
	}
}

package tasktree

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/roster"
)

type fakeLaunch struct {
	mu      sync.Mutex
	started []string
	stopped []string
	dead    bool
}

func (f *fakeLaunch) Start(t Task) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.started = append(f.started, t.ID)
	return 4242, nil
}
func (f *fakeLaunch) Stop(t Task) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stopped = append(f.stopped, t.ID)
	return nil
}
func (f *fakeLaunch) Alive(int) bool { return !f.dead }

func testRoster() roster.Roster {
	r, _ := roster.Load(func(key string) (string, bool) {
		if key == "roster" {
			return `{"limits":{"max_depth":2,"max_running":2},"models":[{"id":"claude:anthropic/haiku","tier":"cheap","roles":["build","explore","test"]},{"id":"codex:openai/gpt#high","tier":"strong","roles":["review"]}]}`, true
		}
		return "", false
	})
	return r
}

func newTree(t *testing.T) (*Tree, *fakeLaunch) {
	s, _ := openStore(t)
	f := &fakeLaunch{}
	return &Tree{S: s, Roster: func() (roster.Roster, error) { return testRoster(), nil }, Launch: f, Poll: 5 * time.Millisecond}, f
}

func TestSpawnPersistsAndResolvesByRole(t *testing.T) {
	tr, f := newTree(t)
	id, err := tr.Spawn(context.Background(), Req{Role: "build", Prompt: "x"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := tr.Get(id)
	if err != nil || got.Model != "claude:anthropic/haiku" || got.Depth != 1 || got.State != Submitted || got.PID != 4242 {
		t.Fatalf("%+v %v", got, err)
	}
	if !slices.Contains(f.started, id) {
		t.Fatal("not launched")
	}
}

func TestSpawnRejections(t *testing.T) {
	tr, _ := newTree(t)
	ctx := context.Background()
	exp, _ := tr.Spawn(ctx, Req{Role: "explore", Prompt: "x"})
	cases := map[string]Req{
		"role not in spawn list": {Parent: exp, Role: "build", Prompt: "x"},
		"unknown role":           {Role: "nope", Prompt: "x"},
		"model not in roster":    {Model: "claude:anthropic/other", Prompt: "x"},
	}
	b, _ := tr.Spawn(ctx, Req{Role: "build", Prompt: "x"})
	e2, _ := tr.Spawn(ctx, Req{Parent: b, Role: "explore", Prompt: "x"})
	cases["deeper than max_depth"] = Req{Parent: e2, Role: "explore", Prompt: "x"}
	tr.S.Insert(Task{ID: "deep-builder", Parent: b, Depth: 2, Role: "build", State: Working})
	cases["depth 3 > 2"] = Req{Parent: "deep-builder", Role: "explore", Prompt: "x"}
	for name, req := range cases {
		id, err := tr.Spawn(ctx, req)
		if !errors.Is(err, ErrRejected) || id == "" {
			t.Errorf("%s: %q %v", name, id, err)
			continue
		}
		if got, _ := tr.Get(id); got.State != Rejected || got.Reason == "" {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestQueueOverMaxRunning(t *testing.T) {
	tr, f := newTree(t)
	ctx := context.Background()
	var ids []string
	for range 3 {
		id, _ := tr.Spawn(ctx, Req{Role: "build", Prompt: "x"})
		ids = append(ids, id)
	}
	if len(f.started) != 2 {
		t.Fatalf("started %v, want 2 (max_running)", f.started)
	}
	tr.S.Move(ids[0], Completed, nil)
	if err := tr.Drain(); err != nil {
		t.Fatal(err)
	}
	if len(f.started) != 3 || f.started[2] != ids[2] {
		t.Fatalf("started %v", f.started)
	}
}

func TestAwaitTimeoutAndTerminal(t *testing.T) {
	tr, _ := newTree(t)
	ctx := context.Background()
	id, _ := tr.Spawn(ctx, Req{Role: "build", Prompt: "x"})
	if _, err := tr.Await(ctx, id, 20*time.Millisecond); !errors.Is(err, ErrTimeout) {
		t.Fatalf("want timeout, got %v", err)
	}
	go func() {
		time.Sleep(20 * time.Millisecond)
		tr.S.Move(id, Completed, func(t *Task) { t.Result = "done: completed\n" })
	}()
	got, err := tr.Await(ctx, id, time.Second)
	if err != nil || got.State != Completed {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestAwaitFailsADeadRunner(t *testing.T) {
	tr, f := newTree(t)
	id, _ := tr.Spawn(context.Background(), Req{Role: "build", Prompt: "x"})
	tr.S.Move(id, Working, nil)
	f.dead = true
	got, err := tr.Await(context.Background(), id, time.Second)
	if err != nil || got.State != Failed || !strings.Contains(got.Reason, "runner") {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestCancelCascades(t *testing.T) {
	tr, f := newTree(t)
	ctx := context.Background()
	a, _ := tr.Spawn(ctx, Req{Role: "build", Prompt: "x"})
	b, _ := tr.Spawn(ctx, Req{Parent: a, Role: "explore", Prompt: "x"})
	done, _ := tr.Spawn(ctx, Req{Parent: a, Role: "test", Prompt: "x"})
	tr.S.Move(done, Completed, nil)
	n, err := tr.Cancel(a)
	if err != nil || n != 2 {
		t.Fatalf("cancelled %d %v", n, err)
	}
	for id, want := range map[string]State{a: Cancelled, b: Cancelled, done: Completed} {
		if got, _ := tr.Get(id); got.State != want {
			t.Errorf("%s: %s, want %s", id, got.State, want)
		}
	}
	if len(f.stopped) != 2 {
		t.Fatalf("stopped %v", f.stopped)
	}
}

func TestAskReachesParentAndAnswer(t *testing.T) {
	tr, _ := newTree(t)
	ctx := context.Background()
	id, _ := tr.Spawn(ctx, Req{Role: "build", Prompt: "x"})
	tr.S.Move(id, Working, nil)
	if err := tr.Answer(id, "early"); err == nil {
		t.Fatal("answered a task that asked nothing")
	}
	ans := make(chan string)
	go func() { a, _ := tr.Ask(ctx, id, "which db?"); ans <- a }()
	got, err := tr.Await(ctx, id, time.Second)
	if err != nil || got.State != InputRequired || got.Question != "which db?" {
		t.Fatalf("%+v %v", got, err)
	}
	if err := tr.Answer(id, "sqlite"); err != nil {
		t.Fatal(err)
	}
	if a := <-ans; a != "sqlite" {
		t.Fatalf("answer %q", a)
	}
	if got, _ := tr.Get(id); got.State != Working || got.Question != "" {
		t.Fatalf("%+v", got)
	}
}

func TestRunWritesResultOrBuildsIt(t *testing.T) {
	for _, tc := range []struct {
		name  string
		write string
		exit  int
		want  State
		done  string
	}{
		{"child wrote it", "done: completed\nsummary: did it\n", 0, Completed, "completed"},
		{"missing", "", 3, Failed, "failed"},
		{"malformed", "nonsense", 0, Completed, "completed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tr, _ := newTree(t)
			calls := 0
			tr.Agent = func(_ context.Context, r AgentRun) (int, string) {
				calls++
				if !strings.Contains(r.Prompt, "$SMITHY_RESULT_FILE") || r.Env[ResultEnv] == "" || r.Env[TaskEnv] == "" {
					t.Errorf("run %+v", r)
				}
				if tc.write != "" {
					os.WriteFile(r.Env[ResultEnv], []byte(tc.write), 0o600)
				}
				return tc.exit, "last words"
			}
			tr.Dir = t.TempDir()
			id, _ := tr.Spawn(context.Background(), Req{Role: "build", Prompt: "x", Cwd: t.TempDir()})
			if err := tr.Run(context.Background(), id); err != nil {
				t.Fatal(err)
			}
			got, _ := tr.Get(id)
			r, err := ParseResult(got.Result)
			if got.State != tc.want || err != nil || r.Done != tc.done || calls != 1 {
				t.Fatalf("%+v %v calls=%d", got, err, calls)
			}
			if _, err := os.Stat(filepath.Join(tr.Dir, id+".result")); err != nil {
				t.Fatal(err)
			}
		})
	}
}

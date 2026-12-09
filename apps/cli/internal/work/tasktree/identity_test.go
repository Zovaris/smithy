package tasktree

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"
)

func TestRunnerTokenProvesTheTask(t *testing.T) {
	tr, _ := newTree(t)
	tr.Dir = t.TempDir()
	id, _ := tr.Spawn(context.Background(), Req{Role: "build", Prompt: "x"})
	var me Task
	var meErr error
	tr.Agent = func(_ context.Context, r AgentRun) (int, string) {
		me, meErr = tr.Caller(r.Env[TokenEnv], nil)
		return 0, ""
	}
	if err := tr.Run(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if meErr != nil || me.ID != id {
		t.Fatalf("caller = %+v %v", me, meErr)
	}
	if _, err := tr.Caller("forged", nil); !errors.Is(err, ErrNoIdentity) {
		t.Fatalf("forged token: %v", err)
	}
}

func TestInsideATaskNeverBecomesRoot(t *testing.T) {
	tr, _ := newTree(t)
	id, _ := tr.Spawn(context.Background(), Req{Role: "build", Prompt: "x"})
	tr.S.Move(id, Working, func(x *Task) { x.PID = 777 })
	if _, err := tr.Caller("", []int{1234, 777, 1}); !errors.Is(err, ErrNoIdentity) {
		t.Fatalf("a process under a runner became root: %v", err)
	}
	if me, err := tr.Caller("", []int{1234, 1}); err != nil || me.ID != "" {
		t.Fatalf("a session = %+v %v", me, err)
	}
}

func TestWithinIsTheCallersSubtree(t *testing.T) {
	tr, _ := newTree(t)
	ctx := context.Background()
	a, _ := tr.Spawn(ctx, Req{Role: "build", Prompt: "x"})
	b, _ := tr.Spawn(ctx, Req{Parent: a, Role: "explore", Prompt: "x"})
	other, _ := tr.Spawn(ctx, Req{Role: "build", Prompt: "x"})
	if err := tr.Within(a, b); err != nil {
		t.Errorf("own child: %v", err)
	}
	for _, x := range []string{other, a} {
		if err := tr.Within(a, x); err == nil {
			t.Errorf("%s reached %s", a, x)
		}
	}
	if err := tr.Within("", other); err != nil {
		t.Errorf("a session reaches every task: %v", err)
	}
}

func TestAncestorsStartWithThisProcess(t *testing.T) {
	a := Ancestors()
	if len(a) < 2 || a[0] != os.Getpid() || !slices.Contains(a, os.Getppid()) {
		t.Fatalf("ancestors = %v", a)
	}
}

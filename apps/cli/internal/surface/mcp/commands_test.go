package mcp

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/roster"
	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	"github.com/Zovaris/smithy/apps/cli/internal/work/tasktree"
)

type noLaunch struct{}

func (noLaunch) Start(tasktree.Task) (int, error) { return 0, nil }
func (noLaunch) Stop(tasktree.Task) error         { return nil }
func (noLaunch) Alive(int) bool                   { return true }

func taskTable(t *testing.T, who Caller) ([]Command, *tasktree.Tree) {
	st, err := store.Open(filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	tr := &tasktree.Tree{S: tasktree.New(st.DB()), Launch: noLaunch{}, Poll: 5 * time.Millisecond,
		Roster: func() (roster.Roster, error) { return roster.Load(func(string) (string, bool) { return "", false }) }}
	return TaskCommands(func() (*tasktree.Tree, error) { return tr, nil }, who), tr
}

func TestToolsMatchTheCommandTable(t *testing.T) {
	cmds, _ := taskTable(t, Caller{})
	var names []string
	for _, c := range cmds {
		names = append(names, c.Name)
		tool := c.Tool()
		if tool.Name != strings.ReplaceAll(c.Name, "-", "_") {
			t.Errorf("tool %s for command %s", tool.Name, c.Name)
		}
		props := tool.Schema["properties"].(map[string]any)
		if len(props) != len(c.Params) {
			t.Errorf("%s: %d tool args, %d params", c.Name, len(props), len(c.Params))
		}
		for _, p := range c.Params {
			if _, ok := props[p.Name]; !ok {
				t.Errorf("%s: tool lacks %s", c.Name, p.Name)
			}
		}
	}
	for _, want := range []string{"spawn", "await", "get", "cancel", "answer"} {
		if !slices.Contains(names, want) {
			t.Errorf("no %s command", want)
		}
	}
}

func find(cmds []Command, name string) Command {
	for _, c := range cmds {
		if c.Name == name {
			return c
		}
	}
	return Command{}
}

func TestSpawnAwaitThroughCLIAndTool(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "p.md"), []byte("explore the repo"), 0o600)
	cmds, tr := taskTable(t, Caller{Cwd: dir})
	a, err := find(cmds, "spawn").ParseCLI([]string{"--role", "explore", "p.md"})
	if err != nil {
		t.Fatal(err)
	}
	out, code, err := find(cmds, "spawn").Run(context.Background(), a)
	id := strings.TrimSpace(out)
	if err != nil || code != 0 || !strings.HasPrefix(id, "t-") {
		t.Fatalf("%q %d %v", out, code, err)
	}
	aw := find(cmds, "await")
	a, _ = aw.ParseCLI([]string{id, "--timeout=1"})
	if out, code, _ := aw.Run(context.Background(), a); code != 124 || !strings.Contains(out, "state: submitted") {
		t.Fatalf("timeout: %q %d", out, code)
	}
	tr.S.Move(id, tasktree.Completed, func(x *tasktree.Task) { x.Result = "done: completed\n" })
	out, err = aw.Tool().Call(context.Background(), Args{"id": id})
	if err != nil || !strings.Contains(out, "state: completed") || !strings.Contains(out, "done: completed") {
		t.Fatalf("%q %v", out, err)
	}
}

func TestRejectedSpawnPrintsReason(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "p.md"), []byte("x"), 0o600)
	cmds, _ := taskTable(t, Caller{Cwd: dir, Role: "explore"})
	out, code, err := find(cmds, "spawn").Run(context.Background(), Args{"role": "build", "prompt_file": "p.md"})
	if err != nil || code != 1 || !strings.Contains(out, "state: rejected") || !strings.Contains(out, "may not spawn") {
		t.Fatalf("%q %d %v", out, code, err)
	}
}

func TestAskParentOnlyInsideATask(t *testing.T) {
	cmds, _ := taskTable(t, Caller{})
	if _, _, err := find(cmds, "ask-parent").Run(context.Background(), Args{"question": "q"}); err == nil {
		t.Fatal("ask-parent outside a task")
	}
}

func TestParseCLIErrors(t *testing.T) {
	cmds, _ := taskTable(t, Caller{})
	for _, args := range [][]string{{}, {"--nope", "x", "p"}, {"a", "b"}} {
		if _, err := find(cmds, "spawn").ParseCLI(args); err == nil {
			t.Errorf("%v accepted", args)
		}
	}
	if _, err := find(cmds, "await").ParseCLI([]string{"t-1", "--timeout", "soon"}); err == nil {
		t.Error("non-number timeout accepted")
	}
}

func TestNowHasZone(t *testing.T) {
	t.Setenv("TZ", "Europe/Madrid")
	out := Now(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))
	if !strings.Contains(out, "time: 2026-01-02T03:04:05Z") || !strings.Contains(out, "zone: Europe/Madrid") {
		t.Fatal(out)
	}
}

func TestTaskCallerActsOnlyBelowItself(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "p.md"), []byte("look"), 0o600)
	_, tr := taskTable(t, Caller{})
	tr.Dir = t.TempDir()
	ctx := context.Background()
	other, _ := tr.Spawn(ctx, tasktree.Req{Role: "build", Prompt: "x"})
	me, _ := tr.Spawn(ctx, tasktree.Req{Role: "build", Prompt: "x"})
	open := func() (*tasktree.Tree, error) { return tr, nil }
	ran := false
	tr.Agent = func(_ context.Context, r tasktree.AgentRun) (int, string) {
		ran = true
		cmds := TaskCommands(open, Caller{Cwd: dir, Token: r.Env[tasktree.TokenEnv]})
		out, code, err := find(cmds, "spawn").Run(ctx, Args{"role": "explore", "prompt_file": "p.md"})
		child := strings.TrimSpace(out)
		if got, _ := tr.Get(child); err != nil || code != 0 || got.Parent != me {
			t.Errorf("spawn from the task: %q %d %v parent %q", out, code, err, got.Parent)
		}
		if _, _, err := find(cmds, "get").Run(ctx, Args{"id": child}); err != nil {
			t.Errorf("get own child: %v", err)
		}
		for _, c := range []struct {
			name string
			a    Args
		}{{"get", Args{"id": other}}, {"cancel", Args{"id": other}}, {"answer", Args{"id": other, "text": "x"}}, {"await", Args{"id": other, "timeout": 1.0}}} {
			if _, _, err := find(cmds, c.name).Run(ctx, c.a); err == nil || !strings.Contains(err.Error(), "not below") {
				t.Errorf("%s on another task: %v", c.name, err)
			}
		}
		forged := TaskCommands(open, Caller{Cwd: dir, Task: other})
		if _, _, err := find(forged, "ask-parent").Run(ctx, Args{"question": "q", "timeout": 1.0}); err == nil {
			t.Error("ask-parent posing as another task")
		}
		if _, _, err := find(forged, "spawn").Run(ctx, Args{"role": "build", "prompt_file": "p.md"}); err == nil {
			t.Error("spawn with a claimed task id and no token")
		}
		return 0, ""
	}
	if err := tr.Run(ctx, me); err != nil || !ran {
		t.Fatal(err)
	}
	if got, _ := tr.Get(other); got.State.Terminal() {
		t.Errorf("another task was touched: %+v", got)
	}
}

//go:build harness

package daemon

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Zovaris/smithy/internal/roles"
)

func waitGot(t *testing.T, rec *busRec, id string, n int) []string {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if g := rec.got(id); len(g) >= n {
			return g
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("session %s got %d messages, want %d: %q", id, len(rec.got(id)), n, rec.got(id))
	return nil
}

func TestTaskRunDeliversDigest(t *testing.T) {
	sv, rec, root := busTest(t)
	s, err := sv.StartSession("claude", root, "start", "you")
	if err != nil {
		t.Fatal(err)
	}
	waitStatus(t, sv, s.ID, StatusDone)
	key := sv.BusKey(s.ID)
	cmd := "echo ok pkg/a; echo 'x_test.go:12: want 1 got 2'; echo '--- FAIL: TestX'; echo chatter; exit 1"
	v, err := sv.TaskRun(key, TaskRunReq{Command: cmd, Digest: "only failing tests with file:line and error"})
	if err != nil || v.ID == "" {
		t.Fatalf("task_run returns an id at once: %+v %v", v, err)
	}
	got := waitGot(t, rec, s.ID, 2)[1]
	for _, want := range []string{v.ID, "exit 1", "x_test.go:12: want 1 got 2", "--- FAIL: TestX", "task_output"} {
		if !strings.Contains(got, want) {
			t.Errorf("result message lacks %q: %q", want, got)
		}
	}
	if _, body, _ := strings.Cut(got, "<task-output"); strings.Contains(body, "chatter") {
		t.Errorf("the digest drops lines that are not failures: %q", got)
	}
	out, err := sv.TaskOutput(key, v.ID)
	if err != nil || !strings.Contains(out.Output, "chatter") || out.State != "failed" {
		t.Fatalf("task_output has the full output: %+v %v", out, err)
	}
	if _, err := sv.TaskOutput(sv.BusKey(mustSession(t, sv, root).ID), v.ID); err == nil {
		t.Error("another session cannot read the task")
	}
}

func mustSession(t *testing.T, sv *Server, dir string) Session {
	t.Helper()
	s, err := sv.StartSession("claude", dir, "", "you")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestTaskRunTimeoutAndRefusals(t *testing.T) {
	sv, rec, root := busTest(t)
	s := mustSession(t, sv, root)
	key := sv.BusKey(s.ID)
	v, err := sv.TaskRun(key, TaskRunReq{Command: "sleep 5", Timeout: 1})
	if err != nil {
		t.Fatal(err)
	}
	got := waitGot(t, rec, s.ID, 1)[0]
	if !strings.Contains(got, "timed out") || !strings.Contains(got, v.ID) {
		t.Fatalf("a timed-out task says so: %q", got)
	}
	for name, req := range map[string]TaskRunReq{
		"empty":         {},
		"both":          {Command: "true", Workflow: "x"},
		"smithy memory": {Command: "true && smithy memory add 'x'"},
		"outside":       {Command: "true", Cwd: t.TempDir()},
		"bad workflow":  {Workflow: "../x"},
		"dangerous":     {Command: "rm -rf /"},
	} {
		if _, err := sv.TaskRun(key, req); err == nil {
			t.Errorf("%s: refused", name)
		}
	}
	if _, err := sv.TaskRun("nope", TaskRunReq{Command: "true"}); err == nil {
		t.Error("a wrong key is refused")
	}
}

func TestRunSuggestionGoesBackToTheAgent(t *testing.T) {
	sv, rec, root := busTest(t)
	s := mustSession(t, sv, root)
	if _, err := sv.RunSuggestion(s.ID, "echo hello-run"); err != nil {
		t.Fatal(err)
	}
	got := waitGot(t, rec, s.ID, 1)[0]
	if !strings.Contains(got, "hello-run") || !strings.Contains(got, "The user ran") {
		t.Fatalf("the run's result reaches the agent: %q", got)
	}
	deadline := time.Now().Add(5 * time.Second)
	for len(shellEvents(t, sv, s.ID)) == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if len(shellEvents(t, sv, s.ID)) != 1 {
		t.Error("the run lands in the transcript like a !cmd")
	}
}

func TestDigest(t *testing.T) {
	t.Parallel()
	lines := []string{"ok  a 0.1s", "=== RUN TestA", "a_test.go:9: boom", "--- FAIL: TestA (0.00s)", "FAIL", "warning: slow", "done"}
	d, _ := digest(lines, "only failing tests with file:line and error", 1)
	if !strings.Contains(d, "a_test.go:9: boom") || strings.Contains(d, "=== RUN") || strings.Contains(d, "warning") {
		t.Fatalf("failure digest: %q", d)
	}
	if d, _ := digest(lines, "warnings", 0); !strings.Contains(d, "warning: slow") || strings.Contains(d, "boom") {
		t.Fatalf("word digest: %q", d)
	}
	if d, _ := digest(lines, "", 0); !strings.Contains(d, "done") {
		t.Fatalf("no digest keeps the tail: %q", d)
	}
	if d, ok := digest([]string{"ok all"}, "failing tests", 0); !ok || !strings.Contains(d, "no line matched") {
		t.Fatalf("a passing run says nothing matched: %q", d)
	}
}

func TestTaskDigestFallsBackToTheCheapModel(t *testing.T) {
	sv, rec, root := busTest(t)
	var mu sync.Mutex
	var asked []string
	base := sv.Runners
	sv.Runners = func(agent, model, dir, sdir string) (Runner, error) {
		r, _ := base(agent, model, dir, sdir)
		return &btwRunner{model: model, mu: &mu, asked: &asked, turn: r.Turn}, nil
	}
	s := mustSession(t, sv, root)
	if _, err := sv.TaskRun(sv.BusKey(s.ID), TaskRunReq{Command: "echo alpha; echo beta", Digest: "the slowest package"}); err != nil {
		t.Fatal(err)
	}
	got := waitGot(t, rec, s.ID, 1)[0]
	mu.Lock()
	defer mu.Unlock()
	if len(asked) != 1 || !strings.Contains(asked[0], "the slowest package") || !strings.Contains(asked[0], "alpha") || !strings.HasPrefix(asked[0], "haiku|") {
		t.Fatalf("an ask no filter answers goes to the cheap model: %q", asked)
	}
	if !strings.Contains(got, "the tests run with go test") || !strings.Contains(got, "cheap model") {
		t.Fatalf("the model's digest is delivered: %q", got)
	}
}

func TestTaskDigestRunsThroughTheSessionProvider(t *testing.T) {
	if got := roles.Format([]roles.Entry{digestEntry(Session{Agent: "claude", Model: "opus", Provider: "mygw"})}); got != "mygw:haiku" {
		t.Errorf("digest on a provider session = %q, want mygw:haiku", got)
	}
	if got := roles.Format([]roles.Entry{digestEntry(Session{Agent: "claude", Model: "opus"})}); got != "claude:haiku" {
		t.Errorf("digest without a provider = %q", got)
	}
}

package board

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
	"github.com/Zovaris/smithy/apps/cli/internal/work/linear"
)

// oneIssue is a fake Linear holding one issue that updates apply to, as Linear would.
type oneIssue struct {
	mu                 sync.Mutex
	body, status, kind string
	minute             int
	updates            int
	labels             []any
}

var linearKinds = map[string]string{"Accepted": "unstarted", "Spec in review": "started", "Approved": "unstarted", "In Progress": "started", "Done": "completed", "Todo": "unstarted"}

func (o *oneIssue) set(body, status string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.change(body, status)
}

func (o *oneIssue) change(body, status string) {
	o.minute++
	o.body, o.status, o.kind = body, status, linearKinds[status]
}

func (o *oneIssue) get() (body, status string, updates int) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.body, o.status, o.updates
}

func (o *oneIssue) serve(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var q req
		_ = json.Unmarshal(raw, &q)
		o.mu.Lock()
		defer o.mu.Unlock()
		node := map[string]any{"id": "uuid-1", "identifier": "TK-1", "title": "T", "description": o.body, "url": "https://linear.app/x/TK-1",
			"state": map[string]any{"name": o.status, "type": o.kind}, "labels": map[string]any{"nodes": o.labels}, "team": map[string]any{"key": "TK"},
			"updatedAt": time.Date(2026, 11, 24, 10, o.minute, 0, 0, time.UTC).Format("2006-01-02T15:04:05.000Z")}
		data := map[string]any{}
		switch {
		case strings.Contains(q.Query, "issueUpdate"):
			in := q.Variables["input"].(map[string]any)
			body, status := o.body, o.status
			if v, ok := in["description"].(string); ok {
				body = v
			}
			if v, ok := in["stateId"].(string); ok {
				status = strings.TrimPrefix(v, "id ")
			}
			o.updates++
			o.change(body, status)
			data["issueUpdate"] = map[string]any{"success": true}
		case strings.Contains(q.Query, "issues("):
			data["issues"] = map[string]any{"nodes": []any{node}, "pageInfo": map[string]any{"hasNextPage": false}}
		case strings.Contains(q.Query, "issue(id"):
			data["issue"] = node
		case strings.Contains(q.Query, "workflowStates"):
			var ns []any
			for n, k := range linearKinds {
				ns = append(ns, map[string]any{"id": "id " + n, "name": n, "type": k, "position": len(n)})
			}
			data["workflowStates"] = map[string]any{"nodes": ns}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
	t.Cleanup(srv.Close)
	old := linear.Endpoint
	linear.Endpoint = srv.URL
	t.Cleanup(func() { linear.Endpoint = old })
}

// TestMain also plays smithy agent for the serve loop, which runs its own binary: the read-only spec
// agent answers with a numbered spec, and an orchestrator (--bg) is a process that is already gone.
func TestMain(m *testing.M) {
	if len(os.Args) < 2 || os.Args[1] != "agent" {
		os.Exit(m.Run())
	}
	if os.Args[2] == "--bg" {
		fmt.Println("999998 /dev/null")
		return
	}
	b, _ := os.ReadFile(os.Args[len(os.Args)-1])
	n := regexp.MustCompile(`SPEC-BEGIN-(\w+)`).FindStringSubmatch(string(b))[1]
	f, _ := os.OpenFile(runsFile(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	_, _ = f.WriteString("x")
	f.Close()
	fmt.Printf("SPEC-BEGIN-%s\n### Problem\nspec number %d\n### Scope\ns\n### Out of scope\no\n### Acceptance criteria\na\n### Technical approach\nt\nSPEC-END-%s\n", n, runs(), n)
}

func runsFile() string { return filepath.Join(os.Getenv("SMITHY_HOME"), "spec-runs") }
func runs() int        { b, _ := os.ReadFile(runsFile()); return len(b) }

// serveOnce is one smithy auto serve cycle, spec run included.
func serveOnce(t *testing.T) {
	t.Helper()
	os.Remove(auto.LockFile())
	var logs []string
	var mu sync.Mutex
	sv, err := auto.NewServer(auto.ServeOptions{Agent: "claude", Once: true}, func(l string) { mu.Lock(); logs = append(logs, l); mu.Unlock() })
	if err != nil {
		t.Fatal(err)
	}
	sv.StopNotify()
	if err := sv.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Log(strings.Join(logs, "\n"))
}

func launchedText(t *testing.T) (int, string) {
	t.Helper()
	st, err := auto.Load()
	if err != nil {
		t.Fatal(err)
	}
	n, body := 0, ""
	for _, ls := range st.Launched {
		for _, l := range ls {
			n++
			f, _ := filepath.Glob(filepath.Join(l.Dir, l.Item+"-*.md"))
			b, _ := os.ReadFile(f[0])
			body = string(b)
		}
	}
	return n, body
}

var specSettings = map[string]string{"auto.enabled": "true", "auto.sources": "board", "auto.statuses": "Approved", "auto.spec_statuses": "Accepted", "auto.spec_review_status": "Spec in review"}

const text = "The export is slow.\r\n\n- keep\tme  \n"

// The spec step on both boards: a local task moved with --status, and a task whose text and status
// Linear owns. Same steps, same result, also for an idea from chat, whose intake label stays on, and with
// the auto label, which never builds an issue in the spec step.
func TestSpecStepOnTheBoard(t *testing.T) {
	for _, c := range []struct {
		synced bool
		labels []string
	}{{false, nil}, {true, nil}, {false, []string{IntakeLabel}}, {true, []string{IntakeLabel}}, {false, []string{IntakeLabel, "auto"}}, {true, []string{IntakeLabel, "auto"}}} {
		synced := c.synced
		t.Run(fmt.Sprintf("synced %v %v", synced, c.labels), func(t *testing.T) {
			set := map[string]string{"linear.team": "TK", "board.linear_sync": fmt.Sprint(synced)}
			for k, v := range specSettings {
				set[k] = v
			}
			b := setup(t, set)
			if out, err := exec.Command("git", "init", "-q").CombinedOutput(); err != nil { // the task dir is named after the repo
				t.Fatalf("git init: %v %s", err, out)
			}
			RegisterSource()
			lin := &oneIssue{labels: []any{}}
			for _, l := range c.labels {
				lin.labels = append(lin.labels, map[string]any{"name": l})
			}
			lin.serve(t)
			move := func(body, status string) {
				t.Helper()
				if synced {
					lin.set(body, status)
				} else if err := b.Set(1, map[string]string{"body": body, "status": status}); err != nil {
					t.Fatal(err)
				}
			}
			now := func() (string, string) {
				if synced {
					body, status, _ := lin.get()
					return body, status
				}
				got, err := b.Get(1)
				if err != nil {
					t.Fatal(err)
				}
				return got.Body, got.LinearStatus
			}
			want := func(what string, specs, builds int) {
				t.Helper()
				if n, _ := launchedText(t); runs() != specs || n != builds {
					t.Fatalf("%s: %d specs and %d builds, want %d and %d", what, runs(), n, specs, builds)
				}
			}
			if !synced {
				if _, err := b.Add(Task{Title: "T", Labels: c.labels}); err != nil {
					t.Fatal(err)
				}
			}
			move(text, "Accepted")
			serveOnce(t)
			want("accepted", 1, 0)
			body, status := now()
			if !strings.HasPrefix(body, text) || status != "Spec in review" || !strings.Contains(body, "spec number 1") {
				t.Fatalf("%s: %q", status, body)
			}
			serveOnce(t)
			serveOnce(t)
			want("in review", 1, 0)

			move(body, "Accepted")
			serveOnce(t)
			serveOnce(t)
			want("moved back", 2, 0)
			body, _ = now()
			if !strings.HasPrefix(body, text) || strings.Contains(body, "number 1") || strings.Count(body, auto.SpecStart) != 1 {
				t.Fatalf("rewritten: %q", body)
			}

			move(strings.Replace(body, "spec number 2", "as a person edited it", 1), "Approved")
			serveOnce(t)
			want("approved", 2, 1)
			if _, task := launchedText(t); !strings.Contains(task, "> as a person edited it") {
				t.Errorf("the worker's task:\n%s", task)
			}

			// built, then asked for again: a done task still gets a spec, and its approval builds it
			src, err := auto.Sources["board"](mustSettings(t))
			if err != nil {
				t.Fatal(err)
			}
			for _, st := range []string{"started", "completed"} {
				if err := auto.Report([]auto.Source{src}, "board:B-1", st, ""); err != nil {
					t.Fatal(err)
				}
			}
			serveOnce(t)
			if _, status := now(); synced && status != "Done" || !synced && status != "" {
				t.Errorf("after the build it is in %q", status)
			}
			move(body, "Accepted")
			serveOnce(t)
			want("accepted after the build", 3, 1)
			body, _ = now()
			if !synced {
				if err := b.Set(1, map[string]string{"state": "todo"}); err != nil {
					t.Fatal(err)
				}
			}
			move(body, "Approved")
			serveOnce(t)
			want("approved again", 3, 2)
		})
	}
}

func mustSettings(t *testing.T) auto.Settings {
	t.Helper()
	s, err := auto.LoadSettings()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// A local idea nobody moved gets no spec and no build, with auto.mode all and the auto label too.
func TestAnIdeaNobodyMovedGetsNoSpec(t *testing.T) {
	b := setup(t, specSettings)
	RegisterSource()
	if _, err := b.Add(Task{Title: "T", Labels: []string{IntakeLabel, "auto"}}); err != nil {
		t.Fatal(err)
	}
	for _, st := range []string{"", "Backlog", "Spec in review"} {
		b.Set(1, map[string]string{"status": st})
		serveOnce(t)
		if n, _ := launchedText(t); runs() != 0 || n != 0 {
			t.Fatalf("in %q: %d specs and %d builds", st, runs(), n)
		}
	}
}

func TestWriteIsConditional(t *testing.T) {
	b := setup(t, nil)
	id, _ := b.Add(Task{Title: "T", Body: "old"})
	b.Set(id, map[string]string{"status": "Accepted"})
	src := &Source{b: b, set: auto.Settings{SpecStatuses: []string{"Accepted"}}}
	was, err := src.Read("1")
	if err != nil || was.Status != "Accepted" {
		t.Fatalf("read %+v %v", was, err)
	}
	b.Set(id, map[string]string{"body": "a person's edit"})
	if err := src.Write(was, "spec", "Review"); err != auto.ErrChanged {
		t.Fatalf("err = %v", err)
	}
	if got, _ := b.Get(id); got.Body != "a person's edit" || got.LinearStatus != "Accepted" {
		t.Fatalf("task = %+v", got)
	}
}

// With the spec step off a local task's status means nothing, as before.
func TestLocalStatusNeedsTheSpecStep(t *testing.T) {
	b := setup(t, nil)
	id, _ := b.Add(Task{Title: "T"})
	b.Set(id, map[string]string{"status": "Approved"})
	is, err := (&Source{b: b, set: auto.Settings{Statuses: []string{"Approved"}}}).Poll(time.Time{})
	if err != nil || len(is) != 1 || is[0].Status != "" {
		t.Fatalf("poll %+v %v", is, err)
	}
}

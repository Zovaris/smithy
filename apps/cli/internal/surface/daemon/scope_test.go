package daemon

import (
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
	"github.com/Zovaris/smithy/apps/cli/internal/work/stats"
	"github.com/Zovaris/smithy/apps/cli/internal/work/workflow"
)

func TestScopeNamesAParentsReposAndItsSessions(t *testing.T) {
	_, u, _ := sessionTest(t, okRun)
	top, _ := filepath.EvalSymlinks(t.TempDir())
	codes := filepath.Join(top, "Codes")
	a := filepath.Join(codes, "a")
	mkRepo(t, a)
	mkRepo(t, filepath.Join(codes, "b"))
	if code, m := post(t, u+"/v1/sessions", `{"agent":"claude","dir":"`+a+`","message":"hi"}`); code != 201 {
		t.Fatalf("start: %d %v", code, m)
	}
	if code, _ := post(t, u+"/v1/projects", `{"dir":"`+codes+`"}`); code != 200 {
		t.Fatal("add parent")
	}
	var l ProjectList
	if c := getJSONAt(t, u+"/v1/projects", &l); c != 200 {
		t.Fatal(c)
	}
	if c := getJSONAt(t, u+"/v1/plans?dir="+url.QueryEscape(top), nil); c != 403 {
		t.Errorf("a folder the daemon does not know: %d, want 403", c)
	}
	var pl PlanList
	if c := getJSONAt(t, u+"/v1/plans?dir="+url.QueryEscape(codes), &pl); c != 200 {
		t.Errorf("plans in a parent: %d", c)
	}
}

func TestScopeFilters(t *testing.T) {
	top, _ := filepath.EvalSymlinks(t.TempDir())
	codes := filepath.Join(top, "Codes")
	a, b := filepath.Join(codes, "a"), filepath.Join(top, "other")
	mkRepo(t, a)
	os.MkdirAll(b, 0o755)
	sc := newScope(codes, []Session{{ID: "s1", Dir: filepath.Join(a, "x")}, {ID: "s2", Dir: b}})
	if !sc.names["a"] || !sc.names["Codes"] || sc.names["other"] {
		t.Errorf("names: %v", sc.names)
	}
	ps := sc.plans([]PlanInfo{{Repo: "a"}, {Repo: "other"}})
	if len(ps) != 1 || ps[0].Repo != "a" {
		t.Errorf("plans: %+v", ps)
	}
	es := sc.events([]events.Event{{Session: "s1"}, {Session: "s2"}, {Kind: "run"}})
	if len(es) != 1 || es[0].Session != "s1" {
		t.Errorf("events keep this project's sessions only: %+v", es)
	}
	ws := sc.workflows([]workflow.Info{{Workflow: workflow.Workflow{Name: "here", Dir: a}}, {Workflow: workflow.Workflow{Name: "there", Dir: b}}, {Workflow: workflow.Workflow{Name: "global"}}})
	if len(ws) != 2 || ws[0].Name != "here" || ws[1].Name != "global" {
		t.Errorf("workflows: this project's and the ones with no folder: %+v", ws)
	}
	s := sc.snapshot(stats.Snapshot{
		Batches:   []stats.Batch{{Name: "x", Items: []stats.Item{{Repo: "a"}, {Repo: "other"}}}, {Name: "y", Items: []stats.Item{{Repo: "other"}}}},
		Tasks:     []stats.TaskList{{Dir: filepath.Join(a, "tasks")}, {Dir: filepath.Join(b, "tasks")}},
		Worktrees: []stats.Worktree{{Path: filepath.Join(a, "wt")}, {Path: b}},
		Waiting:   []stats.Waiting{{Session: "s1"}, {Session: "s2"}},
		Sessions:  []stats.Session{{ID: "s1"}, {ID: "s2"}},
		Events:    []events.Event{{Kind: "launched", Batch: "x"}, {Kind: "launched", Batch: "y"}, {Kind: "usage", Session: "s1"}, {Kind: "poll"}},
	})
	if len(s.Sessions) != 1 || len(s.Events) != 2 {
		t.Errorf("the project's workers and sessions: %+v %+v", s.Sessions, s.Events)
	}
	if len(s.Batches) != 1 || len(s.Batches[0].Items) != 1 || len(s.Tasks) != 1 || len(s.Worktrees) != 1 || len(s.Waiting) != 1 {
		t.Errorf("snapshot: %+v", s)
	}
}

func TestBoardOfAParentGathersItsRepos(t *testing.T) {
	top, _ := filepath.EvalSymlinks(t.TempDir())
	for _, r := range []string{"a", "b"} {
		mkRepo(t, filepath.Join(top, r))
		write(t, filepath.Join(top, r, "docs", "specs", "feat", "01-x.md"), "# x\n\nStatus: todo\n")
	}
	b := boardOf(top)
	if len(b.Lists) != 2 || b.Lists[0].Name != "a/feat" || b.Lists[1].Name != "b/feat" {
		t.Errorf("a parent's board lists its repos' task dirs by repo: %+v", b.Lists)
	}
}

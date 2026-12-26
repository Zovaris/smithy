package daemon

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/work/tasks"
)

// plansHome writes two plans under a fresh plans folder: smithy/v2 (a spec, three tasks, one with
// a PR and one blocked) and other/old (one task, no spec, older).
func plansHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("SMELT_PLANS", home)
	write := func(rel, body string) {
		p := filepath.Join(home, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("other/old/01-a.md", "# 01 · Old task\nStatus: done\n")
	old := time.Now().Add(-48 * time.Hour)
	os.Chtimes(filepath.Join(home, "other/old/01-a.md"), old, old)
	os.Chtimes(filepath.Join(home, "other/old"), old, old)
	write("smithy/v2/spec.md", "# Plans in the harness\n\nRead-only.\n")
	write("smithy/v2/01-api.md", "# 01 · Plans API\nStatus: done\nPR: https://github.com/o/r/pull/7\n")
	write("smithy/v2/02-tui.md", "# 02 · TUI view\nStatus: doing\nBlocked by: 01\nPR: -\n")
	write("smithy/v2/03-web.md", "# 03 · Web view\nStatus: todo\nBlocked by: 02\n")
	write("smithy/v2/notes.txt", "not a plan file")
	write("smithy/.hidden/01-x.md", "# 01 · Hidden\n")
	return home
}

func TestPlansListsEveryPlanNewestFirst(t *testing.T) {
	_, u, _ := sessionTest(t, nil)
	home := plansHome(t)
	l, err := (&Client{Base: u, Token: testToken}).Plans(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if l.Home != home || len(l.Plans) != 2 {
		t.Fatalf("plans %+v", l)
	}
	p := l.Plans[0]
	if p.Repo != "smithy" || p.Name != "v2" || p.Title != "Plans in the harness" || p.Total != 3 {
		t.Fatalf("first %+v", p)
	}
	if p.Counts["done"] != 1 || p.Counts["doing"] != 1 || p.Counts["todo"] != 1 || p.Blocked != 1 {
		t.Fatalf("counts %+v blocked %d", p.Counts, p.Blocked)
	}
	if l.Plans[1].Repo != "other" || l.Plans[1].Title != "Old task" { // no spec: its first task names it
		t.Fatalf("second %+v", l.Plans[1])
	}
}

func TestPlanShowsItsSpecAndTasks(t *testing.T) {
	_, u, _ := sessionTest(t, nil)
	plansHome(t)
	c := &Client{Base: u, Token: testToken}
	p, err := c.Plan(context.Background(), "smithy", "v2")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p.Spec, "Read-only.") || len(p.Tasks) != 3 {
		t.Fatalf("plan %+v", p)
	}
	if tk := p.Tasks[0]; tk.PR != "https://github.com/o/r/pull/7" || tk.PRURL != tk.PR || filepath.Base(tk.File) != "01-api.md" {
		t.Fatalf("task 1 %+v", tk)
	}
	if tk := p.Tasks[1]; tk.PR != "" || tk.PRURL != "" || tk.Blocked {
		t.Fatalf("task 2 %+v", tk)
	}
	if !p.Tasks[2].Blocked {
		t.Fatalf("task 3 not blocked %+v", p.Tasks[2])
	}
	f, err := c.PlanFile(context.Background(), "smithy", "v2", "02-tui.md")
	if err != nil || !strings.HasPrefix(f.Text, "# 02 · TUI view") || f.Name != "02-tui.md" {
		t.Fatalf("file %+v %v", f, err)
	}
	if f.Title != "02 · TUI view" || len(f.Fields) != 3 || f.Fields[0] != [2]string{"Status", "doing"} || f.Fields[2] != [2]string{"PR", "-"} || f.Body != "" {
		t.Fatalf("header %q %q %q", f.Title, f.Fields, f.Body)
	}
	if f, err = c.PlanFile(context.Background(), "smithy", "v2", "spec.md"); err != nil || !strings.Contains(f.Text, "Read-only.") {
		t.Fatalf("spec %+v %v", f, err)
	}
}

func TestPlanFileMarksEmptySections(t *testing.T) {
	f := planFile("01-x.md", "# 01 · X\nStatus: todo\n\n## Acceptance\n\n- [ ]\n\n## Files\n\n- create:  · modify:\n")
	for _, s := range []string{f.Body, f.Text} {
		if strings.Count(s, "> (empty)") != 2 || strings.Contains(s, "- [ ]") {
			t.Fatalf("empty sections not marked: %q", s)
		}
	}
}

func TestPlanRefusesPathsOutsideThePlansFolder(t *testing.T) {
	_, u, _ := sessionTest(t, nil)
	home := plansHome(t)
	os.WriteFile(filepath.Join(filepath.Dir(home), "secret.md"), []byte("secret"), 0o644)
	c := &Client{Base: u, Token: testToken}
	for _, bad := range [][3]string{{"smithy", "v2", "notes.txt"}, {"smithy", ".hidden", "01-x.md"}, {"smithy", "nope", "spec.md"}} {
		if _, err := c.PlanFile(context.Background(), bad[0], bad[1], bad[2]); err == nil {
			t.Errorf("%v: read", bad)
		}
	}
	for _, bad := range [][2]string{{"smithy", "nope"}, {"smithy", ".hidden"}} {
		if _, err := c.Plan(context.Background(), bad[0], bad[1]); err == nil {
			t.Errorf("%v: read", bad)
		}
	}
	for _, p := range []string{"/v1/plans/smithy/v2/..%2F..%2F..%2Fsecret.md", "/v1/plans/smithy/%2E%2E/secret.md", "/v1/plans/%2E%2E/smithy/v2",
		"/v1/plans/smithy/v2/%2E%2E%5Csecret.md", "/v1/plans/smithy/%2E%2E"} {
		res := do(t, "GET", u+p, "", auth)
		res.Body.Close()
		if res.StatusCode != 404 {
			t.Errorf("%s: %d", p, res.StatusCode)
		}
	}
}

func TestWhyIsTheFirstParagraphOfTheSpec(t *testing.T) {
	long := strings.Repeat("más ", 400)
	for spec, want := range map[string]string{
		"# Night mode\nStatus: agreed\n\n## Problem\nPlayers asked for a **warmer** look\nat night, see [the thread](https://x.y/z).\n\nMore.\n\n## Solution\nPaint it.\n": "Players asked for a warmer look at night, see the thread.",
		"# Modo noche\n\n## Por qué\n\nDe noche `snake_case` cansa.\n":                      "De noche snake_case cansa.",
		"Just a thought, 2 * 3 * 4.\n":                                                      "Just a thought, 2 * 3 * 4.",
		"# T\n\n## Problem\n<who hurts, how>\n\n## Solution\nThe answer is not a reason.\n": "",
		"# T\n\n## Acceptance criteria\n- [ ] it works\n\nLater text.\n":                    "",
		"# T\n\n| a | b |\n|---|---|\n":                                                     "",
		"# T\nStatus: draft\n":                                                              "",
		"":                                                                                  "",
		"# T\n\n" + long:                                                                    strings.TrimSpace(string([]rune(long)[:whyMax-1])) + "…",
	} {
		if got := whyOf(spec); got != want {
			t.Errorf("%q:\n got %q\nwant %q", spec, got, want)
		}
	}
}

func TestPlanKnowsItsProjectAndTheSessionItCameFrom(t *testing.T) {
	sv, u, _ := sessionTest(t, nil)
	home := plansHome(t)
	repo := filepath.Join(t.TempDir(), "smithy")
	mkRepo(t, repo)
	if code, m := post(t, u+"/v1/projects", `{"dir":"`+repo+`"}`); code != 200 {
		t.Fatalf("add project: %d %v", code, m)
	}
	v2 := filepath.Join(home, "smithy", "v2")
	if err := tasks.NoteSession(v2, "s-1"); err != nil {
		t.Fatal(err)
	}
	if err := tasks.NoteSession(v2, "s-2"); err != nil { // came back to it later
		t.Fatal(err)
	}
	c := &Client{Base: u, Token: testToken}
	get := func() PlanInfo {
		p, err := c.Plan(context.Background(), "smithy", "v2")
		if err != nil {
			t.Fatal(err)
		}
		return p.Info
	}
	if p := get(); p.Session != "" || filepath.Base(p.Project) != "smithy" || p.Why != "Read-only." {
		t.Errorf("a session the daemon does not have: %+v", p)
	}
	sv.mu.Lock()
	sv.sessions["s-1"] = &live{s: Session{ID: "s-1"}}
	sv.mu.Unlock()
	if p := get(); p.Session != "s-1" {
		t.Errorf("session %q, want the one it was made in", p.Session)
	}
	l, err := c.Plans(context.Background())
	if err != nil || l.Plans[0].Session != "s-1" || l.Plans[0].Project == "" || l.Plans[1].Project != "" || l.Plans[1].Session != "" {
		t.Errorf("list %+v %v", l, err)
	}
}

func TestPlansWithNoFolderIsEmpty(t *testing.T) {
	_, u, _ := sessionTest(t, nil)
	t.Setenv("SMELT_PLANS", filepath.Join(t.TempDir(), "none"))
	l, err := (&Client{Base: u, Token: testToken}).Plans(context.Background())
	if err != nil || l.Plans == nil || len(l.Plans) != 0 {
		t.Fatalf("%+v %v", l, err)
	}
}

func TestPlansDemoServesTheDemoWorld(t *testing.T) {
	sv, u, _ := sessionTest(t, nil)
	t.Setenv("SMELT_PLANS", filepath.Join(t.TempDir(), "none"))
	sv.StatsDemo = true
	c := &Client{Base: u, Token: testToken}
	l, err := c.Plans(context.Background())
	if err != nil || len(l.Plans) < 2 {
		t.Fatalf("%+v %v", l, err)
	}
	p, err := c.Plan(context.Background(), l.Plans[0].Repo, l.Plans[0].Name)
	if err != nil || p.Spec == "" || p.Info.Title == "" || len(p.Tasks) == 0 || p.Tasks[0].PRURL == "" {
		t.Fatalf("%+v %v", p, err)
	}
	f, err := c.PlanFile(context.Background(), p.Info.Repo, p.Info.Name, filepath.Base(p.Tasks[0].File))
	if err != nil || !strings.HasPrefix(f.Text, "# 01") {
		t.Fatalf("%+v %v", f, err)
	}
	blocked := 0
	for _, x := range l.Plans {
		if x.Counts["blocked"] > 0 {
			t.Fatalf("blocked is not a status: %+v", x)
		}
		blocked += x.Blocked
	}
	if blocked == 0 {
		t.Fatal("no blocked task in the demo")
	}
}

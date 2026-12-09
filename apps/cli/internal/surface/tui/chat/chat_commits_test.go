package chat

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/charmbracelet/x/ansi"
)

type fakeCommits struct {
	fakePR
	queries []api.CommitQuery
	details []string
	total   int
	pr      int
	session bool
	ids     []string
}

func (f *fakeCommits) Commits(_ context.Context, id string, q api.CommitQuery) (api.CommitLog, error) {
	f.ids = append(f.ids, id)
	f.queries = append(f.queries, q)
	out := api.CommitLog{Ref: q.Ref, Skip: q.Skip}
	for i := q.Skip; i < min(q.Skip+q.Limit, f.total); i++ {
		r := api.CommitRow{SHA: fmt.Sprintf("%040d", i), Short: fmt.Sprintf("c%06d", i), Subject: fmt.Sprintf("subject %d", i),
			Author: "Ada", Date: time.Now().Add(-time.Duration(i+2) * time.Hour).Format(time.RFC3339), Graph: "*"}
		if i == 0 {
			r.Refs, r.Graph = []string{"HEAD -> feat", "tag: v1"}, "*  "
		}
		if i == 1 {
			r.Graph = "| *"
		}
		out.Commits = append(out.Commits, r)
	}
	out.More = q.Skip+q.Limit < f.total
	return out, nil
}

func (f *fakeCommits) CommitRefs(context.Context, string) (api.CommitRefs, error) {
	return api.CommitRefs{Head: "feat", Local: []string{"feat", "main"}, Remote: []string{"origin/main"}, Tags: []string{"v1", "v2"}}, nil
}

func (f *fakeCommits) Commit(_ context.Context, _, sha string) (api.CommitDetail, error) {
	f.details = append(f.details, sha)
	return api.CommitDetail{SHA: sha, Short: "c000000", Subject: "subject 0", Body: "the long body\nof the commit", Author: "Ada",
		Date: "2026-12-01T10:00:00Z", Refs: []string{"tag: v1"}, Files: []api.PRFile{{Path: "a.go", Status: "M", Added: 2, Removed: 2}},
		PR: f.pr, SessionPR: f.session}, nil
}

func commitsView(t *testing.T, total int) (chatView, *fakeCommits) {
	t.Helper()
	m := layoutView(150)
	f := &fakeCommits{total: total}
	m.cfg = f
	return cpress(typeIn(m, "/commits"), ckey("enter")), f
}

func TestCommitsListShowsGraphRefsAuthorAndAge(t *testing.T) {
	t.Parallel()
	m, f := commitsView(t, 3)
	out := screen(m)
	for _, want := range []string{"Commits", "feat", "c000000", "subject 0", "HEAD -> feat", "tag: v1", "| *", "Ada", "2h ago", "read-only",
		"enter open", "b ref", "f path", "/ text"} {
		if !strings.Contains(out, want) {
			t.Fatalf("/commits lacks %q:\n%s", want, out)
		}
	}
	if len(f.queries) != 1 || f.queries[0].Skip != 0 || f.queries[0].Limit <= 0 {
		t.Fatalf("first page: %+v", f.queries)
	}
	for _, l := range m.commitsBox(make([]string, 40), 150, 40) {
		if ansi.StringWidth(l) > 150 {
			t.Fatalf("row overflows: %q", ansi.Strip(l))
		}
	}
}

func TestCommitsPagesLazily(t *testing.T) {
	t.Parallel()
	m, f := commitsView(t, 1000)
	if len(m.commits.log) != commitsPage {
		t.Fatalf("one page: %d", len(m.commits.log))
	}
	m = cpress(m, ckey("G"))
	if len(f.queries) != 2 || f.queries[1].Skip != commitsPage || len(m.commits.log) != 2*commitsPage {
		t.Fatalf("the end asks the next page: %+v %d", f.queries, len(m.commits.log))
	}
}

func TestCommitsRefPickerAndFilters(t *testing.T) {
	t.Parallel()
	m, f := commitsView(t, 3)
	m = cpress(m, ckey("b"))
	if out := screen(m); !strings.Contains(out, "origin/main") || !strings.Contains(out, "v2") {
		t.Fatalf("the picker lists branches and tags:\n%s", out)
	}
	m = cpress(typeIn(m, "v2"), ckey("enter"))
	if q := f.queries[len(f.queries)-1]; q.Ref != "v2" || q.Skip != 0 {
		t.Fatalf("picked ref: %+v", q)
	}
	m = cpress(typeIn(cpress(m, ckey("f")), "web/src"), ckey("enter"))
	m = cpress(typeIn(cpress(m, ckey("/")), "fix"), ckey("enter"))
	if q := f.queries[len(f.queries)-1]; q.Ref != "v2" || q.Path != "web/src" || q.Text != "fix" {
		t.Fatalf("filters: %+v", q)
	}
	if out := screen(m); !strings.Contains(out, "web/src") || !strings.Contains(out, "\"fix\"") {
		t.Fatalf("filters show:\n%s", out)
	}
	cpress(m, ckey("x"))
	if q := f.queries[len(f.queries)-1]; q.Ref != "" || q.Path != "" || q.Text != "" {
		t.Fatalf("x clears: %+v", q)
	}
}

// A commit opens in the /pr diff view: its message, files and diff with the same keys, and esc
// comes back to the list.
func TestCommitOpensInTheSharedDiffView(t *testing.T) {
	t.Parallel()
	m, f := commitsView(t, 3)
	m = cpress(m, ckey("enter"))
	if m.overlay != overlayPR || m.prv == nil || m.prv.fixed == nil {
		t.Fatalf("enter opens the commit: %v", m.overlay)
	}
	if len(f.details) != 1 || f.diffs[len(f.diffs)-1] != strings.Repeat("0", 40) {
		t.Fatalf("detail and diff of the commit: %v %v", f.details, f.diffs)
	}
	out := screen(m)
	for _, want := range []string{"Commit", "c000000", "the long body", "of the commit", "Ada", "a.go", "+func A() { B() }", "{ } file", "s split"} {
		if !strings.Contains(out, want) {
			t.Fatalf("commit view lacks %q:\n%s", want, out)
		}
	}
	m = cpress(m, ckey("}"))
	if r := m.prv.rows(m); r[m.prv.cur].kind != prFileRow {
		t.Fatalf("} goes to the file: %+v", r[m.prv.cur])
	}
	m = cpress(m, ckey("esc"))
	if m.overlay != overlayCommits {
		t.Fatalf("esc goes back to the list: %v", m.overlay)
	}
	m = cpress(typeIn(cpress(m, ckey("esc")), "/pr"), ckey("enter"))
	if m.prv.fixed != nil || m.prv.view == nil || m.prv.view.Branch != "feat/x" {
		t.Fatalf("/pr afterwards is the branch again: %+v", m.prv)
	}
}

func TestCommitJumpsToItsPR(t *testing.T) {
	t.Parallel()
	m, f := commitsView(t, 3)
	f.pr, f.session = 4, true
	m = cpress(m, ckey("p"))
	if m.overlay != overlayPR || m.prv.fixed != nil || m.prv.back != overlayCommits {
		t.Fatalf("p opens the session's PR: %v", m.overlay)
	}
	m = cpress(m, ckey("esc"))
	if m.overlay != overlayCommits {
		t.Fatalf("esc comes back: %v", m.overlay)
	}
	f.pr, f.session = 0, false
	m = cpress(m, ckey("p"))
	if m.overlay != overlayCommits || !strings.Contains(screen(m), "no PR") {
		t.Fatalf("no PR says so:\n%s", screen(m))
	}
}

func TestCommitsMouseClickAndWheel(t *testing.T) {
	t.Parallel()
	m, _ := commitsView(t, 300)
	y := rowOf(t, m, "subject 2")
	x := strings.Index(strings.Split(screen(m), "\n")[y], "subject 2")
	m = cpress(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	if m.commits.sel != 2 {
		t.Fatalf("click selects the row: %d", m.commits.sel)
	}
	m = cpress(m, tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	if m.commits.sel != 5 {
		t.Fatalf("wheel moves: %d", m.commits.sel)
	}
	y = rowOf(t, m, "subject 5")
	m = cpress(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	if m.overlay != overlayPR || m.prv.fixed == nil {
		t.Fatalf("a click on the selected row opens it: %v", m.overlay)
	}
}

func TestCommitsWithoutSessionReadTheChatsFolder(t *testing.T) {
	t.Parallel()
	m := layoutView(150)
	m.current, m.dir = "", "/w/skills"
	f := &fakeCommits{total: 3}
	m.cfg = f
	m = cpress(typeIn(m, "/commits"), ckey("enter"))
	if m.overlay != overlayCommits || len(f.ids) == 0 || f.ids[0] != api.Folder("/w/skills") {
		t.Fatalf("/commits with no session reads the chat folder: %v", f.ids)
	}
}

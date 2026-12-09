package chat

import (
	"context"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/charmbracelet/x/ansi"
)

type fakePR struct {
	fakeFiles
	diffs   []string // the commit each PRDiff call asked for
	refresh []bool
	github  string
	search  []string
}

const prDiffA = "diff --git a/a.go b/a.go\nindex 1..2 100644\n--- a/a.go\n+++ b/a.go\n@@ -1,3 +1,3 @@\n package a\n \n-func A() {}\n+func A() { B() }\n@@ -10,2 +10,2 @@\n x\n-y\n+z\n"
const prDiffB = "diff --git a/b.txt b/b.txt\n--- a/b.txt\n+++ b/b.txt\n@@ -1 +1 @@\n-one\n+two\n"

func (f *fakePR) PR(_ context.Context, _, commit string, refresh bool) (api.PRView, error) {
	f.refresh = append(f.refresh, refresh)
	files := []api.PRFile{{Path: "a.go", Status: "M", Added: 2, Removed: 2}, {Path: "b.txt", Status: "M", Added: 1, Removed: 1}}
	if commit == "c1c1c1c1" {
		files = files[1:]
	}
	return api.PRView{Branch: "feat/x", Head: "bbbbbbb", Base: "origin/main", BaseSHA: "aaaaaaa", Ahead: 2, Behind: 1, GitHub: f.github,
		PR: &api.PRInfo{Number: 4, Title: "Feat x", URL: "https://github.com/o/r/pull/4", State: "OPEN", Base: "main", Head: "feat/x",
			Checks: []api.PRCheck{{Name: "go", State: "fail", URL: "https://ci/go"}, {Name: "web", State: "pass"}},
			Threads: []api.PRThread{
				{Path: "a.go", Line: 3, Side: "RIGHT", Comments: []api.PRComment{{Author: "rev", Body: "why call B here?"}}},
				{Path: "b.txt", Line: 1, Side: "LEFT", Resolved: true, Comments: []api.PRComment{{Author: "rev2", Body: "settled long ago"}}},
			}},
		Commits: []api.PRCommit{{SHA: "c2c2c2c2", Short: "c2c2c2c", Subject: "second"}, {SHA: "c1c1c1c1", Short: "c1c1c1c", Subject: "first"}},
		Files:   files,
	}, nil
}

func (f *fakePR) PRDiff(_ context.Context, _, _, _, commit string, offset, limit int) (api.PRDiffPage, error) {
	f.diffs = append(f.diffs, commit)
	all := []api.PRFileDiff{{Path: "a.go", Diff: prDiffA}, {Path: "b.txt", Diff: prDiffB}}
	if commit == "c1c1c1c1" {
		all = all[1:]
	}
	return api.PRDiffPage{Offset: offset, Total: len(all), Files: all[offset:min(offset+limit, len(all))]}, nil
}

func (f *fakePR) SearchFiles(_ context.Context, _, q string) (api.FileSearch, error) {
	f.search = append(f.search, q)
	return api.FileSearch{Hits: []api.FileHit{{Path: "main.go", Line: 42, Text: "the needle"}}, Hidden: 1}, nil
}

func prView(t *testing.T) (chatView, *fakePR) {
	t.Helper()
	m := layoutView(150)
	f := &fakePR{}
	m.cfg = f
	return cpress(typeIn(m, "/pr"), ckey("enter")), f
}

func TestPRViewerShowsBranchPRFilesChecksAndThreads(t *testing.T) {
	t.Parallel()
	m, _ := prView(t)
	out := screen(m)
	for _, want := range []string{"feat/x", "origin/main", "↑2", "↓1", "#4", "Feat x", "open", "a.go", "b.txt", "go", "web",
		"+func A() { B() }", "rev", "why call B here?", "resolved", "read-only", "{ } file", "[ ] hunk", "s split", "/ n search"} {
		if !strings.Contains(out, want) {
			t.Fatalf("/pr lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "settled long ago") {
		t.Fatalf("a resolved thread starts collapsed:\n%s", out)
	}
	if rowOf(t, m, "why call B here?") <= rowOf(t, m, "+func A() { B() }") {
		t.Fatalf("the thread sits under its line:\n%s", out)
	}
	m = cpress(m, ckey("t"))
	if out := screen(m); !strings.Contains(out, "settled long ago") {
		t.Fatalf("t opens resolved threads:\n%s", out)
	}
	for _, l := range m.prBox(make([]string, 40), 150, 40) {
		if ansi.StringWidth(l) > 150 {
			t.Fatalf("row overflows: %q", ansi.Strip(l))
		}
	}
}

func TestPRViewerKeys(t *testing.T) {
	t.Parallel()
	m, f := prView(t)
	m = cpress(m, ckey("}"))
	if r := m.prv.rows(m); !strings.Contains(r[m.prv.cur].text, "b.txt") {
		t.Fatalf("} goes to the next file: %q", r[m.prv.cur].text)
	}
	m = cpress(m, ckey("{"))
	if m.prv.cur != 0 {
		t.Fatalf("{ goes back: %d", m.prv.cur)
	}
	m = cpress(cpress(m, ckey("]")), ckey("]"))
	if r := m.prv.rows(m); !strings.HasPrefix(r[m.prv.cur].text, "@@ -10") {
		t.Fatalf("] goes to the next hunk: %q", r[m.prv.cur].text)
	}
	m = cpress(m, ckey("g"))
	m = cpress(typeIn(cpress(m, ckey("/")), "+two"), ckey("enter"))
	if r := m.prv.rows(m); r[m.prv.cur].text != "+two" {
		t.Fatalf("/ finds the line: %q", r[m.prv.cur].text)
	}
	m = cpress(m, ckey("s"))
	if out := screen(m); !strings.Contains(out, "-one") || !strings.Contains(out, "│ +two") {
		t.Fatalf("split pairs the lines:\n%s", out)
	}
	m = cpress(m, ckey("c"))
	m = cpress(cpress(cpress(m, ckey("down")), ckey("down")), ckey("enter"))
	if f.diffs[len(f.diffs)-1] != "c1c1c1c1" {
		t.Fatalf("picking a commit filters the diff: %v", f.diffs)
	}
	if out := screen(m); !strings.Contains(out, "c1c1c1c first") || strings.Contains(out, "+func A() { B() }") {
		t.Fatalf("one commit's diff:\n%s", out)
	}
	m = cpress(cpress(m, ckey("c")), ckey("enter"))
	if f.diffs[len(f.diffs)-1] != "" {
		t.Fatalf("all commits again: %v", f.diffs)
	}
	m = cpress(m, ckey("r"))
	if !f.refresh[len(f.refresh)-1] {
		t.Fatalf("r asks GitHub again: %v", f.refresh)
	}
}

func TestPRViewerOpensTheLineInTheExplorer(t *testing.T) {
	t.Parallel()
	m, _ := prView(t)
	m = cpress(typeIn(cpress(m, ckey("/")), "B()"), ckey("enter"))
	m = cpress(m, ckey("o"))
	if m.overlay != overlayFiles || m.explorer == nil || len(m.explorer.tabs) != 1 {
		t.Fatalf("o opens the explorer: overlay %v", m.overlay)
	}
	if tb := m.explorer.tabs[0]; tb.path != "a.go" || tb.top != 2 {
		t.Fatalf("at the file's new line 3: %+v", tb)
	}
	m = cpress(m, ckey("esc"))
	if m.overlay != overlayPR {
		t.Fatalf("esc goes back to the PR: %v", m.overlay)
	}
}

func TestPRViewerSaysWhyGitHubIsMissing(t *testing.T) {
	t.Parallel()
	m := layoutView(150)
	m.cfg = &fakePR{github: "GitHub: needs the GitHub CLI or GH_TOKEN (or GITHUB_TOKEN)"}
	m = cpress(typeIn(m, "/pr"), ckey("enter"))
	if out := screen(m); !strings.Contains(out, "GH_TOKEN") {
		t.Fatalf("no GitHub notice:\n%s", out)
	}
}

func TestFilesSearchAcrossTheFolderOpensTheLine(t *testing.T) {
	t.Parallel()
	m := layoutView(150)
	f := &fakePR{}
	m.cfg = f
	m = cpress(typeIn(m, "/files"), ckey("enter"))
	m = cpress(typeIn(cpress(m, ckey("ctrl+f")), "needle"), ckey("enter"))
	if out := screen(m); !strings.Contains(out, "main.go:42") || !strings.Contains(out, "the needle") || !strings.Contains(out, "1 sensitive file hidden") {
		t.Fatalf("search results:\n%s", out)
	}
	m = cpress(m, ckey("enter"))
	if len(m.explorer.tabs) != 1 || m.explorer.tabs[0].path != "main.go" || m.explorer.tabs[0].top != 41 {
		t.Fatalf("enter opens the hit's line: %+v", m.explorer.tabs)
	}
}

func TestFilesOpensAPathLineMention(t *testing.T) {
	t.Parallel()
	m := layoutView(150)
	m.cfg = &fakePR{}
	m = cpress(typeIn(m, "/files main.go:120"), ckey("enter"))
	if m.overlay != overlayFiles || len(m.explorer.tabs) != 1 || m.explorer.tabs[0].path != "main.go" || m.explorer.tabs[0].top != 119 {
		t.Fatalf("/files path:line opens the line: %+v", m.explorer)
	}
	if got := mentions("see internal/x.go:12 and `web/a.ts:3`, not v1.2:3 or http://h:80"); len(got) != 2 || got[0].path != "internal/x.go" || got[0].line != 12 || got[1].path != "web/a.ts" {
		t.Fatalf("mentions: %+v", got)
	}
}

func TestFocusedMessageOpensItsPathLine(t *testing.T) {
	t.Parallel()
	m := layoutView(150)
	m.cfg = &fakePR{}
	m.msgs = append(m.msgs, &chatMsg{who: "claude", kind: "assistant", text: "the bug is in main.go:77, see there"})
	m.setFocus(len(m.msgs) - 1)
	if out := screen(m); !strings.Contains(out, "o open main.go:77") {
		t.Fatalf("footer names the mention:\n%s", out)
	}
	m = cpress(m, ckey("o"))
	if m.overlay != overlayFiles || m.explorer.tabs[0].path != "main.go" || m.explorer.tabs[0].top != 76 {
		t.Fatalf("o opens the mention: %v %+v", m.overlay, m.explorer)
	}
}

func TestOpenPRByURLAndPolling(t *testing.T) {
	t.Parallel()
	m := layoutView(150)
	f := &fakePR{}
	m.cfg = f
	m.sessions[0].changes = &api.SessionChanges{PR: &api.ChangePR{URL: "https://github.com/o/r/pull/4"}}
	n, cmd := m.openPRByURL("https://github.com/o/r/pull/4", overlayPlans)
	m = run(n.(chatView), cmd)
	if m.overlay != overlayPR || m.prv == nil || m.prv.view == nil {
		t.Fatalf("a PR link opens its session's /pr: %v", m.overlay)
	}
	calls := len(f.refresh)
	m.sessionEvent("session_changes", "s1", []byte(`{"session":"s1","branch":"feat/x"}`))
	m = cpress(m, ckey("j"))
	if len(f.refresh) != calls+1 {
		t.Fatalf("the session's changes read the view again: %d -> %d", calls, len(f.refresh))
	}
	if m = cpress(m, ckey("esc")); m.overlay != overlayPlans {
		t.Fatalf("esc goes back to /plans: %v", m.overlay)
	}
	var opened []string
	m.opener = func(u string) error { opened = append(opened, u); return nil }
	n, cmd = m.openPRByURL("https://github.com/o/r/pull/99", overlayPlans)
	if cmd != nil {
		cmd()
	}
	if len(opened) != 1 || n.(chatView).overlay == overlayPR {
		t.Fatalf("a PR no session works on opens in the browser: %v", opened)
	}
}

func TestPRSearchReadsFilesNotLoadedYet(t *testing.T) {
	t.Parallel()
	m, _ := prView(t)
	delete(m.prv.diffs, 1)
	m.prv.asked = map[int]bool{}
	m.prv.rv++
	m = cpress(typeIn(cpress(m, ckey("/")), "+two"), ckey("enter"))
	if r := m.prv.rows(m); r[m.prv.cur].text != "+two" {
		t.Fatalf("the search reads the rest and finds it: %q (%s)", r[m.prv.cur].text, m.prv.note)
	}
}

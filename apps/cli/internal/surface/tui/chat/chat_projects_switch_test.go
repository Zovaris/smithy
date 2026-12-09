package chat

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

func (f *fakeProjects) RemoveProject(_ context.Context, dir string) (api.ProjectList, error) {
	f.removed = append(f.removed, dir)
	var ks []api.Known
	for _, k := range f.list.Known {
		if k.Dir != dir {
			ks = append(ks, k)
		}
	}
	f.list.Known = ks
	return f.list, nil
}

func knownTest() (*fakeProjects, chatView) {
	f, m := projectsTest()
	now := time.Now()
	f.list.Known = []api.Known{
		{Dir: "/w/codes", Name: "codes", Sessions: 3, Last: now.Add(-time.Hour), Repos: []string{"/w/codes/a"}},
		{Dir: "/w/codes/a", Name: "a", Sessions: 2, Git: true, Parent: "/w/codes", Last: now.Add(-time.Hour)},
		{Dir: "/w/beta", Name: "beta", Saved: true, Git: true},
	}
	m.projDir = "/w/here"
	return f, m
}

func TestProjectsListsNestsAndSwitches(t *testing.T) {
	t.Parallel()
	_, m := knownTest()
	m.sessions = []chatSession{{id: "s-1", dir: "/w/codes/a", title: "in a"}, {id: "s-2", dir: "/w/here", title: "here one"}}
	m = cmdIn(m, "/projects")
	if m.overlay != overlayProject || m.proj.mode != projManage {
		t.Fatalf("/projects opens the projects modal: %v %+v", m.overlay, m.proj)
	}
	out := screen(m)
	for _, s := range []string{"codes", "└ a", "beta", "3 sessions", "1h ago", "add a project", "pinned"} {
		if !strings.Contains(out, s) {
			t.Errorf("modal lacks %q:\n%s", s, out)
		}
	}
	rows := m.projRows()
	if rows[1].dir != "/w/codes/a" {
		t.Fatalf("a repo sits under its parent: %+v", rows)
	}
	m = cpress(m, ckey("down"))
	m = cpress(m, ckey("enter"))
	if m.overlay != overlayNone || m.dir != "/w/codes/a" || m.projDir != "/w/codes/a" {
		t.Fatalf("enter switches the project: dir %q project %q", m.dir, m.projDir)
	}
	if !strings.Contains(screen(m), "In a") {
		t.Errorf("home now lists the new project's sessions:\n%s", screen(m))
	}
}

func TestProjectsRemoveKeepsFiles(t *testing.T) {
	t.Parallel()
	f, m := knownTest()
	m = cmdIn(m, "/projects")
	m = cpress(m, ckey("down"))
	m = cpress(m, ckey("down"))
	m = cpress(m, ckey("x"))
	if len(f.removed) != 1 || f.removed[0] != "/w/beta" {
		t.Fatalf("x removes the selected project from the list: %v", f.removed)
	}
	if strings.Contains(screen(m), "beta") {
		t.Errorf("removed project still listed:\n%s", screen(m))
	}
}

func TestOpeningASessionElsewhereSwitchesTheProject(t *testing.T) {
	t.Parallel()
	_, m := knownTest()
	m.sessions = []chatSession{{id: "s-9", dir: "/w/other/sub", title: "far"}}
	m.open("s-9")
	if m.projDir != "/w/other/sub" || m.dir != "/w/other/sub" {
		t.Errorf("project follows the opened session: dir %q project %q", m.dir, m.projDir)
	}
}

func TestPRInAParentFolderAsksWhichRepo(t *testing.T) {
	t.Parallel()
	_, m := knownTest()
	top, _ := filepath.EvalSymlinks(t.TempDir())
	for _, r := range []string{"one", "two"} {
		os.MkdirAll(filepath.Join(top, r, ".git"), 0o755)
	}
	m.dir, m.root, m.projDir = top, top, top
	m = cmdIn(m, "/commits")
	if m.overlay != overlayProject || m.proj.mode != projRepo {
		t.Fatalf("/commits in a parent folder asks which repo: %v %+v", m.overlay, m.proj)
	}
	out := screen(m)
	if !strings.Contains(out, "one") || !strings.Contains(out, "two") || !strings.Contains(out, "Which repo") {
		t.Fatalf("repo picker:\n%s", out)
	}
	m = cpress(m, ckey("down"))
	m = cpress(m, ckey("enter"))
	if m.overlay == overlayProject || m.gitRoot() != api.Folder(filepath.Join(top, "two")) {
		t.Fatalf("enter opens /commits on the picked repo: %v %q", m.overlay, m.gitRoot())
	}
	if m.viewRoot() != api.Folder(top) {
		t.Errorf("/files still shows the whole folder: %q", m.viewRoot())
	}
}

func TestHomeInAFolderWithNoSessionsListsOtherProjects(t *testing.T) {
	t.Parallel()
	_, m := knownTest()
	m.sessions = []chatSession{{id: "s-1", dir: "/w/codes/a", title: "far away"}}
	out := screen(m)
	if !strings.Contains(out, "No sessions here yet") || !strings.Contains(out, "Far away") {
		t.Errorf("home in an empty folder:\n%s", out)
	}
}

func cmdIn(m chatView, line string) chatView {
	n, c := m.command(line)
	return run(n.(chatView), c)
}

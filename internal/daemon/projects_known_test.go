package daemon

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func mkRepo(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestProjectRootIsTheGitRoot(t *testing.T) {
	top, _ := filepath.EvalSymlinks(t.TempDir())
	repo := filepath.Join(top, "repo")
	mkRepo(t, repo)
	deep := filepath.Join(repo, "a", "b")
	os.MkdirAll(deep, 0o755)
	if got := ProjectRoot(deep); got != repo {
		t.Errorf("inside a repo: %q, want %q", got, repo)
	}
	if got := ProjectRoot(top); got != top {
		t.Errorf("no repo: %q, want the folder", got)
	}
}

func TestKnownProjectsNestReposUnderAParentFolder(t *testing.T) {
	top, _ := filepath.EvalSymlinks(t.TempDir())
	codes := filepath.Join(top, "Codes")
	a, b := filepath.Join(codes, "a"), filepath.Join(codes, "b")
	mkRepo(t, a)
	mkRepo(t, b)
	os.MkdirAll(filepath.Join(codes, "notes"), 0o755)
	plain := filepath.Join(top, "plain")
	os.MkdirAll(plain, 0o755)
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	ss := []Session{
		{Dir: filepath.Join(a, "sub"), Active: t0.Add(2 * time.Hour)},
		{Dir: a, Active: t0},
		{Dir: codes, Active: t0.Add(time.Hour)},
		{Dir: b, Active: t0.Add(5 * time.Hour), Archived: true},
	}
	saved := ProjectList{Projects: []Project{{Dir: plain, Name: "plain"}}}
	ks := knownProjects(saved, []string{codes}, ss)
	by := map[string]Known{}
	var order []string
	for _, k := range ks {
		by[k.Dir] = k
		order = append(order, k.Dir)
	}
	if len(ks) != 3 {
		t.Fatalf("want codes, a and plain: %+v", ks)
	}
	if p := by[codes]; p.Git || !slices.Equal(p.Repos, []string{a, b}) || p.Sessions != 3 || p.Parent != "" {
		t.Errorf("parent: %+v", p)
	}
	if r := by[a]; !r.Git || r.Parent != codes || r.Sessions != 2 || !r.Last.Equal(t0.Add(2*time.Hour)) || r.Name != "a" {
		t.Errorf("repo: %+v", r)
	}
	if p := by[plain]; !p.Saved || p.Sessions != 0 || len(p.Repos) != 0 {
		t.Errorf("saved plain folder: %+v", p)
	}
	if order[0] != codes || order[2] != plain {
		t.Errorf("order, last active first and idle last: %v", order)
	}
	saved.Hidden = []string{codes}
	for _, k := range knownProjects(saved, []string{codes}, ss) {
		if k.Dir == codes || k.Parent != "" {
			t.Errorf("a hidden folder is not listed nor a parent: %+v", k)
		}
	}
}

func TestRemovingAProjectHidesItUntilAddedAgain(t *testing.T) {
	_, u, _ := sessionTest(t, okRun)
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	res := do(t, "POST", u+"/v1/folders", `{"dir":"`+dir+`"}`, auth)
	res.Body.Close()
	if l := projects(t, u); len(l.Known) != 1 || l.Known[0].Dir != dir {
		t.Fatalf("a registered folder is known: %+v", l.Known)
	}
	hdr := map[string]string{"Authorization": auth["Authorization"], "Content-Type": "application/json"}
	do(t, "DELETE", u+"/v1/projects", `{"dir":"`+dir+`"}`, hdr).Body.Close()
	if l := projects(t, u); len(l.Known) != 0 {
		t.Fatalf("removed: %+v", l.Known)
	}
	if c := getJSONAt(t, folderURL(u, dir), nil); c != 403 {
		t.Errorf("a removed folder is no longer readable without a session: %d", c)
	}
	post(t, u+"/v1/projects", `{"dir":"`+dir+`"}`)
	if l := projects(t, u); len(l.Known) != 1 || !l.Known[0].Saved {
		t.Fatalf("added again: %+v", l.Known)
	}
}

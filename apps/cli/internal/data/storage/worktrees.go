package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx"
	"github.com/Zovaris/smithy/apps/cli/internal/work/names"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

var (
	// ErrDirty refuses a worktree with uncommitted or untracked files unless forced.
	ErrDirty = errors.New("the worktree has uncommitted changes")
	// ErrBusy refuses a worktree a working session or the daemon itself runs in.
	ErrBusy = errors.New("a working session or the daemon runs in this worktree")
	// ErrLocked refuses a locked worktree (git worktree lock).
	ErrLocked = errors.New("the worktree is locked")
	// ErrNotListed refuses a path git does not list as a linked worktree of the repo.
	ErrNotListed = errors.New("not a linked worktree of this repo")
)

// agentDirs are the folders agents keep their own worktrees in (.claude/worktrees, …).
var agentDirs = map[string]bool{".claude": true, ".codex": true, ".cursor": true, ".opencode": true, ".gemini": true, ".agents": true, ".paseo": true, ".conductor": true}

// Lister lists and removes a repo's linked worktrees. Only a path git itself lists for the repo
// (never its main checkout) can be removed, and only when it is not locked, not in use and,
// without Force, clean.
type Lister struct {
	// Run runs git; nil is ghx.Exec.
	Run ghx.Runner
	// PRs maps each branch of repo to its newest PR; nil asks gh. An error falls back to git alone.
	PRs func(repo string) (map[string]api.StoragePR, error)
	// Busy reports a worktree a working session runs in.
	Busy func(path string) bool
	// Here is the daemon's own folder: the worktree holding it is never removed.
	Here string
	// Template is where smithy puts branch's worktree for repo; nil is names.Worktree (git.worktree).
	Template func(repo, branch string) string
}

type entry struct {
	path, branch string
	locked       bool
}

func (l Lister) git(dir string, args ...string) (string, error) {
	r := l.Run
	if r == nil {
		r = ghx.Exec{}
	}
	return ghx.Git(r, dir, args...)
}

// Top is the main checkout of the repo dir is in, resolved.
func (l Lister) Top(dir string) (string, error) {
	c, err := l.git(dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil || filepath.Base(c) != ".git" {
		return "", fmt.Errorf("storage: %s is not a git checkout", dir)
	}
	return real(filepath.Dir(c)), nil
}

// entries are repo's linked worktrees as git lists them, resolved; the main checkout, bare and
// prunable (folder gone) ones are left out.
func (l Lister) entries(repo string) (string, []entry, error) {
	top, err := l.Top(repo)
	if err != nil {
		return "", nil, err
	}
	out, err := l.git(top, "worktree", "list", "--porcelain")
	if err != nil {
		return top, nil, err
	}
	var es []entry
	for i, block := range strings.Split(out, "\n\n") {
		var e entry
		skip := i == 0
		for _, ln := range strings.Split(block, "\n") {
			switch {
			case strings.HasPrefix(ln, "worktree "):
				e.path = real(strings.TrimPrefix(ln, "worktree "))
			case strings.HasPrefix(ln, "branch "):
				e.branch = strings.TrimPrefix(strings.TrimPrefix(ln, "branch "), "refs/heads/")
			case ln == "locked" || strings.HasPrefix(ln, "locked "):
				e.locked = true
			case ln == "bare" || ln == "prunable" || strings.HasPrefix(ln, "prunable "):
				skip = true
			}
		}
		if !skip && e.path != "" && e.path != top {
			es = append(es, e)
		}
	}
	return top, es, nil
}

// GitHubPRs is each branch's newest PR in repo, from gh.
func GitHubPRs(r ghx.Runner) func(repo string) (map[string]api.StoragePR, error) {
	return func(repo string) (map[string]api.StoragePR, error) {
		if r == nil {
			r = ghx.Exec{}
		}
		b, err := r.Output(repo, "gh", "pr", "list", "--state", "all", "--limit", "200", "--json", "number,state,url,headRefName,headRefOid")
		if err != nil {
			return nil, err
		}
		var raw []struct {
			api.StoragePR
			Ref string `json:"headRefName"`
			Oid string `json:"headRefOid"`
		}
		if err := json.Unmarshal(b, &raw); err != nil {
			return nil, err
		}
		m := map[string]api.StoragePR{}
		for _, p := range raw {
			if p.Number > m[p.Ref].Number {
				p.Head = p.Oid
				m[p.Ref] = p.StoragePR
			}
		}
		return m, nil
	}
}

func (l Lister) kind(top string, e entry) string {
	for _, s := range strings.Split(filepath.ToSlash(e.path), "/") {
		if agentDirs[s] {
			return "agent"
		}
	}
	tmpl := l.Template
	if tmpl == nil {
		tmpl = func(repo, branch string) string { p, _ := names.Worktree(branch, repo); return p }
	}
	if e.branch != "" {
		if p := tmpl(top, e.branch); p != "" && (real(p) == e.path || real(filepath.Dir(p)) == filepath.Dir(e.path)) {
			return "smithy"
		}
	}
	return "other"
}

func (l Lister) base(top string) string {
	if b, err := l.git(top, "symbolic-ref", "-q", "--short", "refs/remotes/origin/HEAD"); err == nil && b != "" {
		return b
	}
	for _, b := range []string{"origin/main", "origin/master", "main", "master"} {
		if _, err := l.git(top, "rev-parse", "-q", "--verify", b); err == nil {
			return b
		}
	}
	return ""
}

// mergedByGit is the check without a PR: every commit of the branch is already in base (a merge
// or rebase), or it has none left beyond base after it moved (a fast-forward merge).
func (l Lister) mergedByGit(e entry, base string) bool {
	if base == "" {
		return false
	}
	ahead, err := l.git(e.path, "rev-list", "--count", base+"..HEAD")
	if err != nil {
		return false
	}
	if n, _ := strconv.Atoi(ahead); n > 0 {
		cherry, err := l.git(e.path, "cherry", base, "HEAD")
		return err == nil && cherry != "" && !strings.Contains("\n"+cherry, "\n+")
	}
	if e.branch == "" {
		return false
	}
	log, err := l.git(e.path, "reflog", "show", "--format=%H", "refs/heads/"+e.branch)
	return err == nil && len(strings.Fields(log)) > 1
}

// dirty reports uncommitted or untracked files; strict counts ignored ones too (an .env, a local
// database), for deletes nobody confirmed one by one.
func (l Lister) dirty(path string, strict ...bool) bool {
	args := []string{"status", "--porcelain"}
	if len(strict) > 0 && strict[0] {
		args = append(args, "--ignored")
	}
	st, err := l.git(path, args...)
	return err != nil || st != ""
}

// atHead reports whether the worktree's HEAD is oid ("" when the PR names none): a merged PR of
// another fork, or of an older branch with the same name, does not make this checkout merged.
func (l Lister) atHead(path, oid string) bool {
	if oid == "" {
		return true
	}
	h, err := l.git(path, "rev-parse", "HEAD")
	return err == nil && h == oid
}

func (l Lister) busy(path string) bool {
	return (l.Busy != nil && l.Busy(path)) || (l.Here != "" && inside(l.Here, path))
}

// List is repo's linked worktrees with their size, branch, PR and state.
func (l Lister) List(repo string) api.StorageRepo {
	r := api.StorageRepo{Repo: repo, Name: filepath.Base(repo), Worktrees: []api.StorageWorktree{}}
	top, es, err := l.entries(repo)
	if top != "" {
		r.Repo, r.Name = top, filepath.Base(top)
	}
	if err != nil {
		r.Error = text.FirstLine(err.Error())
		return r
	}
	prs := l.PRs
	if prs == nil {
		prs = GitHubPRs(l.Run)
	}
	known := map[string]api.StoragePR{}
	if len(es) > 0 {
		if m, err := prs(top); err == nil {
			known = m
		}
	}
	base := ""
	for _, e := range es {
		w := api.StorageWorktree{Path: e.path, Branch: e.branch, Kind: l.kind(top, e), Bytes: DiskUsage(e.path),
			Dirty: l.dirty(e.path), Locked: e.locked, Busy: l.Busy != nil && l.Busy(e.path), Here: l.Here != "" && inside(l.Here, e.path)}
		if p, ok := known[e.branch]; ok && e.branch != "" {
			w.PR = &p
			w.Merged = p.State == "MERGED" && l.atHead(e.path, p.Head)
			if p.State == "MERGED" && !w.Merged {
				if base == "" {
					base = l.base(top)
				}
				w.Merged = l.mergedByGit(e, base)
			}
		} else {
			if base == "" {
				base = l.base(top)
			}
			w.Merged = l.mergedByGit(e, base)
		}
		r.Worktrees = append(r.Worktrees, w)
	}
	return r
}

// Remove removes the linked worktree of repo at path and returns the space it freed. path must
// be one git lists for repo (symlinks resolved), not locked and not in use; a dirty one only with
// force. The branch stays.
func (l Lister) Remove(repo, path string, force bool) (int64, error) {
	if strings.TrimSpace(path) == "" {
		return 0, ErrNotListed
	}
	top, es, err := l.entries(repo)
	if err != nil {
		return 0, err
	}
	want := real(path)
	for _, e := range es {
		if e.path == want {
			return l.remove(top, e, force)
		}
	}
	return 0, ErrNotListed
}

func (l Lister) remove(top string, e entry, force bool) (int64, error) {
	switch {
	case e.locked:
		return 0, ErrLocked
	case l.busy(e.path):
		return 0, ErrBusy
	case !force && l.dirty(e.path):
		return 0, ErrDirty
	}
	if err := linkedBack(top, e.path); err != nil {
		return 0, err
	}
	n := DiskUsage(e.path)
	args := []string{"worktree", "remove"}
	if force {
		args = append(args, "--force")
	}
	if _, err := l.git(top, append(args, "--", e.path)...); err != nil {
		return 0, fmt.Errorf("git worktree remove: %s", text.FirstLine(err.Error()))
	}
	_, _ = l.git(top, "worktree", "prune")
	return n, nil
}

// holdsTop reports whether path is the main checkout or above it (a folder git could list for a
// forged entry, never a worktree to remove).
func holdsTop(path, top string) bool { return inside(top, path) }

// linkedBack checks path is a real linked worktree of top before anything is deleted: a plain
// folder (not a link) that holds no smithy home, no user home and not the main checkout, whose
// .git file points into top's .git/worktrees. An entry planted in .git/worktrees that names
// another folder fails here even when git would act on it.
func linkedBack(top, path string) error {
	fi, err := os.Lstat(path)
	if err != nil || !fi.IsDir() {
		return ErrNotListed
	}
	for _, guard := range []string{top, layout.Home(), layout.UserHome()} {
		if guard != "" && holdsTop(path, guard) {
			return ErrNotListed
		}
	}
	b, err := os.ReadFile(filepath.Join(path, ".git")) // #nosec G304 -- a worktree path git listed for top
	if err != nil {
		return ErrNotListed
	}
	gd, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir:")
	if !ok {
		return ErrNotListed
	}
	gd = strings.TrimSpace(gd)
	if !filepath.IsAbs(gd) {
		gd = filepath.Join(path, gd)
	}
	meta := real(gd)
	if filepath.Dir(meta) != real(filepath.Join(top, ".git", "worktrees")) {
		return ErrNotListed
	}
	back, err := os.ReadFile(filepath.Join(meta, "gitdir")) // #nosec G304 -- inside top's own .git/worktrees
	if err != nil || real(filepath.Dir(strings.TrimSpace(string(back)))) != path {
		return ErrNotListed
	}
	return nil
}

// RemoveMerged removes every merged worktree of repo that is clean, unlocked and not in use. With
// strict (the unattended sweep) ignored files count as changes too. Kept names the merged ones it
// left and why.
func (l Lister) RemoveMerged(repo string, strict bool) api.StorageFreed {
	f := api.StorageFreed{Action: "merged"}
	r := l.List(repo)
	if r.Error != "" {
		f.Kept = append(f.Kept, r.Name+": "+r.Error)
		return f
	}
	for _, w := range r.Worktrees {
		if !w.Merged {
			continue
		}
		why := ""
		switch {
		case w.Dirty:
			why = "uncommitted changes"
		case strict && l.dirty(w.Path, true):
			why = "ignored files"
		case w.Locked:
			why = "locked"
		case w.Busy || w.Here:
			why = "in use"
		}
		if why == "" {
			n, err := l.Remove(r.Repo, w.Path, false)
			if err == nil {
				f.Freed += n
				f.Removed++
				continue
			}
			why = err.Error()
		}
		f.Kept = append(f.Kept, filepath.Base(w.Path)+": "+why)
	}
	return f
}

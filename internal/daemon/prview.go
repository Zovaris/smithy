package daemon

import (
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Zovaris/smithy/internal/ghx"
	"github.com/Zovaris/smithy/internal/gitx"
	"github.com/Zovaris/smithy/internal/proof"
)

// The PR viewer reads a session's branch against its base with git and its PR with gh (or the
// token API): read-only like the explorer, every route a GET, git running only rev-parse,
// rev-list, log, diff and merge-base.

const (
	prCommitsMax = 500
	prFilesMax   = 3000
	prPage       = 20
	prPageMax    = 100
)

var shaRe = regexp.MustCompile(`^[0-9a-f]{7,64}$`)

func (sv *Server) prRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/sessions/{id}/pr", sv.prView)
	mux.HandleFunc("GET /v1/sessions/{id}/pr/diff", sv.prDiff)
}

type prCache struct {
	at  time.Time
	pr  *PRInfo
	err string
}

// review is the branch's PR from GitHub, cached like the sidebar's PRs: asked again after
// GHEvery, or on refresh once GHGap has passed.
// reviewWait is how long /pr waits on GitHub before it answers without the PR.
const reviewWait = 8 * time.Second

func (c *Changes) review(dir, branch, known string, refresh bool) (*PRInfo, string) {
	fn := c.Review
	if fn == nil {
		fn = ghReview
	}
	key := dir + "\x00" + branch
	c.mu.Lock()
	prev, seen := c.reviews[key]
	age := c.now().Sub(prev.at)
	if seen && (age < c.GHGap || !refresh && age < c.GHEvery) || c.asking[key] {
		c.mu.Unlock()
		if !seen {
			return nil, "GitHub is slow to answer; the PR shows once it does"
		}
		return prev.pr, prev.err
	}
	if c.asking == nil {
		c.asking = map[string]bool{}
	}
	c.asking[key] = true
	c.mu.Unlock()
	done := make(chan prCache, 1)
	go func() {
		pr, err := fn(dir, branch, known)
		next := prCache{at: c.now(), pr: pr}
		if err != nil {
			next.err = "GitHub: " + err.Error()
		}
		c.mu.Lock()
		if c.reviews == nil {
			c.reviews = map[string]prCache{}
		}
		c.reviews[key] = next
		delete(c.asking, key)
		c.mu.Unlock()
		done <- next
	}()
	wait := c.ReviewWait
	if wait <= 0 {
		wait = reviewWait
	}
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case next := <-done:
		return next.pr, next.err
	case <-t.C:
		return prev.pr, "GitHub is slow to answer; the PR shows once it does"
	}
}

// ghReview reads branch's newest PR in the folder's origin repo (known is its URL when the
// sidebar already has it): state, checks and every review thread.
func ghReview(dir, branch, known string) (*PRInfo, error) {
	if err := ghx.Ready(); err != nil {
		return nil, err
	}
	u := known
	if u == "" {
		origin, _ := runIn(dir, "git", "remote", "get-url", "origin")
		repo := ghx.RemoteRepo(origin)
		if repo == "" {
			return nil, errNotGitHub
		}
		var err error
		if u, err = ghx.PRForBranch(repo, branch); err != nil || u == "" {
			return nil, err
		}
	}
	var v struct {
		Number         int
		Title          string
		URL            string
		State          string
		IsDraft        bool
		Mergeable      string
		ReviewDecision string
		BaseRefName    string
		HeadRefName    string
		MergeCommit    *struct{ Oid string }
		Rollup         []struct {
			Name, Context, Conclusion, State string
			DetailsURL                       string `json:"detailsUrl"`
			TargetURL                        string `json:"targetUrl"`
		} `json:"statusCheckRollup"`
	}
	if err := ghx.PRView(u, &v); err != nil {
		return nil, err
	}
	pr := &PRInfo{Number: v.Number, Title: v.Title, URL: v.URL, State: v.State, Draft: v.IsDraft, Review: v.ReviewDecision,
		Mergeable: v.Mergeable, Base: v.BaseRefName, Head: v.HeadRefName, Checks: []PRCheck{}, Threads: []PRThread{}}
	if v.MergeCommit != nil {
		pr.MergeCommit = v.MergeCommit.Oid
	}
	for _, r := range v.Rollup {
		c := PRCheck{Name: r.Name, URL: r.DetailsURL, State: checkState(r.Conclusion + r.State)}
		if c.Name == "" {
			c.Name, c.URL = r.Context, r.TargetURL
		}
		pr.Checks = append(pr.Checks, c)
	}
	th, err := ghx.PRThreads(gitx.PRRepo(v.URL), v.Number)
	if err != nil {
		return pr, nil
	}
	for _, t := range th {
		x := PRThread{Path: t.Path, Line: t.Line, Side: t.Side, Resolved: t.Resolved, Outdated: t.Outdated, Comments: []PRComment{}}
		for _, c := range t.Comments {
			x.Comments = append(x.Comments, PRComment{Author: c.Author, Body: c.Body, At: c.At, URL: c.URL})
		}
		pr.Threads = append(pr.Threads, x)
	}
	return pr, nil
}

var errNotGitHub = errors.New("origin is not a GitHub remote")

// reviewOnly caches the PR viewer's GitHub reads when the daemon tracks no changes (--demo).
var reviewOnly = NewChanges()

// checkState is a check's pass, fail, pending or skip from its conclusion (a check run) or
// state (a status context); a run still going has neither.
func checkState(outcome string) string {
	switch strings.ToUpper(outcome) {
	case "SUCCESS", "NEUTRAL":
		return "pass"
	case "SKIPPED", "STALE":
		return "skip"
	case "FAILURE", "ERROR", "CANCELLED", "TIMED_OUT", "ACTION_REQUIRED", "STARTUP_FAILURE":
		return "fail"
	}
	return "pending"
}

// prBase is the ref the branch is measured against (origin/<the PR's base>, else origin's
// default branch, else the upstream) and the commit its diff starts from: the merge-base, or
// for a merged PR the merge-base with the base as it was before the merge.
func prBase(dir string, pr *PRInfo) (ref, sha string) {
	ok := func(r string) bool {
		_, err := runIn(dir, "git", "rev-parse", "--verify", "-q", r+"^{commit}")
		return err == nil
	}
	if pr != nil && pr.Base != "" && !strings.HasPrefix(pr.Base, "-") && ok("refs/remotes/origin/"+pr.Base) {
		ref = "origin/" + pr.Base
	}
	if ref == "" {
		if r, err := runIn(dir, "git", "symbolic-ref", "--quiet", "--short", "refs/remotes/origin/HEAD"); err == nil {
			ref = strings.TrimSpace(r)
		}
	}
	if ref == "" {
		if r, err := runIn(dir, "git", "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}"); err == nil {
			ref = strings.TrimSpace(r)
		}
	}
	for _, b := range []string{"main", "master"} {
		if ref == "" && ok("refs/remotes/origin/"+b) {
			ref = "origin/" + b
		}
	}
	if pr != nil && pr.State == "MERGED" && shaRe.MatchString(pr.MergeCommit) && ok(pr.MergeCommit+"^1") {
		if mb, err := runIn(dir, "git", "merge-base", pr.MergeCommit+"^1", "HEAD"); err == nil {
			return ref, strings.TrimSpace(mb)
		}
	}
	if ref == "" {
		return "", gitx.EmptyTree
	}
	sha, _ = gitx.ResolveBase(dir, strings.TrimPrefix(ref, "origin/"))
	if !shaRe.MatchString(sha) {
		sha = gitx.EmptyTree
	}
	return ref, sha
}

// rangeOf is the two commits a diff compares: base and head, or one commit and its first parent.
func rangeOf(dir, base, head, commit string) (string, string) {
	if commit == "" {
		return base, head
	}
	if p, err := runIn(dir, "git", "rev-parse", "--verify", "-q", commit+"^1"); err == nil {
		return strings.TrimSpace(p), commit
	}
	return gitx.EmptyTree, commit
}

// changedFiles is the files a..b changes, renames found, in git's order.
func changedFiles(dir, a, b string) []PRFile {
	files := []PRFile{}
	st, _, err := gitOut(dir, "diff", "--name-status", "-z", "-M", "--no-ext-diff", a, b)
	if err != nil {
		return files
	}
	recs := strings.Split(st, "\x00")
	for i := 0; i+1 < len(recs) && len(files) < prFilesMax; i++ {
		s := recs[i]
		if s == "" {
			continue
		}
		f := PRFile{Status: s[:1], Path: recs[i+1]}
		i++
		if (f.Status == "R" || f.Status == "C") && i+1 < len(recs) {
			f.Old, f.Path = f.Path, recs[i+1]
			i++
		}
		files = append(files, f)
	}
	ns, _, _ := gitOut(dir, "diff", "--numstat", "-z", "-M", "--no-ext-diff", a, b)
	recs = strings.Split(ns, "\x00")
	k := 0
	for i := 0; i < len(recs) && k < len(files); i++ {
		parts := strings.SplitN(recs[i], "\t", 3)
		if len(parts) < 3 {
			continue
		}
		if parts[2] == "" {
			i += 2
		}
		f := &files[k]
		if parts[0] == "-" {
			f.Binary = true
		}
		f.Added, _ = strconv.Atoi(parts[0])
		f.Removed, _ = strconv.Atoi(parts[1])
		k++
	}
	return files
}

func (sv *Server) prView(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	dir, ok := sv.sessionDir(id)
	if !ok {
		sessionErr(w, errNoSession)
		return
	}
	commit := r.URL.Query().Get("commit")
	if commit != "" && !shaRe.MatchString(commit) {
		writeJSON(w, 400, map[string]string{"error": "not a commit"})
		return
	}
	out := PRView{Commits: []PRCommit{}, Files: []PRFile{}, Checked: time.Now().UTC()}
	head, err := runIn(dir, "git", "rev-parse", "--verify", "-q", "HEAD")
	if err != nil {
		out.Notice = "This folder is not a git repository with a commit, so there is no branch to show."
		writeJSON(w, 200, out)
		return
	}
	out.Head = strings.TrimSpace(head)
	b, _ := runIn(dir, "git", "branch", "--show-current")
	out.Branch = strings.TrimSpace(b)
	if out.Branch != "" {
		known := ""
		sv.mu.Lock()
		if l := sv.sessions[id]; l != nil && l.changes != nil && l.changes.PR != nil && l.changes.Branch == out.Branch {
			known = l.changes.PR.URL
		}
		sv.mu.Unlock()
		c := sv.Changes
		if c == nil {
			c = reviewOnly
		}
		out.PR, out.GitHub = c.review(dir, out.Branch, known, r.URL.Query().Get("refresh") == "1")
	} else {
		out.GitHub = "HEAD is detached, so there is no branch to find a PR for."
	}
	out.Base, out.BaseSHA = prBase(dir, out.PR)
	if out.BaseSHA == gitx.EmptyTree && out.Notice == "" {
		out.Notice = "No base branch found (no PR base, origin/HEAD, upstream, origin/main or origin/master), so every file of the branch shows as added."
	}
	if out.Base != "" {
		if n, err := runIn(dir, "git", "rev-list", "--left-right", "--count", out.Base+"...HEAD"); err == nil {
			if f := strings.Fields(n); len(f) == 2 {
				out.Behind, _ = strconv.Atoi(f[0])
				out.Ahead, _ = strconv.Atoi(f[1])
			}
		}
	}
	rng := out.BaseSHA + "..HEAD"
	if out.BaseSHA == gitx.EmptyTree {
		rng = "HEAD"
	}
	if lg, _, err := gitOut(dir, "log", "-z", "-n", strconv.Itoa(prCommitsMax), "--format=%H%x1f%h%x1f%s%x1f%an%x1f%cI", rng); err == nil {
		for rec := range strings.SplitSeq(lg, "\x00") {
			f := strings.Split(strings.TrimLeft(rec, "\n"), "\x1f")
			if len(f) == 5 {
				out.Commits = append(out.Commits, PRCommit{SHA: f[0], Short: f[1], Subject: f[2], Author: f[3], Date: f[4]})
			}
		}
	}
	a, z := rangeOf(dir, out.BaseSHA, out.Head, commit)
	out.Files = changedFiles(dir, a, z)
	writeJSON(w, 200, out)
}

func (sv *Server) prDiff(w http.ResponseWriter, r *http.Request) {
	dir, ok := sv.sessionDir(r.PathValue("id"))
	if !ok {
		sessionErr(w, errNoSession)
		return
	}
	q := r.URL.Query()
	base, head, commit := q.Get("base"), q.Get("head"), q.Get("commit")
	if !shaRe.MatchString(base) || !shaRe.MatchString(head) || commit != "" && !shaRe.MatchString(commit) {
		writeJSON(w, 400, map[string]string{"error": "base, head and commit are commit ids"})
		return
	}
	a, z := rangeOf(dir, base, head, commit)
	files := changedFiles(dir, a, z)
	offset := queryInt(r, "offset", 0, 0, len(files))
	limit := queryInt(r, "limit", prPage, 1, prPageMax)
	out := PRDiffPage{Offset: offset, Total: len(files), Files: []PRFileDiff{}}
	show := showSensitive()
	for _, f := range files[offset:min(offset+limit, len(files))] {
		d := PRFileDiff{Path: f.Path}
		if !show && sensitiveName(f.Path) {
			d.Hidden, d.Notice = true, hiddenNotice
			out.Files = append(out.Files, d)
			continue
		}
		paths := []string{":(literal)" + f.Path}
		if f.Old != "" {
			paths = append(paths, ":(literal)"+f.Old)
		}
		d.Diff, d.Truncated, _ = gitOut(dir, append([]string{"diff", "--no-color", "--no-ext-diff", "-M", a, z, "--"}, paths...)...)
		if !show && proof.Secret(d.Diff) != "" {
			d.Diff, d.Truncated, d.Hidden, d.Notice = "", false, true, hiddenNotice
		}
		out.Files = append(out.Files, d)
	}
	writeJSON(w, 200, out)
}

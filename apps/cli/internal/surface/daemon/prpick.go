package daemon

import (
	"context"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx"
	"github.com/Zovaris/smithy/apps/cli/internal/vcs/gitx"
)

// The /pr picker: the repo's open and recently merged PRs, and any one of them by number. A PR
// that is not the folder's branch is fetched read-only into refs/smithy/pr/<n> (its head) and
// refs/smithy/pr/<n>-base (its base branch); no branch, remote-tracking ref or worktree file of the
// user's changes.

const (
	pickOpen   = 30
	pickMerged = 10
	fetchWait  = 60 * time.Second
)

// prList is GET /v1/sessions/{id}/prs.
func (sv *Server) prList(w http.ResponseWriter, r *http.Request) {
	dir, derr := sv.sessionDir(r)
	if derr != nil {
		sessionErr(w, derr)
		return
	}
	fn := ghPRList
	if c := sv.Changes; c != nil && c.List != nil {
		fn = c.List
	}
	out := PRList{PRs: []PRSummary{}}
	prs, err := fn(dir)
	if err != nil {
		out.GitHub = "GitHub: " + err.Error()
	}
	if prs != nil {
		out.PRs = prs
	}
	writeJSON(w, 200, out)
}

// ghPRList reads the folder's origin repo's open PRs, then its recently merged ones.
func ghPRList(dir string) ([]PRSummary, error) {
	if err := ghx.Ready(); err != nil {
		return nil, err
	}
	origin, _ := runIn(dir, "git", "remote", "get-url", "origin")
	repo := ghx.RemoteRepo(strings.TrimSpace(origin))
	if repo == "" {
		return nil, errNotGitHub
	}
	var out []PRSummary
	for _, s := range []struct {
		state string
		n     int
	}{{"open", pickOpen}, {"merged", pickMerged}} {
		prs, err := ghx.PRs(repo, s.state, s.n)
		if err != nil {
			return out, err
		}
		for _, p := range prs {
			out = append(out, PRSummary{Number: p.Number, Title: p.Title, URL: p.URL, State: strings.ToUpper(p.State), Draft: p.Draft,
				Head: p.Head, Base: p.Base, Author: p.Author.Login, Updated: p.Updated})
		}
	}
	return out, nil
}

// prNumberOf is ?number=: 0 when absent, -1 when it is not a positive decimal.
func prNumberOf(r *http.Request) int {
	s := r.URL.Query().Get("number")
	if s == "" {
		return 0
	}
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 || strconv.Itoa(n) != s {
		return -1
	}
	return n
}

// fetchRefs fetches refspecs from origin without prompting for credentials and without tags.
func fetchRefs(dir string, specs ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), fetchWait)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"fetch", "--no-tags", "--quiet", "--no-write-fetch-head", "origin"}, specs...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	return cmd.Run()
}

// prViewNumber is /pr?number=n: PR n of the folder's repo, whatever branch the folder is on.
func (sv *Server) prViewNumber(w http.ResponseWriter, r *http.Request, dir string, n int, commit string) {
	out := PRView{Commits: []PRCommit{}, Files: []PRFile{}, Checked: time.Now().UTC()}
	if _, err := runIn(dir, "git", "rev-parse", "--verify", "-q", "HEAD"); err != nil {
		out.Notice = "This folder is not a git repository with a commit, so there is no PR to show."
		writeJSON(w, 200, out)
		return
	}
	c := sv.Changes
	if c == nil {
		c = reviewOnly
	}
	num := strconv.Itoa(n)
	out.PR, out.GitHub = c.review(dir, "#"+num, "", r.URL.Query().Get("refresh") == "1")
	ref := "refs/smithy/pr/" + num
	specs := []string{"+refs/pull/" + num + "/head:" + ref}
	base := ""
	if out.PR != nil && out.PR.Base != "" && !strings.HasPrefix(out.PR.Base, "-") && !strings.Contains(out.PR.Base, "..") {
		base = out.PR.Base
		specs = append(specs, "+refs/heads/"+base+":"+ref+"-base")
	}
	ferr := fetchRefs(dir, specs...)
	head, err := runIn(dir, "git", "rev-parse", "--verify", "-q", ref+"^{commit}")
	if err != nil {
		out.Notice = "Could not fetch PR #" + num + " from origin"
		if ferr != nil {
			out.Notice += " (" + ferr.Error() + ")"
		}
		out.Notice += "."
		writeJSON(w, 200, out)
		return
	}
	out.Head = strings.TrimSpace(head)
	out.Branch = "#" + num
	if out.PR != nil && out.PR.Head != "" {
		out.Branch = out.PR.Head
	}
	baseRef := ""
	if base != "" {
		if _, err := runIn(dir, "git", "rev-parse", "--verify", "-q", ref+"-base^{commit}"); err == nil {
			baseRef, out.Base = ref+"-base", "origin/"+base
		}
	}
	if baseRef == "" {
		out.Base, _ = prBase(dir, nil)
		baseRef = out.Base
	}
	out.BaseSHA = gitx.EmptyTree
	if baseRef != "" {
		if mb, err := runIn(dir, "git", "merge-base", baseRef, out.Head); err == nil {
			out.BaseSHA = strings.TrimSpace(mb)
		}
	}
	if pr := out.PR; pr != nil && pr.State == "MERGED" && shaRe.MatchString(pr.MergeCommit) {
		if mb, err := runIn(dir, "git", "merge-base", pr.MergeCommit+"^1", out.Head); err == nil {
			out.BaseSHA = strings.TrimSpace(mb)
		}
	}
	if out.BaseSHA == gitx.EmptyTree {
		out.Notice = "No base branch found for PR #" + num + ", so every file shows as added."
	}
	fillRange(dir, &out, baseRef, commit)
	writeJSON(w, 200, out)
}

// fillRange adds what out.BaseSHA..out.Head holds: ahead and behind baseRef, the commits and the
// files (of commit alone when it is set).
func fillRange(dir string, out *PRView, baseRef, commit string) {
	if baseRef != "" {
		if n, err := runIn(dir, "git", "rev-list", "--left-right", "--count", baseRef+"..."+out.Head); err == nil {
			if f := strings.Fields(n); len(f) == 2 {
				out.Behind, _ = strconv.Atoi(f[0])
				out.Ahead, _ = strconv.Atoi(f[1])
			}
		}
	}
	rng := out.BaseSHA + ".." + out.Head
	if out.BaseSHA == gitx.EmptyTree {
		rng = out.Head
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
}

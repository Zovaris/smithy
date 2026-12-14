package daemon

import (
	"context"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx"
	"github.com/Zovaris/smithy/apps/cli/internal/vcs/gitx"
)

// /commits reads the session repo's history and never writes it: every route is a GET, git runs
// only log, show, diff, for-each-ref, rev-parse and remote get-url, refs are resolved to a commit id before they
// reach log, paths follow the explorer's rules (inside the session folder, literal pathspecs) and
// every run stops with the request or after gitTimeout. A commit's diff is /pr/diff?commit=.

const (
	commitPage    = 100
	commitPageMax = 500
	refsMax       = 2000
)

func (sv *Server) commitRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/sessions/{id}/commits", sv.commitLog)
	mux.HandleFunc("GET /v1/sessions/{id}/commits/refs", sv.commitRefs)
	mux.HandleFunc("GET /v1/sessions/{id}/commit", sv.commitDetail)
}

// commitOf resolves ref to a commit id in dir; refs that look like options never reach git.
func commitOf(ctx context.Context, dir, ref string) (string, bool) {
	if ref == "" || strings.HasPrefix(ref, "-") || strings.ContainsAny(ref, "\x00\n\r ") || len(ref) > 256 {
		return "", false
	}
	out, _, err := gitOutCtx(ctx, dir, "rev-parse", "--verify", "-q", "--end-of-options", ref+"^{commit}")
	sha := strings.TrimSpace(out)
	return sha, err == nil && shaRe.MatchString(sha)
}

func splitRefs(d string) []string {
	out := []string{}
	for r := range strings.SplitSeq(d, ", ") {
		if r = strings.TrimSpace(r); r != "" {
			out = append(out, r)
		}
	}
	return out
}

func (sv *Server) commitLog(w http.ResponseWriter, r *http.Request) {
	dir, derr := sv.sessionDir(r)
	if derr != nil {
		sessionErr(w, derr)
		return
	}
	q := r.URL.Query()
	ref := q.Get("ref")
	out := CommitLog{Ref: ref, Commits: []CommitRow{}, Skip: queryInt(r, "skip", 0, 0, 1<<30)}
	if ref == "" {
		ref = "HEAD"
	}
	var pathspec []string
	if p := q.Get("path"); p != "" {
		rel, err := localPath(p)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		if rel != "." {
			pathspec = []string{":(literal)" + filepath.ToSlash(rel)}
		}
	}
	text := q.Get("q")
	if strings.ContainsAny(text, "\x00\n\r") {
		writeJSON(w, 400, map[string]string{"error": "bad text filter"})
		return
	}
	ctx := r.Context()
	sha, ok := commitOf(ctx, dir, ref)
	if !ok {
		if ref == "HEAD" {
			out.Notice = "This folder is not a git repository with a commit, so there is no history to show."
			writeJSON(w, 200, out)
			return
		}
		writeJSON(w, 404, map[string]string{"error": "no such branch, tag or commit"})
		return
	}
	limit := queryInt(r, "limit", commitPage, 1, commitPageMax)
	args := []string{"log", "--graph", "--no-color", "-n", strconv.Itoa(limit + 1), "--skip", strconv.Itoa(out.Skip),
		"--format=%x1e%H%x1f%h%x1f%P%x1f%s%x1f%an%x1f%cI%x1f%D%x1f%G?"}
	if text != "" {
		args = append(args, "--regexp-ignore-case", "--fixed-strings", "--grep="+text)
	}
	args = append(append(args, sha, "--"), pathspec...)
	lg, _, err := gitOutCtx(ctx, dir, args...)
	if err != nil && ctx.Err() != nil {
		return
	}
	for line := range strings.SplitSeq(lg, "\n") {
		graph, rec, ok := strings.Cut(line, "\x1e")
		if !ok {
			continue
		}
		f := strings.Split(rec, "\x1f")
		if len(f) != 8 {
			continue
		}
		if len(out.Commits) == limit {
			out.More = true
			break
		}
		out.Commits = append(out.Commits, CommitRow{SHA: f[0], Short: f[1], Parents: strings.Fields(f[2]), Subject: f[3],
			Author: f[4], Date: f[5], Refs: splitRefs(f[6]), Graph: strings.TrimRight(graph, " "), Sig: gitx.SigCommit{Code: f[7]}.State()})
	}
	writeJSON(w, 200, out)
}

func (sv *Server) commitRefs(w http.ResponseWriter, r *http.Request) {
	dir, derr := sv.sessionDir(r)
	if derr != nil {
		sessionErr(w, derr)
		return
	}
	ctx := r.Context()
	out := CommitRefs{Local: []string{}, Remote: []string{}, Tags: []string{}}
	if h, _, err := gitOutCtx(ctx, dir, "rev-parse", "--abbrev-ref", "HEAD"); err == nil && strings.TrimSpace(h) != "HEAD" {
		out.Head = strings.TrimSpace(h)
	}
	lst, _, _ := gitOutCtx(ctx, dir, "for-each-ref", "--sort=-committerdate", "--format=%(refname)", "refs/heads", "refs/remotes", "refs/tags")
	for ref := range strings.SplitSeq(lst, "\n") {
		switch {
		case strings.HasPrefix(ref, "refs/heads/") && len(out.Local) < refsMax:
			out.Local = append(out.Local, strings.TrimPrefix(ref, "refs/heads/"))
		case strings.HasPrefix(ref, "refs/remotes/") && !strings.HasSuffix(ref, "/HEAD") && len(out.Remote) < refsMax:
			out.Remote = append(out.Remote, strings.TrimPrefix(ref, "refs/remotes/"))
		case strings.HasPrefix(ref, "refs/tags/") && len(out.Tags) < refsMax:
			out.Tags = append(out.Tags, strings.TrimPrefix(ref, "refs/tags/"))
		}
	}
	writeJSON(w, 200, out)
}

var (
	mergePRRe  = regexp.MustCompile(`^Merge pull request #(\d+) `)
	squashPRRe = regexp.MustCompile(`\(#(\d+)\)\s*$`)
	pullRe     = regexp.MustCompile(`/pull/\d+$`)
)

// prNumber is the pull request a commit subject names: a GitHub merge, or a squash's "(#N)".
func prNumber(subject string) int {
	for _, re := range []*regexp.Regexp{mergePRRe, squashPRRe} {
		if m := re.FindStringSubmatch(subject); m != nil {
			n, _ := strconv.Atoi(m[1])
			return n
		}
	}
	return 0
}

func (sv *Server) commitDetail(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	dir, derr := sv.sessionDir(r)
	if derr != nil {
		sessionErr(w, derr)
		return
	}
	ctx := r.Context()
	sha := r.URL.Query().Get("sha")
	if !shaRe.MatchString(sha) {
		writeJSON(w, 400, map[string]string{"error": "not a commit id"})
		return
	}
	full, ok := commitOf(ctx, dir, sha)
	if !ok {
		writeJSON(w, 404, map[string]string{"error": "no such commit"})
		return
	}
	s, _, err := gitOutCtx(ctx, dir, "show", "-s", "--no-color", "--format=%H%x1f%h%x1f%P%x1f%an%x1f%ae%x1f%aI%x1f%D%x1f%s%x1f%b", full)
	f := strings.SplitN(s, "\x1f", 9)
	if err != nil || len(f) != 9 {
		writeJSON(w, 404, map[string]string{"error": "no such commit"})
		return
	}
	out := CommitDetail{SHA: f[0], Short: f[1], Parents: strings.Fields(f[2]), Author: f[3], Email: f[4], Date: f[5],
		Refs: splitRefs(f[6]), Subject: f[7], Body: strings.TrimSpace(f[8])}
	from := gitx.EmptyTree
	if len(out.Parents) > 0 {
		from = out.Parents[0]
	}
	out.Files = changedFiles(dir, from, out.SHA)
	out.PR = prNumber(out.Subject)
	if out.PR > 0 {
		if origin, _, err := gitOutCtx(ctx, dir, "remote", "get-url", "origin"); err == nil {
			if repo := ghx.RemoteRepo(strings.TrimSpace(origin)); repo != "" {
				out.PRURL = "https://github.com/" + repo + "/pull/" + strconv.Itoa(out.PR)
			}
		}
	}
	sv.mu.Lock()
	var pr *ChangePR
	branch := ""
	if l := sv.sessions[id]; l != nil && l.changes != nil && l.changes.PR != nil {
		p := *l.changes.PR
		pr, branch = &p, l.changes.Branch
	}
	sv.mu.Unlock()
	if pr == nil {
		writeJSON(w, 200, out)
		return
	}
	if out.PRURL == "" && out.PR > 0 && pullRe.MatchString(pr.URL) {
		out.PRURL = pullRe.ReplaceAllString(pr.URL, "/pull/"+strconv.Itoa(out.PR))
	}
	out.SessionPR = out.PR == pr.Number
	if !out.SessionPR && out.PR == 0 {
		if base, ok := commitOf(ctx, dir, sv.prBaseRef(dir, branch, pr.URL)); ok {
			lg, _, _ := gitOutCtx(ctx, dir, "log", "--format=%H", "-n", strconv.Itoa(prCommitsMax), base+"..HEAD")
			out.SessionPR = slices.Contains(strings.Fields(lg), out.SHA)
		}
	}
	if out.SessionPR {
		out.PR, out.PRURL = pr.Number, pr.URL
	}
	writeJSON(w, 200, out)
}

// prBaseRef is the remote ref of the session PR's base branch, from GitHub's PR data (cached like
// /pr's), else origin/HEAD.
func (sv *Server) prBaseRef(dir, branch, known string) string {
	c := sv.Changes
	if c == nil {
		c = reviewOnly
	}
	if branch != "" {
		if info, _ := c.review(dir, branch, known, false); info != nil && info.Base != "" && !strings.HasPrefix(info.Base, "-") {
			return "refs/remotes/origin/" + info.Base
		}
	}
	return "refs/remotes/origin/HEAD"
}

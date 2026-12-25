package daemon

import (
	"context"
	"encoding/json"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx"
)

// KindSessionChanges carries a session's SessionChanges whenever they change.
const KindSessionChanges = "session_changes"

// mineMax is how many of your other open PRs a session's changes keep.
const mineMax = 20

// Changes keeps each session's git and PR state current for the sidebar. Git is read when a
// session is kicked and on each tick while it is working; gh at most every GHEvery per folder and branch, or after a turn once GHGap has passed.
type Changes struct {
	Git func(dir string) (branch string, added, removed, files int, ok bool)
	PRs func(dir, branch string) (pr *ChangePR, mine []ChangePR, err error)
	// Review reads the branch's PR (any state) for the PR viewer; known is its URL when PRs
	// found it. It shares GHEvery and GHGap.
	Review func(dir, branch, known string) (*PRInfo, error)
	// List reads the folder's repo's open and recently merged PRs for the /pr picker.
	List    func(dir string) ([]PRSummary, error)
	GHEvery time.Duration
	GHGap   time.Duration
	// ReviewWait is how long the PR viewer waits on Review before it shows the branch without
	// the PR (0: reviewWait); the read goes on and the next look shows it.
	ReviewWait time.Duration
	Now        func() time.Time

	run     sync.Mutex
	mu      sync.Mutex
	gh      map[string]ghPRs
	reviews map[string]prCache
	asking  map[string]bool
	pending map[string]bool
	wake    chan struct{}
}

type ghPRs struct {
	at   time.Time
	ok   bool
	pr   *ChangePR
	mine []ChangePR
}

// NewChanges reads git and gh in the session's folder.
func NewChanges() *Changes {
	return &Changes{Git: gitChanges, PRs: ghChanges, Review: ghReview, GHEvery: 2 * time.Minute, GHGap: 10 * time.Second}
}

func (c *Changes) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// prs is dir's PR state, from the cache unless it is stale (or force and GHGap has passed).
func (c *Changes) prs(dir, branch string, force bool) ghPRs {
	key := dir + "\x00" + branch
	c.mu.Lock()
	prev, seen := c.gh[key]
	c.mu.Unlock()
	age := c.now().Sub(prev.at)
	if seen && (age < c.GHGap || !force && age < c.GHEvery) {
		return prev
	}
	pr, mine, err := c.PRs(dir, branch)
	next := ghPRs{at: c.now(), ok: err == nil, pr: pr, mine: mine}
	c.mu.Lock()
	if c.gh == nil {
		c.gh = map[string]ghPRs{}
	}
	c.gh[key] = next
	c.mu.Unlock()
	return next
}

// Kick asks Run to refresh one session's changes soon (a tool ran, a turn started or ended);
// kicks for the same session coalesce and never block the caller.
func (c *Changes) Kick(id string) {
	c.mu.Lock()
	if c.pending == nil {
		c.pending = map[string]bool{}
	}
	c.pending[id] = true
	wake := c.wake
	c.mu.Unlock()
	if wake != nil {
		select {
		case wake <- struct{}{}:
		default:
		}
	}
}

// Run reads every live session's changes once, then refreshes a session when it is kicked, and
// each interval only for the sessions that are working (an idle or finished session's folder is not read again) until ctx ends.
func (c *Changes) Run(ctx context.Context, sv *Server, interval time.Duration) {
	wake := make(chan struct{}, 1)
	c.mu.Lock()
	c.wake = wake
	if len(c.pending) > 0 {
		wake <- struct{}{}
	}
	c.mu.Unlock()
	for _, s := range sv.Sessions() {
		if !s.Archived {
			readUntil(ctx, func() { sv.refreshChanges(s.ID, false) })
		}
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-wake:
			c.mu.Lock()
			ids := c.pending
			c.pending = nil
			c.mu.Unlock()
			for id := range ids {
				readUntil(ctx, func() { sv.refreshChanges(id, false) })
			}
		case <-t.C:
			for _, id := range sv.workingSessions() {
				readUntil(ctx, func() { sv.refreshChanges(id, false) })
			}
		}
	}
}

// workingSessions are the ids of the live sessions whose turn is running.
func (sv *Server) workingSessions() []string {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	var ids []string
	for id, l := range sv.sessions {
		if !l.s.Archived && (l.s.Status == StatusWorking || l.s.Status == StatusNeedsYou) {
			ids = append(ids, id)
		}
	}
	return ids
}

// kickChanges is Changes.Kick when changes are tracked.
func (sv *Server) kickChanges(id string) {
	if c := sv.Changes; c != nil {
		c.Kick(id)
	}
}

func sameChanges(a, b SessionChanges) bool {
	a.Checked, b.Checked = time.Time{}, time.Time{}
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// refreshChanges reads one session's changes and pushes them when they changed; force asks gh
// again (after a turn, which may have opened a PR).
func (sv *Server) refreshChanges(id string, force bool) {
	c := sv.Changes
	if c == nil {
		return
	}
	c.run.Lock()
	defer c.run.Unlock()
	sv.mu.Lock()
	l := sv.sessions[id]
	if l == nil {
		sv.mu.Unlock()
		return
	}
	dir := l.s.Dir
	sv.mu.Unlock()
	branch, added, removed, files, ok := c.Git(dir)
	if !ok {
		return
	}
	out := SessionChanges{Session: id, Branch: branch, Added: added, Removed: removed, Files: files, Checked: c.now().UTC()}
	if p := c.prs(dir, branch, force); p.ok {
		out.GH, out.PR, out.Mine = true, p.pr, p.mine
	}
	sv.mu.Lock()
	defer sv.mu.Unlock()
	if l.changes != nil && sameChanges(*l.changes, out) {
		return
	}
	if _, err := sv.appendLocked(KindSessionChanges, id, out); err != nil {
		sv.log("changes: " + err.Error())
		return
	}
	l.changes = &out
}

func runIn(dir string, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	b, err := cmd.Output()
	return string(b), err
}

// gitChanges is dir's branch and its uncommitted lines against HEAD; new untracked files count
// as changed files.
func gitChanges(dir string) (branch string, added, removed, files int, ok bool) {
	if _, err := runIn(dir, "git", "rev-parse", "--verify", "-q", "HEAD"); err != nil {
		return "", 0, 0, 0, false
	}
	b, _ := runIn(dir, "git", "branch", "--show-current")
	stat, err := runIn(dir, "git", "--no-pager", "diff", "HEAD", "--numstat")
	if err != nil {
		return "", 0, 0, 0, false
	}
	for _, l := range strings.Split(strings.TrimSpace(stat), "\n") {
		f := strings.Fields(l)
		if len(f) < 3 {
			continue
		}
		a, _ := strconv.Atoi(f[0])
		r, _ := strconv.Atoi(f[1])
		added, removed, files = added+a, removed+r, files+1
	}
	if u, err := runIn(dir, "git", "ls-files", "--others", "--exclude-standard"); err == nil {
		for _, l := range strings.Split(u, "\n") {
			if l != "" {
				files++
			}
		}
	}
	return strings.TrimSpace(b), added, removed, files, true
}

type ghListPR struct {
	Number      int    `json:"number"`
	Title       string `json:"title"`
	URL         string `json:"url"`
	HeadRefName string `json:"headRefName"`
	IsDraft     bool   `json:"isDraft"`
	Rollup      []struct {
		Status     string `json:"status"`
		Conclusion string `json:"conclusion"`
		State      string `json:"state"`
	} `json:"statusCheckRollup"`
}

const ghListFields = "number,title,url,headRefName,isDraft"

func (p ghListPR) change() ChangePR {
	out := ChangePR{Number: p.Number, Title: p.Title, URL: p.URL, Branch: p.HeadRefName, Draft: p.IsDraft}
	for _, r := range p.Rollup {
		s := strings.ToUpper(r.Conclusion + r.State)
		switch {
		case slices.Contains([]string{"FAILURE", "ERROR", "CANCELLED", "TIMED_OUT", "ACTION_REQUIRED", "STARTUP_FAILURE"}, s):
			out.Checks = "failing"
		case out.Checks != "failing" && (s == "" && r.Status != "COMPLETED" || s == "PENDING" || s == "EXPECTED"):
			out.Checks = "pending"
		case out.Checks == "":
			out.Checks = "ok"
		}
	}
	return out
}

// ghChanges is the open PR of branch and your other open PRs, from gh run in dir.
func ghChanges(dir, branch string) (*ChangePR, []ChangePR, error) {
	if _, err := exec.LookPath("gh"); err != nil {
		return nil, nil, err
	}
	list := func(args ...string) ([]ghListPR, error) {
		read := func(fields string) (string, error) {
			return runIn(dir, "gh", append([]string{"pr", "list", "--state", "open", "--json", fields}, args...)...)
		}
		out, err := read(ghListFields + ",statusCheckRollup")
		if ghx.Refused(err) { // the token may not read checks: the list goes without them
			out, err = read(ghListFields)
		}
		if err != nil {
			return nil, err
		}
		var prs []ghListPR
		return prs, json.Unmarshal([]byte(out), &prs)
	}
	all, err := list("--author", "@me", "--limit", strconv.Itoa(mineMax))
	if err != nil {
		return nil, nil, err
	}
	var pr *ChangePR
	var mine []ChangePR
	for _, p := range all {
		c := p.change()
		if branch != "" && p.HeadRefName == branch && pr == nil {
			pr = &c
			continue
		}
		mine = append(mine, c)
	}
	if pr == nil && branch != "" {
		if own, err := list("--head", branch, "--limit", "1"); err == nil && len(own) > 0 {
			c := own[0].change()
			pr = &c
		}
	}
	return pr, mine, nil
}

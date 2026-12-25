package api

import (
	"context"
	"net/url"
	"strconv"
	"time"
)

// PRCheck is one check of a PR's head: pass, fail, pending or skip, and where its log is.
type PRCheck struct {
	Name  string `json:"name"`
	State string `json:"state"`
	URL   string `json:"url,omitempty"`
}

// PRComment is one comment of a review thread.
type PRComment struct {
	Author string `json:"author"`
	Body   string `json:"body"`
	At     string `json:"at,omitempty"`
	URL    string `json:"url,omitempty"`
}

// PRThread is one review thread on a file line; Side LEFT is the old file's line, RIGHT the
// new one's. An outdated thread keeps the line it was written on.
type PRThread struct {
	Path     string      `json:"path"`
	Line     int         `json:"line"`
	Side     string      `json:"side"`
	Resolved bool        `json:"resolved,omitempty"`
	Outdated bool        `json:"outdated,omitempty"`
	Comments []PRComment `json:"comments"`
}

// PRInfo is what GitHub says about the branch's PR: state (OPEN, MERGED, CLOSED), checks and
// review threads.
type PRInfo struct {
	Number      int        `json:"number"`
	Title       string     `json:"title"`
	URL         string     `json:"url"`
	State       string     `json:"state"`
	Draft       bool       `json:"draft,omitempty"`
	Review      string     `json:"review,omitempty"`
	Mergeable   string     `json:"mergeable,omitempty"`
	Base        string     `json:"base"`
	Head        string     `json:"head"`
	MergeCommit string     `json:"merge_commit,omitempty"`
	Checks      []PRCheck  `json:"checks"`
	Unseen      string     `json:"unseen,omitempty"` // what the GitHub token could not read of the checks
	Threads     []PRThread `json:"threads"`
}

// PRCommit is one commit of the branch, newest first.
type PRCommit struct {
	SHA     string `json:"sha"`
	Short   string `json:"short"`
	Subject string `json:"subject"`
	Author  string `json:"author"`
	Date    string `json:"date"`
}

// PRFile is one changed file of the branch (or of one commit): its status (M, A, D, R, C, T),
// the path it had before a rename, and its line counts (Binary when git cannot count).
type PRFile struct {
	Path    string `json:"path"`
	Old     string `json:"old,omitempty"`
	Status  string `json:"status"`
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
	Binary  bool   `json:"binary,omitempty"`
}

// PRView is GET /v1/sessions/{id}/pr: the session folder's branch against its base (the PR's
// base, else origin's default branch), the commits and files it adds, and its PR on GitHub.
// GitHub says why GitHub could not be read (the git part is still there); Notice says why git
// could not be read.
type PRView struct {
	Branch  string     `json:"branch"`
	Head    string     `json:"head"`
	Base    string     `json:"base"`
	BaseSHA string     `json:"base_sha"`
	Ahead   int        `json:"ahead"`
	Behind  int        `json:"behind"`
	PR      *PRInfo    `json:"pr,omitempty"`
	GitHub  string     `json:"github,omitempty"`
	Notice  string     `json:"notice,omitempty"`
	Commits []PRCommit `json:"commits"`
	Files   []PRFile   `json:"files"`
	Checked time.Time  `json:"checked"`
}

// PRFileDiff is one file's unified diff in a PR diff page; a sensitive file's is hidden.
type PRFileDiff struct {
	Path      string `json:"path"`
	Diff      string `json:"diff"`
	Truncated bool   `json:"truncated,omitempty"`
	Hidden    bool   `json:"hidden,omitempty"`
	Notice    string `json:"notice,omitempty"`
}

// PRDiffPage is GET /v1/sessions/{id}/pr/diff?base=&head=&commit=&offset=&limit=: the diffs of
// files [offset, offset+limit) of base..head (or of one commit), in PRView's file order.
type PRDiffPage struct {
	Offset int          `json:"offset"`
	Total  int          `json:"total"`
	Files  []PRFileDiff `json:"files"`
}

// PR is GET /v1/sessions/{id}/pr: its files are commit's when set; refresh asks GitHub again when
// it was not asked just now.
func (c *Client) PR(ctx context.Context, session, commit string, refresh bool) (PRView, error) {
	return c.PROf(ctx, session, 0, commit, refresh)
}

// PRSummary is one PR of the folder's GitHub repo in the /pr picker.
type PRSummary struct {
	Number  int    `json:"number"`
	Title   string `json:"title"`
	URL     string `json:"url"`
	State   string `json:"state"`
	Draft   bool   `json:"draft,omitempty"`
	Head    string `json:"head"`
	Base    string `json:"base"`
	Author  string `json:"author,omitempty"`
	Updated string `json:"updated,omitempty"`
}

// PRList is GET /v1/sessions/{id}/prs: the repo's open PRs, then its recently merged ones;
// GitHub says why they could not be read.
type PRList struct {
	PRs    []PRSummary `json:"prs"`
	GitHub string      `json:"github,omitempty"`
}

// PRs is GET /v1/sessions/{id}/prs.
func (c *Client) PRs(ctx context.Context, session string) (PRList, error) {
	var out PRList
	err := c.call(ctx, "GET", filesPath(session, "prs", url.Values{}), nil, &out)
	return out, err
}

// PROf is PR for PR number of the repo (0: the folder's branch): its head and base are fetched
// read-only into refs/smithy/pr/<number>, never into a branch.
func (c *Client) PROf(ctx context.Context, session string, number int, commit string, refresh bool) (PRView, error) {
	q := url.Values{}
	if number > 0 {
		q.Set("number", strconv.Itoa(number))
	}
	if commit != "" {
		q.Set("commit", commit)
	}
	if refresh {
		q.Set("refresh", "1")
	}
	var out PRView
	err := c.call(ctx, "GET", filesPath(session, "pr", q), nil, &out)
	return out, err
}

// PRDiff is GET /v1/sessions/{id}/pr/diff: limit files' diffs from offset, of base..head or of
// commit when it is set.
func (c *Client) PRDiff(ctx context.Context, session, base, head, commit string, offset, limit int) (PRDiffPage, error) {
	q := url.Values{"base": {base}, "head": {head}, "offset": {strconv.Itoa(offset)}, "limit": {strconv.Itoa(limit)}}
	if commit != "" {
		q.Set("commit", commit)
	}
	var out PRDiffPage
	err := c.call(ctx, "GET", filesPath(session, "pr/diff", q), nil, &out)
	return out, err
}

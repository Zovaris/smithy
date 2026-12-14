package api

import (
	"context"
	"net/url"
	"strconv"
)

// CommitRow is one commit of the /commits log, newest first: Graph is git's ASCII graph in
// front of it, Refs the branches, tags and HEAD that point at it.
type CommitRow struct {
	SHA     string   `json:"sha"`
	Short   string   `json:"short"`
	Parents []string `json:"parents"`
	Subject string   `json:"subject"`
	Author  string   `json:"author"`
	Date    string   `json:"date"`
	Refs    []string `json:"refs"`
	Graph   string   `json:"graph"`
	// Sig is the commit's signature as git checks it: signed, unsigned, bad or unknown.
	Sig string `json:"sig"`
}

// CommitLog is GET /v1/sessions/{id}/commits?ref=&path=&q=&skip=&limit=: one page of the
// session repo's log from ref (HEAD when empty), limited to commits touching path and to
// messages holding q. More says another page follows; Notice says why there is no log.
type CommitLog struct {
	Ref     string      `json:"ref"`
	Skip    int         `json:"skip"`
	More    bool        `json:"more"`
	Notice  string      `json:"notice,omitempty"`
	Commits []CommitRow `json:"commits"`
}

// CommitRefs is GET /v1/sessions/{id}/commits/refs: what the log can start from. Head is the
// checked-out branch ("" when detached).
type CommitRefs struct {
	Head   string   `json:"head"`
	Local  []string `json:"local"`
	Remote []string `json:"remote"`
	Tags   []string `json:"tags"`
}

// CommitDetail is GET /v1/sessions/{id}/commit?sha=: one commit's full message and files. Its
// diff is GET /pr/diff with commit=sha. PR is the pull request its message names (0: none),
// PRURL its link when the session's PR gives the repo, SessionPR whether it is on the branch
// of the session's open PR.
type CommitDetail struct {
	SHA       string   `json:"sha"`
	Short     string   `json:"short"`
	Parents   []string `json:"parents"`
	Subject   string   `json:"subject"`
	Body      string   `json:"body"`
	Author    string   `json:"author"`
	Email     string   `json:"email"`
	Date      string   `json:"date"`
	Refs      []string `json:"refs"`
	Files     []PRFile `json:"files"`
	PR        int      `json:"pr,omitempty"`
	PRURL     string   `json:"pr_url,omitempty"`
	SessionPR bool     `json:"session_pr,omitempty"`
}

// CommitQuery narrows the log: a ref, a path and text in the message.
type CommitQuery struct {
	Ref, Path, Text string
	Skip, Limit     int
}

// Commits is GET /v1/sessions/{id}/commits.
func (c *Client) Commits(ctx context.Context, session string, q CommitQuery) (CommitLog, error) {
	v := url.Values{"skip": {strconv.Itoa(q.Skip)}}
	if q.Limit > 0 {
		v.Set("limit", strconv.Itoa(q.Limit))
	}
	for k, s := range map[string]string{"ref": q.Ref, "path": q.Path, "q": q.Text} {
		if s != "" {
			v.Set(k, s)
		}
	}
	var out CommitLog
	err := c.call(ctx, "GET", filesPath(session, "commits", v), nil, &out)
	return out, err
}

// CommitRefs is GET /v1/sessions/{id}/commits/refs.
func (c *Client) CommitRefs(ctx context.Context, session string) (CommitRefs, error) {
	var out CommitRefs
	err := c.call(ctx, "GET", filesPath(session, "commits/refs", url.Values{}), nil, &out)
	return out, err
}

// Commit is GET /v1/sessions/{id}/commit.
func (c *Client) Commit(ctx context.Context, session, sha string) (CommitDetail, error) {
	var out CommitDetail
	err := c.call(ctx, "GET", filesPath(session, "commit", url.Values{"sha": {sha}}), nil, &out)
	return out, err
}

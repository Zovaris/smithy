package ghx

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// RemoteRepo is owner/name of a git remote URL on the GitHub host (GH_HOST), or "".
func RemoteRepo(remote string) string { return repoFromRemote(remote) }

// PRForBranch is the URL of the newest PR (any state) whose head is branch in repo, or "" when
// there is none. It names the repo, so it works from any folder.
func PRForBranch(repo, branch string) (string, error) {
	if _, _, err := splitRepo(repo); err != nil {
		return "", err
	}
	if branch == "" || strings.HasPrefix(branch, "-") || strings.Contains(branch, "..") {
		return "", fmt.Errorf("not a branch name: %q", branch)
	}
	var prs []struct {
		URL string `json:"url"`
	}
	err := via(func() error {
		return GH(&prs, "pr", "list", "-R", repo, "--head", branch, "--state", "all", "--limit", "1", "--json", "url")
	}, func() error {
		return apiPRList(repo, branch, "all", &prs)
	})
	if err != nil || len(prs) == 0 {
		return "", err
	}
	return prs[0].URL, nil
}

// ThreadComment is one comment of a review thread.
type ThreadComment struct {
	Author string `json:"author"`
	Body   string `json:"body"`
	At     string `json:"at"`
	URL    string `json:"url"`
}

// Thread is one review thread: the file line it sits on (the original line once outdated), the
// side of the diff (LEFT is the old file) and its comments.
type Thread struct {
	Path     string          `json:"path"`
	Line     int             `json:"line"`
	Side     string          `json:"side"`
	Resolved bool            `json:"resolved,omitempty"`
	Outdated bool            `json:"outdated,omitempty"`
	Comments []ThreadComment `json:"comments"`
}

// threadPages caps how many pages of 100 threads PRThreads reads.
const threadPages = 20

const threadsFullQuery = `query($owner:String!,$name:String!,$num:Int!,$after:String){repository(owner:$owner,name:$name){pullRequest(number:$num){
  reviewThreads(first:100,after:$after){pageInfo{hasNextPage endCursor} nodes{isResolved isOutdated path line originalLine diffSide
    comments(first:50){nodes{author{login} body createdAt url}}}}}}}`

// PRThreads is every review thread of PR num in repo, read 100 at a time.
func PRThreads(repo string, num int) ([]Thread, error) {
	if _, _, err := splitRepo(repo); err != nil {
		return nil, err
	}
	if num <= 0 {
		return nil, fmt.Errorf("not a pull request number: %d", num)
	}
	o, n, _ := strings.Cut(repo, "/")
	out := []Thread{}
	after := ""
	for range threadPages {
		var b []byte
		err := via(func() error {
			args := []string{"api", "graphql", "-F", "owner=" + o, "-F", "name=" + n, "-F", "num=" + strconv.Itoa(num)}
			if after != "" {
				args = append(args, "-f", "after="+after)
			}
			s, err := Run("gh", append(args, "-f", "query="+threadsFullQuery)...)
			b = []byte(s)
			return err
		}, func() error {
			vars := map[string]any{"owner": o, "name": n, "num": num}
			if after != "" {
				vars["after"] = after
			}
			var err error
			b, err = graphql(threadsFullQuery, vars)
			return err
		})
		if err != nil {
			return nil, err
		}
		var r struct {
			Data struct {
				Repository struct {
					PullRequest *struct {
						ReviewThreads struct {
							PageInfo struct {
								HasNextPage bool
								EndCursor   string
							}
							Nodes []struct {
								IsResolved, IsOutdated bool
								Path                   string
								Line, OriginalLine     *int
								DiffSide               string
								Comments               struct {
									Nodes []struct {
										Author    *struct{ Login string }
										Body      string
										CreatedAt string
										URL       string
									}
								}
							}
						}
					}
				}
			}
		}
		if err := json.Unmarshal(b, &r); err != nil {
			return nil, err
		}
		p := r.Data.Repository.PullRequest
		if p == nil {
			return nil, fmt.Errorf("no pull request %s#%d", repo, num)
		}
		for _, t := range p.ReviewThreads.Nodes {
			th := Thread{Path: t.Path, Side: t.DiffSide, Resolved: t.IsResolved, Outdated: t.IsOutdated, Comments: []ThreadComment{}}
			switch {
			case t.Line != nil:
				th.Line = *t.Line
			case t.OriginalLine != nil:
				th.Line = *t.OriginalLine
			}
			for _, c := range t.Comments.Nodes {
				who := "ghost"
				if c.Author != nil && c.Author.Login != "" {
					who = c.Author.Login
				}
				th.Comments = append(th.Comments, ThreadComment{Author: who, Body: c.Body, At: c.CreatedAt, URL: c.URL})
			}
			out = append(out, th)
		}
		if !p.ReviewThreads.PageInfo.HasNextPage || p.ReviewThreads.PageInfo.EndCursor == "" {
			break
		}
		after = p.ReviewThreads.PageInfo.EndCursor
	}
	return out, nil
}

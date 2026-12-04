package ghx

import (
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

const viewExtrasJSON = `{"data":{"repository":{"pullRequest":{"url":"https://github.com/o/r/pull/7","number":7,"title":"Add x",
"state":"MERGED","mergeable":"UNKNOWN","isDraft":false,"headRefName":"feat/x","baseRefName":"main","headRefOid":"abc",
"mergeCommit":{"oid":"m123"},"headRepositoryOwner":{"login":"o"},"comments":{"totalCount":0},"reviews":{"totalCount":0},
"commits":{"nodes":[{"commit":{"statusCheckRollup":{"contexts":{"nodes":[
{"__typename":"CheckRun","name":"go","status":"COMPLETED","conclusion":"FAILURE","detailsUrl":"https://github.com/o/r/runs/1"},
{"__typename":"StatusContext","context":"ci/x","state":"SUCCESS","targetUrl":"https://ci/x"}]}}}}]}}}}}`

func TestPRViewAPITitleMergeCommitAndLinks(t *testing.T) {
	apiMode(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, viewExtrasJSON) })
	var v struct {
		Title       string
		MergeCommit struct{ Oid string }
		Rollup      []struct{ Name, Context, DetailsURL, TargetURL string } `json:"statusCheckRollup"`
	}
	if err := PRView("https://github.com/o/r/pull/7", &v); err != nil {
		t.Fatal(err)
	}
	if v.Title != "Add x" || v.MergeCommit.Oid != "m123" {
		t.Fatalf("got %+v", v)
	}
	if len(v.Rollup) != 2 || v.Rollup[0].DetailsURL != "https://github.com/o/r/runs/1" || v.Rollup[1].TargetURL != "https://ci/x" {
		t.Fatalf("rollup %+v", v.Rollup)
	}
}

func TestPRForBranchAPI(t *testing.T) {
	apiMode(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/o/r/pulls" || r.URL.Query().Get("head") != "o:feat/x" || r.URL.Query().Get("state") != "all" {
			t.Errorf("%s %s", r.URL.Path, r.URL.RawQuery)
		}
		io.WriteString(w, `[{"number":9,"html_url":"https://github.com/o/r/pull/9","head":{"ref":"feat/x"},"user":{"login":"me"},"labels":[]}]`)
	})
	u, err := PRForBranch("o/r", "feat/x")
	if err != nil || u != "https://github.com/o/r/pull/9" {
		t.Fatalf("%q %v", u, err)
	}
	if _, err := PRForBranch("o/r", "-x"); err == nil {
		t.Fatal("a branch starting with - is refused")
	}
	if _, err := PRForBranch("../r", "x"); err == nil {
		t.Fatal("a bad repo is refused")
	}
}

func TestPRForBranchNone(t *testing.T) {
	apiMode(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, `[]`) })
	if u, err := PRForBranch("o/r", "feat/x"); err != nil || u != "" {
		t.Fatalf("no PR is no URL and no error: %q %v", u, err)
	}
}

func TestPRThreadsAPIPages(t *testing.T) {
	calls := 0
	apiMode(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		vars := body(t, r)["variables"].(map[string]any)
		if calls == 1 {
			if vars["after"] != nil {
				t.Errorf("first page has no cursor: %v", vars)
			}
			io.WriteString(w, `{"data":{"repository":{"pullRequest":{"reviewThreads":{"pageInfo":{"hasNextPage":true,"endCursor":"c1"},"nodes":[
{"isResolved":false,"isOutdated":false,"path":"a.go","line":3,"originalLine":3,"diffSide":"RIGHT","comments":{"nodes":[{"author":{"login":"rev"},"body":"why?","createdAt":"2026-01-01T00:00:00Z","url":"u1"}]}}]}}}}}`)
			return
		}
		if vars["after"] != "c1" {
			t.Errorf("second page cursor: %v", vars)
		}
		io.WriteString(w, `{"data":{"repository":{"pullRequest":{"reviewThreads":{"pageInfo":{"hasNextPage":false,"endCursor":"c2"},"nodes":[
{"isResolved":true,"isOutdated":true,"path":"b.go","line":null,"originalLine":8,"diffSide":"LEFT","comments":{"nodes":[{"author":null,"body":"ok","createdAt":"t","url":"u2"}]}}]}}}}}`)
	})
	th, err := PRThreads("o/r", 7)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 || len(th) != 2 {
		t.Fatalf("calls %d threads %+v", calls, th)
	}
	a, b := th[0], th[1]
	if a.Path != "a.go" || a.Line != 3 || a.Side != "RIGHT" || a.Resolved || len(a.Comments) != 1 || a.Comments[0].Author != "rev" || a.Comments[0].Body != "why?" {
		t.Fatalf("a %+v", a)
	}
	if b.Line != 8 || !b.Outdated || !b.Resolved || b.Side != "LEFT" || b.Comments[0].Author != "ghost" {
		t.Fatalf("an outdated thread keeps its original line, a deleted author is ghost: %+v", b)
	}
	if _, err := PRThreads("o/r", 0); err == nil {
		t.Fatal("PR 0 is refused")
	}
}

func TestPRThreadsGH(t *testing.T) {
	noGH(t)
	log := t.TempDir() + "/args"
	fakeGH(t, `echo "$*" >> `+log+`; case "$*" in "auth status") exit 0;; esac
echo '{"data":{"repository":{"pullRequest":{"reviewThreads":{"pageInfo":{"hasNextPage":false},"nodes":[{"path":"x","line":1,"diffSide":"RIGHT","comments":{"nodes":[]}}]}}}}}'`)
	th, err := PRThreads("o/r", 7)
	if err != nil || len(th) != 1 || th[0].Path != "x" {
		t.Fatalf("%+v %v", th, err)
	}
	b, _ := os.ReadFile(log)
	if !strings.Contains(string(b), "api graphql -F owner=o -F name=r -F num=7") || strings.Contains(string(b), "after=") {
		t.Fatalf("args:\n%s", b)
	}
}

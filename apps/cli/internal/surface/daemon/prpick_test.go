package daemon

import (
	"os/exec"
	"strings"
	"testing"
)

func gitLine(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}

func TestPRViewByNumberFetchesIntoSmithyRefsOnly(t *testing.T) {
	u, id, dir, sv := prTest(t, func(_, branch, _ string) (*PRInfo, error) {
		if branch != "#9" {
			return nil, nil
		}
		return &PRInfo{Number: 9, Title: "Feat", State: "OPEN", Base: "main", Head: "feat"}, nil
	})
	sv.Changes.List = func(string) ([]PRSummary, error) {
		return []PRSummary{{Number: 9, Title: "Feat", State: "OPEN", Head: "feat", Base: "main"}, {Number: 3, Title: "Old", State: "MERGED"}}, nil
	}
	head := gitLine(t, dir, "rev-parse", "feat")
	git(t, dir, "push", "-q", "origin", "feat:refs/pull/9/head")
	git(t, dir, "checkout", "-q", "main")
	git(t, dir, "branch", "-q", "-D", "feat")
	heads := gitLine(t, dir, "for-each-ref", "--format=%(refname)", "refs/heads", "refs/remotes")

	var l PRList
	if c := getJSONAt(t, u+"/v1/sessions/"+id+"/prs", &l); c != 200 || len(l.PRs) != 2 || l.PRs[0].Number != 9 {
		t.Fatalf("list: %d %+v", c, l)
	}
	var v PRView
	if c := getJSONAt(t, u+"/v1/sessions/"+id+"/pr?number=9", &v); c != 200 {
		t.Fatalf("code %d", c)
	}
	if v.Head != head || v.Branch != "feat" || v.Base != "origin/main" || len(v.Commits) != 2 || len(v.Files) != 3 || v.PR == nil || v.PR.Number != 9 {
		t.Fatalf("view of #9: %+v", v)
	}
	var d PRDiffPage
	if c := getJSONAt(t, u+"/v1/sessions/"+id+"/pr/diff?base="+v.BaseSHA+"&head="+v.Head, &d); c != 200 || d.Total != 3 {
		t.Fatalf("diff: %d %+v", c, d)
	}
	if got := gitLine(t, dir, "for-each-ref", "--format=%(refname)", "refs/heads", "refs/remotes"); got != heads {
		t.Fatalf("branches changed:\n%s\nwas\n%s", got, heads)
	}
	if b := gitLine(t, dir, "branch", "--show-current"); b != "main" || gitLine(t, dir, "status", "--porcelain") != "" {
		t.Fatalf("worktree touched: on %q", b)
	}
	if gitLine(t, dir, "rev-parse", "refs/smithy/pr/9") != head {
		t.Fatalf("the PR head lives under refs/smithy")
	}
	for _, bad := range []string{"abc", "0", "-1", "9x", "09"} {
		if c := getJSONAt(t, u+"/v1/sessions/"+id+"/pr?number="+bad, nil); c != 400 {
			t.Fatalf("number %q: %d", bad, c)
		}
	}
}

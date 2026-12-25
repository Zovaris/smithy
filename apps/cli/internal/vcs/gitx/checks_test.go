package gitx

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/x/testkit"
)

func TestEvaluateEmptyIsNeverGreen(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		rollup   []Rollup
		required []string
		state    string
		why      string
	}{
		{"zero checks", nil, nil, "none", "no checks yet"},
		{"zero checks, required set", []Rollup{}, []string{"go"}, "none", "no checks yet"},
		{"queued check run", []Rollup{{Name: "go", Status: "QUEUED"}}, nil, "pending", "checks running"},
		{"in progress check run", []Rollup{{Name: "go", Status: "IN_PROGRESS"}}, nil, "pending", "checks running"},
		{"expected status", []Rollup{{Context: "ci", State: "EXPECTED"}}, nil, "pending", "checks running"},
		{"skipped only", []Rollup{{Name: "go", Conclusion: "SKIPPED"}, {Name: "web", Conclusion: "NEUTRAL"}}, nil, "none", "only skipped checks"},
		{"skipped only, required satisfied", []Rollup{{Name: "go", Conclusion: "SKIPPED"}}, []string{"go"}, "green", ""},
		{"skipped only, required missing", []Rollup{{Name: "web", Conclusion: "SKIPPED"}}, []string{"go"}, "pending", "required checks not reported yet: go"},
		{"green but a required check never registered", []Rollup{{Name: "go", Conclusion: "SUCCESS"}}, []string{"go", "web"}, "pending", "required checks not reported yet: web"},
		{"all required green", []Rollup{{Name: "go", Conclusion: "SUCCESS"}, {Context: "web", State: "SUCCESS"}}, []string{"go", "web"}, "green", ""},
		{"a word nobody knows", []Rollup{{Name: "go", Conclusion: "SUCCESS"}, {Name: "web", Conclusion: "NEW_WORD"}}, nil, "pending", "checks running"},
		{"red", []Rollup{{Name: "unit tests", Conclusion: "FAILURE"}, {Name: "go", Status: "QUEUED"}}, nil, "red", "checks failed"},
	}
	for _, c := range cases {
		got := Evaluate(c.rollup, c.required)
		if got.State != c.state || got.Why != c.why {
			t.Errorf("%s: got %s %q, want %s %q", c.name, got.State, got.Why, c.state, c.why)
		}
		if got.Green() != (c.state == "green") {
			t.Errorf("%s: Green() = %v", c.name, got.Green())
		}
	}
	if f := Evaluate([]Rollup{{Name: "unit tests", Conclusion: "FAILURE"}}, nil).Failed; len(f) != 1 || f[0] != "unit-tests" {
		t.Errorf("failed names = %v", f)
	}
}

func TestInGraceKeepsAJustPushedGreenPending(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_000_000, 0)
	green := CI{State: "green"}
	if c := InGrace(green, now.Add(-10*time.Second), now); c.State != "pending" || !strings.Contains(c.Why, "pushed 10s ago") {
		t.Fatalf("inside the window: %+v", c)
	}
	if c := InGrace(green, now.Add(-Grace-time.Second), now); c.State != "green" {
		t.Fatalf("after the window: %+v", c)
	}
	if c := InGrace(green, time.Time{}, now); c.State != "green" {
		t.Fatalf("unknown push time: %+v", c)
	}
	if c := InGrace(CI{State: "red", Why: "checks failed"}, now, now); c.State != "red" {
		t.Fatalf("red stays red: %+v", c)
	}
	if c := InGrace(CI{State: "none", Why: "no checks yet"}, now, now); c.State != "none" {
		t.Fatalf("none stays none: %+v", c)
	}
}

func TestReason(t *testing.T) {
	t.Parallel()
	if r := Reason("pending", CI{State: "none", Why: "no checks yet"}); r != "pending: no checks yet" {
		t.Fatal(r)
	}
	if r := Reason("green", CI{State: "green"}); r != "green" {
		t.Fatal(r)
	}
	if r := Reason("pending", CI{State: "green"}); r != "pending" {
		t.Fatal(r)
	}
}

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestPushedAtReadsTheCommitAndTheRemoteRef(t *testing.T) {
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q")
	gitIn(t, dir, "config", "user.email", "t@t")
	gitIn(t, dir, "config", "user.name", "t")
	cmd := exec.Command("git", "-C", dir, "commit", "-q", "--allow-empty", "-m", "x")
	cmd.Env = append(os.Environ(), "GIT_COMMITTER_DATE=2001-06-01T00:00:00Z", "GIT_AUTHOR_DATE=2001-06-01T00:00:00Z")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	head := gitIn(t, dir, "rev-parse", "HEAD")
	if got := PushedAt(dir, "b", head); got.Year() != 2001 {
		t.Fatalf("committer date only: %v", got)
	}
	gitIn(t, dir, "update-ref", "-m", "push", "refs/remotes/origin/b", head)
	if got := PushedAt(dir, "b", head); time.Since(got) > time.Minute {
		t.Fatalf("remote ref moved just now: %v", got)
	}
	if got := PushedAt(dir, "b", ""); !got.IsZero() {
		t.Fatalf("no head: %v", got)
	}
}

func verifyOut(t *testing.T, js string, args ...string) (string, int) {
	t.Helper()
	dir := t.TempDir()
	exec.Command("git", "-C", dir, "init", "-q").Run()
	t.Chdir(dir)
	bin := t.TempDir()
	testkit.Exe(filepath.Join(bin, "gh"), "#!/bin/sh\necho '"+js+"'\n")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	code := VerifyMain(append([]string{dir}, args...))
	os.Stdout = old
	w.Close()
	b, _ := io.ReadAll(r)
	return strings.TrimSpace(string(b)), code
}

func TestVerifyZeroChecksIsPendingNoChecksYet(t *testing.T) {
	js := `{"url":"https://github.com/o/r/pull/5","state":"OPEN","headRefOid":"abc","mergeable":"MERGEABLE","isDraft":false,"baseRefName":"main","statusCheckRollup":[]}`
	out, code := verifyOut(t, js, "b", "5")
	if code != 1 || !strings.HasPrefix(out, "pending: no checks yet ") || !strings.Contains(out, "checks=none") {
		t.Fatalf("exit %d: %q", code, out)
	}
}

// A gh whose token may not read check runs: verify goes by GitHub Actions and says what it did not see.
func TestVerifyWithATokenThatMayNotReadChecks(t *testing.T) {
	const head = "0123456789abcdef0123456789abcdef01234567"
	for conclusion, want := range map[string]string{"success": "green ", "failure": "red "} {
		dir, bin := t.TempDir(), t.TempDir()
		testkit.Exe(filepath.Join(bin, "gh"), `#!/bin/sh
no() { echo "gh: Resource not accessible by personal access token (HTTP 403)" >&2; exit 1; }
case "$*" in
*statusCheckRollup*) no ;;
"pr merge"*) echo merged >merged ;;
"pr view"*) echo '{"url":"https://github.com/o/r/pull/5","state":"OPEN","headRefOid":"`+head+`","mergeable":"MERGEABLE","isDraft":false,"baseRefName":"main"}' ;;
*/status*) echo '{"total_count":0,"statuses":[]}' ;;
*/check-runs*) no ;;
*/jobs*) echo '{"total_count":1,"jobs":[{"name":"go","status":"completed","conclusion":"`+conclusion+`"}]}' ;;
*actions/runs*) echo '{"total_count":1,"workflow_runs":[{"id":7,"name":"CI","status":"completed","conclusion":"`+conclusion+`"}]}' ;;
*) no ;;
esac
`)
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		t.Setenv("GH_TOKEN", "")
		t.Setenv("GITHUB_TOKEN", "")
		t.Chdir(dir)
		out, errs := os.Stdout, os.Stderr
		r, w, _ := os.Pipe()
		os.Stdout, os.Stderr = w, w
		VerifyMain([]string{dir, "b", "5"})
		os.Stdout, os.Stderr = out, errs
		w.Close()
		b, _ := io.ReadAll(r)
		if s := string(b); !strings.HasPrefix(s, want) || (conclusion == "success") != strings.Contains(s, "not the checks of other apps") {
			t.Errorf("%s: %q", conclusion, s)
		}
		if c := PRMain([]string{"merge", "5"}); c != 1 {
			t.Errorf("%s: merge with checks nobody saw: exit %d", conclusion, c)
		}
		if _, err := os.Stat("merged"); err == nil {
			t.Errorf("%s: it merged", conclusion)
		}
	}
}

func TestVerifySkippedOnlyIsNotGreen(t *testing.T) {
	js := `{"url":"u","state":"OPEN","headRefOid":"abc","mergeable":"MERGEABLE","isDraft":false,"statusCheckRollup":[{"name":"go","status":"COMPLETED","conclusion":"SKIPPED"}]}`
	out, code := verifyOut(t, js, "b", "5")
	if code != 1 || !strings.HasPrefix(out, "pending: only skipped checks ") {
		t.Fatalf("exit %d: %q", code, out)
	}
}

func TestVerifyQueuedChecksArePending(t *testing.T) {
	js := `{"url":"u","state":"OPEN","headRefOid":"abc","mergeable":"MERGEABLE","isDraft":false,"statusCheckRollup":[{"name":"go","status":"QUEUED","conclusion":""}]}`
	out, code := verifyOut(t, js, "b", "5")
	if code != 1 || !strings.HasPrefix(out, "pending: checks running ") {
		t.Fatalf("exit %d: %q", code, out)
	}
}

func TestVerifyJustPushedGreenIsPending(t *testing.T) {
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q")
	gitIn(t, dir, "config", "user.email", "t@t")
	gitIn(t, dir, "config", "user.name", "t")
	gitIn(t, dir, "commit", "-q", "--allow-empty", "-m", "x")
	head := gitIn(t, dir, "rev-parse", "HEAD")
	gitIn(t, dir, "branch", "-q", "b")
	gitIn(t, dir, "update-ref", "-m", "push", "refs/remotes/origin/b", head)
	js := `{"url":"u","state":"OPEN","headRefOid":"` + head + `","mergeable":"MERGEABLE","isDraft":false,"statusCheckRollup":[{"name":"go","status":"COMPLETED","conclusion":"SUCCESS"}]}`
	bin := t.TempDir()
	testkit.Exe(filepath.Join(bin, "gh"), "#!/bin/sh\necho '"+js+"'\n")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	t.Chdir(dir)
	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	code := VerifyMain([]string{dir, "b", "5"})
	os.Stdout = old
	w.Close()
	b, _ := io.ReadAll(r)
	out := string(b)
	if code != 1 || !strings.HasPrefix(out, "pending: pushed ") {
		t.Fatalf("exit %d: %q", code, out)
	}
}

func TestPRStateWaitsOnZeroAndSkippedChecks(t *testing.T) {
	t.Parallel()
	thr, cmp := []byte(`{}`), []byte(`{"behind_by":0}`)
	for _, view := range []string{
		`{"url":"u","state":"OPEN","mergeable":"MERGEABLE","reviewDecision":"APPROVED","statusCheckRollup":[]}`,
		`{"url":"u","state":"OPEN","mergeable":"MERGEABLE","reviewDecision":"APPROVED","statusCheckRollup":[{"name":"go","conclusion":"SKIPPED"}]}`,
		`{"url":"u","state":"OPEN","mergeable":"MERGEABLE","reviewDecision":"APPROVED","statusCheckRollup":[{"name":"go","status":"QUEUED"}]}`,
	} {
		s, err := Summarize([]byte(view), thr, cmp)
		if err != nil {
			t.Fatal(err)
		}
		if s.Action != "wait" || s.Why == "" {
			t.Errorf("%s: action %s why %q, want wait with a reason", view, s.Action, s.Why)
		}
	}
	green := []byte(`{"url":"u","state":"OPEN","mergeable":"MERGEABLE","statusCheckRollup":[{"name":"go","conclusion":"SUCCESS"}]}`)
	now := time.Unix(1_000_000, 0)
	if s, _ := SummarizeAt(green, thr, cmp, []string{"go", "web"}, time.Time{}, now); s.Action != "wait" {
		t.Errorf("required web missing: %s", s.Action)
	}
	if s, _ := SummarizeAt(green, thr, cmp, nil, now.Add(-5*time.Second), now); s.Action != "wait" {
		t.Errorf("just pushed: %s", s.Action)
	}
	if s, _ := SummarizeAt(green, thr, cmp, []string{"go"}, now.Add(-time.Hour), now); s.Action != "done" {
		t.Errorf("green, required present, old push: %s", s.Action)
	}
}

func fakeMergeGH(t *testing.T, rollup string) string {
	t.Helper()
	dir := t.TempDir()
	exec.Command("git", "-C", dir, "init", "-q").Run()
	t.Chdir(dir)
	bin := t.TempDir()
	log := filepath.Join(bin, "calls")
	js := `{"url":"https://github.com/o/r/pull/5","state":"OPEN","headRefOid":"abc","mergeable":"MERGEABLE","isDraft":false,"baseRefName":"main","statusCheckRollup":` + rollup + `}`
	testkit.Exe(filepath.Join(bin, "gh"), "#!/bin/sh\necho \"$*\" >> '"+log+"'\necho '"+js+"'\n")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	return log
}

func TestPRMergeRefusesWithoutGreenChecks(t *testing.T) {
	cases := map[string]string{
		"zero checks":  `[]`,
		"queued":       `[{"name":"go","status":"QUEUED"}]`,
		"skipped only": `[{"name":"go","status":"COMPLETED","conclusion":"SKIPPED"}]`,
		"red":          `[{"name":"go","status":"COMPLETED","conclusion":"FAILURE"}]`,
	}
	for name, rollup := range cases {
		log := fakeMergeGH(t, rollup)
		if c := PRMain([]string{"merge", "5"}); c != 1 {
			t.Errorf("%s: exit %d, want 1", name, c)
		}
		if b, _ := os.ReadFile(log); strings.Contains(string(b), "pr merge") {
			t.Errorf("%s: merged anyway: %s", name, b)
		}
	}
}

func TestPRMergeGoesAheadWhenGreen(t *testing.T) {
	log := fakeMergeGH(t, `[{"name":"go","status":"COMPLETED","conclusion":"SUCCESS"}]`)
	if c := PRMain([]string{"merge", "5"}); c != 0 {
		t.Fatalf("exit %d", c)
	}
	if b, _ := os.ReadFile(log); !strings.Contains(string(b), "pr merge 5 --merge") {
		t.Fatalf("calls: %s", b)
	}
}

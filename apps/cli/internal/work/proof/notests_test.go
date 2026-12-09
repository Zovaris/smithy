package proof

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/x/testkit"
)

func TestTestCountSpotsEmptyRuns(t *testing.T) {
	t.Parallel()
	empty := []string{
		"?   \texample.com/a\t[no test files]\n?   \texample.com/b\t[no test files]\n",
		"testing: warning: no tests to run\nPASS\nok  \texample.com/a\t0.1s [no tests to run]\n",
		"===== test session starts =====\ncollected 0 items\n\n==== no tests ran in 0.01s ====\n",
		"No tests found, exiting with code 0",
		"\nrunning 0 tests\n\ntest result: ok. 0 passed; 0 failed\n",
		"\n  0 passing (1ms)\n",
	}
	for _, out := range empty {
		c := &testCount{}
		c.Write([]byte(out))
		if !c.empty() {
			t.Errorf("not seen as empty: %q", out)
		}
	}
	ran := []string{
		"ok  \texample.com/a\t0.3s\n?   \texample.com/b\t[no test files]\n",
		"--- PASS: TestX (0.00s)\n",
		"collected 3 items\n\n==== 3 passed in 0.02s ====\n",
		"Tests:       12 passed, 12 total\n",
		"running 0 tests\nrunning 4 tests\ntest result: ok. 4 passed\n",
		"build ok\n",
		"",
	}
	for _, out := range ran {
		c := &testCount{}
		for _, b := range []byte(out) {
			c.Write([]byte{b})
		}
		if c.empty() {
			t.Errorf("seen as empty: %q", out)
		}
	}
}

func TestRunWithNoTestsIsNotAPass(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	r, err := Run(dir, "suite", []string{"sh", "-c", "echo '?   \tx\t[no test files]'"}, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Exit != 0 || !r.NoTests || r.State(r.Commit, false) != "no tests ran" {
		t.Fatalf("receipt %+v state %q", r, r.State(r.Commit, false))
	}
	if md := Markdown([]Receipt{r}, r.Commit, false); !strings.Contains(md, "no tests ran") {
		t.Fatalf("markdown hides it: %s", md)
	}
	ok, _ := Run(dir, "suite", []string{"sh", "-c", "echo 'ok  \tx\t0.1s'"}, &bytes.Buffer{})
	if ok.NoTests || ok.State(ok.Commit, false) != "fresh" {
		t.Fatalf("a run with tests: %+v", ok)
	}
}

func TestReceiptRunExitsNonZeroWhenNoTestsRan(t *testing.T) {
	dir := newRepo(t)
	t.Chdir(dir)
	if c := ReceiptMain([]string{"run", "--claim", "suite", "--", "sh", "-c", "echo 'collected 0 items'"}); c != 1 {
		t.Fatalf("exit %d, want 1", c)
	}
	rs, _ := Load(dir)
	if len(rs) != 1 || !rs[0].NoTests || rs[0].Exit != 0 {
		t.Fatalf("recorded %+v", rs)
	}
	os.Remove(receiptsPath(dir))
}

func TestCheckRedNeedsTestsInTheGreenHalf(t *testing.T) {
	dir := newRepo(t)
	t.Chdir(dir)
	if c := ReceiptMain([]string{"run", "--claim", "repro", "--", "false"}); c != 1 {
		t.Fatalf("red exit %d", c)
	}
	testkit.CommitFile(t, dir, "b.txt", "fix\n")
	ReceiptMain([]string{"run", "--claim", "repro", "--", "sh", "-c", "echo '[no test files]'"})
	rs, _ := Load(dir)
	if miss := CheckRed(dir, rs, "repro"); !strings.Contains(miss, "no clean green") {
		t.Fatalf("a green with no tests must not complete red-then-green: %q", miss)
	}
	ReceiptMain([]string{"run", "--claim", "repro", "--", "sh", "-c", "echo '--- PASS: TestX'"})
	rs, _ = Load(dir)
	if miss := CheckRed(dir, rs, "repro"); miss != "" {
		t.Fatalf("with tests: %q", miss)
	}
}

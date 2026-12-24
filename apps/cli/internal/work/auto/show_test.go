package auto

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
	"github.com/Zovaris/smithy/apps/cli/internal/x/testkit"
)

type showing struct {
	sv                *Server
	head, block, said string
	fail              error
	tested            bool
	runs, merges      int
	state             string
}

// onShow is an idea whose shared pull request is open, and a loop that shows and merges it.
func onShow(t *testing.T, mode string) *showing {
	t.Helper()
	home(t)
	t.Setenv("SMITHY_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	if err := config.Set(config.UserFile(), "auto.merge", mode); err != nil {
		t.Fatal(err)
	}
	i := planned(t)
	if err := update(func(st *State) error { st.Ideas[i.ID].PRs[0].URL = "https://pr/9"; return nil }); err != nil {
		t.Fatal(err)
	}
	c := &showing{head: "aaa", said: "It works", state: "OPEN"}
	c.sv = &Server{Log: func(string) {}, sandboxReady: func(string) error { return nil },
		runShow: func(context.Context, pull, string) (string, []string, bool, error) {
			c.runs++
			if c.fail != nil {
				return "", nil, false, c.fail
			}
			return c.said, []string{"/x/phone.png"}, c.tested, nil
		},
		pullHead:   func(string) (string, string, error) { return c.state, c.head, nil },
		mergeBlock: func(string, string) string { return c.block },
		merge:      func(string) error { c.merges++; return nil }}
	return c
}

func (c *showing) cycle() {
	c.sv.showWork(func() bool { return false })
	c.sv.specs.Wait()
}

func kinds(t *testing.T) string {
	t.Helper()
	es, err := events.Read(time.Time{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	var ks []string
	for _, e := range es {
		ks = append(ks, e.Kind)
	}
	return strings.Join(ks, " ")
}

func TestAPullRequestIsShownOnceAndWaitsForAYes(t *testing.T) {
	for _, mode := range []string{"manual", "auto"} {
		t.Run(mode, func(t *testing.T) {
			c := onShow(t, mode)
			c.cycle()
			c.cycle()
			sh := Shown("https://pr/9")
			if c.runs != 1 || c.merges != 0 || sh == nil || sh.Text != "It works" || sh.Head != "aaa" || len(sh.Files) != 1 || kinds(t) != "idea_show" {
				t.Fatalf("%d runs, %d merges, %+v, %s", c.runs, c.merges, sh, kinds(t))
			}
			if err := Ship("https://pr/9", "bbb"); !errors.Is(err, ErrOutdated) {
				t.Fatalf("a yes to another commit: %v", err)
			}
			if err := Ship("https://pr/9", "aaa"); err != nil {
				t.Fatal(err)
			}
			c.block = "pending: CI"
			c.cycle()
			if c.merges != 0 {
				t.Fatal("merged before its checks passed")
			}
			c.block = ""
			c.cycle()
			c.cycle()
			if c.merges != 1 || kinds(t) != "idea_show idea_shipped" {
				t.Fatalf("%d merges, %s", c.merges, kinds(t))
			}
		})
	}
}

// With auto.merge main nobody is asked, but what is merged was shown, as it is.
func TestMergeMainMergesWhatWasShown(t *testing.T) {
	c := onShow(t, MergeMain)
	c.cycle()
	c.head = "bbb" // pushed to after it was shown
	c.cycle()
	if c.merges != 0 {
		t.Fatal("merged a commit nobody saw")
	}
	c.cycle()
	c.cycle()
	if c.runs != 2 || c.merges != 1 || Shown("https://pr/9").Head != "bbb" {
		t.Fatalf("%d runs, %d merges", c.runs, c.merges)
	}
}

func TestWhatCannotBeShownOrMergedAsksAPerson(t *testing.T) {
	c := onShow(t, MergeMain)
	c.fail = errors.New("no browser")
	for range 4 {
		c.cycle()
	}
	if c.runs != maxShowTries || c.merges != 0 || kinds(t) != "idea_show" || Shown("https://pr/9").Text != "" {
		t.Fatalf("%d runs, %d merges, %s", c.runs, c.merges, kinds(t))
	}
	c.block = "checks red: test"
	if err := Ship("https://pr/9", "aaa"); err != nil {
		t.Fatal(err)
	}
	c.cycle()
	c.cycle()
	if c.merges != 0 || kinds(t) != "idea_show idea_unshipped" {
		t.Fatalf("%d merges, %s", c.merges, kinds(t))
	}
	c.state = "MERGED"
	c.block = ""
	c.cycle()
	if c.merges != 0 {
		t.Fatal("merged twice")
	}
}

func TestShowTextAndFiles(t *testing.T) {
	secret := "123456789:" + strings.Repeat("A", 35)
	for out, ok := range map[string]bool{"x\nSHOW-BEGIN-n\nHi\nSHOW-END-n\n": true, "Hi": false, "SHOW-BEGIN-n\nHi": false, "SHOW-BEGIN-m\nHi\nSHOW-END-m": false,
		"SHOW-BEGIN-n\n" + secret + "\nSHOW-END-n": false, "SHOW-BEGIN-n\n" + strings.Repeat("x", maxShowText+1) + "\nSHOW-END-n": false} {
		if s, err := showText(out, "n"); (err == nil) != ok || ok && s != "Hi" || err != nil && strings.Contains(err.Error(), secret) {
			t.Errorf("%.40q: %q %v", out, s, err)
		}
	}
	dir := t.TempDir()
	for n, b := range map[string]string{"a.png": "x", "b.txt": "GET / 200", "c.txt": secret, "d.sh": "x", "e.png": ""} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(b), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("/etc/hosts", filepath.Join(dir, "f.txt")); err != nil {
		t.Fatal(err)
	}
	if got := showFiles(dir); !slices.Equal(got, []string{filepath.Join(dir, "a.png"), filepath.Join(dir, "b.txt")}) {
		t.Fatalf("%q", got)
	}
}

// A repo without CI has only the tests that ran where it was shown.
func TestWithoutCITheTestsThatRanDecide(t *testing.T) {
	for _, tested := range []bool{true, false} {
		c := onShow(t, MergeMain)
		if err := config.Set(config.UserFile(), "ci.none", "true"); err != nil {
			t.Fatal(err)
		}
		c.tested, c.block = tested, "pending: ci.none: no passing test receipt for head"
		c.cycle()
		c.cycle()
		want := map[bool]string{true: "idea_show idea_shipped", false: "idea_show idea_unshipped"}[tested]
		if kinds(t) != want {
			t.Fatalf("tested %v: %s", tested, kinds(t))
		}
	}
}

// Without CI and without tests that passed, a person who was told so may still merge it.
func TestAPersonMergesWithoutTestsOnceTold(t *testing.T) {
	c := onShow(t, "manual")
	if err := config.Set(config.UserFile(), "ci.none", "true"); err != nil {
		t.Fatal(err)
	}
	c.block = "pending: ci.none: no passing test receipt for head"
	c.cycle()
	yes := func() {
		t.Helper()
		sh := Waiting(Shown("https://pr/9").Idea)
		if sh == nil {
			t.Fatal("nothing waits")
		}
		if err := Ship(sh.PR, sh.Head); err != nil {
			t.Fatal(err)
		}
		c.cycle()
	}
	yes()
	if c.merges != 0 || Shown("https://pr/9").Stuck != Untested {
		t.Fatalf("merged without a word about the tests: %+v", Shown("https://pr/9"))
	}
	c.block = "checks red: test"
	yes()
	if c.merges != 0 {
		t.Fatal("merged with a red check")
	}
	c.block = "pending: ci.none: no passing test receipt for head"
	yes()
	if c.merges != 1 || Waiting(Shown("https://pr/9").Idea) != nil {
		t.Fatalf("%d merges", c.merges)
	}
}

func TestUntestableIsAProjectWithNoTestAtAll(t *testing.T) {
	for file, want := range map[string]bool{"index.html": true, "a.test.ts": false, "go.mod": false, "Makefile": false, "tests/run.sh": false} {
		dir := t.TempDir()
		testkit.Git(t, dir, "init", "-q")
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, file)), 0o750); err != nil {
			t.Fatal(err)
		}
		testkit.CommitFile(t, dir, file, "module x\n")
		if got := untestable(dir); got != want {
			t.Errorf("%s: %v", file, got)
		}
	}
	if untestable(t.TempDir()) {
		t.Error("a folder git can't list proves nothing")
	}
}

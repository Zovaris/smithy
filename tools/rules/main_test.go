package main

import (
	"os"
	"strings"
	"testing"
)

func TestRepoAllowlistCoversGoMod(t *testing.T) {
	t.Parallel()
	a, err := os.ReadFile("allow.txt")
	if err != nil {
		t.Fatal(err)
	}
	allow, err := ParseAllow(string(a))
	if err != nil {
		t.Fatal(err)
	}
	m, err := os.ReadFile("../../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	if bad := CheckRequires(DirectRequires(string(m)), allow); len(bad) > 0 {
		t.Fatal(strings.Join(bad, "\n"))
	}
}

func TestDeps(t *testing.T) {
	t.Parallel()
	allow, err := ParseAllow("# c\ncharm.land/lipgloss/v2 apps/cli/internal/surface/tui TUI\nmodernc.org/sqlite * store\n")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseAllow("x.org/y *\n"); err == nil {
		t.Error("a line without a reason: want an error")
	}
	gomod := "module m\n\nrequire x.org/single v1\n\nrequire (\n\tmodernc.org/sqlite v1\n\tcharm.land/lipgloss/v2 v2\n\tgolang.org/x/sys v0 // indirect\n)\n"
	reqs := DirectRequires(gomod)
	if strings.Join(reqs, " ") != "x.org/single modernc.org/sqlite charm.land/lipgloss/v2" {
		t.Fatalf("requires: %q", reqs)
	}
	bad := CheckRequires(reqs, allow)
	if len(bad) != 1 || !strings.Contains(bad[0], "x.org/single") || !strings.Contains(bad[0], "AGENTS.md") {
		t.Fatalf("requires check: %q", bad)
	}
	imports := map[string][]string{
		"apps/cli/internal/surface/tui/chat": {"charm.land/lipgloss/v2", "fmt"},
		"apps/cli/internal/data/store":       {"modernc.org/sqlite"},
		"apps/cli/internal/surface/tuix":     {"charm.land/lipgloss/v2/table"},
	}
	bad = CheckImports(imports, allow)
	if len(bad) != 1 || !strings.HasPrefix(bad[0], "apps/cli/internal/surface/tuix imports charm.land/lipgloss/v2/table") {
		t.Fatalf("imports check: %q", bad)
	}
}

func TestCheckChangelog(t *testing.T) {
	t.Parallel()
	if err := CheckChangelog([]string{"M\tapps/x.go", "A\tchanges/TK-1.md"}, "feat/x"); err != nil {
		t.Fatal(err)
	}
	err := CheckChangelog([]string{"M\tCHANGELOG.md"}, "feat/x")
	if err == nil || !strings.Contains(err.Error(), "changes/<id>.md") {
		t.Fatalf("want a fragment hint, got %v", err)
	}
	if err := CheckChangelog([]string{"M\tCHANGELOG.md", "D\tchanges/TK-1.md"}, "feat/x"); err != nil {
		t.Fatalf("a release compiles fragments: %v", err)
	}
	if err := CheckChangelog([]string{"M\tCHANGELOG.md"}, "release/v1.2"); err != nil {
		t.Fatalf("release branch: %v", err)
	}
	if err := CheckChangelog([]string{"M\tCHANGELOG.md", "D\tchanges/README.md"}, "feat/x"); err == nil {
		t.Fatal("deleting the README is no release")
	}
}

func TestCoverage(t *testing.T) {
	t.Parallel()
	profile := "mode: atomic\n" +
		module + "/a/x.go:1.1,2.1 3 1\n" +
		module + "/a/x.go:3.1,4.1 1 0\n" +
		module + "/a/x.go:3.1,4.1 1 2\n" + // the same block from a second test binary
		module + "/b/y.go:1.1,2.1 1 0\n"
	got, err := PackageCoverage(profile)
	if err != nil {
		t.Fatal(err)
	}
	if got["a"] != 100 || got["b"] != 0 || len(got) != 2 {
		t.Fatalf("coverage: %v", got)
	}
	if _, err := PackageCoverage("x.go:1.1,2.1 one 1\n"); err == nil {
		t.Error("bad line: want an error")
	}
	base := ParseBaseline(FormatBaseline(map[string]float64{"a": 100, "b": 0.4, "gone": 50}))
	if bad := CheckCoverage(base, got); len(bad) != 0 {
		t.Fatalf("within slack: %q", bad)
	}
	base["b"] = 0.6
	bad := CheckCoverage(base, got)
	if len(bad) != 1 || !strings.HasPrefix(bad[0], "b: coverage 0.0% is below its baseline 0.6%") {
		t.Fatalf("drop: %q", bad)
	}
	raised := Raise(map[string]float64{"a": 50, "b": 10}, map[string]float64{"a": 66.67, "b": 5, "c": 1})
	if raised["a"] != 66.6 || raised["b"] != 10 || raised["c"] != 1 {
		t.Fatalf("raise: %v", raised)
	}
}

// TestSyncShared runs the real check from the repo root: a clean checkout has no drift.
func TestSyncShared(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go run ./tools/sync-shared")
	}
	t.Chdir("../..")
	if out, _ := cmd("git", "status", "--porcelain", "--", "skills"); strings.TrimSpace(out) != "" {
		t.Skip("skills/ has local changes")
	}
	if err := syncShared(); err != nil {
		t.Fatal(err)
	}
}

func TestRunUsage(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{nil, {"nope"}, {"coverage"}, {"coverage", "-update"}} {
		if err := run(args); err == nil {
			t.Errorf("%q: want an error", args)
		}
	}
}

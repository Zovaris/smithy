// Command rules turns the repo rules in AGENTS.md and CONTRIBUTING.md into checks CI runs.
//
//	go run ./tools/rules deps                  direct requires are allowlisted; scoped ones stay in scope
//	go run ./tools/rules changelog [base]      a pull request never edits CHANGELOG.md (base: $CHANGES_BASE)
//	go run ./tools/rules sync                  go run ./tools/sync-shared leaves no diff
//	go run ./tools/rules coverage [-update] cover.out
//	                                           no package drops more than 0.5 points below its baseline
package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"sort"
	"strconv"
	"strings"
)

const (
	module        = "github.com/Zovaris/smithy"
	allowFile     = "tools/rules/allow.txt"
	coverageFile  = "tools/rules/cover-baseline.txt"
	coverageSlack = 0.5
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "rules:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: rules deps | changelog [base] | sync | coverage [-update] cover.out")
	}
	switch args[0] {
	case "deps":
		return deps()
	case "changelog":
		base := os.Getenv("CHANGES_BASE")
		if len(args) > 1 {
			base = args[1]
		}
		return changelog(base, os.Getenv("GITHUB_HEAD_REF"))
	case "sync":
		return syncShared()
	case "coverage":
		update := len(args) > 1 && args[1] == "-update"
		if update {
			args = args[1:]
		}
		if len(args) < 2 {
			return errors.New("usage: rules coverage [-update] cover.out")
		}
		return coverage(args[1], update)
	}
	return fmt.Errorf("unknown command %q", args[0])
}

func cmd(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).Output()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		err = fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, ee.Stderr)
	}
	return string(out), err
}

// ---- deps ----

// Allow is one allowlist line: a module and the directories (relative to the repo) that may import it.
type Allow struct {
	Module string
	Scope  []string // nil: anywhere
}

func ParseAllow(text string) (map[string]Allow, error) {
	out := map[string]Allow{}
	for i, l := range strings.Split(text, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		f := strings.Fields(l)
		if len(f) < 3 {
			return nil, fmt.Errorf("%s:%d: want: module scope reason", allowFile, i+1)
		}
		a := Allow{Module: f[0]}
		if f[1] != "*" {
			a.Scope = strings.Split(f[1], ",")
		}
		out[a.Module] = a
	}
	return out, nil
}

// DirectRequires lists go.mod's requirements not marked // indirect.
func DirectRequires(gomod string) []string {
	var out []string
	block := false
	for _, l := range strings.Split(gomod, "\n") {
		l = strings.TrimSpace(l)
		switch {
		case l == "require (":
			block = true
			continue
		case block && l == ")":
			block = false
			continue
		case strings.HasPrefix(l, "require "):
			l = strings.TrimPrefix(l, "require ")
		case !block:
			continue
		}
		if l == "" || strings.HasPrefix(l, "//") || strings.Contains(l, "// indirect") {
			continue
		}
		out = append(out, strings.Fields(l)[0])
	}
	return out
}

// CheckRequires fails for each direct requirement the allowlist lacks.
func CheckRequires(reqs []string, allow map[string]Allow) []string {
	var bad []string
	for _, r := range reqs {
		if _, ok := allow[r]; !ok {
			bad = append(bad, fmt.Sprintf("go.mod requires %s, which is not in %s: smithy is Go standard library only except the dependencies AGENTS.md lists; a new one needs an ADR and an allowlist line", r, allowFile))
		}
	}
	return bad
}

// CheckImports fails for each package (repo-relative dir) importing a scoped module outside its scope.
// imports maps package dir to imported paths.
func CheckImports(imports map[string][]string, allow map[string]Allow) []string {
	var bad []string
	dirs := make([]string, 0, len(imports))
	for d := range imports {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)
	for _, d := range dirs {
		for _, imp := range imports[d] {
			for _, a := range allow {
				if a.Scope == nil || (imp != a.Module && !strings.HasPrefix(imp, a.Module+"/")) {
					continue
				}
				if !inScope(d, a.Scope) {
					bad = append(bad, fmt.Sprintf("%s imports %s, allowed only in %s (AGENTS.md, %s)", d, imp, strings.Join(a.Scope, ", "), allowFile))
				}
			}
		}
	}
	return bad
}

func inScope(dir string, scope []string) bool {
	for _, s := range scope {
		if dir == s || strings.HasPrefix(dir, s+"/") {
			return true
		}
	}
	return false
}

func deps() error {
	b, err := os.ReadFile(allowFile)
	if err != nil {
		return err
	}
	allow, err := ParseAllow(string(b))
	if err != nil {
		return err
	}
	gomod, err := os.ReadFile("go.mod")
	if err != nil {
		return err
	}
	bad := CheckRequires(DirectRequires(string(gomod)), allow)
	out, err := cmd("go", "list", "-f", `{{$p := .ImportPath}}{{range .Imports}}{{$p}} {{.}}
{{end}}{{range .TestImports}}{{$p}} {{.}}
{{end}}{{range .XTestImports}}{{$p}} {{.}}
{{end}}`, "./...")
	if err != nil {
		return err
	}
	imports := map[string][]string{}
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		if len(f) != 2 {
			continue
		}
		d := strings.TrimPrefix(strings.TrimPrefix(f[0], module), "/")
		imports[d] = append(imports[d], f[1])
	}
	bad = append(bad, CheckImports(imports, allow)...)
	return failures(bad)
}

func failures(bad []string) error {
	if len(bad) == 0 {
		return nil
	}
	return errors.New(strings.Join(bad, "\n"))
}

// ---- changelog ----

// CheckChangelog fails when changed files include CHANGELOG.md outside a release, which compiles
// fragments (deletes them from changes/) or comes from a release/* branch.
func CheckChangelog(changed []string, headRef string) error {
	edited, release := false, strings.HasPrefix(headRef, "release/")
	for _, f := range changed {
		st, name, _ := strings.Cut(f, "\t")
		if name == "CHANGELOG.md" {
			edited = true
		}
		if st == "D" && strings.HasPrefix(name, "changes/") && name != "changes/README.md" {
			release = true
		}
	}
	if edited && !release {
		return errors.New("CHANGELOG.md is edited: a pull request adds a fragment changes/<id>.md instead and a release compiles it (AGENTS.md, changes/README.md)")
	}
	return nil
}

func changelog(base, headRef string) error {
	if base == "" {
		return nil
	}
	out, err := cmd("git", "diff", "--name-status", "--no-renames", base+"...HEAD")
	if err != nil {
		if out, err = cmd("git", "diff", "--name-status", "--no-renames", base, "HEAD"); err != nil {
			return err
		}
	}
	return CheckChangelog(strings.Split(strings.TrimSpace(out), "\n"), headRef)
}

// ---- sync ----

func syncShared() error {
	if _, err := cmd("go", "run", "./tools/sync-shared"); err != nil {
		return err
	}
	out, err := cmd("git", "status", "--porcelain", "--", "skills")
	if err != nil {
		return err
	}
	if strings.TrimSpace(out) != "" {
		diff, _ := cmd("git", "diff", "--stat", "--", "skills")
		return fmt.Errorf("go run ./tools/sync-shared changed skill copies: edit tools/launcher/ then run it and commit the result (AGENTS.md)\n%s%s", out, diff)
	}
	return nil
}

// ---- coverage ----

// PackageCoverage reads a Go cover profile and returns statement coverage (percent) per package.
func PackageCoverage(profile string) (map[string]float64, error) {
	// A block can repeat (one line per test binary that compiled it): count it once, hit if any hit.
	seen := map[string]bool{}
	total, covered := map[string]int{}, map[string]int{}
	sc := bufio.NewScanner(strings.NewReader(profile))
	for sc.Scan() {
		l := sc.Text()
		if strings.HasPrefix(l, "mode:") || strings.TrimSpace(l) == "" {
			continue
		}
		f := strings.Fields(l)
		if len(f) != 3 {
			return nil, fmt.Errorf("bad profile line %q", l)
		}
		n, err1 := strconv.Atoi(f[1])
		c, err2 := strconv.Atoi(f[2])
		if err1 != nil || err2 != nil {
			return nil, fmt.Errorf("bad profile line %q", l)
		}
		file, _, _ := strings.Cut(f[0], ":")
		pkg := strings.TrimPrefix(strings.TrimPrefix(path.Dir(file), module), "/")
		if !seen[f[0]] {
			total[pkg] += n
		}
		if c > 0 && !seen[f[0]+" hit"] {
			covered[pkg] += n
			seen[f[0]+" hit"] = true
		}
		seen[f[0]] = true
	}
	out := map[string]float64{}
	for p, t := range total {
		if t > 0 {
			out[p] = float64(covered[p]) * 100 / float64(t)
		}
	}
	return out, sc.Err()
}

func ParseBaseline(text string) map[string]float64 {
	out := map[string]float64{}
	for _, l := range strings.Split(text, "\n") {
		f := strings.Fields(l)
		if len(f) != 2 || strings.HasPrefix(l, "#") {
			continue
		}
		if v, err := strconv.ParseFloat(f[1], 64); err == nil {
			out[f[0]] = v
		}
	}
	return out
}

func FormatBaseline(b map[string]float64) string {
	keys := make([]string, 0, len(b))
	for k := range b {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var s strings.Builder
	s.WriteString("# Per-package Go statement coverage (percent), the floor CI holds: a package may drop at most 0.5 points.\n")
	s.WriteString("# Raise it after coverage rises: go test -coverprofile=cover.out ./... && go run ./tools/rules coverage -update cover.out\n")
	for _, k := range keys {
		fmt.Fprintf(&s, "%s %.1f\n", k, b[k])
	}
	return s.String()
}

// CheckCoverage lists packages more than coverageSlack points below their baseline. A package
// with no statements in the profile (deleted, or no longer tested) is not checked.
func CheckCoverage(base, got map[string]float64) []string {
	var bad []string
	for p, want := range base {
		have, ok := got[p]
		if ok && have < want-coverageSlack {
			bad = append(bad, fmt.Sprintf("%s: coverage %.1f%% is below its baseline %.1f%% by more than %.1f points: add tests (baseline in %s)", p, have, want, coverageSlack, coverageFile))
		}
	}
	sort.Strings(bad)
	return bad
}

// Raise returns the baseline with every package at max(baseline, current), new packages added.
func Raise(base, got map[string]float64) map[string]float64 {
	out := map[string]float64{}
	for p, v := range base {
		out[p] = v
	}
	for p, v := range got {
		v = float64(int(v*10)) / 10 // round down, so a rerun at the same coverage never fails
		if v > out[p] {
			out[p] = v
		}
	}
	return out
}

func coverage(profile string, update bool) error {
	b, err := os.ReadFile(profile)
	if err != nil {
		return err
	}
	got, err := PackageCoverage(string(b))
	if err != nil {
		return err
	}
	baseText, err := os.ReadFile(coverageFile)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	base := ParseBaseline(string(baseText))
	if update {
		return os.WriteFile(coverageFile, []byte(FormatBaseline(Raise(base, got))), 0o644)
	}
	return failures(CheckCoverage(base, got))
}

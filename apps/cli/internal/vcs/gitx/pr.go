package gitx

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx"
)

const prUsage = `Pull requests that follow the repo's PR template.
  smithy pr template                        print the template path(s), or a line starting 'none:' when the repo has none
  smithy pr create --base <b> --title "<t>" --body-file <f> [--draft]
                                            open the PR for the current branch, or print the open one;
                                            without gh or GH_TOKEN, push and print the compare URL;
                                            exit 3 when origin is not a GitHub remote (no PR opened,
                                            branch not pushed)
  smithy pr merge <pr> [--rebase|--merge|--squash]
                                            merge a PR (default --merge) with gh or the GitHub API;
                                            refused (exit 1) unless its checks are green as smithy
                                            verify reads them: no checks, only skipped ones, a missing
                                            required check or a push under 90s old is not green;
                                            in a bot's session the tool merge does this instead
With a template, the body must keep every heading of the template (fill them, write "N/A" when
one doesn't apply). The title follows the commit style (smithy commit check).`

var headingRe = regexp.MustCompile(`^#{1,4} `)

// Templates lists the PR template files of the repo at top, first the single-file ones.
func Templates(top string) []string {
	var out []string
	var seen []os.FileInfo
	for _, f := range []string{".github/pull_request_template.md", ".github/PULL_REQUEST_TEMPLATE.md", "docs/pull_request_template.md",
		"docs/PULL_REQUEST_TEMPLATE.md", "pull_request_template.md", "PULL_REQUEST_TEMPLATE.md"} {
		p := filepath.Join(top, f)
		fi, err := os.Stat(p)
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		dup := false
		for _, s := range seen {
			if os.SameFile(s, fi) {
				dup = true
			}
		}
		if dup {
			continue
		}
		seen = append(seen, fi)
		out = append(out, p)
	}
	m, _ := filepath.Glob(filepath.Join(top, ".github", "PULL_REQUEST_TEMPLATE", "*.md"))
	sort.Strings(m)
	return append(out, m...)
}

// MissingHeadings returns the template's headings (#..#### lines) that body lacks as whole lines.
func MissingHeadings(template, body string) []string {
	have := map[string]bool{}
	for _, l := range strings.Split(body, "\n") {
		have[l] = true
	}
	var miss []string
	for _, h := range strings.Split(template, "\n") {
		if headingRe.MatchString(h) && !have[h] {
			miss = append(miss, h)
		}
	}
	return miss
}

// PRMain runs `smithy pr` and returns the exit code.
func PRMain(args []string) int {
	const p = "smithy pr"
	wd, _ := os.Getwd()
	top := ghx.RepoRoot(wd)
	if top == "" {
		return die(p, "not a git repo")
	}
	for _, a := range args {
		if a == "-h" || a == "--help" {
			fmt.Println(prUsage)
			return 0
		}
	}
	if len(args) > 0 && args[0] == "merge" {
		return prMerge(args[1:])
	}
	if len(args) == 0 || (args[0] != "template" && args[0] != "create") {
		fmt.Println(prUsage)
		return 2
	}
	if args[0] == "template" {
		t := Templates(top)
		if len(t) == 0 {
			fmt.Println("none: no PR template in this repo; write what and why, tests, commands run")
			return 0
		}
		fmt.Println(strings.Join(t, "\n"))
		return 0
	}
	const use = `usage: smithy pr create --base <b> --title "<t>" --body-file <f> [--draft]`
	var base, title, body string
	draft := false
	rest := args[1:]
	for len(rest) > 0 {
		switch rest[0] {
		case "--base", "--title", "--body-file":
			if len(rest) < 2 {
				die(p, use)
				return 2
			}
			switch rest[0] {
			case "--base":
				base = rest[1]
			case "--title":
				title = rest[1]
			default:
				body = rest[1]
			}
			rest = rest[2:]
		case "--draft":
			draft = true
			rest = rest[1:]
		default:
			die(p, "unknown option %s", rest[0])
			return 2
		}
	}
	if fi, err := os.Stat(body); base == "" || title == "" || err != nil || !fi.Mode().IsRegular() {
		die(p, use)
		return 2
	}
	if okGH, origin := ghx.OriginIsGitHub(); !okGH && origin != "" {
		fmt.Fprintf(os.Stderr, "smithy pr: no PR opened: origin (%s) is not a GitHub remote. Push the branch and open the review in that forge by hand, or stop at the branch.\n", origin)
		return 3
	}
	branch := git("branch", "--show-current")
	var open []struct {
		URL string `json:"url"`
	}
	if ghx.PRList(branch, "open", &open) == nil && len(open) > 0 && open[0].URL != "" {
		fmt.Println(open[0].URL)
		return 0
	}
	if err := Check(title, detect()); err != nil {
		return die(p, "title doesn't follow the commit style: smithy commit: %s", err)
	}
	if t := Templates(top); len(t) > 0 {
		tb, _ := os.ReadFile(t[0])
		bb, _ := os.ReadFile(body)
		if miss := MissingHeadings(string(tb), string(bb)); len(miss) > 0 {
			rel, _ := filepath.Rel(top, t[0])
			return die(p, "body drops template headings from %s: %s", rel, strings.Join(miss, "|"))
		}
	}
	_, rc := OpenPR(base, branch, title, body, draft)
	return rc
}

// OpenPR pushes branch to origin and opens its pull request, printing the URL (without gh or a
// token, the page that opens it). pushed is false when the push failed and there is no PR.
func OpenPR(base, branch, title, bodyFile string, draft bool) (pushed bool, rc int) {
	const p = "smithy pr"
	// GitHub's "Create a pull request for ..." hint is dropped (the PR URL printed below is the one
	// to use); every other line of the push's output is kept.
	out, err := gitPush(branch)
	os.Stderr.WriteString(withoutPRHint(string(out)))
	if err != nil {
		return false, code(err)
	}
	if ghx.Mode() == "none" {
		repo, err := ghx.RepoName()
		if err != nil {
			return true, die(p, "%s; open the PR on GitHub", err)
		}
		fmt.Fprintf(os.Stderr, "smithy pr: no GitHub CLI and no GH_TOKEN: open the PR from this URL\n")
		fmt.Println(ghx.CompareURL(repo, base, branch))
		return true, 0
	}
	u, err := ghx.PRCreate(base, branch, title, bodyFile, draft)
	if err != nil {
		return true, die(p, "%s", err)
	}
	fmt.Println(u)
	return true, 0
}

func prMerge(args []string) int {
	const p = "smithy pr"
	const use = "usage: smithy pr merge <pr> [--rebase|--merge|--squash]"
	ref, method := "", "merge"
	for _, a := range args {
		switch a {
		case "--rebase", "--merge", "--squash":
			method = strings.TrimPrefix(a, "--")
		default:
			if strings.HasPrefix(a, "-") || ref != "" {
				die(p, use)
				return 2
			}
			ref = a
		}
	}
	if ref == "" {
		die(p, use)
		return 2
	}
	cwd, _ := os.Getwd()
	why, _, unseen := mergeBlock(ref, cwd)
	if why != "" {
		return die(p, "not merging %s: %s", ref, why)
	}
	if unseen != "" { // what nobody saw is not green; a person can look and merge there
		return die(p, "not merging %s: %s. Look at them on GitHub, and merge it there", ref, unseen)
	}
	if err := ghx.PRMerge(ref, method); err != nil {
		return die(p, "%s", err)
	}
	fmt.Println("merged " + ref)
	return 0
}

// MergeBlockUnchecked is mergeBlock for one who merges with a person or a run to answer for it: none
// is true when all that is missing is a check, because the project has none or ci.none is on.
func MergeBlockUnchecked(ref, cwd string) (why string, none bool) {
	why, none, _ = mergeBlock(ref, cwd)
	return why, none
}

// mergeBlock says why a PR must not merge yet ("" when its checks are green): the same rule as
// smithy verify, so no checks, only skipped ones, a required check missing or a push younger
// than Grace is never green. unseen is what could not be read of the checks of one that may merge.
func mergeBlock(ref, cwd string) (why string, none bool, unseen string) {
	var v prView
	if err := ghx.PRView(ref, &v); err != nil {
		return err.Error(), false, ""
	}
	if jqText(v.State) != "OPEN" {
		return "it is " + strings.ToLower(jqText(v.State)), false, ""
	}
	head := jqText(v.HeadRefOid)
	repo := PRRepo(jqText(v.URL))
	required, pushed := Required(repo, v.BaseRefName), PushedAt(cwd, v.HeadRefName, head)
	seen := Evaluate(v.StatusCheckRollup, required)
	ci := WithNoCI(InGrace(seen, pushed, time.Now()).WithUnseen(v.ChecksUnseen), cwd, head)
	none = len(required) == 0 && seen.State == "none" && (NoCI() || !pushed.IsZero() && time.Since(pushed) >= Grace)
	switch {
	case ci.State == "red":
		return "checks red: " + strings.Join(ci.Failed, ","), false, ""
	case !ci.Green():
		return "pending: " + ci.Why, none, ""
	}
	return "", false, ci.Unseen
}

// withoutPRHint drops the remote's "Create a pull request" hint block from git push output.
func withoutPRHint(out string) string {
	var keep []string
	skip := false
	for _, l := range strings.SplitAfter(out, "\n") {
		t := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "remote:"))
		switch {
		case strings.HasPrefix(t, "Create a pull request for"):
			skip = true
			continue
		case skip && strings.HasPrefix(t, "https://"):
			skip = false
			continue
		case skip && t == "":
			continue
		}
		skip = false
		if t == "" && strings.HasPrefix(strings.TrimSpace(l), "remote:") {
			continue
		}
		keep = append(keep, l)
	}
	return strings.Join(keep, "")
}

// PushTimeout caps the push smithy pr create runs; a var so tests can shorten it.
var PushTimeout = 10 * time.Minute

// gitPush pushes branch to origin with its upstream set. It stops at PushTimeout or on Ctrl+C,
// killing git, so a hung remote never holds the command.
func gitPush(branch string) ([]byte, error) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, PushTimeout)
	defer cancel()
	push := exec.CommandContext(ctx, "git", "push", "-q", "-u", "origin", branch) // #nosec G204 -- fixed git push; branch is the current branch name
	push.Stdin = os.Stdin
	push.WaitDelay = time.Second
	out, err := push.CombinedOutput()
	if ctx.Err() != nil {
		return out, fmt.Errorf("git push stopped: %w", ctx.Err())
	}
	return out, err
}

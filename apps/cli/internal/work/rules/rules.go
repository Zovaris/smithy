package rules

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/harness"
	"github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx"
	"github.com/Zovaris/smithy/apps/cli/internal/vcs/gitx"
	"github.com/Zovaris/smithy/apps/cli/internal/work/names"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// Usage is the help text of smithy rules.
const Usage = `usage: smithy rules [--json]
       smithy rules --ci|--hook [--only <id>,...] [--base <branch>] [--yes]
Lists the rules in AGENTS.md, CLAUDE.md and the files they import with @path:
which ones a command can check, with that command, and why the others can't be.
It reads whole sentences, with no model, and finds six kinds: tests, lint,
type check, files nobody may edit, allowed dependencies and signed commits.
  --ci     a workflow that checks pull requests (` + WorkflowPath + `)
  --hook   a pre-push hook (` + HookPath + `); each clone turns it on
  --only   just these rules, by the id the list shows (default: all it can)
  --base   the branch the PR goes to (default: origin's default branch)
With --ci or --hook it shows the files, asks, and opens a PR from a new branch.
Your files, index and git settings stay as they are, and a workflow or hook
that is there is never replaced. Without a terminal it needs --yes. An agent
can list and preview, not approve. Exit 3: origin is not on GitHub.`

type options struct {
	json, ci, hook, yes bool
	only                []string
	base                string
}

var errUsage = errors.New("usage")

func parseArgs(args []string) (options, error) {
	var o options
	for i := 0; i < len(args); i++ {
		switch a := args[i]; a {
		case "--json":
			o.json = true
		case "--ci":
			o.ci = true
		case "--hook":
			o.hook = true
		case "--yes":
			o.yes = true
		case "--only", "--base":
			if i++; i == len(args) {
				return o, errUsage
			}
			if a == "--base" {
				o.base = args[i]
				continue
			}
			for _, id := range strings.Split(args[i], ",") {
				if id = strings.TrimSpace(id); id != "" {
					o.only = append(o.only, id)
				}
			}
		default:
			return o, errUsage
		}
	}
	write := o.ci || o.hook
	if write && o.json || !write && (o.yes || o.base != "" || o.only != nil) {
		return o, errUsage
	}
	return o, nil
}

// Main runs `smithy rules`; tty says whether a person can answer on stdin.
func Main(args []string, stdin io.Reader, tty bool, out, errOut io.Writer) int {
	fail := func(rc int, err error) int {
		fmt.Fprintln(errOut, "smithy rules:", err)
		return rc
	}
	o, err := parseArgs(args)
	if err != nil {
		fmt.Fprintln(errOut, Usage)
		return 2
	}
	wd, _ := os.Getwd()
	root := ghx.RepoRoot(wd)
	if root == "" {
		return fail(1, errors.New("not a git repo"))
	}
	rep := Scan(root)
	if o.json {
		fmt.Fprintln(out, jsonText(rep))
		return 0
	}
	if len(rep.Files) == 0 {
		return fail(1, errors.New("no AGENTS.md or CLAUDE.md at the root of this repo"))
	}
	if !o.ci && !o.hook {
		rep.print(out)
		return 0
	}
	if ok, origin := ghx.OriginIsGitHub(); !ok {
		return fail(3, fmt.Errorf("no PR can be opened: origin (%s) is not a GitHub remote", cmp.Or(origin, "none")))
	}
	p, err := prepare(root, rep, o)
	if err != nil {
		return fail(1, err)
	}
	p.print(out)
	// The yes is the user's: an agent, or what the daemon runs for one, can't give it.
	if v := harness.UnderAgent(); v != "" {
		return fail(1, fmt.Errorf("nothing written: this shell belongs to an agent or to smithy daemon (%s is set); the user runs the command in a terminal of their own", v))
	}
	if !o.yes {
		if !tty {
			return fail(1, errors.New("nothing written: no terminal to ask; run it in one, or pass --yes"))
		}
		fmt.Fprintf(out, "Open a PR into %s with %s? [y/N] ", p.base, text.Plural(len(p.files), "new file", "new files"))
		l, _ := bufio.NewReader(stdin).ReadString('\n')
		if l = strings.ToLower(strings.TrimSpace(l)); l != "y" && l != "yes" {
			fmt.Fprintln(out, "nothing written")
			return 1
		}
	}
	rc, err := p.open()
	if err != nil {
		return fail(1, err)
	}
	return rc
}

func (rep Report) print(w io.Writer) {
	n := 0
	for _, r := range rep.Rules {
		if r.Enforceable {
			n++
		}
	}
	fmt.Fprintf(w, "%s in %s: %d can be checked, %d can't\n", text.Plural(len(rep.Rules), "rule", "rules"), strings.Join(rep.Files, ", "), n, len(rep.Rules)-n)
	if len(rep.Outside) > 0 {
		fmt.Fprintf(w, "not read, outside this repo: %s\n", strings.Join(rep.Outside, ", "))
	}
	if rep.Other > 0 {
		fmt.Fprintf(w, "not listed: %s that read as descriptions\n", text.Plural(rep.Other, "sentence", "sentences"))
	}
	perCommit := false
	for _, yes := range []bool{true, false} {
		if yes && n > 0 {
			fmt.Fprint(w, "\nCan be checked\n")
		} else if !yes && n < len(rep.Rules) {
			fmt.Fprint(w, "\nCan't be checked\n")
		}
		for _, r := range rep.Rules {
			if r.Enforceable != yes {
				continue
			}
			fmt.Fprintf(w, "  %s  “%s”\n", r.ID, r.Text)
			if !yes {
				fmt.Fprintf(w, "      why: %s\n", r.Reason)
			}
			for _, c := range r.Checks {
				perCommit = perCommit || c.perCommit()
				fmt.Fprintf(w, "      %s: %s\n", c.Kind, c.Command)
				if c.Note != "" {
					fmt.Fprintf(w, "      note: %s\n", c.Note)
				}
				if c.NoCI != "" {
					fmt.Fprintf(w, "      hook only: %s\n", c.NoCI)
				}
			}
		}
	}
	if perCommit {
		fmt.Fprint(w, "\n$commits: what a push or pull request adds; $heads: where it ends.\n")
	}
	if n > 0 {
		fmt.Fprint(w, "\nNothing is enforced yet. smithy rules --ci, --hook or both shows the files and asks\nbefore it opens a PR; --only <id>,... picks rules.\n")
	}
}

type file struct{ path, mode, text string }

// proposal is what the user says yes to.
type proposal struct {
	root, base, baseSHA, branch, title, body string
	files                                    []file
	sign                                     bool
	left                                     []string // checks the workflow leaves out, and why
}

// prepare picks the rules and builds the files, refusing anything that would replace, switch off or
// disagree with what the repo has. It writes nothing but the fetched remote-tracking branch.
func prepare(root string, rep Report, o options) (*proposal, error) {
	picked, err := pick(rep, o)
	if err != nil {
		return nil, err
	}
	p := &proposal{root: root, base: o.base}
	r := open(root)
	all := jobs(picked)
	forCI := slices.DeleteFunc(slices.Clone(all), func(j job) bool { return j.NoCI != "" })
	if o.ci && len(forCI) == 0 {
		return nil, errors.New("CI can run none of these checks; try --hook")
	}
	if o.ci {
		p.files = append(p.files, file{WorkflowPath, "100644", r.workflow(forCI)})
		for _, j := range all {
			if j.NoCI != "" {
				p.left = append(p.left, j.title+": "+j.NoCI)
			}
		}
	}
	if o.hook {
		p.files = append(p.files, file{HookPath, "100755", hook(all)})
		if err := otherHooks(root); err != nil {
			return nil, err
		}
	}
	if p.base = cmp.Or(p.base, r.stack["base"]); p.base == "" {
		return nil, errors.New("origin has no default branch smithy can see; pass --base <branch>")
	}
	p.branch = names.Branch("-", "check the repo rules", "chore")
	for _, b := range []string{p.base, p.branch} {
		if !ghx.GitOK(ghx.Exec{}, root, "check-ref-format", "refs/heads/"+b) || strings.HasPrefix(b, "-") {
			return nil, fmt.Errorf("%q is not a branch name", b)
		}
	}
	remote := "refs/remotes/origin/" + p.base
	if _, err := ghx.Run("git", "-C", root, "fetch", "-q", "origin", "+refs/heads/"+p.base+":"+remote); err != nil {
		return nil, fmt.Errorf("fetch %s: %w", p.base, err)
	}
	if p.baseSHA, err = ghx.Run("git", "-C", root, "rev-parse", "--verify", remote+"^{commit}"); err != nil {
		return nil, err
	}
	if err := p.free(); err != nil {
		return nil, err
	}
	if err := p.sameOnBase(all); err != nil {
		return nil, err
	}
	p.sign = slices.ContainsFunc(all, func(j job) bool { return j.Kind == Signed })
	if v, _ := ghx.Git(ghx.Exec{}, root, "config", "--type=bool", "commit.gpgsign"); v == "true" {
		p.sign = true
	}
	p.title = gitx.Subject("ci", "👷", "check the rules agents are given")
	p.body = prBody(root, picked, p, o)
	return p, nil
}

func pick(rep Report, o options) ([]Rule, error) {
	var out []Rule
	for _, r := range rep.Rules {
		if o.only != nil && !slices.Contains(o.only, r.ID) {
			continue
		}
		if o.only != nil && !r.Enforceable {
			return nil, fmt.Errorf("%s can't be checked: %s", r.ID, r.Reason)
		}
		if o.only != nil && !o.hook && slices.ContainsFunc(r.Checks, func(c Check) bool { return c.NoCI != "" }) {
			return nil, fmt.Errorf("%s can't be checked in CI; use --hook", r.ID)
		}
		if r.Enforceable {
			out = append(out, r)
		}
	}
	for _, id := range o.only {
		if !slices.ContainsFunc(out, func(r Rule) bool { return r.ID == id }) {
			return nil, fmt.Errorf("no rule %q; smithy rules lists them", id)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("none of these rules can be checked; smithy rules says why")
	}
	return out, nil
}

// otherHooks refuses when the repo or this clone has hooks that core.hooksPath .githooks would
// switch off.
func otherHooks(root string) error {
	const stop = "smithy leaves it as it is; use --ci, or add the checks there yourself"
	if v, _ := ghx.Git(ghx.Exec{}, root, "config", "core.hooksPath"); v != "" && strings.TrimSuffix(v, "/") != HookDir {
		return fmt.Errorf("git runs the hooks in %s here (core.hooksPath), and one pre-push hook can't be in two places: %s", v, stop)
	} else if v != "" {
		return nil // .githooks is on already; an existing pre-push there is refused with the files
	}
	for _, f := range []string{".husky", "lefthook.yml", "lefthook.yaml", ".lefthook.yml", ".lefthook.yaml", ".pre-commit-config.yaml"} {
		if _, err := os.Lstat(filepath.Join(root, f)); err == nil {
			return fmt.Errorf("this repo manages its hooks with %s: %s", f, stop)
		}
	}
	dir, err := ghx.Git(ghx.Exec{}, root, "rev-parse", "--path-format=absolute", "--git-path", "hooks")
	if err != nil {
		return err
	}
	entries, _ := os.ReadDir(dir) // no hooks folder: no hooks
	for _, e := range entries {
		if fi, err := os.Stat(filepath.Join(dir, e.Name())); err == nil && fi.Mode().IsRegular() && fi.Mode()&0o111 != 0 && !strings.HasSuffix(e.Name(), ".sample") {
			return fmt.Errorf("this clone has the hook %s, which %s would switch off: %s", filepath.Join(dir, e.Name()), hookOn, stop)
		}
	}
	return nil
}

// free checks that neither the files nor the branch exist, here or on origin.
func (p *proposal) free() error {
	for _, f := range p.files {
		if _, err := os.Lstat(filepath.Join(p.root, f.path)); err == nil {
			return fmt.Errorf("%s already exists; smithy never replaces it", f.path)
		}
		if ghx.GitOK(ghx.Exec{}, p.root, "cat-file", "-e", p.baseSHA+":"+f.path) {
			return fmt.Errorf("%s already exists on %s; smithy never replaces it", f.path, p.base)
		}
	}
	if ghx.GitOK(ghx.Exec{}, p.root, "show-ref", "--verify", "-q", "refs/heads/"+p.branch) {
		return fmt.Errorf("the branch %s already exists here; delete or rename it first", p.branch)
	}
	out, err := ghx.Run("git", "-C", p.root, "ls-remote", "--heads", "origin", "refs/heads/"+p.branch)
	if err != nil {
		return err
	}
	if out != "" {
		return fmt.Errorf("the branch %s already exists on origin, maybe with an open PR from an earlier run", p.branch)
	}
	return nil
}

// sameOnBase refuses when a file the checks were read from is different on the PR's base, where the
// rule or its command may not exist.
func (p *proposal) sameOnBase(js []job) error {
	var from []string
	for _, j := range js {
		from = append(from, j.from...)
	}
	slices.Sort(from)
	for _, f := range slices.Compact(from) {
		here, err := ghx.Git(ghx.Exec{}, p.root, "hash-object", "--path", f, "--", f)
		if err != nil {
			return fmt.Errorf("hash %s: %w", f, err)
		}
		if there, err := ghx.Git(ghx.Exec{}, p.root, "rev-parse", "--verify", "-q", p.baseSHA+":"+f); err != nil || there != here {
			return fmt.Errorf("%s is not the same on origin/%s, and the checks were read from this copy: merge it first, or run this from an up-to-date %s", f, p.base, p.base)
		}
	}
	return nil
}

func (p *proposal) print(w io.Writer) {
	for _, f := range p.files {
		kind := "new file"
		if f.mode == "100755" {
			kind = "new file, executable"
		}
		fmt.Fprintf(w, "--- %s (%s)\n%s\n", f.path, kind, f.text)
	}
	for _, l := range p.left {
		fmt.Fprintln(w, "not in the workflow:", l)
	}
	fmt.Fprintf(w, "Branch %s from origin/%s, PR title: %s\n", p.branch, p.base, p.title)
}

var ticks = regexp.MustCompile("`{3,}")

// prBody writes the PR text. Rule text goes in a code block longer than any backtick run in it, so
// a mention or "closes #1" in it does nothing.
func prBody(root string, rs []Rule, p *proposal, o options) string {
	var quoted, list strings.Builder
	fence := "```"
	for _, r := range rs {
		fmt.Fprintf(&quoted, "%s  %s\n", r.ID, r.Text)
		for _, m := range ticks.FindAllString(r.Text, -1) {
			if len(m) >= len(fence) {
				fence = m + "`"
			}
		}
	}
	for _, f := range p.files {
		fmt.Fprintf(&list, "- Adds `%s`.\n", f.path)
	}
	for _, l := range p.left {
		fmt.Fprintf(&list, "- Not in the workflow: %s.\n", l)
	}
	body := "## Why\n\nThese rules for agents can be checked by a command, so a check holds them instead of a reminder:\n\n" +
		fence + "text\n" + quoted.String() + fence + "\n\n## What changed\n\n" + list.String()
	if o.ci {
		body += "- The workflow runs on pull requests with a read-only token and no secrets. To make it block a merge, add the `rules` check to the branch's required checks.\n"
	}
	if o.hook {
		body += "- The hook checks the commits a push sends. It is off until a clone turns it on:\n\n" + fence + "sh\n" + hookOn + "\n" + fence + "\n\n" +
			"  Test, lint and type check commands run on the files in the working folder. `git push --no-verify` skips the hook.\n"
	}
	body += "\n## Testing\n\n"
	if o.ci {
		body += "The workflow runs on this pull request; see its result below. "
	}
	body += "smithy did not run the commands.\n"
	if t := gitx.Templates(root); len(t) > 0 {
		b, _ := os.ReadFile(t[0])
		for _, h := range gitx.MissingHeadings(string(b), body) {
			body += "\n" + h + "\n\nN/A\n"
		}
	}
	return body
}

// open commits the files on a new branch without touching the checkout (objects and a private
// index only), pushes it and opens the PR. When the push fails the branch is removed again.
func (p *proposal) open() (int, error) {
	tmp, err := os.MkdirTemp("", "smithy-rules-")
	if err != nil {
		return 1, err
	}
	defer os.RemoveAll(tmp)
	git := func(stdin string, args ...string) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), ghx.Timeout)
		defer cancel()
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", p.root}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_INDEX_FILE="+filepath.Join(tmp, "index"))
		cmd.Stdin = strings.NewReader(stdin)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			return "", fmt.Errorf("git %s: %s", args[0], cmp.Or(strings.TrimSpace(stderr.String()), err.Error()))
		}
		return strings.TrimSpace(string(out)), nil
	}
	if _, err := git("", "read-tree", p.baseSHA); err != nil {
		return 1, err
	}
	for _, f := range p.files {
		blob, err := git(f.text, "hash-object", "-w", "--stdin")
		if err != nil {
			return 1, err
		}
		if _, err := git("", "update-index", "--add", "--cacheinfo", f.mode+","+blob+","+f.path); err != nil {
			return 1, err
		}
	}
	tree, err := git("", "write-tree")
	if err != nil {
		return 1, err
	}
	commit := []string{"commit-tree", tree, "-p", p.baseSHA, "-m", p.title}
	if p.sign {
		commit = append(commit, "-S")
	}
	sha, err := git("", commit...)
	if err != nil {
		return 1, err
	}
	bodyFile := filepath.Join(tmp, "body.md")
	if err := os.WriteFile(bodyFile, []byte(p.body), 0o600); err != nil {
		return 1, err
	}
	ref := "refs/heads/" + p.branch
	if _, err := git("", "update-ref", ref, sha, ""); err != nil { // "": the branch must not exist
		return 1, err
	}
	pushed, rc := gitx.OpenPR(p.base, p.branch, p.title, bodyFile, false)
	if !pushed {
		if _, err := git("", "update-ref", "-d", ref, sha); err != nil {
			return rc, err
		}
		return rc, errors.New("the push failed, so nothing changed: the new branch was removed")
	}
	if rc != 0 {
		return rc, fmt.Errorf("the branch %s is on origin, but no PR was opened; open it on GitHub", p.branch)
	}
	return 0, nil
}

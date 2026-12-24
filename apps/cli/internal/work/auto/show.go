package auto

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx"
	"github.com/Zovaris/smithy/apps/cli/internal/vcs/gitx"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
	"github.com/Zovaris/smithy/apps/cli/internal/work/plan"
	"github.com/Zovaris/smithy/apps/cli/internal/work/proof"
	"github.com/Zovaris/smithy/apps/cli/internal/x/lazyre"
)

// MergeMain is the value of auto.merge with which smithy also merges the pull requests of chat ideas
// into the default branch, once their checks pass and what they do was shown.
const MergeMain = "main"

// Show is one pull request of a chat idea on its way to a person: an agent runs what was built and
// says what came out, then it is merged when a person says so, or by itself with auto.merge main.
type Show struct {
	Idea  string   `json:"idea"`
	PR    string   `json:"pr"`
	Title string   `json:"title"`
	Head  string   `json:"head,omitempty"` // the commit that was shown
	Done  bool     `json:"done,omitempty"`
	Tries int      `json:"tries,omitempty"`
	Text  string   `json:"text,omitempty"`  // what the agent says; "" with Done: it could not show it
	Files []string `json:"files,omitempty"` // paths under showDir
	// Tested says the project's tests passed on Head: what a repo without CI (ci.none) is merged on.
	Tested bool      `json:"tested,omitempty"`
	At     time.Time `json:"at,omitzero"`
	Ship   bool      `json:"ship,omitempty"` // a person said to merge Head
	// Anyway says the person who said to merge it had been told that its tests did not pass or run.
	Anyway bool `json:"anyway,omitempty"`
	// Shipped is set once smithy merged it, Stuck is why it could not, as it was told.
	Shipped bool   `json:"shipped,omitempty"`
	Stuck   string `json:"stuck,omitempty"`
}

const (
	showTimeout  = 25 * time.Minute
	maxShowTries = 2
	maxShowText  = 1500
	maxShowFiles = 6
	maxShowBytes = 8 << 20
	// showPatience is how long checks that never turn green are waited for before a person hears of it.
	showPatience = time.Hour
)

var showExts = []string{".png", ".jpg", ".jpeg", ".webp", ".gif", ".mp4", ".webm", ".txt", ".md", ".json", ".log"}

var commitRe = lazyre.Lazy(`^[0-9a-f]{40,64}$`)

//go:embed show.md
var showPrompt string

func showDir() string { return filepath.Join(layout.Home(), "auto", "show") }

// Shown is what was shown of pull request pr, nil when nothing was.
func Shown(pr string) *Show {
	st, err := Load()
	if err != nil {
		return nil
	}
	return st.Shows[pr]
}

// Waiting is what was shown last of idea id and is not merged yet, nil when there is none.
func Waiting(id string) (sh *Show) {
	st, err := Load()
	if err != nil {
		return nil
	}
	for _, x := range st.Shows {
		if x.Idea == id && x.Done && !x.Shipped && (sh == nil || x.At.After(sh.At)) {
			sh = x
		}
	}
	return sh
}

// Untested is why a pull request of a repo without CI is not merged; a person may merge it all the same.
const Untested = "the project's tests were not run on it, or did not pass"

// ErrOutdated: the pull request changed, or was dealt with, since the answer was asked for.
var ErrOutdated = errors.New("that pull request changed since; look at the latest message")

// Ship records a person's yes to merge pull request pr as it was at head.
func Ship(pr, head string) error {
	return update(func(st *State) error {
		sh := st.Shows[pr]
		if sh == nil || !sh.Done || sh.Head != head || sh.Shipped {
			return ErrOutdated
		}
		sh.Anyway = sh.Anyway || sh.Stuck == Untested
		sh.Ship, sh.Stuck, sh.At = true, "", now()
		return nil
	})
}

type pull struct{ idea, at, url, title string }

// pulls are the open pull requests of ideas that end in the default branch. One that a change is being
// built for is left out until the change is in.
func (st *State) pulls() (out []pull) {
	changing, by := map[string]bool{}, map[string]string{}
	for _, i := range st.Ideas {
		for _, p := range i.PRs {
			switch {
			case p.Update == "":
			case p.URL == "":
				changing[p.Update] = true
			case p.URL == p.Update:
				if by[p.URL] < i.At {
					by[p.URL] = i.At
				}
			}
		}
	}
	defer func() {
		out = slices.DeleteFunc(out, func(p pull) bool { return changing[p.url] || by[p.url] > p.at })
	}()
	for _, i := range st.openIdeas() {
		for n, p := range i.PRs {
			if p.URL != "" && !p.Merged && !p.Closed {
				out = append(out, pull{i.ID, i.At, p.URL, i.prTitle(n)})
			}
		}
		for k := range i.Issues {
			x := &i.Issues[k]
			if l := st.launchOf(x); l != nil && l.PR != "" && i.branch(x) == "" && !x.Merged && x.State == "" {
				out = append(out, pull{i.ID, i.At, l.PR, x.Title})
			}
		}
	}
	return out
}

// showWork shows what each finished pull request of an idea does, one at a time beside the loop, and
// merges the ones that may be.
func (sv *Server) showWork(held func() bool) {
	st, err := Load()
	if err != nil {
		return
	}
	ship := config.Get("auto.merge", "manual") == MergeMain
	for _, p := range st.pulls() {
		sh := st.Shows[p.url]
		switch {
		case sh == nil || !sh.Done:
			if sv.showBusy.Load() || held() {
				continue
			}
			if err := sv.sandboxReady(sv.hb.Agent); err != nil {
				sv.logf("serve: %s is not shown: %v", p.url, err)
				continue
			}
			ctx := sv.ctx
			if ctx == nil {
				ctx = context.Background()
			}
			sv.showBusy.Store(true)
			sv.specs.Add(1)
			go func() {
				defer sv.specs.Done()
				defer sv.showBusy.Store(false)
				sv.show(ctx, p)
			}()
		case sh.Shipped || !sh.Ship && (!ship || sh.Text == ""):
		default:
			sv.ship(*sh)
		}
	}
}

func (sv *Server) keepShow(pr string, f func(*Show)) {
	if err := update(func(st *State) error {
		if st.Shows == nil {
			st.Shows = map[string]*Show{}
		}
		sh := st.Shows[pr]
		if sh == nil {
			sh = &Show{PR: pr}
			st.Shows[pr] = sh
		}
		f(sh)
		return nil
	}); err != nil {
		sv.logf("serve: %s: state: %v", pr, err)
	}
}

// showAgain forgets what was shown of pull request pr: it changed.
func (sv *Server) showAgain(pr string) {
	sv.keepShow(pr, func(x *Show) { *x = Show{PR: pr} })
}

// LastShown is the open pull request of idea id that a person saw last, nil when there is none, with its
// branch.
func LastShown(id string) (sh *Show, branch string) {
	if sh = Waiting(id); sh == nil {
		return nil, ""
	}
	var v struct {
		State string `json:"state"`
		Head  string `json:"headRefName"`
	}
	if ghx.PRView(sh.PR, &v) != nil || v.State != "OPEN" || v.Head == "" {
		return nil, ""
	}
	return sh, v.Head
}

// WasShown reports whether something of idea id was shown, merged or not.
func WasShown(id string) bool {
	st, err := Load()
	if err != nil {
		return false
	}
	for _, x := range st.Shows {
		if x.Idea == id && x.Done {
			return true
		}
	}
	return false
}

// ship merges a pull request that is open, unchanged since it was shown and green.
func (sv *Server) ship(sh Show) {
	state, head, err := sv.pullHead(sh.PR)
	if err != nil || state != "OPEN" {
		return // tried again next cycle; a merge or a close is seen elsewhere
	}
	if head != sh.Head { // what was shown, and said yes to, is not what is there
		sv.keepShow(sh.PR, func(x *Show) { *x = Show{Idea: sh.Idea, PR: sh.PR, Title: sh.Title} })
		return
	}
	why := sv.mergeBlock(sh.PR, sv.Opt.Cwd)
	if strings.HasPrefix(why, "pending") && !gitx.NoCI() && now().Sub(sh.At) < showPatience {
		return
	}
	if strings.HasPrefix(why, "pending") && gitx.NoCI() {
		if why = Untested; sh.Tested || sh.Ship && sh.Anyway {
			why = ""
		}
	}
	if why == "" {
		if err := sv.merge(sh.PR); err != nil {
			why = err.Error()
		}
	}
	if why = Clean(proof.Redact(why)); why == "" {
		sv.keepShow(sh.PR, func(x *Show) { x.Shipped, x.Stuck = true, "" })
		sv.logf("merged %s", sh.PR)
		sv.followMain()
		_ = events.Append(events.Event{Kind: "idea_shipped", ID: sh.Idea, PR: sh.PR, Detail: sh.Title})
		return
	}
	if sh.Stuck == "" {
		sv.keepShow(sh.PR, func(x *Show) { x.Stuck = why })
		_ = events.Append(events.Event{Kind: "idea_unshipped", ID: sh.Idea, PR: sh.PR, Detail: why})
	}
}

// followMain brings the project folder up to what was merged, when it is on the default branch: the
// next plan reads it. It never overwrites a change there.
func (sv *Server) followMain() {
	base, err := defaultBranch(sv.Opt.Cwd)
	if err != nil {
		return
	}
	if on, err := ghx.Git(ghx.Exec{}, sv.Opt.Cwd, "rev-parse", "--abbrev-ref", "HEAD"); err != nil || strings.TrimSpace(on) != base {
		return
	}
	if _, err := ghx.Git(ghx.Exec{}, sv.Opt.Cwd, "pull", "-q", "--ff-only", "origin", base); err != nil {
		sv.logf("serve: %s was not updated after the merge: %v", sv.Opt.Cwd, err)
	}
}

// pullHead is a pull request's state and the commit at its head.
func pullHead(pr string) (state, head string, err error) {
	var v struct {
		State string `json:"state"`
		Head  string `json:"headRefOid"`
		Fork  bool   `json:"isCrossRepository"`
	}
	if err = ghx.PRView(pr, &v); err == nil && v.Fork {
		err = errors.New(pr + " comes from a fork, which no task of smithy does")
	}
	return v.State, v.Head, err
}

func mergePR(pr string) error { return ghx.PRMerge(pr, "merge") }

func (sv *Server) show(ctx context.Context, p pull) {
	state, head, err := sv.pullHead(p.url)
	if err != nil || state != "OPEN" {
		return
	}
	tries := 0
	sv.keepShow(p.url, func(x *Show) {
		x.Tries++
		x.Idea, x.Title, tries = p.idea, p.title, x.Tries
	})
	said, files, tested := "", []string(nil), false
	if tries <= maxShowTries { // more: runs that a crash cut
		sv.logf("showing %s", p.url)
		said, files, tested, err = sv.runShow(ctx, p, head)
		if ctx.Err() != nil {
			sv.keepShow(p.url, func(x *Show) { x.Tries-- })
			return
		}
		if err != nil {
			sv.logf("serve: %s could not be shown: %v", p.url, err)
			if tries < maxShowTries {
				return
			}
		}
	}
	sv.keepShow(p.url, func(x *Show) {
		x.Done, x.Head, x.Text, x.Files, x.Tested, x.At = true, head, said, files, tested, now()
	})
	_ = events.Append(events.Event{Kind: "idea_show", ID: p.idea, PR: p.url, Detail: head})
}

// showAgent runs an unattended agent on a checkout of the pull request and reads what it left.
func (sv *Server) showAgent(ctx context.Context, p pull, head string) (said string, files []string, tested bool, err error) {
	exe, err := sv.exe()
	if err != nil {
		return "", nil, false, err
	}
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	nonce := hex.EncodeToString(b)
	dir := filepath.Join(showDir(), nonce)
	sweepShows(now())
	for _, d := range []string{"files", "work"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o700); err != nil {
			return "", nil, false, err
		}
	}
	tree := filepath.Join(dir, "tree")
	git := func(ctx context.Context, args ...string) error {
		out, err := exec.CommandContext(ctx, "git", append([]string{"-C", sv.Opt.Cwd}, args...)...).CombinedOutput()
		if err != nil {
			return fmt.Errorf("git %s: %w: %s", args[0], err, Clean(string(out)))
		}
		return nil
	}
	if !commitRe.MatchString(head) {
		return "", nil, false, errors.New("the pull request has no commit")
	}
	if err := git(ctx, "fetch", "-q", "origin", head); err != nil {
		return "", nil, false, err
	}
	if err := git(ctx, "worktree", "add", "-q", "--detach", tree, head); err != nil {
		return "", nil, false, err
	}
	defer func() {
		_ = git(context.WithoutCancel(ctx), "worktree", "remove", "--force", tree)
		_ = os.RemoveAll(filepath.Join(dir, "work"))
	}()
	prompt := filepath.Join(dir, "work", "prompt.md")
	text := strings.NewReplacer("{{title}}", Clean(p.title), "{{pr}}", p.url, "{{dir}}", dir, "{{nonce}}", nonce, "{{smithy}}", exe).Replace(showPrompt)
	if err := os.WriteFile(prompt, []byte(text), 0o600); err != nil {
		return "", nil, false, err
	}
	ctx, cancel := context.WithTimeout(ctx, showTimeout+time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "agent", "--profile", "auto", "--timeout", strconv.Itoa(int(showTimeout.Minutes())), "--cwd", tree, prompt)
	cmd.Dir, cmd.Env = tree, append(agents.Scrub(os.Environ()), agents.ShowEnv+"="+dir)
	if sv.hb.Agent != "custom" {
		cmd.Env = append(cmd.Env, "AGENT_CLI="+sv.hb.Agent)
	}
	cmd.Cancel = func() error {
		if cmd.Process.Signal(syscall.SIGTERM) != nil {
			return cmd.Process.Kill()
		}
		return nil
	}
	cmd.WaitDelay = 10 * time.Second
	out, errOut := tail{n: maxSpecOutput}, tail{n: 4 << 10}
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		return "", nil, false, RunError(err, errOut.String(), out.String())
	}
	if said, err = showText(out.String(), nonce); err != nil {
		return "", nil, false, err
	}
	return said, showFiles(filepath.Join(dir, "files")), gitx.ReceiptPasses(tree, head) || untestable(tree) && untestable(sv.Opt.Cwd), nil
}

// untestable reports whether the project at dir has neither a test command nor a test file, a page of
// plain HTML for example: then what was shown is all the proof there can be.
func untestable(dir string) bool {
	for _, l := range plan.Stack(dir) {
		if (l.Key == "test" || l.Key == "single" || l.Key == "e2e") && l.Value != "" {
			return false
		}
	}
	files, err := ghx.Git(ghx.Exec{}, dir, "ls-files")
	if err != nil {
		return false
	}
	return !slices.ContainsFunc(strings.Split(files, "\n"), func(f string) bool {
		return plan.IsTestFile(f) || strings.EqualFold(filepath.Base(f), "Makefile")
	})
}

// showText is the message between the last pair of markers.
func showText(out, nonce string) (string, error) {
	at := strings.LastIndex(out, "SHOW-BEGIN-"+nonce)
	if at < 0 {
		return "", errors.New("the agent gave no message")
	}
	s, _, ok := strings.Cut(out[at+len("SHOW-BEGIN-"+nonce):], "SHOW-END-"+nonce)
	if s = strings.TrimSpace(s); !ok || s == "" {
		return "", errors.New("the agent's message is cut")
	}
	if len([]rune(s)) > maxShowText {
		return "", errors.New("the agent's message is too long")
	}
	if why := proof.Secret(s); why != "" {
		return "", fmt.Errorf("the agent's message looks like it carries a secret (%s)", why)
	}
	return s, nil
}

// showFiles are the files in dir that may go to the chat: plain files of a known kind, small enough,
// and none with a secret in its text.
func showFiles(dir string) (out []string) {
	es, _ := os.ReadDir(dir)
	var size int64
	for _, e := range es {
		fi, err := e.Info()
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if err != nil || !fi.Mode().IsRegular() || fi.Size() == 0 || size+fi.Size() > maxShowBytes || len(out) == maxShowFiles || !slices.Contains(showExts, ext) || proof.Secret(e.Name()) != "" {
			continue
		}
		p := filepath.Join(dir, e.Name())
		if slices.Contains([]string{".txt", ".md", ".json", ".log"}, ext) {
			if b, err := os.ReadFile(p); err != nil || proof.Secret(string(b)) != "" {
				continue
			}
		}
		size += fi.Size()
		out = append(out, p)
	}
	return out
}

// sweepShows deletes what was shown over two weeks ago.
func sweepShows(t time.Time) {
	es, _ := os.ReadDir(showDir())
	for _, e := range es {
		if fi, err := e.Info(); err == nil && t.Sub(fi.ModTime()) > 14*24*time.Hour {
			_ = os.RemoveAll(filepath.Join(showDir(), e.Name()))
		}
	}
}

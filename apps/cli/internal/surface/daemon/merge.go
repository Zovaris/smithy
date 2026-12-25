package daemon

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/bots"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/roster"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx"
	"github.com/Zovaris/smithy/apps/cli/internal/vcs/gitx"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
	"github.com/Zovaris/smithy/apps/cli/internal/x/lazyre"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// This file is what a bot may do beyond talking, decided in code: the model it runs on and the merge of
// what it built.

// botModel is the agent, model and effort bot b runs on, all "" for the default ones.
func botModel(b bots.Bot) (agent, model, effort string, err error) {
	if b.Role == "" {
		return b.Model.Agent, b.Model.Model, b.Effort, nil
	}
	r, err := roster.Current()
	if err != nil {
		return "", "", "", err
	}
	e, _, err := roster.Resolve(r, b.Role, roster.Cheap, agents.HarnessInstalled)
	if err != nil {
		return "", "", "", fmt.Errorf("bot %s: no model of the roster has the role %s: %w", b.Name, b.Role, err)
	}
	if effort = b.Effort; effort == "" {
		effort = e.Effort
	}
	return e.Harness, e.CLIModel(), effort, nil
}

// mergesItself reports whether bot name works in auto mode, so it merges and turns its routines on without
// asking: its autonomy, else auto.merge. A bot that
// cannot be read asks.
func mergesItself(name string) bool {
	b, err := bots.Load(name)
	return err == nil && merges(b)
}

func merges(b bots.Bot) bool {
	if b.Autonomy != "" {
		return b.Autonomy == bots.Auto
	}
	return config.Get("auto.merge", "manual") == auto.MergeMain
}

const (
	mergeIt    = "Merge it"
	leaveMerge = "Leave it open"
)

var (
	mergeRe  = lazyre.Lazy(`^https://[a-z0-9.-]+/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+/pull/[0-9]+$`)
	commitRe = lazyre.Lazy(`^[0-9a-f]{40,64}$`)
)

type mergeable struct {
	Title string `json:"title"`
	Head  string `json:"headRefOid"`
	Base  string `json:"baseRefName"`
	Fork  bool   `json:"isCrossRepository"`
}

// The parts of a merge that talk to GitHub, replaced in tests.
var (
	pullView  = func(pr string) (v mergeable, err error) { return v, ghx.PRView(pr, &v) }
	pullBlock = gitx.MergeBlockUnchecked
	pullMerge = func(pr, head string) error { return ghx.PRMergeAt(pr, "merge", head) }
	pullRuns  = gitx.HeadCI
)

// checked is what is known of the checks of a pull request that nothing blocks.
type checked int

const (
	checksPassed checked = iota
	noChecks             // the project has none
	checksUnread         // the GitHub token may not read them
	checksPartly         // it may read some, which passed
)

// blocked says why pull request pr at commit head must not be merged now, "" when it may. A failed or
// unfinished check always blocks; a project that has no checks does not. GitHub says "no checks" too when the
// token may not read them, so they are read a second time in a way that tells the two apart.
func blocked(pr, head, dir string) (why string, seen checked) {
	// The commit has to be here to know when it was pushed, and so whether checks can still appear.
	_, _ = ghx.Git(ghx.Exec{}, dir, "fetch", "-q", "origin", "refs/pull/"+pr[strings.LastIndexByte(pr, '/')+1:]+"/head")
	why, none := pullBlock(pr, dir)
	if why != "" && !none {
		return why, checksPassed
	}
	ci, err := pullRuns(pr, head)
	switch {
	case err != nil:
		return "", checksUnread
	case ci.State == "red":
		return "checks red: " + strings.Join(ci.Failed, ","), checksPassed
	case ci.State == "pending":
		return "pending: " + ci.Why, checksPassed
	case ci.Unseen != "":
		return "", checksPartly
	case none && !ci.Green():
		return "", noChecks
	}
	return "", checksPassed
}

// MergePR is the MCP tool merge of the chat session that holds key. What it returns is for that session
// to act on or to tell the person.
func (sv *Server) MergePR(_ context.Context, key string, q api.MergeReq) (string, error) {
	s, err := sv.chatSession(key)
	if s.Bot == "" { // a thread from before bots were files
		s.Bot = bots.Main
	}
	switch {
	case err != nil:
		return "", err
	case !mergeRe.MatchString(q.PR):
		return "", fmt.Errorf("%w: pr must be the full address of a pull request", errBadRequest)
	}
	v, err := pullView(q.PR)
	if err != nil {
		return "", err
	}
	if v.Fork || !commitRe.MatchString(v.Head) {
		return "", fmt.Errorf("%w: it comes from a fork, and smithy merges only what was built here", errBusDenied)
	}
	why, seen := blocked(q.PR, v.Head, s.Dir)
	if why != "" {
		return "Not merged: " + text.Clean(why) + ". " + map[bool]string{true: "Wait for its checks, or come back with the tool wake and this pull request when they take long, then call merge again.", false: "Fix that first."}[strings.HasPrefix(why, "pending")], nil
	}
	if !sv.byItself(s) || seen == checksUnread || seen == checksPartly {
		b := make([]byte, 6)
		_, _ = rand.Read(b)
		ask := "Merge " + line1(v.Title, 120) + "?\n" + q.PR + "\n"
		said := "Asked with a button in the chat. It is merged only when a person presses it."
		switch seen {
		case noChecks:
			ask += "The project has no checks. "
		case checksUnread:
			ask += "I could not read its checks: look at them on GitHub first. "
			said += " smithy could not read the checks of this pull request: its GitHub token needs read access to Actions and Commit statuses. Tell them."
		case checksPartly:
			ask += "Nothing failed in GitHub Actions and the commit statuses. I could not see the checks of other apps: look at them on GitHub first. "
			said += " Tell them that " + ghx.UnseenOthers + "."
		default:
			ask += "Its checks passed. "
		}
		err := sv.askDecision(Decision{ID: "pr:" + url.QueryEscape(q.PR) + "/" + v.Head + "/" + hex.EncodeToString(b), Question: ask + line1(q.Checked, 600), Options: []string{mergeIt, leaveMerge}, Session: s.ID})
		return said, err
	}
	if err := pullMerge(q.PR, v.Head); err != nil {
		return "", errors.New("not merged: " + line1(text.Clean(err.Error()), 300))
	}
	said := "Merged into " + text.Clean(v.Base) + "."
	if seen == noChecks {
		said += " The project has no checks, so say what you ran."
	}
	return said + followBase(s.Dir, v.Base), nil
}

// followBase brings the project folder up to what was merged when it is on that branch, and says so when
// it could not: it never overwrites a change there.
func followBase(dir, base string) string {
	on, err := ghx.Git(ghx.Exec{}, dir, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil || strings.TrimSpace(on) != base {
		return ""
	}
	if _, err := ghx.Git(ghx.Exec{}, dir, "pull", "-q", "--ff-only", "origin", base); err != nil {
		return " The project folder was not updated: it has changes of its own."
	}
	return ""
}

// pullOf reads the id of a merge question.
func pullOf(id string) (pr, head string, ok bool) {
	rest, ok := strings.CutPrefix(id, "pr:")
	f := strings.Split(rest, "/")
	if !ok || len(f) != 3 {
		return "", "", false
	}
	pr, err := url.QueryUnescape(f[0])
	return pr, f[1], err == nil && mergeRe.MatchString(pr) && commitRe.MatchString(f[1])
}

// pullAsked is the pull request an open question about merging waits on, "" for any other question.
func pullAsked(d *Decision) string {
	if d.Outcome != nil {
		return ""
	}
	if pr, _, ok := pullOf(d.ID); ok {
		return pr
	}
	if f := strings.Fields(d.Question); strings.HasPrefix(d.ID, "merge:") && len(f) > 1 {
		if pr := strings.TrimSuffix(f[1], "?"); mergeRe.MatchString(pr) {
			return pr
		}
	}
	return ""
}

// pullsAsked lists the pull requests that questions wait on.
func (sv *Server) pullsAsked() []string {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	var out []string
	for _, d := range sv.decisions {
		if pr := pullAsked(d); pr != "" && !slices.Contains(out, pr) {
			out = append(out, pr)
		}
	}
	return out
}

// pullOver closes the questions about merging pull request pr, which somebody merged or closed already:
// there is nothing left to answer, so nothing is handed to who asked.
func (sv *Server) pullOver(pr, state string) {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	for id, d := range sv.decisions {
		if pullAsked(d) != pr {
			continue
		}
		if _, err := sv.recordLocked(d, "already "+strings.ToLower(state), "smithy"); err != nil {
			sv.log("merge question: " + err.Error())
			continue
		}
		sv.markRoutedLocked(id)
	}
}

// answerMerge carries out a person's answer to a merge question and says in the thread what came of it.
func (sv *Server) answerMerge(d Decision, o Outcome) {
	pr, head, ok := pullOf(d.ID)
	if !ok || o.Answer != mergeIt {
		return
	}
	sv.mu.Lock()
	dir := ""
	if l := sv.sessions[d.Session]; l != nil {
		dir = l.s.Dir
	}
	sv.mu.Unlock()
	said := ""
	if v, err := pullView(pr); err != nil {
		said = "Not merged: " + line1(text.Clean(err.Error()), 250)
	} else if v.Head != head {
		said = "Not merged: the pull request changed since you were asked. Ask me again to look at it as it is now."
	} else if why, _ := blocked(pr, head, dir); why != "" {
		said = "Not merged: " + line1(text.Clean(why), 250) + "."
	} else if err := pullMerge(pr, head); err != nil {
		said = "Not merged: " + line1(text.Clean(err.Error()), 250)
	} else {
		said = "Merged into " + text.Clean(v.Base) + "." + followBase(dir, v.Base)
	}
	sv.mu.Lock()
	defer sv.mu.Unlock()
	sv.tellChatLocked(d.Session, said)
}

const (
	useMergeTool = "merge pull requests with the tool merge, which checks them first"
	askTheBot    = "a bot started this session, so it does not merge: send that bot the pull request, and it merges with its tool"
)

// mergeWay says how session id merges instead of by itself, "" when nothing stops it: a bot's has the tool
// merge, which asks the person when the bot's mode says so, and one that a bot started, at any depth, has the bot.
func (sv *Server) mergeWay(id string) string {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	return mergeWay(id, func(id string) (Session, error) {
		if l := sv.sessions[id]; l != nil {
			return l.s, nil
		}
		return Session{}, errNotFound
	})
}

func mergeWay(id string, session func(string) (Session, error)) string {
	way := useMergeTool
	for range maxParents {
		s, err := session(id)
		switch {
		case err != nil:
			return "not merging: can't tell if this is a bot's session: " + err.Error()
		case s.Instructions != "":
			return way
		case s.Parent == "":
			return ""
		}
		id, way = s.Parent, askTheBot
	}
	return askTheBot
}

// maxParents is how many sessions up mergeWay looks: more than any run starts one inside another.
const maxParents = 12

// MergeRefusal is mergeWay for smithy pr merge, run in the shell of a session: why it may not merge here.
func MergeRefusal(ctx context.Context) string {
	if os.Getenv("SMITHY_SESSION_KEY") == "" || !config.MCPToolAllowed("merge") {
		return ""
	}
	a, err := LocalAsker()
	if err != nil {
		return "not merging: can't tell if this is a bot's session: " + err.Error()
	}
	return mergeWay(a.Session, func(id string) (Session, error) { return a.C.Session(ctx, id) })
}

// gatedPath is path with a gh in front that answers "gh pr merge" with why, whatever harness the session
// runs. It catches an agent that forgets, not one that means to get around it: only a branch rule
// on GitHub does that.
func gatedPath(sdir, path, why string) string {
	if runtime.GOOS == "windows" || !config.MCPToolAllowed("merge") {
		return path
	}
	gh := ""
	for _, d := range filepath.SplitList(path) {
		if p, err := exec.LookPath(filepath.Join(d, "gh")); err == nil && filepath.IsAbs(p) {
			gh = p
			break
		}
	}
	if gh == "" {
		return path
	}
	bin := filepath.Join(sdir, "bin")
	sh := "#!/bin/sh\n[ \"$1\" = pr ] && case \"$2:$4\" in merge:*|-R:merge|--repo:merge)\n" +
		"echo " + quoteArg("smithy: "+why) + " >&2; exit 1;;\nesac\nexec " + quoteArg(gh) + " \"$@\"\n"
	if os.MkdirAll(bin, 0o700) != nil || os.WriteFile(filepath.Join(bin, "gh"), []byte(sh), 0o700) != nil {
		return path
	}
	return bin + string(os.PathListSeparator) + path
}

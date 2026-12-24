package daemon

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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

// mergesItself reports whether bot name merges without asking: its autonomy, else auto.merge. A bot that
// cannot be read asks.
func mergesItself(name string) bool {
	b, err := bots.Load(name)
	if err != nil {
		return false
	}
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
)

// blocked says why pull request pr must not be merged now, "" when it may. A failed or unfinished check
// always blocks; a project that has no checks does not.
func blocked(pr, dir string) (why string, unchecked bool) {
	// The commit has to be here to know when it was pushed, and so whether checks can still appear.
	_, _ = ghx.Git(ghx.Exec{}, dir, "fetch", "-q", "origin", "refs/pull/"+pr[strings.LastIndexByte(pr, '/')+1:]+"/head")
	why, none := pullBlock(pr, dir)
	if none {
		return "", true
	}
	return why, false
}

// MergePR is the MCP tool merge of the chat session that holds key. What it returns is for that session
// to act on or to tell the person.
func (sv *Server) MergePR(_ context.Context, key string, q api.MergeReq) (string, error) {
	sv.mu.Lock()
	l, err := sv.senderLocked(key)
	var s Session
	if err == nil {
		s = l.s
	}
	sv.mu.Unlock()
	if s.Bot == "" && s.Instructions != "" { // a thread from before bots were files
		s.Bot = bots.Main
	}
	switch {
	case err != nil:
		return "", err
	case s.Bot == "":
		return "", fmt.Errorf("%w: only a bot in a chat thread merges", errBusDenied)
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
	why, unchecked := blocked(q.PR, s.Dir)
	if why != "" {
		return "Not merged: " + text.Clean(why) + ". " + map[bool]string{true: "Wait for its checks, then call merge again.", false: "Fix that first."}[strings.HasPrefix(why, "pending")], nil
	}
	if !mergesItself(s.Bot) {
		b := make([]byte, 6)
		_, _ = rand.Read(b)
		ask := "Merge " + line1(v.Title, 120) + "?\n" + q.PR + "\n"
		if unchecked {
			ask += "The project has no checks. "
		} else {
			ask += "Its checks passed. "
		}
		err := sv.askDecision(Decision{ID: "pr:" + url.QueryEscape(q.PR) + "/" + v.Head + "/" + hex.EncodeToString(b), Question: ask + line1(q.Checked, 600), Options: []string{mergeIt, leaveMerge}, Session: s.ID})
		return "Asked with a button in the chat. It is merged only when a person presses it.", err
	}
	if err := pullMerge(q.PR, v.Head); err != nil {
		return "", errors.New("not merged: " + line1(text.Clean(err.Error()), 300))
	}
	said := "Merged into " + text.Clean(v.Base) + "."
	if unchecked {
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
	} else if why, _ := blocked(pr, dir); why != "" {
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

// busMerge is POST /v1/bus/merge: the tool merge for the session whose key the request holds.
func (sv *Server) busMerge(w http.ResponseWriter, r *http.Request) {
	var q api.MergeReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&q); err != nil {
		writeJSON(w, 400, map[string]string{"error": "body must be {\"pr\":…,\"checked\":…}"})
		return
	}
	said, err := sv.MergePR(r.Context(), r.Header.Get(api.BusKeyHeader), q)
	if err != nil {
		busErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"text": said})
}

// Merge is the tool merge for an API session in the daemon itself.
func (l localTasker) Merge(ctx context.Context, q api.MergeReq) (string, error) {
	return l.sv.MergePR(ctx, l.key, q)
}

// gatedPath is path with a gh in front that sends "gh pr merge" to the tool merge, whatever harness the
// session runs. It catches an agent that forgets, not one that means to get around it: only a branch rule
// on GitHub does that.
func gatedPath(sdir, path string) string {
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
		"echo 'smithy: merge pull requests with the tool merge, which checks them first' >&2; exit 1;;\nesac\nexec " + quoteArg(gh) + " \"$@\"\n"
	if os.MkdirAll(bin, 0o700) != nil || os.WriteFile(filepath.Join(bin, "gh"), []byte(sh), 0o700) != nil {
		return path
	}
	return bin + string(os.PathListSeparator) + path
}

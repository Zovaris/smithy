package daemon

import (
	"context"
	"errors"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/bots"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
	"github.com/Zovaris/smithy/apps/cli/internal/vcs/gitx"
)

const (
	aPull = "https://github.com/o/r/pull/7"
	aHead = "0123456789abcdef0123456789abcdef01234567"
)

type github struct {
	v      mergeable
	why    string
	none   bool
	merged []string
	fail   error
	ci     gitx.CI
	unread error
}

func fakeGitHub(t *testing.T) *github {
	g := &github{v: mergeable{Title: "Add a page", Head: aHead, Base: "main"}}
	view, block, merge, runs := pullView, pullBlock, pullMerge, pullRuns
	t.Cleanup(func() { pullView, pullBlock, pullMerge, pullRuns = view, block, merge, runs })
	pullRuns = func(string, string) (gitx.CI, error) { return g.ci, g.unread }
	pullView = func(string) (mergeable, error) { return g.v, nil }
	pullBlock = func(string, string) (string, bool) { return g.why, g.none }
	pullMerge = func(pr, head string) error { g.merged = append(g.merged, pr+"@"+head); return g.fail }
	return g
}

func writeBot(t *testing.T, name, s string) {
	t.Helper()
	if err := os.MkdirAll(bots.Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bots.Dir(), name+".md"), []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
}

func botServer(t *testing.T) (*Server, string) {
	t.Helper()
	t.Setenv("SMITHY_HOME", t.TempDir())
	sv, _ := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	sv.Runners = func(string, string, string, string) (Runner, error) {
		return &fakeRunner{fn: func(ctx context.Context, msg string, h []Exchange, e Emit) (string, error) { return "ok", nil }}, nil
	}
	sv.Route = sv.RouteChat(nil)
	return sv, t.TempDir()
}

func TestABotMergesOnlyWhatIsReady(t *testing.T) {
	sv, dir := botServer(t)
	g := fakeGitHub(t)
	writeBot(t, "auto", "---\nautonomy: auto\nmodel: claude\n---\nBuild.")
	s, err := sv.ChatStart(connect.Request{Text: "hi", Project: dir, As: "auto"})
	if err != nil {
		t.Fatal(err)
	}
	merge := func(pr string) (string, error) {
		return sv.MergePR(context.Background(), sv.BusKey(s), api.MergeReq{PR: pr, Checked: "ran it"})
	}
	for _, c := range []struct {
		name, why string
		none      bool
		said      string
	}{
		{"red", "checks red: test", false, "Fix that first."},
		{"running", "pending: checks running", false, "call merge again"},
		{"closed", "it is merged", false, "it is merged"},
	} {
		g.why, g.none = c.why, c.none
		if said, err := merge(aPull); err != nil || !strings.Contains(said, c.said) || len(g.merged) != 0 {
			t.Errorf("%s: %q %v %v", c.name, said, err, g.merged)
		}
	}
	g.why, g.none = "pending: no checks yet", true
	for _, c := range []struct {
		name   string
		ci     gitx.CI
		unread error
		said   string
	}{
		{"red, though GitHub said none", gitx.CI{State: "red", Failed: []string{"test"}}, nil, "Fix that first."},
		{"running, though GitHub said none", gitx.CI{State: "pending", Why: "checks running"}, nil, "call merge again"},
		{"not readable", gitx.CI{}, errors.New("HTTP 403"), "could not read the checks"},
	} {
		g.ci, g.unread = c.ci, c.unread
		if said, err := merge(aPull); err != nil || !strings.Contains(said, c.said) || len(g.merged) != 0 {
			t.Errorf("%s: %q %v %v", c.name, said, err, g.merged)
		}
	}
	g.ci, g.unread = gitx.CI{State: "none"}, nil
	if said, err := merge(aPull); err != nil || !strings.Contains(said, "Merged into main.") || !strings.Contains(said, "no checks") || strings.Join(g.merged, "") != aPull+"@"+aHead {
		t.Fatalf("no checks: %q %v %v", said, err, g.merged)
	}
	g.why, g.none, g.ci = "", false, gitx.CI{State: "green", Unseen: "x"}
	if said, err := merge(aPull); err != nil || !strings.Contains(said, "not the checks of other apps") || len(g.merged) != 1 {
		t.Errorf("merged by itself without all the checks: %q %v %v", said, err, g.merged)
	}
	if ds := sv.Pending(); len(ds) == 0 || !strings.Contains(ds[len(ds)-1].Question, "could not see the checks of other apps") {
		t.Errorf("the question does not say it: %+v", ds)
	}
	g.ci = gitx.CI{}
	g.v.Fork = true
	if _, err := merge(aPull); err == nil || len(g.merged) != 1 {
		t.Errorf("a fork: %v %v", err, g.merged)
	}
	for _, bad := range []string{"7", "--admin", "https://github.com/o/r/pull/7 --admin", "file:///etc"} {
		if _, err := merge(bad); err == nil {
			t.Errorf("%q taken", bad)
		}
	}
	sv.mu.Lock()
	sv.sessions[s].s.Bot = ""
	sv.mu.Unlock()
	g.v.Fork = false
	if said, err := merge(aPull); err != nil || !strings.Contains(said, "button") {
		t.Errorf("a thread from before goes on as the main bot: %q %v", said, err)
	}
	other, err := sv.StartSession("claude", dir, "hi", "local")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sv.MergePR(context.Background(), sv.BusKey(other.ID), api.MergeReq{PR: aPull, Checked: "x"}); err == nil {
		t.Error("a session that is no bot merged")
	}
}

func TestAManualBotAsksBeforeItMerges(t *testing.T) {
	sv, dir := botServer(t)
	g := fakeGitHub(t)
	writeBot(t, "careful", "---\nautonomy: manual\n---\nBuild.")
	if err := config.Set(config.UserFile(), "auto.merge", "main"); err != nil {
		t.Fatal(err)
	}
	s, err := sv.ChatStart(connect.Request{Text: "hi", Project: dir, As: "careful"})
	if err != nil {
		t.Fatal(err)
	}
	ask := func() string {
		t.Helper()
		if said, err := sv.MergePR(context.Background(), sv.BusKey(s), api.MergeReq{PR: aPull, Checked: "42 tests pass"}); err != nil || !strings.Contains(said, "button") {
			t.Fatalf("%q %v", said, err)
		}
		sv.mu.Lock()
		defer sv.mu.Unlock()
		for id, d := range sv.decisions {
			if strings.HasPrefix(id, "pr:") && d.Outcome == nil {
				if !strings.Contains(d.Question, "42 tests pass") || !strings.Contains(d.Question, "Its checks passed") {
					t.Fatalf("question %q", d.Question)
				}
				return id
			}
		}
		t.Fatal("nothing asked")
		return ""
	}
	answer := func(id, a string) {
		t.Helper()
		if _, err := sv.Answer(id, a, "discord:5"); err != nil {
			t.Fatal(err)
		}
	}
	said := func(want string) {
		t.Helper()
		for range 400 {
			evs, err := sv.st.Since(0)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range evs {
				if e.Kind == KindSessionNotice && strings.Contains(string(e.Data), want) {
					return
				}
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("never said %q", want)
	}
	answer(ask(), leaveMerge)
	id := ask()
	g.v.Head = strings.Repeat("a", 40)
	answer(id, mergeIt)
	said("changed since you were asked")
	id = ask()
	g.why = "checks red: test"
	answer(id, mergeIt)
	said("checks red: test")
	if len(g.merged) != 0 {
		t.Fatal(g.merged)
	}
	g.why = ""
	answer(ask(), mergeIt)
	said("Merged into main.")
}

func TestABotWithoutAutonomyFollowsTheMode(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	if mergesItself("") {
		t.Fatal("manual is the default")
	}
	if err := config.Set(config.UserFile(), "auto.merge", "main"); err != nil {
		t.Fatal(err)
	}
	if !mergesItself("") || mergesItself("gone") {
		t.Fatal("auto mode merges, a bot that cannot be read asks")
	}
}

func TestAChannelsBotRunsOnItsOwnModel(t *testing.T) {
	sv, dir := botServer(t)
	writeBot(t, "kimi", "---\nmodel: opencode:zen/kimi-k3\n---\nBe Kimi.")
	id, err := sv.ChatStart(connect.Request{Text: "hi", Project: dir, As: "kimi", Prompt: "Be brief."})
	if err != nil {
		t.Fatal(err)
	}
	sv.mu.Lock()
	s := sv.sessions[id].s
	sv.mu.Unlock()
	if s.Bot != "kimi" || s.Agent != "opencode" || s.Model != "zen/kimi-k3" || s.Instructions != "Be Kimi.\n\nBe brief." {
		t.Fatalf("%+v", s)
	}
	for as, want := range map[string]string{"gone": "there is no bot gone", "typo": "does not know"} {
		writeBot(t, "typo", "---\nrol: x\n---\nx")
		if _, err := sv.ChatStart(connect.Request{Text: "hi", Project: dir, As: as}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", as, err)
		}
	}
}

func TestGhMergeInABotSessionPointsToTheTool(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	real, sdir := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(real, "gh"), []byte("#!/bin/sh\necho real \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := gatedPath(sdir, real+":/usr/bin:/bin", useMergeTool)
	gh := func(args ...string) (string, error) {
		c := exec.Command(filepath.Join(sdir, "bin", "gh"), args...)
		c.Env = []string{"PATH=" + path}
		b, err := c.CombinedOutput()
		return string(b), err
	}
	for _, a := range [][]string{{"pr", "merge", "7"}, {"pr", "-R", "o/r", "merge", "7"}} {
		var ee *exec.ExitError
		if out, err := gh(a...); !errors.As(err, &ee) || !strings.Contains(out, "the tool merge") {
			t.Errorf("%v: %q %v", a, out, err)
		}
	}
	if out, err := gh("pr", "create", "--title", "a b"); err != nil || out != "real pr create --title a b\n" {
		t.Errorf("%q %v", out, err)
	}
	if got := gatedPath(sdir, "/nowhere", useMergeTool); got != "/nowhere" {
		t.Error(got)
	}
}

// The CLI asks the daemon: a bot's session is sent to the tool, any other one may merge.
func TestMergeRefusalIsForABotsSession(t *testing.T) {
	sv, dir := botServer(t)
	hs := httptest.NewServer(sv.Handler())
	t.Cleanup(hs.Close)
	if err := os.WriteFile(TokenFile(), []byte(testToken+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteInfo(Info{PID: os.Getpid(), Addr: strings.TrimPrefix(hs.URL, "http://")}); err != nil {
		t.Fatal(err)
	}
	bot, err := sv.ChatStart(connect.Request{Text: "hi", Project: dir})
	if err != nil {
		t.Fatal(err)
	}
	plain, err := sv.StartSession("claude", dir, "hi", "local")
	if err != nil {
		t.Fatal(err)
	}
	helper, err := sv.newSession(bot, "claude", "", "", dir, "help", "session:"+bot, "")
	if err != nil {
		t.Fatal(err)
	}
	deeper, err := sv.newSession(helper.ID, "claude", "", "", dir, "help", "session:"+helper.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	mine, err := sv.newSession(plain.ID, "claude", "", "", dir, "help", "session:"+plain.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, id, key, want string }{
		{"a bot's session", bot, "k", useMergeTool},
		{"one that the bot started", helper.ID, "k", askTheBot},
		{"one that that one started", deeper.ID, "k", askTheBot},
		{"one that a person's session started", mine.ID, "k", ""},
		{"another session", plain.ID, "k", ""},
		{"no session", "", "", ""},
	} {
		t.Setenv("SMITHY_SESSION", c.id)
		t.Setenv("SMITHY_SESSION_KEY", c.key)
		if got := MergeRefusal(t.Context()); got != c.want {
			t.Errorf("%s: %q", c.name, got)
		}
		if got := sv.mergeWay(c.id); c.id != "" && got != c.want {
			t.Errorf("%s, by its gh: %q", c.name, got)
		}
	}
}

// The question is asked in the thread the person talks in, not in the alerts channel of the same bot.
func TestTheMergeIsAskedInItsThread(t *testing.T) {
	withLinear(t, nil)
	sv, c := talkServer(t)
	fakeGitHub(t)
	answering(sv, "ok")
	c.say("1", "", "hi")
	c.see("t1", "ok")
	key := sv.BusKey(sv.Sessions()[0].ID)
	if said, err := sv.MergePR(t.Context(), key, api.MergeReq{PR: aPull, Checked: "42 tests pass"}); err != nil || !strings.Contains(said, "button") {
		t.Fatalf("%q %v", said, err)
	}
	p := c.see("t1", "42 tests pass")
	if p.n.Title != "Merge Add a page?" || len(p.btns) != 2 {
		t.Fatalf("%+v", p)
	}
	if err := sv.askDecision(Decision{ID: "ask:0011223344556677", Question: "Which color?", Options: []string{"red", "blue"}, Session: sv.Sessions()[0].ID}); err != nil {
		t.Fatal(err)
	}
	c.see("t1", "Which color?")
	for _, x := range c.room.posts {
		if strings.HasPrefix(x.place, "100") {
			t.Errorf("told in the alerts too: %+v", x)
		}
	}
}

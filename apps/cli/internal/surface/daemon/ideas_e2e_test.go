package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
	"github.com/Zovaris/smithy/apps/cli/internal/work/cards"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
	"github.com/Zovaris/smithy/apps/cli/internal/work/linear"
	"github.com/Zovaris/smithy/apps/cli/internal/x/testkit"
)

// standInAgent plays `smithy agent` for the daemon and the serve loop, which run their own binary: it
// plans an idea in two pull requests (search last, or first once asked to), or (--bg) is an orchestrator that is already gone. Each run is noted.
func standInAgent(args []string) {
	if os.Getenv("STAND_IN_SIGNED_OUT") != "" { // as `smithy agent` ends when its CLI fails: all on stdout
		fmt.Printf("starting\nNot logged in: %s\n", os.Getenv("AGENT_CLI"))
		os.Exit(1)
	}
	b, _ := os.ReadFile(args[len(args)-1])
	prompt, kind := string(b), "plan"
	nonce := regexp.MustCompile(`PLAN-BEGIN-(\w+)`).FindStringSubmatch(prompt)
	switch {
	case slices.Contains(args, "--bg"):
		kind = "build"
		fmt.Println("999998 /dev/null")
	case strings.Contains(prompt, "SHOW-BEGIN-"):
		kind = "show"
		n := regexp.MustCompile(`SHOW-BEGIN-(\w+)`).FindStringSubmatch(prompt)[1]
		if err := os.WriteFile(filepath.Join(os.Getenv(agents.ShowEnv), "files", "phone.png"), []byte("PNG"), 0o600); err != nil {
			panic(err)
		}
		fmt.Printf("SHOW-BEGIN-%s\nIt stays dark after a reload.\nSHOW-END-%s\n", n, n)
	case nonce != nil:
		stack := "plain Node, as nothing says otherwise"
		if strings.Contains(prompt, "use Bun") {
			kind, stack = "change", "Bun, as you asked"
		}
		out := "PLAN-BEGIN-n1\nSUMMARY: Dark mode and a search.\nSTACK: " + stack + "\nTOOLS: git, flutter\n"
		for i, t := range []string{"Dark mode\nAFTER: none\nPR: 1", "Remember the choice\nAFTER: 1\nPR: 1", "Search\nAFTER: 2\nPR: 2"} {
			out += fmt.Sprintf("TASK-n1 %d: %s\n### Problem\nthe shop is too bright %d\n### Scope\ns\n### Out of scope\no\n### Acceptance criteria\na\n### Technical approach\nt\n", i+1, t, i+1)
		}
		fmt.Print(strings.ReplaceAll(out+"PLAN-END-n1\n", "n1", nonce[1]))
	}
	if kind != "build" && kind != "show" && !slices.Contains(args, "--readonly") {
		kind += " with write access"
	}
	f, err := os.OpenFile(filepath.Join(os.Getenv("SMITHY_HOME"), "agent-runs"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err == nil {
		_, _ = f.WriteString(kind + "\n")
		f.Close()
	}
}

// From a tagged chat message to merged pull requests with one yes: a plan, a change to it, Approve, two
// tasks one after the other on the idea's branch, its one pull request, and the task that waits for it.
// Real: the hub with its
// Discord connector and Gateway client, the daemon with its store, planner call, event tail and notes,
// the Linear client, git, and the serve loop with its state. Stand-ins: Discord and Linear (testkit's fakes),
// the agent CLI (standInAgent), gh, and warden, whose card and reports the test writes itself.
func TestFromAChatMessageToAPullRequest(t *testing.T) {
	lin := withLinear(t, map[string]string{"linear.team": "TK", "auto.enabled": "true", "auto.mode": "all", "auto.sources": "linear",
		"auto.statuses": "Approved"})
	lin.States = []string{"Triage/triage", "Backlog/backlog", "Approved/unstarted", "In Progress/started", "In Review/started", "Done/completed"}
	t.Setenv("DISCORD_API_KEY", strings.Repeat("A", 24)+".AbCdEf."+strings.Repeat("b", 27))
	if err := config.Set(config.UserFile(), config.ChannelsKey, `[{"name":"alerts","app":"discord","channel":"100","mode":"notify","users":["6"]},
		{"name":"ideas","app":"discord","channel":"200","mode":"ideas","users":["5"]}]`); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WARDEN_HOME", filepath.Join(os.Getenv("SMITHY_HOME"), "warden"))
	bin := t.TempDir() // gh: a pull request is open until bin/<number> holds another state
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(`#!/bin/sh
case "$1 $2" in
"pr view") s=$(cat "`+bin+`/${3##*/}" 2>/dev/null || echo OPEN); echo "{\"state\":\"$s\",\"headRefName\":\"x\",\"headRefOid\":\"$(cat "`+bin+`/head")\"}" ;;
"pr list") echo "[]" ;;
"pr create") echo "$*" >> "`+bin+`/created"; echo https://github.com/acme/shop/pull/90 ;;
*) exit 1 ;;
esac
`), 0o755); err != nil {
		t.Fatal(err)
	}
	merge := func(n string) {
		if err := os.WriteFile(filepath.Join(bin, n), []byte("MERGED"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	cwd, _ := os.Getwd()
	origin := filepath.Join(t.TempDir(), "shop.git")
	testkit.Git(t, cwd, "init", "-q", "--bare", origin)
	testkit.Git(t, cwd, "init", "-q")
	testkit.CommitFile(t, cwd, "README.md", "# shop\n")
	testkit.Git(t, cwd, "remote", "add", "origin", origin)
	testkit.Git(t, cwd, "push", "-q", "origin", "HEAD:main")
	linear.RegisterSource()
	if err := os.WriteFile(filepath.Join(bin, "head"), []byte(strings.TrimSpace(testkit.Git(t, cwd, "rev-parse", "HEAD"))), 0o600); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), "s.db")
	newTest(t, path)
	sv := reopen(t, path)
	sv.Route = sv.RouteIntake(RouteBack)
	dc := &testkit.Discord{}
	api := httptest.NewServer(dc)
	conns, err := connect.FromConfig()
	if err != nil || len(conns) != 2 {
		t.Fatalf("%d channels: %v", len(conns), err)
	}
	bot := conns[0].(*connect.Room).Bot.(*connect.Discord)
	bot.API, bot.Gateway = api.URL, "ws"+strings.TrimPrefix(api.URL, "http")+"/"
	h := &connect.Hub{Conns: append(conns, sv.Inbox()), File: connect.File(), Kinds: inboxKinds, Input: sv.Input, Intake: sv.Intake, Start: sv.ChatStart, Free: FreeAnswer,
		Answer: func(id, a, by string) error { _, err := sv.Answer(id, a, by); return err },
		Log:    func(l string) { t.Log(l) }}
	if err := sv.NotesOnce(context.Background(), h); err != nil { // the cursor starts here
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	var bg sync.WaitGroup
	bg.Go(func() { h.Run(ctx) })
	bg.Go(func() { sv.RunNotes(ctx, h, 50*time.Millisecond) })
	bg.Go(func() {
		sv.RunTails(ctx, 20*time.Millisecond, &Tail{Path: events.File(), Source: "tail:events"})
	})
	t.Cleanup(func() { stop(); api.CloseClientConnections(); bg.Wait(); api.Close() })
	eventually(t, "the bot", dc.Connected)

	posted := func(channel, s string) testkit.DiscordPost {
		t.Helper()
		var got testkit.DiscordPost
		eventually(t, fmt.Sprintf("%q in %s", s, channel), func() bool {
			for _, p := range dc.Posts() {
				if p.Channel == channel && strings.Contains(p.Text, s) {
					got = p
					return true
				}
			}
			return false
		})
		return got
	}
	runs := func(want ...string) {
		t.Helper()
		b, _ := os.ReadFile(filepath.Join(os.Getenv("SMITHY_HOME"), "agent-runs"))
		if got := strings.Fields(string(b)); !slices.Equal(got, want) {
			t.Fatalf("agent runs %q, want %q", got, want)
		}
	}
	launched := func() (all []auto.Launch) {
		t.Helper()
		st, err := auto.Load()
		if err != nil {
			t.Fatal(err)
		}
		for _, ls := range st.Launched {
			all = append(all, ls...)
		}
		return all
	}
	cycles := func(n int) {
		t.Helper()
		for range n {
			loop, err := auto.NewServer(auto.ServeOptions{Agent: "claude", Once: true}, func(l string) { t.Log(l) })
			if err != nil {
				t.Fatal(err)
			}
			loop.StopNotify() // the daemon's hub sends the alerts
			if err := loop.Run(context.Background()); err != nil {
				t.Fatal(err)
			}
		}
	}
	states := func(want ...string) {
		t.Helper()
		var got []string
		for _, is := range lin.Issues() {
			got = append(got, is.State)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("issues are %q, want %q", got, want)
		}
	}

	// The idea and its plan, then a change to it.
	dc.Say("200", "5", "just chatting")
	dc.Say("200", "5", "<@77> dark mode in the shop")
	old := posted("200", "plain Node")
	dc.Say(old.Place, "5", "use Bun")
	plan := posted("200", "Bun, as you asked")
	for _, s := range []string{"dark mode in the shop", "1. Dark mode\n2. Remember the choice\n3. Search\n2 pull requests: 1-2, 3\n", "Missing on this machine: flutter", "Build this? Reply to ask or to change it."} {
		if !strings.Contains(strings.ReplaceAll(plan.Text, `\`, ""), s) {
			t.Fatalf("the plan lacks %q: %q", s, plan.Text)
		}
	}
	if strings.Count(plan.File, "too bright") != 3 || !strings.Contains(plan.File, "Built after task 2") || plan.Place == "200" {
		t.Fatalf("plan %+v", plan)
	}
	dc.Press(old, "Approve", "5") // the app still shows it somewhere
	posted("200", "That button no longer works")
	cycles(1)
	states()

	// One yes: issues with their whole spec, their order, and no other wait.
	dc.Press(plan, "Approve", "5")
	made := posted("200", "3 issues created")
	states("Approved", "Approved", "Approved")
	is := lin.Issues()
	if !strings.Contains(made.Text, "https://linear.app/acme/issue/TK-1") || !strings.Contains(is[0].Body, "### Acceptance criteria") || !strings.Contains(is[0].Body, "> dark mode in the shop") ||
		len(is[0].Labels) != 0 || len(is[0].BlockedBy) != 0 || !slices.Equal(is[1].BlockedBy, []string{is[0].ID}) || !slices.Equal(is[2].BlockedBy, []string{is[1].ID}) {
		t.Fatalf("issues %+v, told %q", is, made.Text)
	}

	s, err := auto.LoadSettings()
	if err != nil {
		t.Fatal(err)
	}
	srcs, err := s.Open("")
	if err != nil {
		t.Fatal(err)
	}
	// built plays warden for the n-th launch: it is id alone, and ends with a pull request.
	built := func(n int, id, pr string) (task string) {
		t.Helper()
		all := launched()
		if len(all) != n {
			t.Fatalf("%d launched, want %d: %+v", len(all), n, all)
		}
		i := slices.IndexFunc(all, func(l auto.Launch) bool { return l.ID == id })
		if i < 0 {
			t.Fatalf("%s is not launched: %+v", id, all)
		}
		l := all[i]
		files, _ := filepath.Glob(filepath.Join(l.Dir, "*.md"))
		if len(files) != 1 {
			t.Fatalf("task files %q", files)
		}
		b, _ := os.ReadFile(files[0])
		batch, _ := json.Marshal(map[string]string{"tasks_dir": l.Dir})
		if err := os.MkdirAll(filepath.Join(layout.WardenHome(), l.Batch), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(layout.WardenHome(), l.Batch, "batch.json"), batch, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := auto.Report(srcs, "linear:"+id, "started", ""); err != nil {
			t.Fatal(err)
		}
		if _, err := cards.Set(l.Batch, l.Item, []string{"pr=" + pr, "state=ready"}); err != nil {
			t.Fatal(err)
		}
		if err := auto.Report(srcs, "linear:"+id, "ready", pr); err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	const pulls = "https://github.com/acme/shop/pull/"
	cycles(1)
	task := built(1, "TK-1", pulls+"1")
	base := regexp.MustCompile(`(?m)^Base: (idea/dark-mode-in-the-shop-\w{4}-1)$`).FindStringSubmatch(task)
	if base == nil || !strings.Contains(task, "too bright 1") {
		t.Fatalf("the worker's task:\n%s", task)
	}
	testkit.Git(t, cwd, "ls-remote", "--exit-code", "origin", "refs/heads/"+base[1])
	states("In Review", "Approved", "Approved")
	cycles(2) // ready is not merged: the second waits
	runs("plan", "change", "build")
	merge("1")
	cycles(1)
	if task := built(2, "TK-2", pulls+"2"); !strings.Contains(task, base[0]) {
		t.Fatalf("the second task:\n%s", task)
	}
	merge("2")
	cycles(2)
	posted("200", pulls+"90")
	if b, _ := os.ReadFile(filepath.Join(bin, "created")); strings.Count(string(b), "pr create") != 1 || !strings.Contains(string(b), "--base main --head "+base[1]) {
		t.Fatalf("gh was asked %s", b)
	}
	states("In Review", "In Review", "Approved")
	cycles(1)
	if p := posted("200", "It stays dark after a reload."); !strings.Contains(p.Text, "Merge it? Reply to change it.") {
		t.Fatalf("what was built is not shown with its question: %+v", p)
	}
	runs("plan", "change", "build", "build", "show") // the third waits for a person's merge
	merge("90")
	cycles(1)
	if task := built(3, "TK-3", pulls+"3"); strings.Contains(task, "Base:") {
		t.Fatalf("the third task:\n%s", task)
	}
	cycles(1)
	states("Done", "Done", "In Review")
	posted("200", pulls+"3")
	merge("3")
	cycles(2)
	states("Done", "Done", "Done")
	runs("plan", "change", "build", "build", "show", "build", "show")

	// Who heard what: the idea's thread its own story, a line for each event that matters.
	eventually(t, "the second proof", func() bool {
		n := 0
		for _, p := range dc.Posts() {
			if strings.Contains(p.Text, "It stays dark after a reload.") {
				n++
			}
		}
		return n == 2
	})
	var thread []string
	for _, p := range dc.Posts() {
		if p.Channel != "200" {
			continue
		}
		if p.Place != plan.Place && !strings.Contains(p.Text, "to have it planned") {
			t.Errorf("outside the idea's thread: %+v", p)
		}
		if p.Place == plan.Place && p.Text != "" {
			thread = append(thread, p.Text)
		}
	}
	if len(thread) != 11 { // two that show what was built, taken, plan, reading, plan, outdated, created, one not merged, two pull requests
		t.Errorf("the thread got %d: %q", len(thread), thread)
	}
	posted("100", pulls+"90")
	if u := lin.Unknown(); len(u) != 0 {
		t.Errorf("queries the fake does not know: %v", u)
	}
}

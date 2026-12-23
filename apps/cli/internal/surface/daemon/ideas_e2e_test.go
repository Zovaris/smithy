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
// plans one task, writes a spec, or (--bg) is an orchestrator that is already gone. Each run is noted.
func standInAgent(args []string) {
	if os.Getenv("STAND_IN_SIGNED_OUT") != "" { // as `smithy agent` ends when its CLI fails: all on stdout
		fmt.Printf("starting\nNot logged in: %s\n", os.Getenv("AGENT_CLI"))
		os.Exit(1)
	}
	b, _ := os.ReadFile(args[len(args)-1])
	prompt, kind := string(b), "plan"
	spec := regexp.MustCompile(`SPEC-BEGIN-(\w+)`).FindStringSubmatch(prompt)
	switch {
	case slices.Contains(args, "--bg"):
		kind = "build"
		fmt.Println("999998 /dev/null")
	case spec != nil:
		kind = "spec"
		fmt.Printf("SPEC-BEGIN-%[1]s\n### Problem\nthe shop is too bright\n### Scope\ns\n### Out of scope\no\n### Acceptance criteria\na\n### Technical approach\nt\nSPEC-END-%[1]s\n", spec[1])
	default:
		fmt.Println("TASK: Dark mode | Add a toggle; it is kept after a reload")
	}
	if kind != "build" && !slices.Contains(args, "--readonly") {
		kind += " with write access"
	}
	f, err := os.OpenFile(filepath.Join(os.Getenv("SMITHY_HOME"), "agent-runs"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err == nil {
		_, _ = f.WriteString(kind + "\n")
		f.Close()
	}
}

// From a tagged chat message to a reported PR, through both waits for a person. Real: the hub with its
// Discord connector and Gateway client, the daemon with its store, planner call, event tail and notes,
// the Linear client, and the serve loop with its state. Stand-ins: Discord and Linear (testkit's fakes),
// the agent CLI (standInAgent), gh, and warden, whose card and reports the test writes itself.
func TestFromAChatMessageToAPullRequest(t *testing.T) {
	lin := withLinear(t, map[string]string{"linear.team": "TK", "auto.enabled": "true", "auto.mode": "all", "auto.sources": "linear",
		"auto.statuses": "Approved", "auto.spec_statuses": "Accepted", "auto.spec_review_status": "Spec in review"})
	lin.States = []string{"Triage/triage", "Backlog/backlog", "Accepted/unstarted", "Approved/unstarted", "Spec in review/started", "In Progress/started", "Done/completed"}
	t.Setenv("DISCORD_API_KEY", strings.Repeat("A", 24)+".AbCdEf."+strings.Repeat("b", 27))
	if err := config.Set(config.UserFile(), config.ChannelsKey, `[{"name":"alerts","app":"discord","channel":"100","mode":"notify","users":["6"]},
		{"name":"ideas","app":"discord","channel":"200","mode":"ideas","users":["5"]}]`); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WARDEN_HOME", filepath.Join(os.Getenv("SMITHY_HOME"), "warden"))
	bin := t.TempDir() // no gh: the loop asks it how the PR ended
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	cwd, _ := os.Getwd()
	testkit.Git(t, cwd, "init", "-q") // the task dir is named after the repo
	linear.RegisterSource()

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
	move := func(status string) {
		lin.Edit("TK-1", func(i *testkit.LinearIssue) { i.State, i.StateType = status, "unstarted" })
	}

	// The idea, its plan and a yes in its thread.
	dc.Say("200", "5", "just chatting")
	dc.Say("200", "5", "<@77> dark mode in the shop")
	plan := posted("200", "1. Dark mode")
	if !strings.Contains(plan.Text, "to Accepted") || !strings.Contains(plan.Text, "to Approved") || plan.Place == "200" {
		t.Fatalf("plan %+v", plan)
	}
	cycles(1)
	if len(lin.Issues()) != 0 {
		t.Fatal("created before the yes")
	}
	dc.Press(plan, "yes", "5")
	made := posted("200", "1 issue created")
	if is := lin.Issues(); len(is) != 1 || is[0].State != "Triage" || !strings.Contains(made.Text, "https://linear.app/acme/issue/TK-1") {
		t.Fatalf("issues %+v, told %q", is, made.Text)
	}

	// It waits, with auto.mode all.
	cycles(2)
	runs("plan")

	// Accepted: a spec, and still no build.
	move("Accepted")
	cycles(3)
	runs("plan", "spec")
	is := lin.Issues()[0]
	if is.State != "Spec in review" || !strings.Contains(is.Body, "the shop is too bright") || !strings.Contains(is.Body, "> dark mode in the shop") {
		t.Fatalf("after the spec %+v", is)
	}
	if n := launched(); len(n) != 0 {
		t.Fatalf("launched before Approved: %+v", n)
	}
	if es, err := events.Read(time.Time{}, 0); err != nil || slices.ContainsFunc(es, func(e events.Event) bool { return e.Kind == "launched" || e.Kind == "queued" }) {
		t.Fatalf("queued or launched before Approved: %+v %v", es, err)
	}

	// A person edits it and moves it to Approved: one build, with the edited text.
	lin.Edit("TK-1", func(i *testkit.LinearIssue) {
		i.Body = strings.Replace(i.Body, "the shop is too bright", "it hurts at night", 1)
	})
	cycles(1)
	runs("plan", "spec")
	move("Approved")
	cycles(1)
	runs("plan", "spec", "build")
	ls := launched()
	if len(ls) != 1 || ls[0].ID != "TK-1" {
		t.Fatalf("launched %+v", ls)
	}
	files, _ := filepath.Glob(filepath.Join(ls[0].Dir, ls[0].Item+"-*.md"))
	if len(files) != 1 {
		t.Fatalf("task files %q", files)
	}
	if task, _ := os.ReadFile(files[0]); !strings.Contains(string(task), "> it hurts at night") || strings.Contains(string(task), "too bright") {
		t.Fatalf("the worker's task:\n%s", task)
	}

	// Warden's side: it starts, opens a PR and reports.
	const pr = "https://github.com/acme/shop/pull/7"
	s, err := auto.LoadSettings()
	if err != nil {
		t.Fatal(err)
	}
	srcs, err := s.Open("")
	if err != nil {
		t.Fatal(err)
	}
	card := func(kv ...string) {
		t.Helper()
		if _, err := cards.Set(ls[0].Batch, ls[0].Item, kv); err != nil {
			t.Fatal(err)
		}
	}
	card("state=working")
	batch, _ := json.Marshal(map[string]string{"tasks_dir": ls[0].Dir})
	if err := os.WriteFile(filepath.Join(layout.WardenHome(), ls[0].Batch, "batch.json"), batch, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := auto.Report(srcs, "linear:TK-1", "started", ""); err != nil {
		t.Fatal(err)
	}
	if is := lin.Issues()[0]; is.State != "In Progress" {
		t.Fatalf("started: %+v", is)
	}
	card("pr="+pr, "state=ready")
	if err := auto.Report(srcs, "linear:TK-1", "completed", pr); err != nil {
		t.Fatal(err)
	}
	if is := lin.Issues()[0]; is.State != "Done" || !slices.Equal(is.Links, []string{pr}) || len(is.Comments) != 2 || !slices.Equal(is.Labels, []string{"intake"}) {
		t.Fatalf("completed: %+v", is)
	}
	cycles(1)
	runs("plan", "spec", "build")

	// Who heard what: the idea's thread its own story, the alerts channel the alerts.
	const link = "https://linear.app/acme/issue/TK-1"
	ready := posted("100", pr)
	spec := posted("100", "Spec written")
	if !strings.Contains(spec.Text, link) || !strings.Contains(spec.Text, "TK-1") || !strings.Contains(ready.Text, "PR ready") {
		t.Fatalf("alerts %q, %q", spec.Text, ready.Text)
	}
	if p := posted("200", "The spec of TK-1 is written"); !strings.Contains(p.Text, link) || !strings.Contains(p.Text, "Move it to Approved") {
		t.Fatalf("thread %q", p.Text)
	}
	var thread, alerts []string
	for _, p := range dc.Posts() {
		if p.Channel == "100" {
			alerts = append(alerts, p.Text)
			continue
		}
		thread = append(thread, p.Text)
		if p.Place != plan.Place {
			t.Errorf("outside the idea's thread: %+v", p)
		}
	}
	if len(thread) != 4 || len(alerts) != 2 { // taken, plan, created, spec; spec, PR ready
		t.Errorf("thread got %d: %q\nalerts got %d: %q", len(thread), thread, len(alerts), alerts)
	}
	// The inbox gets a note just after the chat apps do.
	inbox := []string{"decision", "idea", "pr_ready", "spec_written"}
	var kinds []string
	eventually(t, "the inbox", func() bool {
		ns, _, err := sv.st.Notices("local", 10)
		if err != nil {
			t.Fatal(err)
		}
		kinds = nil
		for _, n := range ns {
			kinds = append(kinds, n.Kind)
			if n.Kind == "spec_written" && !strings.HasPrefix(n.URL, link) {
				t.Errorf("notice %+v", n)
			}
		}
		slices.Sort(kinds)
		return len(kinds) >= len(inbox)
	})
	if !slices.Equal(kinds, inbox) {
		t.Errorf("inbox %q", kinds)
	}
	if u := lin.Unknown(); len(u) != 0 {
		t.Errorf("queries the fake does not know: %v", u)
	}
}

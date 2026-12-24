package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
	"github.com/Zovaris/smithy/apps/cli/internal/work/cards"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
	"github.com/Zovaris/smithy/apps/cli/internal/work/linear"
)

// answering makes every session answer reply; the result lists the messages they got.
func answering(sv *Server, reply string) func() []string {
	var mu sync.Mutex
	var got []string
	sv.Runners = func(string, string, string, string) (Runner, error) {
		return &fakeRunner{fn: func(_ context.Context, msg string, _ []Exchange, e Emit) (string, error) {
			mu.Lock()
			got = append(got, msg)
			mu.Unlock()
			e.Text(reply)
			return reply, nil
		}}, nil
	}
	return func() []string { mu.Lock(); defer mu.Unlock(); return slices.Clone(got) }
}

func talkServer(t *testing.T) (*Server, *chat) {
	t.Helper()
	t.Setenv("WARDEN_HOME", filepath.Join(os.Getenv("SMITHY_HOME"), "warden"))
	path := filepath.Join(t.TempDir(), "s.db")
	newTest(t, path)
	sv := reopen(t, path)
	return sv, newChatIn(t, sv, "chat")
}

// A conversation becomes an idea with #smithy, in the same thread; once the idea ended, a session that
// knows it answers there, and #smithy starts the next one.
func TestAConversationBecomesAnIdeaAndGoesOnAfterIt(t *testing.T) {
	withLinear(t, nil)
	sv, c := talkServer(t)
	heard := answering(sv, "Hola. A counter fits.")
	asked := make(chan PlanAsk, 2)
	sv.Plan = func(_ context.Context, _ string, q PlanAsk) (PlanReply, error) {
		asked <- q
		return plans("counter"), nil
	}
	c.say("1", "", "hola, a visit counter?")
	c.see("t1", "A counter fits.")
	c.say("2", "t1", "#smithy")
	plan := c.see("t1", "Build this?")
	if q := <-asked; q.Idea != "hola, a visit counter?" || !strings.Contains(q.Talk, "Person: hola, a visit counter?") || !strings.Contains(q.Talk, "smithy: Hola. A counter fits.") {
		t.Fatalf("the planner got %+v", q)
	}
	c.press(plan, planCancel, "5")
	rest(t, sv)
	c.say("3", "t1", "why not?")
	eventually(t, "the session in the idea's thread", func() bool { return len(heard()) == 2 })
	if m := heard()[1]; !strings.HasPrefix(m, "why not?\n\n<<<IDEA\n") || !strings.Contains(m, "A person stopped it") || !strings.Contains(m, "do counter") {
		t.Fatalf("it heard %q", m)
	}
	c.say("4", "t1", "and now?")
	eventually(t, "its next turn", func() bool { return len(heard()) == 3 })
	if m := heard()[2]; m != "and now?" {
		t.Fatalf("the same facts were sent again: %q", m)
	}
	n := 0
	for _, s := range sv.Sessions() {
		if s.Thread != "" {
			n++
			if s.Title != "why not?" || !strings.Contains(s.Instructions, "Only the people here approve") {
				t.Fatalf("session %+v", s)
			}
		}
	}
	if n != 1 {
		t.Fatalf("%d sessions in the idea's thread", n)
	}
	c.see("t1", "A counter fits.")
	c.say("5", "t1", "#smithy in red")
	eventually(t, "the second plan", func() bool { c.notes(); return len(sv.Pending()) == 1 })
	if q := <-asked; q.Idea != "in red" || !strings.Contains(q.Earlier, "do counter") || !strings.Contains(q.Talk, "Person: why not?") || strings.Contains(q.Talk, "<<<IDEA") {
		t.Fatalf("the planner got %+v", q)
	}
	c.notes()
	c.say("6", "t1", "cancel")
	if it := rest(t, sv); it.Text != "in red" || it.State != ideaDropped {
		t.Fatalf("the thread is not the new idea's: %+v", it)
	}
}

func TestAQuestionLeavesThePlanAndItsButtons(t *testing.T) {
	withLinear(t, nil)
	sv, c := talkServer(t)
	gate := make(chan struct{})
	sv.Plan = func(_ context.Context, _ string, q PlanAsk) (PlanReply, error) {
		switch {
		case q.Change == "":
			return plans("v1"), nil
		case strings.Contains(q.Change, "why"):
			<-gate
			return PlanReply{Answer: "Because it is small."}, nil
		}
		return plans("v2"), nil
	}
	c.say("1", "", "#smithy x")
	p := c.see("t1", "Build this?")
	id := sv.Pending()[0].ID
	typed := c.room.typed.Load()
	c.h.Now = func() time.Time { return time.Now().Add(time.Minute) }
	c.say("2", "t1", "why v1?")
	eventually(t, "that it is writing", func() bool { c.notes(); return c.room.typed.Load() > typed })
	gate <- struct{}{}
	c.see("t1", "Because it is small.")
	if it := rest(t, sv); it.Rev != 1 || it.Change != "" || len(sv.Pending()) != 1 || sv.Pending()[0].ID != id {
		t.Fatalf("after a question %+v", it)
	}
	// The same from another client; a change then replaces the plan.
	if o, err := sv.Answer(id, "use Bun", "web"); err != nil || !o.Won {
		t.Fatalf("%+v %v", o, err)
	}
	c.see("t1", "1. v2")
	if old, _ := c.room.last("200/t1", "1. v1"); !strings.Contains(old.upd, "changed, the new plan is below") {
		t.Fatalf("the old plan %+v", old)
	}
	c.press(p, planApprove, "5")
	if it := rest(t, sv); it.State != ideaPlanned || it.Rev != 2 {
		t.Fatalf("the old button counted: %+v", it)
	}
	// An approval does not wait for the answer to a question, which still comes.
	c.say("3", "t1", "why v2?")
	c.press(c.see("t1", "1. v2"), planApprove, "5")
	c.see("t1", "1 task created")
	gate <- struct{}{}
	eventually(t, "the late answer", func() bool {
		c.notes()
		c.room.mu.Lock()
		defer c.room.mu.Unlock()
		n := 0
		for _, p := range c.room.posts {
			if p.n.Text == "Because it is small." {
				n++
			}
		}
		return n == 2
	})
	if it := rest(t, sv); it.State != ideaDone || it.Rev != 2 {
		t.Fatalf("%+v", it)
	}
}

// block makes the first issue of the newest idea a launched one whose build ended blocked.
func block(t *testing.T, sv *Server, at time.Time) (key string) {
	t.Helper()
	st, err := auto.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range st.Ideas {
		key = i.Issues[0].Key
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "01-a.md"), []byte("# a\nModel: strong\n## What\n> old text\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(auto.StateFile())
	var raw map[string]any
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatal(err)
	}
	raw["launched"] = map[string]any{"2026-01-01": []auto.Launch{{Source: "linear", Key: key, ID: "TK-1", Title: "a", Batch: "auto-1", Item: "01", Dir: dir, At: at, Ended: at}}}
	b, _ = json.Marshal(raw)
	if err := os.WriteFile(auto.StateFile(), b, 0o600); err != nil {
		t.Fatal(err)
	}
	b, _ = json.Marshal(map[string]string{"tasks_dir": dir})
	if err := os.MkdirAll(filepath.Join(layout.WardenHome(), "auto-1"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(layout.WardenHome(), "auto-1", "batch.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := cards.Set("auto-1", "01", []string{"state=blocked", "note=bun is not installed"}); err != nil {
		t.Fatal(err)
	}
	sv.Ingest(events.Event{T: at, Kind: "stage", Batch: "auto-1", Item: "01", Detail: "blocked"}, "tail:events")
	return key
}

func TestABlockedTaskIsTalkedAboutAndTriedAgain(t *testing.T) {
	f := withLinear(t, map[string]string{"linear.team": "TK", "auto.enabled": "true", "auto.sources": "linear", "auto.statuses": "Approved"})
	f.States = append(f.States, "Approved/unstarted")
	linear.RegisterSource()
	sv, c := talkServer(t)
	heard := answering(sv, "Install bun.")
	sv.Plan = planner(plans("a", "b"))
	c.say("1", "", "#smithy x")
	c.press(c.see("t1", "Build this?"), planApprove, "5")
	c.see("t1", "2 issues created")
	at := time.Now()
	key := block(t, sv, at)
	p := c.see("t1", "bun is not installed")
	block(t, sv, at.Add(time.Second)) // told again while the question is open
	if n := len(sv.Pending()); n != 1 {
		t.Fatalf("%d questions", n)
	}
	c.say("2", "t1", "como lo arreglamos?")
	c.see("t1", "Install bun.")
	if m := heard(); len(m) != 1 || !strings.Contains(m[0], "bun is not installed") || !strings.Contains(m[0], "its button Try again") || !strings.Contains(m[0], "TK-2 b") {
		t.Fatalf("the session heard %q", m)
	}
	queue := func() []auto.Queued {
		st, err := auto.Load()
		if err != nil {
			t.Fatal(err)
		}
		return st.Queue
	}
	if len(queue()) != 0 || len(sv.Pending()) != 1 {
		t.Fatal("talking started or answered something")
	}
	// Not an agent's to ask or answer, and not a stranger's to press.
	if code, _ := post(t, serve(t, sv)+"/v1/asks", `{"id":"`+sv.Pending()[0].ID+`","question":"q","options":["Try again"]}`); code/100 == 2 {
		t.Fatal("an agent may ask for a blocked task")
	}
	c.press(p, againButton, "666")
	if len(sv.Pending()) != 1 {
		t.Fatal("a stranger's press counted")
	}
	c.press(p, againButton, "5")
	c.see("t1", "TK-1 starts again.")
	if q := queue(); len(q) != 1 || q[0].Key != key || !strings.Contains(q[0].Body, "do a") || q[0].Model != "strong" {
		t.Fatalf("queue %+v", q)
	}
	// A press on a question that came before the task started again changes nothing.
	sv.askBlocked(auto.Launched{Idea: sv.newest(), Issue: auto.IdeaIssue{ID: "TK-1"}}, "auto-1", "01", at.Add(time.Minute))
	c.say("3", "t1", "try again.")
	c.see("t1", "TK-1 was started again already.")
	if q := queue(); len(q) != 1 {
		t.Fatalf("queued twice: %+v", q)
	}
	sv.askBlocked(auto.Launched{Idea: sv.newest(), Issue: auto.IdeaIssue{ID: "TK-1"}}, "auto-1", "01", at.Add(time.Hour))
	c.say("4", "t1", "stop")
	if len(sv.Pending()) != 0 || len(heard()) != 1 {
		t.Fatalf("stop: %+v, heard %q", sv.Pending(), heard())
	}
}

// The packages a worker may not add by itself are allowed by the button of the message that names them,
// and only those.
func TestABlockedTaskAsksForItsPackages(t *testing.T) {
	f := withLinear(t, map[string]string{"linear.team": "TK", "auto.enabled": "true", "auto.sources": "linear", "auto.statuses": "Approved"})
	f.States = append(f.States, "Approved/unstarted")
	sv, c := talkServer(t)
	sv.Plan = planner(plans("a"))
	c.say("1", "", "#smithy x")
	c.press(c.see("t1", "Build this?"), planApprove, "5")
	c.see("t1", "1 issue created")
	want := func(names string) {
		b, _ := os.ReadFile(auto.StateFile())
		var raw map[string]any
		if err := json.Unmarshal(b, &raw); err != nil {
			t.Fatal(err)
		}
		raw["ideas"].(map[string]any)[sv.newest()].(map[string]any)["wanted"] = strings.Fields(names)
		b, _ = json.Marshal(raw)
		if err := os.WriteFile(auto.StateFile(), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want("left-pad @acme/ui")
	block(t, sv, time.Now())
	p := c.see("t1", "TK-1 needs the packages left-pad, @acme/ui.")
	if len(p.btns) != 3 || p.btns[0].Label != allowButton || !strings.Contains(p.n.Text, "bun is not installed") {
		t.Fatalf("asked %+v", p)
	}
	want("left-pad @acme/ui evil") // asked for after the message
	c.press(p, allowButton, "5")
	c.see("t1", "TK-1 starts again.")
	st, err := auto.Load()
	if err != nil {
		t.Fatal(err)
	}
	i := st.Ideas[sv.newest()]
	if !slices.Equal(i.Packages, []string{"left-pad", "@acme/ui"}) || !slices.Equal(i.Wanted, []string{"evil"}) || len(st.Queue) != 1 {
		t.Fatalf("idea %+v, queue %+v", i, st.Queue)
	}
}

func (sv *Server) newest() string {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	for id := range sv.ideas {
		return id
	}
	return ""
}

func TestAChatSessionTellsHowItIs(t *testing.T) {
	withLinear(t, nil)
	sv, c := talkServer(t)
	answering(sv, "ok")
	c.say("1", "", "hola")
	c.see("t1", "ok")
	sid := sv.Sessions()[0].ID
	eventually(t, "the turn's end", func() bool { return sv.Sessions()[0].Status == StatusDone })
	c.notes()
	at := func(used int64) {
		_, _ = sv.Append(KindSessionContext, sid, ContextReport{Used: used, Window: 100})
		_, _ = sv.Append(KindSessionStatus, sid, map[string]string{"status": StatusDone})
	}
	for _, n := range []int64{10, 52, 60, 85, 20, 55, 90} {
		at(n)
	}
	_, _ = sv.Append(KindSessionMessage, sid, map[string]string{"role": "agent", "text": "all at once"})
	_, _ = sv.Append(KindSessionStatus, sid, map[string]string{"status": StatusDone})
	_, _ = sv.Append(KindSessionCompaction, sid, compactionRecord{State: "running"})
	_, _ = sv.Append(KindSessionCompaction, sid, compactionRecord{State: "done", Summary: "s"})
	for range 2 {
		_, _ = sv.Append(KindSessionLimits, sid, PlanLimits{FiveHour: &PlanWindow{Utilization: 1, ResetsAt: 1796670000, Status: "rejected"}})
	}
	_, _ = sv.Append(KindSessionNotice, sid, map[string]string{"text": "claude usage limit → using codex (role main)", "fallback": "true"})
	_, _ = sv.Append(KindSessionStatus, sid, map[string]string{"status": StatusFailed, "detail": "no network"})
	c.notes()
	var got []string
	for _, p := range c.room.posts {
		got = append(got, p.n.Text)
	}
	want := []string{"ok", "Context at 52%.", "Context at 85%.", "all at once", "Compacted: earlier messages are now a summary.",
		"Usage limit reached until " + time.Unix(1796670000, 0).Format("Mon 15:04 MST") + ". Write again after that to go on.",
		"claude usage limit → using codex (role main)", "That failed: no network\nWrite again to go on."}
	if !slices.Equal(got, want) {
		t.Fatalf("told\n%q\nwant\n%q", got, want)
	}
}

func TestWhatFollowsRefuses(t *testing.T) {
	withLinear(t, nil)
	sv, c := talkServer(t)
	answering(sv, "ok")
	fail := errors.New("no plan came")
	sv.Plan = func(context.Context, string, PlanAsk) (PlanReply, error) { return PlanReply{}, fail }
	if err := sv.Intake(connect.Request{From: "s-0"}); err == nil || !strings.Contains(err.Error(), "no longer has this conversation") {
		t.Fatalf("an unknown conversation: %v", err)
	}
	c.say("1", "", "#smithy x")
	c.see("t1", "To try again, write #smithy here.")
	fail = nil
	sv.Plan = planner(plans("a"))
	c.say("2", "t1", "#smithy")
	c.see("t1", "Plan: x")
	c.say("3", "t1", "#smithy")
	c.see("t1", "the idea above is still being planned")
	c.say("4", "t1", "yes")
	c.see("t1", "1 task created")
	c.say("5", "t1", "#smithy")
	c.see("t1", "write after #smithy what to build next")
	c.say("6", "t1", "use 123456789:"+strings.Repeat("A", 35))
	c.see("t1", "That message was not taken: it looks like it carries a secret")
	if n := len(sv.Sessions()); n != 0 {
		t.Fatal(fmt.Sprint(n, " sessions got it"))
	}
}

package daemon

import (
	"context"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
	"github.com/Zovaris/smithy/apps/cli/internal/work/board"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
	"github.com/Zovaris/smithy/apps/cli/internal/work/linear"
	"github.com/Zovaris/smithy/apps/cli/internal/x/testkit"
)

// takeIdea hands q in and waits until the workers rest; it returns the newest idea.
func takeIdea(t *testing.T, sv *Server, q connect.Request) idea {
	t.Helper()
	if err := sv.Intake(q); err != nil {
		t.Fatal(err)
	}
	return rest(t, sv)
}

func rest(t *testing.T, sv *Server) idea {
	t.Helper()
	eventually(t, "the idea workers", func() bool { return !sv.ideasWorking() })
	sv.mu.Lock()
	defer sv.mu.Unlock()
	var last idea
	for _, it := range sv.ideas {
		if it.seq >= last.seq {
			last = *it
		}
	}
	return last
}

func plans(titles ...string) PlanReply {
	var r PlanReply
	for _, x := range titles {
		r.Tasks = append(r.Tasks, PlanTask{Title: x, Body: "do " + x})
	}
	return r
}

func planner(r PlanReply) func(context.Context, string, PlanAsk) (PlanReply, error) {
	return func(context.Context, string, PlanAsk) (PlanReply, error) { return r, nil }
}

// withLinear sets Linear up with settings, over the fake.
func withLinear(t *testing.T, settings map[string]string) *testkit.Linear {
	t.Helper()
	h := t.TempDir()
	t.Setenv("SMITHY_HOME", h)
	t.Setenv("SMITHY_CONFIG", filepath.Join(h, "config.json"))
	t.Setenv("LINEAR_API_KEY", "lin_api_test")
	t.Chdir(t.TempDir())
	for k, v := range settings {
		if err := config.Set(config.UserFile(), k, v); err != nil {
			t.Fatal(err)
		}
	}
	f := &testkit.Linear{Triage: true, States: []string{"Backlog/backlog", "Todo/unstarted", "Triage/triage"}}
	srv := httptest.NewServer(f)
	old := linear.Endpoint
	linear.Endpoint = srv.URL
	t.Cleanup(func() { linear.Endpoint = old; srv.Close() })
	return f
}

// reopen is the daemon started again over the same store.
func reopen(t *testing.T, path string) *Server {
	t.Helper()
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	sv, err := New(st, testToken, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	sv.Route = sv.RouteIntake(nil)
	sv.ideaWaits = []time.Duration{time.Millisecond}
	return sv
}

// room is an in-memory chat app: every channel message starts a thread of its own.
type room struct {
	mu    sync.Mutex
	posts []chatPost
}

type chatPost struct {
	place string // "<channel>" or "<channel>/<thread>"
	n     connect.Note
	btns  []connect.Button
	ref   string
	upd   string
}

func (r *room) Thread(_ context.Context, ch, title string) (string, error) {
	return "new-" + title, nil
}
func (r *room) StartChat(_ context.Context, ch string, in connect.Inbound, _ string) (string, error) {
	return "t" + in.Ref, nil
}
func (r *room) Link(_ context.Context, ch string, in connect.Inbound) string {
	return "https://chat.example/" + ch + "/" + in.Ref
}
func (r *room) Send(_ context.Context, ch, th string, n connect.Note, b []connect.Button) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	place := ch
	if th != "" {
		place += "/" + th
	}
	ref := "m" + strconv.Itoa(len(r.posts))
	r.posts = append(r.posts, chatPost{place: place, n: n, btns: b, ref: ref})
	return ref, nil
}
func (r *room) Update(_ context.Context, _, ref string, n connect.Note) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.posts {
		if r.posts[i].ref == ref {
			r.posts[i].upd = n.Text
		}
	}
	return nil
}
func (r *room) Receive(context.Context) ([]connect.Inbound, error) { return nil, nil }

// last is the newest post in place whose title or text has s.
func (r *room) last(place, s string) (chatPost, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, p := range slices.Backward(r.posts) {
		if p.place == place && strings.Contains(p.n.Title+"\n"+p.n.Text+"\n"+p.n.URL, s) {
			return p, true
		}
	}
	return chatPost{}, false
}

// chat is a daemon with a hub over an ideas channel (users 5) and an alerts channel (users 6) of
// one bot, as main wires them, on the in-memory app.
type chat struct {
	*testing.T
	sv    *Server
	h     *connect.Hub
	room  *room
	ideas *connect.Room
	file  string
}

func newChat(t *testing.T, sv *Server) *chat {
	t.Helper()
	if os.Getenv("LINEAR_API_KEY") != "lin_api_test" {
		withLinear(t, nil)
	}
	t.Setenv("DISCORD_API_KEY", strings.Repeat("A", 24)+".AbCdEf."+strings.Repeat("b", 27))
	if err := config.Set(config.UserFile(), config.ChannelsKey, `[{"name":"alerts","app":"discord","channel":"100","mode":"notify","users":["6"]},
		{"name":"ideas","app":"discord","channel":"200","mode":"ideas","users":["5"]}]`); err != nil {
		t.Fatal(err)
	}
	c := &chat{T: t, room: &room{}, file: filepath.Join(t.TempDir(), "connect.json")}
	c.use(sv)
	return c
}

func (c *chat) use(sv *Server) {
	c.Helper()
	conns, err := connect.FromConfig()
	if err != nil || len(conns) != 2 {
		c.Fatalf("%d channels: %v", len(conns), err)
	}
	for _, x := range conns {
		x.(*connect.Room).Bot = c.room
	}
	c.sv, c.ideas = sv, conns[1].(*connect.Room)
	c.h = &connect.Hub{Conns: append(conns, sv.Inbox()), File: c.file, Kinds: inboxKinds, Input: sv.Input, Intake: sv.Intake, Free: FreeAnswer,
		Answer: func(id, a, by string) error { _, err := sv.Answer(id, a, by); return err },
		Log:    func(l string) { c.Log(l) }}
	c.notes()
}

func (c *chat) notes() {
	c.Helper()
	if err := c.sv.NotesOnce(context.Background(), c.h); err != nil {
		c.Fatal(err)
	}
}

func (c *chat) say(ref, thread, text string) {
	c.h.Handle(context.Background(), c.ideas, connect.Inbound{Channel: "200", Ref: ref, Thread: thread, Text: text, By: "5"})
}

// see waits for a post with s in thread.
func (c *chat) see(thread, s string) chatPost {
	c.Helper()
	var p chatPost
	eventually(c.T, fmt.Sprintf("%q in %s", s, thread), func() bool {
		c.notes()
		var ok bool
		p, ok = c.room.last("200/"+thread, s)
		return ok
	})
	return p
}

func (c *chat) press(p chatPost, label, by string) {
	c.Helper()
	i := slices.IndexFunc(p.btns, func(b connect.Button) bool { return b.Label == label })
	if i < 0 {
		c.Fatalf("no %s button in %+v", label, p.btns)
	}
	c.h.Handle(context.Background(), c.ideas, connect.Inbound{Channel: "200", Ref: p.ref, Button: p.btns[i].Data, By: by})
}

func TestAClearIdeaBecomesALinearIssueWithItsLinkInTheThread(t *testing.T) {
	f := withLinear(t, map[string]string{"linear.team": "TK,OPS", "auto.mode": "all"})
	path := filepath.Join(t.TempDir(), "s.db")
	newTest(t, path)
	sv := reopen(t, path)
	sv.Plan = planner(plans("Dark mode"))
	c := newChat(t, sv)
	c.say("1", "", "nobody asked smithy")
	c.say("2", "", "#smithy dark mode in the shop")
	c.see("t2", "nothing is created without your yes")
	p := c.see("t2", "Create this issue in Linear team TK?")
	if !strings.Contains(p.n.Text, "1. Dark mode\n") || !strings.Contains(p.n.Text, "dark mode in the shop") || p.n.Kind != "decision" {
		t.Fatalf("plan %+v", p.n)
	}
	c.press(p, "yes", "6") // listed in the alerts channel only
	if rest(t, sv); f.Creates() != 0 {
		t.Fatal("created without a yes from a listed user")
	}
	c.press(p, "yes", "5")
	done := c.see("t2", "1 issue created")
	if done.n.URL != "https://linear.app/acme/issue/TK-1" || done.n.Text != "TK-1 · Dark mode" {
		t.Fatalf("result %+v", done.n)
	}
	is := f.Issues()
	if len(is) != 1 || is[0].State != "Triage" || !slices.Equal(is[0].Labels, []string{"intake"}) ||
		!strings.Contains(is[0].Body, "do Dark mode") || !strings.Contains(is[0].Body, "discord:5") ||
		!strings.Contains(is[0].Body, "(https://chat.example/200/2)") || !strings.Contains(is[0].Body, "> dark mode in the shop") {
		t.Fatalf("issue %+v", is)
	}
	if ts, _ := board.New(sv.st).List(""); len(ts) != 0 {
		t.Fatalf("also on the board: %+v", ts)
	}
	// Everything stayed in the thread, and the inbox has the plan and the link.
	for _, p := range c.room.posts {
		if p.place != "200/t2" {
			t.Fatalf("posted in %s: %+v", p.place, p.n)
		}
	}
	ns, _, err := sv.st.Notices("local", 10)
	if err != nil || len(ns) != 2 || ns[0].URL != "https://linear.app/acme/issue/TK-1" || ns[0].Session != "" || ns[1].Answered == "" || !strings.Contains(ns[1].Text, "1. Dark mode") {
		t.Fatalf("inbox %+v %v", ns, err)
	}
	c.say("3", "t2", "thanks!")
	c.see("t2", "This idea is closed")
	if u := f.Unknown(); len(u) != 0 {
		t.Fatalf("queries the fake does not know: %v", u)
	}
}

func TestAVagueIdeaAsksFirstInItsThread(t *testing.T) {
	f := withLinear(t, map[string]string{"linear.team": "TK"})
	path := filepath.Join(t.TempDir(), "s.db")
	newTest(t, path)
	sv := reopen(t, path)
	var asked []PlanAsk
	sv.Plan = func(_ context.Context, _ string, q PlanAsk) (PlanReply, error) {
		asked = append(asked, q)
		r := PlanReply{Questions: []string{"Which page?", "For whom?", "By when?", "Why?"}, Tasks: plans("guess").Tasks}
		return r, nil // it always asks: the code allows it once
	}
	c := newChat(t, sv)
	c.say("1", "", "#smithy make it better")
	q := c.see("t1", "Which page?")
	if !strings.Contains(q.n.Text, "1. Which page?\n2. For whom?\n3. By when?") || strings.Contains(q.n.Text, "Why?") || len(q.btns) != 0 || !strings.Contains(q.n.Text, "Reply in this thread") {
		t.Fatalf("questions %+v", q)
	}
	if it := rest(t, sv); it.State != ideaAsking || len(it.Tasks) != 0 || f.Creates() != 0 {
		t.Fatalf("before the answer %+v", it)
	}
	c.say("9", "t1", "the checkout, for guests, whenever") // no tag
	p := c.see("t1", "1. guess")
	if len(asked) != 2 || asked[1].Idea != "make it better" || asked[1].Answers != "the checkout, for guests, whenever" || len(asked[1].Questions) != 3 {
		t.Fatalf("planner got %+v", asked)
	}
	if got, _ := c.room.last("200/t1", "Which page?"); !strings.Contains(got.upd, "Answered: the checkout") {
		t.Fatalf("the question is still open: %+v", got)
	}
	c.say("10", "t1", "hmm")
	c.see("t1", "Answer yes or no")
	if rest(t, sv); f.Creates() != 0 {
		t.Fatal("created without a yes")
	}
	c.say("11", "t1", "Yes.")
	c.see("t1", "1 issue created")
	if b := f.Issues()[0].Body; !strings.Contains(b, "> the checkout, for guests") {
		t.Fatalf("body %q", b)
	}
	_ = p
}

func TestTwoIdeasTogetherAreBothPlannedInOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.db")
	newTest(t, path)
	sv := reopen(t, path)
	var mu sync.Mutex
	var order []string
	release := make(chan struct{})
	sv.Plan = func(_ context.Context, _ string, q PlanAsk) (PlanReply, error) {
		<-release
		mu.Lock()
		defer mu.Unlock()
		order = append(order, q.Idea)
		return plans(q.Idea), nil
	}
	c := newChat(t, sv)
	c.say("1", "", "#smithy one")
	eventually(t, "the planner", func() bool { sv.mu.Lock(); defer sv.mu.Unlock(); return sv.ideaNow != "" })
	c.say("2", "", "#smithy two")
	c.say("3", "", "#smithy idea: three")
	c.say("2", "", "#smithy two") // the app delivers it again
	c.say("4", "t2", "and a bit more")
	c.say("5", "t1", "too late")
	c.see("t1", "does not read this message")
	c.see("t3", "2 ideas are ahead")
	close(release)
	for _, x := range []string{"one", "two", "three"} {
		c.see("t"+map[string]string{"one": "1", "two": "2", "three": "3"}[x], "Plan for: "+x)
	}
	if !slices.Equal(order, []string{"one", "two\nand a bit more", "three"}) {
		t.Fatalf("planned %q", order)
	}
}

func TestQueueIsCappedAndSaysSoInTheThread(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.db")
	newTest(t, path)
	sv := reopen(t, path)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	sv.Ctx = ctx // the workers never start
	c := newChat(t, sv)
	for i := range MaxIdeas {
		c.say(strconv.Itoa(i), "", "#smithy idea "+strconv.Itoa(i))
	}
	c.say("99", "", "#smithy one too many")
	c.see("t99", "20 ideas are waiting already")
	sv.mu.Lock()
	n := len(sv.ideas)
	sv.mu.Unlock()
	if n != MaxIdeas {
		t.Fatalf("%d ideas stored", n)
	}
	tok := "123456789:" + strings.Repeat("A", 35)
	c.say("100", "", "#smithy use "+tok)
	if p := c.see("t100", "carries a secret"); strings.Contains(p.n.Text, tok) {
		t.Fatal("the secret was repeated")
	}
	evs, _ := sv.st.Since(0)
	for _, e := range evs {
		if strings.Contains(string(e.Data), tok) {
			t.Fatalf("the secret was stored: %s", e.Kind)
		}
	}
}

func TestQueueSurvivesARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.db")
	newTest(t, path)
	sv := reopen(t, path)
	ctx, stop := context.WithCancel(context.Background())
	sv.Ctx = ctx
	started := make(chan struct{}, 9)
	sv.Plan = func(ctx context.Context, _ string, _ PlanAsk) (PlanReply, error) {
		started <- struct{}{}
		<-ctx.Done()
		return PlanReply{}, ctx.Err()
	}
	c := newChat(t, sv)
	c.say("1", "", "#smithy one")
	c.say("2", "", "#smithy two")
	<-started
	stop() // the daemon stops while it plans the first
	rest(t, sv)

	sv2 := reopen(t, path)
	var got []string
	sv2.Plan = func(_ context.Context, _ string, q PlanAsk) (PlanReply, error) {
		got = append(got, q.Idea)
		return plans(q.Idea), nil
	}
	c.use(sv2)
	sv2.ResumeIdeas()
	c.see("t1", "Plan for: one")
	c.see("t2", "Plan for: two")
	sv3 := reopen(t, path) // and once more, with both plans waiting
	c.use(sv3)
	sv3.ResumeIdeas()
	rest(t, sv3)
	c.notes()
	if !slices.Equal(got, []string{"one", "two"}) || len(sv3.Pending()) != 2 {
		t.Fatalf("planned %q, pending %+v", got, sv3.Pending())
	}
	n := 0
	for _, p := range c.room.posts {
		if strings.Contains(p.n.Text, "Plan for:") {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("%d plans posted", n)
	}
}

// A crash after any step of creating three issues, then a restart, gives each of them once.
func TestCrashWhileCreatingNeverRepeatsAnIssue(t *testing.T) {
	for _, lost := range []int{1, 2, 3} {
		t.Run(strconv.Itoa(lost), func(t *testing.T) {
			f := withLinear(t, map[string]string{"linear.team": "TK"})
			path := filepath.Join(t.TempDir(), "s.db")
			newTest(t, path)
			sv := reopen(t, path)
			sv.Plan = planner(plans("a", "b", "c"))
			ctx, crash := context.WithCancel(context.Background())
			sv.Ctx = ctx
			// The lost-th issue is made on Linear, its answer is lost and the daemon dies there.
			f.Fault = func(n int) string {
				if n == lost {
					crash()
					return "lost"
				}
				return ""
			}
			it := takeIdea(t, sv, connect.Request{Text: "x", By: "discord:5"})
			if _, err := sv.Answer(it.planID(), "yes", "discord:5"); err != nil {
				t.Fatal(err)
			}
			rest(t, sv)
			if n := len(f.Issues()); n != lost {
				t.Fatalf("%d issues at the crash", n)
			}
			sv2 := reopen(t, path)
			if err := sv2.Resume(); err != nil {
				t.Fatal(err)
			}
			sv2.ResumeIdeas()
			if it = rest(t, sv2); it.State != ideaDone {
				t.Fatalf("after the restart %+v", it)
			}
			var titles []string
			for _, i := range f.Issues() {
				titles = append(titles, i.Title)
			}
			if !slices.Equal(titles, []string{"a", "b", "c"}) {
				t.Fatalf("issues %q", titles)
			}
		})
	}
}

func TestAYesRecordedBeforeACrashIsCarriedOutOnce(t *testing.T) {
	f := withLinear(t, map[string]string{"linear.team": "TK"})
	path := filepath.Join(t.TempDir(), "s.db")
	newTest(t, path)
	sv := reopen(t, path)
	sv.Plan = planner(plans("a"))
	it := takeIdea(t, sv, connect.Request{Text: "x", By: "discord:5"})
	sv.Route = nil // it dies between the answer and its hand-over
	if _, err := sv.Answer(it.planID(), "yes", "discord:5"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		sv2 := reopen(t, path)
		_ = sv2.Resume()
		sv2.ResumeIdeas()
		rest(t, sv2)
	}
	if len(f.Issues()) != 1 {
		t.Fatalf("issues %+v", f.Issues())
	}
}

func TestAPartialFailureSaysWhatExistsAndTriesAgain(t *testing.T) {
	f := withLinear(t, map[string]string{"linear.team": "TK"})
	path := filepath.Join(t.TempDir(), "s.db")
	newTest(t, path)
	sv := reopen(t, path)
	sv.Plan = planner(plans("a", "b", "c"))
	down := true
	f.Fault = func(n int) string {
		if n > 1 && down {
			return "error"
		}
		return ""
	}
	c := newChat(t, sv)
	c.say("1", "", "#smithy x")
	c.press(c.see("t1", "Plan for"), "yes", "5")
	p := c.see("t1", "Not created:")
	if want := "Created:\nTK-1 · a\nhttps://linear.app/acme/issue/TK-1\nNot created:\n- b\n- c\nReason: linear: cannot create the issue\nTry again?"; !strings.Contains(p.n.Text, want) {
		t.Fatalf("told %q", p.n.Text)
	}
	if n := f.Creates(); n != 3 { // a, then b twice
		t.Fatalf("%d tries", n)
	}
	c.press(p, "try again", "5")
	eventually(t, "the second report", func() bool {
		c.notes()
		q, _ := c.room.last("200/t1", "Not created:")
		return q.ref != p.ref
	})
	down = false
	c.say("7", "t1", "try again")
	c.see("t1", "3 issues created")
	if len(f.Issues()) != 3 {
		t.Fatalf("issues %+v", f.Issues())
	}
	if ts, _ := board.New(sv.st).List(""); len(ts) != 0 {
		t.Fatalf("a failing Linear fell back to the board: %+v", ts)
	}
}

func TestIdeasGoToTheBoardWithoutLinear(t *testing.T) {
	for name, set := range map[string]map[string]string{"no team": nil, "no key": {"linear.team": "TK"}} {
		t.Run(name, func(t *testing.T) {
			f := withLinear(t, set)
			if name == "no key" {
				t.Setenv("LINEAR_API_KEY", "")
			}
			path := filepath.Join(t.TempDir(), "s.db")
			newTest(t, path)
			sv := reopen(t, path)
			sv.Plan = planner(plans("a", "b"))
			it := takeIdea(t, sv, connect.Request{Text: "idea text", By: "telegram:5", URL: "https://t.me/c/1/2"})
			q := sv.Pending()[0].Question
			if !strings.Contains(q, "Add these 2 tasks to the board?") {
				t.Fatalf("question %q", q)
			}
			r, o := sv.RouteIntake(nil), Outcome{Answer: "yes"}
			for range 2 {
				if err := r(Decision{ID: it.planID()}, o); err != nil {
					t.Fatal(err)
				}
				rest(t, sv)
			}
			ts, _ := board.New(sv.st).List("")
			if len(ts) != 2 || ts[0].Title != "a" || !slices.Equal(ts[0].Labels, []string{"intake"}) || !strings.Contains(ts[0].Body, "https://t.me/c/1/2") || !strings.Contains(ts[1].Body, "> idea text") {
				t.Fatalf("tasks %+v", ts)
			}
			if f.Creates() != 0 {
				t.Fatal("went to Linear too")
			}
			// Crash before the keys were stored: the marks find what exists.
			sv.mu.Lock()
			x := sv.ideas[it.ID]
			x.State, x.Tasks[0].Key, x.Tasks[1].Key = ideaCreating, "", ""
			sv.workIdeas()
			sv.mu.Unlock()
			if it := rest(t, sv); it.State != ideaDone || it.Tasks[1].Key != "B-2" {
				t.Fatalf("again %+v", it)
			}
			if ts, _ := board.New(sv.st).List(""); len(ts) != 2 {
				t.Fatalf("%d tasks after a second run", len(ts))
			}
		})
	}
}

// With board.linear_sync the issue is one held board task, by any number of syncs, and starts only
// once a person approves it.
func TestACreatedIssueStaysOneHeldTaskOnASyncedBoard(t *testing.T) {
	f := withLinear(t, map[string]string{"linear.team": "TK", "linear.states": "triage,backlog,unstarted", "board.linear_sync": "true",
		"auto.mode": "all", "auto.sources": "board,linear", "auto.statuses": "Approved"})
	sv := reopen(t, store.DefaultPath())
	sv.Plan = planner(plans("a"))
	it := takeIdea(t, sv, connect.Request{Text: "x", By: "discord:5"})
	if !strings.Contains(sv.Pending()[0].Question, "move one to Approved or add the label auto") {
		t.Fatalf("question %q", sv.Pending()[0].Question)
	}
	if _, err := sv.Answer(it.planID(), "yes", "me"); err != nil {
		t.Fatal(err)
	}
	rest(t, sv)
	linear.RegisterSource()
	board.RegisterSource()
	poll := func(want int) {
		t.Helper()
		s, err := auto.LoadSettings()
		if err != nil {
			t.Fatal(err)
		}
		srcs, err := s.Open("")
		if err != nil {
			t.Fatal(err)
		}
		if got, err := auto.Poll(s, srcs, t.Output()); err != nil || len(got) != want {
			t.Fatalf("queued %+v %v, want %d", got, err, want)
		}
		if ts, _ := board.New(sv.st).List(""); len(ts) != 1 {
			t.Fatalf("%d board tasks", len(ts))
		}
	}
	poll(0)
	poll(0)
	f.Edit("TK-1", func(i *testkit.LinearIssue) { i.State, i.StateType = "Approved", "unstarted" })
	// Both sources would each offer an approved issue, idea or not, so one is on from here.
	if err := config.Set(config.UserFile(), "auto.sources", "board"); err != nil {
		t.Fatal(err)
	}
	poll(1)
}

func TestIntakeFailuresAreToldInTheThread(t *testing.T) {
	tok := "123456789:" + strings.Repeat("A", 35)
	for name, c := range map[string]struct {
		r    PlanReply
		err  error
		want string
	}{
		"planner":            {err: errors.New("planner: exit status 1"), want: "planner: exit status 1"},
		"planner secret":     {err: errors.New("bad key " + tok), want: "the planner failed"},
		"no tasks":           {want: "no tasks"},
		"secret in a task":   {r: PlanReply{Tasks: []PlanTask{{Title: "ok"}, {Title: "b", Body: "with " + tok}}}, want: "task 2 looks like it carries a secret"},
		"secret in question": {r: PlanReply{Questions: []string{"is it " + tok}}, want: "carry a secret"},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "s.db")
			newTest(t, path)
			sv := reopen(t, path)
			sv.Plan = func(context.Context, string, PlanAsk) (PlanReply, error) { return c.r, c.err }
			ch := newChat(t, sv)
			ch.say("1", "", "#smithy x")
			if p := ch.see("t1", c.want); strings.Contains(p.n.Text, tok) || p.n.Title != "Idea not planned" {
				t.Fatalf("told %+v", p.n)
			}
			if len(sv.Pending()) != 0 {
				t.Fatalf("pending %+v", sv.Pending())
			}
		})
	}
}

func TestNoCreatesNothingAndOtherDecisionsPassThrough(t *testing.T) {
	sv := reopen(t, filepath.Join(t.TempDir(), "s.db"))
	sv.Plan = planner(plans("x"))
	var passed []string
	sv.Route = sv.RouteIntake(func(d Decision, _ Outcome) error { passed = append(passed, d.ID); return nil })
	it := takeIdea(t, sv, connect.Request{Text: "idea", By: "a:1"})
	if _, err := sv.Answer(it.planID(), "maybe", "a:1"); err == nil {
		t.Fatal("an answer that is no option counted")
	}
	if _, err := sv.Answer(it.planID(), "no", "a:1"); err != nil {
		t.Fatal(err)
	}
	if it = rest(t, sv); it.State != ideaDropped {
		t.Fatalf("after no %+v", it)
	}
	if ts, _ := board.New(sv.st).List(""); len(ts) != 0 {
		t.Fatalf("tasks on no: %+v", ts)
	}
	for _, id := range []string{"decide:b/v1/q", "ask:mcp-1"} {
		_ = sv.Ask(id, "?", []string{"a"})
		_, _ = sv.Answer(id, "a", "me")
	}
	if !slices.Equal(passed, []string{"decide:b/v1/q", "ask:mcp-1"}) {
		t.Fatalf("passed %v", passed)
	}
}

func TestASecretInAnAnswerDropsTheIdea(t *testing.T) {
	sv := reopen(t, filepath.Join(t.TempDir(), "s.db"))
	sv.Plan = planner(PlanReply{Questions: []string{"Which?"}})
	it := takeIdea(t, sv, connect.Request{Text: "x", By: "a:1"})
	if _, err := sv.Answer(it.askID(), "use 123456789:"+strings.Repeat("A", 35), "a:1"); err != nil {
		t.Fatal(err)
	}
	if it = rest(t, sv); it.State != ideaFailed || it.Answers != "" || !strings.Contains(it.Error, "secret") {
		t.Fatalf("%+v", it)
	}
}

// A plan recorded by the smithy before this one still adds its tasks to the board.
func TestAPlanFromBeforeTheUpdateStillCounts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.db")
	sv := reopen(t, path)
	if _, err := sv.Append(KindIntake, "", map[string]any{"id": "intake:abcdef012345", "idea": "old", "by": "telegram:5", "tasks": []PlanTask{{Title: "t"}}}); err != nil {
		t.Fatal(err)
	}
	_ = sv.Ask("intake:abcdef012345", "Plan for: old", []string{"yes", "no"})
	sv2 := reopen(t, path)
	sv2.ResumeIdeas()
	if len(sv2.Pending()) != 1 {
		t.Fatalf("pending %+v", sv2.Pending())
	}
	if _, err := sv2.Answer("intake:abcdef012345", "yes", "telegram:5"); err != nil {
		t.Fatal(err)
	}
	rest(t, sv2)
	if ts, _ := board.New(sv2.st).List(""); len(ts) != 1 || ts[0].Title != "t" {
		t.Fatalf("tasks %+v", ts)
	}
}

func TestEveryPlannedTaskFitsTheMessage(t *testing.T) {
	withLinear(t, nil)
	long := func(n int) string { return strings.Repeat("x", n) }
	it := idea{ID: "idea-0", Team: "TK", Text: long(2000)}
	for i := range MaxPlanTasks {
		it.Tasks = append(it.Tasks, ideaTask{PlanTask: PlanTask{Title: strconv.Itoa(i) + long(119), Body: long(2000)}, Key: "TK-1000" + strconv.Itoa(i), URL: "https://linear.app/acme/issue/TK-1000" + strconv.Itoa(i) + "/" + long(80)})
	}
	made, _ := it.made()
	for name, s := range map[string]string{"plan": it.planText(), "result": strings.Join(made, "\n")} {
		if n := len([]rune(s)); n > 1800 {
			t.Errorf("%s is %d characters", name, n)
		}
		for i := range MaxPlanTasks {
			if !strings.Contains(s, strconv.Itoa(i)+"xxx") {
				t.Errorf("%s lacks task %d", name, i)
			}
		}
	}
	it.Tasks = it.Tasks[:2]
	if s := it.planText(); !strings.Contains(s, long(290)) {
		t.Errorf("a short plan drops its descriptions:\n%s", s)
	}
}

func TestIdeaRelayedToASavedServerKeepsItsThread(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	newTest(t, path)
	sv := reopen(t, path)
	box, boxHS := newTest(t, filepath.Join(t.TempDir(), "box.db"))
	box.Plan = planner(plans("remote task"))
	box.Route = box.RouteIntake(nil)
	sv.Servers = func() ([]RemoteServer, error) {
		return []RemoteServer{{Name: "box", URL: boxHS.URL, Token: testToken}}, nil
	}
	c := newChat(t, sv)
	c.h.Remotes = sv.HubRemotes
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go sv.RunRemoteNotes(ctx, c.h, 50*time.Millisecond)
	eventually(t, "cursor", func() bool { x, _ := sv.st.Cursor(remoteNotesSource("box")); return x != "" })
	c.ideas.Trigger = connect.TriggerAll
	c.say("1", "", "/server box")
	c.say("2", "", "from chat")
	p := c.see("t2", "1. remote task")
	if !strings.HasPrefix(p.n.Title, "[box] ") {
		t.Fatalf("title %q", p.n.Title)
	}
	c.press(p, "yes", "5")
	c.see("t2", "1 task created")
	ts, _ := board.New(box.st).List("")
	if len(ts) != 1 || !strings.Contains(ts[0].Body, "discord:5") || !strings.Contains(ts[0].Body, "https://chat.example/200/2") {
		t.Fatalf("on box %+v", ts)
	}
}

// The yes or no names what a person does next, by the settings smithy auto runs with.
func TestThePlanNamesTheNextStep(t *testing.T) {
	spec := map[string]string{"auto.spec_statuses": "Accepted, Ready to spec"}
	both := map[string]string{"auto.spec_statuses": "Accepted", "auto.statuses": "Approved"}
	for _, c := range []struct {
		name, team string
		set        map[string]string
		want, not  string
	}{
		{"label", "TK", map[string]string{"auto.label": "go"}, "to have smithy auto build one, add the label go.", "move one"},
		{"status", "TK", map[string]string{"auto.statuses": "Approved"}, "to have smithy auto build one, move one to Approved or add the label auto.", "spec"},
		{"spec, then status", "TK", both, "move one to Accepted and smithy auto writes its spec; then to Approved to have it built.", "label"},
		{"spec only", "TK", spec, "move one to Accepted and smithy auto writes its spec.", "built"},
		{"board", "", map[string]string{"auto.statuses": "Approved"}, "to have smithy auto build one, remove its label intake and give it the label auto.", "Approved"},
		{"board, mode all", "", map[string]string{"auto.mode": "all"}, "to have smithy auto build one, remove its label intake.", "label auto"},
		{"board, spec", "", both, "give one the status Accepted (smithy board set <id> --status) and smithy auto writes its spec; then to Approved to have it built.", "label"},
	} {
		t.Run(c.name, func(t *testing.T) {
			withLinear(t, c.set)
			it := idea{ID: "idea-0", Team: c.team, Tasks: []ideaTask{{PlanTask: PlanTask{Title: "a"}}}}
			got := it.planText()
			if _, next, _ := strings.Cut(got, "Nothing starts by itself: "); next != c.want || strings.Contains(next, c.not) {
				t.Fatalf("question %q", got)
			}
		})
	}
}

// A backlog status named like the spec step is skipped: an issue made there would get a spec at once.
func TestANewIssueNeverLandsInTheSpecStep(t *testing.T) {
	f := withLinear(t, map[string]string{"linear.team": "TK", "auto.statuses": "Approved", "auto.spec_statuses": "accepted", "auto.spec_review_status": "Spec in review"})
	f.Triage, f.States = false, []string{"Accepted/backlog", "Spec in review/backlog", "Approved/backlog", "Backlog/backlog"}
	path := filepath.Join(t.TempDir(), "s.db")
	newTest(t, path)
	sv := reopen(t, path)
	sv.Plan = planner(plans("a"))
	it := takeIdea(t, sv, connect.Request{Text: "x", By: "discord:5"})
	if _, err := sv.Answer(it.planID(), "yes", "me"); err != nil {
		t.Fatal(err)
	}
	if rest(t, sv); len(f.Issues()) != 1 || f.Issues()[0].State != "Backlog" {
		t.Fatalf("issues %+v", f.Issues())
	}
}

// The end of a spec is told in the thread of the idea its issue came from, whichever source had it, and
// nowhere for any other issue.
func TestASpecIsToldInTheIdeasThread(t *testing.T) {
	f := withLinear(t, map[string]string{"linear.team": "TK", "auto.statuses": "Approved"})
	path := filepath.Join(t.TempDir(), "s.db")
	newTest(t, path)
	sv := reopen(t, path)
	sv.Plan = planner(plans("a", "b"))
	c := newChat(t, sv)
	c.say("1", "", "#smithy x")
	c.press(c.see("t1", "Plan for"), "yes", "5")
	c.see("t1", "2 issues created")
	if len(f.Issues()) != 2 {
		t.Fatalf("issues %+v", f.Issues())
	}
	sv = reopen(t, path) // the link is kept over a restart
	c.use(sv)
	at := time.Now()
	n := func() int { c.room.mu.Lock(); defer c.room.mu.Unlock(); return len(c.room.posts) }
	before := n()
	sv.Ingest(events.Event{T: at, Kind: "spec_written", Source: "linear", ID: "TK-20", PR: "https://linear.app/acme/issue/TK-20/x"}, "tail:events")
	sv.Ingest(events.Event{T: at, Kind: "spec_written", Source: "github", ID: "TK-2"}, "tail:events")
	sv.Ingest(events.Event{T: at, Kind: "spec_written", Source: "board", ID: "B-1", PR: "https://linear.app/acme/issue/TK-20/x"}, "tail:events")
	if c.notes(); n() != before {
		t.Fatalf("told about another issue: %+v", c.room.posts[before:])
	}
	sv.Ingest(events.Event{T: at, Kind: "spec_failed", Source: "linear", ID: "TK-1", Detail: "given up after 2 runs"}, "tail:events")
	if p := c.see("t1", "The spec of TK-1 was not written: given up after 2 runs"); !strings.Contains(p.n.Text, "\nhttps://linear.app/acme/issue/TK-1") {
		t.Fatalf("told %q", p.n.Text)
	}
	sv.Ingest(events.Event{T: at, Kind: "spec_written", Source: "board", ID: "B-7", PR: "https://linear.app/acme/issue/TK-2/renamed"}, "tail:events")
	c.see("t1", "The spec of TK-2 is written. Read it there and edit what you like. Move it to Approved to have it built.")
	if n() != before+2 {
		t.Fatalf("posts %+v", c.room.posts[before:])
	}
}

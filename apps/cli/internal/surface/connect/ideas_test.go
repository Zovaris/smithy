package connect

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// ideaFlow plays an idea on a real connector and its fake server: the message comes in, the server
// (here the test) asks a question, gets the reply, posts a plan and gets the yes.
type ideaFlow struct {
	h     *Hub
	did   *log
	taken []Request
	fail  error
}

func newIdeaFlow(t *testing.T, cs ...Connector) *ideaFlow {
	f := &ideaFlow{h: hub(t, cs...), did: &log{}}
	f.h.Free = func(id string) bool { return strings.HasPrefix(id, "ask:") }
	f.h.Intake = func(q Request) error { f.taken = append(f.taken, q); return f.fail }
	f.h.Input = func(s, text, by string) error { f.did.add("input " + text + " " + by); return nil }
	f.h.Answer = func(id, a, by string) error { f.did.add("answer " + a + " " + by); return nil }
	f.h.Start = func(q Request) (string, error) { t.Error("an idea started a session"); return "", nil }
	return f
}

func (f *ideaFlow) receive(t *testing.T, r *Room, n int) {
	t.Helper()
	for range n {
		ins, err := r.Receive(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		for _, in := range ins {
			if to := f.h.route(r, in); to != nil {
				f.h.Handle(context.Background(), to, in)
			}
		}
	}
}

func (f *ideaFlow) ask() {
	id := f.taken[len(f.taken)-1].ID
	f.h.Notify(context.Background(), Note{Key: "q", Kind: "decision", Session: id, Title: "Questions", Text: "1. Which page?", Decision: "ask:" + id})
}

func (f *ideaFlow) plan() string {
	id := f.taken[len(f.taken)-1].ID
	f.h.Notify(context.Background(), Note{Key: "p", Kind: "decision", Session: id, Title: "Plan", Text: "1. Dark mode", Decision: "intake:" + id, Options: []string{"yes", "no"}})
	return handle("intake:"+id) + ":0"
}

func (f *ideaFlow) want(t *testing.T, by, link string) {
	t.Helper()
	q := f.taken[0]
	app, _, _ := strings.Cut(by, ":")
	if len(f.taken) != 1 || q.Text != "dark mode" || q.By != by || q.Source != app || q.URL != link || q.Project != "/code/shop" || !IsIdea(q.ID) {
		t.Errorf("intake got %+v", f.taken)
	}
	if got := f.did.all(); !slices.Equal(got, []string{"input the checkout " + by, "answer yes " + by}) {
		t.Errorf("came back %q", got)
	}
}

func ideasRoom(b Bot, app, id, user string) *Room {
	c := Channel{Name: "ideas", App: app, ID: id, Mode: ModeIdeas, Project: "/code/shop", Users: []string{user}}
	if err := c.check(); err != nil {
		panic(err)
	}
	return &Room{Channel: c, Bot: b}
}

func TestIdeaFlowOnDiscord(t *testing.T) {
	t.Parallel()
	a := &guildAPI{thread: map[string]string{}, ref: map[string]string{}, data: map[string]string{}}
	rest := httptest.NewServer(a)
	t.Cleanup(rest.Close)
	src := &Discord{Token: dTok, API: rest.URL, guilds: map[string]string{"200": "9"}}
	r := ideasRoom(src, "discord", "200", "5")
	src.Channels = []Channel{r.Channel}
	f := newIdeaFlow(t, r)
	ctx := context.Background()
	in := func(s string) {
		var ev dEvent
		if err := json.Unmarshal([]byte(s), &ev); err != nil {
			t.Fatal(err)
		}
		if x, ok := src.event(ev, nil); ok {
			if to := f.h.route(r, x); to != nil {
				f.h.Handle(ctx, to, x)
			}
		}
	}
	in(said("9", "200", "50", "5", "#smithy dark mode"))
	in(said("9", "200", "50", "5", "#smithy dark mode")) // delivered twice
	th := a.get(a.thread, "200")
	f.ask()
	in(said("9", th, "51", "5", "the checkout"))
	in(said("9", th, "52", "6", "not listed"))
	data := f.plan()
	in(pressed("9", th, a.get(a.ref, th), "5", data))
	f.want(t, "discord:5", "https://discord.com/channels/9/200/50")
	if got := a.sentTo(th); len(got) != 2 || len(a.sentTo("200")) != 0 {
		t.Fatalf("in the thread %q, in the channel %q", got, a.sentTo("200"))
	}
}

func TestIdeaFlowOnSlack(t *testing.T) {
	s, api, sock := slackTest(t)
	r := ideasRoom(s, "slack", "C123456", "U1")
	s.Channels = []Channel{r.Channel}
	f := newIdeaFlow(t, r)
	msg := func(ts, thread, text string) string {
		return `{"envelope_id":"e` + ts + `","type":"events_api","payload":{"event":{"type":"message","user":"U1","channel":"C123456","text":"` + text + `","ts":"` + ts + `","thread_ts":"` + thread + `"}}}`
	}
	sock.send <- msg("10.1", "", "#smithy dark mode")
	f.receive(t, r, 1)
	f.ask()
	sock.send <- msg("11.1", "10.1", "the checkout")
	f.receive(t, r, 1)
	data := f.plan()
	sock.send <- `{"envelope_id":"b","type":"interactive","payload":{"type":"block_actions","user":{"id":"U1"},"channel":{"id":"C123456"},"message":{"ts":"100.2"},"actions":[{"value":"` + data + `"}]}}`
	f.receive(t, r, 1)
	f.want(t, "slack:U1", "https://acme.slack.com/archives/C123456/p101")
	api.mu.Lock()
	defer api.mu.Unlock()
	for i, m := range api.calls {
		if m == "chat.postMessage" && api.bodies[i]["thread_ts"] != "10.1" {
			t.Errorf("posted outside the thread: %v", api.bodies[i])
		}
	}
}

func TestIdeaFlowOnTelegram(t *testing.T) {
	t.Parallel()
	api := &botAPI{}
	b := tg(t, api)
	r := ideasRoom(b, "telegram", "-100600", "5")
	b.Channels = []Channel{r.Channel}
	f := newIdeaFlow(t, r)
	next := func(id, rest string) {
		api.mu.Lock()
		api.updates = `[{"update_id":` + id + `,` + rest + `}]`
		api.mu.Unlock()
		f.receive(t, r, 1)
	}
	msg := func(id, extra, text string) string {
		return `"message":{"message_id":` + id + `,"from":{"id":5},"chat":{"id":-100600}` + extra + `,"text":"` + text + `"}`
	}
	next("1", msg("3", "", "#smithy dark mode"))
	f.ask()
	next("2", msg("4", `,"message_thread_id":77,"is_topic_message":true`, "the checkout"))
	data := f.plan()
	next("3", `"callback_query":{"id":"c","from":{"id":5},"data":"`+data+`","message":{"message_id":9,"chat":{"id":-100600}}}`)
	f.want(t, "telegram:5", "https://t.me/c/600/3")
	api.mu.Lock()
	defer api.mu.Unlock()
	for i, m := range api.calls {
		if m == "sendMessage" && api.forms[i]["message_thread_id"] != "77" {
			t.Errorf("posted outside the topic: %v", api.forms[i])
		}
	}
}

// A chat without topics cannot give an idea a thread: the main chat serves, by replies and buttons.
func TestIdeaWithoutAThreadStaysInItsChannel(t *testing.T) {
	t.Parallel()
	api := &botAPI{fail: "createForumTopic"}
	b := tg(t, api)
	b.Channels = []Channel{tgChan("5")}
	r := &Room{Channel: b.Channels[0], Bot: b}
	f := newIdeaFlow(t, r)
	f.h.Handle(context.Background(), r, Inbound{Channel: "-100500", Ref: "3", Text: "idea: dark mode", By: "5"})
	if len(f.taken) != 1 || f.taken[0].Text != "dark mode" {
		t.Fatalf("the idea: prefix in an old notifications chat: %+v", f.taken)
	}
	f.ask()
	f.h.Handle(context.Background(), r, Inbound{Channel: "-100500", Ref: "4", ReplyTo: "9", Text: "the checkout", By: "5"})
	if got := f.did.all(); !slices.Equal(got, []string{"answer the checkout telegram:5"}) {
		t.Fatalf("reply %q", got)
	}
}

func TestIdeaPrefixInASlackChatChannel(t *testing.T) {
	t.Parallel()
	s := &Slack{}
	c := Channel{Name: "chat", App: "slack", ID: "C222222", Mode: ModeChat, Users: []string{"U1"}}
	if err := c.check(); err != nil {
		t.Fatal(err)
	}
	s.Base, s.Client = "http://127.0.0.1:1", &http.Client{}
	r := &Room{Channel: c, Bot: s}
	f := newIdeaFlow(t, r)
	// Slack names a channel message's own id as its thread.
	f.h.Handle(context.Background(), r, Inbound{Channel: "C222222", Thread: "10.1", Ref: "10.1", Text: "idea: dark mode", By: "U1"})
	if len(f.taken) != 1 || f.taken[0].Text != "dark mode" || f.taken[0].URL != "" {
		t.Fatalf("intake got %+v", f.taken)
	}
}

func TestOnlyTheIdeasOwnChannelGetsItsNotes(t *testing.T) {
	t.Parallel()
	bot := &chatFake{}
	mk := func(app, id string, kinds ...string) *Room {
		c := Channel{Name: id, App: app, ID: id, Mode: ModeNotify, Users: []string{"5"}, Kinds: kinds}
		if app == "telegram" {
			c.Mode = ModeIdeas
		}
		if err := c.check(); err != nil {
			t.Fatal(err)
		}
		return &Room{Channel: c, Bot: ideaBot{bot}}
	}
	own, alerts := mk("telegram", "-1007"), mk("discord", "8", "decision", KindIdea)
	f := newIdeaFlow(t, own, alerts)
	f.h.Handle(context.Background(), own, Inbound{Ref: "3", Text: "#smithy dark mode", By: "5"})
	f.plan()
	id := f.taken[0].ID
	f.h.Notify(context.Background(), Note{Key: "done", Kind: KindIdea, Session: id, Title: "1 issue created"})
	if len(bot.sent) != 2 || !strings.HasPrefix(bot.sent[0], "-1007/chat:t-3|decision") || !strings.HasPrefix(bot.sent[1], "-1007/chat:t-3|idea") {
		t.Fatalf("sent %q", bot.sent)
	}
	// One that came from no channel here is asked where decisions go.
	f.h.Notify(context.Background(), Note{Key: "other", Kind: "decision", Session: IdeaPrefix + "x", Title: "Plan", Options: []string{"yes"}, Decision: "intake:x"})
	if len(bot.sent) != 3 || !strings.HasPrefix(bot.sent[2], "8/") {
		t.Fatalf("sent %q", bot.sent)
	}
}

func TestAnIdeaThatIsNotTakenSaysWhyAndCanComeAgain(t *testing.T) {
	t.Parallel()
	c := &chatFake{fake: fake{name: "a"}}
	f := newIdeaFlow(t, c)
	f.fail = errors.New("20 ideas are waiting already")
	in := Inbound{Chat: true, Ref: "m1", Text: "idea: dark mode", By: "5"}
	f.h.Handle(context.Background(), c, in)
	if len(c.sent) != 1 || !strings.HasPrefix(c.sent[0], "chat:t-m1|idea|Idea not taken") || c.texts[0] != "20 ideas are waiting already" {
		t.Fatalf("told %q %q", c.sent, c.texts)
	}
	f.fail = nil
	f.h.Handle(context.Background(), c, in)
	f.h.Handle(context.Background(), c, in)
	if len(f.taken) != 2 || f.taken[0].ID != f.taken[1].ID {
		t.Fatalf("taken %+v", f.taken)
	}
}

// ideaBot puts a chatFake behind the Bot interface, with the channel in front of the thread.
type ideaBot struct{ f *chatFake }

func (b ideaBot) Thread(ctx context.Context, _, title string) (string, error) {
	return b.f.Thread(ctx, title, title)
}
func (b ideaBot) StartChat(ctx context.Context, _ string, in Inbound, title string) (string, error) {
	return b.f.StartChat(ctx, in, title)
}
func (b ideaBot) Send(ctx context.Context, ch, th string, n Note, bs []Button) (string, error) {
	return b.f.Send(ctx, ch+"/"+th, n, bs)
}
func (b ideaBot) Update(ctx context.Context, _, ref string, n Note) error {
	return b.f.Update(ctx, ref, n)
}
func (b ideaBot) Receive(ctx context.Context) ([]Inbound, error) { return b.f.Receive(ctx) }

// People see the name an app gives them, never an id, and a name cannot carry a link or a mention.
func TestNamesAreShownNotIDs(t *testing.T) {
	for name, want := range map[string]string{
		"Ana López":                       "Ana López on Discord",
		"":                                "someone on Discord",
		"[x](https://evil.example) @here": "xhttps://evil.example here on Discord",
		strings.Repeat("n", 90):           strings.Repeat("n", 39) + "… on Discord",
	} {
		h := &Hub{people: map[string]string{"discord:5": ShownName(name)}}
		if got := h.who("discord:5"); got != want {
			t.Errorf("%q is shown as %q, want %q", name, got, want)
		}
	}
	h := &Hub{}
	for by, want := range map[string]string{"local": "local", "me@example.com": "me@example.com", "smithy proxy": "smithy proxy", "timeout": "timeout"} {
		if got := h.who(by); got != want {
			t.Errorf("%q is shown as %q", by, got)
		}
	}
}

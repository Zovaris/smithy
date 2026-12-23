package connect

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/auth"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

const (
	tgA, tgB = "101:" + "AAAA", "202:" + "BBBB"
	dTokB    = "MTIzNDU2Nzg5MDEyMzQ1Njc4B.GabcdB.abcdefghijklmnopqrstuvwxyB"
)

// cloud is Telegram and Discord with every account in them: what anyone says in a channel, a bot
// too, reaches every bot there, as on the real ones (Telegram even hides bots from each other).
type cloud struct {
	t       *testing.T
	mu      sync.Mutex
	n       int
	bad     map[string]bool             // refused tokens
	queue   map[string][]map[string]any // Telegram updates by token
	polls   map[string]int              // getUpdates running now, by token
	twice   bool                        // a token had two receivers at once
	posts   []string                    // "<token> <channel>[/<thread>] <text>"
	conns   map[string]chan string      // Discord gateways by token
	started int
}

var botNames = map[string]string{tgA: "alpha_bot", tgB: "beta_bot", dTok: "77", dTokB: "88"}

func newCloud(t *testing.T) *cloud {
	cl := &cloud{t: t, bad: map[string]bool{}, queue: map[string][]map[string]any{}, polls: map[string]int{}, conns: map[string]chan string{}}
	tg, api, gw := httptest.NewServer(http.HandlerFunc(cl.telegram)), httptest.NewServer(http.HandlerFunc(cl.discord)), httptest.NewServer(http.HandlerFunc(cl.gateway))
	was := []string{TelegramAPI, DiscordAPI, DiscordGateway}
	TelegramAPI, DiscordAPI, DiscordGateway = tg.URL, api.URL, "ws"+strings.TrimPrefix(gw.URL, "http")+"/"
	t.Cleanup(func() {
		TelegramAPI, DiscordAPI, DiscordGateway = was[0], was[1], was[2]
		for _, s := range []*httptest.Server{tg, api, gw} {
			s.CloseClientConnections()
			s.Close()
		}
	})
	return cl
}

func (cl *cloud) id() int { cl.n++; return 1000 + cl.n }

func (cl *cloud) telegram(w http.ResponseWriter, r *http.Request) {
	tok, method, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/bot"), "/")
	r.ParseForm()
	cl.mu.Lock()
	defer cl.mu.Unlock()
	if cl.bad[tok] {
		w.WriteHeader(401)
		w.Write([]byte(`{"ok":false,"description":"Unauthorized"}`))
		return
	}
	var res any = true
	switch method {
	case "getMe":
		res = map[string]any{"username": botNames[tok]}
	case "createForumTopic":
		res = map[string]any{"message_thread_id": cl.id()}
	case "sendMessage":
		id, th := cl.id(), r.PostForm.Get("message_thread_id")
		cl.posts = append(cl.posts, tok+" "+strings.TrimSuffix(r.PostForm.Get("chat_id")+"/"+th, "/")+" "+r.PostForm.Get("text"))
		cl.tgSay(tok, r.PostForm.Get("chat_id"), th, 9, true, r.PostForm.Get("text"), id)
		res = map[string]any{"message_id": id}
	case "getUpdates":
		// The server learns a moment late that a client hung up.
		for end := time.Now().Add(150 * time.Millisecond); cl.polls[tok] > 0; {
			if time.Now().After(end) {
				cl.twice = true
				break
			}
			cl.mu.Unlock()
			time.Sleep(2 * time.Millisecond)
			cl.mu.Lock()
		}
		cl.polls[tok]++
		off, _ := strconv.Atoi(r.PostForm.Get("offset"))
		var out []map[string]any
		for end := time.Now().Add(600 * time.Millisecond); ; {
			out = []map[string]any{}
			for _, u := range cl.queue[tok] {
				if u["update_id"].(int) >= off {
					out = append(out, u)
				}
			}
			cl.queue[tok] = out
			if len(out) > 0 || time.Now().After(end) || r.Context().Err() != nil {
				break
			}
			cl.mu.Unlock()
			time.Sleep(5 * time.Millisecond)
			cl.mu.Lock()
		}
		cl.polls[tok]--
		res = out
	}
	b, _ := json.Marshal(map[string]any{"ok": true, "result": res})
	w.Write(b)
}

// tgSay queues a message for every Telegram bot but its sender; cl.mu is held.
func (cl *cloud) tgSay(sender, chat, thread string, from int, bot bool, text string, id int) {
	c, _ := strconv.Atoi(chat)
	m := map[string]any{"message_id": id, "chat": map[string]any{"id": c}, "from": map[string]any{"id": from, "is_bot": bot}, "text": text}
	if th, _ := strconv.Atoi(thread); th != 0 {
		m["message_thread_id"], m["is_topic_message"] = th, true
	}
	for i, tok := range []string{tgA, tgB} {
		if tok != sender {
			// Update ids are each bot's own.
			cl.queue[tok] = append(cl.queue[tok], map[string]any{"update_id": id + (1-i)*500000, "message": m})
		}
	}
}

// say is user 5 writing in a channel, or in a thread of it on Telegram.
func (cl *cloud) say(app, channel, thread, text string) {
	cl.mu.Lock()
	defer cl.mu.Unlock()
	if app == "telegram" {
		cl.tgSay("", channel, thread, 5, false, text, cl.id())
		return
	}
	cl.dSay(channel, `"id":"5"`, text)
}

func (cl *cloud) dSay(channel, author, text string) {
	c, _ := json.Marshal(text)
	for _, ch := range cl.conns {
		ch <- fmt.Sprintf(`{"op":0,"s":2,"t":"MESSAGE_CREATE","d":{"id":"%d","channel_id":"%s","guild_id":"1","author":{%s},"content":%s}}`, cl.n+5000, channel, author, c)
	}
	cl.n++
}

func (cl *cloud) discord(w http.ResponseWriter, r *http.Request) {
	tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bot ")
	var body struct{ Content string }
	_ = json.NewDecoder(r.Body).Decode(&body)
	p := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	cl.mu.Lock()
	defer cl.mu.Unlock()
	switch {
	case cl.bad[tok]:
		w.WriteHeader(401)
		w.Write([]byte(`{"message":"401: Unauthorized"}`))
	case r.Method == "GET":
		w.Write([]byte(`{"guild_id":"1"}`))
	default:
		if p[len(p)-1] == "messages" {
			cl.posts = append(cl.posts, tok+" "+p[1]+" "+body.Content)
			cl.dSay(p[1], `"id":"`+botNames[tok]+`","bot":true`, body.Content)
		}
		fmt.Fprintf(w, `{"id":"%d"}`, cl.id())
	}
}

func (cl *cloud) gateway(w http.ResponseWriter, r *http.Request) {
	g := &gateway{evs: make(chan string, 64)}
	go func() {
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(2 * time.Millisecond) {
			g.mu.Lock()
			sent := strings.Join(g.sent, "")
			g.mu.Unlock()
			for _, tok := range []string{dTok, dTokB} {
				if strings.Contains(sent, tok) {
					g.evs <- `{"op":0,"s":1,"t":"READY","d":{"user":{"id":"` + botNames[tok] + `"}}}`
					cl.mu.Lock()
					cl.conns[tok] = g.evs
					cl.started++
					cl.mu.Unlock()
					return
				}
			}
		}
	}()
	g.ServeHTTP(w, r)
	cl.mu.Lock()
	for tok, c := range cl.conns {
		if c == g.evs {
			delete(cl.conns, tok)
		}
	}
	cl.mu.Unlock()
}

func (cl *cloud) refuse(tok string, on bool) { cl.mu.Lock(); cl.bad[tok] = on; cl.mu.Unlock() }

func (cl *cloud) sent() []string { cl.mu.Lock(); defer cl.mu.Unlock(); return slices.Clone(cl.posts) }

func (cl *cloud) gateways() int { cl.mu.Lock(); defer cl.mu.Unlock(); return len(cl.conns) }

func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("never: " + what)
		}
	}
}

// home is an empty smithy home with chs as its channels.
func home(t *testing.T, chs string) string {
	t.Helper()
	cfg := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("SMITHY_CONFIG", cfg)
	t.Setenv("SMITHY_HOME", t.TempDir())
	for _, k := range []string{"TELEGRAM_API_KEY", "SLACK_API_KEY", "SLACK_APP_API_KEY", "DISCORD_API_KEY"} {
		t.Setenv(k, "")
	}
	if chs != "" {
		if err := os.WriteFile(cfg, []byte(`{"connect":{"channels":`+chs+`}}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return cfg
}

func keys(t *testing.T, kv ...string) {
	t.Helper()
	for i := 0; i < len(kv); i += 2 {
		if err := auth.Set(kv[i], kv[i+1]); err != nil {
			t.Fatal(err)
		}
	}
}

// runHub runs the configured channels and records what they start and which session hears what.
func runHub(t *testing.T) (*Hub, *log) {
	t.Helper()
	cs, err := FromConfig()
	if err != nil {
		t.Log(err)
	}
	did := &log{}
	n := 0
	h := &Hub{Conns: cs, File: File(), Log: func(l string) { t.Log(l) },
		Input:  func(s, text, by string) error { did.add("input " + s + "=" + text); return nil },
		Intake: func(q Request) error { did.add("idea " + q.Text); return nil },
		Start: func(q Request) (string, error) {
			n++
			did.add("start " + q.Prompt + ": " + q.Text)
			return "s" + strconv.Itoa(n), nil
		}}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { h.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	return h, did
}

const fourBots = `[
 {"name":"tg a","app":"telegram","channel":"-1001","mode":"chat","users":["5","9"],"prompt":"tgA"},
 {"name":"tg b","app":"telegram","bot":"beta","channel":"-1001","mode":"chat","users":["5","9"],"prompt":"tgB"},
 {"name":"d a","app":"discord","channel":"100","mode":"chat","users":["5","77","88"],"prompt":"dA"},
 {"name":"d b","app":"discord","bot":"beta","channel":"100","mode":"chat","users":["5","77","88"],"prompt":"dB"},
 {"name":"d b2","app":"discord","bot":"beta","channel":"200","mode":"chat","users":["5"],"prompt":"dB2"}]`

// The ticket's first two criteria end to end: two Telegram and two Discord bots at once, two of
// them in one channel each.
func TestTwoBotsPerAppRunAtOnceAndOneAnswers(t *testing.T) {
	home(t, fourBots)
	keys(t, "telegram", tgA, "telegram:beta", tgB, "discord", dTok, "discord:beta", dTokB)
	cl := newCloud(t)
	h, did := runHub(t)
	until(t, "both gateways", func() bool { return cl.gateways() == 2 })
	for i, m := range [][4]string{
		{"telegram", "-1001", "hey @beta_bot one", "start tgB: hey @beta_bot one"},
		{"telegram", "-1001", "@Alpha_bot two", "start tgA: @Alpha_bot two"},
		{"telegram", "-1001", "#smithy three", "start tgA: #smithy three"},
		{"telegram", "-1001", "four", "start tgA: four"},
		{"discord", "100", "<@88> five", "start dB: <@88> five"},
		{"discord", "100", "<@77> six", "start dA: <@77> six"},
		{"discord", "100", "smithy: seven", "start dA: smithy: seven"},
		{"discord", "200", "eight", "start dB2: eight"},
	} {
		cl.say(m[0], m[1], "", m[2])
		if got := did.wait(t, i+1)[i]; got != m[3] {
			t.Fatalf("%q did %q, want %q", m[2], got, m[3])
		}
	}
	// Every answer is in the channel now, where the other bot reads it, tag and all: no loop.
	for i := 1; i <= 8; i++ {
		h.Reply(context.Background(), "s"+strconv.Itoa(i), "1", "answer #smithy @beta_bot @alpha_bot")
	}
	cl.say("telegram", "-1001", "", "somebody @else_where")
	time.Sleep(400 * time.Millisecond)
	if got := did.all(); len(got) != 8 {
		t.Fatalf("a bot answered a bot, or two answered one message: %q", got[8:])
	}
	by := map[string]int{}
	for _, p := range cl.sent() {
		tok, _, _ := strings.Cut(p, " ")
		by[tok]++
	}
	if by[tgA] != 3 || by[tgB] != 1 || by[dTok] != 2 || by[dTokB] != 2 {
		t.Fatalf("answers by bot %v", by)
	}
	if cl.twice {
		t.Fatal("a token had two receivers")
	}
}

func TestARefusedTokenTurnsOffOnlyItsBot(t *testing.T) {
	home(t, fourBots)
	keys(t, "telegram", tgA, "telegram:beta", tgB, "discord", dTok, "discord:beta", dTokB)
	cl := newCloud(t)
	cl.refuse(tgA, true)
	cl.refuse(dTok, true)
	h, did := runHub(t)
	until(t, "the refusals", func() bool {
		return strings.Contains(h.Problem("telegram/-1001"), "Unauthorized") && strings.Contains(h.Problem("discord/100"), "Unauthorized") && cl.gateways() == 1
	})
	if p := h.Problem("telegram:beta/-1001") + h.Problem("discord:beta/200") + h.BotProblem("discord:beta"); p != "" {
		t.Fatalf("the other bots: %q", p)
	}
	// The next bot in the list takes over what is not for a bot by name.
	cl.say("telegram", "-1001", "", "#smithy one")
	cl.say("telegram", "-1001", "", "@alpha_bot two")
	did.wait(t, 1)
	cl.say("discord", "100", "", "three")
	if got := did.wait(t, 2); !slices.Equal(got, []string{"start tgB: #smithy one", "start dB: three"}) {
		t.Fatalf("got %q", got)
	}
	h.Notify(context.Background(), Note{Key: "k", Kind: "blocked"})
	if h.Queued() != 0 {
		t.Fatal("notes pile up for a bot that is off")
	}
	// A new token brings it back; what the other bot already took is not taken twice.
	cl.refuse(tgA, false)
	cs, err := Build(h.Conns)
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range cs { // as a replaced token does: a new connection
		if r := c.(*Room); r.BotKey() == "telegram" {
			cs[i] = &Room{Channel: r.Channel, Bot: &Telegram{Token: tgA, Channels: r.Bot.(*Telegram).Channels}}
		}
	}
	h.Reload(cs)
	if got := did.wait(t, 3)[2:]; !slices.Equal(got, []string{"start tgA: @alpha_bot two"}) {
		t.Fatalf("after the token was mended %q", got)
	}
	time.Sleep(200 * time.Millisecond)
	if got := did.all(); len(got) != 3 || h.Problem("telegram/-1001") != "" {
		t.Fatalf("%q %q", got, h.Problem("telegram/-1001"))
	}
}

func TestABadStoredTokenIsItsBotsProblemAlone(t *testing.T) {
	home(t, `[{"name":"a","app":"telegram","channel":"-1001","mode":"chat"},
 {"name":"b","app":"telegram","bot":"beta","channel":"-1002","mode":"chat"},
 {"name":"c","app":"telegram","bot":"gone","channel":"-1003","mode":"chat"},
 {"name":"s","app":"slack","bot":"beta","channel":"C0123456","mode":"chat"},
 {"name":"t","app":"telegram","bot":"twin","channel":"-1004","mode":"chat"}]`)
	keys(t, "telegram", tgA, "telegram:beta", "nonsense", "telegram:twin", tgA, "slack:beta", "xoxb-1-abc")
	v := Read()
	got := map[string]string{}
	for _, s := range v.Channels {
		got[s.Name] = s.Err
	}
	for name, want := range map[string]string{"a": "", "b": "not a bot token", "c": "smithy auth set telegram:gone", "s": "smithy auth set slack_app:beta", "t": "same token as the bot default"} {
		if want == "" && got[name] != "" || !strings.Contains(got[name], want) {
			t.Errorf("%s: %q, want %q", name, got[name], want)
		}
	}
	cs, err := FromConfig()
	if len(cs) != 1 || cs[0].Name() != "telegram/-1001" || err == nil {
		t.Fatalf("%v %v", cs, err)
	}
	if strings.Contains(err.Error(), "nonsense") {
		t.Fatal("a token in an error")
	}
	var bots []string
	for _, b := range v.Bots {
		bots = append(bots, fmt.Sprintf("%s:%d:%v:%v", b.Key(), b.Channels, b.Stored, b.Err == ""))
	}
	if strings.Join(bots, " ") != "telegram:1:true:true telegram:beta:1:true:false telegram:gone:1:false:false telegram:twin:1:true:false slack:beta:1:true:false" {
		t.Fatalf("%q", bots)
	}
}

// room is a channel at C1 on a fake bot of its own.
func room(name, bot, mode, trigger string, users ...string) *Room {
	c := Channel{Name: name, App: "slack", Bot: bot, ID: "C1", Mode: mode, Trigger: trigger, Users: append(users, "U1")}
	if err := c.check2(); err != nil {
		panic(err)
	}
	c.shared = true
	return &Room{Channel: c, Bot: &fakeBot{}}
}

// check2 is check for the short ids of these tests.
func (c *Channel) check2() error {
	id := c.ID
	c.ID = "C0123456"
	err := c.check()
	c.ID = id
	return err
}

func TestWhoAnswersInASharedChannel(t *testing.T) {
	t.Parallel()
	a, b := room("a", "default", ModeChat, TriggerTag), room("b", "beta", ModeChat, TriggerAll, "U2")
	n := room("n", "alerts", ModeNotify, "")
	for _, c := range []struct {
		what string
		in   func(r *Room) Inbound
		want string
	}{
		{"a tag goes to the first in the list", func(*Room) Inbound { return Inbound{Text: "#smithy x", By: "U1"} }, "a"},
		{"no tag: the first that lets it in", func(*Room) Inbound { return Inbound{Text: "x", By: "U1"} }, "b"},
		{"a user only b hears", func(*Room) Inbound { return Inbound{Text: "#smithy x", By: "U2"} }, "b"},
		{"a mention of b", func(r *Room) Inbound {
			if r == b {
				return Inbound{Text: "<@B> #smithy x", Mention: "<@B>", By: "U1"}
			}
			return Inbound{Text: "<@B> #smithy x", Others: true, By: "U1"}
		}, "b"},
		{"a mention of both", func(*Room) Inbound { return Inbound{Text: "<@A> <@B> x", Mention: "<@A>", Others: true, By: "U1"} }, "ab"},
		{"a mention of a person", func(*Room) Inbound { return Inbound{Text: "#smithy <@U9> x", Others: true, By: "U1"} }, ""},
	} {
		h := hub(t, n, a, b)
		got := ""
		h.Start = func(q Request) (string, error) { return "s", nil }
		for _, r := range []*Room{b, n, a} { // whichever bot hears it first
			in := c.in(r)
			in.Channel, in.Ref = "C1", "9"
			start := h.Start
			h.Start = func(q Request) (string, error) { got += r.Channel.Name; return start(q) }
			h.Handle(context.Background(), r, in)
			h.Start = start
		}
		if len(got) == 2 {
			got = "ab"
		}
		if got != c.want {
			t.Errorf("%s: %q answered, want %q", c.what, got, c.want)
		}
	}
}

func TestAThreadStaysItsBots(t *testing.T) {
	t.Parallel()
	a, b := room("a", "default", ModeChat, TriggerAll), room("b", "beta", ModeChat, TriggerAll)
	h := hub(t, a, b)
	var got []string
	h.Start = func(q Request) (string, error) {
		got = append(got, "start "+q.Text)
		return "s" + strconv.Itoa(len(got)), nil
	}
	h.Input = func(s, text, _ string) error { got = append(got, s+" "+text); return nil }
	h.Answer = func(id, answer, _ string) error { got = append(got, id+"="+answer); return nil }
	h.Free = func(string) bool { return true }
	ctx := context.Background()
	say := func(in Inbound, to string) {
		in.Channel, in.By = "C1", "U1"
		for _, r := range []*Room{b, a} {
			x := in
			if to != "" {
				x.Others = r.Channel.Name != to
				if !x.Others {
					x.Mention = "<@" + to + ">"
				}
			}
			h.Handle(ctx, r, x)
		}
	}
	say(Inbound{Text: "hello", Ref: "1"}, "")                   // a opens a thread
	say(Inbound{Text: "more", Ref: "2", Thread: "c-C1-1"}, "")  // a's session
	say(Inbound{Text: "help", Ref: "3", Thread: "c-C1-1"}, "b") // b is called in
	say(Inbound{Text: "again", Ref: "4", Thread: "c-C1-1"}, "") // still a's
	say(Inbound{Text: "you", Ref: "5", Thread: "c-C1-1"}, "b")  // b's own session there
	h.Notify(ctx, Note{Key: "d", Kind: KindChat, Session: "s3", Decision: "d1", Options: []string{"yes", "no"}})
	ref := h.st.Decisions[handle("d1")].Refs["slack:beta/C1"]
	say(Inbound{Text: "maybe", Ref: "6", ReplyTo: ref}, "") // an answer to b's question
	want := []string{"start hello", "s1 more", "start help", "s1 again", "s3 you", "d1=maybe"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	// The same after a restart.
	h2 := hub(t, a, b)
	h2.File, h2.Input = h.File, h.Input
	h = h2
	say(Inbound{Text: "back", Ref: "7", Thread: "c-C1-1"}, "")
	if got[len(got)-1] != "s1 back" || len(got) != 7 {
		t.Fatalf("after a restart %q", got)
	}
}

func TestReloadKeepsThreadsAndUntouchedConnections(t *testing.T) {
	home(t, fourBots)
	keys(t, "telegram", tgA, "telegram:beta", tgB, "discord", dTok, "discord:beta", dTokB)
	cl := newCloud(t)
	h, did := runHub(t)
	until(t, "both gateways", func() bool { return cl.gateways() == 2 })
	cl.say("telegram", "-1001", "", "start here")
	did.wait(t, 1)
	thread := func() string {
		h.mu.Lock()
		defer h.mu.Unlock()
		return h.load().Threads["telegram/-1001|s1"]
	}
	until(t, "the thread", func() bool { return thread() != "" })

	v := Read()
	c := v.Channels[0].Channel
	c.Name, c.Prompt = "renamed", "new"
	if from, to, err := Save(v.Rev, Target{At: v.Channels[0].At}, c); err != nil || from != to {
		t.Fatal(from, to, err)
	}
	was := h.Conns
	cs, err := Build(was)
	if err != nil {
		t.Fatal(err)
	}
	same := 0
	for i := range cs {
		if cs[i] == was[i] {
			same++
		}
	}
	if same != 4 {
		t.Fatalf("%d of 5 rooms kept their connection, want 4", same)
	}
	h.Reload(cs)
	cl.say("telegram", "-1001", thread(), "go on")
	cl.say("telegram", "-1001", "", "and a new one")
	got := did.wait(t, 3)[1:]
	slices.Sort(got)
	if !slices.Equal(got, []string{"input s1=go on", "start new: and a new one"}) {
		t.Fatalf("%q", got)
	}
	if again, _ := Build(h.Conns); !slices.Equal(again, h.Conns) {
		t.Fatal("nothing changed, yet the connections would")
	}
	cl.mu.Lock()
	defer cl.mu.Unlock()
	if cl.twice || cl.started != 2 {
		t.Fatalf("two receivers for a token (%v), or Discord reconnected (%d)", cl.twice, cl.started)
	}
}

func TestAChannelMovedToAnotherBotKeepsItsThreads(t *testing.T) {
	t.Parallel()
	b := room("a", "beta", ModeChat, TriggerAll)
	b.shared = false
	h := hub(t, b)
	h.mu.Lock()
	st := h.load()
	st.Threads["slack/C1|s1"], st.Chats["slack/C1|s1"] = "7", true
	st.Decisions["x"] = &decision{ID: "d", Refs: map[string]string{"slack/C1": "8"}, At: time.Now()}
	st.Queue = []*queued{{Conn: "slack/C1", Note: Note{Key: "q"}}}
	h.mu.Unlock()
	h.Rekey("slack/C1", "slack:beta/C1")
	var got string
	h.Input = func(s, text, _ string) error { got = s + " " + text; return nil }
	h.Handle(context.Background(), b, Inbound{Channel: "C1", Thread: "7", Text: "hi", By: "U1"})
	if got != "s1 hi" || !h.IsChat("s1") || st.Decisions["x"].Refs["slack:beta/C1"] != "8" || st.Queue[0].Conn != "slack:beta/C1" {
		t.Fatalf("%q %+v", got, st)
	}
}

func TestTelegramOffsetIsTheBotsOwn(t *testing.T) {
	t.Parallel()
	f := filepath.Join(t.TempDir(), "o")
	os.WriteFile(f, []byte("41\n"), 0o600) // as v0.32 wrote it
	a := &Telegram{Token: tgA, OffsetFile: f}
	if a.loadOffset(); a.offset != 41 {
		t.Fatal(a.offset)
	}
	a.saveOffset()
	b := &Telegram{Token: tgB, OffsetFile: f}
	if b.loadOffset(); b.offset != 0 {
		t.Fatal("another bot's offset would skip its messages")
	}
}

func TestNamesInText(t *testing.T) {
	t.Parallel()
	tg := &Telegram{me: "alpha_bot"}
	for msg, want := range map[string]bool{"hi": false, "@alpha_bot hi": false, "@Beta_bot": true, "/idea@beta_bot x": true, "mail a@example.com": false, "@alpha_bot and @beta_bot": true} {
		if tg.others(msg) != want {
			t.Errorf("telegram %q: %v", msg, !want)
		}
	}
	d := &Discord{me: "7"}
	for msg, want := range map[string]bool{"hi <#5>": false, "<@7> <@!7>": false, "<@!8> hi": true} {
		if d.others(msg) != want {
			t.Errorf("discord %q: %v", msg, !want)
		}
	}
	s := &Slack{Channels: []Channel{{ID: "C1", Users: []string{"U1"}}}}
	var e slackEnvelope
	json.Unmarshal([]byte(`{"type":"events_api","payload":{"event":{"type":"message","user":"U1","channel":"C1","text":"<@UB> hi","ts":"1"},"authorizations":[{"user_id":"UA","is_bot":true}]}}`), &e)
	if in := s.inbound(e); len(in) != 1 || !in[0].Others || in[0].Mention != "" {
		t.Fatalf("%+v", in)
	}
	e.Payload.Auths[0].User = "UB"
	if in := s.inbound(e); len(in) != 1 || in[0].Others || in[0].Mention != "<@UB>" {
		t.Fatalf("%+v", in)
	}
	e.Payload.Event.BotID = "B1"
	if in := s.inbound(e); len(in) != 0 {
		t.Fatalf("a bot was heard: %+v", in)
	}
}

func TestBotTokens(t *testing.T) {
	home(t, `[{"name":"a","app":"slack","bot":"beta","channel":"C0123456","mode":"chat"}]`)
	field := func(err error) string {
		if f, ok := err.(*FieldError); ok { //nolint:errorlint // returned as is
			return f.Field
		}
		return fmt.Sprint(err)
	}
	for _, c := range []struct{ app, bot, tok, sock, want string }{
		{"slack", "beta", "xoxb-1-a", "", "socket"},
		{"slack", "beta", "", "xapp-1-a", "token"},
		{"slack", "beta", "xapp-1-a", "xapp-1-a", "token"},
		{"slack", "Be ta", "xoxb-1-a", "xapp-1-a", "bot"},
		{"irc", "beta", "x", "", "app"},
		{"slack", "beta", "xoxb-1-a", "xapp-1-a", "<nil>"},
		{"slack", "beta", "", "xapp-1-b", "<nil>"},
		{"slack", "other", "xoxb-1-a", "xapp-1-c", "token"},
	} {
		if got := field(SaveBot(c.app, c.bot, c.tok, c.sock)); got != c.want {
			t.Errorf("%+v: %s", c, got)
		}
	}
	if auth.Stored("slack:beta") != "xoxb-1-a" || auth.Stored("slack_app:beta") != "xapp-1-b" || auth.Stored("slack:other") != "" {
		t.Fatal("not stored as asked")
	}
	if b, _ := os.ReadFile(config.UserFile()); strings.Contains(string(b), "xoxb") {
		t.Fatal("a token in the config")
	}
	if _, err := RemoveBot("slack", "beta"); err == nil || !strings.Contains(err.Error(), "in use by a") {
		t.Fatalf("a bot in use: %v", err)
	}
	v := Read()
	if _, err := Remove(v.Rev, Target{At: 0}); err != nil {
		t.Fatal(err)
	}
	if ok, err := RemoveBot("slack", "beta"); !ok || err != nil || auth.Stored("slack:beta")+auth.Stored("slack_app:beta") != "" {
		t.Fatal(ok, err)
	}
}

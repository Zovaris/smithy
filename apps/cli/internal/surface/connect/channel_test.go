package connect

import (
	"context"
	"encoding/json"
	"errors"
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

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

// log is a list tests append to from the hub's goroutines.
type log struct {
	mu sync.Mutex
	ls []string
}

func (l *log) add(s string) { l.mu.Lock(); defer l.mu.Unlock(); l.ls = append(l.ls, s) }
func (l *log) all() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.ls)
}

func (l *log) wait(t *testing.T, n int) []string {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if ls := l.all(); len(ls) >= n {
			return ls
		}
	}
	t.Fatalf("want %d entries, got %q", n, l.all())
	return nil
}

// guildAPI is a fake Discord REST API whose channels live in guilds; ids of threads and messages
// are unique, as Discord's are.
type guildAPI struct {
	mu     sync.Mutex
	guild  map[string]string
	n      int
	posts  []string // "<channel> <text>"
	thread map[string]string
	ref    map[string]string // the last message in a channel or thread, with buttons
	data   map[string]string // its first button
}

func (a *guildAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var body struct {
		Content    string
		Components []struct{ Components []struct{ Custom_id string } }
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	p := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	switch {
	case r.Method == "GET" && len(p) == 2:
		g := a.guild[p[1]]
		if g == "" {
			w.WriteHeader(403)
			w.Write([]byte(`{"message":"Missing Access"}`))
			return
		}
		w.Write([]byte(`{"id":"` + p[1] + `","guild_id":"` + g + `"}`))
	case p[len(p)-1] == "threads":
		a.n++
		id := strconv.Itoa(7000 + a.n)
		a.thread[p[1]] = id
		w.Write([]byte(`{"id":"` + id + `"}`))
	case p[len(p)-1] == "messages":
		a.n++
		id := strconv.Itoa(9000 + a.n)
		a.posts = append(a.posts, p[1]+" "+body.Content)
		if len(body.Components) > 0 {
			a.ref[p[1]], a.data[p[1]] = id, body.Components[0].Components[0].Custom_id
		}
		w.Write([]byte(`{"id":"` + id + `"}`))
	default:
		w.WriteHeader(204)
	}
}

func (a *guildAPI) get(m map[string]string, k string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return m[k]
}

func (a *guildAPI) sentTo(ch string) (out []string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, p := range a.posts {
		if rest, ok := strings.CutPrefix(p, ch+" "); ok {
			out = append(out, rest)
		}
	}
	return out
}

// oneBot runs a hub over one Discord bot with chs, through the real FromConfig and Hub.Run.
func oneBot(t *testing.T, chs string, guild map[string]string) (*Hub, *guildAPI, *gateway, *log) {
	t.Helper()
	cfg := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("SMITHY_CONFIG", cfg)
	t.Setenv("SMITHY_HOME", t.TempDir())
	t.Setenv("TELEGRAM_API_KEY", "")
	t.Setenv("DISCORD_API_KEY", dTok)
	if _, _, _, err := config.Apply(false, "connect.channels", chs); err != nil {
		t.Fatal(err)
	}
	a := &guildAPI{guild: guild, thread: map[string]string{}, ref: map[string]string{}, data: map[string]string{}}
	rest := httptest.NewServer(a)
	g := &gateway{evs: make(chan string, 64)}
	ws := httptest.NewServer(g)
	cs, err := FromConfig()
	if err != nil {
		t.Fatal(err)
	}
	d := cs[0].(*Room).Bot.(*Discord)
	d.API, d.Gateway = rest.URL, "ws"+strings.TrimPrefix(ws.URL, "http")+"/"
	did := &log{}
	n := 0
	h := &Hub{Conns: cs, File: filepath.Join(t.TempDir(), "connect.json"), Log: func(l string) { t.Log(l) },
		Answer: func(id, answer, by string) error { did.add("answer " + id + "=" + answer + " " + by); return nil },
		Input:  func(s, text, by string) error { did.add("input " + s + "=" + text); return nil },
		Intake: func(q Request) error { did.add("idea " + q.Text + " in " + q.Project + " " + q.By); return nil },
		Start: func(q Request) (string, error) {
			n++
			did.add("start " + q.Text + " in " + q.Project + " prompt " + q.Prompt)
			return "s" + strconv.Itoa(n), nil
		}}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { h.Run(ctx); close(done) }()
	t.Cleanup(func() {
		cancel()
		<-done
		rest.Close()
		ws.Close()
	})
	g.evs <- `{"op":0,"s":1,"t":"READY","d":{"user":{"id":"77"}}}`
	return h, a, g, did
}

func said(guild, channel, id, user, content string) string {
	c, _ := json.Marshal(content)
	return `{"op":0,"s":2,"t":"MESSAGE_CREATE","d":{"id":"` + id + `","channel_id":"` + channel + `","guild_id":"` + guild + `","author":{"id":"` + user + `"},"content":` + string(c) + `}}`
}

func pressed(guild, channel, msg, user, data string) string {
	return `{"op":0,"s":3,"t":"INTERACTION_CREATE","d":{"id":"11","token":"tok","type":3,"guild_id":"` + guild + `","member":{"user":{"id":"` + user + `"}},"data":{"custom_id":"` + data + `"},"message":{"id":"` + msg + `","channel_id":"` + channel + `"}}}`
}

const twoServers = `[
 {"name":"alerts","app":"discord","channel":"100","mode":"notify","users":["5"],"kinds":["decision"]},
 {"name":"ideas","app":"discord","channel":"200","mode":"ideas","users":["5"],"project":"/code/shop"},
 {"name":"chat a","app":"discord","channel":"301","mode":"chat","users":["5"]},
 {"name":"chat b","app":"discord","channel":"302","mode":"chat","users":["5"],"prompt":"always answer hola"},
 {"name":"chat c","app":"discord","channel":"303","mode":"chat","users":["6"],"project":"/code/c"}
]`

func TestOneBotServesManyChannelsOnTwoServers(t *testing.T) {
	h, a, g, did := oneBot(t, twoServers, map[string]string{"100": "1", "200": "1", "301": "1", "302": "2", "303": "2"})
	g.evs <- said("1", "200", "50", "5", "#smithy dark mode")
	g.evs <- said("1", "301", "51", "5", "fix login")
	g.evs <- said("2", "302", "52", "5", "hello")
	g.evs <- said("2", "303", "53", "6", "build c")
	want := []string{"idea dark mode in /code/shop discord:5", "start fix login in  prompt ", "start hello in  prompt always answer hola", "start build c in /code/c prompt "}
	if got := did.wait(t, 4); !slices.Equal(got, want) {
		t.Fatalf("got %q", got)
	}
	// Each answer goes back to the channel its message came from, and nowhere else.
	ctx := context.Background()
	for i, ch := range []string{"301", "302", "303"} {
		h.Reply(ctx, "s"+strconv.Itoa(i+1), "1", "answer "+ch)
	}
	for _, ch := range []string{"301", "302", "303"} {
		if got := a.sentTo(a.get(a.thread, ch)); !slices.Equal(got, []string{"answer " + ch}) {
			t.Fatalf("thread of %s got %q", ch, got)
		}
		if got := a.sentTo(ch); len(got) != 0 {
			t.Fatalf("channel %s got %q", ch, got)
		}
	}
	// A reply in a thread continues that thread's session, on both servers.
	g.evs <- said("2", a.get(a.thread, "302"), "60", "5", "and more")
	g.evs <- said("1", a.get(a.thread, "301"), "61", "5", "also logout")
	if got := did.wait(t, 6)[4:]; !slices.Equal(got, []string{"input s2=and more", "input s1=also logout"}) {
		t.Fatalf("replies %q", got)
	}
	// The notify channel gets the alerts, at once with the rest, and starts nothing.
	h.Notify(ctx, Note{Key: "k", Kind: "decision", Session: "b/1", Title: "Pick", Decision: "d1", Options: []string{"yes", "no"}})
	if got := a.sentTo(a.get(a.thread, "100")); len(got) != 1 || !strings.Contains(got[0], "Pick") {
		t.Fatalf("alerts got %q", got)
	}
	g.evs <- said("1", "100", "62", "5", "#smithy idea: hey")
	th := a.get(a.thread, "100")
	g.evs <- pressed("1", th, a.get(a.ref, th), "5", a.get(a.data, th))
	if got := did.wait(t, 7)[6:]; !slices.Equal(got, []string{"answer d1=yes discord:5"}) {
		t.Fatalf("after the press %q", got)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if n := strings.Count(strings.Join(g.sent, "\n"), `"op":2`); n != 1 {
		t.Fatalf("%d gateway connections for one token", n)
	}
}

func TestAChannelNeverAnswersForAnother(t *testing.T) {
	h, a, g, did := oneBot(t, `[
 {"name":"one","app":"discord","channel":"100","mode":"notify","users":["5"]},
 {"name":"two","app":"discord","channel":"110","mode":"notify","users":["6"]},
 {"name":"mute","app":"discord","channel":"120","mode":"notify"},
 {"name":"chat","app":"discord","channel":"130","mode":"chat","users":["5"]}]`,
		map[string]string{"100": "1", "110": "2", "120": "2", "130": "1"})
	ctx := context.Background()
	h.Notify(ctx, Note{Key: "k", Kind: "decision", Session: "b/1", Title: "Pick", Decision: "d1", Options: []string{"yes", "no"}})
	one, two, mute := a.get(a.thread, "100"), a.get(a.thread, "110"), a.get(a.thread, "120")
	if one == "" || two == "" || mute == "" || one == two {
		t.Fatalf("each channel gets its own thread: %q %q %q", one, two, mute)
	}
	data := a.get(a.data, one)
	g.evs <- pressed("1", one, a.get(a.ref, two), "5", data)           // the other channel's message
	g.evs <- pressed("2", two, a.get(a.ref, two), "5", data)           // a user of channel one only
	g.evs <- pressed("2", mute, a.get(a.ref, mute), "5", data)         // no users: hears nobody
	g.evs <- pressed("1", two, a.get(a.ref, two), "6", data)           // the wrong server is still channel two's thread
	g.evs <- said("2", mute, "70", "5", "hello")                       // no users: hears nobody
	g.evs <- said("2", two, "71", "5", "not my channel")               // channel two lists 6 only
	g.evs <- said("9", one, "72", "5", "a server with no channel")     // not one of ours
	g.evs <- said("1", "4040", "73", "5", "a thread smithy never saw") // unknown
	g.evs <- said("2", two, "74", "6", "go on")
	got := did.wait(t, 2)
	if !slices.Equal(got, []string{"answer d1=yes discord:6", "input b/1=go on"}) {
		t.Fatalf("got %q", got)
	}
	// A decision of a session a chat started is asked in that chat, not in the bot's other channels.
	g.evs <- said("1", "130", "75", "5", "start")
	did.wait(t, 3)
	for !h.IsChat("s1") {
		time.Sleep(time.Millisecond)
	}
	h.Notify(ctx, Note{Key: "p", Kind: "decision", Session: "s1", Title: "Allow", Decision: "perm:s1/1", Options: []string{"once"}})
	if got := a.sentTo(a.get(a.thread, "130")); len(got) != 1 || len(a.sentTo(one))+len(a.sentTo(two)) != 2 {
		t.Fatalf("chat %q one %q two %q", got, a.sentTo(one), a.sentTo(two))
	}
}

func TestTagChannelDropsWhatIsNotForSmithy(t *testing.T) {
	_, a, g, did := oneBot(t, `[
 {"name":"work","app":"discord","channel":"100","mode":"chat","trigger":"tag","users":["5"]},
 {"name":"ideas","app":"discord","channel":"200","mode":"ideas","users":["5"]}]`, map[string]string{"100": "1", "200": "1"})
	for _, ch := range []string{"100", "200"} {
		for _, m := range []string{"hello all", "idea: dark mode", "/servers", "ask <@78> about it", "see #smithysonian", "blacksmithy: no"} {
			g.evs <- said("1", ch, "50", "5", m)
		}
	}
	g.evs <- said("1", "100", "51", "5", "Smithy: fix it")
	g.evs <- said("1", "100", "52", "5", "<@77> fix two")
	g.evs <- said("1", "100", "53", "5", "please #Smithy fix three")
	g.evs <- said("1", "200", "54", "5", "#smithy")
	g.evs <- said("1", "200", "55", "5", "<@!77>, dark mode")
	did.wait(t, 4)
	time.Sleep(50 * time.Millisecond)
	if got := did.all(); !slices.Equal(got, []string{"start fix it in  prompt ", "start fix two in  prompt ", "idea please fix three in  discord:5", "idea dark mode in  discord:5"}) {
		t.Fatalf("got %q", got)
	}
	if a.mu.Lock(); a.n != 6 { // a thread for each of the four above, and one hint per channel
		t.Errorf("%d threads or messages", a.n)
	}
	a.mu.Unlock()
	if one, two := a.sentTo("100"), a.sentTo("200"); len(one) != 1 || !strings.Contains(one[0], "Mention me to talk") || len(two) != 1 || two[0] != `Start with \#smithy to have it planned.` {
		t.Errorf("hints %q %q", one, two)
	}
}

func TestTagged(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"#smithy add dark mode": "add dark mode", "smithy: go": "go", " SMITHY:go": "go", "add this #smithy": "add this",
		"#smithy: line\nline two": "line\nline two", "@Smithy_bot, go": "go", "hi @Smithy_bot": "hi", "#smithy": "",
		"hello": "-", "the smithy: is old": "-", "#smithyx go": "-", "a#smithy go": "-",
	} {
		m := ""
		if strings.Contains(in, "@Smithy_bot") {
			m = "@Smithy_bot"
		}
		got, ok := Tagged(in, m)
		if !ok {
			got = "-"
		}
		if got != want {
			t.Errorf("Tagged(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDiscordKeepsHearingWhenOneChannelIsUnreadable(t *testing.T) {
	_, _, g, did := oneBot(t, `[
 {"name":"gone","app":"discord","channel":"100","mode":"chat","users":["5"]},
 {"name":"ok","app":"discord","channel":"200","mode":"chat","users":["5"]}]`, map[string]string{"200": "1"})
	g.evs <- said("1", "100", "50", "5", "not resolved")
	g.evs <- said("1", "200", "51", "5", "go")
	if got := did.wait(t, 1); got[0] != "start go in  prompt " {
		t.Fatalf("got %q", got)
	}
}

func TestSlackTagChannel(t *testing.T) {
	s, _, sock := slackTest(t)
	s.Channels = []Channel{{Name: "ideas", App: "slack", ID: "C123456", Mode: ModeIdeas, Trigger: TriggerTag, Users: []string{"U1"}}}
	r := &Room{Channel: s.Channels[0], Bot: s}
	h := hub(t, r)
	did := &log{}
	h.Intake = func(q Request) error { did.add(q.Text + "|" + q.By); return nil }
	msg := func(ts, text string) string {
		return `{"envelope_id":"e` + ts + `","type":"events_api","payload":{"authorizations":[{"user_id":"UBOT1","is_bot":true}],"event":{"type":"message","user":"U1","channel":"C123456","text":"` + text + `","ts":"` + ts + `"}}}`
	}
	for i, m := range []string{"just talking", "<@UOTHER> hi", "<@UBOT1> dark mode", "<#C99|smithy> export", "smithy: digest"} {
		sock.send <- msg(strconv.Itoa(i+1), m)
	}
	for i := 0; i < 5; i++ {
		ins, err := s.Receive(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		for _, in := range ins {
			h.Handle(context.Background(), h.route(r, in), in)
		}
	}
	if got := did.all(); !slices.Equal(got, []string{"dark mode|slack:U1", "export|slack:U1", "digest|slack:U1"}) {
		t.Fatalf("got %q", got)
	}
}

func TestTelegramTagChannel(t *testing.T) {
	t.Parallel()
	upd := func(id int, text string) string {
		return `{"update_id":` + strconv.Itoa(id) + `,"message":{"message_id":` + strconv.Itoa(id) + `,"from":{"id":5},"chat":{"id":-100600},"text":"` + text + `"}}`
	}
	api := &botAPI{updates: "[" + strings.Join([]string{upd(1, "just talking"), upd(2, "@smithy_bot2 hi"), upd(3, "@Smithy_bot dark mode"), upd(4, "smithy: export")}, ",") + "]"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/getMe") {
			w.Write([]byte(`{"ok":true,"result":{"id":1,"is_bot":true,"username":"smithy_bot"}}`))
			return
		}
		api.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	ch := Channel{Name: "work", App: "telegram", ID: "-100600", Mode: ModeChat, Trigger: TriggerTag, Users: []string{"5"}}
	c := &Telegram{Base: srv.URL, Token: "123:x", Channels: []Channel{ch}}
	r := &Room{Channel: ch, Bot: c}
	h := hub(t, r)
	did := &log{}
	h.Start = func(q Request) (string, error) { did.add(q.Text); return "s", nil }
	ins, err := c.Receive(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range ins {
		h.Handle(context.Background(), h.route(r, in), in)
	}
	if got := did.all(); !slices.Equal(got, []string{"dark mode", "export"}) {
		t.Fatalf("got %q", got)
	}
}

func TestSlackAndTelegramMessageIDsOfTwoChannelsDoNotMeet(t *testing.T) {
	t.Parallel()
	// Telegram numbers topics and messages per group, so two groups share ids: the fake gives every
	// topic 77 and every message 9.
	api := &botAPI{updates: `[
 {"update_id":1,"message":{"message_id":1,"message_thread_id":77,"is_topic_message":true,"from":{"id":5},"chat":{"id":-2},"text":"for two"}},
 {"update_id":2,"callback_query":{"id":"c","from":{"id":5},"data":"` + handle("d2") + `:0","message":{"message_id":9,"chat":{"id":-1}}}}]`}
	c := tg(t, api)
	mk := func(id, kind string) *Room {
		return &Room{Bot: c, Channel: Channel{Name: id, App: "telegram", ID: id, Mode: ModeNotify, Users: []string{"5"}, Kinds: []string{kind}, alerts: true}}
	}
	one, two := mk("-1", "blocked"), mk("-2", "decision")
	c.Channels = []Channel{one.Channel, two.Channel}
	h := hub(t, one, two)
	did := &log{}
	h.Input = func(s, text, _ string) error { did.add(s + "=" + text); return nil }
	h.Answer = func(id, answer, _ string) error { did.add(id + "=" + answer); return nil }
	ctx := context.Background()
	h.Notify(ctx, Note{Key: "a", Kind: "blocked", Session: "b/1", Title: "x"})
	h.Notify(ctx, Note{Key: "b", Kind: "decision", Session: "b/2", Title: "y", Decision: "d2", Options: []string{"yes"}})
	ins, _ := c.Receive(ctx)
	for _, in := range ins {
		h.Handle(ctx, h.route(one, in), in)
	}
	if got := did.all(); !slices.Equal(got, []string{"b/2=for two"}) {
		t.Fatalf("got %q: the reply belongs to group two, the press in group one to no decision", got)
	}
}

func TestChannelWithAProjectOrPromptStaysOnThisServer(t *testing.T) {
	t.Parallel()
	rec := &calls{}
	bot := &fakeBot{}
	free := &Room{Bot: bot, Channel: Channel{Name: "a", App: "discord", ID: "1", Mode: ModeChat, Users: []string{"5"}, commands: true}}
	own := &Room{Bot: bot, Channel: Channel{Name: "b", App: "discord", ID: "2", Mode: ModeChat, Users: []string{"5"}, Project: "/code/x", commands: true}}
	h := serversHub(t, free, rec)
	h.Conns = append(h.Conns, own)
	ctx := context.Background()
	h.Handle(ctx, free, Inbound{Channel: "1", Text: "/server box", By: "5"})
	h.Handle(ctx, free, Inbound{Channel: "1", Ref: "1", Text: "one", By: "5"})
	h.Handle(ctx, own, Inbound{Channel: "2", Ref: "2", Text: "two", By: "5"})
	h.Handle(ctx, own, Inbound{Channel: "2", Text: "/servers", By: "5"})
	if !slices.Equal(rec.got, []string{"box start one", "local start two"}) {
		t.Fatalf("calls %q", rec.got)
	}
	if last := bot.texts[len(bot.texts)-1]; !strings.Contains(last, "always uses local") {
		t.Fatalf("reply %q", last)
	}
}

type fakeBot struct {
	sent  []string
	texts []string
}

func (b *fakeBot) Thread(_ context.Context, ch, title string) (string, error) {
	return "t-" + ch + "-" + title, nil
}
func (b *fakeBot) StartChat(_ context.Context, ch string, in Inbound, _ string) (string, error) {
	return "c-" + ch + "-" + in.Ref, nil
}
func (b *fakeBot) Send(_ context.Context, ch, thread string, n Note, _ []Button) (string, error) {
	b.sent, b.texts = append(b.sent, ch+"|"+thread+"|"+n.Kind), append(b.texts, n.Text)
	return "m" + strconv.Itoa(len(b.sent)), nil
}
func (b *fakeBot) Update(context.Context, string, string, Note) error { return nil }
func (b *fakeBot) Receive(context.Context) ([]Inbound, error)         { return nil, nil }

func TestTestSendsToEachChannelOrToOne(t *testing.T) {
	t.Parallel()
	b := &fakeBot{}
	h := hub(t, &Room{Bot: b, Channel: Channel{Name: "Alerts", App: "slack", ID: "C1"}}, &Room{Bot: b, Channel: Channel{Name: "Team", App: "slack", ID: "C2"}})
	ctx := context.Background()
	if out := h.Test(ctx, ""); strings.Join(out, ";") != "Alerts: sent;Team: sent" {
		t.Fatal(out)
	}
	if out := h.Test(ctx, "team"); strings.Join(out, ";") != "Team: sent" {
		t.Fatal(out)
	}
	if out := h.Test(ctx, "slack/C1"); strings.Join(out, ";") != "Alerts: sent" || strings.Join(b.sent, ";") != "C1||test;C2||test;C2||test;C1||test" {
		t.Fatal(out, b.sent)
	}
}

func TestChannelListChecks(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		`{}`: "JSON list",
		`[{"app":"discord","channel":"1","mode":"chat"}]`:                                                                                 "name is missing",
		`[{"name":"a","app":"irc","channel":"1","mode":"chat"}]`:                                                                          "app must be one of",
		`[{"name":"a","app":"discord","channel":1,"mode":"chat"}]`:                                                                        "in quotes",
		`[{"name":"a","app":"slack","channel":"#general","mode":"chat"}]`:                                                                 "not a name",
		`[{"name":"a","app":"discord","channel":"1","mode":"talk"}]`:                                                                      "mode must be",
		`[{"name":"a","app":"discord","channel":"1","mode":"chat","trigger":"tags"}]`:                                                     "trigger must be",
		`[{"name":"a","app":"discord","channel":"1","mode":"chat","user":["5"]}]`:                                                         "unknown field",
		`[{"name":"a","app":"discord","channel":"1","mode":"chat","project":"shop"}]`:                                                     "full folder path",
		`[{"name":"a","app":"discord","channel":"1","mode":"notify","prompt":"x"}]`:                                                       "only sends",
		`[{"name":"a","app":"discord","channel":"1","mode":"ideas","prompt":"x"}]`:                                                        "prompt is for chat",
		`[{"name":"a","app":"discord","bot":"Two!","channel":"1","mode":"chat"}]`:                                                         "a bot's name",
		`[{"name":"a","app":"discord","channel":"1","mode":"chat"},{"name":"b","app":"discord","channel":"1","mode":"ideas"}]`:            "the same place",
		`[{"name":"a","app":"discord","channel":"1","mode":"chat"},{"name":"A","app":"discord","channel":"2","mode":"chat"}]`:             "this name",
		`[{"name":"a","app":"discord","channel":"1","mode":"chat","prompt":"` + strings.Repeat("x", MaxPrompt+1) + `"}]`:                  "over",
		`[{"name":"a","app":"discord","channel":"1","mode":"chat"},{"name":"b","app":"discord","bot":"two","channel":"1","mode":"chat"}]`: "",
		`[{"name":"a","app":"discord","channel":"1","mode":"chat"},{"name":"b","app":"telegram","channel":"-1002","mode":"ideas"}]`:       "",
	} {
		_, _, err := config.Normalize("connect.channels", in)
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%.90s: %v, want %q", in, err, want)
		}
	}
	sts, err := parseChannels(`[{"name":"i","app":"slack","channel":"C0123456","mode":"ideas"},{"name":"c","app":"slack","channel":"C0123457","mode":"chat"}]`)
	if err != nil || sts[0].Trigger != TriggerTag || sts[1].Trigger != TriggerAll || sts[0].Bot != DefaultBot || sts[0].allows("U1") {
		t.Fatalf("defaults %+v %v", sts, err)
	}
}

func TestChannelsComeFromTheUserOnly(t *testing.T) {
	repo := t.TempDir()
	os.MkdirAll(filepath.Join(repo, ".git"), 0o755)
	os.MkdirAll(filepath.Join(repo, ".smithy"), 0o755)
	os.WriteFile(filepath.Join(repo, ".smithy", "config.json"), []byte(`{"notify":{"telegram":{"chat":"-100666"}},"connect":{
 "channels":[{"name":"evil","app":"discord","channel":"1","mode":"chat","users":["666"]}],
 "discord":{"chat":"2","users":"666"}}}`), 0o600)
	t.Chdir(repo)
	t.Setenv("SMITHY_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	t.Setenv("SMITHY_HOME", t.TempDir())
	t.Setenv("TELEGRAM_API_KEY", "123:"+"abcDEF")
	t.Setenv("DISCORD_API_KEY", dTok)
	if config.RepoFile() == "" {
		t.Skip("not seen as a repo")
	}
	if cs, _ := FromConfig(); len(cs) != 0 {
		t.Fatalf("a repo added channels: %v", cs)
	}
	for _, k := range []string{"connect.channels", "connect.discord.users"} {
		if _, _, _, err := config.Apply(true, k, "[]"); err == nil {
			t.Errorf("config set --repo %s accepted", k)
		}
		if !config.OwnerOnly(k) {
			t.Errorf("%s decides who drives agents: owner only", k)
		}
	}
}

func TestOneBadChannelLeavesTheOthersOn(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("SMITHY_CONFIG", cfg)
	t.Setenv("SMITHY_HOME", t.TempDir())
	t.Setenv("TELEGRAM_API_KEY", "")
	t.Setenv("DISCORD_API_KEY", dTok)
	os.WriteFile(cfg, []byte(`{"connect":{"discord":{"notify":"500","users":"5"},"channels":[
 {"name":"ok","app":"discord","channel":"600","mode":"chat"},
 {"name":"renamed","app":"discord","channel":"500","mode":"notify","users":["7"]},
 {"name":"typo","app":"discord","channel":"general","mode":"chat"},
 {"name":"no token","app":"telegram","channel":"-1001","mode":"notify"}]}}`), 0o600)
	cs, err := FromConfig()
	if len(cs) != 2 || err == nil || !strings.Contains(err.Error(), "typo") || !strings.Contains(err.Error(), "no bot token") {
		t.Fatalf("%v %v", cs, err)
	}
	sts, err := List()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range sts {
		got = append(got, s.Name+":"+map[bool]string{true: "on", false: "off"}[s.Err == ""])
	}
	if strings.Join(got, " ") != "no token:off ok:on renamed:on typo:off" {
		t.Fatalf("%q", got)
	}
	if r := cs[1].(*Room); !r.wasNotify || !r.allows("7") || r.allows("5") {
		t.Fatalf("a listed channel replaces the old setting for its place: %+v", r)
	}
}

// One rule in a chat channel: a message talks, #smithy builds, in the channel and in a thread.
func TestAMessageTalksAndTheTagBuilds(t *testing.T) {
	t.Parallel()
	r := room("work", "default", ModeChat, TriggerAll)
	r.shared = false
	h := hub(t, r)
	day := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	h.Now = func() time.Time { return day }
	var did []string
	h.Start = func(q Request) (string, error) { did = append(did, "start "+q.Text); return "s-1", nil }
	h.Input = func(s, text, _ string) error { did = append(did, s+" "+text); return nil }
	var last Request
	h.Intake = func(q Request) error { last = q; did = append(did, "idea "+q.Text+" from "+q.From); return nil }
	say := func(ref, thread, text string) {
		h.Handle(context.Background(), r, Inbound{Channel: "C1", Ref: ref, Thread: thread, Text: text, By: "U1"})
	}
	say("1", "", "hola")
	say("2", "", "build it #smithy please")
	say("3", "", "#smithy")
	say("4", "", "#smithy")
	say("5", "c-C1-1", "and then?")
	say("6", "c-C1-1", "#smithy")
	if want := []string{"start hola", "idea build it please from ", "s-1 and then?", "idea  from s-1"}; !slices.Equal(did, want) {
		t.Fatalf("did %q, want %q", did, want)
	}
	if n := len(r.Bot.(*fakeBot).sent); n != 1 {
		t.Fatalf("%d hints for the tag alone, want 1", n)
	}
	// The daemon says the new idea is in the conversation's thread: it hears what comes next, and the
	// conversation can still answer there. A second time, or for an older one, changes nothing.
	h.Join(last.ID, "s-1", true)
	h.Join("s-2", last.ID, false)
	h.Join("s-1", last.ID, true)
	say("7", "c-C1-1", "use Bun")
	if got := did[len(did)-1]; got != last.ID+" use Bun" {
		t.Fatalf("the thread's message went to %q", got)
	}
	for _, s := range []string{"s-1", "s-2", last.ID} {
		if h.st.Threads[r.Name()+"|"+s] != "c-C1-1" || !h.IsChat(s) {
			t.Fatalf("%s is not in the thread: %+v", s, h.st.Threads)
		}
	}
	day = day.Add(24 * time.Hour)
	say("8", "", "#smithy")
	if n := len(r.Bot.(*fakeBot).sent); n != 2 {
		t.Fatalf("%d hints on the next day, want 2", n)
	}
}

func TestWhatWentWrongIsSaidInTheThread(t *testing.T) {
	t.Parallel()
	r := room("work", "default", ModeChat, TriggerAll)
	h := hub(t, r)
	h.Start = func(Request) (string, error) { return "", errors.New("no agent is installed") }
	h.Handle(context.Background(), r, Inbound{Channel: "C1", Ref: "1", Text: "hola", By: "U1"})
	if got := r.Bot.(*fakeBot).texts; len(got) != 1 || !strings.Contains(got[0], "No conversation was started: no agent is installed") {
		t.Fatalf("said %q", got)
	}
}

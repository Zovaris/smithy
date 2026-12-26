package connect

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

// replies is a fake app that answers each "<method> <path>" with its reply, and any other with 403.
type replies struct {
	say  map[string]string
	got  []string
	body map[string]map[string]any
}

func (a *replies) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	what := r.Method + " " + r.URL.Path
	a.got = append(a.got, what)
	b := map[string]any{}
	if r.Header.Get("Content-Type") == "application/x-www-form-urlencoded" {
		_ = r.ParseForm()
		for k := range r.PostForm {
			b[k] = r.PostForm.Get(k)
		}
	} else {
		_ = json.NewDecoder(r.Body).Decode(&b)
	}
	if a.body == nil {
		a.body = map[string]map[string]any{}
	}
	a.body[what] = b
	if a.say[what] == "" {
		w.WriteHeader(403)
		_, _ = w.Write([]byte(`{"message":"Missing Permissions","description":"Bad Request: not enough rights to create a topic"}`))
		return
	}
	_, _ = w.Write([]byte(a.say[what]))
}

func TestAChannelIsMadeOnEachApp(t *testing.T) {
	t.Parallel()
	const invited = "POST /conversations.invite"
	for name, x := range map[string]struct {
		near string
		say  map[string]string
		id   string
		call string
		want map[string]any
		err  string
	}{
		"discord": {near: "500", id: "900", call: "POST /guilds/42/channels", want: map[string]any{"name": "reviews", "type": 0.0, "topic": "Reviews.", "parent_id": "7"},
			say: map[string]string{"GET /channels/500": `{"guild_id":"42","parent_id":"7"}`, "POST /guilds/42/channels": `{"id":"900"}`}},
		"discord, in no category": {near: "500", id: "900", call: "POST /guilds/42/channels", want: map[string]any{"name": "reviews", "type": 0.0, "topic": "Reviews."},
			say: map[string]string{"GET /channels/500": `{"guild_id":"42","parent_id":null}`, "POST /guilds/42/channels": `{"id":"900"}`}},
		"discord, not allowed": {near: "500", say: map[string]string{"GET /channels/500": `{"guild_id":"42"}`}, err: "permission Manage Channels"},
		"slack": {near: "C0000001", id: "C0000009", call: invited, want: map[string]any{"channel": "C0000009", "users": "U5"},
			say: map[string]string{"POST /conversations.create": `{"ok":true,"channel":{"id":"C0000009"}}`, invited: `{"ok":true}`}},
		"slack, not allowed":   {near: "C0000001", say: map[string]string{"POST /conversations.create": `{"ok":false,"error":"missing_scope"}`}, err: "scope channels:manage"},
		"slack, a name in use": {near: "C0000001", say: map[string]string{"POST /conversations.create": `{"ok":false,"error":"name_taken"}`}, err: "name_taken"},
		"slack, nobody invited": {near: "C0000001", id: "C0000009", err: "scope channels:manage",
			say: map[string]string{"POST /conversations.create": `{"ok":true,"channel":{"id":"C0000009"}}`, invited: `{"ok":false,"error":"missing_scope"}`}},
		"telegram": {near: "-1005", id: "-1005/77", call: "POST /bot1:x/createForumTopic", want: map[string]any{"chat_id": "-1005", "name": "reviews"},
			say: map[string]string{"POST /bot1:x/createForumTopic": `{"ok":true,"result":{"message_thread_id":77}}`}},
		"telegram, beside a topic": {near: "-1005/4", id: "-1005/77", call: "POST /bot1:x/createForumTopic", want: map[string]any{"chat_id": "-1005", "name": "reviews"},
			say: map[string]string{"POST /bot1:x/createForumTopic": `{"ok":true,"result":{"message_thread_id":77}}`}},
		"telegram, not allowed": {near: "-1005", err: "right Manage Topics"},
	} {
		a := &replies{say: x.say}
		srv := httptest.NewServer(a)
		app, _, _ := strings.Cut(name, ",")
		var b Bot
		switch app {
		case "discord":
			b = &Discord{API: srv.URL, Token: "x"}
		case "slack":
			b = &Slack{Base: srv.URL, Token: "x"}
		default:
			b = &Telegram{Base: srv.URL, Token: "1:x"}
		}
		h := hub(t, &Room{Channel: Channel{Name: "talk", App: app, ID: x.near, Mode: ModeChat}, Bot: b})
		id, err := h.NewChannel(context.Background(), app+"/"+x.near, "reviews", "Reviews.", "U5")
		srv.Close()
		if id != x.id || (err == nil) != (x.err == "") || err != nil && !strings.Contains(err.Error(), x.err) {
			t.Errorf("%s: %q %v", name, id, err)
		}
		if got, _ := json.Marshal(a.body[x.call]); x.call != "" {
			if want, _ := json.Marshal(x.want); string(got) != string(want) {
				t.Errorf("%s: sent %s, want %s", name, got, want)
			}
		}
	}
	if _, err := hub(t).NewChannel(context.Background(), "discord/1", "x", "", ""); err == nil {
		t.Error("made beside a channel that is not there")
	}
}

func TestChannelNames(t *testing.T) {
	t.Parallel()
	for in, want := range map[[2]string]string{{"discord", "#Code Reviews!"}: "code-reviews", {"slack", "Diseño_2"}: "diseño_2", {"slack", "!!"}: "", {"telegram", " Code  Reviews! "}: "Code Reviews!"} {
		if got := ChannelName(in[0], in[1]); got != want {
			t.Errorf("%v: %q, want %q", in, got, want)
		}
	}
}

// last is the form of the newest call of method, nil for none. The hub reacts to messages meanwhile.
func (b *botAPI) last(method string) map[string]string {
	b.mu.Lock()
	defer b.mu.Unlock()
	for i, m := range slices.Backward(b.calls) {
		if m == method {
			return b.forms[i]
		}
	}
	return nil
}

// A topic can be a channel of its own: what is written in it is that channel's, and all of it is one conversation.
func TestATelegramTopicIsAChannel(t *testing.T) {
	t.Parallel()
	api := &botAPI{updates: `[
 {"update_id":1,"message":{"message_id":11,"message_thread_id":77,"is_topic_message":true,"chat":{"id":-100500},"from":{"id":5},"text":"look at this"}},
 {"update_id":2,"message":{"message_id":12,"message_thread_id":77,"is_topic_message":true,"chat":{"id":-100500},"from":{"id":5},"text":"and this"}},
 {"update_id":3,"message":{"message_id":13,"message_thread_id":77,"is_topic_message":true,"chat":{"id":-100500},"from":{"id":6},"text":"not on its list"}},
 {"update_id":4,"message":{"message_id":14,"message_thread_id":88,"is_topic_message":true,"chat":{"id":-100500},"from":{"id":6},"text":"in the group"}}]`}
	c := tg(t, api)
	group := Channel{Name: "team", App: "telegram", ID: "-100500", Mode: ModeChat, Users: []string{"6"}}
	topic := Channel{Name: "reviews", App: "telegram", ID: "-100500/77", Mode: ModeChat, Users: []string{"5"}, As: "reviewer"}
	c.Channels = []Channel{group, topic}
	h := hub(t, &Room{Channel: group, Bot: c}, &Room{Channel: topic, Bot: c})
	var did []string
	h.Start = func(q Request) (string, error) {
		did = append(did, "start "+q.Text+" as "+q.As+" in "+q.Channel)
		return "s-" + q.As, nil
	}
	h.Input = func(s, text, _ string) error { did = append(did, "input "+s+" "+text); return nil }
	ctx := context.Background()
	ins, err := c.Receive(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range ins {
		if to := h.route(h.Conns[0], in); to != nil {
			h.Handle(ctx, to, in)
		}
	}
	if want := []string{"start look at this as reviewer in telegram/-100500/77", "input s-reviewer and this", "start in the group as  in telegram/-100500"}; !slices.Equal(did, want) {
		t.Fatalf("%q", did)
	}
	h.Reply(ctx, "s-reviewer", "1", "looks good")
	if f := api.last("sendMessage"); f["chat_id"] != "-100500" || f["message_thread_id"] != "77" {
		t.Fatalf("%v", f)
	}
	for method, do := range map[string]func() error{
		"sendChatAction":         func() error { return c.Typing(ctx, topic.ID, "") },
		"editMessageText":        func() error { return c.Update(ctx, topic.ID, "9", Note{Title: "x"}) },
		"editMessageReplyMarkup": func() error { return c.Buttons(ctx, topic.ID, "9", nil) },
		"setMessageReaction":     func() error { return c.React(ctx, topic.ID, "9", MarkNone, MarkDone) },
	} {
		if err := do(); err != nil || api.last(method)["chat_id"] != "-100500" {
			t.Errorf("%s: %v %v", method, api.last(method), err)
		}
	}
	// What the bot opens by itself, such as a routine's answer, is written in the topic too.
	if err := h.Open(ctx, "telegram/-100500/77", "s-routine", "digest"); err != nil || api.last("createForumTopic") != nil {
		t.Fatalf("%v: a topic was made", err)
	}
	// Another bot that has the whole group leaves the topic alone.
	group.Bot = "other"
	h.Conns[0] = &Room{Channel: group, Bot: &Telegram{}}
	if to := h.route(h.Conns[0], Inbound{Channel: "-100500", Thread: "77", Text: "x", By: "6"}); to != nil {
		t.Fatalf("answered by %s", to.Name())
	}
}

func TestGiveAChannelToABot(t *testing.T) {
	t.Setenv("SMITHY_CONFIG", t.TempDir()+"/config.json")
	t.Setenv("SMITHY_HOME", t.TempDir())
	if err := config.Set(config.UserFile(), config.ChannelsKey, `[{"name":"a","app":"telegram","channel":"-1/7","mode":"chat","users":["5"],"prompt":"Short."}]`); err != nil {
		t.Fatal(err)
	}
	if err := Give("telegram/-1/7", "reviewer"); err != nil {
		t.Fatal(err)
	}
	if c := Read().Channels[0]; c.As != "reviewer" || c.Prompt != "Short." || !slices.Equal(c.Users, []string{"5"}) || c.Name != "a" {
		t.Fatalf("%+v", c)
	}
	if err := Give("telegram/-1", "reviewer"); err == nil {
		t.Fatal("gave a channel that is not there")
	}
}

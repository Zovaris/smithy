package daemon

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/bots"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
)

// asking is a chat with a conversation in it that may propose bots, and its key.
func asking(t *testing.T) (*Server, *chat, string) {
	t.Helper()
	sv, c := routineServer(t)
	answering(sv, "ok")
	c.serve()
	c.say("1", "", "make me a reviewer")
	c.see("t1", "ok")
	return sv, c, sv.BusKey(c.session("t1"))
}

// serve gives the daemon the running hub, as main does.
func (c *chat) serve() { c.sv.Chat = NewChatRun(c.h, c.h.Conns[len(c.h.Conns)-1:]) }

func aBot(f func(*api.BotReq)) api.BotReq {
	q := api.BotReq{Action: "propose", Name: "reviewer", About: "Reviews pull requests.", Instructions: "Read the diff.\nSay what is wrong.", Autonomy: "auto"}
	f(&q)
	return q
}

func channelNamed(t *testing.T, name string) connect.Status {
	t.Helper()
	for _, c := range connect.Read().Channels {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("no channel %s", name)
	return connect.Status{}
}

func exists(name string) bool { return slices.Contains(bots.Names(), name) }

func TestABotIsCreatedWithItsChannelAfterAYes(t *testing.T) {
	sv, c, key := asking(t)
	said, err := sv.Bot(t.Context(), key, aBot(func(q *api.BotReq) { q.NewChannel = "#Code Reviews" }))
	if err != nil || !strings.Contains(said, "only once a person presses it") {
		t.Fatalf("%q %v", said, err)
	}
	p := c.see("t1", "Create the bot reviewer?")
	for _, want := range []string{"Reviews pull requests.", "a new channel on Discord, code-reviews.", "It merges what it builds by itself", "Read the diff.\nSay what is wrong."} {
		if !strings.Contains(p.n.Text, want) {
			t.Errorf("not shown: %s in\n%s", want, p.n.Text)
		}
	}
	if exists("reviewer") || len(c.room.made) != 0 || p.n.File != nil {
		t.Fatal("something was made without a yes")
	}
	c.press(p, createBot, "5")
	c.see("t1", "The bot reviewer is ready and answers in code-reviews on Discord.")
	if b, err := bots.Load("reviewer"); err != nil || b.About != "Reviews pull requests." || b.Autonomy != bots.Auto {
		t.Fatalf("%+v %v", b, err)
	}
	if !slices.Equal(c.room.made, []string{"200 code-reviews 5"}) {
		t.Fatalf("%q", c.room.made)
	}
	s, _ := sv.session(c.session("t1"))
	if n := channelNamed(t, "code-reviews"); n.ID != "300" || n.As != "reviewer" || n.Mode != connect.ModeChat || n.Project != s.Dir || !slices.Equal(n.Users, []string{"5"}) || n.Err != "" {
		t.Fatalf("%+v", n)
	}
	if len(sv.Chat.kick) != 1 {
		t.Fatal("the running hub was not told")
	}
	if said, err := sv.Bot(t.Context(), key, api.BotReq{Action: "list"}); err != nil || !strings.Contains(said, "- reviewer: Reviews pull requests. Channels: code-reviews (Discord). Routines: none.") || !strings.Contains(said, "- smithy: ") {
		t.Fatalf("%q %v", said, err)
	}
}

func TestABotTakesAChannelThereIs(t *testing.T) {
	sv, c, key := asking(t)
	if _, err := sv.Bot(t.Context(), key, aBot(func(q *api.BotReq) { q.Channel, q.Autonomy = "Talk", "" })); err != nil {
		t.Fatal(err)
	}
	p := c.see("t1", "Create the bot reviewer?")
	if !strings.Contains(p.n.Text, "in the channel talk on Discord, where smithy does now") || !strings.Contains(p.n.Text, "It asks before each merge.") {
		t.Fatal(p.n.Text)
	}
	if _, err := sv.Bot(t.Context(), key, aBot(func(q *api.BotReq) { q.Name, q.Channel = "second", "talk" })); err != nil {
		t.Fatal(err)
	}
	c.press(p, createBot, "5")
	c.see("t1", "The bot reviewer is ready and answers in talk on Discord.")
	if n := channelNamed(t, "talk"); n.As != "reviewer" || !slices.Equal(n.Users, []string{"5"}) {
		t.Fatalf("%+v", n)
	}
	// The channel was free when the other one was proposed, and is not any more.
	c.press(c.see("t1", "Create the bot second?"), createBot, "5")
	c.see("t1", "The bot second is ready, but without a channel: the bot reviewer answers in talk already")
	if _, err := sv.Bot(t.Context(), key, aBot(func(q *api.BotReq) { q.Name, q.Channel = "third", "talk" })); err == nil || !strings.Contains(err.Error(), "the bot reviewer answers in talk already") {
		t.Fatalf("%v", err)
	}
}

func TestABotWithoutItsChannel(t *testing.T) {
	sv, c, key := asking(t)
	c.room.deny = errors.New("on Discord the bot needs the permission Manage Channels")
	if _, err := sv.Bot(t.Context(), key, aBot(func(q *api.BotReq) { q.NewChannel = "reviews" })); err != nil {
		t.Fatal(err)
	}
	c.press(c.see("t1", "Create the bot reviewer?"), createBot, "5")
	c.see("t1", "The bot reviewer is ready, but without a channel: on Discord the bot needs the permission Manage Channels. Once that is fixed, give it one in Settings.")
	if !exists("reviewer") || len(connect.Read().Channels) != 2 {
		t.Fatalf("%v %+v", bots.Names(), connect.Read().Channels)
	}
	if _, err := sv.Bot(t.Context(), key, aBot(func(q *api.BotReq) { q.Name = "plain" })); err != nil {
		t.Fatal(err)
	}
	p := c.see("t1", "Create the bot plain?")
	if !strings.Contains(p.n.Text, "It gets no chat channel.") {
		t.Fatal(p.n.Text)
	}
	c.press(p, createBot, "5")
	c.see("t1", "The bot plain is ready. It has no channel")
	if _, err := sv.Bot(t.Context(), key, aBot(func(q *api.BotReq) { q.Name = "unwanted" })); err != nil {
		t.Fatal(err)
	}
	c.press(c.see("t1", "Create the bot unwanted?"), leaveBot, "5")
	if exists("unwanted") {
		t.Fatal("created after a no")
	}
}

// Everything a yes covers can be read first, and it still counts after the daemon starts again.
func TestAProposedBotOutlivesARestart(t *testing.T) {
	withLinear(t, nil)
	t.Setenv("WARDEN_HOME", filepath.Join(os.Getenv("SMITHY_HOME"), "warden"))
	path := filepath.Join(t.TempDir(), "s.db")
	newTest(t, path)
	sv := reopen(t, path)
	c := newChat(t, sv)
	answering(sv, "ok")
	c.serve()
	c.say("1", "", "make me a reviewer")
	c.see("t1", "ok")
	long := strings.Repeat("Read the diff.\n", 20) + "Never merge."
	if _, err := sv.Bot(t.Context(), sv.BusKey(c.session("t1")), aBot(func(q *api.BotReq) { q.Instructions, q.NewChannel = long, "reviews" })); err != nil {
		t.Fatal(err)
	}
	p := c.see("t1", "Create the bot reviewer?")
	if p.n.File == nil || p.n.File.Name != "reviewer.md" || !strings.HasSuffix(p.n.File.Text, "Never merge.\n") || strings.Contains(p.n.Text, "Never merge.") {
		t.Fatalf("%+v", p.n)
	}
	c.use(reopen(t, path))
	c.serve()
	c.press(p, createBot, "5")
	c.see("t1", "The bot reviewer is ready and answers in reviews on Discord.")
	if b, err := bots.Load("reviewer"); err != nil || b.Instructions != long {
		t.Fatalf("%+v %v", b, err)
	}
}

func TestWhatABotMayNotPropose(t *testing.T) {
	sv, _, key := asking(t)
	if err := config.Set(config.UserFile(), config.ChannelsKey, `[{"name":"talk","app":"discord","channel":"200","mode":"chat","users":["5"]},
		{"name":"plans","app":"discord","channel":"201","mode":"chat","as":"ideas"}]`); err != nil {
		t.Fatal(err)
	}
	for want, f := range map[string]func(*api.BotReq){
		"action must be":                   func(q *api.BotReq) { q.Action = "create" },
		"a name takes up to":               func(q *api.BotReq) { q.Name = "../x" },
		"there is a bot smithy already":    func(q *api.BotReq) { q.Name = "smithy" },
		"it has no instructions":           func(q *api.BotReq) { q.Instructions = " " },
		"autonomy must be":                 func(q *api.BotReq) { q.Autonomy = "yolo" },
		"face must be":                     func(q *api.BotReq) { q.Face = "cube" },
		"want a CLI name":                  func(q *api.BotReq) { q.Model = "nobody:m" },
		"effort must be":                   func(q *api.BotReq) { q.Model, q.Effort = "claude", "huge" },
		"carries a secret":                 func(q *api.BotReq) { q.Instructions = "use 123456789:" + strings.Repeat("A", 35) },
		"there is no chat channel":         func(q *api.BotReq) { q.Channel = "nowhere" },
		"the bot ideas answers in plans":   func(q *api.BotReq) { q.Channel = "plans" },
		"not both":                         func(q *api.BotReq) { q.Channel, q.NewChannel = "talk", "x" },
		"smithy has a channel talk":        func(q *api.BotReq) { q.NewChannel = "Talk" },
		"a name with letters":              func(q *api.BotReq) { q.NewChannel = "!!" },
		"no chat channel on Slack to make": func(q *api.BotReq) { q.NewChannel, q.App = "x", "slack" },
	} {
		if _, err := sv.Bot(t.Context(), key, aBot(f)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
	if n := len(sv.Pending()); n != 0 {
		t.Fatalf("%d questions asked", n)
	}
	if _, err := botPlace(api.NewBot{New: "x"}, "", ""); err == nil || !strings.Contains(err.Error(), "say on which app") {
		t.Errorf("from no channel: %v", err)
	}
	s, err := sv.newSessionIn(seat{bot: "smithy", channel: "discord/200", routine: "digest"}, "", "claude", "", "", t.TempDir(), "x", "me", "Talk.")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sv.Bot(t.Context(), sv.BusKey(s.ID), aBot(func(*api.BotReq) {})); !errors.Is(err, errBusDenied) || !strings.Contains(err.Error(), "no person is in this conversation") {
		t.Errorf("a routine proposed a bot: %v", err)
	}
	if _, err := sv.Bot(t.Context(), sv.BusKey(s.ID), api.BotReq{Action: "list"}); err != nil {
		t.Errorf("a routine may look: %v", err)
	}
	if err := sv.SendSession(s.ID, "yes, make that bot", "discord:5"); err != nil {
		t.Fatal(err)
	}
	if _, err := sv.Bot(t.Context(), sv.BusKey(s.ID), aBot(func(*api.BotReq) {})); err != nil {
		t.Errorf("a person asked for it in the thread: %v", err)
	}
}

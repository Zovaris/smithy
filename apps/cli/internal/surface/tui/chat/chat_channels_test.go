package chat

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

func init() { channelsSettle = time.Millisecond }

func (f *fakeSettings) ConnectTest(_ context.Context, channel string) (api.ConnectTestResult, error) {
	f.tested = append(f.tested, channel)
	return api.ConnectTestResult{Results: []string{"slack notifications: sent", "slack chat: HTTP 403 not_in_channel"}}, nil
}

func chanList() api.ChannelList {
	return api.ChannelList{Rev: "r1", Editable: true, Kinds: []string{"done", "blocked", "report"},
		Apps: []api.ChatApp{{Name: "telegram", Label: "Telegram", Channel: "the number after #"}, {Name: "slack", Label: "Slack", Socket: "xapp"}, {Name: "discord", Label: "Discord"}},
		Bots: []api.ChatBot{{App: "slack", Name: "default", Channels: 2, Stored: true}, {App: "discord", Name: "default", Channels: 2, Stored: true}},
		Channels: []api.Channel{
			{Key: "slack/C0123456", At: -1, Name: "slack notifications", App: "slack", Bot: "default", Channel: "C0123456", Mode: "notify", Users: []string{"U1"}, From: "connect.slack.notify", Older: []string{"connect.slack.notify"}},
			{Key: "slack/C0999999", At: 0, Name: "team chat", App: "slack", Bot: "default", Channel: "C0999999", Mode: "chat", Trigger: "all"},
			{Key: "discord/600", At: 1, Name: "client ideas", App: "discord", Bot: "default", Channel: "600", Mode: "ideas", Trigger: "tag", Project: "/code/shop", Users: []string{"5"}},
			{Key: "discord/x", At: 2, Name: "typo", App: "discord", Bot: "default", Channel: "x", Mode: "chat", Error: "channel must be the numeric id of a server text channel"},
		}}
}

func (f *fakeSettings) Channels(context.Context) (api.ChannelList, error) {
	if f.chans == nil {
		l := chanList()
		f.chans = &l
	}
	return *f.chans, nil
}

func (f *fakeSettings) SaveChannel(_ context.Context, e api.ChannelEdit) (api.ChannelsSaved, error) {
	f.edits = append(f.edits, e)
	if f.refuse != nil {
		err := f.refuse
		f.refuse = nil
		return api.ChannelsSaved{}, err
	}
	return api.ChannelsSaved{Key: "x", List: *f.chans}, nil
}

func (f *fakeSettings) RemoveChannel(_ context.Context, e api.ChannelEdit) (api.ChannelsSaved, error) {
	f.removed = append(f.removed, e.Key)
	return api.ChannelsSaved{List: *f.chans, Restart: true}, nil
}

func (f *fakeSettings) SaveBot(_ context.Context, app, bot string, t api.BotTokens) (api.ChannelsSaved, error) {
	f.bots = append(f.bots, app+":"+bot+"="+t.Token+"|"+t.Socket)
	f.chans.Bots = append(f.chans.Bots, api.ChatBot{App: app, Name: bot, Stored: true})
	return api.ChannelsSaved{List: *f.chans}, nil
}

func (f *fakeSettings) RemoveBot(_ context.Context, app, bot string) (api.ChannelsSaved, error) {
	f.removed = append(f.removed, app+":"+bot)
	return api.ChannelsSaved{List: *f.chans}, nil
}

func channelsUI(f *fakeSettings, w int) chatView {
	m := newChatTest(0)
	m.width, m.height = w, 48
	m.cfg = f
	return cpress(typeIn(m, "/channels"), ckey("enter"))
}

func presses(m chatView, keys ...string) chatView {
	for _, k := range keys {
		switch k {
		case "space":
			m = cpress(m, tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
		default:
			m = cpress(m, ckey(k))
		}
	}
	return m
}

func has(t *testing.T, m chatView, want ...string) {
	t.Helper()
	out := strings.Join(strings.Fields(screen(m)), " ")
	for _, w := range want {
		if !strings.Contains(out, w) {
			t.Fatalf("lacks %q:\n%s", w, screen(m))
		}
	}
}

func TestChannelsListAndTestSend(t *testing.T) {
	t.Parallel()
	f := &fakeSettings{}
	m := channelsUI(f, 160)
	has(t, m, "Slack", "slack notifications", "team chat", "chat · all messages · default project · hears nobody", "from the setting connect.slack.notify",
		"Discord", "client ideas", "ideas · #smithy only · in shop", "off: channel must be the numeric id", "Bots", "Slack default")
	m = presses(m, "down", "t")
	has(t, m, "slack notifications: sent", "not_in_channel")
	run := func(cmd string) string {
		m := newChatTest(0)
		m.width, m.height, m.cfg = 160, 48, f
		return notes(cpress(typeIn(m, cmd), ckey("enter")))
	}
	if out := run("/channels test"); !strings.Contains(out, "slack notifications: sent") || !strings.Contains(out, "not_in_channel") {
		t.Fatalf("test results:\n%s", out)
	}
	run("/channels test client ideas")
	if strings.Join(f.tested, ";") != "slack/C0999999;;client ideas" {
		t.Fatalf("tested %q", f.tested)
	}
}

func TestAddAChannelWithANewBotNeverShowsTheToken(t *testing.T) {
	t.Parallel()
	for _, w := range []int{60, 110} {
		f := &fakeSettings{}
		m := presses(channelsUI(f, w), "n")
		m = typeIn(m, "shop")
		m = presses(m, "down", "left", "down") // Slack is first as it has a bot; Telegram has none
		has(t, m, "Telegram", "Bot token", "‹ default ›")
		m = presses(m, "down")
		m = chatStep(m, tea.PasteMsg{Content: "123:sec\n"})
		m = typeIn(m, "ret")
		out := screen(m) + m.input.Value() + notes(m)
		if strings.Contains(out, "sec") || strings.Contains(out, "ret") || strings.Contains(out, "123:") {
			t.Fatalf("the token is on the screen:\n%s", out)
		}
		has(t, m, "10 characters")
		m = presses(m, "down")
		has(t, m, "the number after #")
		m = typeIn(m, "-1001")
		m = presses(m, "down", "right", "right") // chat, ideas, alerts only
		has(t, m, "alerts only")
		if strings.Contains(screen(m), "Prompt") || strings.Contains(screen(m), "Project") {
			t.Fatalf("an alerts channel has no prompt or project:\n%s", screen(m))
		}
		m = presses(m, "down")
		m = typeIn(m, "5, 6")
		m = presses(m, "down", "enter", "down", "space", "esc", "ctrl+s")
		if len(f.edits) != 1 || strings.Join(f.bots, " ") != "telegram:default=123:secret|" {
			t.Fatalf("%+v %q\n%s", f.edits, f.bots, screen(m))
		}
		e := f.edits[0]
		if e.At != -1 || e.Key != "" || e.Rev != "r1" || e.Channel.Mode != "notify" || e.Channel.Trigger != "" || strings.Join(e.Channel.Users, "+") != "5+6" ||
			strings.Join(e.Channel.Kinds, "+") != "blocked" || e.Channel.Channel != "-1001" || e.Channel.Name != "shop" {
			t.Fatalf("%+v", e)
		}
		has(t, m, "shop saved")
	}
}

func TestEditShowsErrorsByTheirFieldAndKeepsTheFormWhenStale(t *testing.T) {
	t.Parallel()
	f := &fakeSettings{}
	m := presses(channelsUI(f, 110), "down", "down", "enter")
	has(t, m, "Edit client ideas", "/code/shop", "#smithy or a mention")
	m = typeIn(m, " 2")
	f.refuse = &api.FieldError{Field: "users", Msg: "user ids are long numbers"}
	m = presses(m, "ctrl+s")
	has(t, m, "user ids are long numbers", "client ideas 2")
	if m.chans.form.sel != "users" {
		t.Fatalf("the wrong field is not the one typed into: %s", m.chans.form.sel)
	}
	f.refuse = &api.FieldError{Field: "rev", Msg: "the channels were changed somewhere else"}
	f.chans.Rev = "r2"
	f.chans.Channels = append(f.chans.Channels[:1:1], f.chans.Channels[2:]...)
	f.chans.Channels[1].At = 0
	m = presses(m, "ctrl+s")
	has(t, m, "changed somewhere else", "client ideas 2")
	m = presses(m, "ctrl+s")
	if e := f.edits[len(f.edits)-1]; e.Rev != "r2" || e.At != 0 || e.Key != "discord/600" || e.Channel.Name != "client ideas 2" || e.Channel.Trigger != "tag" {
		t.Fatalf("%+v", e)
	}
	if m.chans.form != nil {
		t.Fatal("the form stays open after a save")
	}
}

func TestRemovingAsksFirst(t *testing.T) {
	t.Parallel()
	f := &fakeSettings{}
	m := presses(channelsUI(f, 110), "D")
	has(t, m, "Remove this channel?", "It also removes connect.slack.notify")
	if m = presses(m, "enter"); len(f.removed) != 0 {
		t.Fatal("removed without a yes")
	}
	m = presses(m, "D", "y")
	if len(f.removed) != 1 || f.removed[0] != "slack/C0123456" {
		t.Fatalf("%q", f.removed)
	}
	has(t, m, "after smithy daemon restarts")
	m = presses(m, "down", "down", "down", "down", "enter")
	has(t, m, "New token for Slack default", "App-level token")
	presses(m, "esc", "D", "y")
	if len(f.removed) != 2 || f.removed[1] != "slack:default" {
		t.Fatalf("%q", f.removed)
	}
}

func TestChannelsAreReadOnlyForAnotherMachine(t *testing.T) {
	t.Parallel()
	f := &fakeSettings{}
	l := chanList()
	l.Editable, l.Channels, l.Error = false, nil, "discord: a token is stored but no channel is set"
	f.chans = &l
	m := presses(channelsUI(f, 110), "n", "D", "y")
	has(t, m, "no channels yet", "discord: a token", "only the daemon's own machine")
	if m.chans.form != nil || len(f.removed) != 0 {
		t.Fatal("a read-only list was changed")
	}
}

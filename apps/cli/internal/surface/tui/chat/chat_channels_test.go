package chat

import (
	"context"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

func (f *fakeSettings) ConnectTest(_ context.Context, channel string) (api.ConnectTestResult, error) {
	f.tested = append(f.tested, channel)
	return api.ConnectTestResult{Results: []string{"slack notifications: sent", "slack chat: HTTP 403 not_in_channel"}}, nil
}

func (f *fakeSettings) Channels(context.Context) (api.ChannelList, error) {
	return api.ChannelList{Channels: []api.Channel{
		{Key: "slack/C0123456", Name: "slack notifications", App: "slack", Mode: "notify", Users: []string{"U1"}, From: "connect.slack.notify"},
		{Key: "slack/C0999999", Name: "team chat", App: "slack", Mode: "chat", Trigger: "all"},
		{Key: "discord/600", Name: "client ideas", App: "discord", Mode: "ideas", Trigger: "tag", Project: "/code/shop", Users: []string{"5"}},
		{Key: "discord/x", Name: "typo", App: "discord", Mode: "chat", Error: "channel must be the numeric id of a server text channel"},
	}}, nil
}

func TestChannelsPanelAndTestSend(t *testing.T) {
	t.Parallel()
	f := &fakeSettings{}
	run := func(cmd string) string {
		m := newChatTest(0)
		m.width, m.height = 160, 48
		m.cfg = f
		m = cpress(typeIn(m, cmd), ckey("enter"))
		return screen(m) + notes(m)
	}
	out := run("/channels")
	for _, want := range []string{"Slack", "slack notifications", "team chat", "chat · all messages · default project · hears nobody",
		"Discord", "client ideas", "ideas · #smithy only · in shop", "off: channel must be the numeric id", "/channels test [name]"} {
		if !strings.Contains(out, want) {
			t.Fatalf("/channels lacks %q:\n%s", want, out)
		}
	}
	out = run("/channels test")
	if !strings.Contains(out, "slack notifications: sent") || !strings.Contains(out, "not_in_channel") {
		t.Fatalf("test results:\n%s", out)
	}
	run("/channels test client ideas")
	if len(f.tested) != 2 || f.tested[0] != "" || f.tested[1] != "client ideas" {
		t.Fatalf("tested %q", f.tested)
	}
}

func TestChannelsPanelWithNoneSaysHowToAdd(t *testing.T) {
	t.Parallel()
	p := strings.Join(channelsPanel(api.ChannelList{Error: "discord: a token is stored but no channel is set"}).lines, "\n")
	if !strings.Contains(p, "none yet") || !strings.Contains(p, "!! discord: a token") || !strings.Contains(p, "/set connect.<app>.notify") {
		t.Fatal(p)
	}
}

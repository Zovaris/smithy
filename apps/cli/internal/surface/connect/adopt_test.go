package connect

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

// v032 is a connect.json as v0.32 wrote it, for the settings legacy sets: state under the app's
// name, the chat channel marked "chat:" on Slack and Telegram.
const v032 = `{
 "sent": {"discord|asked|d1": "2099-01-01T00:00:00Z", "slack|chat|s2|9|0": "2099-01-01T00:00:00Z"},
 "threads": {"discord|b/1": "7001", "discord|s1": "7002", "slack|b/1": "100.1", "slack|s2": "chat:200.1", "telegram|b/1": "31", "telegram|s3": "chat:32"},
 "chats": {"discord|s1": true, "slack|s2": true, "telegram|s3": true},
 "decisions": {
  "H1": {"id": "d1", "options": ["yes", "no"], "refs": {"discord": "7001/901", "slack": "100.2", "telegram": "41"}, "note": {"Key": "asked|d1", "Session": "b/1"}, "at": "2099-01-01T00:00:00Z"},
  "H2": {"id": "perm:s2/1", "options": ["once"], "refs": {"slack": "chat:200.2", "inbox": "5"}, "note": {"Key": "asked|p", "Session": "s2"}, "at": "2099-01-01T00:00:00Z"},
  "H3": {"id": "d3", "options": ["a", "b"], "multi": true, "refs": {"discord": "500500500/903", "telegram": "43"}, "picked": {"telegram": [1]}, "note": {"Key": "asked|d3"}, "at": "2099-01-01T00:00:00Z"}},
 "queue": [{"conn": "discord", "note": {"Key": "q", "Kind": "blocked"}, "tries": 1, "next": "2000-01-01T00:00:00Z"}],
 "targets": {"discord:5": "box"}
}`

func legacy(t *testing.T) []Connector {
	cfg := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("SMITHY_CONFIG", cfg)
	t.Setenv("SMITHY_HOME", t.TempDir())
	t.Setenv("TELEGRAM_API_KEY", "123:"+"abcDEF")
	t.Setenv("SLACK_API_KEY", "xoxb-1-abc")
	t.Setenv("SLACK_APP_API_KEY", "xapp-1-abc")
	t.Setenv("DISCORD_API_KEY", dTok)
	for k, v := range map[string]string{"notify.telegram.chat": "-100500", "connect.telegram.chat": "-100600", "connect.telegram.users": "5",
		"connect.slack.channel": "C0123456", "connect.slack.chat": "C0999999", "connect.slack.users": "U1",
		"connect.discord.channel": "500500500", "connect.discord.chat": "600600600", "connect.discord.users": "5"} {
		if err := config.Set(cfg, k, v); err != nil {
			t.Fatal(err)
		}
	}
	cs, err := FromConfig()
	if err != nil || len(cs) != 6 {
		t.Fatalf("%v %v", cs, err)
	}
	return cs
}

func TestOldStateGoesOnAfterTheUpdate(t *testing.T) {
	cs := legacy(t)
	bots := map[string]*fakeBot{"telegram": {}, "slack": {}, "discord": {}}
	rooms := map[string]Connector{}
	for _, c := range cs {
		r := c.(*Room)
		r.Bot = bots[r.App]
		rooms[r.Name()] = r
	}
	f := filepath.Join(t.TempDir(), "connect.json")
	raw := strings.NewReplacer("H1", handle("d1"), "H2", handle("perm:s2/1"), "H3", handle("d3")).Replace(v032)
	if err := os.WriteFile(f, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	var did []string
	h := &Hub{Conns: cs, File: f,
		Input:   func(s, text, by string) error { did = append(did, s+"="+text); return nil },
		Answer:  func(id, answer, by string) error { did = append(did, id+"="+answer); return nil },
		Remotes: func() map[string]Backend { return map[string]Backend{"box": {}} }}
	ctx := context.Background()
	say := func(bot, channel, thread, user, text string) {
		in := Inbound{Channel: channel, Thread: thread, Text: text, By: user}
		if c := h.route(rooms[bot], in); c != nil {
			h.Handle(ctx, c, in)
		}
	}
	say("discord/500500500", "", "7001", "5", "one")
	say("discord/500500500", "", "7002", "5", "two")
	say("slack/C0123456", "C0123456", "100.1", "U1", "three")
	say("slack/C0123456", "C0999999", "200.1", "U1", "four")
	say("telegram/-100500", "-100500", "31", "5", "five")
	say("telegram/-100500", "-100600", "32", "5", "six")
	say("telegram/-100500", "-100600", "31", "5", "topic 31 of the other group")
	if want := []string{"b/1=one", "s1=two", "b/1=three", "s2=four", "b/1=five", "s3=six"}; !slices.Equal(did, want) {
		t.Fatalf("threads: got %q", did)
	}
	did = nil
	h.Handle(ctx, rooms["slack/C0999999"], Inbound{Channel: "C0999999", Button: handle("perm:s2/1") + ":0", Ref: "200.2", By: "U1"})
	h.Handle(ctx, rooms["slack/C0123456"], Inbound{Channel: "C0123456", Button: handle("d1") + ":1", Ref: "100.2", By: "U1"})
	h.Handle(ctx, rooms["discord/500500500"], Inbound{Thread: "7001", Button: handle("d1") + ":0", Ref: "7001/901", By: "5"})
	h.Handle(ctx, rooms["telegram/-100500"], Inbound{Channel: "-100500", Button: handle("d3") + ":done", Ref: "43", By: "5"})
	if want := []string{"perm:s2/1=once", "d1=no", "d1=yes", "d3=b"}; !slices.Equal(did, want) {
		t.Fatalf("buttons: got %q", did)
	}
	h.Notify(ctx, Note{Key: "asked|d1", Kind: "decision", Session: "b/1", Title: "again"})
	if got := bots["discord"].sent; len(got) != 0 {
		t.Fatalf("sent twice after the update: %q", got)
	}
	h.Reply(ctx, "s1", "77", "done")
	h.Retry(ctx)
	if got := bots["discord"].sent; !slices.Equal(got, []string{"600600600|7002|chat", "500500500||blocked"}) {
		t.Fatalf("discord sent %q", got)
	}
	if h.ServersText("discord:5") != "  local\n* box" {
		t.Fatal("the user's server pick is lost")
	}
	var st state
	b, _ := os.ReadFile(f)
	if json.Unmarshal(b, &st) != nil || st.Decisions[handle("perm:s2/1")].Refs["inbox"] != "5" {
		t.Fatalf("other connectors' state: %s", b)
	}
	for _, app := range Apps {
		if strings.Contains(string(b), `"`+app+`|`) || strings.Contains(string(b), `"`+app+`":`) {
			t.Fatalf("%s state left under the app name:\n%s", app, b)
		}
	}
}

func TestStateOfAnAppWithNoOldSettingsIsLeftAlone(t *testing.T) {
	t.Parallel()
	f := filepath.Join(t.TempDir(), "connect.json")
	os.WriteFile(f, []byte(`{"threads":{"discord|b/1":"7001"}}`), 0o600)
	h := &Hub{File: f, Conns: []Connector{&Room{Bot: &fakeBot{}, Channel: Channel{App: "discord", ID: "9", Mode: ModeNotify, alerts: true}}}}
	h.load()
	if h.st.Threads["discord|b/1"] != "7001" || len(h.st.Threads) != 1 {
		t.Fatalf("%v", h.st.Threads)
	}
}

// Nothing new configured: the channels act as the two fixed places did.
func TestOldSettingsActAsBefore(t *testing.T) {
	cs := legacy(t)
	bot := map[string]*fakeBot{"telegram": {}, "slack": {}, "discord": {}}
	rooms := map[string]*Room{}
	for _, c := range cs {
		r := c.(*Room)
		r.Bot = bot[r.App]
		rooms[r.Channel.Name] = r
	}
	var did []string
	h := &Hub{Conns: cs, File: filepath.Join(t.TempDir(), "c.json"),
		Intake: func(q Request) error { did = append(did, "idea "+q.Text+q.Project+q.Prompt); return nil },
		Start: func(q Request) (string, error) {
			did = append(did, "start "+q.Text+q.Project+q.Prompt)
			return "s1", nil
		}}
	ctx := context.Background()
	send := func(name, thread, text string) {
		r := rooms[name]
		h.Handle(ctx, r, Inbound{Channel: r.ID, Thread: thread, Ref: "1", Text: text, By: r.Users[0]})
	}
	send("telegram notifications", "", "idea: a")
	send("telegram notifications", "", "hello")
	send("discord notifications", "", "idea: b")
	send("slack notifications", "10.1", "idea: c")
	send("discord chat", "", "idea: d")
	send("discord chat", "", "hello")
	if want := []string{"idea a", "idea d", "start hello"}; !slices.Equal(did, want) {
		t.Fatalf("got %q", did)
	}
	h.Notify(ctx, Note{Key: "1", Kind: "blocked", Session: "b/1", Title: "x"})
	h.Notify(ctx, Note{Key: "2", Kind: "decision", Session: "s1", Title: "y"})
	if got := bot["discord"].sent; !slices.Equal(got, []string{"500500500|t-500500500-b/1|blocked", "600600600|c-600600600-1|decision"}) {
		t.Fatalf("discord %q", got)
	}
	if got := bot["slack"].sent; !slices.Equal(got, []string{"C0123456|t-C0123456-b/1|blocked", "C0123456|t-C0123456-s1|decision"}) {
		t.Fatalf("slack %q", got)
	}
}

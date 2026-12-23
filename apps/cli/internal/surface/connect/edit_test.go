package connect

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

func names(t *testing.T) string {
	t.Helper()
	var out []string
	for _, s := range Read().Channels {
		n := s.Name + "@" + s.Key()
		if s.From != "" {
			n += "(" + s.From + ")"
		}
		if s.alerts {
			n += "!"
		}
		out = append(out, n)
	}
	return strings.Join(out, " ")
}

func TestEditingKeepsWhatItDoesNotUnderstand(t *testing.T) {
	cfg := home(t, `[
 {"name":"new thing","app":"discord","channel":"1","mode":"chat","color":"red","big":12345678901234567890},
 {"name":"number","app":"discord","channel":600600600600600601,"mode":"chat"},
 "what",
 {"name":"mine","app":"discord","channel":"3","mode":"chat"}]`)
	read := func() string {
		var m struct {
			Connect struct{ Channels []any }
		}
		b, _ := os.ReadFile(cfg)
		d := json.NewDecoder(bytes.NewReader(b))
		d.UseNumber()
		if err := d.Decode(&m); err != nil {
			t.Fatal(err)
		}
		b, _ = json.Marshal(m.Connect.Channels[:3])
		return string(b)
	}
	was := read()
	v := Read()
	if c := v.Channels; len(c) != 4 {
		t.Fatalf("%+v", c)
	}
	locked := 0
	for _, s := range v.Channels {
		if s.Locked {
			locked++
			if _, _, err := Save(v.Rev, Target{At: s.At}, Channel{Name: "x", App: "discord", ID: "9", Mode: ModeChat}); err == nil {
				t.Errorf("%s was edited, and what smithy did not read is lost", s.Name)
			}
		}
	}
	if locked != 3 {
		t.Fatalf("%d locked", locked)
	}
	if _, _, err := Save(v.Rev, Target{At: 3}, Channel{Name: "mine", App: "discord", ID: "4", Mode: ModeIdeas}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Save(Read().Rev, Target{At: -1}, Channel{Name: "more", App: "discord", ID: "5", Mode: ModeNotify}); err != nil {
		t.Fatal(err)
	}
	if got := read(); got != was {
		t.Fatalf("other entries changed:\n%s\n%s", was, got)
	}
	if got := names(t); !strings.Contains(got, "mine@discord/4") || !strings.Contains(got, "more@discord/5!") {
		t.Fatal(got)
	}
	// Any one can go, also the ones smithy does not understand.
	if _, err := Remove(Read().Rev, Target{At: 2}); err != nil || strings.Contains(read(), "what") {
		t.Fatal(err, read())
	}
}

func TestAChangeOnOldSettingsIsRefused(t *testing.T) {
	cfg := home(t, `[{"name":"a","app":"discord","channel":"1","mode":"chat"}]`)
	rv := Read().Rev
	c := Channel{Name: "b", App: "discord", ID: "2", Mode: ModeChat}
	if _, _, err := Save(rv, Target{At: -1}, c); err != nil {
		t.Fatal(err)
	}
	c.Name, c.ID = "c", "3"
	if _, _, err := Save(rv, Target{At: -1}, c); !errors.Is(err, ErrStale) {
		t.Fatalf("saved over another edit: %v", err)
	}
	if _, err := Remove(rv, Target{At: 0}); !errors.Is(err, ErrStale) {
		t.Fatalf("removed after another edit: %v", err)
	}
	rv = Read().Rev
	config.Set(cfg, "connect.discord.users", "5") // an older setting counts too
	if _, err := Remove(rv, Target{At: 0}); !errors.Is(err, ErrStale) {
		t.Fatalf("%v", err)
	}
	if got := names(t); got != "a@discord/1 b@discord/2" {
		t.Fatal(got)
	}
}

func TestSaveNamesTheFieldThatIsWrong(t *testing.T) {
	home(t, `[{"name":"a","app":"discord","channel":"1","mode":"chat"}]`)
	ok := Channel{Name: "b", App: "discord", ID: "2", Mode: ModeChat}
	for field, f := range map[string]func(*Channel){
		"name":    func(c *Channel) { c.Name = "A" },
		"channel": func(c *Channel) { c.ID = "1" },
		"users":   func(c *Channel) { c.Users = []string{"@ana"} },
		"project": func(c *Channel) { c.Project = "/no/such/folder" },
		"bot":     func(c *Channel) { c.Bot = "A B" },
		"mode":    func(c *Channel) { c.Mode = "x" },
		"trigger": func(c *Channel) { c.Mode, c.Trigger = ModeNotify, TriggerAll },
		"prompt":  func(c *Channel) { c.Mode, c.Prompt = ModeIdeas, "x" },
	} {
		c := ok
		f(&c)
		_, _, err := Save(Read().Rev, Target{At: -1}, c)
		var fe *FieldError
		if !errors.As(err, &fe) || fe.Field != field {
			t.Errorf("%s: %v (%+v)", field, err, fe)
		}
	}
	if got := names(t); got != "a@discord/1" {
		t.Fatal(got)
	}
}

func TestChannelsOfOlderSettings(t *testing.T) {
	set := func(kv ...string) {
		cfg := home(t, "")
		for i := 0; i < len(kv); i += 2 {
			if err := config.Set(cfg, kv[i], kv[i+1]); err != nil {
				t.Fatal(err)
			}
		}
	}
	edit := func(key string, f func(*Channel)) (string, string) {
		t.Helper()
		v := Read()
		i := slices.IndexFunc(v.Channels, func(s Status) bool { return s.Key() == key })
		c := v.Channels[i].Channel
		f(&c)
		from, to, err := Save(v.Rev, Target{At: v.Channels[i].At, Key: key}, c)
		if err != nil {
			t.Fatal(err)
		}
		return from, to
	}
	remove := func(key string) []string {
		t.Helper()
		v := Read()
		i := slices.IndexFunc(v.Channels, func(s Status) bool { return s.Key() == key })
		older := v.Channels[i].Older()
		if _, err := Remove(v.Rev, Target{At: v.Channels[i].At, Key: key}); err != nil {
			t.Fatal(err)
		}
		return older
	}
	is := func(want string) {
		t.Helper()
		if got := names(t); got != want {
			t.Fatalf("got  %s\nwant %s", got, want)
		}
	}
	both := []string{"notify.telegram.chat", "-1001", "connect.telegram.chat", "-1002", "connect.telegram.users", "5"}

	// Edited in place it becomes an entry; removed later, the older setting does not bring it back.
	set(both...)
	is("telegram notifications@telegram/-1001(notify.telegram.chat)! telegram chat@telegram/-1002(connect.telegram.chat)")
	edit("telegram/-1001", func(c *Channel) { c.Name = "alerts" })
	is("telegram chat@telegram/-1002(connect.telegram.chat) alerts@telegram/-1001!")
	if s := Read().Channels[1]; !s.wasNotify || !s.allows("5") || !slices.Contains(s.Kinds, "blocked") {
		t.Fatalf("%+v", s)
	}
	if older := remove("telegram/-1001"); !slices.Equal(older, []string{"notify.telegram.chat"}) {
		t.Fatalf("the user is told %q goes", older)
	}
	is("telegram chat@telegram/-1002(connect.telegram.chat)") // and the chat channel gets no alerts for it

	// Moved elsewhere, the old place does not stay as a second channel.
	set(both...)
	if from, to := edit("telegram/-1002", func(c *Channel) { c.ID = "-1009" }); from != "telegram/-1002" || to != "telegram/-1009" {
		t.Fatal(from, to)
	}
	is("telegram notifications@telegram/-1001(notify.telegram.chat)! telegram chat@telegram/-1009")

	// Removing one never wakes a setting it was hiding.
	set("connect.slack.channel", "C0000001", "connect.slack.notify", "C0000002")
	is("slack notifications@slack/C0000002(connect.slack.notify)!")
	remove("slack/C0000002")
	is("")

	// One channel that is both goes whole.
	set("connect.discord.notify", "1", "connect.discord.chat", "1")
	if older := remove("discord/1"); len(older) != 2 {
		t.Fatal(older)
	}
	is("")

	// A new entry cannot quietly take the place of an older setting.
	set(both...)
	_, _, err := Save(Read().Rev, Target{At: -1}, Channel{Name: "x", App: "telegram", ID: "-1002", Mode: ModeIdeas})
	if err == nil || !strings.Contains(err.Error(), "telegram chat") {
		t.Fatalf("%v", err)
	}
	is("telegram notifications@telegram/-1001(notify.telegram.chat)! telegram chat@telegram/-1002(connect.telegram.chat)")
}

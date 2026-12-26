package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	authstore "github.com/Zovaris/smithy/apps/cli/internal/data/auth"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
)

const (
	tokA = "101:" + "AAAA"
	tokB = "202:" + "BBBB"
)

func noChatEnv(t *testing.T) {
	for _, k := range []string{"TELEGRAM_API_KEY", "SLACK_API_KEY", "SLACK_APP_API_KEY", "DISCORD_API_KEY"} {
		t.Setenv(k, "")
	}
}

func fieldOf(err error) string {
	var fe *api.FieldError
	if errors.As(err, &fe) {
		return fe.Field
	}
	return ""
}

func TestChannelsAreEditedOverTheAPI(t *testing.T) {
	_, c := settingsClient(t)
	noChatEnv(t)
	ctx := context.Background()
	l, err := c.Channels(ctx)
	if err != nil || !l.Editable || len(l.Apps) != 3 || !slices.Contains(l.Kinds, "report") {
		t.Fatalf("%+v %v", l, err)
	}
	if _, err := c.SaveBot(ctx, "telegram", "beta", api.BotTokens{Token: "nope"}); fieldOf(err) != "token" {
		t.Fatalf("%v", err)
	}
	s, err := c.SaveBot(ctx, "telegram", "beta", api.BotTokens{Token: tokB})
	if err != nil || s.Key != "telegram:beta" || !s.Restart || len(s.List.Bots) != 1 || !s.List.Bots[0].Stored {
		t.Fatalf("%+v %v", s, err)
	}
	// Bigger than PUT /v1/settings takes.
	ch := api.Channel{Name: "shop", App: "telegram", Bot: "beta", Channel: "-1001", Mode: "chat", Users: []string{"5"}, Prompt: strings.Repeat("é", connect.MaxPrompt)}
	s, err = c.SaveChannel(ctx, api.ChannelEdit{Rev: s.List.Rev, At: -1, Channel: ch})
	if err != nil || s.Key != "telegram:beta/-1001" || len(s.List.Channels) != 1 || s.List.Channels[0].Prompt != ch.Prompt || s.List.Channels[0].Error != "" {
		t.Fatalf("%+v %v", s, err)
	}
	if b, _ := json.Marshal(s); strings.Contains(string(b), "BBBB") {
		t.Fatal("a token came back")
	}
	if b, _ := os.ReadFile(config.UserFile()); strings.Contains(string(b), "BBBB") || authstore.Stored("telegram:beta") != tokB {
		t.Fatal("the token is not in the key store alone")
	}
	if _, err := c.SaveChannel(ctx, api.ChannelEdit{Rev: l.Rev, At: -1, Channel: ch}); fieldOf(err) != "rev" {
		t.Fatalf("saved on old settings: %v", err)
	}
	if _, err := c.SaveBot(ctx, "telegram", "default", api.BotTokens{Token: tokB}); fieldOf(err) != "token" {
		t.Fatalf("one token for two bots: %v", err)
	}
	two := ch
	two.Name, two.Bot = "second", "default"
	s2, err := c.SaveChannel(ctx, api.ChannelEdit{Rev: s.List.Rev, At: -1, Channel: two})
	if err != nil || !strings.HasSuffix(s2.List.Channels[1].Shared, ": shop, second.") || s2.List.Channels[1].Error == "" {
		t.Fatalf("%+v %v", s2, err)
	}
	if s, err = c.RemoveChannel(ctx, api.ChannelEdit{Rev: s2.List.Rev, At: 1}); err != nil {
		t.Fatal(err)
	}
	ch.Users = []string{"@ana"}
	if _, err := c.SaveChannel(ctx, api.ChannelEdit{Rev: s.List.Rev, At: 0, Channel: ch}); fieldOf(err) != "users" {
		t.Fatalf("%v", err)
	}
	if _, err := c.RemoveBot(ctx, "telegram", "beta"); err == nil || !strings.Contains(err.Error(), "in use by shop") {
		t.Fatalf("%v", err)
	}
	if s, err = c.RemoveChannel(ctx, api.ChannelEdit{Rev: s.List.Rev, At: 0}); err != nil || len(s.List.Channels) != 0 {
		t.Fatalf("%+v %v", s, err)
	}
	if s, err = c.RemoveBot(ctx, "telegram", "beta"); err != nil || len(s.List.Bots) != 0 {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestOnlyTheOwnersTokenChangesChannels(t *testing.T) {
	_, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	t.Setenv("SMITHY_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	t.Setenv("SMITHY_HOME", t.TempDir())
	noChatEnv(t)
	body := `{"rev":"x","at":-1,"channel":{"name":"a"},"token":"` + tokA + `"}`
	peer := map[string]string{LoginHeader: "me@example.com"}
	site := map[string]string{"Authorization": "Bearer " + testToken, "Origin": "https://evil.example"}
	for _, r := range [][2]string{{"POST", "channels"}, {"DELETE", "channels"}, {"PUT", "bots/telegram/default"}, {"DELETE", "bots/telegram/default"}} {
		for who, h := range map[string]map[string]string{"a tailnet peer": peer, "another site": site, "nobody": nil} {
			res := do(t, r[0], hs.URL+"/v1/connect/"+r[1], body, h)
			res.Body.Close()
			if res.StatusCode != 403 && res.StatusCode != 401 {
				t.Errorf("%s %s by %s: %d", r[0], r[1], who, res.StatusCode)
			}
		}
	}
	res := do(t, "GET", hs.URL+"/v1/connect/channels", "", peer)
	defer res.Body.Close()
	var l api.ChannelList
	if err := json.NewDecoder(res.Body).Decode(&l); err != nil || res.StatusCode != 200 || l.Editable {
		t.Fatalf("%d %+v %v", res.StatusCode, l, err)
	}
	if authstore.Stored("telegram") != "" {
		t.Fatal("a token was stored")
	}
}

// A saved change, or one made by hand in the file, counts while the daemon runs.
func TestChannelChangesCountWithoutARestart(t *testing.T) {
	sv, c := settingsClient(t)
	noChatEnv(t)
	was := connect.TelegramAPI
	connect.TelegramAPI = "http://127.0.0.1:1" // nothing answers; no test reaches the real one
	hub := &connect.Hub{File: filepath.Join(t.TempDir(), "connect.json")}
	own := []connect.Connector{&rec{}}
	hub.Conns = own
	sv.Chat = NewChatRun(hub, own)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{}, 2)
	go func() { hub.Run(ctx); done <- struct{}{} }()
	go func() { sv.Chat.Watch(ctx, 20*time.Millisecond); done <- struct{}{} }()
	t.Cleanup(func() { cancel(); <-done; <-done; connect.TelegramAPI = was })
	if _, err := c.SaveBot(ctx, "telegram", "default", api.BotTokens{Token: tokA}); err != nil {
		t.Fatal(err)
	}
	l, err := c.Channels(ctx)
	if err != nil {
		t.Fatal(err)
	}
	s, err := c.SaveChannel(ctx, api.ChannelEdit{Rev: l.Rev, At: -1, Channel: api.Channel{Name: "a", App: "telegram", Channel: "-1001", Mode: "chat"}})
	if err != nil || s.Restart {
		t.Fatalf("%+v %v", s, err)
	}
	problem := func(key string) func() bool {
		return func() bool { return hub.Problem(key) != "" } // it runs, and cannot reach its app
	}
	eventually(t, "the new channel runs", problem("telegram/-1001"))
	eventually(t, "the list says why it does not work", func() bool {
		l, err = c.Channels(ctx)
		return err == nil && l.Channels[0].Error != "" && l.Bots[0].Error != ""
	})
	if strings.Contains(l.Channels[0].Error, "AAAA") {
		t.Fatal("a token in an error")
	}
	if err := config.Set(config.UserFile(), "connect.channels", `[{"name":"b","app":"telegram","channel":"-1002","mode":"chat"}]`); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the edit by hand runs", problem("telegram/-1002"))
	if hub.Problem("telegram/-1001") != "" {
		t.Fatal("the old channel still runs")
	}
}

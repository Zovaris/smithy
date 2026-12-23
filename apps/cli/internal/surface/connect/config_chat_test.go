package connect

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

func TestNotifyAndChatKeys(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("SMITHY_CONFIG", cfg)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("TELEGRAM_API_KEY", "123:"+"abcDEF")
	t.Setenv("SLACK_API_KEY", "xoxb-1-abc")
	t.Setenv("SLACK_APP_API_KEY", "xapp-1-abc")
	t.Setenv("DISCORD_API_KEY", dTok)
	config.Set(cfg, "notify.telegram.chat", "-100500")
	config.Set(cfg, "connect.telegram.chat", "-100600")
	config.Set(cfg, "connect.slack.channel", "C0123456")
	config.Set(cfg, "connect.slack.chat", "C0999999")
	config.Set(cfg, "connect.discord.notify", "500500500")
	config.Set(cfg, "connect.discord.chat", "600600600")
	keys := func() string {
		cs, err := FromConfig()
		if err != nil {
			t.Fatal(err)
		}
		var ks []string
		for _, c := range cs {
			ks = append(ks, c.(*Room).Channel.Name+"="+c.Name()+" "+c.(*Room).Mode)
		}
		return strings.Join(ks, ", ")
	}
	if got := keys(); got != "telegram notifications=telegram/-100500 notify, telegram chat=telegram/-100600 chat, "+
		"slack notifications=slack/C0123456 notify, slack chat=slack/C0999999 chat, "+
		"discord notifications=discord/500500500 notify, discord chat=discord/600600600 chat" {
		t.Fatal(got)
	}
	config.Set(cfg, "connect.telegram.notify", "-100700")
	config.Set(cfg, "connect.slack.notify", "C0777777")
	if got := keys(); !strings.Contains(got, "=telegram/-100700 notify") || !strings.Contains(got, "=slack/C0777777 notify") || strings.Contains(got, "C0123456") {
		t.Fatal("the new notify key wins over the old one")
	}
	config.Set(cfg, "connect.slack.chat", "general")
	if _, err := FromConfig(); err == nil {
		t.Fatal("a chat channel name is refused")
	}
	config.Set(cfg, "connect.slack.chat", "C0999999")
	config.Set(cfg, "connect.telegram.chat", "@x")
	if _, err := FromConfig(); err == nil {
		t.Fatal("a bad telegram chat id is refused")
	}
}

func TestChatOnlyConnectorStillNeedsANotifyChannel(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("SMITHY_CONFIG", cfg)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("TELEGRAM_API_KEY", "")
	t.Setenv("DISCORD_API_KEY", dTok)
	config.Set(cfg, "connect.discord.chat", "600600600")
	cs, err := FromConfig()
	if err != nil || len(cs) != 1 || cs[0].Name() != "discord/600600600" || !cs[0].(*Room).wants("blocked", false) {
		t.Fatalf("chat only: notifications go to the chat channel too: %v %v", cs, err)
	}
}

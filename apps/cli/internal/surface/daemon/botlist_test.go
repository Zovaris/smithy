package daemon

import (
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/bots"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
)

func TestBotsAreListedWithWhatTheyDo(t *testing.T) {
	sv, c := routineServer(t)
	answering(sv, "ok")
	c.say("1", "", "hi")
	c.see("t1", "ok")
	run(t, sv, "digest")
	s := c.session("t1")
	if err := sv.askDecision(Decision{ID: "ask-1", Question: "Which one?", Options: []string{"a", "b"}, Session: s}); err != nil {
		t.Fatal(err)
	}
	writeBot(t, "broken", "---\nspeed: x\n---\nHi.")
	srv := httptest.NewServer(sv.Handler())
	t.Cleanup(srv.Close)
	call := func(method, path, body string) (api.BotList, int, string) {
		res := do(t, method, srv.URL+path, body, auth)
		b, _ := io.ReadAll(res.Body)
		var l api.BotList
		_ = json.Unmarshal(b, &l)
		return l, res.StatusCode, string(b)
	}
	l, code, _ := call("GET", "/v1/bots", "")
	if code != 200 || len(l.Bots) != 3 || l.Bots[0].Name != "smithy" || l.Bots[1].Name != "broken" || l.Bots[2].Name != "ideas" {
		t.Fatalf("%d %+v", code, l)
	}
	if b := l.Bots[0]; b.State != StatusNeedsYou || len(b.Waiting) != 1 || len(b.Sessions) != 2 || b.Sessions[0].Instructions != "" || len(b.Routines) != 1 || len(b.Channels) != 1 || b.Channels[0].Name != "talk" || !b.Ours || b.Merges != "manual" {
		t.Fatalf("%+v", b)
	}
	if b := l.Bots[1]; b.State != "off" || !strings.Contains(b.Error, "speed") {
		t.Fatalf("%+v", b)
	}
	if b := l.Bots[2]; b.State != "idle" || b.About == "" {
		t.Fatalf("%+v", b)
	}

	body := func(text, was string) string {
		b, _ := json.Marshal(api.BotEdit{Text: text, Was: was})
		return string(b)
	}
	if l, code, said := call("PUT", "/v1/bots/ops", body("---\nabout: Watches.\nautonomy: auto\n---\nWatch.", "")); code != 200 || len(l.Bots) != 4 || l.Bots[3].Merges != "auto" {
		t.Fatalf("%d %s", code, said)
	}
	for name, q := range map[string][2]string{
		"written over":  {"/v1/bots/ops", body("Other.", "")},
		"a mistake":     {"/v1/bots/new", body("---\nautonomy: maybe\n---\nHi.", "")},
		"nothing in it": {"/v1/bots/new", body("", "")},
		"a bad name":    {"/v1/bots/New%2F..", body("Hi.", "")},
	} {
		if _, code, said := call("PUT", q[0], q[1]); code/100 != 4 {
			t.Errorf("%s: %d %s", name, code, said)
		}
	}
	where := func(e api.BotEdit) string { e.Text = "Hi."; b, _ := json.Marshal(e); return string(b) }
	for name, e := range map[string]api.BotEdit{
		"no such channel": {Channel: "nowhere"},
		"no app for it":   {NewChannel: "reviews"},
		"two places":      {Channel: "talk", NewChannel: "reviews"},
	} {
		if _, code, said := call("PUT", "/v1/bots/placed", where(e)); code != 400 || slices.Contains(bots.Names(), "placed") {
			t.Errorf("%s: %d %s", name, code, said)
		}
	}
	if l, code, _ := call("PUT", "/v1/bots/placed", where(api.BotEdit{Channel: "talk"})); code != 200 || !strings.HasPrefix(l.Said, "The bot placed is ready and answers in talk on Discord.") || channelNamed(t, "talk").As != "placed" {
		t.Errorf("%d %q", code, l.Said)
	}
	if err := connect.Give(channelNamed(t, "talk").Key(), ""); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(api.BotEdit{Text: "Hello.", Was: "Hi.\n", Channel: "talk"})
	if l, code, _ := call("PUT", "/v1/bots/placed", string(b)); code != 200 || !strings.HasPrefix(l.Said, "The bot placed is saved and answers in talk on Discord.") || channelNamed(t, "talk").As != "placed" {
		t.Errorf("a channel for a bot there is: %d %q", code, l.Said)
	}
	// A bot keeps its apps when its file is edited, and a later one of its name does not get them.
	open(t, "gmail", api.AppUse{Bots: []string{"ops", "placed"}})
	text, _, _ := bots.Text("ops")
	if _, code, said := call("PUT", "/v1/bots/ops", body("Watch it all.", text)); code != 200 || !slices.Contains(readApps()["gmail"].Bots, "ops") {
		t.Errorf("an edit took its apps: %d %s %+v", code, said, readApps())
	}
	if _, code, _ := call("DELETE", "/v1/bots/ops", ""); code != 200 || slices.Contains(readApps()["gmail"].Bots, "ops") {
		t.Errorf("delete: %d %+v", code, readApps())
	}
	if _, code, _ := call("DELETE", "/v1/bots/smithy", ""); code != 400 {
		t.Errorf("deleted the one that ships: %d", code)
	}
	if err := bots.Save(bots.Main, "Mine."); err != nil {
		t.Fatal(err)
	}
	if _, code, _ := call("DELETE", "/v1/bots/smithy", ""); code != 200 {
		t.Errorf("back to the one that ships: %d", code)
	}
	if _, err := os.Stat(bots.Path(bots.Main)); err == nil {
		t.Error("the file is still there")
	}
}

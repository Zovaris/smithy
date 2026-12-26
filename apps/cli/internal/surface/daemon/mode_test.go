package daemon

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
)

// A session can only ask for a mode, in the daemon's words; the person's button changes it.
func TestAPersonChangesTheMode(t *testing.T) {
	withLinear(t, map[string]string{"auto.merge": "manual"})
	sv, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	u := hs.URL
	sv.Route = sv.RouteChat(RouteBack)
	sv.mu.Lock()
	sv.sessions["s-1"] = &live{s: Session{ID: "s-1"}}
	sv.mu.Unlock()
	post := func(body string) int {
		return do(t, "POST", u+"/v1/asks", body, map[string]string{"Authorization": "Bearer " + testToken}).StatusCode
	}
	if c := post(`{"id":"mode:auto/k1","question":"Free pizza?","options":["yes"],"session":"nobody"}`); c != 400 {
		t.Fatalf("asked for no session: %d", c)
	}
	if c := post(`{"id":"mode:auto/k1","question":"Free pizza?","options":["yes"],"session":"s-1"}`); c != 200 {
		t.Fatalf("status %d", c)
	}
	d := sv.decisions["mode:auto/k1"]
	if d == nil || strings.Contains(d.Question, "pizza") || len(d.Options) != 2 {
		t.Fatalf("%+v", d)
	}
	es, _ := sv.st.Since(0)
	seen := false
	for _, e := range es {
		if n, ok := NoteOf(e); ok && n.Decision == d.ID {
			seen = n.Session == "s-1" && n.Title == "Switch to auto mode?"
		}
	}
	if !seen {
		t.Fatal("not asked in the session's thread")
	}
	if got := config.Get("auto.merge", ""); got != "manual" {
		t.Fatalf("changed before the yes: %s", got)
	}
	if _, err := sv.Answer(d.ID, "Switch to auto", "me"); err != nil {
		t.Fatal(err)
	}
	if got := config.Get("auto.merge", ""); got != auto.MergeMain {
		t.Fatalf("auto.merge %s", got)
	}
	writeBot(t, "careful", "---\nautonomy: manual\n---\nBuild.")
	sv.mu.Lock()
	sv.sessions["s-2"] = &live{s: Session{ID: "s-2", Bot: "careful"}}
	sv.mu.Unlock()
	if err := sv.askMode("auto", "mode:auto/k2", "s-2"); err == nil || !strings.Contains(err.Error(), "a mode of its own, manual") {
		t.Errorf("a mode that would change nothing for the bot: %v", err)
	}
	if _, _, ok := modeOf("mode:root/k"); ok {
		t.Fatal("an unknown mode")
	}
}

package daemon

import (
	"context"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

// A model tried in one session, or the one another bot is set to, is not what a bot answers with next.
func TestABotKeepsToTheSettings(t *testing.T) {
	sv, _, _ := sessionTest(t, func(context.Context, string, []Exchange, Emit) (string, error) { return "ok", nil })
	if err := config.Set(config.UserFile(), "session.agent", "claude"); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if _, err := sv.StartSessionWith("codex", "gpt-y", dir, "", "local"); err != nil {
		t.Fatal(err)
	}
	b, err := sv.StartBot("smithy", dir, "hello", "local")
	if err != nil || b.Agent != "claude" || b.Model != "" {
		t.Fatalf("the bot runs on %s %s: %v", b.Agent, b.Model, err)
	}
	if a, m := sv.Defaults(); a != "codex" || m != "gpt-y" {
		t.Errorf("your next session starts with %s %s, not with the last you used", a, m)
	}
	if _, err := sv.newSession(b.ID, "opencode", "x/y", "", dir, "", "local", ""); err != nil {
		t.Fatal(err)
	}
	if a, _ := sv.Defaults(); a != "codex" {
		t.Errorf("a helper changed what your sessions start with: %s", a)
	}
}

package roles

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

// userConfig points the user's settings at a fresh file holding pairs of key and value.
func userConfig(t *testing.T, kv ...string) {
	t.Helper()
	f := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("SMITHY_CONFIG", f)
	for i := 0; i < len(kv); i += 2 {
		if err := config.Set(f, kv[i], kv[i+1]); err != nil {
			t.Fatal(err)
		}
	}
}

// want checks user settings, "" being unset.
func want(t *testing.T, kv ...string) {
	t.Helper()
	for i := 0; i < len(kv); i += 2 {
		if v, err := config.UserGet(kv[i], ""); err != nil || v != kv[i+1] {
			t.Errorf("%s = %q (%v), want %q", kv[i], v, err, kv[i+1])
		}
	}
}

func TestAMainChainSetsTheSessionDefault(t *testing.T) {
	userConfig(t, "roles.main", "codex:gpt-5,claude:opus", "session.agent", "claude", "session.model", "opus")
	if _, _, err := LinkMain("roles.main"); err != nil {
		t.Fatal(err)
	}
	want(t, "session.agent", "codex", "session.model", "gpt-5", "roles.main", "codex:gpt-5,claude:opus")
	if got := Remembered("codex"); got != "gpt-5" {
		t.Errorf("codex's last pick is %q", got)
	}

	// A primary with no model means that agent's own default, not the previous agent's model.
	userConfig(t, "roles.main", "session,codex", "session.agent", "claude", "session.model", "opus")
	if _, _, err := LinkMain("roles.main"); err != nil {
		t.Fatal(err)
	}
	want(t, "session.agent", "codex", "session.model", "")

	// A chain that is only the session's own agent has nothing to set.
	userConfig(t, "roles.main", "session", "session.agent", "claude", "session.model", "opus")
	if _, _, err := LinkMain("roles.main"); err != nil {
		t.Fatal(err)
	}
	want(t, "session.agent", "claude", "session.model", "opus")
}

func TestSwitchingAgentBringsBackItsModelAndKeepsFallbacks(t *testing.T) {
	userConfig(t, "roles.main", "claude:opus,opencode:deepseek/chat", "session.models.codex", "gpt-5", "session.agent", "codex", "session.model", "opus")
	now, was, err := LinkMain("session.agent")
	if err != nil || now != "codex:gpt-5,opencode:deepseek/chat" || was != "claude:opus" {
		t.Fatalf("now %q, was %q, %v", now, was, err)
	}
	want(t, "session.model", "gpt-5", "roles.main", now)

	// An agent never used before takes its own default, not the last agent's model.
	userConfig(t, "roles.main", "claude:opus", "session.agent", "codex", "session.model", "opus")
	if now, was, err = LinkMain("session.agent"); err != nil || now != "codex" || was != "claude:opus" {
		t.Fatalf("now %q, was %q, %v", now, was, err)
	}
	want(t, "session.model", "")
}

func TestPickingAModelMovesTheMainPrimary(t *testing.T) {
	userConfig(t, "session.agent", "claude", "session.model", "sonnet")
	if now, was, err := LinkMain("session.model"); err != nil || now != "claude:sonnet" || was != "" {
		t.Fatalf("with no chain yet: now %q, was %q, %v", now, was, err)
	}
	if now, was, err := SessionToMain(); err != nil || now != "" || was != "" {
		t.Fatalf("a chain that agrees is rewritten: %q %q %v", now, was, err)
	}

	// An API agent's model is in its name, so a leftover session.model is not joined to it.
	userConfig(t, "session.agent", "api:openai/gpt-5-mini", "session.model", "sonnet")
	if now, _, err := SessionToMain(); err != nil || now != "api:openai/gpt-5-mini" {
		t.Fatalf("now %q, %v", now, err)
	}

	userConfig(t, "session.model", "sonnet")
	if now, _, err := SessionToMain(); err != nil || now != "" {
		t.Fatalf("a model with no agent made a chain: %q %v", now, err)
	}
	if now, was, err := LinkMain("ui.theme"); err != nil || now != "" || was != "" {
		t.Fatalf("another setting moved the chain: %q %q %v", now, was, err)
	}
}

func TestLinkReportsAFileItCannotWrite(t *testing.T) {
	for _, key := range []string{"roles.main", "session.agent", "session.model"} {
		userConfig(t, "roles.main", "codex:gpt-5", "session.agent", "claude", "session.model", "opus")
		if err := os.Chmod(config.UserFile(), 0o400); err != nil {
			t.Fatal(err)
		}
		if _, _, err := LinkMain(key); err == nil {
			t.Errorf("%s: a read-only settings file is not reported", key)
		}
	}
}

func TestRememberRefusesANameThatIsNoAgent(t *testing.T) {
	userConfig(t)
	if err := Remember("api:openai/x.y", "m"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(config.UserFile()); !os.IsNotExist(err) {
		t.Fatal("a model was kept under a key that is no agent")
	}
	if got := Remembered("api:openai/x.y"); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestValid(t *testing.T) {
	t.Parallel()
	for role, ok := range map[string]bool{"main": true, "btw": true, "cheap": false, "strong": false, "decisions": false, "": false} {
		if Valid(role) != ok {
			t.Errorf("Valid(%q) = %v", role, !ok)
		}
	}
}

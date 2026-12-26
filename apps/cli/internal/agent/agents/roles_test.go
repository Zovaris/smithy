package agents

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/roles"
	"github.com/Zovaris/smithy/apps/cli/internal/data/auth"
	"github.com/Zovaris/smithy/apps/cli/internal/x/testkit"
)

// roleSetup puts fake claude and codex CLIs first on PATH, a fresh smithy home and config, and a
// read-only prompt. claude prints its usage-limit result; codex answers with its argv.
func roleSetup(t *testing.T, role, chain string) (prompt, home string) {
	t.Helper()
	home = t.TempDir()
	t.Setenv("SMITHY_HOME", home)
	t.Setenv("SMITHY_CONFIG", filepath.Join(home, "config.json"))
	t.Setenv("SMITHY_EVENTS", "off")
	t.Setenv("AGENT_CLI", "")
	t.Setenv("AGENT_CMD", "")
	t.Setenv("AGENT_PROTOCOL", "")
	bin := t.TempDir()
	claude := "#!/bin/sh\necho \"base=$ANTHROPIC_BASE_URL\" > \"$FAKE_OUT\"\n" +
		"echo '{\"type\":\"result\",\"is_error\":true,\"result\":\"You have hit your usage limit · resets 3pm\"}'\nexit 1\n"
	codex := "#!/bin/sh\necho \"codex answered: $*\"\n"
	testkit.Exe(filepath.Join(bin, "claude"), claude)
	testkit.Exe(filepath.Join(bin, "codex"), codex)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_OUT", filepath.Join(home, "claude.env"))
	os.WriteFile(filepath.Join(home, "config.json"), []byte(`{"roles":{"`+role+`":"`+chain+`"},"provider":{"mygw":{"url":"https://gw.example.com"}},"kit":{"mcp":"false"}}`), 0o600)
	prompt = filepath.Join(t.TempDir(), "p.md")
	os.WriteFile(prompt, []byte("hi"), 0o644)
	return prompt, home
}

func capture(t *testing.T, f func() int) (rc int, stdout, stderr string) {
	t.Helper()
	or, ow, _ := os.Pipe()
	er, ew, _ := os.Pipe()
	so, se := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = ow, ew
	var bo, be bytes.Buffer
	done := make(chan struct{}, 2)
	go func() { io.Copy(&bo, or); done <- struct{}{} }()
	go func() { io.Copy(&be, er); done <- struct{}{} }()
	rc = f()
	ow.Close()
	ew.Close()
	<-done
	<-done
	os.Stdout, os.Stderr = so, se
	return rc, bo.String(), be.String()
}

func TestRoleFallsBackToTheNextEntryOnALimit(t *testing.T) {
	p, _ := roleSetup(t, "main", "claude:opus,codex:gpt-5")
	rc, out, errOut := capture(t, func() int { return AgentMain([]string{"--readonly", "--role", "main", p}) })
	if rc != 0 || !strings.Contains(out, "codex answered") || !strings.Contains(out, "gpt-5") {
		t.Fatalf("rc=%d out=%q err=%q", rc, out, errOut)
	}
	if !strings.Contains(errOut, "claude usage limit → using codex:gpt-5 (role main)") {
		t.Errorf("the fallback is not said: %q", errOut)
	}
	if strings.Contains(out, "hit your usage limit") {
		t.Errorf("the failed entry's output leaks into the answer: %q", out)
	}
}

func TestRoleStopsNamingEveryEntryWhenAllFail(t *testing.T) {
	p, _ := roleSetup(t, "main", "claude:opus,codex:gpt-5")
	t.Setenv(roles.FakeEnv, "codex")
	rc, _, errOut := capture(t, func() int { return AgentMain([]string{"--readonly", "--role", "main", p}) })
	if rc != ExitLimited {
		t.Errorf("rc = %d, want %d", rc, ExitLimited)
	}
	if !strings.Contains(errOut, "role main: every entry failed: claude:opus (usage limit), codex:gpt-5 (usage limit (fake))") {
		t.Errorf("stderr = %q", errOut)
	}
}

func TestRoleProviderKeyStaysOutOfLogsAndArgs(t *testing.T) {
	p, home := roleSetup(t, "main", "mygw:sonnet,codex:gpt-5")
	const key = "sk-provider-very-secret-42"
	if err := auth.Set(roles.KeyService("mygw"), key); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(home, "run.log")
	rc, out, errOut := capture(t, func() int { return AgentMain([]string{"--readonly", "--role", "main", "--log", log, p}) })
	if rc != 0 {
		t.Fatalf("rc=%d err=%q", rc, errOut)
	}
	if b, _ := os.ReadFile(filepath.Join(home, "claude.env")); !strings.Contains(string(b), "base=https://gw.example.com") {
		t.Errorf("claude did not get the provider's base URL: %q", b)
	}
	logged, _ := os.ReadFile(log)
	cfg, _ := os.ReadFile(filepath.Join(home, "config.json"))
	for name, s := range map[string]string{"stdout": out, "stderr": errOut, "log": string(logged), "config": string(cfg)} {
		if strings.Contains(s, key) {
			t.Errorf("the provider key leaks into %s", name)
		}
	}
	if !strings.Contains(errOut, "mygw usage limit → using codex:gpt-5") {
		t.Errorf("stderr = %q", errOut)
	}
}

func TestRoleProviderWithNoKeyFailsOver(t *testing.T) {
	p, _ := roleSetup(t, "main", "mygw:sonnet,codex:gpt-5")
	rc, out, errOut := capture(t, func() int { return AgentMain([]string{"--readonly", "--role", "main", p}) })
	if rc != 0 || !strings.Contains(out, "codex answered") || !strings.Contains(errOut, "mygw auth → using codex:gpt-5") {
		t.Fatalf("rc=%d out=%q err=%q", rc, out, errOut)
	}
}

func TestUnknownRoleIsAUsageError(t *testing.T) {
	p, _ := roleSetup(t, "main", "codex")
	if rc, _, _ := capture(t, func() int { return AgentMain([]string{"--role", "nope", p}) }); rc != 2 {
		t.Errorf("rc = %d", rc)
	}
}

func TestConsultFollowsTheDecideRolesFallbacks(t *testing.T) {
	_, home := roleSetup(t, "main", "claude:opus")
	os.WriteFile(filepath.Join(home, "config.json"), []byte(`{"kit":{"mcp":"false"},"roles":{"decisions":"claude:old"},"roster":{"models":[
 {"id":"claude:anthropic/opus","tier":"top","roles":["decide"],"fallback":["codex:openai/gpt-5"]},
 {"id":"codex:openai/gpt-5","tier":"strong","roles":["decide"]}]}}`), 0o600)
	rc, out, errOut := capture(t, func() int { return ConsultMain([]string{"Which?", "a, b"}) })
	if rc != 0 || !strings.Contains(out, "codex answered") || !strings.Contains(errOut, "claude usage limit → using codex:gpt-5 (role decide)") {
		t.Fatalf("rc=%d out=%q err=%q", rc, out, errOut)
	}
}

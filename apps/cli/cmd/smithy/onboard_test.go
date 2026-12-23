package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/x/testkit"
)

func onboardSandbox(t *testing.T, tiers bool) (repo string, env []string, cfg string) {
	t.Helper()
	repo, env = sandbox(t)
	var home, pathDir string
	for i, e := range env {
		if v, ok := strings.CutPrefix(e, "HOME="); ok {
			home = v
		}
		if v, ok := strings.CutPrefix(e, "PATH="); ok {
			pathDir = strings.SplitN(v, string(os.PathListSeparator), 2)[0]
			env[i] = e
		}
	}
	if err := testkit.Exe(filepath.Join(pathDir, "claude"), "#!/bin/sh\nexit 0\n"); err != nil {
		t.Fatal(err)
	}
	cfg = filepath.Join(home, "config.json")
	if !tiers {
		return repo, env, cfg
	}
	if err := os.WriteFile(cfg, []byte(`{"roster":{"models":[
 {"id":"claude:anthropic/claude-haiku-5","tier":"cheap","roles":["explore","docs","watch"]},
 {"id":"claude:anthropic/claude-sonnet-5","tier":"mid","roles":["build","test","review"]},
 {"id":"claude:anthropic/claude-opus-5","tier":"strong","roles":["orchestrate","plan","decide"]}]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return repo, env, cfg
}

func TestOnboardDetectShowsTheRoster(t *testing.T) {
	repo, env, _ := onboardSandbox(t, true)
	out, errOut, code := run(t, repo, env, "onboard", "--detect")
	if code != 0 {
		t.Fatalf("exit %d: %s %s", code, out, errOut)
	}
	for _, want := range []string{"harness claude", "claude:anthropic/claude-opus-5", "claude:anthropic/claude-haiku-5", "no changes"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

// Someone who jumps over 0.32 keeps a config.json with the settings the roster replaced: smithy
// says there is no roster, starts no agent on a guessed model, and leaves the file alone.
func TestSettingsFromBeforeTheRosterAreNotRead(t *testing.T) {
	repo, env, cfg := onboardSandbox(t, false)
	old := `{"models":{"claude-cli":{"cheap":"old-haiku","strong":"old-opus"},"codex":{"cheap":"old-mini"}},"roles":{"cheap":"claude:old-haiku","decisions":"claude:old-opus","main":"claude:kept"}}`
	if err := os.WriteFile(cfg, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "p.md")
	os.WriteFile(p, []byte("hi"), 0o600)
	for _, c := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"roster"}, 0, "no roster yet"},
		{[]string{"route", "--text", "fix a typo in README"}, 0, "no roster: ask the user once"},
		{[]string{"onboard", "--detect"}, 0, "nothing to propose"},
		{[]string{"doctor"}, -1, "no roster: workers run on the session model"},
		{[]string{"setup", "status"}, 0, "roster: none"},
		{[]string{"config", "list"}, 0, "claude:kept"},
		{[]string{"agent", "--readonly", "--role", "build", p}, 2, "role build needs a roster"},
		{[]string{"agent", "--readonly", "--role", "cheap", p}, 2, "unknown role"},
		{[]string{"agent", "--readonly", "--model", "cheap", p}, -1, "no roster to pick a cheap model from"},
		{[]string{"consult", "Which?", "a, b"}, -1, "using the CLI's default model"},
	} {
		out, errOut, code := run(t, repo, env, c.args...)
		if all := out + errOut; (c.code >= 0 && code != c.code) || !strings.Contains(all, c.want) || strings.Contains(all, "panic") || strings.Contains(all, "old-") {
			t.Errorf("%v: exit %d, want %q in:\n%s", c.args, code, c.want, all)
		}
	}
	if b, _ := os.ReadFile(cfg); string(b) != old {
		t.Errorf("config.json changed: %s", b)
	}
}

func TestOnboardRefusesWithoutATerminal(t *testing.T) {
	repo, env, _ := onboardSandbox(t, true)
	_, errOut, code := run(t, repo, env, "onboard")
	if code != 2 || !strings.Contains(errOut, "only you start it") {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	env = append(env, "SMITHY_WARDEN_ITEM=b/w1")
	if _, _, code := run(t, repo, env, "onboard"); code != 2 {
		t.Errorf("worker exit %d", code)
	}
}

func TestMCPServesTheOnboardPrompt(t *testing.T) {
	repo, env, _ := onboardSandbox(t, true)
	c := exec.Command(bin, "mcp")
	c.Dir, c.Env = repo, env
	c.Stdin = strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"prompts/list"}` + "\n" + `{"jsonrpc":"2.0","id":2,"method":"prompts/get","params":{"name":"onboard"}}` + "\n")
	b, err := c.Output()
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	for _, want := range []string{`"name":"onboard"`, "smithy onboard --detect", "Only after I say yes"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
	c = exec.Command(bin, "mcp", "--readonly")
	c.Dir, c.Env = repo, env
	c.Stdin = strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"prompts/list"}` + "\n")
	b, _ = c.Output()
	if strings.Contains(string(b), `"onboard"`) {
		t.Errorf("readonly server lists the prompt: %s", b)
	}
}

func TestAgentRunOutsideTheRosterSuggestsOnceAfterThree(t *testing.T) {
	repo, env, _ := onboardSandbox(t, false)
	pf := filepath.Join(repo, "p.md")
	os.WriteFile(pf, []byte("hi"), 0o644)
	var all string
	for i := 1; i <= 5; i++ {
		_, errOut, code := run(t, repo, append(env, "AGENT_CLI=claude"), "agent", "--model", "deepseek-chat", pf)
		if code != 0 {
			t.Fatalf("run %d exit %d: %s", i, code, errOut)
		}
		if n := strings.Count(errOut, "ran build successfully"); (i == 3) != (n == 1) || (i != 3 && n != 0) {
			t.Fatalf("run %d: suggestion count %d in %q", i, n, errOut)
		}
		all += errOut
	}
	if !strings.Contains(all, "claude:anthropic/deepseek-chat") {
		t.Errorf("id missing: %s", all)
	}
	out, _, _ := run(t, repo, env, "roster", "suggest", "decline", "claude:anthropic/deepseek-chat", "build")
	if !strings.Contains(out, "declined") {
		t.Fatalf("decline: %s", out)
	}
	if out, _, _ := run(t, repo, env, "roster", "suggest"); !strings.Contains(out, "no suggestions") {
		t.Errorf("declined pair listed: %s", out)
	}
}

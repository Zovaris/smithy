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
	if err := os.WriteFile(cfg, []byte(`{"models":{"claude-cli":{"cheap":"claude-haiku-5","mid":"claude-sonnet-5","strong":"claude-opus-5"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return repo, env, cfg
}

func TestOnboardDetectShowsTheProposalAndMigratesOldTiers(t *testing.T) {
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
	if !strings.Contains(errOut, "migrated") {
		t.Errorf("old tiers not migrated: %s", errOut)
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

package agents

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

func TestPickIsReadBackAsWritten(t *testing.T) {
	for in, want := range map[string]Pick{
		"codex:gpt-5.5#low":               {Agent: "codex", Model: "gpt-5.5", Effort: "low"},
		"opencode:openrouter/x/y":         {Agent: "opencode", Model: "openrouter/x/y"},
		"api:openrouter/deepseek/v4:free": {}, // a colon is no part of an api model
		"api:deepseek/deepseek-chat":      {Agent: "api:deepseek/deepseek-chat"},
	} {
		p, err := ParsePick(in)
		if want.Agent == "" {
			if err == nil && p.String() != in {
				t.Errorf("%s = %+v", in, p)
			}
			continue
		}
		if err != nil || p != want || p.String() != in {
			t.Errorf("%s = %+v %q %v", in, p, p.String(), err)
		}
	}
	for _, bad := range []string{"session", "", "a b", "codex:-x"} {
		if p, err := ParsePick(bad); err == nil {
			t.Errorf("%q = %+v, want an error", bad, p)
		}
	}
	if v, _, err := config.Normalize("auto.model", " claude:opus#max "); err != nil || v != "claude:opus#medium" {
		t.Errorf("the setting is saved as %q %v", v, err)
	}
	if !config.UserOnly("auto.model") {
		t.Error("a repo must not pick the model")
	}
}

// A person's choice wins over the roster, the role and the tier the warden asked for.
func TestAChosenModelRunsTheTask(t *testing.T) {
	withRoster(t, testRoster)
	wh, bin := t.TempDir(), t.TempDir()
	t.Setenv("WARDEN_HOME", wh)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	out := filepath.Join(t.TempDir(), "args")
	for _, n := range []string{"claude", "codex", "opencode"} {
		if err := os.WriteFile(filepath.Join(bin, n), []byte("#!/bin/sh\necho "+n+" \"$@\" >> "+out+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, k := range []string{"AGENT_CLI", "AGENT_CMD", "AGENT_PROTOCOL", "AGENT_MODEL", "AGENT_EFFORT"} {
		t.Setenv(k, "")
	}
	os.MkdirAll(filepath.Join(wh, "b"), 0o755)
	brief := func(id string) string {
		f := filepath.Join(wh, "b", id+".brief.md")
		os.WriteFile(f, []byte("Model: strong\nuse codex\n"), 0o600)
		return f
	}
	old := PickOf
	t.Cleanup(func() { PickOf = old })
	PickOf = func(batch, item string) (Pick, bool) {
		return Pick{Agent: "claude", Model: "claude-opus-5-6", Effort: "low"}, batch == "b" && item == "i1"
	}
	run := func(args ...string) string {
		os.Remove(out)
		AgentMain(args)
		b, _ := os.ReadFile(out)
		return string(b)
	}
	if got := run("--role", "build", "--model", "strong", "--cwd", t.TempDir(), brief("i1")); !strings.HasPrefix(got, "claude ") || !strings.Contains(got, "claude-opus-5-6") || !strings.Contains(got, "low") {
		t.Errorf("the chosen model did not run: %q", got)
	}
	if got := run("--role", "build", "--model", "strong", "--cwd", t.TempDir(), brief("i2")); !strings.HasPrefix(got, "codex ") {
		t.Errorf("another task keeps the roster: %q", got)
	}
}

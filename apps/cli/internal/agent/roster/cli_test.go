package roster

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runCLI(t *testing.T, args ...string) (int, string) {
	t.Helper()
	r, w, _ := os.Pipe()
	so, se := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = w, w
	code := Main(args)
	w.Close()
	os.Stdout, os.Stderr = so, se
	b, _ := io.ReadAll(r)
	return code, string(b)
}

func TestCLIEditsModelsRolesAndLimits(t *testing.T) {
	t.Setenv("SMITHY_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	t.Chdir(t.TempDir())
	steps := []struct {
		args []string
		code int
	}{
		{[]string{"model", "add", "opencode:deepseek/deepseek-chat", "--tier", "cheap", "--roles", "build,explore"}, 0},
		{[]string{"model", "add", "codex:openai/gpt-5", "--tier", "strong", "--roles", "review", "--fallback", "opencode:deepseek/deepseek-chat"}, 0},
		{[]string{"model", "add", "codex:openai/gpt-5", "--tier", "strong"}, 1},
		{[]string{"model", "add", "bad-id", "--tier", "cheap"}, 1},
		{[]string{"model", "add", "pi:x/y", "--tier", "judge"}, 1},
		{[]string{"model", "set", "codex:openai/gpt-5", "--roles", "review,decide"}, 0},
		{[]string{"role", "add", "triage", "--spawn", "explore", "--about", "sorts issues"}, 0},
		{[]string{"role", "set", "review", "--about", "reads diffs"}, 0},
		{[]string{"role", "rm", "review"}, 1},
		{[]string{"limits", "max_depth=4", "max_running=30"}, 0},
		{[]string{"limits", "max_depth=0"}, 1},
		{[]string{"limits", "max_depth=6"}, 1},
		{[]string{"limits", "max_depth=5"}, 0},
		{[]string{"limits", "max_depth=4"}, 0},
		{[]string{"model", "rm", "opencode:deepseek/deepseek-chat"}, 1},
	}
	for _, s := range steps {
		if c, out := runCLI(t, s.args...); c != s.code {
			t.Fatalf("%v = %d, want %d: %s", s.args, c, s.code, out)
		}
	}
	c, out := runCLI(t, "list")
	for _, want := range []string{"codex:openai/gpt-5", "strong", "review,decide", "triage", "reads diffs", "max_depth 4", "max_running 30"} {
		if c != 0 || !strings.Contains(out, want) {
			t.Errorf("list missing %q:\n%s", want, out)
		}
	}
	if c, out := runCLI(t, "resolve", "build"); c != 0 || !strings.Contains(out, "opencode:deepseek/deepseek-chat") {
		t.Errorf("resolve = %d %s", c, out)
	}
	if c, _ := runCLI(t, "resolve", "docs"); c != 3 {
		t.Errorf("no match exit %d, want 3", c)
	}
	if c, _ := runCLI(t, "role", "rm", "triage"); c != 0 {
		t.Error("custom role not removed")
	}
}

func TestResolveUnknownRoleIsUsageError(t *testing.T) {
	t.Setenv("SMITHY_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	t.Chdir(t.TempDir())
	code, out := runCLI(t, "resolve", "nosuchrole")
	if code != 2 || !strings.Contains(out, "unknown role") {
		t.Fatalf("code %d: %s", code, out)
	}
}

func TestLimitsDepthRangeMessage(t *testing.T) {
	t.Setenv("SMITHY_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	t.Chdir(t.TempDir())
	if c, out := runCLI(t, "limits", "max_depth=6"); c != 1 || !strings.Contains(out, "1-5") {
		t.Errorf("max_depth=6 = %d %q, want a refusal naming 1-5", c, out)
	}
}

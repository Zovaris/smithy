package agents

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents/sandbox"
)

func TestBypassLiftsTheChecksOfEveryHarness(t *testing.T) {
	t.Parallel()
	none := func(string) string { return "" }
	argv := func(cli string, o Options) string {
		s, err := Build(cli, o, "p", nil, "", none)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(s.Argv, " ")
	}
	for _, profile := range []string{"", "auto"} {
		on := Options{Bypass: true, Profile: profile}
		if a := argv("claude", on); !strings.Contains(a, "--permission-mode bypassPermissions") || strings.Contains(a, "Tools") {
			t.Errorf("claude %q: %s", profile, a)
		}
		if a := argv("codex", on); !strings.Contains(a, "--dangerously-bypass-approvals-and-sandbox") || strings.Contains(a, "--sandbox ") {
			t.Errorf("codex %q: %s", profile, a)
		}
		if p := OpenCodePermission(on, "/h"); p != "" {
			t.Errorf("opencode %q: %s", profile, p)
		}
		for _, o := range []Options{{Bypass: true, Profile: profile, ReadOnly: true}, {Bypass: true, Profile: profile, Sandbox: "native", SandboxSettings: "{}"}} {
			if a := argv("claude", o) + argv("codex", o); strings.Contains(strings.ToLower(a), "bypass") {
				t.Errorf("a read-only or sandboxed run was let loose: %s", a)
			}
		}
	}
	if o := (Options{Bypass: true, Profile: "auto", ReadOnly: true}); OpenCodePermission(o, "/h") == "" {
		t.Error("a read-only opencode run lost its rules")
	}
}

func TestBypassComesFromTheUserAlone(t *testing.T) {
	home, repo := t.TempDir(), t.TempDir()
	t.Setenv("SMITHY_HOME", home)
	t.Setenv("HOME", home)
	t.Setenv(PermissionsEnv, "")
	write := func(dir, v string) {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"agent":{"permissions":"`+v+`"}}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(repo, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(repo, ".smithy"), "bypass")
	t.Chdir(repo)
	if BypassSet() {
		t.Error("a repo turned the checks off")
	}
	t.Setenv(PermissionsEnv, "bypass")
	if !BypassSet() {
		t.Error("the image's default is not used")
	}
	set, err := apiTools(Options{Cwd: repo}, "m", "off", sandbox.HostProbe())
	if err != nil {
		t.Fatal(err)
	}
	defer set.Close()
	if !slices.Contains(set.Allow, "Bash(*)") || !slices.Contains(set.Deny, "Read(~/.ssh/**)") {
		t.Errorf("smithy's own loop: allow %v, deny %v", set.Allow, set.Deny)
	}
	write(home, "default")
	if BypassSet() {
		t.Error("the user's setting must win over the image's default")
	}
}

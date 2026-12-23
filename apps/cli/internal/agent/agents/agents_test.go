package agents

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents/skills"
	"github.com/Zovaris/smithy/apps/cli/internal/x/testkit"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestReadOnlyClaudeCannotReadSecrets(t *testing.T) {
	t.Parallel()
	s, err := Build("claude", Options{ReadOnly: true}, "P", nil, "", env(nil))
	if err != nil {
		t.Fatal(err)
	}
	i := slices.Index(s.Argv, "--disallowedTools")
	if i < 0 || !slices.Contains(s.Argv[i:], "Read(~/.smithy/auth.json)") || !slices.Contains(s.Argv[i:], "Bash(*auth.json*)") {
		t.Fatalf("read-only claude may read the auth file: %q", s.Argv)
	}
}

func TestBuildDshPassesTheModelAsAPatch(t *testing.T) {
	t.Parallel()
	for model, want := range map[string]string{
		"deepseek-v4-pro":            "provider: deepseek-official\n    model: deepseek-v4-pro\n",
		"openrouter/deepseek/r2-max": "provider: openrouter\n    model: deepseek/r2-max\n",
	} {
		s, err := Build("dsh", Options{Model: model}, "P", nil, "", env(nil))
		if err != nil || len(s.Argv) < 4 || s.Argv[1] != "headless" || s.Argv[2] != "--patch" {
			t.Fatalf("%s: argv %q, %v", model, s.Argv, err)
		}
		b, err := os.ReadFile(s.Argv[3])
		if err != nil || !strings.Contains(string(b), "- id: agent-default-model\n  config:\n    "+want) {
			t.Fatalf("%s: patch %q, %v", model, b, err)
		}
	}
	if _, err := Build("dsh", Options{Model: "x\n- id: evil"}, "P", nil, "", env(nil)); err == nil {
		t.Fatal("a model with a newline reached the patch")
	}
}

func TestBuild(t *testing.T) {
	t.Parallel()
	none := env(nil)
	cases := []struct {
		cli   string
		o     Options
		extra []string
		git   string
		want  []string
		stdin bool
		h     string
	}{
		{"claude", Options{Model: "opus"}, []string{"--x"}, "", []string{"claude", "-p", "--output-format", "json", "--permission-mode", "auto", "--model", "opus", "--x"}, true, "claude-cli"},
		{"claude", Options{ReadOnly: true}, nil, "", append([]string{"claude", "-p", "--output-format", "json", "--permission-mode", "plan", "--disallowedTools"}, SecretDenied()...), true, "claude-cli"},
		{"codex", Options{}, nil, "/r/.git", []string{"codex", "exec", "--sandbox", "workspace-write", "-c", "sandbox_workspace_write.network_access=true", "--add-dir", "/r/.git", "-"}, true, "codex"},
		{"codex", Options{ReadOnly: true, Model: "m"}, nil, "", []string{"codex", "exec", "--sandbox", "read-only", "-m", "m", "-"}, true, "codex"},
		{"opencode", Options{}, nil, "", []string{"opencode", "run", "--standalone", "--archived", "--auto", "P"}, false, "opencode"},
		{"opencode", Options{ReadOnly: true, Model: "a/b"}, nil, "", []string{"opencode", "run", "--standalone", "--archived", "--agent", "plan", "-m", "a/b", "P"}, false, "opencode"},
		{"agy", Options{ReadOnly: true}, nil, "", []string{"agy", "--mode", "plan", "-p", "P"}, false, "agy"},
		{"agy", Options{Model: "m"}, nil, "", []string{"agy", "--mode", "auto", "--dangerously-skip-permissions", "--model", "m", "-p", "P"}, false, "agy"},
		{"copilot", Options{}, nil, "", []string{"copilot", "--allow-all-tools", "--no-ask-user", "-p", "P"}, false, "copilot"},
		{"copilot", Options{ReadOnly: true, Model: "m"}, nil, "", []string{"copilot", "--plan", "--no-ask-user", "--model", "m", "-p", "P"}, false, "copilot"},
		{"grok", Options{}, nil, "", []string{"grok", "--always-approve", "-p", "P"}, false, "grok"},
		{"grok", Options{ReadOnly: true, Model: "m"}, nil, "", []string{"grok", "-m", "m", "-p", "P"}, false, "grok"},
		{"cursor", Options{Model: "m"}, nil, "", []string{"cursor-agent", "-p", "--force", "--model", "m", "P"}, false, "cursor"},
		{"pi", Options{ReadOnly: true}, nil, "", []string{"pi", "-p", "--tools", "read", "P"}, false, "pi"},
		{"claude", Options{Effort: "medium"}, nil, "", []string{"claude", "-p", "--output-format", "json", "--permission-mode", "auto", "--effort", "medium"}, true, "claude-cli"},
		{"codex", Options{ReadOnly: true, Effort: "low"}, nil, "", []string{"codex", "exec", "--sandbox", "read-only", "-c", "model_reasoning_effort=low", "-"}, true, "codex"},
		{"agy", Options{Effort: "medium"}, nil, "", []string{"agy", "--mode", "auto", "--dangerously-skip-permissions", "-p", "P"}, false, "agy"},
		{"dsh", Options{ReadOnly: true}, nil, "", []string{"dsh", "headless", "--approval-policy", "never", "--permission-mode", "read-only", "-"}, true, "dsh"},
		{"pi", Options{Model: "anthropic/claude-haiku-5-5"}, nil, "", []string{"pi", "-p", "--model", "anthropic/claude-haiku-5-5", "P"}, false, "pi"},
		{"cursor", Options{Model: "sonnet-5.5"}, nil, "", []string{"cursor-agent", "-p", "--force", "--model", "sonnet-5.5", "P"}, false, "cursor"},
		{"qwen", Options{Model: "m"}, nil, "", []string{"qwen", "--yolo", "--model", "m", "-p", "P"}, false, "qwen"},
		{"qwen", Options{ReadOnly: true}, nil, "", []string{"qwen", "-p", "P"}, false, "qwen"},
		{"freehand", Options{Model: "m"}, []string{"--x"}, "", []string{"freehand", "--model", "m", "--x", "-p", "P"}, false, "freehand"},
		{"claude", Options{Model: "claude-fable-5-2"}, nil, "", []string{"claude", "-p", "--output-format", "json", "--permission-mode", "auto", "--model", "claude-fable-5-2"}, true, "claude-cli"},
	}
	for _, c := range cases {
		s, err := Build(c.cli, c.o, "P", c.extra, c.git, none)
		if err != nil || !reflect.DeepEqual(s.Argv, c.want) || s.PromptStdin != c.stdin || s.Harness != c.h {
			t.Errorf("Build(%s, %+v) = %+v, %v; want %q stdin=%v %s", c.cli, c.o, s, err, c.want, c.stdin, c.h)
		}
	}
	auto := Options{Profile: "auto", SmithyBins: []string{"/opt/smithy/bin/smithy", "rel/smithy"}}
	s, _ := Build("/Apps/Claude Code/2.1/claude", auto, "", nil, "", env(map[string]string{"AGENT_PERMISSION_MODE": "bypassPermissions"}))
	argv := strings.Join(s.Argv, "\n")
	if s.Argv[0] != "/Apps/Claude Code/2.1/claude" || s.Harness != "claude-cli" || !strings.HasPrefix(argv, "/Apps/Claude Code/2.1/claude\n-p\n--output-format\njson\n--permission-mode\ndontAsk\n--allowedTools\n") {
		t.Errorf("claude auto profile = %q", s.Argv)
	}
	for _, want := range []string{"\nBash(git commit *)\n", "\nBash(git push origin *)\n", "\nBash(gh pr create *)\n", "\nBash(/opt/smithy/bin/smithy *)\n",
		"\n--disallowedTools\n", "\nBash(gh api *)\n", "\nBash(git -c *)\n", "\nRead(~/.ssh/**)\n", "\nEdit(**/.git/hooks/**)\n", "\nBash(/opt/smithy/bin/smithy auth *)\n",
		"\nBash(git fetch origin)\n", "\nBash(git worktree list)\n", "\nBash(git * --upload-pack*)\n", "\nBash(git * --receive-pack*)\n",
		"\nBash(git * --exec*)\n", "\nBash(git * --repo*)\n", "\nBash(git * --output*)\n", "\nBash(git push * http*)\n", "\nBash(git push * git@*)\n",
		"\nBash(git push * ssh*)\n", "\nBash(git push * file*)\n", "\nBash(git checkout * -- /*)\n", "\nBash(*>*)\n", "\nBash(* | tee *)\n"} {
		if !strings.Contains(argv+"\n", want) {
			t.Errorf("auto profile lacks %q", strings.TrimSpace(want))
		}
	}
	for _, bad := range []string{"Bash(*)", "bypass", "Bash(git *)", "Bash(gh *)", "Bash(*/", "rel/smithy", "Bash(git push *)", "Bash(git fetch *)", "Bash(git worktree *)", "Bash(git worktree)"} {
		if strings.Contains(argv, bad) {
			t.Errorf("auto profile allows %q: %q", bad, s.Argv)
		}
	}
	e := strings.Join(Env([]string{ProfileEnv + "=x", "A=1"}, s, auto), " ")
	if !strings.Contains(e, ProfileEnv+"=auto") || strings.Contains(e, ProfileEnv+"=x") {
		t.Errorf("workers don't inherit the profile: %s", e)
	}
	if e := strings.Join(Env([]string{ProfileEnv + "=auto"}, s, Options{}), " "); strings.Contains(e, ProfileEnv) {
		t.Errorf("profile leaked into a plain run: %s", e)
	}
	s, _ = Build("codex", auto, "", nil, "/r/.git", none)
	if want := []string{"codex", "exec", "--sandbox", "workspace-write", "-c", "sandbox_workspace_write.network_access=true", "--add-dir", "/r/.git", "-c", "approval_policy=never", "-"}; !reflect.DeepEqual(s.Argv, want) {
		t.Errorf("codex auto profile = %q", s.Argv)
	}
	s, _ = Build("claude", Options{}, "", nil, "", env(map[string]string{"AGENT_PERMISSION_MODE": "acceptEdits"}))
	if s.Argv[5] != "acceptEdits" {
		t.Errorf("AGENT_PERMISSION_MODE ignored: %q", s.Argv)
	}
	s, _ = Build("custom", Options{}, "", nil, "", env(map[string]string{"AGENT_CMD": "cat", "WARDEN_HARNESS": "pi"}))
	if !reflect.DeepEqual(s, Spec{Argv: []string{"bash", "-c", "cat"}, PromptStdin: true, Harness: "pi"}) {
		t.Errorf("custom = %+v", s)
	}
	if _, err := Build("", Options{}, "", nil, "", none); err != ErrNoCLI {
		t.Errorf("no CLI: %v", err)
	}
}

func TestClampEffort(t *testing.T) {
	t.Parallel()
	for in, want := range map[string][2]any{
		"": {"medium", false}, "low": {"low", false}, "minimal": {"low", false}, " Medium ": {"medium", false}, //nolint:gocritic // mapKey: the padded key is the case under test
		"high": {"medium", true}, "xhigh": {"medium", true}, "max": {"medium", true}, "bogus": {"medium", true},
	} {
		if e, c := ClampEffort(in); e != want[0] || c != want[1] {
			t.Errorf("ClampEffort(%q) = %q, %v; want %v", in, e, c, want)
		}
	}
}

func TestDefaultEffort(t *testing.T) {
	t.Setenv("SMITHY_CONFIG", filepath.Join(t.TempDir(), "c.json"))
	t.Setenv("AGENT_EFFORT", "high")
	if e := DefaultEffort(); e != "medium" {
		t.Errorf("env high → %q", e)
	}
	t.Setenv("AGENT_EFFORT", "low")
	if e := DefaultEffort(); e != "low" {
		t.Errorf("env low → %q", e)
	}
	t.Setenv("AGENT_EFFORT", "")
	if e := DefaultEffort(); e != "medium" {
		t.Errorf("default → %q", e)
	}
}

func TestResolveCLI(t *testing.T) {
	t.Parallel()
	only := func(bins ...string) func(string) bool {
		return func(b string) bool {
			for _, x := range bins {
				if x == b {
					return true
				}
			}
			return false
		}
	}
	if c := ResolveCLI(env(nil), only("cursor-agent", "pi")); c != "cursor" {
		t.Errorf("first installed = %q", c)
	}
	if c := ResolveCLI(env(map[string]string{"AGENT_CLI": "agy"}), only()); c != "agy" {
		t.Errorf("AGENT_CLI = %q", c)
	}
	if c := ResolveCLI(env(map[string]string{"AGENT_CLI": "agy", "AGENT_CMD": "x"}), only()); c != "custom" {
		t.Errorf("AGENT_CMD = %q", c)
	}
}

func TestEnv(t *testing.T) {
	t.Parallel()
	got := Env([]string{"CLAUDECODE=1", "AI_AGENT=x", "PATH=/bin", "WARDEN_HARNESS=old"}, Spec{Harness: "pi"}, Options{PromptFile: "/p", ReadOnly: true, Effort: "low"})
	want := []string{"PATH=/bin", "AGENT_PROMPT_FILE=/p", "AGENT_MODEL=", "AGENT_EFFORT=low", "AGENT_READONLY=1", "WARDEN_HARNESS=pi"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Env = %q", got)
	}
}

func TestEnvDropsTheKeysOfLinearAndTheChatBots(t *testing.T) {
	h := t.TempDir()
	t.Setenv("SMITHY_HOME", h)
	t.Setenv("SMITHY_CONFIG", filepath.Join(h, "config.json"))
	t.Chdir(t.TempDir())
	os.WriteFile(filepath.Join(h, "config.json"), []byte(`{"linear":{"key_env":"MY_LIN"},"telegram":{"key_env":"MY_TG"}}`), 0o644)
	got := Scrub([]string{"MY_LIN=s1", "LINEAR_API_KEY=s2", "PATH=/bin", "MY_TG=s3", "TELEGRAM_API_KEY=s4", "SLACK_API_KEY=s5", "SLACK_APP_API_KEY=s6", "DISCORD_API_KEY=s7"})
	if !reflect.DeepEqual(got, []string{"PATH=/bin"}) {
		t.Errorf("Scrub = %q", got)
	}
	if e := Env([]string{"MY_LIN=s1", "PATH=/bin"}, Spec{}, Options{}); strings.Contains(strings.Join(e, " "), "s1") {
		t.Errorf("Env kept the key: %q", e)
	}
}

func TestSplitArgs(t *testing.T) {
	t.Parallel()
	got := SplitArgs(`--a 'b c' "d \"e\"" f\ g  `)
	want := []string{"--a", "b c", `d "e"`, "f g"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("SplitArgs = %q", got)
	}
}

func TestRoute(t *testing.T) {
	t.Parallel()
	cases := []struct{ text, kind, speed, want string }{
		{"fix typo in README", "ship", "normal", "cheap"},
		{"regenerate the lockfile after the upgrade", "ship", "normal", "mid"},
		{"add OAuth login with tokens", "ship", "normal", "strong"},
		{"add CSV export to reports", "ship", "normal", "mid"},
		{"add CSV export", "ship", "full", "strong"},
		{"", "review", "normal", "cheap"},
		{"refactor the parser", "ship", "normal", "strong"},
		{"refactor the parser", "ship", "fast", "mid"},
		{"fix typo", "fix", "normal", "mid"},
		{"add a page\n## Files\n- a.go\n- b.go\n- c.go\n- d.go\n- e.go\n- f.go\n- g.go\n- h.go\n- i.go\n", "ship", "normal", "strong"},
		{"x\n- [ ] 1\n- [ ] 2\n- [x] 3\n- [ ] 4\n- [ ] 5\n- [ ] 6\n- [ ] 7\n", "ship", "normal", "strong"},
	}
	for _, c := range cases {
		if got, r := Route(c.text, c.kind, c.speed); got != c.want {
			t.Errorf("Route(%q, %s, %s) = %s %q, want %s", c.text, c.kind, c.speed, got, r, c.want)
		}
	}
	if _, r := Route("add CSV export", "ship", "normal"); !reflect.DeepEqual(r, []string{"ordinary feature work"}) {
		t.Errorf("reasons = %q", r)
	}
}

func TestRouteMainRejectsBadFlags(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{
		{"--text", "x", "--kind", "bogus"},
		{"--text", "x", "--speed", "turbo"},
		{"--text", "x", "--kind"},
		{"--text"},
		{},
		{"--kind", "review"},
		{"--json"},
		{"--text", "x", "--speed", "--json"},
	} {
		if got := RouteMain(args); got != 2 {
			t.Errorf("RouteMain(%q) = %d, want 2", args, got)
		}
	}
}

func TestConsultCLI(t *testing.T) {
	t.Parallel()
	have := func(b string) bool { return b == "codex" || b == "cursor-agent" }
	for h, want := range map[string]string{"claude-cli": "codex", "cursor": "cursor", "pi": "codex", "unknown": "codex"} {
		if got := ConsultCLI(h, have); got != want {
			t.Errorf("ConsultCLI(%s) = %q, want %q", h, got, want)
		}
	}
	if got := ConsultCLI("pi", func(string) bool { return false }); got != "" {
		t.Errorf("nothing installed = %q", got)
	}
}

func TestConsultPrompt(t *testing.T) {
	t.Parallel()
	p := ConsultPrompt("Q1", "A; B", "ctx-line")
	if !strings.Contains(p, "Question: Q1\nOptions (neutral order): A; B\nContext:\nctx-line\nPick one") || !strings.HasSuffix(p, "Do not use tools.\n") {
		t.Errorf("prompt = %q", p)
	}
	if strings.Contains(ConsultPrompt("q", "o", ""), "Context:") {
		t.Error("empty context printed")
	}
}

func TestSkills(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SMITHY_SKILL_DIR", "")
	t.Setenv("PI_CODING_AGENT_DIR", filepath.Join(home, "pi"))
	t.Chdir(home)
	dir := filepath.Join(home, "pi", "skills", "scout")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "SKILL.md"), nil, 0o644)
	os.MkdirAll(filepath.Join(home, ".claude", "skills"), 0o755)
	os.Symlink(dir, filepath.Join(home, ".claude", "skills", "scout"))
	real, _ := filepath.EvalSymlinks(dir)
	if p, ok := skills.FindSkill("scout"); !ok || p != filepath.Join(real, "SKILL.md") {
		t.Errorf("skills.FindSkill(scout) = %q %v", p, ok)
	}
	if _, ok := skills.FindSkill("tend"); ok {
		t.Error("tend found")
	}
	if m, d := skills.MissingInHarness("claude-cli"); len(m) != 0 || d != filepath.Join(home, ".claude", "skills") {
		t.Errorf("claude-cli has scout linked: %q %s", m, d)
	}
	if m, _ := skills.MissingInHarness("codex"); len(m) != 1 || m[0] != "scout" {
		t.Errorf("codex can't load scout: %q", m)
	}
	if d := skills.HarnessSkillDirs("claude-cli", "/r", "/h", env(nil)); len(d) != 2 || d[0] != "/h/.claude/skills" || d[1] != "/r/.claude/skills" {
		t.Errorf("claude-cli reads ~/.claude and <repo>/.claude only: %q", d)
	}
	if d := skills.HarnessSkillDirs("codex", "/r", "/h", env(nil)); d[len(d)-1] != "/r/.agents/skills" || strings.Contains(strings.Join(d, " "), ".claude") {
		t.Errorf("codex: %q", d)
	}
	if m, d := skills.MissingInHarness("unknown"); m != nil || d != "" {
		t.Errorf("unknown harness: %q %s", m, d)
	}
	c := skills.SkillCandidates("x", "/s/use-smithy/scripts", "/top", "/h", env(nil))
	if c[0] != "/s/x/SKILL.md" || c[1] != "/top/.agents/skills/x/SKILL.md" || c[len(c)-1] != "/h/.dsh/skills/x/SKILL.md" {
		t.Errorf("candidates = %q", c)
	}
}

func TestExtractBlock(t *testing.T) {
	t.Parallel()
	doc := "# Setup\n\n<!-- use-smithy:start -->\n## Agent skills\n<!-- use-smithy:end -->\nafter\n"
	if got := ExtractBlock(doc); got != "<!-- use-smithy:start -->\n## Agent skills\n<!-- use-smithy:end -->\n" {
		t.Fatalf("extract: %q", got)
	}
	if ExtractBlock("no block") != "" || ExtractBlock("<!-- use-smithy:start -->\nopen") != "" {
		t.Fatal("extract without a closed block must be empty")
	}
}

func TestBlock(t *testing.T) {
	t.Parallel()
	blk := "<!-- use-smithy:start -->\nhi\n<!-- use-smithy:end -->\n"
	once := AddBlock("# Rules\n", blk)
	if twice := AddBlock(once, blk); twice != once || strings.Count(twice, "use-smithy:start") != 1 {
		t.Errorf("add not idempotent: %q", twice)
	}
	if once != "# Rules\n\n"+blk {
		t.Errorf("add = %q", once)
	}
	if got := StripBlock(once); got != "# Rules\n" || HasBlock(got) {
		t.Errorf("strip = %q", got)
	}
	if AddBlock("", blk) != blk {
		t.Error("add to empty file")
	}
	if f := DefaultFile("codex", "/h", "/w", env(map[string]string{"CODEX_HOME": "/c"})); f != "/c/AGENTS.md" {
		t.Errorf("codex file = %s", f)
	}
	if f := DefaultFile("cursor", "/h", "/w", env(nil)); f != "/w/AGENTS.md" {
		t.Errorf("cursor file = %s", f)
	}
}

func TestAgentKind(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"spec-check": "review", "skills/smelt/agents/reviewer.md": "review", "skills/smelt/agents/security.md": "review",
		"hostile.md": "test", "adversary": "test", "implementer": "ship",
		"skills/tend/SKILL.md": "tend", "scout": "scout",
	} {
		if k, ok := AgentKind(in); !ok || k != want {
			t.Errorf("AgentKind(%q) = %q, %v; want %q", in, k, ok, want)
		}
	}
	if _, ok := AgentKind("nope"); ok {
		t.Error("unknown agent accepted")
	}
	if tier, _ := Route("", "test", "normal"); tier != "mid" {
		t.Errorf("test agent tier %s, want mid", tier)
	}
}

func TestAgentFloorLiftsAdversaryAndSecurity(t *testing.T) {
	for _, a := range []string{"adversary", "skills/smelt/agents/security.md"} {
		r, w, _ := os.Pipe()
		old := os.Stdout
		os.Stdout = w
		code := RouteMain([]string{"--agent", a, "--speed", "fast"})
		w.Close()
		os.Stdout = old
		out, _ := io.ReadAll(r)
		if code != 0 || !strings.HasPrefix(string(out), "mid ") {
			t.Errorf("route --agent %s --speed fast = %d %q, want mid", a, code, out)
		}
	}
	if AgentFloor("reviewer") != "" {
		t.Error("reviewer got a floor")
	}
}

func TestParseTimeout(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]time.Duration{"90": 90 * time.Minute, "0": 0, "0.5": 30 * time.Second, "": 90 * time.Minute, "x": 90 * time.Minute, "Inf": 90 * time.Minute} {
		if got := ParseTimeout(in); got != want {
			t.Errorf("ParseTimeout(%q) = %v, want %v", in, got, want)
		}
	}
}

func timeoutPrompt(t *testing.T) (string, string) {
	t.Helper()
	d := t.TempDir()
	p := filepath.Join(d, "prompt.md")
	os.WriteFile(p, []byte("x"), 0o644)
	t.Setenv("AGENT_CMD", "sleep 30 & echo started; wait")
	return p, filepath.Join(d, "agent.log")
}

func TestAgentTimeout(t *testing.T) {
	p, log := timeoutPrompt(t)
	start := time.Now()
	rc := AgentMain([]string{"--timeout", "0.02", "--log", log, p})
	if rc != 124 {
		t.Fatalf("timed-out run exited %d, want 124", rc)
	}
	if el := time.Since(start); el > 10*time.Second {
		t.Fatalf("timeout not enforced: ran %v", el)
	}
	b, _ := os.ReadFile(log)
	if !strings.Contains(string(b), "timed out after 0.02m") || !strings.Contains(string(b), "started") {
		t.Errorf("log = %q", b)
	}
}

func TestAgentNoTimeoutWhenZero(t *testing.T) {
	p, log := timeoutPrompt(t)
	t.Setenv("AGENT_CMD", "echo ok")
	if rc := AgentMain([]string{"--timeout", "0", "--log", log, p}); rc != 0 {
		t.Fatalf("rc = %d", rc)
	}
}

func TestAgentTimeoutBackground(t *testing.T) {
	p, log := timeoutPrompt(t)
	t.Setenv("SMITHY_TEST_AGENT_MAIN", "1")
	start := time.Now()
	if rc := AgentMain([]string{"--bg", "--timeout", "0.02", "--log", log, p}); rc != 0 {
		t.Fatalf("bg rc = %d", rc)
	}
	for time.Since(start) < 15*time.Second {
		if b, _ := os.ReadFile(log); strings.Contains(string(b), "timed out after 0.02m") {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	b, _ := os.ReadFile(log)
	t.Fatalf("background run not timed out; log = %q", b)
}

func advPrompt(t *testing.T) (string, string, string) {
	t.Helper()
	d := t.TempDir()
	p := filepath.Join(d, "prompt.md")
	os.WriteFile(p, []byte("x"), 0o644)
	return d, p, filepath.Join(d, "agent.log")
}

func TestConsultPrefersJudgeTier(t *testing.T) {
	t.Parallel()
	if !strings.Contains(consultUsage, "decide role") || strings.Contains(consultUsage, "judge") {
		t.Fatal("consult usage must name the decide role, not the retired judge tier")
	}
}

func TestRouteProseTaskIsCheapEvenWhenItMentionsMoney(t *testing.T) {
	t.Parallel()
	tier, why := Route("Write CONTRIBUTING doc\nExplain that money is integer cents.", "ship", "fast")
	if tier != "cheap" {
		t.Fatalf("tier = %s (%v)", tier, why)
	}
	if tier, _ := Route("Add payment retries", "ship", "normal"); tier != "strong" {
		t.Fatalf("risky title routed %s", tier)
	}
}

func TestAgentBackgroundReportsAnImmediateFailure(t *testing.T) {
	p, log := timeoutPrompt(t)
	t.Setenv("AGENT_CMD", "sh -c 'echo Not logged in; exit 1'")
	old := startCheck
	startCheck = 3 * time.Second
	defer func() { startCheck = old }()
	if rc := AgentMain([]string{"--bg", "--timeout", "0", "--log", log, p}); rc != 1 {
		t.Fatalf("rc = %d, want 1", rc)
	}
}

func TestRouteDocWordsAreWholeWords(t *testing.T) {
	t.Parallel()
	if tier, why := Route("Fix doctor exit code on docker hosts", "ship", "normal"); tier == "cheap" {
		t.Fatalf("doctor/docker routed cheap: %v", why)
	}
}

func TestRouteReadsNegationAndTokenMeaning(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"Add a CI workflow. No secrets needed.":           "mid",
		"Context meter shows stale context tokens":        "mid",
		"Rotate the API token used for deploys":           "strong",
		"Fix race condition in the queue worker shutdown": "strong",
	} {
		if tier, why := Route(text, "ship", "normal"); tier != want {
			t.Errorf("%q → %s %v, want %s", text, tier, why, want)
		}
	}
	_, why := Route("handle concurrent writes", "ship", "normal")
	if !strings.Contains(strings.Join(why, " "), "concurrent") {
		t.Errorf("reason cut off: %v", why)
	}
}

func TestRouteNotDoesNotNegateRisk(t *testing.T) {
	t.Parallel()
	for _, text := range []string{"Do not store the secret in logs", "Ensure the change does not break auth"} {
		if tier, why := Route(text, "ship", "normal"); tier != "strong" {
			t.Errorf("%q → %s %v", text, tier, why)
		}
	}
}

func TestRouteDomainNounsAreNotRisk(t *testing.T) {
	t.Parallel()
	text := "Scan files for secrets and print each secret masked"
	if tier, _ := Route(text, "ship", "normal"); tier != "strong" {
		t.Errorf("no domain: %s, want strong", tier)
	}
	if tier, why := RouteDomain(text, "ship", "normal", "secrets, rule"); tier != "mid" {
		t.Errorf("domain secrets: %s %v, want mid", tier, why)
	}
	if tier, _ := RouteDomain(text+" behind auth", "ship", "normal", "secret"); tier != "strong" {
		t.Errorf("other risk still counts: %s", tier)
	}
	if tier, _ := RouteDomain("Fix the auth check", "ship", "normal", "au"); tier != "strong" {
		t.Errorf("short noun au must not drop auth: %s", tier)
	}
}

func routeOut(t *testing.T, args ...string) (int, string) {
	t.Helper()
	r, w, _ := os.Pipe()
	old := os.Stdout
	os.Stdout = w
	code := RouteMain(args)
	w.Close()
	os.Stdout = old
	out, _ := io.ReadAll(r)
	return code, string(out)
}

func TestRouteBoardAndBatchFloor(t *testing.T) {
	old := issueText
	defer func() { issueText = old }()
	issueText = func(repo, n string) (string, error) {
		if repo != "acme/invoicer" || n != "7" {
			t.Errorf("read %s#%s", repo, n)
		}
		return "totals are off\nfloat money rounds wrong", nil
	}
	if c, out := routeOut(t, "--text", "fix totals", "--board", "acme/invoicer#7"); c != 0 || !strings.HasPrefix(out, "strong ") || !strings.Contains(out, "money") {
		t.Errorf("--board = %d %q, want strong for money", c, out)
	}
	issueText = func(string, string) (string, error) { return "", fmt.Errorf("no gh") }
	if c, out := routeOut(t, "--text", "fix a typo in README", "--board", "acme/invoicer#7"); c != 0 || !strings.HasPrefix(out, "cheap ") {
		t.Errorf("--board without gh = %d %q, want fallback to text", c, out)
	}
	if c, _ := routeOut(t, "--board", "not-a-key"); c != 2 {
		t.Errorf("bad --board exit %d", c)
	}
	if c, out := routeOut(t, "--agent", "reviewer", "--text", "fix a typo", "--speed", "fast", "--batch"); c != 0 || !strings.HasPrefix(out, "mid ") {
		t.Errorf("--batch reviewer = %d %q, want mid", c, out)
	}
}

func TestRouteRiskWordsAreSpecific(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"show the author name on the list":      "mid",
		"fix auth redirect":                     "strong",
		"block formula injection in CSV export": "strong",
		"handle personal data on export":        "strong",
		"add dependency injection container":    "mid",
		"rewrite the notes file in place":       "strong",
		"convert stored records to v2":          "strong",
		"fix button placement in placeholder":   "mid",
	} {
		if got, r := Route(text, "ship", "normal"); got != want {
			t.Errorf("Route(%q) = %s %q, want %s", text, got, r, want)
		}
	}
}

func TestConsultModelUsesTheCLIsOwnHarness(t *testing.T) {
	t.Parallel()
	saved := map[string]string{"claude-desktop/strong": "opus", "opencode/judge": "retired",
		"opencode/strong": "anthropic/claude-opus", "claude-cli/strong": "sonnet"}
	mf := func(h, tier string) (string, error) {
		if m, ok := saved[h+"/"+tier]; ok {
			return m, nil
		}
		return "", errors.New("unset")
	}
	cases := []struct{ h, cli, env, want string }{
		{"claude-desktop", "claude", "", "opus"},
		{"claude-desktop", "opencode", "", "anthropic/claude-opus"},
		{"claude-desktop", "codex", "", ""},
		{"claude-desktop", "codex", "x", "x"},
		{"codex", "claude", "", "sonnet"},
		{"opencode", "opencode", "", "anthropic/claude-opus"},
		{"codex", "", "", ""},
	}
	for _, c := range cases {
		if got := ConsultModel(c.h, c.cli, c.env, mf); got != c.want {
			t.Errorf("%v: got %q", c, got)
		}
	}
}

func TestConsultPromptEscalatesOnlyTheHardFloor(t *testing.T) {
	t.Parallel()
	p := ConsultPrompt("Cap amount digits?", "18, 28", "")
	for _, want := range []string{"ESCALATE: <why> only when", "production branch", "irreversibly rewrites user data",
		"credentials, secrets or logins", "moves or charges real money"} {
		if !strings.Contains(p, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(p, "product owner") {
		t.Fatalf("prompt:\n%s", p)
	}
}

func TestSmithyPathsIncludesEverySkillLauncher(t *testing.T) {
	root := t.TempDir()
	for _, s := range []string{"tend", "warden", "use-smithy"} {
		d := filepath.Join(root, s, "scripts")
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := testkit.Exe(filepath.Join(d, "smithy"), "#!/bin/sh\n"); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("SMITHY_SKILL_DIR", filepath.Join(root, "tend", "scripts"))
	got := strings.Join(SmithyPaths(), "\n")
	for _, s := range []string{"tend", "warden", "use-smithy"} {
		if !strings.Contains(got, filepath.Join(root, s, "scripts", "smithy")) {
			t.Fatalf("missing %s launcher in %q", s, got)
		}
	}
	for _, d := range AutoDenied(nil) {
		if strings.HasPrefix(d, "Write(") {
			t.Fatalf("Write deny rules are ignored by claude; use Edit: %s", d)
		}
	}
}

func TestAutoDirsIncludesSmithyHomeAndSkillsRoot(t *testing.T) {
	home := t.TempDir()
	t.Setenv("SMITHY_HOME", home)
	root := t.TempDir()
	l := filepath.Join(root, "tend", "scripts", "smithy")
	if err := os.MkdirAll(filepath.Dir(l), 0o755); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(AutoDirs([]string{l}), "\n")
	if !strings.Contains(got, home) || !strings.Contains(got, root) {
		t.Fatalf("AutoDirs = %q", got)
	}
}

func TestBuildKeepsAnOutputFormatFromAgentArgs(t *testing.T) {
	t.Parallel()
	s, _ := Build("claude", Options{}, "", []string{"--output-format", "stream-json"}, "", env(nil))
	if strings.Count(strings.Join(s.Argv, " "), "--output-format") != 1 {
		t.Errorf("argv = %q", s.Argv)
	}
}

func fakeClaude(t *testing.T) (prompt, log string) {
	t.Helper()
	d := t.TempDir()
	bin := filepath.Join(d, "claude")
	testkit.Exe(bin, "#!/bin/sh\necho 'a warning' >&2\necho '{\"type\":\"result\",\"result\":\"all done\",\"total_cost_usd\":0.25,\"usage\":{\"input_tokens\":3,\"output_tokens\":7,\"cache_read_input_tokens\":11,\"cache_creation_input_tokens\":13}}'\n")
	t.Setenv("AGENT_CLI", bin)
	t.Setenv("SMITHY_HOME", d)
	prompt = filepath.Join(d, "p.md")
	os.WriteFile(prompt, []byte("x"), 0o644)
	return prompt, filepath.Join(d, "w.log")
}

func TestAgentClaudeKeepsATextLogAndWritesUsage(t *testing.T) {
	p, log := fakeClaude(t)
	if rc := AgentMain([]string{"--timeout", "0", "--log", log, p}); rc != 0 {
		t.Fatalf("rc = %d", rc)
	}
	b, _ := os.ReadFile(log)
	if string(b) != "a warning\nall done\n" {
		t.Fatalf("log = %q", b)
	}
	u, err := os.ReadFile(log + ".usage.json")
	if err != nil || !strings.Contains(string(u), `"cost_usd":0.25`) || !strings.Contains(string(u), `"cache_write_tokens":13`) {
		t.Fatalf("sidecar = %s (%v)", u, err)
	}
}

func usageEvents(t *testing.T, home string) string {
	t.Helper()
	b, _ := os.ReadFile(filepath.Join(home, "events.jsonl"))
	return string(b)
}

func TestAgentUnnamedRunStillRecordsUsage(t *testing.T) {
	p, _ := fakeClaude(t)
	if rc := AgentMain([]string{"--timeout", "0", p}); rc != 0 {
		t.Fatalf("rc = %d", rc)
	}
	ev := usageEvents(t, os.Getenv("SMITHY_HOME"))
	if !strings.Contains(ev, `"kind":"usage"`) || strings.Contains(ev, `"batch"`) {
		t.Fatalf("events = %s", ev)
	}
}

func TestAgentUsageAttributesBatchThroughSymlinkedHome(t *testing.T) {
	p, _ := fakeClaude(t)
	real := t.TempDir()
	link := filepath.Join(t.TempDir(), "wh")
	if err := os.Symlink(real, link); err != nil {
		t.Skip(err)
	}
	t.Setenv("WARDEN_HOME", link)
	os.MkdirAll(filepath.Join(real, "b1"), 0o755)
	if rc := AgentMain([]string{"--timeout", "0", "--log", filepath.Join(real, "b1", "01-x.log"), p}); rc != 0 {
		t.Fatalf("rc = %d", rc)
	}
	if ev := usageEvents(t, os.Getenv("SMITHY_HOME")); !strings.Contains(ev, `"batch":"b1","item":"01-x"`) {
		t.Fatalf("events = %s", ev)
	}
}

func TestAgentClaudeBackgroundWritesUsage(t *testing.T) {
	p, log := fakeClaude(t)
	t.Setenv("SMITHY_TEST_AGENT_MAIN", "1")
	if rc := AgentMain([]string{"--bg", "--timeout", "0", "--log", log, p}); rc != 0 {
		t.Fatalf("bg rc = %d", rc)
	}
	for start := time.Now(); time.Since(start) < 15*time.Second; time.Sleep(100 * time.Millisecond) {
		if _, err := os.Stat(log + ".usage.json"); err == nil {
			if b, _ := os.ReadFile(log); strings.Contains(string(b), "all done") && !strings.Contains(string(b), "{") {
				return
			}
		}
	}
	b, _ := os.ReadFile(log)
	t.Fatalf("no usage from a background run; log = %q", b)
}

func TestResolveTier(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	if got := ResolveTier("claude", "claude-haiku-5-5"); got != "claude-haiku-5-5" {
		t.Fatalf("model name changed: %q", got)
	}
	if got := ResolveTier("claude", "cheap"); got != "" {
		t.Fatalf("unset tier must fall back to the default, got %q", got)
	}
}

func TestAgentWithoutEffortFlagIgnoresEffortSilently(t *testing.T) {
	d := t.TempDir()
	bin := filepath.Join(d, "opencode")
	testkit.Exe(bin, "#!/bin/sh\necho done\n")
	t.Setenv("AGENT_CLI", bin)
	t.Setenv("SMITHY_HOME", d)
	t.Setenv("AGENT_EFFORT", "medium")
	p := filepath.Join(d, "p.md")
	os.WriteFile(p, []byte("x"), 0o644)
	r, w, _ := os.Pipe()
	old := os.Stderr
	os.Stderr = w
	rc := AgentMain([]string{"--timeout", "0", "--log", filepath.Join(d, "w.log"), p})
	w.Close()
	os.Stderr = old
	errOut, _ := io.ReadAll(r)
	if rc != 0 {
		t.Fatalf("rc = %d: %s", rc, errOut)
	}
	if strings.Contains(string(errOut), "effort") {
		t.Fatalf("an agent without an effort flag must ignore the effort quietly, stderr: %s", errOut)
	}
}

func TestAgyDefaultModeDropsAuto(t *testing.T) {
	t.Parallel()
	s, err := Build("agy", Options{}, "P", nil, "", env(map[string]string{"AGENT_AGY_MODE": "default"}))
	if err != nil || !slices.Equal(s.Argv, []string{"agy", "--dangerously-skip-permissions", "-p", "P"}) {
		t.Fatalf("argv %q, err %v", s.Argv, err)
	}
}

func TestBuildFreeHandHasNoReadOnlyMode(t *testing.T) {
	t.Parallel()
	if _, err := Build("freehand", Options{ReadOnly: true}, "P", nil, "", env(nil)); err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Errorf("err = %v", err)
	}
}

func TestBuildACPQwenAndFreeHand(t *testing.T) {
	t.Parallel()
	for cli, want := range map[string][]string{"qwen": {"qwen", "--acp"}, "freehand": {"freehand", "acp"}} {
		s, err := Build(cli, Options{}, "P", nil, "", env(map[string]string{"AGENT_PROTOCOL": "acp"}))
		if err != nil || !s.ACP || !reflect.DeepEqual(s.Argv, want) {
			t.Errorf("Build(%s, acp) = %+v, %v", cli, s, err)
		}
	}
}

func TestBuildPTYRunsTheBinInATerminal(t *testing.T) {
	t.Parallel()
	s, err := Build("qwen", Options{Model: "m"}, "P", []string{"--x"}, "", env(map[string]string{"AGENT_PROTOCOL": "pty"}))
	if err != nil || !s.PTY || !reflect.DeepEqual(s.Argv, []string{"qwen", "--model", "m", "--x"}) || s.Harness != "qwen" {
		t.Errorf("Build(qwen, pty) = %+v, %v", s, err)
	}
	if _, err := Build("custom", Options{}, "P", nil, "", env(map[string]string{"AGENT_PROTOCOL": "pty", "AGENT_CMD": "mytool"})); err != nil {
		t.Errorf("custom pty: %v", err)
	}
}

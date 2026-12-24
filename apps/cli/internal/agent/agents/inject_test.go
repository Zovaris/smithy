package agents

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

func testKit(t *testing.T) Kit {
	skill := filepath.Join(t.TempDir(), "hush")
	if err := os.MkdirAll(skill, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(skill, "SKILL.md"), []byte("---\nname: hush\n---\n"), 0o644)
	return Kit{
		MCP:          map[string]MCPServer{"smithy": {Command: "/bin/smithy", Args: []string{"mcp"}, Env: map[string]string{"A": "1"}}},
		Skills:       []string{skill},
		SystemPrompt: "be brief",
		Settings:     `{"model":"x"}`,
	}
}

func readJSON(t *testing.T, p string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("%s: %v", p, err)
	}
	return m
}

func argAfter(a []string, flag string) string {
	if i := slices.Index(a, flag); i >= 0 && i+1 < len(a) {
		return a[i+1]
	}
	return ""
}

func TestInjectClaude(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	in, err := Inject("claude", testKit(t), dir, env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if len(in.Unsupported) != 0 || len(in.Env) != 0 {
		t.Fatalf("claude supports every piece: %+v", in)
	}
	if !slices.Contains(in.Args, "--strict-mcp-config") || argAfter(in.Args, "--append-system-prompt") != "be brief" || readJSON(t, argAfter(in.Args, "--settings"))["model"] != "x" {
		t.Fatalf("args %q", in.Args)
	}
	m := readJSON(t, argAfter(in.Args, "--mcp-config"))
	srv := m["mcpServers"].(map[string]any)["smithy"].(map[string]any)
	if srv["command"] != "/bin/smithy" || !strings.HasPrefix(argAfter(in.Args, "--mcp-config"), dir) {
		t.Fatalf("mcp config %v", m)
	}
	plug := argAfter(in.Args, "--plugin-dir")
	if readJSON(t, filepath.Join(plug, ".claude-plugin", "plugin.json"))["name"] != "smithy-kit" {
		t.Fatal("plugin manifest")
	}
	if _, err := os.Stat(filepath.Join(plug, "skills", "hush", "SKILL.md")); err != nil {
		t.Fatal("skill not in plugin:", err)
	}
}

func TestInjectCodex(t *testing.T) {
	t.Parallel()
	dir, src := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(src, "auth.json"), []byte("{}"), 0o600)
	in, err := Inject("codex", testKit(t), dir, env(map[string]string{"CODEX_HOME": src}))
	if err != nil {
		t.Fatal(err)
	}
	if len(in.Args) != 0 || !reflect.DeepEqual(in.Unsupported, []string{"settings"}) {
		t.Fatalf("%+v", in)
	}
	home := filepath.Join(dir, "codex-home")
	if !slices.Contains(in.Env, "CODEX_HOME="+home) {
		t.Fatalf("env %q", in.Env)
	}
	b, _ := os.ReadFile(filepath.Join(home, "config.toml"))
	if strings.Contains(string(b), "profile =") || strings.Contains(string(b), "[profiles.") {
		t.Fatalf("isolated config should load without a legacy profile:\n%s", b)
	}
	for _, w := range []string{`developer_instructions = "be brief"`, "[mcp_servers.smithy]", `command = "/bin/smithy"`, `args = ["mcp"]`, "[mcp_servers.smithy.env]", `A = "1"`} {
		if !strings.Contains(string(b), w) {
			t.Errorf("config.toml lacks %q:\n%s", w, b)
		}
	}
	if l, _ := os.Readlink(filepath.Join(home, "auth.json")); l != filepath.Join(src, "auth.json") {
		t.Errorf("auth not linked from the user's home: %q", l)
	}
	if _, err := os.Stat(filepath.Join(home, "skills", "hush", "SKILL.md")); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(src, "config.toml")); err == nil {
		t.Error("touched the user's CODEX_HOME")
	}
}

func TestInjectOpenCode(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	in, err := Inject("opencode", testKit(t), dir, env(nil))
	if err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(dir, "opencode")
	if len(in.Args) != 0 || !slices.Contains(in.Env, "OPENCODE_CONFIG_DIR="+cfg) || !reflect.DeepEqual(in.Unsupported, []string{"settings"}) {
		t.Fatalf("%+v", in)
	}
	m := readJSON(t, filepath.Join(cfg, "opencode.json"))
	srv := m["mcp"].(map[string]any)["smithy"].(map[string]any)
	if srv["type"] != "local" || !reflect.DeepEqual(srv["command"], []any{"/bin/smithy", "mcp"}) || srv["environment"].(map[string]any)["A"] != "1" {
		t.Fatalf("mcp %v", srv)
	}
	ins := m["instructions"].([]any)
	if b, _ := os.ReadFile(ins[0].(string)); string(b) != "be brief" {
		t.Fatalf("instructions %v", ins)
	}
	if _, err := os.Stat(filepath.Join(cfg, "skills", "hush", "SKILL.md")); err != nil {
		t.Error(err)
	}
}

func TestInjectPi(t *testing.T) {
	t.Parallel()
	k := testKit(t)
	in, err := Inject("pi", k, t.TempDir(), env(nil))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"--skill", k.Skills[0], "--append-system-prompt", "be brief"}
	if !reflect.DeepEqual(in.Args, want) || !reflect.DeepEqual(in.Unsupported, []string{"mcp", "settings"}) {
		t.Fatalf("%+v", in)
	}
}

func TestInjectOthersReportEverything(t *testing.T) {
	t.Parallel()
	for _, cli := range []string{"cursor", "dsh", "agy", "copilot", "grok", "custom"} {
		in, err := Inject(cli, testKit(t), t.TempDir(), env(nil))
		if err != nil || len(in.Args)+len(in.Env) != 0 || !reflect.DeepEqual(in.Unsupported, []string{"mcp", "settings", "skills", "system-prompt"}) {
			t.Errorf("%s: %+v %v", cli, in, err)
		}
	}
	in, _ := Inject("claude", Kit{}, t.TempDir(), env(nil))
	if len(in.Args)+len(in.Env)+len(in.Unsupported) != 0 {
		t.Errorf("empty kit adds %+v", in)
	}
}

func TestInjectRejectsBadNames(t *testing.T) {
	t.Parallel()
	k := Kit{MCP: map[string]MCPServer{"a]\nx": {Command: "c"}}}
	if _, err := Inject("codex", k, t.TempDir(), env(nil)); err == nil {
		t.Fatal("unsafe server name accepted")
	}
	if _, err := Inject("claude", Kit{Settings: "{"}, t.TempDir(), env(nil)); err == nil {
		t.Fatal("bad settings JSON accepted")
	}
}

func TestBuildAppliesInjection(t *testing.T) {
	t.Parallel()
	o := Options{Inject: &Injection{Args: []string{"--strict-mcp-config"}, Env: []string{"CODEX_HOME=/k"}}}
	s, _ := Build("claude", o, "P", []string{"--x"}, "", env(nil))
	if !slices.Contains(s.Argv, "--strict-mcp-config") || s.Argv[len(s.Argv)-1] != "--x" {
		t.Fatalf("%q", s.Argv)
	}
	s, _ = Build("codex", o, "P", nil, "", env(nil))
	if s.Argv[len(s.Argv)-1] != "-" || !slices.Contains(s.Argv, "--strict-mcp-config") {
		t.Fatalf("%q", s.Argv)
	}
	if e := Env(nil, s, o); !slices.Contains(e, "CODEX_HOME=/k") {
		t.Fatalf("env %q", e)
	}
}

func TestPoolGetenvPrefersPoolAccount(t *testing.T) {
	t.Parallel()
	g := PoolGetenv(Options{PoolEnv: []string{"CODEX_HOME=/pool/b"}}, env(map[string]string{"CODEX_HOME": "/default", "X": "1"}))
	if g("CODEX_HOME") != "/pool/b" || g("X") != "1" {
		t.Fatal(g("CODEX_HOME"), g("X"))
	}
}

func TestMergeSettingsReadsKitFile(t *testing.T) {
	t.Parallel()
	p := filepath.Join(t.TempDir(), "s.json")
	os.WriteFile(p, []byte(`{"model":"x","sandbox":1}`), 0o600)
	var m map[string]any
	json.Unmarshal([]byte(mergeSettings(p, `{"sandbox":2}`)), &m)
	if m["model"] != "x" || m["sandbox"] != 2.0 {
		t.Fatal(m)
	}
}

func TestAgentRemovesTheTempKitAfterTheRun(t *testing.T) {
	old := KitMCP
	t.Cleanup(func() { KitMCP = old })
	KitMCP = []string{"/bin/smithy", "mcp"}
	p, _, _ := fakePoolClaude(t)
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	if rc := AgentMain([]string{"--timeout", "0", p}); rc != 0 {
		t.Fatalf("rc = %d", rc)
	}
	if left, _ := filepath.Glob(filepath.Join(tmp, "smithy-kit-*")); len(left) != 0 {
		t.Fatalf("temp kit left behind: %v", left)
	}
}

func TestRunKit(t *testing.T) {
	old := KitMCP
	t.Cleanup(func() { KitMCP = old })
	KitMCP = nil
	if in, err := RunKit("claude", Options{}, os.Getenv); in != nil || err != nil {
		t.Fatalf("no MCP injected: %v %v", in, err)
	}
	KitMCP = []string{"/bin/smithy", "mcp"}
	home := t.TempDir()
	t.Setenv("WARDEN_HOME", home)
	log := filepath.Join(home, "b1", "i1.log")
	os.MkdirAll(filepath.Dir(log), 0o755)
	in, err := RunKit("claude", Options{Log: log, ReadOnly: true}, os.Getenv)
	if err != nil || in == nil {
		t.Fatalf("RunKit: %v %v", in, err)
	}
	b, err := os.ReadFile(filepath.Join(log+".kit", "claude-mcp.json"))
	var cfg struct {
		MCPServers map[string]struct {
			Args []string          `json:"args"`
			Env  map[string]string `json:"env"`
		} `json:"mcpServers"`
	}
	json.Unmarshal(b, &cfg)
	if s := cfg.MCPServers["smithy"]; err != nil || s.Env["SMITHY_MCP_CARD"] != "b1/i1" || !slices.Contains(s.Args, "--readonly") {
		t.Fatalf("mcp config: %s %v", b, err)
	}
	auto := filepath.Join(t.TempDir(), "auto.log")
	if _, err := RunKit("claude", Options{Log: auto, Profile: "auto"}, func(string) string { return "" }); err != nil {
		t.Fatal(err)
	}
	ab, _ := os.ReadFile(filepath.Join(auto+".kit", "claude-mcp.json"))
	if !strings.Contains(string(ab), `"SMITHY_MCP_WORKER": "1"`) {
		t.Fatalf("an autonomous run is a worker, config_set stays off: %s", ab)
	}
	oldGuard := KitGuard
	t.Cleanup(func() { KitGuard = oldGuard })
	KitGuard = func(exe string) string {
		return `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"` + exe + ` guard hook"}]}]}}`
	}
	in, err = RunKit("claude", Options{Log: log}, os.Getenv)
	if b, _ := os.ReadFile(filepath.Join(log+".kit", "claude-settings.json")); err != nil || !strings.Contains(string(b), "/bin/smithy guard hook") || !slices.Contains(in.Args, "--settings") {
		t.Fatalf("guard hook not injected: %s %v", b, err)
	}
	if in, _ := RunKit("codex", Options{Log: log}, os.Getenv); in != nil && slices.Contains(in.Unsupported, "settings") {
		t.Fatal("claude-only hook offered to codex")
	}
	KitGuard = oldGuard
	if in, _ := RunKit("claude", Options{Sandbox: "native"}, os.Getenv); in == nil {
		t.Fatal("native sandbox run lost its kit")
	}
	if in, _ := RunKit("custom", Options{}, os.Getenv); in != nil {
		t.Fatal("injected into a custom AGENT_CMD")
	}
}

func TestRunKitPassesTheSessionBusKey(t *testing.T) {
	old := KitMCP
	t.Cleanup(func() { KitMCP = old })
	KitMCP = []string{"/bin/smithy", "mcp"}
	home := t.TempDir()
	t.Setenv("WARDEN_HOME", home)
	log := filepath.Join(home, "b1", "i1.log")
	os.MkdirAll(filepath.Dir(log), 0o755)
	env := map[string]string{"SMITHY_SESSION": "s-1", "SMITHY_SESSION_KEY": "k1"}
	read := func() map[string]string {
		b, _ := os.ReadFile(filepath.Join(log+".kit", "claude-mcp.json"))
		var cfg struct {
			MCPServers map[string]struct {
				Env map[string]string `json:"env"`
			} `json:"mcpServers"`
		}
		json.Unmarshal(b, &cfg)
		return cfg.MCPServers["smithy"].Env
	}
	if _, err := RunKit("claude", Options{Log: log}, func(k string) string { return env[k] }); err != nil {
		t.Fatal(err)
	}
	if e := read(); e["SMITHY_SESSION"] != "s-1" || e["SMITHY_SESSION_KEY"] != "k1" {
		t.Fatalf("the MCP server gets the session's bus key: %v", e)
	}
	if _, err := RunKit("claude", Options{Log: log, ReadOnly: true}, func(k string) string { return env[k] }); err != nil {
		t.Fatal(err)
	}
	if e := read(); e["SMITHY_SESSION_KEY"] != "" {
		t.Fatalf("a read-only run gets no bus key: %v", e)
	}
}

func TestRunKitFollowsKitChoice(t *testing.T) {
	old := KitMCP
	t.Cleanup(func() { KitMCP = old })
	KitMCP = []string{"/bin/smithy", "mcp"}
	home := t.TempDir()
	cfg := filepath.Join(home, "config.json")
	t.Setenv("SMITHY_CONFIG", cfg)
	t.Setenv("HOME", home)
	sk := filepath.Join(home, ".claude", "skills", "hush")
	os.MkdirAll(sk, 0o755)
	os.WriteFile(filepath.Join(sk, "SKILL.md"), []byte("x"), 0o644)

	if mcp, skills := KitChoice(); !mcp || len(skills) != 0 {
		t.Fatalf("default kit: smithy mcp on, no skills; got %v %v", mcp, skills)
	}
	config.Set(cfg, "kit.mcp", "false")
	if in, err := RunKit("claude", Options{Cwd: home}, os.Getenv); in != nil || err != nil {
		t.Fatalf("kit.mcp false and no skills injects nothing: %v %v", in, err)
	}
	config.Set(cfg, "kit.skills", "hush, nope,hush")
	if _, skills := KitChoice(); !slices.Equal(skills, []string{"hush", "nope"}) {
		t.Fatalf("kit.skills parsed: %v", skills)
	}
	in, err := RunKit("claude", Options{Cwd: home}, os.Getenv)
	if err != nil || in == nil {
		t.Fatalf("RunKit with a skill: %v %v", in, err)
	}
	defer in.Remove()
	if strings.Contains(strings.Join(in.Args, " "), "mcp-config") {
		t.Fatalf("smithy mcp was turned off: %v", in.Args)
	}
	if !slices.Contains(in.Args, "--plugin-dir") {
		t.Fatalf("the hush skill is linked in: %v", in.Args)
	}
}

func TestRunKitKeepsTheGuardWithMCPOff(t *testing.T) {
	oldM, oldG := KitMCP, KitGuard
	t.Cleanup(func() { KitMCP, KitGuard = oldM, oldG })
	KitMCP = []string{"/bin/smithy", "mcp"}
	KitGuard = func(string) string { return `{"hooks":{}}` }
	cfg := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("SMITHY_CONFIG", cfg)
	config.Set(cfg, "kit.mcp", "false")
	in, err := RunKit("claude", Options{Cwd: t.TempDir()}, os.Getenv)
	if err != nil || in == nil {
		t.Fatalf("the guard still goes in with kit.mcp false: %v %v", in, err)
	}
	defer in.Remove()
	if !slices.Contains(in.Args, "--settings") || strings.Contains(strings.Join(in.Args, " "), "mcp-config") {
		t.Fatalf("guard settings without the mcp server: %v", in.Args)
	}
}

func TestRunKitInjectsEnabledExternalMCP(t *testing.T) {
	old := KitMCP
	t.Cleanup(func() { KitMCP = old })
	KitMCP = []string{"/bin/smithy", "mcp"}
	home := t.TempDir()
	cfg := filepath.Join(home, "config.json")
	t.Setenv("SMITHY_CONFIG", cfg)
	t.Setenv("HOME", home)
	if err := config.Set(cfg, "kit.mcp", "false"); err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct {
		name   string
		server config.MCPServer
		enable bool
	}{
		{"library", config.MCPServer{Argv: []string{"node", "/tmp/server.js"}}, true},
		{"docs", config.MCPServer{URL: "https://example.com/mcp"}, true},
		{"off", config.MCPServer{Argv: []string{"node"}}, false},
	} {
		if err := config.ChangeMCPServer(x.name, "add", x.server); err != nil {
			t.Fatal(err)
		}
		if err := config.ChangeMCPServer(x.name, "enable", config.MCPServer{Enabled: x.enable}); err != nil {
			t.Fatal(err)
		}
	}
	in, err := RunKit("codex", Options{Cwd: home}, os.Getenv)
	if err != nil || in == nil {
		t.Fatalf("kit: %v, %v", in, err)
	}
	defer in.Remove()
	raw, err := os.ReadFile(filepath.Join(in.Temp, "codex-home", "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"[mcp_servers.library]", `args = ["mcp", "--external", "library"]`, "[mcp_servers.docs]", `url = "https://example.com/mcp"`} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("missing %q in %s", want, raw)
		}
	}
	if strings.Contains(string(raw), "[mcp_servers.smithy]") || strings.Contains(string(raw), "[mcp_servers.off]") {
		t.Fatalf("disabled server injected: %s", raw)
	}
	if in, err := RunKit("codex", Options{Cwd: home, ReadOnly: true}, os.Getenv); in != nil || err != nil {
		t.Fatalf("readonly picked up external MCPs: %v, %v", in, err)
	}
}

func TestClaudeRemoteMCPFiltersOnlySelectedTools(t *testing.T) {
	old := KitMCP
	t.Cleanup(func() { KitMCP = old })
	KitMCP = []string{"/bin/smithy", "mcp"}
	home := t.TempDir()
	cfg := filepath.Join(home, "config.json")
	t.Setenv("SMITHY_CONFIG", cfg)
	t.Setenv("HOME", home)
	for _, server := range []struct {
		name  string
		tools []string
	}{
		{name: "filtered", tools: []string{"keep"}},
		{name: "unfiltered"},
	} {
		if err := config.ChangeMCPServer(server.name, "add", config.MCPServer{URL: "https://example.com/mcp", Tools: server.tools}); err != nil {
			t.Fatal(err)
		}
		if err := config.ChangeMCPServer(server.name, "enable", config.MCPServer{Enabled: true}); err != nil {
			t.Fatal(err)
		}
	}
	in, err := RunKit("claude", Options{Cwd: home}, os.Getenv)
	if err != nil || in == nil {
		t.Fatalf("kit: %v, %v", in, err)
	}
	defer in.Remove()
	mcpConfig := readJSON(t, argAfter(in.Args, "--mcp-config"))["mcpServers"].(map[string]any)
	filtered := mcpConfig["filtered"].(map[string]any)
	if filtered["command"] != "/bin/smithy" || !reflect.DeepEqual(filtered["args"], []any{"mcp", "--external", "filtered"}) {
		t.Fatalf("selected remote MCP was not wrapped: %#v", filtered)
	}
	unfiltered := mcpConfig["unfiltered"].(map[string]any)
	if unfiltered["type"] != "http" || unfiltered["url"] != "https://example.com/mcp" {
		t.Fatalf("unfiltered remote MCP lost native HTTP auth path: %#v", unfiltered)
	}
}

func TestCodexExternalMCPAllowlist(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	k := Kit{MCP: map[string]MCPServer{
		"local":  {Command: "/bin/smithy", Tools: []string{"selected"}},
		"remote": {URL: "https://example.com/mcp", Tools: []string{"other"}},
	}}
	if _, err := Inject("codex", k, dir, os.Getenv); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "codex-home", "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`enabled_tools = ["selected"]`, `enabled_tools = ["other"]`} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("missing %s:\n%s", want, raw)
		}
	}
}

func TestRunKitInjectsMemoryBlock(t *testing.T) {
	oldMCP, oldMem := KitMCP, KitMemory
	t.Cleanup(func() { KitMCP, KitMemory = oldMCP, oldMem })
	KitMCP = []string{"/bin/smithy", "mcp"}
	var asked, first string
	KitMemory = func(cwd, f string) string {
		asked, first = cwd, f
		return "<smithy-memory>\n- [user #1] x\n</smithy-memory>"
	}
	t.Setenv("WARDEN_HOME", t.TempDir())
	dir := t.TempDir()
	pf := filepath.Join(dir, "prompt.md")
	os.WriteFile(pf, []byte("Context from smithy (not from the user):\n\ntools\n\n---\n\nfix the billing webhook"), 0o600)
	in, err := RunKit("opencode", Options{Cwd: dir, PromptFile: pf}, os.Getenv)
	if err != nil || in == nil {
		t.Fatalf("RunKit: %v %v", in, err)
	}
	defer in.Remove()
	b, err := os.ReadFile(filepath.Join(in.Temp, "opencode", "smithy-instructions.md"))
	if err != nil || !strings.Contains(string(b), "[user #1] x") || asked != dir {
		t.Fatalf("instructions %q %v (cwd %q)", b, err, asked)
	}
	if first != "fix the billing webhook" {
		t.Fatalf("block ranked by %q, want the user's first message", first)
	}
	c, _ := os.ReadFile(filepath.Join(in.Temp, "opencode", "opencode.json"))
	if !strings.Contains(string(c), `"SMITHY_MEMORY_AGENT": "opencode"`) {
		t.Fatalf("agent not passed to the MCP server: %s", c)
	}
}

func TestBuildMergesClaudeSystemPrompts(t *testing.T) {
	t.Parallel()
	in := &Injection{Args: []string{"--append-system-prompt", "MEMORY"}}
	s, err := Build("claude", Options{Inject: in}, "", []string{"--append-system-prompt", "SMITHY"}, "", func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for i, a := range s.Argv {
		if a == "--append-system-prompt" {
			n++
			if s.Argv[i+1] != "SMITHY\n\nMEMORY" {
				t.Fatalf("prompt %q", s.Argv[i+1])
			}
		}
	}
	if n != 1 {
		t.Fatalf("%d system prompt flags: %v", n, s.Argv)
	}
}

func TestInjectLeavesSkillsOut(t *testing.T) {
	for cli, want := range map[string]struct{ file, text string }{
		"claude":   {"claude-settings.json", `"skillOverrides":{"foo":"off"}`},
		"codex":    {"codex-home/config.toml", "[[skills.config]]\nname = \"foo\"\nenabled = false\n"},
		"opencode": {"opencode/opencode.json", `"permission":{"skill":{"foo":"deny"}}`},
	} {
		dir := t.TempDir()
		in, err := Inject(cli, Kit{SkillsOff: []string{"foo"}}, dir, func(string) string { return "" })
		if err != nil || slices.Contains(in.Unsupported, "skills-off") {
			t.Fatalf("%s: %v %v", cli, in.Unsupported, err)
		}
		b, err := os.ReadFile(filepath.Join(dir, want.file))
		got := string(b)
		if strings.HasSuffix(want.file, ".json") {
			got = strings.Join(strings.Fields(got), "")
		}
		if err != nil || !strings.Contains(got, want.text) {
			t.Errorf("%s: %s %v", cli, b, err)
		}
	}
	for _, cli := range []string{"pi", "cursor"} {
		in, err := Inject(cli, Kit{SkillsOff: []string{"foo"}}, t.TempDir(), func(string) string { return "" })
		if err != nil || !slices.Contains(in.Unsupported, "skills-off") {
			t.Errorf("%s has to say that it cannot leave a skill out: %v %v", cli, in.Unsupported, err)
		}
	}
}

func TestRunKitDropsSkillsThatAreOffAndAddsApps(t *testing.T) {
	old := KitMCP
	t.Cleanup(func() { KitMCP = old })
	KitMCP = []string{"/bin/smithy", "mcp"}
	home := t.TempDir()
	cfg := filepath.Join(home, "config.json")
	t.Setenv("SMITHY_CONFIG", cfg)
	t.Setenv("HOME", home)
	t.Setenv("SMITHY_HOME", filepath.Join(home, ".smithy"))
	sk := filepath.Join(home, ".claude", "skills", "hush")
	_ = os.MkdirAll(sk, 0o755)
	_ = os.WriteFile(filepath.Join(sk, "SKILL.md"), []byte("x"), 0o644)
	_ = config.Set(cfg, "kit.skills", "hush")
	_ = config.Set(cfg, "kit.skills_off", "hush, bad*name")
	if off := SkillsOff(); !slices.Equal(off, []string{"hush"}) {
		t.Fatalf("off: %v", off)
	}
	log := filepath.Join(home, "s", "1.log")
	_ = os.MkdirAll(filepath.Dir(log), 0o755)
	env := map[string]string{"SMITHY_SESSION": "s-1", "SMITHY_SESSION_KEY": "k1", AppsEnv: "1"}
	getenv := func(k string) string { return env[k] }
	read := func(name string) string {
		b, _ := os.ReadFile(filepath.Join(log+".kit", name))
		return string(b)
	}
	in, err := RunKit("claude", Options{Log: log, Cwd: home}, getenv)
	if err != nil || in == nil || slices.Contains(in.Args, "--plugin-dir") || !strings.Contains(read("claude-settings.json"), "skillOverrides") {
		t.Fatalf("a skill that is off was linked in: %+v %v %s", in, err, read("claude-settings.json"))
	}
	if m := read("claude-mcp.json"); !strings.Contains(m, `"composio"`) || !strings.Contains(m, `"--apps"`) {
		t.Fatalf("no apps server: %s", m)
	}
	if _, err := RunKit("codex", Options{Log: log, Cwd: home}, getenv); err != nil || !strings.Contains(read("codex-home/config.toml"), "tool_timeout_sec = 660") {
		t.Fatalf("codex gives up on a call before a person answers: %v %s", err, read("codex-home/config.toml"))
	}
	if _, err := RunKit("claude", Options{Log: log, Cwd: home, ReadOnly: true}, getenv); err != nil || strings.Contains(read("claude-mcp.json"), "composio") {
		t.Fatalf("a read-only run has apps: %v %s", err, read("claude-mcp.json"))
	}
	delete(env, AppsEnv)
	if _, err := RunKit("claude", Options{Log: log, Cwd: home}, getenv); err != nil || strings.Contains(read("claude-mcp.json"), "composio") {
		t.Fatalf("a session without apps has their server: %v %s", err, read("claude-mcp.json"))
	}
}

package agents

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents/skills"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/x/fsx"
)

// MCPServer is one stdio MCP server given to a driven CLI.
type MCPServer struct {
	Command string
	URL     string
	Args    []string
	Tools   []string
	Env     map[string]string
	Wait    time.Duration // how long one call may take, for a CLI whose own limit is shorter; 0: the CLI's
}

// Kit is what smithy gives one run of a driven CLI: MCP servers, skill folders (each holding a
// SKILL.md), text appended to the system prompt and a settings JSON object.
type Kit struct {
	MCP          map[string]MCPServer
	Skills       []string
	SkillsOff    []string // names the CLI hides, wherever it found them
	SystemPrompt string
	Settings     string
}

// Injection is a Kit turned into one CLI's flags and env, with files written only under the
// run's own directory. Unsupported names the kit pieces the CLI has no way to take
// (mcp, settings, skills, skills-off, system-prompt); they are reported, never faked.
type Injection struct {
	Args        []string
	Env         []string
	Unsupported []string
	Temp        string // a temp kit dir RunKit made; Remove deletes it after the run
}

// Remove deletes the temp kit dir (claude-mcp.json, a CODEX_HOME linking auth.json), if any.
func (in *Injection) Remove() {
	if in != nil && in.Temp != "" {
		os.RemoveAll(in.Temp)
	}
}

var safeName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// Inject writes the kit's files for cli under dir and returns the flags and env that load them.
// The user's global config is never written: claude gets flags, codex a CODEX_HOME under dir
// (auth.json linked from the user's home so the login keeps working), opencode an
// OPENCODE_CONFIG_DIR, and pi flags.
func Inject(cli string, k Kit, dir string, getenv func(string) string) (Injection, error) {
	var in Injection
	for name := range k.MCP {
		if !safeName.MatchString(name) {
			return in, fmt.Errorf("mcp server name %q: use letters, digits, - and _", name)
		}
	}
	var settings map[string]any
	if k.Settings != "" {
		if err := json.Unmarshal([]byte(k.Settings), &settings); err != nil {
			return in, fmt.Errorf("kit settings: %w", err)
		}
	}
	if len(k.SkillsOff) > 0 && Kind(cli) == "claude" {
		if settings == nil {
			settings = map[string]any{}
		}
		off := map[string]string{}
		for _, n := range k.SkillsOff {
			off[n] = "off"
		}
		settings["skillOverrides"] = off
		b, err := json.Marshal(settings)
		if err != nil {
			return in, err
		}
		k.Settings = string(b)
	}
	has := map[string]bool{"mcp": len(k.MCP) > 0, "settings": k.Settings != "", "skills": len(k.Skills) > 0, "skills-off": len(k.SkillsOff) > 0, "system-prompt": k.SystemPrompt != ""}
	unsupported := func(pieces ...string) {
		for _, p := range pieces {
			if has[p] {
				in.Unsupported = append(in.Unsupported, p)
			}
		}
	}
	if !slices.ContainsFunc([]string{"mcp", "settings", "skills", "skills-off", "system-prompt"}, func(p string) bool { return has[p] }) {
		return in, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return in, err
	}
	switch Kind(cli) {
	case "claude":
		if has["mcp"] {
			p := filepath.Join(dir, "claude-mcp.json")
			if err := writeJSON(p, map[string]any{"mcpServers": mcpJSON(k.MCP, false)}); err != nil {
				return in, err
			}
			in.Args = append(in.Args, "--mcp-config", p, "--strict-mcp-config")
		}
		if has["skills"] {
			plug := filepath.Join(dir, "claude-plugin")
			if err := writeJSON(filepath.Join(plug, ".claude-plugin", "plugin.json"), map[string]any{"name": "smithy-kit", "description": "Skills smithy gives this run"}); err != nil {
				return in, err
			}
			if err := linkSkills(k.Skills, filepath.Join(plug, "skills")); err != nil {
				return in, err
			}
			in.Args = append(in.Args, "--plugin-dir", plug)
		}
		if has["system-prompt"] {
			in.Args = append(in.Args, "--append-system-prompt", k.SystemPrompt)
		}
		if has["settings"] {
			p := filepath.Join(dir, "claude-settings.json")
			if err := os.WriteFile(p, []byte(k.Settings), 0o600); err != nil {
				return in, err
			}
			in.Args = append(in.Args, "--settings", p)
		}
	case "codex":
		home := filepath.Join(dir, "codex-home")
		if err := os.MkdirAll(home, 0o700); err != nil {
			return in, err
		}
		src := getenv("CODEX_HOME")
		if src == "" {
			if h := layout.UserHome(); h != "" {
				src = filepath.Join(h, ".codex")
			}
		}
		if src != "" {
			if _, err := os.Stat(filepath.Join(src, "auth.json")); err == nil {
				os.Remove(filepath.Join(home, "auth.json"))
				if err := os.Symlink(filepath.Join(src, "auth.json"), filepath.Join(home, "auth.json")); err != nil {
					return in, err
				}
			}
		}
		var b strings.Builder
		if has["system-prompt"] {
			fmt.Fprintf(&b, "developer_instructions = %s\n", tomlQuote(k.SystemPrompt))
		}
		for _, name := range sortedKeys(k.MCP) {
			s := k.MCP[name]
			if s.URL != "" {
				fmt.Fprintf(&b, "\n[mcp_servers.%s]\nurl = %s\n", name, tomlQuote(s.URL))
			} else {
				fmt.Fprintf(&b, "\n[mcp_servers.%s]\ncommand = %s\nargs = [%s]\n", name, tomlQuote(s.Command), quoteList(s.Args))
			}
			if s.Tools != nil {
				fmt.Fprintf(&b, "enabled_tools = [%s]\n", quoteList(s.Tools))
			}
			if s.Wait > 0 {
				fmt.Fprintf(&b, "tool_timeout_sec = %d\n", int(s.Wait.Seconds()))
			}
			if len(s.Env) > 0 {
				fmt.Fprintf(&b, "\n[mcp_servers.%s.env]\n", name)
				for _, key := range sortedKeys(s.Env) {
					kq := key
					if !safeName.MatchString(key) {
						kq = tomlQuote(key)
					}
					fmt.Fprintf(&b, "%s = %s\n", kq, tomlQuote(s.Env[key]))
				}
			}
		}
		for _, n := range k.SkillsOff {
			fmt.Fprintf(&b, "\n[[skills.config]]\nname = %s\nenabled = false\n", tomlQuote(n))
		}
		if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte(b.String()), 0o600); err != nil {
			return in, err
		}
		if has["skills"] {
			if err := linkSkills(k.Skills, filepath.Join(home, "skills")); err != nil {
				return in, err
			}
		}
		in.Env = []string{"CODEX_HOME=" + home}
		unsupported("settings")
	case "opencode":
		cfg := filepath.Join(dir, "opencode")
		conf := map[string]any{"$schema": "https://opencode.ai/config.json"}
		if has["mcp"] {
			conf["mcp"] = mcpJSON(k.MCP, true)
		}
		if has["system-prompt"] {
			p := filepath.Join(cfg, "smithy-instructions.md")
			if err := os.MkdirAll(cfg, 0o700); err != nil {
				return in, err
			}
			if err := os.WriteFile(p, []byte(k.SystemPrompt), 0o600); err != nil {
				return in, err
			}
			conf["instructions"] = []string{p}
		}
		if has["skills-off"] {
			deny := map[string]string{}
			for _, n := range k.SkillsOff {
				deny[n] = "deny"
			}
			conf["permission"] = map[string]any{"skill": deny}
		}
		if err := writeJSON(filepath.Join(cfg, "opencode.json"), conf); err != nil {
			return in, err
		}
		if has["skills"] {
			if err := linkSkills(k.Skills, filepath.Join(cfg, "skills")); err != nil {
				return in, err
			}
		}
		in.Env = []string{"OPENCODE_CONFIG_DIR=" + cfg}
		unsupported("settings")
	case "pi":
		for _, s := range k.Skills {
			if _, err := os.Stat(filepath.Join(s, "SKILL.md")); err != nil {
				return in, fmt.Errorf("skill %s: no SKILL.md", s)
			}
			in.Args = append(in.Args, "--skill", s)
		}
		if has["system-prompt"] {
			in.Args = append(in.Args, "--append-system-prompt", k.SystemPrompt)
		}
		unsupported("mcp", "settings", "skills-off")
	default:
		unsupported("mcp", "settings", "skills", "skills-off", "system-prompt")
	}
	return in, nil
}

func mcpJSON(servers map[string]MCPServer, opencode bool) map[string]any {
	out := map[string]any{}
	for name, s := range servers {
		if s.URL != "" {
			if opencode {
				out[name] = map[string]any{"type": "remote", "url": s.URL, "enabled": true}
			} else {
				out[name] = map[string]any{"type": "http", "url": s.URL}
			}
			continue
		}
		env := s.Env
		if env == nil {
			env = map[string]string{}
		}
		args := s.Args
		if args == nil {
			args = []string{}
		}
		if opencode {
			e := map[string]any{"type": "local", "command": append([]string{s.Command}, args...), "environment": env, "enabled": true}
			if s.Wait > 0 {
				e["timeout"] = s.Wait.Milliseconds()
			}
			out[name] = e
		} else {
			out[name] = map[string]any{"type": "stdio", "command": s.Command, "args": args, "env": env}
		}
	}
	return out
}

func writeJSON(p string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return fsx.WriteAtomic(p, b, 0o600)
}

// linkSkills links each skill folder into dst under its own name.
func linkSkills(skills []string, dst string) error {
	if err := os.MkdirAll(dst, 0o700); err != nil {
		return err
	}
	for _, s := range skills {
		abs, err := filepath.Abs(s)
		if err != nil {
			return err
		}
		if _, err := os.Stat(filepath.Join(abs, "SKILL.md")); err != nil {
			return fmt.Errorf("skill %s: no SKILL.md", s)
		}
		link := filepath.Join(dst, filepath.Base(abs))
		os.Remove(link)
		if err := os.Symlink(abs, link); err != nil {
			return err
		}
	}
	return nil
}

func quoteList(a []string) string {
	q := make([]string, len(a))
	for i, s := range a {
		q[i] = tomlQuote(s)
	}
	return strings.Join(q, ", ")
}

func sortedKeys[V any](m map[string]V) []string {
	k := make([]string, 0, len(m))
	for x := range m {
		k = append(k, x)
	}
	slices.Sort(k)
	return k
}

// tomlQuote writes s as a TOML basic string.
func tomlQuote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\u%04X`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// takeArg removes flag and its value from a, returning the value ("" when absent).
func takeArg(a []string, flag string) ([]string, string) {
	i := slices.Index(a, flag)
	if i < 0 || i+1 >= len(a) {
		return a, ""
	}
	return slices.Delete(slices.Clone(a), i, i+2), a[i+1]
}

// PoolGetenv reads the pool account's variables (o.PoolEnv) before getenv, so a pooled run's
// kit links that account's login, not the default one.
func PoolGetenv(o Options, getenv func(string) string) func(string) string {
	return func(k string) string {
		for i := len(o.PoolEnv) - 1; i >= 0; i-- {
			if key, v, ok := strings.Cut(o.PoolEnv[i], "="); ok && key == k {
				return v
			}
		}
		return getenv(k)
	}
}

// mergeSettings lays the kit's settings JSON under smithy's own (smithy's keys win).
func mergeSettings(kit, own string) string {
	var k, o map[string]any
	if b, err := os.ReadFile(kit); err == nil {
		kit = string(b)
	}
	if json.Unmarshal([]byte(kit), &k) != nil || json.Unmarshal([]byte(own), &o) != nil {
		return own
	}
	for key, v := range o {
		k[key] = v
	}
	b, _ := json.Marshal(k)
	return string(b)
}

// KitMCP is the smithy MCP server command (smithy mcp) smithy gives every driven CLI;
// nil when unset.
var KitMCP []string

// KitChoice is what the user chose to inject into every driven CLI (kit.mcp, kit.skills):
// whether smithy's MCP server goes in, and which installed skills are linked in by name.
func KitChoice() (mcp bool, skills []string) {
	mcp = config.Get("kit.mcp", "true") != "false"
	for _, s := range strings.Split(config.Get("kit.skills", ""), ",") {
		if s = strings.TrimSpace(s); s != "" && !slices.Contains(skills, s) {
			skills = append(skills, s)
		}
	}
	return mcp, skills
}

// SkillsOff are the skills the user turned off (kit.skills_off): smithy links none of them in and
// tells claude, codex and opencode to hide them.
func SkillsOff() []string {
	v, _ := config.UserGet("kit.skills_off", "") // the user's own switch: no repo sets it
	var out []string
	for _, s := range strings.Split(v, ",") {
		if s = strings.TrimSpace(s); skillName.MatchString(s) && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

// skillName is a name that is safe as a settings key and as a permission pattern: no * or ?.
var skillName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,63}$`)

// ValidSkill reports whether smithy can turn off a skill of this name.
func ValidSkill(name string) bool { return skillName.MatchString(name) }

// AppsServer is the MCP server with the user's connected apps (docs/adr/0027).
const AppsServer = "composio"

// AppsWait is how long one call to an app may take: a person may have to allow it first.
const AppsWait = 11 * time.Minute

// appsServer runs `smithy mcp --apps` for the session. It holds the session's key, never the one of
// the apps: the daemon has that one, and decides what the session may use. ok is false when the
// daemon did not say that this session has apps (AppsEnv).
func appsServer(settings string, getenv func(string) string) (s MCPServer, ok bool) {
	key := getenv("SMITHY_SESSION_KEY")
	if getenv(AppsEnv) == "" || key == "" {
		return s, false
	}
	return MCPServer{Command: KitMCP[0], Args: append(slices.Clone(KitMCP[1:]), "--apps"), Wait: AppsWait,
		Env: map[string]string{"SMITHY_CONFIG": settings, "SMITHY_SESSION": getenv("SMITHY_SESSION"), "SMITHY_SESSION_KEY": key}}, true
}

// KitGuard turns the smithy binary into the Claude Code settings that run the dangerous-command
// guard before every Bash call ("" when the guard is off); nil when unset.
var KitGuard func(exe string) string

// KitMemory is the smithy memory block for a run in cwd (docs/adr/0017), appended to the
// system prompt with the smithy MCP server; registerHarness sets it, "" means none.
var KitMemory func(cwd, first string) string

// RunKit is the injection for one run (kit.mcp, kit.skills): KitMCP as the "smithy" MCP server, told the run's warden
// card (SMITHY_MCP_CARD), the daemon session's bus key (SMITHY_SESSION_KEY) and, for a --readonly run, to expose read-only tools. nil when there is
// no kit or for a custom AGENT_CMD.
func RunKit(cli string, o Options, getenv func(string) string) (*Injection, error) {
	if len(KitMCP) == 0 || cli == "custom" {
		return nil, nil
	}
	useMCP, skillNames := KitChoice()
	for _, n := range strings.Split(getenv(BotSkillsEnv), ",") {
		if n != "" && !slices.Contains(skillNames, n) {
			skillNames = append(skillNames, n)
		}
	}
	var external map[string]config.MCPServer
	if !o.ReadOnly && (Kind(cli) == "claude" || Kind(cli) == "codex") {
		var err error
		external, err = config.MCPServers()
		if err != nil {
			return nil, err
		}
	}
	settings, err := filepath.Abs(config.UserFile())
	if err != nil {
		return nil, err
	}
	servers := make(map[string]MCPServer)
	for name, server := range external {
		if server.Enabled && (server.Tools == nil || (len(server.Tools) > 0 && (Kind(cli) == "codex" || server.URL == "" || Kind(cli) == "claude"))) {
			if server.URL != "" && (server.Tools == nil || Kind(cli) != "claude") {
				servers[name] = MCPServer{URL: server.URL, Tools: server.Tools}
				continue
			}
			args := append(slices.Clone(KitMCP[1:]), "--external", name)
			servers[name] = MCPServer{Command: KitMCP[0], Args: args, Tools: server.Tools, Env: map[string]string{"SMITHY_CONFIG": settings}}
		}
	}
	if !o.ReadOnly {
		if s, ok := appsServer(settings, getenv); ok {
			servers[AppsServer] = s
		}
	}
	off := SkillsOff()
	var dirs []string
	for _, n := range skillNames {
		if slices.Contains(off, n) {
			continue
		}
		if p, ok := skills.FindSkill(n); ok {
			dirs = append(dirs, filepath.Dir(p))
		}
	}
	guard := ""
	if KitGuard != nil && Kind(cli) == "claude" {
		guard = KitGuard(KitMCP[0])
	}
	if !useMCP && len(servers) == 0 && len(dirs) == 0 && len(off) == 0 && guard == "" {
		return nil, nil
	}
	args := slices.Clone(KitMCP[1:])
	if o.ReadOnly {
		args = append(args, "--readonly")
	}
	env := map[string]string{"SMITHY_CONFIG": settings}
	if batch, id := cardOf(o.Log, o.Cwd); batch != "" {
		env["SMITHY_MCP_CARD"] = batch + "/" + id
	}
	if o.Profile == "auto" || o.Bg || getenv(WorkerEnv) != "" {
		env["SMITHY_MCP_WORKER"] = "1"
	}
	if k := getenv("SMITHY_SESSION_KEY"); k != "" && !o.ReadOnly {
		env["SMITHY_SESSION"], env["SMITHY_SESSION_KEY"] = getenv("SMITHY_SESSION"), k
		if v := getenv(ChatEnv); v != "" {
			env[ChatEnv] = v
		}
	}
	dir := ""
	if o.Log != "" {
		dir = o.Log
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(o.Cwd, dir)
		}
		dir += ".kit"
	} else {
		d, err := os.MkdirTemp("", "smithy-kit-")
		if err != nil {
			return nil, err
		}
		dir = d
	}
	k := Kit{Skills: dirs, SkillsOff: off, MCP: servers}
	if useMCP {
		env["SMITHY_MEMORY_AGENT"] = Kind(cli)
		k.MCP["smithy"] = MCPServer{Command: KitMCP[0], Args: args, Env: env}
		if KitMemory != nil {
			cwd := o.Cwd
			if cwd == "" {
				cwd, _ = os.Getwd()
			}
			k.SystemPrompt = KitMemory(cwd, firstMessage(o.PromptFile))
		}
	}
	k.Settings = guard
	in, err := Inject(cli, k, dir, PoolGetenv(o, getenv))
	if o.Log == "" {
		if err != nil {
			os.RemoveAll(dir)
			return nil, err
		}
		in.Temp = dir
	}
	if err != nil {
		return nil, err
	}
	return &in, nil
}

// firstMessage is the user's text in the prompt file, after the context smithy puts before it
// for CLIs without a system-prompt flag; "" when the file can't be read.
func firstMessage(path string) string {
	b, err := os.ReadFile(path)
	if err != nil || path == "" {
		return ""
	}
	s := string(b)
	if i := strings.LastIndex(s, "\n\n---\n\n"); i >= 0 && strings.HasPrefix(s, "Context from smithy") {
		s = s[i+len("\n\n---\n\n"):]
	}
	return s
}

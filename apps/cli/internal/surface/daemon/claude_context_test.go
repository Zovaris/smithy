package daemon

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
)

func TestClaudeStreamKeepsInit(t *testing.T) {
	t.Parallel()
	c := newClaudeStream()
	ok := c.line([]byte(`{"type":"system","subtype":"init","tools":["Bash","Read","mcp__smithy__send"],"skills":["smelt"],"plugins":[{"path":"/p"}],"memory_paths":{"auto":"/m/"}}`), &streamEmit{})
	if !ok || c.init == nil || len(c.init.Tools) != 3 || c.init.Skills[0] != "smelt" || c.init.Plugins[0].Path != "/p" || c.init.Memory.Auto != "/m/" {
		t.Fatalf("init %+v", c.init)
	}
}

func part(p []usage.ContextItem, name string) int64 {
	for _, i := range p {
		if i.Name == name {
			return i.Tokens
		}
	}
	return -1
}

func TestClaudePartsCountsToolsSkillsAndMemory(t *testing.T) {
	t.Parallel()
	home, repo := t.TempDir(), t.TempDir()
	dir := filepath.Join(repo, "sub")
	write := func(p, s string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(repo, "CLAUDE.md"), "@AGENTS.md\n")
	write(filepath.Join(repo, "AGENTS.md"), string(make([]byte, 400)))
	write(filepath.Join(home, ".claude", "CLAUDE.md"), string(make([]byte, 40)))
	write(filepath.Join(home, ".claude", "skills", "smelt", "SKILL.md"), "---\nname: smelt\ndescription: "+string(make([]byte, 200))+"\n---\nbody that is not loaded")
	write(filepath.Join(home, "mem", "MEMORY.md"), string(make([]byte, 80)))
	in := &claudeInit{Tools: []string{"Bash", "Read", "mcp__smithy__send"}, Skills: []string{"smelt", "missing"}}
	in.Memory.Auto = filepath.Join(home, "mem")
	p := claudeParts(in, dir, home, 1000, 400)
	if got := part(p, usage.PartTools); got != 2*claudeToolTokens {
		t.Fatalf("tools %d", got)
	}
	if got := part(p, usage.PartMCP); got != mcpToolTokens {
		t.Fatalf("mcp %d", got)
	}
	if got := part(p, usage.PartSkills); got < 50 || got > 60+skillFallback {
		t.Fatalf("skills %d", got)
	}
	if got := part(p, usage.PartMemory); got != estimateTokens(11+400+40+80) {
		t.Fatalf("memory %d", got)
	}
	if part(p, usage.PartSystem) != claudeBasePrompt+1000 || part(p, usage.PartMessages) != 400 {
		t.Fatalf("parts %+v", p)
	}
}

func TestContextTakesTheModelClaudeReports(t *testing.T) {
	t.Parallel()
	c := newClaudeStream()
	c.line([]byte(`{"type":"system","subtype":"init","model":"claude-opus-5-6"}`), &streamEmit{})
	r := &cliRunner{init: c.init, dir: t.TempDir()}
	usual, named := ContextReport{}, ContextReport{Model: "opus"}
	r.describeContext(&usual)
	r.describeContext(&named)
	if usual.Model != "claude-opus-5-6" || named.Model != "opus" {
		t.Fatalf("usual %q, named %q", usual.Model, named.Model)
	}
	if !reportFor(&usual, Session{Agent: "claude"}) || reportFor(&usual, Session{Agent: "claude", Model: "opus"}) {
		t.Error("a report of the usual model is for the session with no model, and only for that one")
	}
}

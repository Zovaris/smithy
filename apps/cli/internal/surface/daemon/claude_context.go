package daemon

import (
	"bufio"
	"cmp"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
)

// Claude Code sends its own tool schemas and base prompt, which smithy never sees; these are
// rough per-item sizes, and Balance scales every estimate to the turn's measured prompt.
const (
	claudeBasePrompt = 3000
	claudeToolTokens = 600
	mcpToolTokens    = 350
	skillFallback    = 40
	// claudeReserve is the room Claude Code keeps free before it compacts on its own.
	claudeReserve = 33000
	memoryMax     = 1 << 20
)

// claudeInit is what a claude stream's system/init event says the session loaded.
type claudeInit struct {
	Model   string   `json:"model"`
	Tools   []string `json:"tools"`
	Skills  []string `json:"skills"`
	Plugins []struct {
		Path string `json:"path"`
	} `json:"plugins"`
	Memory struct {
		Auto string `json:"auto"`
	} `json:"memory_paths"`
}

// claudeParts estimates each prompt category of a claude session started in dir: tools and MCP
// tools by count, skills by their SKILL.md name and description, memory by the bytes of every
// CLAUDE.md (and its @imports) Claude Code reads plus the auto memory index.
func claudeParts(in *claudeInit, dir, home string, system, history int64) []usage.ContextItem {
	var tools, mcp int64
	for _, t := range in.Tools {
		if strings.HasPrefix(t, "mcp__") {
			mcp += mcpToolTokens
		} else {
			tools += claudeToolTokens
		}
	}
	var roots []string
	roots = append(roots, filepath.Join(home, ".claude", "skills"), filepath.Join(dir, ".claude", "skills"))
	for _, p := range in.Plugins {
		if p.Path != "" {
			roots = append(roots, filepath.Join(p.Path, "skills"))
		}
	}
	skills := int64(0)
	for _, s := range in.Skills {
		skills += skillTokens(roots, s)
	}
	return []usage.ContextItem{
		{Name: usage.PartSystem, Tokens: claudeBasePrompt + system},
		{Name: usage.PartTools, Tokens: tools},
		{Name: usage.PartMCP, Tokens: mcp},
		{Name: usage.PartSkills, Tokens: skills},
		{Name: usage.PartMemory, Tokens: estimateTokens(memoryBytes(in, dir, home))},
		{Name: usage.PartMessages, Tokens: history},
	}
}

// skillTokens is one skill's listing: its frontmatter, else a typical description's size.
func skillTokens(roots []string, name string) int64 {
	if _, after, ok := strings.Cut(name, ":"); ok {
		name = after
	}
	for _, r := range roots {
		f, err := os.Open(filepath.Join(r, name, "SKILL.md"))
		if err != nil {
			continue
		}
		n, sc := 0, bufio.NewScanner(io.LimitReader(f, 16<<10))
		for i := 0; sc.Scan(); i++ {
			if l := sc.Text(); i > 0 && l == "---" {
				break
			} else if strings.HasPrefix(l, "name:") || strings.HasPrefix(l, "description:") {
				n += len(l)
			}
		}
		f.Close()
		return estimateTokens(n)
	}
	return skillFallback
}

func memoryBytes(in *claudeInit, dir, home string) int {
	seen := map[string]bool{}
	var read func(p string, depth int) int
	read = func(p string, depth int) int {
		if seen[p] || depth > 4 {
			return 0
		}
		seen[p] = true
		b, err := os.ReadFile(p)
		if err != nil || len(b) > memoryMax {
			return 0
		}
		n := len(b)
		for _, l := range strings.Split(string(b), "\n") {
			if ref, ok := strings.CutPrefix(strings.TrimSpace(l), "@"); ok && ref != "" && !strings.ContainsAny(ref, " \t") {
				if strings.HasPrefix(ref, "~/") {
					ref = filepath.Join(home, ref[2:])
				} else if !filepath.IsAbs(ref) {
					ref = filepath.Join(filepath.Dir(p), ref)
				}
				n += read(ref, depth+1)
			}
		}
		return n
	}
	n := read(filepath.Join(home, ".claude", "CLAUDE.md"), 0)
	for d := filepath.Clean(dir); ; d = filepath.Dir(d) {
		for _, f := range []string{"CLAUDE.md", "CLAUDE.local.md", filepath.Join(".claude", "CLAUDE.md")} {
			n += read(filepath.Join(d, f), 0)
		}
		if d == filepath.Dir(d) || d == home {
			break
		}
	}
	if in.Memory.Auto != "" {
		n += read(filepath.Join(in.Memory.Auto, "MEMORY.md"), 4)
	}
	return n
}

// describeContext fills the report's categories from the last turn's init event.
func (r *cliRunner) describeContext(report *ContextReport) {
	if r.init == nil {
		return
	}
	report.Model = cmp.Or(report.Model, r.init.Model)
	home, _ := os.UserHomeDir()
	report.Parts = claudeParts(r.init, r.dir, home, report.System, report.History)
	report.Reserved = claudeReserve
}

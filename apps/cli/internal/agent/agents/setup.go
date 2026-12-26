package agents

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents/skills"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/harness"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/roster"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx"
)

const setupUsage = `use-smithy setup: what is installed, model settings, and the agent instructions block.
  smithy setup status [--all]         what is installed, what is missing or not chosen yet, and how to
                                      set it; --all also lists where each skill is and every setting
  smithy setup block status [file]    is the block in <file> (default: this harness's user file)?
  smithy setup block add [file]       add or refresh the block (between use-smithy:start/end markers)
  smithy setup block remove [file]    remove it
  smithy setup path [status|add]      is smithy on PATH; add ~/.local/bin to the shell's startup file
Default file per harness: claude-* → ~/.claude/CLAUDE.md, codex → $CODEX_HOME/AGENTS.md,
opencode → $XDG_CONFIG_HOME/opencode/AGENTS.md, agy → ~/.gemini/GEMINI.md,
copilot → $COPILOT_HOME/copilot-instructions.md, grok → $GROK_HOME/AGENTS.md, pi → $PI_CODING_AGENT_DIR/AGENTS.md, dsh → $DSH_HOME/AGENTS.md, else ./AGENTS.md (Cursor has
no global file; it reads the project's AGENTS.md).`

const (
	blockStart = "<!-- use-smithy:start -->"
	blockEnd   = "<!-- use-smithy:end -->"
)

// DefaultFile is the agent instructions file for harness h.
func DefaultFile(h, home, cwd string, getenv func(string) string) string {
	switch {
	case strings.HasPrefix(h, "claude-"):
		return filepath.Join(home, ".claude", "CLAUDE.md")
	case h == "codex":
		return filepath.Join(envOr(getenv, "CODEX_HOME", filepath.Join(home, ".codex")), "AGENTS.md")
	case h == "opencode":
		return filepath.Join(envOr(getenv, "XDG_CONFIG_HOME", filepath.Join(home, ".config")), "opencode", "AGENTS.md")
	case h == "agy":
		return filepath.Join(home, ".gemini", "GEMINI.md")
	case h == "copilot":
		return filepath.Join(envOr(getenv, "COPILOT_HOME", filepath.Join(home, ".copilot")), "copilot-instructions.md")
	case h == "grok":
		return filepath.Join(envOr(getenv, "GROK_HOME", filepath.Join(home, ".grok")), "AGENTS.md")
	case h == "pi":
		return filepath.Join(envOr(getenv, "PI_CODING_AGENT_DIR", filepath.Join(home, ".pi", "agent")), "AGENTS.md")
	case h == "dsh":
		return filepath.Join(envOr(getenv, "DSH_HOME", filepath.Join(home, ".dsh")), "AGENTS.md")
	}
	return filepath.Join(cwd, "AGENTS.md")
}

// HasBlock reports whether text holds the use-smithy block.
func HasBlock(text string) bool { return strings.Contains(text, blockStart) }

// ExtractBlock returns the first use-smithy block in text, markers included, ending in a newline;
// empty when text has none.
func ExtractBlock(text string) string {
	i := strings.Index(text, blockStart)
	if i < 0 {
		return ""
	}
	j := strings.Index(text[i:], blockEnd)
	if j < 0 {
		return ""
	}
	return text[i:i+j+len(blockEnd)] + "\n"
}

// StripBlock removes every use-smithy block, markers included, and the blank lines it leaves at
// the end; each kept line ends in a newline.
func StripBlock(text string) string {
	var b strings.Builder
	skip := false
	sc := bufio.NewScanner(strings.NewReader(text))
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if strings.Contains(line, blockStart) {
			skip = true
		}
		if !skip {
			b.WriteString(line + "\n")
		}
		if strings.Contains(line, blockEnd) {
			skip = false
		}
	}
	out := strings.TrimRight(b.String(), "\n")
	if out == "" {
		return ""
	}
	return out + "\n"
}

// AddBlock returns text with the block replaced by (or appended as) block.
func AddBlock(text, block string) string {
	rest := StripBlock(text)
	if rest != "" {
		rest += "\n"
	}
	return rest + block
}

func blockFile() (string, error) {
	if d := ghx.SkillDir(); d != "" {
		if f := filepath.Join(d, "..", "references", "SETUP.md"); isFile(f) {
			return f, nil
		}
	}
	if p, ok := skills.FindSkill("use-smithy"); ok {
		if f := filepath.Join(filepath.Dir(p), "references", "SETUP.md"); isFile(f) {
			return f, nil
		}
	}
	return "", errors.New("smithy setup: use-smithy/references/SETUP.md not found")
}

func defaultFile() string {
	h, _ := harness.Detect()
	home := layout.UserHome()
	cwd, _ := os.Getwd()
	return DefaultFile(h, home, cwd, os.Getenv)
}

func fileHasBlock(f string) bool {
	b, err := os.ReadFile(f)
	return err == nil && HasBlock(string(b))
}

func block(args []string) int {
	f := ""
	if len(args) > 1 {
		f = args[1]
	}
	if f == "" {
		f = defaultFile()
	}
	sub := ""
	if len(args) > 0 {
		sub = args[0]
	}
	switch sub {
	case "status":
		if !fileHasBlock(f) {
			fmt.Println("missing in", f)
			return 1
		}
		fmt.Println("present in", f)
	case "add":
		bf, err := blockFile()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		blk, err := os.ReadFile(bf)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		blk = []byte(ExtractBlock(string(blk)))
		if len(blk) == 0 {
			fmt.Fprintln(os.Stderr, "smithy setup: no use-smithy block in", bf)
			return 1
		}
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		cur, _ := os.ReadFile(f)
		if err := os.WriteFile(f, []byte(AddBlock(string(cur), string(blk))), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		fmt.Println("added to", f)
	case "remove":
		cur, err := os.ReadFile(f)
		if err != nil || !HasBlock(string(cur)) {
			fmt.Println("not in", f)
			return 0
		}
		if err := os.WriteFile(f, []byte(StripBlock(string(cur))), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		fmt.Println("removed from", f)
	default:
		fmt.Fprintln(os.Stderr, "usage: smithy setup block status|add|remove [file]")
		return 2
	}
	return 0
}

// asked are the settings with no default that setup asks for; any other unset one is a feature left off.
var asked = []string{"tasks.commit", "tasks.ignore", "warden.merge"}

// statusShort prints the installed skills and what is missing or not chosen yet.
func statusShort() {
	var have, miss []string
	for _, s := range skills.Known {
		if _, ok := skills.FindSkill(s); ok {
			have = append(have, s)
		} else {
			miss = append(miss, s)
		}
	}
	if len(have) > 0 {
		fmt.Println("installed:", strings.Join(have, ", "))
	}
	if len(miss) > 0 {
		fmt.Println("missing:", strings.Join(miss, ", "), "(smithy skills install)")
	}
	unset := 0
	for _, k := range asked {
		v, _, err := config.Effective(k)
		switch {
		case errors.Is(err, config.ErrUnset):
			if k == "tasks.ignore" && config.Get("tasks.commit", "") != "false" {
				continue // it only counts with tasks.commit false
			}
			unset++
			i := slices.IndexFunc(config.Known, func(s config.Setting) bool { return s.Key == k })
			fmt.Printf("unset: %s: %s\n", k, config.Known[i].Meaning)
		case err != nil:
			fmt.Println("settings:", err)
			return
		default:
			fmt.Printf("set: %s = %s\n", k, v)
		}
	}
	if unset > 0 {
		fmt.Println("  set one with smithy config set [--repo] <key> <value>")
	}
}

// statusAll prints where each installed skill is and every setting.
func statusAll() {
	fmt.Println("installed:")
	for _, s := range skills.Known {
		if p, ok := skills.FindSkill(s); ok {
			fmt.Printf("  %-9s %s\n", s, p)
		}
	}
	fmt.Println("settings (repo, then user, then default):")
	if exe, err := os.Executable(); err == nil {
		out, _ := exec.Command(exe, "config", "list").Output()
		for _, l := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
			if l != "" {
				fmt.Println("  " + l)
			}
		}
	}
}

func status(all bool) int {
	h, _ := harness.Detect()
	fmt.Println("harness:", h)
	if all {
		statusAll()
	} else {
		statusShort()
	}
	if r, err := roster.Current(); err == nil && !r.Present {
		fmt.Println("roster: none; ask the user which models to use, then smithy roster model add (or the user runs smithy onboard)")
	}
	pathCmd(nil)
	f := defaultFile()
	if fileHasBlock(f) {
		fmt.Println("block: present in", f)
	} else {
		fmt.Printf("block: missing in %s (smithy setup block add)\n", f)
	}
	if !all {
		fmt.Println("every setting: smithy setup status --all")
	}
	return 0
}

// SetupMain runs `smithy setup` and returns the exit code.
func SetupMain(args []string) int {
	if len(args) > 0 {
		switch args[0] {
		case "status":
			if len(args) == 1 || len(args) == 2 && args[1] == "--all" {
				return status(len(args) == 2)
			}
			fmt.Fprintln(os.Stderr, "usage: smithy setup status [--all]")
			return 2
		case "block":
			return block(args[1:])
		case "path":
			return pathCmd(args[1:])
		}
	}
	fmt.Println(setupUsage)
	return 2
}

func envOr(getenv func(string) string, key, def string) string {
	if v := getenv(key); v != "" {
		return v
	}
	return def
}

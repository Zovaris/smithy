package agents

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents/catalog"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/harness"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/roles"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/roster"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
)

const consultUsage = `One cheap, tool-less call to the user's strongest model to settle a decision without the user.
  smithy consult "<question>" "<options, verbatim and in neutral order>" [--context <file>]
Prints the answer (≤5 lines). It may start with NEED-INFO: <what> (send the question back with
that) or ESCALATE: <why> (only the hard floor: the user decides). Callers log what they decided and why.
Model: $CONSULT_MODEL, else the roster's decide role (each fallback in turn on a usage limit,
quota or auth error), else the roster's first strong model; without a roster the roles.decisions
chain, else the strong tier, else the CLI default.
CLI: $CONSULT_CMD (prompt on stdin) if set; else the CLI of the harness you're in (smithy harness),
else the first installed one. Claude runs with no tools, MCP, settings or session (~1k tokens);
the others run read-only through smithy agent. Nothing here assumes a vendor.`

// ConsultPrompt is the prompt consult sends for a question, its options and optional context.
func ConsultPrompt(q, o, ctx string) string {
	var b strings.Builder
	b.WriteString("You are a senior engineer settling one decision so the work can continue. Answer briefly.\n")
	b.WriteString("Question: " + q + "\n")
	b.WriteString("Options (neutral order): " + o + "\n")
	if ctx != "" {
		b.WriteString("Context:\n" + ctx + "\n")
	}
	b.WriteString("Pick one option and give the reason in at most 5 lines. If none fits or you need more\n")
	b.WriteString("information, answer NEED-INFO: <what>. Answer ESCALATE: <why> only when the choice itself\n")
	b.WriteString("merges or deploys to the production branch, deletes or irreversibly rewrites user data,\n")
	b.WriteString("handles real credentials, secrets or logins (actual values or accounts, not code that implements\n")
	b.WriteString("auth), or moves or charges real money; code that only computes money,\n")
	b.WriteString("security or data is yours to pick (the safest option when unsure).\n")
	b.WriteString("Do not use tools.\n")
	return b.String()
}

// ConsultCLI picks the CLI for a harness: its own CLI when installed, else the first installed one.
func ConsultCLI(h string, have func(string) bool) string {
	cli := ""
	switch {
	case strings.HasPrefix(h, "claude-"):
		cli = "claude"
	case h != "claude" && slices.Contains(CLIs, h):
		cli = h
	}
	if cli != "" && !have(Bin(cli)) {
		cli = ""
	}
	if cli == "" {
		for _, c := range catalog.Names(func(a catalog.Agent) bool { return a.Consult }) {
			if have(c) {
				return c
			}
		}
	}
	return cli
}

// ConsultModel picks the strong model saved for the harness that owns cli: a CLI
// other than the current harness's never gets the current harness's model names.
func ConsultModel(h, cli, env string, modelFor func(h, t string) (string, error)) string {
	if env != "" {
		return env
	}
	if cli == "" {
		return ""
	}
	owner := cli
	if cli == "claude" {
		owner = "claude-cli"
		if strings.HasPrefix(h, "claude-") {
			owner = h
		}
	}
	if m, err := modelFor(owner, "strong"); err == nil {
		return m
	}
	return ""
}

func shell(command, stdinPath, dir string) int {
	in, err := os.Open(stdinPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer in.Close()
	cmd := exec.Command("bash", "-c", command)
	cmd.Dir, cmd.Env, cmd.Stdin, cmd.Stdout, cmd.Stderr = dir, Scrub(os.Environ()), in, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return exitCode(err)
	}
	return 0
}

// ConsultMain runs `smithy consult` and returns the exit code.
func ConsultMain(args []string) int {
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, consultUsage)
		return 2
	}
	ctx := ""
	if len(args) > 3 && args[2] == "--context" && isFile(args[3]) {
		if f, err := os.Open(args[3]); err == nil {
			b, _ := io.ReadAll(io.LimitReader(f, 6000))
			f.Close()
			ctx = strings.TrimRight(string(b), "\n")
		}
	}
	tmp, err := os.MkdirTemp("", "consult.")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(tmp)
	pf := filepath.Join(tmp, "prompt.md")
	if err := os.WriteFile(pf, []byte(ConsultPrompt(args[0], args[1], ctx)), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if c := os.Getenv("CONSULT_CMD"); c != "" {
		return shell(c, pf, "")
	}
	if os.Getenv("CONSULT_MODEL") == "" {
		o := Options{Cwd: tmp, Effort: DefaultEffort(), ReadOnly: true, PromptFile: pf}
		if r, _, err := roster.Current(); err == nil && r.Present {
			e, why, err := roster.ResolveDecide(r, harnessInstalled)
			if err == nil && slices.Contains(e.Roles, roster.Decide) {
				return RunRoster(o, roster.Decide, "cheap", "decisions")
			}
			if err == nil {
				fmt.Fprintln(os.Stderr, "smithy consult: roster:", strings.Join(why, "; "))
				_ = events.Append(events.Event{Kind: "roster_resolve", Model: e.ID, Detail: strings.Join(why, "; ")})
				return runEntry(o, roles.Entry{Agent: e.Harness, Model: e.CLIModel()}, nil)
			}
			fmt.Fprintln(os.Stderr, "smithy consult: roster:", strings.Join(why, "; "), "; using the session model")
			_ = events.Append(events.Event{Kind: "roster_resolve", Model: "session", Detail: strings.Join(why, "; ")})
		}
		if v, ok := configSource(roles.Key("decisions")); ok && strings.TrimSpace(v) != "" {
			return RunRole(Options{Cwd: tmp, Effort: DefaultEffort(), ReadOnly: true, PromptFile: pf, Role: "decisions"})
		}
	}
	h, _ := harness.Detect()
	cli := ConsultCLI(h, installed)
	model := ConsultModel(h, cli, os.Getenv("CONSULT_MODEL"), config.ModelFor)
	if cli == "claude" {
		a := []string{"-p"}
		if model != "" {
			a = append(a, "--model", model)
		}
		a = append(a, "--effort", DefaultEffort(), "--tools", "", "--strict-mcp-config", "--disable-slash-commands", "--setting-sources", "", "--no-session-persistence")
		in, err := os.Open(pf)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		defer in.Close()
		cmd := exec.Command("claude", a...)
		cmd.Dir, cmd.Env, cmd.Stdin, cmd.Stdout, cmd.Stderr = tmp, Scrub(os.Environ()), in, os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return exitCode(err)
		}
		return 0
	}
	os.Setenv("AGENT_CLI", cli)
	return Run(Options{Cwd: tmp, Model: model, Effort: DefaultEffort(), ReadOnly: true, PromptFile: pf})
}

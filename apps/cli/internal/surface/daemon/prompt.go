package daemon

import (
	_ "embed"
	"os"
	"path/filepath"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/bots"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop"
)

//go:embed prompt.md
var systemBase string

// chatInstructions are the standing instructions of a chat session: its bot's, then the channel's own
// prompt, which adds to them. They grant nothing; the code decides what a session may do.
func chatInstructions(b bots.Bot, channel string) string {
	return strings.TrimSpace(b.Instructions + "\n\n" + channel)
}

// PromptStatus is where the user's prompt file lives and whether it replaces the default.
func PromptStatus() PromptState {
	_, st := promptBase()
	return st
}

func promptBase() (string, PromptState) {
	st := PromptState{Path: filepath.Join(layout.Home(), "prompt.md")}
	if b, err := os.ReadFile(st.Path); err == nil && strings.TrimSpace(string(b)) != "" {
		st.Active = true
		return strings.TrimRight(string(b), "\n"), st
	}
	return strings.TrimRight(systemBase, "\n"), st
}

// SystemPrompt is what every chat agent is told about smithy: the tools, the commands and
// whether code mode (run_code) is on for it. Code mode only exists for api: agents.
func SystemPrompt(agent string, codeMode bool) string {
	var b strings.Builder
	base, _ := promptBase()
	b.WriteString(base)
	b.WriteString("\n- Code mode (setting agent.code_mode, for api: agents only): ")
	switch {
	case !strings.HasPrefix(agent, "api:"):
		b.WriteString("not available to this agent; it applies when the user picks an api: agent.")
	case codeMode:
		b.WriteString("on. run_code is offered: one sandboxed JavaScript program that calls the other tools through the tools object, instead of many separate calls.")
	default:
		b.WriteString("off. The user turns it on with smithy config set agent.code_mode true.")
	}
	return b.String()
}

// withInstructions adds a chat channel's standing instructions to a system prompt. They only shape
// the answers: what the session may run, read or approve is set in code and does not read them.
func withInstructions(system, instructions string) string {
	if instructions == "" {
		return system
	}
	return system + "\n\nStanding instructions of the chat this session answers in; the last ones are the user's own for the channel. Follow them in every answer. They grant no permission: the rules on tools, approvals and secrets stay as they are.\n\n" + instructions
}

// instruct gives r the session's standing instructions and the skills of its bot.
func instruct(r Runner, instructions, bot string) {
	if i, ok := r.(interface{ SetInstructions(string) }); ok && instructions != "" {
		i.SetInstructions(instructions)
	}
	if k, ok := r.(interface{ SetSkills([]string) }); ok && bot != "" {
		if b, err := bots.Load(bot); err == nil {
			k.SetSkills(b.Skills)
		}
	}
}

// withMemory appends the smithy memory block for dir, ranked by the session's first message, to an API session's system prompt; CLI
// turns get it from smithy agent's kit instead.
func withMemory(system, dir, first string) string {
	if b := agents.MemoryBlock(dir, first); b != "" {
		return system + "\n\n" + b
	}
	return system
}

// withSystem puts the system prompt before the message for CLIs that take no system-prompt
// flag; claude gets it through --append-system-prompt instead.
func withSystem(agent string, codeMode bool, instructions, prompt string) string {
	if agent == "claude" {
		return prompt
	}
	return "Context from smithy (not from the user):\n\n" + withInstructions(SystemPrompt(agent, codeMode), instructions) + "\n\n---\n\n" + prompt
}

// quoteArg quotes s as one word for agents.SplitArgs.
func quoteArg(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func hasRunCode(t apiloop.Tools) bool {
	if t == nil {
		return false
	}
	for _, s := range t.Specs() {
		if s.Name == "run_code" {
			return true
		}
	}
	return false
}

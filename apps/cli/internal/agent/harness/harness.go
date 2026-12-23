// Package harness detects the agent harness this process runs in and the adapter warden uses there.
package harness

import (
	"os"
	"strings"
)

// Detect returns the harness name (claude-desktop, claude-cli, codex, opencode, agy, copilot, grok,
// pi, dsh, cursor or unknown) and the adapter (desktop, cli or any). WARDEN_HARNESS overrides detection.
// Only variables each harness sets for its own child processes are used, never user settings.
func Detect() (string, string) {
	h := os.Getenv("WARDEN_HARNESS")
	env := func(keys ...string) bool {
		for _, k := range keys {
			if os.Getenv(k) != "" {
				return true
			}
		}
		return false
	}
	if h == "" {
		switch {
		case os.Getenv("CLAUDE_CODE_ENTRYPOINT") == "claude-desktop":
			h = "claude-desktop"
		case env("CLAUDECODE", "CLAUDE_CODE_ENTRYPOINT"):
			h = "claude-cli"
		case env("CODEX_THREAD_ID", "CODEX_CI", "CODEX_SANDBOX", "CODEX_SANDBOX_NETWORK_DISABLED"):
			h = "codex"
		case env("OPENCODE", "OPENCODE_SESSION_ID"):
			h = "opencode"
		case env("PI_CODING_AGENT", "PI_SESSION_ID"):
			h = "pi"
		case env("DSH_SESSION_ID"):
			h = "dsh"
		default:
			a := os.Getenv("AI_AGENT")
			switch {
			case strings.HasPrefix(a, "claude"):
				h = "claude-cli"
			case strings.HasPrefix(a, "codex"):
				h = "codex"
			case strings.HasPrefix(a, "opencode"):
				h = "opencode"
			case strings.HasPrefix(a, "agy"), strings.HasPrefix(a, "antigravity"):
				h = "agy"
			case strings.HasPrefix(a, "copilot"):
				h = "copilot"
			case strings.HasPrefix(a, "grok"):
				h = "grok"
			case strings.HasPrefix(a, "pi"):
				h = "pi"
			case strings.HasPrefix(a, "dsh"), strings.HasPrefix(a, "deepseek"):
				h = "dsh"
			case strings.HasPrefix(a, "cursor"), env("CURSOR_AGENT", "CURSOR_TRACE_ID"):
				h = "cursor"
			default:
				h = "unknown"
			}
		}
	}
	switch h {
	case "claude-desktop":
		return h, "desktop"
	case "claude-cli":
		return h, "cli"
	}
	return h, "any"
}

// DaemonChild is set in everything smithy daemon starts, so a command run through its API (a
// session's shell, a job) is not taken for the user's own terminal.
const DaemonChild = "SMITHY_DAEMON_CHILD"

// agentVars are set in what an agent runs: smithy's own marks on its workers, tasks and sessions,
// and each harness's marks on its shells. Editors' variables are not here: people use those terminals.
var agentVars = []string{"SMITHY_AGENT_PROFILE", "SMITHY_WARDEN_ITEM", "SMITHY_MCP_WORKER", "SMITHY_TASK_ID", "SMITHY_SESSION_KEY", DaemonChild, "AGENT_PROMPT_FILE",
	"CLAUDECODE", "CLAUDE_CODE_ENTRYPOINT", "CODEX_THREAD_ID", "CODEX_CI", "CODEX_SANDBOX", "CODEX_SANDBOX_NETWORK_DISABLED",
	"OPENCODE", "OPENCODE_SESSION_ID", "GEMINI_CLI", "PI_CODING_AGENT", "PI_SESSION_ID", "DSH_SESSION_ID", "CURSOR_AGENT", "AI_AGENT"}

// UnderAgent is the variable that shows this process was started by an agent or by the daemon, ""
// in the user's own terminal. It stops an agent that follows the rules and one that is confined; a
// program running as the user can clear its environment.
func UnderAgent() string {
	for _, k := range agentVars {
		if os.Getenv(k) != "" {
			return k
		}
	}
	return ""
}

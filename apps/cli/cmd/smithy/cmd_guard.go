package main

import (
	"os"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/guard"
	"github.com/Zovaris/smithy/apps/cli/internal/work/rules"
)

func registerGuard() {
	register("guard", "dangerous-command guard: check a command, Claude Code hook, list the rules", guard.Usage, "--add --json", guard.Main)
	register("rules", "which rules in AGENTS.md and CLAUDE.md a check can enforce; opens a PR with it", rules.Usage,
		"--json --ci --hook --only= --base= --yes", func(args []string) int {
			return rules.Main(args, os.Stdin, terminal(os.Stdin) && terminal(os.Stdout), os.Stdout, os.Stderr)
		})
}

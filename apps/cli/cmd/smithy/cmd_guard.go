package main

import (
	"os"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/guard"
	"github.com/Zovaris/smithy/apps/cli/internal/work/deps"
	"github.com/Zovaris/smithy/apps/cli/internal/work/rules"
)

func registerGuard() {
	register("guard", "dangerous-command guard: check a command, Claude Code hook, list the rules", guard.Usage, "--add --json", guard.Main)
	register("deps", "add the packages an approved plan names (for unattended workers)", deps.Usage, "--dev --with",
		func(args []string) int { return deps.Main(args, os.Stdout, os.Stderr) })
	register("rules", "which rules in AGENTS.md and CLAUDE.md a check can enforce; opens a PR with it", rules.Usage,
		"--json --ci --hook --only= --base= --yes", func(args []string) int {
			return rules.Main(args, os.Stdin, terminal(os.Stdin) && terminal(os.Stdout), os.Stdout, os.Stderr)
		})
}

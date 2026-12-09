package main

import "github.com/Zovaris/smithy/apps/cli/internal/agent/guard"

func registerGuard() {
	register("guard", "dangerous-command guard: check a command, Claude Code hook, list the rules", guard.Usage, "--add --json", guard.Main)
}

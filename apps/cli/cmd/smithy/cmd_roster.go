package main

import "github.com/Zovaris/smithy/apps/cli/internal/agent/roster"

func registerRoster() {
	register("roster", "your models, their tiers and roles, and the agent limits", roster.Usage,
		"--tier= --roles= --fallback= --spawn= --tools= --about= --min=", roster.Main)
}

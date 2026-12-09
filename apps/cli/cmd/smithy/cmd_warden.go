package main

import (
	"os"
	"slices"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/daemon"
	"github.com/Zovaris/smithy/apps/cli/internal/work/warden"
)

// doctorMain is smithy doctor: the services lines (not with --quiet), then the warden checks.
func doctorMain(args []string) int {
	if !slices.Contains(args, "--quiet") && !slices.Contains(args, "-h") && !slices.Contains(args, "--help") {
		daemon.PrintServices(os.Stdout, daemon.LocalServices())
	}
	return warden.Doctor(args)
}

func registerWarden() {
	register("doctor", "check everything a warden batch needs (--quiet: problems only; --fix [--yes]: apply fixes)", warden.DoctorUsage,
		"--quiet --fix --yes", doctorMain)
	register("tend", "how the daemon tends batch PRs: off, watch or fix (default off)", daemon.TendUsage, "", daemon.TendMain)
	register("wait-turn", "a launched warden worker waits for its prereqs and a free slot", warden.WaitTurnUsage,
		"--max=", warden.WaitTurn)
	register("brief", "render a warden worker's brief from batch.json", warden.BriefUsage,
		"--to= --subagent", warden.Brief)
	register("batch", "write, set or extend a warden batch.json (init, set, add)", warden.BatchUsage,
		"--repo= --base= --merge= --max= --risky= --cleanup= --mode= --id= --title= --intent= --speed=", warden.Batch)
}

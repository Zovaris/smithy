package main

import (
	"context"
	"fmt"
	"os"
	"slices"

	"github.com/Zovaris/smithy/apps/cli/internal/install/cleanup"
	"github.com/Zovaris/smithy/apps/cli/internal/install/selfupdate"
	"github.com/Zovaris/smithy/apps/cli/internal/install/uninstall"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/daemon"
	"github.com/Zovaris/smithy/apps/cli/internal/vcs/gitx"
)

func registerGit() {
	register("commit", "atomic commits in the repo's message style", gitx.CommitUsage, "--require", gitx.CommitMain)
	registerSub("commit", "signatures", "--require")
	register("pr", "pull requests that follow the repo's PR template", gitx.PRUsage,
		"--base= --title= --body-file= --draft", prMain)
	registerSub("pr", "create", "--base= --title= --body-file= --draft")
	registerSub("pr", "merge", "--rebase --merge --squash")
	register("cleanup", "remove a finished task's worktree and local branch, or old builds, images and worktrees", gitx.CleanupUsage+"\n"+cleanup.Usage, "--force --drop-holdout --yes", cleanupMain)
	register("uninstall", "remove smithy: binaries, the skills it installed, daemon, images, PATH line (lists first)", uninstall.Usage, "--yes -y --purge --confirm-purge", uninstall.Main)
	register("update", "update the binary and the skills to the latest release", selfupdate.Usage, "--check --force", func(args []string) int {
		return selfupdate.Main(args, version, func() {
			if os.Getenv(daemon.UpdateRestartEnv) == "1" {
				daemon.RestartForUpdate(os.Stdout) // started by POST /v1/update
				return
			}
			daemon.RestartAfterUpdate(os.Stdin, os.Stdout)
		})
	})
	register("verify", "proof for a worker's PR claim", gitx.VerifyUsage, "", gitx.VerifyMain)
	register("pr-state", "compact JSON state of one PR (tend)", gitx.PRStateUsage, "--from", gitx.PRStateMain)
}

// prMain is smithy pr; a bot's session merges with its tool merge instead.
func prMain(args []string) int {
	if len(args) > 1 && args[0] == "merge" && !slices.Contains(args, "-h") && !slices.Contains(args, "--help") {
		if why := daemon.MergeRefusal(context.Background()); why != "" {
			fmt.Fprintln(os.Stderr, "smithy: "+why)
			return 1
		}
	}
	return gitx.PRMain(args)
}

// cleanupMain sends `cleanup builds [--yes]` to the builds cleanup; anything else is a task's cleanup.
func cleanupMain(args []string) int {
	if len(args) > 0 && args[0] == "builds" && (len(args) == 1 || len(args[1]) > 1 && args[1][:2] == "--") {
		return cleanup.Main(args[1:])
	}
	return gitx.CleanupMain(args)
}

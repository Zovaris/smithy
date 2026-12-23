package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx"
	"github.com/Zovaris/smithy/apps/cli/internal/vcs/gitx"
	"github.com/Zovaris/smithy/apps/cli/internal/work/names"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

const worktreeUsage = `usage: smithy worktree add <repo> <branch> <from>
Fetches origin and creates a worktree for <branch>, cut from origin/<from>, at the path
` + "`smithy names worktree`" + ` gives (git.worktree), never inside the repo. Prints the path.
Agents under the unattended profile can't run ` + "`git worktree add`" + `; they use this.`

func registerWorktree() {
	register("worktree", "create a task worktree at its standard path", worktreeUsage, "", worktreeMain)
}

func worktreeMain(args []string) int {
	if len(args) != 4 || args[0] != "add" {
		fmt.Fprintln(os.Stderr, worktreeUsage)
		return 2
	}
	repo, branch, from := args[1], args[2], args[3]
	for _, v := range []string{branch, from} {
		if v == "" || strings.HasPrefix(v, "-") || strings.ContainsAny(v, " \t\n") {
			fmt.Fprintf(os.Stderr, "smithy worktree: bad branch name %q\n", v)
			return 2
		}
	}
	if _, err := ghx.Run("git", "check-ref-format", "--branch", branch); err != nil {
		fmt.Fprintf(os.Stderr, "smithy worktree: bad branch name %q\n", branch)
		return 2
	}
	path, err := names.Worktree(branch, repo)
	if err != nil {
		fmt.Fprintln(os.Stderr, "smithy worktree:", err)
		return 1
	}
	if _, err := ghx.Run("git", "-C", repo, "fetch", "origin"); err != nil {
		fmt.Fprintln(os.Stderr, "smithy worktree: fetch origin:", text.FirstLine(err.Error()))
		return 1
	}
	// A task that starts again goes on where it stopped.
	if have, err := ghx.Run("git", "-C", repo, "worktree", "list", "--porcelain"); err == nil {
		if at := gitx.WorktreeOf(have, branch); at != "" && samePath(at, path) {
			fmt.Fprintln(os.Stderr, "smithy worktree: "+branch+" has this worktree already; going on in it")
			fmt.Println(path)
			return 0
		}
	}
	if _, err := ghx.Run("git", "-C", repo, "worktree", "add", "--no-track", "-b", branch, path, "origin/"+from); err != nil {
		fmt.Fprintln(os.Stderr, "smithy worktree:", text.FirstLine(err.Error()))
		return 1
	}
	fmt.Println(path)
	return 0
}

func samePath(a, b string) bool {
	x, err := os.Stat(a)
	y, err2 := os.Stat(b)
	return err == nil && err2 == nil && os.SameFile(x, y)
}

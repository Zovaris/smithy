package daemon

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
)

// miseTools are the tools smithy installs with mise when a person approves a plan that needs them, by
// the names a plan uses. All of them come as a ready binary; what needs a compiler (rust, ruby) or root
// stays "missing", for a person.
var miseTools = map[string]string{
	"bun": "bun", "deno": "deno", "go": "go", "python": "python", "python3": "python", "pip": "python", "uv": "uv",
	"java": "java", "mvn": "maven", "gradle": "gradle", "zig": "zig", "pnpm": "pnpm", "terraform": "terraform",
}

// miseWorks reports mise with its shims on the PATH: without them an installed tool is not found.
func miseWorks() bool {
	return installed("mise") && slices.ContainsFunc(filepath.SplitList(os.Getenv("PATH")), func(d string) bool {
		return strings.HasSuffix(filepath.ToSlash(filepath.Clean(d)), "/mise/shims")
	})
}

// splitMissing parts the missing tools into the ones Approve installs and the rest.
func splitMissing(missing []string, can bool) (installs, rest []string) {
	for _, n := range missing {
		if t := miseTools[n]; !can || t == "" {
			rest = append(rest, n)
		} else if !slices.Contains(installs, t) {
			installs = append(installs, t)
		}
	}
	return installs, rest
}

const installTime = 5 * time.Minute

// installTool installs one of miseTools for this user, outside any project so no project's settings count.
func installTool(ctx context.Context, tool string) error {
	ctx, stop := context.WithTimeout(ctx, installTime)
	defer stop()
	c := exec.CommandContext(ctx, "mise", "use", "--global", "--yes", tool+"@latest")
	c.Dir, c.Env = os.TempDir(), agents.Scrub(os.Environ())
	c.WaitDelay = 5 * time.Second
	out := capped{n: 1 << 16}
	c.Stdout, c.Stderr = &out, &out
	if err := c.Run(); err != nil {
		ls := strings.Split(strings.TrimSpace(out.b.String()), "\n")
		return fmt.Errorf("installing %s failed: %w: %s", tool, err, line1(ls[len(ls)-1], 200))
	}
	return nil
}

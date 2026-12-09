package workflow

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/guard"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
)

// Shell runs cmd with sh -c (cmd /C on Windows) in dir (home when empty) and returns its
// combined output and exit code; a timeout kills it.
func Shell(ctx context.Context, dir, cmd string, env []string) (string, int, error) {
	c := exec.CommandContext(ctx, "sh", "-c", cmd)
	if runtime.GOOS == "windows" {
		c = exec.CommandContext(ctx, "cmd", "/C", cmd)
	}
	c.Dir = dirOr(dir)
	c.Env = append(ShellEnv(os.Getenv), env...)
	c.WaitDelay = 5 * time.Second
	out := &capped{}
	c.Stdout, c.Stderr = out, out
	err := c.Run()
	if ctx.Err() != nil {
		return out.String(), -1, fmt.Errorf("timed out")
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return out.String(), ee.ExitCode(), nil
	}
	return out.String(), 0, err
}

func dirOr(dir string) string {
	if dir == "" {
		return layout.UserHome()
	}
	if dir == "~" || strings.HasPrefix(dir, "~/") {
		return filepath.Join(layout.UserHome(), dir[1:])
	}
	return dir
}

// Agent runs one read-only agent through `smithy agent --profile auto` (the unattended
// allow-list and auto.sandbox, failing closed) and returns its answer and known cost.
func Agent(ctx context.Context, a AgentCall) (string, float64, error) {
	dir, prompt, timeout := a.Dir, a.Prompt, a.Timeout
	exe, err := os.Executable()
	if err != nil {
		return "", 0, err
	}
	tmp, err := os.MkdirTemp("", "smithy-workflow-")
	if err != nil {
		return "", 0, err
	}
	defer os.RemoveAll(tmp)
	pf, log := filepath.Join(tmp, "prompt.md"), filepath.Join(tmp, "agent.log")
	if err := os.WriteFile(pf, []byte(prompt), 0o600); err != nil {
		return "", 0, err
	}
	mins := int(timeout.Minutes())
	if mins < 1 {
		mins = 1
	}
	args := []string{"agent", "--profile", "auto", "--timeout", strconv.Itoa(mins), "--cwd", dirOr(dir), "--log", log}
	if !a.Write {
		args = append(args, "--readonly")
	}
	if a.Model != "" {
		args = append(args, "--model", a.Model)
	}
	if a.Effort != "" {
		args = append(args, "--effort", a.Effort)
	}
	c := exec.CommandContext(ctx, exe, append(args, pf)...)
	c.Dir = dirOr(dir)
	c.WaitDelay = 5 * time.Second
	var out, errb bytes.Buffer
	c.Stdout, c.Stderr = &out, &errb
	err = c.Run()
	cost := 0.0
	if u, ok := usage.Read(log); ok && u.CostUSD != nil {
		cost = *u.CostUSD
	}
	if err != nil {
		msg := bytes.TrimSpace(errb.Bytes())
		if len(msg) > 300 {
			msg = msg[len(msg)-300:]
		}
		return out.String(), cost, fmt.Errorf("agent: %v: %s", err, msg)
	}
	return out.String(), cost, nil
}

// Guard is the guard's block check (guard.block, guard.allow); a bad setting fails closed on
// the built-in defaults.
func Guard(cmd string) string {
	r, _ := guard.Load()
	return r.Match(cmd)
}

// capped keeps the first MaxOutput bytes written and drops the rest, so a flooding command
// can't grow the daemon's memory.
type capped struct {
	b   bytes.Buffer
	cut bool
}

func (c *capped) Write(p []byte) (int, error) {
	if room := MaxOutput - c.b.Len(); room > 0 {
		c.b.Write(p[:min(room, len(p))])
	}
	if c.b.Len() >= MaxOutput && len(p) > 0 {
		c.cut = true
	}
	return len(p), nil
}

func (c *capped) String() string {
	if c.cut {
		return c.b.String() + "\n… (output cut at 64 KiB)"
	}
	return c.b.String()
}

// shellKeep are the variables a shell step inherits; the daemon's other variables (API keys among
// them) never reach it. GitHubTokens are passed for gh and redacted from the record.
var (
	shellKeep    = []string{"PATH", "HOME", "USER", "LOGNAME", "SHELL", "LANG", "LC_ALL", "TMPDIR", "TERM", "XDG_CONFIG_HOME", "SSH_AUTH_SOCK", "GH_HOST"}
	GitHubTokens = []string{"GH_TOKEN", "GITHUB_TOKEN"}
)

// ShellEnv is the environment a shell step starts from.
func ShellEnv(getenv func(string) string) []string {
	var env []string
	for _, k := range append(append([]string{}, shellKeep...), GitHubTokens...) {
		if v := getenv(k); v != "" {
			env = append(env, k+"="+v)
		}
	}
	return env
}

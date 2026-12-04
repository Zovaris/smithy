package ghx

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

// Timeout caps one git or gh run, so a hung network call cannot hold a caller forever.
var Timeout = 5 * time.Minute

// command is name with args, killed after Timeout; cancel releases it once the run is over.
func command(name string, args ...string) (*exec.Cmd, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	cmd := exec.CommandContext(ctx, name, args...) // #nosec G204 -- callers pass git or gh with fixed subcommands
	cmd.WaitDelay = time.Second
	return cmd, cancel
}

// Runner runs an external program in dir and returns its stdout. Exec runs it for real; tests
// pass ghxtest.Fake.
type Runner interface {
	Output(dir, name string, args ...string) ([]byte, error)
}

// Exec is the Runner that starts the program. On failure the error is an *exec.ExitError
// carrying stderr.
type Exec struct{}

// Output runs name with args in dir ("" is the current directory).
func (Exec) Output(dir, name string, args ...string) ([]byte, error) {
	cmd, cancel := command(name, args...)
	defer cancel()
	cmd.Dir = dir
	return cmd.Output()
}

// Git runs git in dir with r and returns its stdout with surrounding space trimmed.
func Git(r Runner, dir string, args ...string) (string, error) {
	out, err := r.Output(dir, "git", args...)
	return strings.TrimSpace(string(out)), err
}

// GitOK reports whether git in dir with r exits zero.
func GitOK(r Runner, dir string, args ...string) bool {
	_, err := r.Output(dir, "git", args...)
	return err == nil
}

// Authed reports whether gh is signed in.
func Authed() bool {
	_, err := Exec{}.Output("", "gh", "auth", "status")
	return err == nil
}

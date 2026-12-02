package ghx

import (
	"os/exec"
	"strings"
)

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
	cmd := exec.Command(name, args...)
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

// Package testkit holds helpers shared by tests only.
package testkit

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Git runs git in dir with a fixed identity and main as the default branch, failing the test on error.
func Git(t testing.TB, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.email=t@t", "-c", "user.name=t", "-c", "init.defaultBranch=main"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// CommitFile writes text to dir/name and commits it with name as the message.
func CommitFile(t testing.TB, dir, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	Git(t, dir, "add", name)
	Git(t, dir, "commit", "-q", "-m", name)
}

// Repo returns a fresh repository in a symlink-resolved temp dir.
func Repo(t testing.TB, initArgs ...string) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	Git(t, dir, append([]string{"init", "-q"}, initArgs...)...)
	return dir
}

// Exe writes an executable script to path, like os.WriteFile(path, body, 0o755). A body that
// starts with "#!" is stored once, read-only, under a content-addressed name in the temp dir and
// hard-linked to path: macOS scans every new executable on its first run (about 0.1 s), so a fake
// gh written per test made the suite slow. A test that writes over a linked path fails loudly
// instead of changing the fake for other tests; call Exe again to replace one.
func Exe(path, body string) error {
	_ = os.Remove(path)
	if !strings.HasPrefix(body, "#!") {
		return os.WriteFile(path, []byte(body), 0o755)
	}
	if src, err := sharedExe(body); err == nil && os.Link(src, path) == nil {
		return nil
	}
	return os.WriteFile(path, []byte(body), 0o755) // no link (another volume): a plain copy
}

func sharedExe(body string) (string, error) {
	dir := filepath.Join(os.TempDir(), fmt.Sprintf("smithy-testkit-exe-%d", os.Getuid()))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	src := filepath.Join(dir, fmt.Sprintf("%x", sha256.Sum256([]byte(body))))
	if _, err := os.Stat(src); err == nil {
		return src, nil
	}
	tmp, err := os.CreateTemp(dir, "new-")
	if err != nil {
		return "", err
	}
	_, werr := tmp.WriteString(body)
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Chmod(tmp.Name(), 0o555)
	}
	if werr == nil {
		werr = os.Rename(tmp.Name(), src) // atomic: parallel test binaries see all or nothing
	}
	if werr != nil {
		_ = os.Remove(tmp.Name())
		return "", werr
	}
	return src, nil
}

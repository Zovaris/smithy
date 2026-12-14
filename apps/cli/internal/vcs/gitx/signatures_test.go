package gitx

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// sigRepo makes a repo whose first commit is SSH-signed (a key made for the test, trusted
// through a temp allowed_signers file) and whose second is not.
func sigRepo(t *testing.T) (dir, signed, unsigned string) {
	t.Helper()
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("no ssh-keygen")
	}
	keys := t.TempDir()
	key := filepath.Join(keys, "id")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "t@t", "-f", key).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v %s", err, out)
	}
	pub, _ := os.ReadFile(key + ".pub")
	allowed := filepath.Join(keys, "allowed_signers")
	os.WriteFile(allowed, []byte("t@t "+string(pub)), 0o644)
	dir = t.TempDir()
	gitIn(t, dir, "init", "-q", "-b", "main")
	for _, kv := range [][2]string{{"user.email", "t@t"}, {"user.name", "t"}, {"gpg.format", "ssh"},
		{"user.signingkey", key}, {"gpg.ssh.allowedSignersFile", allowed}, {"commit.gpgsign", "false"}} {
		gitIn(t, dir, "config", kv[0], kv[1])
	}
	gitIn(t, dir, "commit", "-q", "-S", "--allow-empty", "-m", "signed one")
	signed = gitIn(t, dir, "rev-parse", "HEAD")
	gitIn(t, dir, "commit", "-q", "--no-gpg-sign", "--allow-empty", "-m", "plain one")
	unsigned = gitIn(t, dir, "rev-parse", "HEAD")
	return
}

func TestSignaturesReportEachState(t *testing.T) {
	dir, signed, unsigned := sigRepo(t)
	cs, err := Signatures(dir, "HEAD")
	if err != nil || len(cs) != 2 {
		t.Fatalf("got %v %v", cs, err)
	}
	if cs[0].SHA != unsigned || cs[0].State() != "unsigned" || cs[0].Subject != "plain one" {
		t.Errorf("unsigned: %+v", cs[0])
	}
	if cs[1].SHA != signed || cs[1].State() != "signed" || cs[1].Signer != "t@t" {
		t.Errorf("signed: %+v", cs[1])
	}
	if got := SigSummary(cs); got != "2 commits: 1 signed, 1 unsigned" {
		t.Errorf("summary %q", got)
	}
	for code, want := range map[string]string{"G": "signed", "U": "signed", "N": "unsigned", "B": "bad", "X": "unknown", "Y": "unknown", "R": "unknown", "E": "unknown"} {
		if got := (SigCommit{Code: code}).State(); got != want {
			t.Errorf("%s: %s, want %s", code, got, want)
		}
	}
}

func capture(t *testing.T, f func()) string {
	t.Helper()
	r, w, _ := os.Pipe()
	old := os.Stderr
	os.Stderr = w
	f()
	w.Close()
	os.Stderr = old
	b, _ := io.ReadAll(r)
	return string(b)
}

// TestFastForwardChecksSignatures: cleanup's pull (fast-forwarding main to origin/main) warns
// or refuses on the unsigned commit, per git.verify_signatures.
func TestFastForwardChecksSignatures(t *testing.T) {
	for _, mode := range []string{"off", "warn", "require"} {
		t.Run(mode, func(t *testing.T) {
			origin, signed, unsigned := sigRepo(t)
			clone := t.TempDir()
			gitIn(t, origin, "clone", "-q", origin, clone)
			gitIn(t, clone, "checkout", "-q", "-b", "work")
			gitIn(t, clone, "update-ref", "refs/heads/main", signed)
			for _, k := range []string{"gpg.format", "gpg.ssh.allowedSignersFile"} {
				gitIn(t, clone, "config", k, gitIn(t, origin, "config", k))
			}
			cfg := filepath.Join(t.TempDir(), "config.json")
			os.WriteFile(cfg, []byte(`{"git":{"verify_signatures":"`+mode+`"}}`), 0o644)
			t.Setenv("SMITHY_CONFIG", cfg)
			t.Setenv("SMITHY_HOME", t.TempDir())
			t.Chdir(clone)
			errs := capture(t, func() { fastForward("origin/main") })
			moved := gitIn(t, clone, "rev-parse", "main") == unsigned
			named := strings.Contains(errs, "unsigned "+shortSHA(unsigned)+" plain one")
			switch mode {
			case "off":
				if !moved || errs != "" {
					t.Errorf("off: moved=%v %q", moved, errs)
				}
			case "warn":
				if !moved || !named || !strings.Contains(errs, "warning") {
					t.Errorf("warn: moved=%v %q", moved, errs)
				}
			case "require":
				if moved || !named || !strings.Contains(errs, "not fast-forwarding") {
					t.Errorf("require: moved=%v %q", moved, errs)
				}
			}
		})
	}
}

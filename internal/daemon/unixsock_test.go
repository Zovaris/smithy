//go:build harness

package daemon

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/Zovaris/smithy/internal/api"
)

// shortDir is a temp folder short enough for a Unix socket path (104 bytes on macOS).
func shortDir(t *testing.T) string {
	t.Helper()
	d, err := os.MkdirTemp("", "sk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(d) })
	return d
}

func TestListenUnixIsOwnerOnlyAndKeepsTheAuthRules(t *testing.T) {
	if runtime.GOOS == "windows" {
		if _, err := ListenUnix(filepath.Join(t.TempDir(), "d.sock")); !errors.Is(err, ErrNoUnixSocket) {
			t.Fatalf("windows: %v", err)
		}
		return
	}
	path := filepath.Join(shortDir(t), "daemon.sock")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ListenUnix(path); err == nil {
		t.Fatal("a regular file in the way was replaced")
	}
	os.Remove(path)
	stale, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	stale.(*net.UnixListener).SetUnlinkOnClose(false)
	stale.Close()
	sv, _ := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	ln, err := ListenUnix(path)
	if err != nil {
		t.Fatalf("over a stale socket: %v", err)
	}
	hs := &http.Server{Handler: sv.Handler()}
	go hs.Serve(ln)
	t.Cleanup(func() { hs.Close() })
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode()&os.ModeSocket == 0 || fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v, want a 0600 socket", fi.Mode())
	}
	if _, err := ListenUnix(path); err == nil {
		t.Fatal("a live socket was taken over")
	}
	for tok, want := range map[string]bool{"": false, "wrong": false, testToken: true} {
		c := &api.Client{Base: "http://127.0.0.1:1", Token: tok, Socket: path}
		_, err := c.State(context.Background())
		if (err == nil) != want {
			t.Errorf("token %q over the socket: %v", tok, err)
		}
	}
	if _, err := sv.Append("log", "", nil); err != nil {
		t.Fatal(err)
	}
	if e := followOneVia(t, &api.Client{Base: "http://127.0.0.1:1", Token: testToken, Socket: path, Retry: 20 * time.Millisecond}); e == nil {
		t.Fatal("no live event over the socket")
	}
}

func TestClientFallsBackToTCPWithoutTheSocket(t *testing.T) {
	t.Parallel()
	_, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	c := &api.Client{Base: hs.URL, Token: testToken, Socket: filepath.Join(shortDir(t), "gone.sock")}
	if _, err := c.State(context.Background()); err != nil {
		t.Fatalf("TCP fallback: %v", err)
	}
}

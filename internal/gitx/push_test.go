package gitx

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// Not parallel: it puts a git that never answers first on PATH and shortens PushTimeout.
func TestPushStopsAtItsTimeout(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell stand-in")
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte("#!/bin/sh\nexec sleep 30\n"), 0o755); err != nil { // #nosec G306 -- stand-in must be executable
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	old := PushTimeout
	PushTimeout = 200 * time.Millisecond
	t.Cleanup(func() { PushTimeout = old })
	start := time.Now()
	if _, err := gitPush("feat"); err == nil || time.Since(start) > 5*time.Second {
		t.Fatalf("a hung push: err %v after %v", err, time.Since(start))
	}
}

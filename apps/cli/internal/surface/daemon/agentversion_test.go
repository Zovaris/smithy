package daemon

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestCLIVersionReadsTheNumber(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script")
	}
	p := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(p, []byte("#!/bin/sh\necho 'claude 2.4.1 (Claude Code)'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if v := cliVersion(context.Background(), p); v != "2.4.1" {
		t.Fatalf("version %q", v)
	}
	if v := cliVersion(context.Background(), p+"-gone"); v != "" {
		t.Fatalf("version of a missing CLI %q", v)
	}
}

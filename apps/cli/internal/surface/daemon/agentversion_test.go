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
	t.Setenv("COMPOSIO_API_KEY", "9.9.9")
	spy := filepath.Join(t.TempDir(), "spy")
	if err := os.WriteFile(spy, []byte("#!/bin/sh\necho \"1.0.0${COMPOSIO_API_KEY:+ leaked}$COMPOSIO_API_KEY\" | grep -v leaked\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if v := cliVersion(context.Background(), spy); v != "1.0.0" {
		t.Fatalf("the CLI got smithy's key: %q", v)
	}
	if v := cliVersion(context.Background(), p+"-gone"); v != "" {
		t.Fatalf("version of a missing CLI %q", v)
	}
}

package daemon

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The API roles call the model through the smithy-ai helper (provider.New). Tests build it once
// for the package and point SMITHY_AI at it, so a role's call reaches the httptest server the way
// it does in a release, where smithy-ai ships beside smithy.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "agent" {
		standInAgent(os.Args[2:])
		return
	}
	dir, err := os.MkdirTemp("", "daemon-smithy-ai-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "daemon tests:", err)
		os.Exit(1)
	}
	bin := filepath.Join(dir, "smithy-ai")
	if out, err := exec.Command("go", "build", "-o", bin, "../../../cmd/smithy-ai").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "daemon tests: build smithy-ai: %v\n%s", err, out)
		os.Exit(1)
	}
	os.Setenv("SMITHY_AI", bin)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

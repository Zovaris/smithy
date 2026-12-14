package agents

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/x/testkit"
)

func TestDetectReadyNeverClaimsAnotherHarnessBinary(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	grok := filepath.Join(home, ".grok", "bin")
	bin := filepath.Join(home, "bin")
	os.MkdirAll(grok, 0o755)
	os.MkdirAll(bin, 0o755)
	testkit.Exe(filepath.Join(grok, "agent"), "#!/bin/sh\necho grok 1.0\n")
	deps := func(path string) ReadyDeps {
		return ReadyDeps{LookPath: func(b string) (string, error) { return lookIn(path, b) }, Getenv: func(k string) string {
			if k == "HOME" {
				return home
			}
			return ""
		}, Stored: func(string) string { return "" }}
	}
	if c := readyByName(DetectReady(deps(grok)))["cursor"]; c.Ready {
		t.Fatalf("Grok's agent binary is not Cursor: %+v", c)
	}
	testkit.Exe(filepath.Join(bin, "cursor-agent"), "#!/bin/sh\n")
	if c := readyByName(DetectReady(deps(grok + string(os.PathListSeparator) + bin)))["cursor"]; !c.Ready || c.Detail != filepath.Join(bin, "cursor-agent") {
		t.Fatalf("cursor-agent is Cursor: %+v", c)
	}
}

func TestKnownCLIBinariesAreTheirOwn(t *testing.T) {
	t.Parallel()
	seen := map[string]string{}
	for _, a := range KnownCLIs {
		if a.Bin == "agent" {
			t.Fatalf("%s uses the generic binary name agent, which other harnesses ship", a.Name)
		}
		if o, ok := seen[a.Bin]; ok {
			t.Fatalf("%s and %s share binary %s", o, a.Name, a.Bin)
		}
		seen[a.Bin] = a.Name
		for _, argv := range [][]string{a.Models, a.Login} {
			if len(argv) > 0 && argv[0] != a.Bin {
				t.Fatalf("%s runs %s, not its own binary %s", a.Name, argv[0], a.Bin)
			}
		}
	}
}

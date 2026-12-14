package proof

import (
	"path/filepath"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/x/testkit"
)

func TestShownLeavesOneCommandLineBare(t *testing.T) {
	t.Parallel()
	for want, argv := range map[string][]string{
		"npm test":         {"npm test"},
		"go test './x y'":  {"go", "test", "./x y"},
		"npx vitest run a": {"npx", "vitest", "run", "a"},
	} {
		if got := Shown(argv); got != want {
			t.Errorf("Shown(%q) = %q, want %q", argv, got, want)
		}
	}
}

func TestShownQuotesAnExistingPathWithASpace(t *testing.T) {
	t.Parallel()
	p := filepath.Join(t.TempDir(), "my tool")
	if err := testkit.Exe(p, "#!/bin/sh\n"); err != nil {
		t.Fatal(err)
	}
	if got, want := Shown([]string{p}), "'"+p+"'"; got != want {
		t.Errorf("Shown = %q, want %q", got, want)
	}
}

package skills

import (
	"reflect"
	"slices"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents/catalog"
)

func TestInstallHarnessesFromCatalog(t *testing.T) {
	t.Parallel()
	if want := catalog.Names(func(a catalog.Agent) bool { return a.Skills }); !reflect.DeepEqual(installHarnesses, want) || slices.Contains(want, "qwen") {
		t.Errorf("installHarnesses = %v, want %v", installHarnesses, want)
	}
	if harnessName("claude") != "claude-cli" || harnessName("pi") != "pi" {
		t.Error("harnessName")
	}
}

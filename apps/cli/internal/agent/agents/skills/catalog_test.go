package skills

import (
	"reflect"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents/catalog"
)

func TestInstallHarnessesFromCatalog(t *testing.T) {
	t.Parallel()
	if want := catalog.Names(func(catalog.Agent) bool { return true }); !reflect.DeepEqual(installHarnesses, want) {
		t.Errorf("installHarnesses = %v, want %v", installHarnesses, want)
	}
	if harnessName("claude") != "claude-cli" || harnessName("pi") != "pi" {
		t.Error("harnessName")
	}
}

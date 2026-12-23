package roster

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

// A config.json from before the roster (0.31 and older) loads as no roster: no crash, no model
// taken from the old keys, and the file stays as it was.
func TestCurrentIgnoresModelSettingsFromBeforeTheRoster(t *testing.T) {
	f := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("SMITHY_CONFIG", f)
	t.Chdir(t.TempDir())
	old := `{"models":{"codex":{"cheap":"gpt-mini","strong":"gpt-5","judge":"o"}},"roles":{"cheap":"claude:a","decisions":"claude:b"}}`
	os.WriteFile(f, []byte(old), 0o600)
	r, err := Current()
	if err != nil || r.Present || len(r.Models) != 0 || r.Roles[Build].Spawn == nil {
		t.Fatalf("current = %+v %v", r, err)
	}
	if b, _ := os.ReadFile(f); string(b) != old {
		t.Fatalf("reading the roster changed the file: %s", b)
	}
	if e, _, err := Resolve(r, Build, Cheap, nil); err == nil {
		t.Errorf("picked %s with no roster", e.ID)
	}
}

func TestSaveRefusesABadTier(t *testing.T) {
	t.Setenv("SMITHY_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	if err := Save(Roster{Limits: DefaultLimits, Models: []Entry{{ID: "codex:openai/gpt-5", Tier: "judge"}}}); err == nil {
		t.Error("saved a bad tier")
	}
}

func TestConfigSetValidatesRoster(t *testing.T) {
	t.Setenv("SMITHY_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	t.Chdir(t.TempDir())
	if _, _, _, err := config.Apply(false, "roster", `{"models":[{"id":"x","tier":"cheap"}]}`); err == nil {
		t.Error("config set accepted a bad id")
	}
	if _, _, _, err := config.Apply(false, "roster.limits.max_depth", "4"); err == nil {
		t.Error("config set accepted a roster sub-key")
	}
	if _, _, _, err := config.Apply(false, "roster", `{"models":[{"id":"pi:x/y","tier":"cheap","roles":["build"]}]}`); err != nil {
		t.Errorf("valid roster refused: %v", err)
	}
}

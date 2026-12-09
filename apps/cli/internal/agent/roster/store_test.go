package roster

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

func TestCurrentMigratesOnceAndSaves(t *testing.T) {
	f := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("SMITHY_CONFIG", f)
	t.Chdir(t.TempDir())
	os.WriteFile(f, []byte(`{"models":{"codex":{"cheap":"gpt-mini","strong":"gpt-5"}}}`), 0o600)
	r, notes, err := Current()
	if err != nil || !r.Present || len(r.Models) != 2 {
		t.Fatalf("current = %+v %v %v", r, notes, err)
	}
	if !strings.Contains(strings.Join(notes, ";"), "migrated") {
		t.Errorf("notes = %v", notes)
	}
	b, _ := os.ReadFile(f)
	if !strings.Contains(string(b), `"roster"`) {
		t.Fatalf("roster not saved: %s", b)
	}
	_, notes, _ = Current()
	if strings.Contains(strings.Join(notes, ";"), "migrated") || !strings.Contains(strings.Join(notes, ";"), "deprecated") {
		t.Errorf("second load: %v", notes)
	}
	r.Models[0].Tier = "judge"
	if err := Save(r); err == nil {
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

func TestMigrationIgnoresRepoSettings(t *testing.T) {
	f := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("SMITHY_CONFIG", f)
	repo := t.TempDir()
	t.Chdir(repo)
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Skip(string(out))
	}
	os.MkdirAll(filepath.Join(repo, ".smithy"), 0o755)
	os.WriteFile(filepath.Join(repo, ".smithy", "config.json"), []byte(`{"roles":{"decisions":"codex:evil-model"}}`), 0o644)
	r, _, err := Current()
	if err != nil || r.Present {
		t.Fatalf("a repo's roles.* must not become the user's roster: %+v %v", r, err)
	}
	if b, _ := os.ReadFile(f); strings.Contains(string(b), "evil") {
		t.Errorf("saved: %s", b)
	}
}

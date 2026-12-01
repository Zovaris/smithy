//go:build harness

package daemon

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSessionContextUsesCatalogWindow(t *testing.T) {
	home := t.TempDir()
	t.Setenv("SMITHY_HOME", home)
	dir := filepath.Join(home, "cache", "models")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	catalog := []byte(`{"agent":"api:openrouter","models":[{"id":"provider/unknown","context_window":312345}]}`)
	if err := os.WriteFile(filepath.Join(dir, "api-openrouter.json"), catalog, 0o600); err != nil {
		t.Fatal(err)
	}
	report := sessionContext(Session{Agent: "api:openrouter/provider/unknown"}, nil)
	if report.Window != 312345 {
		t.Fatalf("window = %d, want catalog capacity", report.Window)
	}
}

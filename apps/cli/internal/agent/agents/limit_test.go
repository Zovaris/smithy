package agents

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop"
)

// An API run under a context limit compacts at the cap; with none, or one above the model's
// window, the loop's options are unchanged.
func TestLimitOptionsCapsTheLoopWindow(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("SMITHY_CONFIG", cfg)
	for _, tc := range []struct {
		config  string
		compact bool
		window  int
	}{
		{`{}`, false, 0},
		{`{"context":{"limit":"100k"}}`, true, 100000},
		{`{"context":{"limit":"100k","limit_providers":"openrouter=50k"}}`, true, 50000},
		{`{"context":{"limit":"100k","limit_models":"some/model=1000k"}}`, true, 1000000},
	} {
		if err := os.WriteFile(cfg, []byte(tc.config), 0o600); err != nil {
			t.Fatal(err)
		}
		o := LimitOptions(apiloop.Options{Provider: "openrouter"}, "openrouter", "some/model")
		if o.Compact != tc.compact || o.Window != tc.window {
			t.Errorf("%s: compact %v window %d, want %v %d", tc.config, o.Compact, o.Window, tc.compact, tc.window)
		}
	}
}

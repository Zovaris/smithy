package agents

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop"
)

// An API run compacts over the effective window (the cap when one applies) at the same point as
// every harness: 95% with session.auto_compact off, the percent when on.
func TestLimitOptionsCapsTheLoopWindow(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("SMITHY_CONFIG", cfg)
	for _, tc := range []struct {
		config  string
		window  int
		percent int
	}{
		{`{"context":{"limit":"100k"}}`, 100000, 95},
		{`{"context":{"limit":"100k","limit_providers":"openrouter=50k"}}`, 50000, 95},
		{`{"context":{"limit":"100k","limit_models":"some/model=1000k"}}`, 1000000, 95},
		{`{"session":{"auto_compact":true,"auto_compact_percent":60},"context":{"limit":"100k"}}`, 100000, 60},
		{`{"session":{"auto_compact":true},"context":{"limit":"100k"}}`, 100000, 90},
	} {
		if err := os.WriteFile(cfg, []byte(tc.config), 0o600); err != nil {
			t.Fatal(err)
		}
		o := LimitOptions(apiloop.Options{Provider: "openrouter"}, "openrouter", "some/model")
		if !o.Compact || o.Window != tc.window || o.CompactPercent != tc.percent {
			t.Errorf("%s: compact %v window %d percent %d, want %d %d", tc.config, o.Compact, o.Window, o.CompactPercent, tc.window, tc.percent)
		}
	}
}

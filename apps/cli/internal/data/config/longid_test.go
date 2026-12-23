package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A Discord id has more digits than a float64 holds; it must come back as typed.
func TestSetKeepsLongIDs(t *testing.T) {
	f := filepath.Join(t.TempDir(), "config.json")
	for _, v := range []string{"123456789012345678", "-1001234567890123456", "9007199254740993"} {
		if err := Set(f, "connect.discord.chat", v); err != nil {
			t.Fatal(err)
		}
		m, err := loadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if got := str(m["connect"].(map[string]any)["discord"].(map[string]any)["chat"]); got != v {
			t.Errorf("set %s, got %s", v, got)
		}
	}
	// Ordinary numbers are still written as numbers.
	if err := Set(f, "auto.max_per_day", "50"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(f); !strings.Contains(string(b), `"max_per_day": 50`) {
		t.Errorf("50 not saved as a number: %s", b)
	}
}

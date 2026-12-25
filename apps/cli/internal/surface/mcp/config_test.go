package mcp

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

func TestConfigTools(t *testing.T) {
	t.Setenv("SMITHY_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	t.Chdir(t.TempDir())
	ts := ConfigTools(false)
	if len(ts) != 2 || ts[0].Name != "config_get" || ts[1].Name != "config_set" {
		t.Fatalf("tools: %+v", ts)
	}
	get, set := ts[0], ts[1]
	if out, isErr := call(context.Background(), set, map[string]any{"key": "warden.max", "value": "4"}); isErr || !strings.Contains(out, "warden.max = 4") {
		t.Fatalf("set: %q", out)
	}
	if v, _ := config.UserGet("warden.max", ""); v != "4" {
		t.Fatalf("saved %q", v)
	}
	if out, isErr := call(context.Background(), get, map[string]any{"key": "warden.max"}); isErr || !strings.Contains(out, "warden.max = 4 (user)") {
		t.Fatalf("get: %q", out)
	}
	if out, isErr := call(context.Background(), get, map[string]any{}); isErr || !strings.Contains(out, "warden.max = 4") {
		t.Fatalf("get all: %q", out)
	}
	if out, isErr := call(context.Background(), set, map[string]any{"key": "warden.max", "value": "lots"}); !isErr {
		t.Fatalf("validation like the settings API: %q", out)
	}
	for _, k := range []string{"guard.enabled", "daemon.allow", "kit.mcp", "roster"} {
		if out, isErr := call(context.Background(), set, map[string]any{"key": k, "value": "x"}); !isErr || !strings.Contains(out, "daemon token") {
			t.Fatalf("owner-only %s: %q", k, out)
		}
	}
	if out, isErr := call(context.Background(), set, map[string]any{"key": "notify.telegram.token", "value": "x"}); !isErr || !strings.Contains(out, "secret") {
		t.Fatalf("secret: %q", out)
	}
	if out, isErr := call(context.Background(), set, map[string]any{"key": "warden.max", "unset": true}); isErr || !strings.Contains(out, "unset warden.max") {
		t.Fatalf("unset: %q", out)
	}
	if v, _ := config.UserGet("warden.max", ""); v != "" {
		t.Fatalf("still %q", v)
	}
}

func TestConfigToolsDenyWorkers(t *testing.T) {
	t.Setenv("SMITHY_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	ts := ConfigTools(true)
	if out, isErr := call(context.Background(), ts[1], map[string]any{"key": "warden.max", "value": "4"}); !isErr || !strings.Contains(out, "worker") {
		t.Fatalf("worker set: %q", out)
	}
	if v, _ := config.UserGet("warden.max", ""); v != "" {
		t.Fatalf("worker saved %q", v)
	}
}

// Who somebody is does not go through the settings tools: neither read, listed nor changed.
func TestConfigToolsLeavePeopleAlone(t *testing.T) {
	t.Setenv("SMITHY_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	t.Chdir(t.TempDir())
	if _, _, _, err := config.Apply(false, "you.name", "Sam"); err != nil {
		t.Fatal(err)
	}
	get, set := ConfigTools(false)[0], ConfigTools(false)[1]
	for _, k := range []string{"you", "you.name", "you.words", "people"} {
		if out, isErr := call(context.Background(), get, map[string]any{"key": k}); !isErr || strings.Contains(out, "Sam") {
			t.Errorf("get %s: %q", k, out)
		}
		if out, isErr := call(context.Background(), set, map[string]any{"key": k, "value": "x"}); !isErr {
			t.Errorf("set %s: %q", k, out)
		}
	}
	if out, _ := call(context.Background(), get, map[string]any{}); strings.Contains(out, "you.") || strings.Contains(out, "Sam") {
		t.Errorf("the list shows it: %q", out)
	}
	if v, _ := config.UserGet("you.name", ""); v != "Sam" {
		t.Errorf("changed to %q", v)
	}
}

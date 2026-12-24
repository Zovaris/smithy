package mcp

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

func TestCatalogHasEveryTool(t *testing.T) {
	names := BuiltinNames()
	for _, n := range []string{"memory_search", "memory_add", "ask", "search", "secret_call", "board_list", "spawn", "ask_parent", "task_run", "start_session", "model", "merge", "issue", "routine", "wake", "bot", "mode", "config_set", "time"} {
		if !slices.Contains(names, n) {
			t.Errorf("%s is not in the catalog", n)
		}
	}
	if len(slices.Compact(slices.Clone(names))) != len(names) {
		t.Errorf("a name is there twice: %v", names)
	}
	for _, x := range Catalog() {
		if x.Description == "" || x.Group == "" {
			t.Errorf("%s has no description or group", x.Name)
		}
	}
}

func TestAPIToolsLeaveOutWhatIsOff(t *testing.T) {
	t.Setenv("SMITHY_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	ts := APITools(ConfigTools(false))
	if len(ts.Specs()) != 2 {
		t.Fatalf("specs: %v", ts.Specs())
	}
	if err := config.Set(config.UserFile(), "mcp.tools.config_set", "false"); err != nil {
		t.Fatal(err)
	}
	if s := ts.Specs(); len(s) != 1 || s[0].Name != "config_get" {
		t.Fatalf("specs with config_set off: %v", s)
	}
	if ok, _ := ts.Permit(context.Background(), apiloop.ToolCall{Name: "config_set"}); ok {
		t.Fatal("a tool that is off was permitted")
	}
}

type fakeApps struct{ got api.AppsReq }

func (f *fakeApps) UseApps(_ context.Context, q api.AppsReq) (string, error) {
	f.got = q
	return "ok", nil
}

func TestAppsTools(t *testing.T) {
	f := &fakeApps{}
	ts := AppsTools(func() (Apps, error) { return f, nil })
	run := func(i int, a map[string]any) string {
		out, _ := call(context.Background(), ts[i], a)
		return out
	}
	if out := run(0, map[string]any{"work": "read mail"}); out != "ok" || f.got.Work != "read mail" || f.got.Tool != "" {
		t.Fatalf("search: %q %+v", out, f.got)
	}
	if out := run(1, map[string]any{"tool": "GMAIL_READ", "arguments": map[string]any{"max": 3.0}}); out != "ok" || f.got.Tool != "GMAIL_READ" || f.got.Args["max"] != 3.0 {
		t.Fatalf("run: %q %+v", out, f.got)
	}
	if out := run(1, map[string]any{"tool": "GMAIL_READ", "arguments": "x"}); !strings.Contains(out, "object") {
		t.Fatalf("arguments that are not an object: %q", out)
	}
	if out := run(0, map[string]any{}); !strings.Contains(out, "work") {
		t.Fatalf("no work: %q", out)
	}
}

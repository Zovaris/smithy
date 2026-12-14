package mdrender

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/x/testkit"
)

// fake writes a shell script named smithy-md into dir that runs body.
func fake(t *testing.T, dir, body string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell fake")
	}
	p := filepath.Join(dir, Name)
	if err := testkit.Exe(p, "#!/bin/sh\n"+body+"\n"); err != nil { // #nosec G306 -- test helper must be executable
		t.Fatal(err)
	}
	return p
}

func TestRenderRunsTheHelperWithStyleAndWidth(t *testing.T) {
	dir := t.TempDir()
	fake(t, dir, `printf 'args=%s ' "$*"; cat`)
	t.Setenv("SMITHY_MD", "")
	got, err := Render(dir, "# hi\n", "light", 72)
	if err != nil {
		t.Fatal(err)
	}
	if got != "args=--style light --width 72 # hi\n" {
		t.Fatalf("got %q", got)
	}
}

func TestFindPrefersEnvThenBinDirThenPath(t *testing.T) {
	bin, onPath := t.TempDir(), t.TempDir()
	p := fake(t, onPath, "true")
	t.Setenv("SMITHY_MD", "")
	t.Setenv("PATH", onPath)
	if got := Find(bin); got != p {
		t.Fatalf("path: %q", got)
	}
	b := fake(t, bin, "true")
	if got := Find(bin); got != b {
		t.Fatalf("bin dir: %q", got)
	}
	t.Setenv("SMITHY_MD", "/x/md")
	if got := Find(bin); got != "/x/md" {
		t.Fatalf("env: %q", got)
	}
	t.Setenv("SMITHY_MD", "off")
	if got := Find(bin); got != "" {
		t.Fatalf("off: %q", got)
	}
}

func TestRenderFailsWithoutHelper(t *testing.T) {
	t.Setenv("SMITHY_MD", "")
	t.Setenv("PATH", "")
	if _, err := Render(t.TempDir(), "x", "dark", 80); err == nil {
		t.Fatal("want an error")
	}
}

func TestRenderFailsOnHelperError(t *testing.T) {
	dir := t.TempDir()
	fake(t, dir, "echo boom >&2; exit 1")
	t.Setenv("SMITHY_MD", "")
	if _, err := Render(dir, "x", "dark", 80); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("err %v", err)
	}
}

func TestRenderBoundsOutputAndTime(t *testing.T) {
	dir := t.TempDir()
	fake(t, dir, "exec yes")
	t.Setenv("SMITHY_MD", "")
	if _, err := Render(dir, "x", "dark", 80); err == nil {
		t.Fatal("endless output must fail")
	}
	fake(t, dir, "exec sleep 30")
	old := Timeout
	Timeout = 200 * time.Millisecond
	defer func() { Timeout = old }()
	s := time.Now()
	if _, err := Render(dir, "x", "dark", 80); err == nil || time.Since(s) > 5*time.Second {
		t.Fatalf("err %v after %v", err, time.Since(s))
	}
}

func TestRenderThemePassesThePaletteAsJSON(t *testing.T) {
	dir := t.TempDir()
	fake(t, dir, `printf '%s|' "$@"; cat`)
	t.Setenv("SMITHY_MD", "")
	got, err := RenderTheme(dir, "x", Palette{Accent: "#C2541A"}, 50)
	if err != nil {
		t.Fatal(err)
	}
	want := `--style|light|--width|50|--theme|{"dark":false,"accent":"#C2541A"}|x`
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestRenderBatchRunsTheHelperOnce(t *testing.T) {
	dir := t.TempDir()
	fake(t, dir, `printf '%s' "$*" > "$(dirname "$0")/args"; cat`)
	t.Setenv("SMITHY_MD", "")
	before := Runs()
	got, err := RenderBatch(dir, []string{"a", "b"}, "dark", nil, 40)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("got %q", got)
	}
	if n := Runs() - before; n != 1 {
		t.Fatalf("%d runs, want 1", n)
	}
	args, _ := os.ReadFile(filepath.Join(dir, "args"))
	if string(args) != "--style dark --width 40 --batch" {
		t.Fatalf("args %q", args)
	}
	if out, err := RenderBatch(dir, nil, "dark", nil, 40); err != nil || len(out) != 0 || Runs()-before != 1 {
		t.Fatalf("empty batch ran the helper: %v", err)
	}
}

func TestRenderBatchRejectsAShortReply(t *testing.T) {
	dir := t.TempDir()
	fake(t, dir, `echo '["only"]'`)
	t.Setenv("SMITHY_MD", "")
	if _, err := RenderBatch(dir, []string{"a", "b"}, "dark", nil, 40); err == nil {
		t.Fatal("want an error")
	}
}

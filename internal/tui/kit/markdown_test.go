package kit

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"
)

func TestMarkdownPaletteFollowsTheTheme(t *testing.T) {
	for _, c := range []struct {
		name         string
		dark         bool
		accent, text string
	}{{"steel", true, "#F2762E", "#B4C0CE"}, {"steel", false, "#C2541A", "#2C3746"}, {"plum", true, "#C084FC", "#C9B9D4"}} {
		p := NamedTheme(c.name, c.dark, colorprofile.TrueColor, true).MarkdownPalette()
		if p.Dark != c.dark || p.Accent != c.accent || p.Text != c.text || p.Info == "" || p.CodeBg == "" {
			t.Fatalf("%s dark=%v: %+v", c.name, c.dark, p)
		}
	}
}

// fakeMD puts a shell smithy-md on SMITHY_MD that prints its args.
func fakeMD(t *testing.T, body string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell fake")
	}
	p := filepath.Join(t.TempDir(), "smithy-md")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil { // #nosec G306 -- test helper must be executable
		t.Fatal(err)
	}
	t.Setenv("SMITHY_MD", p)
}

func TestMarkdownPassesTheThemeAndFallsBack(t *testing.T) {
	th := NamedTheme("steel", false, colorprofile.TrueColor, true)
	fakeMD(t, `printf '%s ' "$@"`)
	if got, _ := Markdown(th, "# x", 40); !strings.Contains(got, `--theme {"dark":false,"accent":"#C2541A"`) {
		t.Fatalf("themed: %q", got)
	}
	plain := NamedTheme("steel", true, colorprofile.Ascii, false)
	if got, _ := Markdown(plain, "# x", 40); !strings.Contains(got, "--style ascii") || strings.Contains(got, "--theme") {
		t.Fatalf("plain: %q", got)
	}
	fakeMD(t, `case "$*" in *--theme*) exit 2;; esac; echo stock`)
	if got, _ := Markdown(th, "# x", 40); got != "stock\n" {
		t.Fatalf("old helper: %q", got)
	}
	t.Setenv("SMITHY_MD", "off")
	if got, _ := Markdown(th, "# x", 40); got != "# x" {
		t.Fatalf("missing helper: %q", got)
	}
}

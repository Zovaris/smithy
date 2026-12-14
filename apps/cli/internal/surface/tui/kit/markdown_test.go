package kit

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/x/testkit"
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

// TestMarkdownContrast holds inline code to WCAG AA on its background (clear of the overlay panel
// colour) and the table rules to 3:1 on the screen, in every theme, dark and light.
func TestMarkdownContrast(t *testing.T) {
	for _, n := range append([]string{"steel"}, Themes...) {
		for _, dark := range []bool{true, false} {
			th := NamedTheme(n, dark, colorprofile.TrueColor, true)
			p := th.MarkdownPalette()
			if c := contrast(p.Strong, p.CodeBg); c < 4.5 {
				t.Errorf("%s dark=%v: inline code %s on %s is %.2f:1, want 4.5", n, dark, p.Strong, p.CodeBg, c)
			}
			if p.CodeBg == hexOf(th.Overlay) || p.CodeBg == hexOf(th.Focus) {
				t.Errorf("%s dark=%v: code background %s is a panel colour", n, dark, p.CodeBg)
			}
			if p.TableRule == "" || p.TableRule == p.Rule {
				t.Errorf("%s dark=%v: table rule %q", n, dark, p.TableRule)
			}
			if c := contrast(p.TableRule, hexOf(th.Surface)); c < 3 {
				t.Errorf("%s dark=%v: table rule %s on screen is %.2f:1, want 3", n, dark, p.TableRule, c)
			}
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
	if err := testkit.Exe(p, "#!/bin/sh\n"+body+"\n"); err != nil { // #nosec G306 -- test helper must be executable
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

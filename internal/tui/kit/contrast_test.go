package kit

import (
	"fmt"
	"image/color"
	"math"
	"strconv"
	"testing"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

func lum(hex string) float64 {
	v, _ := strconv.ParseUint(hex[1:], 16, 32)
	ch := func(c uint64) float64 {
		s := float64(c) / 255
		if s <= 0.03928 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(v>>16&255) + 0.7152*ch(v>>8&255) + 0.0722*ch(v&255)
}

func contrast(a, b string) float64 {
	x, y := lum(a), lum(b)
	if x < y {
		x, y = y, x
	}
	return (x + 0.05) / (y + 0.05)
}

// TestThemeContrast holds every theme to WCAG: text tiers 4.5:1 and signals and accent 3:1 on
// the backgrounds text sits on (surface, raised, focus, overlay).
func TestThemeContrast(t *testing.T) {
	t.Parallel()
	all := map[string]pal{"steel": steelPal}
	for n, p := range Palettes {
		all[n] = p
	}
	for name, p := range all {
		for mode, side := range []string{"light", "dark"} {
			for _, bg := range []struct {
				n string
				v [2]string
			}{{"surface", p.Surface}, {"raised", p.raised}, {"focus", p.focus}, {"overlay", p.overlay}} {
				for _, fg := range []struct {
					n   string
					v   [2]string
					min float64
				}{{"text", p.text, 4.5}, {"strong", p.strong, 4.5}, {"muted", p.muted, 4.5}, {"dim", p.dim, 3}, {"accent", p.Accent, 3},
					{"ok", p.ok, 3}, {"warn", p.warn, 3}, {"err", p.err, 3}, {"info", p.info, 3}} {
					if c := contrast(fg.v[mode], bg.v[mode]); c < fg.min {
						t.Errorf("%s %s: %s %s on %s %s is %.2f:1, want %.1f", name, side, fg.n, fg.v[mode], bg.n, bg.v[mode], c, fg.min)
					}
				}
			}
		}
	}
}

// xterm's default 16 colours, what a 16-colour terminal most often draws.
var ansi16 = []string{"#000000", "#cd0000", "#00cd00", "#cdcd00", "#0000ee", "#cd00cd", "#00cdcd", "#e5e5e5",
	"#7f7f7f", "#ff0000", "#00ff00", "#ffff00", "#5c5cff", "#ff00ff", "#00ffff", "#ffffff"}

func TestANSI16Contrast(t *testing.T) {
	t.Parallel()
	idx := func(s string) string { n, _ := strconv.Atoi(s); return ansi16[n] }
	accents := []string{"11"}
	for _, p := range Palettes {
		accents = append(accents, p.a16)
	}
	for _, fg := range append([]struct {
		n   string
		min float64
	}{{ansiText, 4.5}, {ansiStrong, 4.5}, {ansiMuted, 4.5}, {ansiDim, 3}, {"10", 3}, {"3", 3}, {"9", 3}, {"12", 3}}, func() (out []struct {
		n   string
		min float64
	}) {
		for _, a := range accents {
			out = append(out, struct {
				n   string
				min float64
			}{a, 3})
		}
		return
	}()...) {
		if c := contrast(idx(fg.n), ansi16[0]); c < fg.min {
			t.Errorf("ansi %s on black is %.2f:1, want %.1f", fg.n, c, fg.min)
		}
	}
	_ = fmt.Sprint
}

// TestANSI16HasNoHex: a 16-colour terminal must get palette indices, never hex that the terminal
// rounds to its nearest basic colour (dark slate turned navy).
func TestANSI16HasNoHex(t *testing.T) {
	t.Parallel()
	for _, n := range append([]string{"steel"}, Themes...) {
		th := NamedTheme(n, true, colorprofile.ANSI, true)
		all := append([]color.Color{th.Accent, th.Ok, th.Warn, th.Err, th.Info, th.Dim, th.Text, th.Strong, th.Muted, th.Surface, th.Raised, th.Focus, th.Overlay, th.Border}, th.Ramp...)
		for i, c := range all {
			if _, ok := c.(ansi.BasicColor); !ok {
				t.Errorf("%s: colour %d is %T %v", n, i, c, c)
			}
		}
	}
}

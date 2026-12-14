package chat

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"testing"

	"github.com/charmbracelet/colorprofile"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
)

// wordmarkGoldenSum is the SHA-256 of every wordmarkField frame the golden test renders, in a
// fixed order. Any change to the bytes of the welcome or splash field, down to one escape code,
// changes it; a speed-up must keep it.
const wordmarkGoldenSum = "74ba9e71f43a263a7919e065467eefdc963e687d310847b5cf2cab86c10b6fc7"

// TestWordmarkFieldGolden pins the welcome and splash field across themes, styles, scenes,
// sizes and drift phases.
func TestWordmarkFieldGolden(t *testing.T) {
	t.Parallel()
	themes := []kit.Theme{
		kit.NewTheme(true, colorprofile.TrueColor, true),
		kit.NewTheme(true, colorprofile.ANSI256, true),
		kit.NewTheme(false, colorprofile.TrueColor, true),
		kit.NewTheme(true, colorprofile.Ascii, false),
	}
	scenes := []markScene{
		{style: wordmarkStyle, fade: 1, rise: 1, glow: 1},
		{style: wordmarkStyle, ph: 0.4, fade: 0.3, rise: 0.2, glow: 0.6},
		{style: markDotted, ph: 2.75, fade: 1, rise: 0.5, glow: 0.8},
	}
	sizes := [][3]int{{120, 40, 6}, {80, 24, 2}, {60, 20, 0}}
	phases := []float64{0, 1.0 / 12, 7.5 / 12, 99.25}
	h := sha256.New()
	for ti, th := range themes {
		for si, sc := range scenes {
			for _, sz := range sizes {
				for _, ph := range phases {
					s := sc
					s.ph = ph
					fmt.Fprintf(h, "%d/%d/%v/%d/%d/%d\n", ti, si, ph, sz[0], sz[1], sz[2])
					for _, row := range wordmarkField(th, s, sz[0], sz[1], sz[2]) {
						h.Write([]byte(row))
						h.Write([]byte{'\n'})
					}
				}
			}
		}
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != wordmarkGoldenSum {
		t.Fatalf("wordmark field bytes changed: sum %s, want %s", got, wordmarkGoldenSum)
	}
}

// BenchmarkWelcomeField is one welcome frame's field on a 120x40 screen; the walk redraws it at
// 15 fps while it waits for the first step.
func BenchmarkWelcomeField(b *testing.B) {
	th := kit.NewTheme(true, colorprofile.TrueColor, true)
	sc := markScene{style: wordmarkStyle, fade: 1, rise: 1, glow: 1}
	b.ReportAllocs()
	for i := range b.N {
		sc.ph = float64(i) / 12
		wordmarkField(th, sc, 120, 40, 6)
	}
}

package chat

import (
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
)

func TestWordmarkStylesAreFiveToSevenRowsAndFitSixtyColumns(t *testing.T) {
	t.Parallel()
	for _, st := range []markStyle{markHalf, markBlock, markThin, markDotted} {
		g := wordmarkGlyphs(st)
		if len(g) < 4 || len(g) > 7 {
			t.Fatalf("style %d is %d rows", st, len(g))
		}
		ember := false
		for _, r := range g {
			if len(r) > wordmarkMinW-4 {
				t.Fatalf("style %d is %d wide", st, len(r))
			}
			for _, c := range r {
				ember = ember || c.ember
			}
		}
		if !ember {
			t.Fatalf("style %d has no ember accent", st)
		}
	}
}

func TestWordmarkFieldFillsTheScreenAtEverySize(t *testing.T) {
	t.Parallel()
	for _, dark := range []bool{true, false} {
		th := kit.NewTheme(dark, colorprofile.TrueColor, true)
		for _, sz := range [][2]int{{80, 24}, {160, 45}, {220, 60}} {
			rows := wordmarkField(th, markScene{style: markHalf, fade: 1, rise: 1, glow: 1}, sz[0], sz[1], -1)
			if len(rows) != sz[1] {
				t.Fatalf("dark=%v %v: %d rows", dark, sz, len(rows))
			}
			for i, r := range rows {
				if w := ansi.StringWidth(r); w != sz[0] {
					t.Fatalf("dark=%v %v: row %d is %d wide", dark, sz, i, w)
				}
			}
			all := strings.Join(rows, "")
			if !strings.Contains(all, rgb(markSteel(th))) || !strings.Contains(all, rgb(kit.MarkEmber(th))) {
				t.Fatalf("dark=%v %v: no steel wordmark or ember", dark, sz)
			}
		}
	}
}

func TestWordmarkFallsBackToPlainBoldUnderSixtyColumns(t *testing.T) {
	t.Parallel()
	th := kit.NewTheme(true, colorprofile.TrueColor, true)
	rows := wordmarkField(th, markScene{style: markHalf, fade: 1, rise: 1, glow: 1}, 59, 20, -1)
	plain := ansi.Strip(strings.Join(rows, "\n"))
	if !strings.Contains(plain, "smithy") || strings.ContainsAny(plain, "█▄") {
		t.Fatalf("narrow screen is not plain bold smithy:\n%s", plain)
	}
}

func TestDottedWordmarkIsQuarterBlockDotsThatFadeIn(t *testing.T) {
	t.Parallel()
	th := kit.NewTheme(true, colorprofile.TrueColor, true)
	dots := func(rise float64) int {
		out := ansi.Strip(strings.Join(wordmarkField(th, markScene{style: markDotted, ph: 0.5, fade: 1, rise: rise, glow: rise}, 160, 44, -1), "\n"))
		return strings.Count(out, "▚") + strings.Count(out, "▘") + strings.Count(out, "▗")
	}
	none, half, all := dots(0), dots(0.5), dots(1)
	if none != 0 || half == 0 || half >= all {
		t.Fatalf("dots should appear over the fade: %d, %d, %d", none, half, all)
	}
	for _, r := range wordmarkGlyphs(markDotted) {
		for _, c := range r {
			if c.kind != 0 && !strings.ContainsRune("▚▘▗", c.r) {
				t.Fatalf("dotted cell %q is not a quarter block", c.r)
			}
		}
	}
}

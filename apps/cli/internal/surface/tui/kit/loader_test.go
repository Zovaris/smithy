package kit

import (
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

func TestLoaderCatalogIsTheChosenSeven(t *testing.T) {
	t.Parallel()
	var got []string
	for _, l := range Loaders {
		got = append(got, l.Name)
	}
	want := "Anvil Strike,Heat Shimmer,Spark Trail,Cylon Forge,Ember Wave,Star Bloom,Braille Orbit"
	if strings.Join(got, ",") != want {
		t.Fatalf("catalog %v, want %s", got, want)
	}
	for _, l := range Loaders {
		if l.Name == "Ember Breath" {
			t.Fatal("Ember Breath is dropped")
		}
		if len(l.Frames) == 0 || len(l.Ms) != len(l.Frames) {
			t.Fatalf("%s: %d frames, %d intervals", l.Name, len(l.Frames), len(l.Ms))
		}
	}
}

func TestForgeVerbsAreThirtyUniqueIngWords(t *testing.T) {
	t.Parallel()
	if n := len(ForgeVerbs); n < 28 || n > 40 {
		t.Fatalf("%d verbs, want about 30", n)
	}
	seen := map[string]bool{}
	for _, v := range ForgeVerbs {
		if seen[v] || !strings.HasSuffix(v, "ing") || strings.ToLower(v) != v || strings.ContainsAny(v, " -") {
			t.Fatalf("verb %q is a repeat or not one lowercase -ing word", v)
		}
		seen[v] = true
	}
	for _, v := range []string{"forging", "smelting", "tempering", "quenching", "annealing", "hammering"} {
		if !seen[v] {
			t.Fatalf("missing %q", v)
		}
	}
}

func TestPickIsStablePerTurnAndCoversTheCatalog(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	l, v := PickTurn("s-1", at)
	for range 20 {
		if l2, v2 := PickTurn("s-1", at); l2.Name != l.Name || v2 != v {
			t.Fatalf("pick changed within a turn: %s/%s then %s/%s", l.Name, v, l2.Name, v2)
		}
	}
	loaders, verbs := map[string]bool{}, map[string]bool{}
	for i := range 400 {
		l, v := PickTurn("s-1", at.Add(time.Duration(i)*time.Second))
		loaders[l.Name], verbs[v] = true, true
	}
	if len(loaders) != len(Loaders) || len(verbs) < len(ForgeVerbs)/2 {
		t.Fatalf("400 turns drew %d loaders and %d verbs", len(loaders), len(verbs))
	}
}

func TestLoaderCellHoldsItsWidthAndStopsUnderStill(t *testing.T) {
	t.Parallel()
	th := NewTheme(true, colorprofile.TrueColor, true)
	for _, l := range Loaders {
		if l.Word {
			continue
		}
		w := -1
		seen := map[string]bool{}
		for ms := 0; ms < 3000; ms += 33 {
			g := l.Glyph(th, time.Duration(ms)*time.Millisecond, false)
			if w >= 0 && lipgloss.Width(g) != w {
				t.Fatalf("%s width moves: %d then %d", l.Name, w, lipgloss.Width(g))
			}
			w = lipgloss.Width(g)
			seen[ansi.Strip(g)] = true
		}
		if len(seen) < 3 {
			t.Fatalf("%s shows %d frames", l.Name, len(seen))
		}
		a, b := l.Glyph(th, 0, true), l.Glyph(th, 700*time.Millisecond, true)
		if a != b || ansi.Strip(a) != l.Frames[0] {
			t.Fatalf("%s still glyph %q / %q, want frame one", l.Name, a, b)
		}
	}
}

func TestHeatShimmerSweepsTheWordOnly(t *testing.T) {
	t.Parallel()
	th := NewTheme(true, colorprofile.TrueColor, true)
	l := LoaderNamed("Heat Shimmer")
	if !l.Word || l.Glyph(th, 0, false) != "" {
		t.Fatal("Heat Shimmer has no glyph cell: the word is the spinner")
	}
	seen := map[string]bool{}
	for ms := 0; ms < 1000; ms += 35 {
		w := l.Shimmer(th, "tempering", time.Duration(ms)*time.Millisecond, false)
		if ansi.Strip(w) != "tempering" {
			t.Fatalf("shimmer changed the text: %q", ansi.Strip(w))
		}
		seen[w] = true
	}
	if len(seen) < 4 {
		t.Fatalf("shimmer shows %d frames", len(seen))
	}
	if a, b := l.Shimmer(th, "tempering", 0, true), l.Shimmer(th, "tempering", 140*time.Millisecond, true); a != b {
		t.Fatal("shimmer moves under reduced motion")
	}
}

func TestPlainThemeNeverDrawsTheColorOnlyShimmer(t *testing.T) {
	t.Parallel()
	th := NewTheme(true, colorprofile.Ascii, true)
	at := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	for i := range 200 {
		start := at.Add(time.Duration(i) * time.Second)
		l, v := th.TurnLoader("s-1", start)
		l0, v0 := PickTurn("s-1", start)
		if l.Word || v != v0 || (!l0.Word && l.Name != l0.Name) {
			t.Fatalf("plain turn %d: %s/%s from %s/%s", i, l.Name, v, l0.Name, v0)
		}
	}
}

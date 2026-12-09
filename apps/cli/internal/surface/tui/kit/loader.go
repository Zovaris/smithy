package kit

import (
	"hash/fnv"
	"image/color"
	"strings"
	"time"
)

// ForgeVerbs are the words that stand for "working" while a turn runs, one picked per turn. The
// web app reads the same list: tools/gen-ts copies it into api.gen.ts.
var ForgeVerbs = []string{
	"forging", "smelting", "tempering", "quenching", "annealing", "hammering", "stoking", "heating",
	"casting", "alloying", "bellowing", "riveting", "honing", "welding", "brazing", "soldering",
	"drawing", "upsetting", "swaging", "fullering", "punching", "drifting", "chiseling", "filing",
	"grinding", "polishing", "planishing", "refining", "fluxing", "kindling", "shaping", "bending",
}

// Loader is one working indicator: frames of fixed cells, each held for its interval. Word
// loaders have no cells of their own: they sweep an ember band across the verb instead.
type Loader struct {
	Name   string
	Frames []string
	Ms     []int
	Word   bool
	tone   func(frame int, ch rune) byte // 'e' ember, 's' steel, 'd' dim, ' ' none
}

func every(ms, n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = ms
	}
	return out
}

// Loaders is the TUI catalog, frames and intervals as the maintainer picked them from the demo.
var Loaders = []Loader{
	{Name: "Anvil Strike", Frames: []string{"▁▁▁", "▄▄▄", "███", "▄▄▄", "▁▁▁", "   "}, Ms: []int{90, 60, 40, 90, 260, 320},
		tone: func(f int, ch rune) byte {
			if f == 2 {
				return 'e'
			}
			if ch == ' ' {
				return ' '
			}
			return 's'
		}},
	{Name: "Heat Shimmer", Frames: []string{""}, Ms: []int{70}, Word: true},
	{Name: "Spark Trail", Frames: []string{"✦·····", "·✦····", "··✦···", "···✦··", "····✦·", "·····✦"}, Ms: every(90, 6),
		tone: func(_ int, ch rune) byte { return pick(ch == '✦', 'e', 'd') }},
	{Name: "Cylon Forge", Frames: []string{"[■····]", "[·■···]", "[··■··]", "[···■·]", "[····■]", "[···■·]", "[··■··]", "[·■···]"}, Ms: every(80, 8),
		tone: func(_ int, ch rune) byte {
			switch ch {
			case '■':
				return 'e'
			case '·':
				return 'd'
			}
			return 's'
		}},
	{Name: "Ember Wave", Frames: []string{"▁▂▄▆█", "▂▄▆█▆", "▄▆█▆▄", "▆█▆▄▂", "█▆▄▂▁", "▆▄▂▁▂", "▄▂▁▂▄", "▂▁▂▄▆"}, Ms: every(110, 8),
		tone: func(_ int, ch rune) byte { return pick(strings.ContainsRune("█▇▆", ch), 'e', 's') }},
	{Name: "Star Bloom", Frames: []string{"·", "✢", "✶", "✻", "✽", "✻", "✶", "✢"}, Ms: every(120, 8),
		tone: func(_ int, ch rune) byte { return pick(ch == '·', 'd', 'e') }},
	{Name: "Braille Orbit", Frames: []string{"⣾", "⣽", "⣻", "⢿", "⡿", "⣟", "⣯", "⣷"}, Ms: every(80, 8),
		tone: func(int, rune) byte { return 's' }},
}

func pick(c bool, a, b byte) byte {
	if c {
		return a
	}
	return b
}

// LoaderNamed is the catalog entry called name, the first one when none is.
func LoaderNamed(name string) Loader {
	for _, l := range Loaders {
		if l.Name == name {
			return l
		}
	}
	return Loaders[0]
}

// PickTurn draws the loader and verb for one turn of session id that began at start: random
// across turns, the same on every frame of one.
func PickTurn(id string, start time.Time) (Loader, string) {
	h := fnv.New64a()
	h.Write([]byte(id))
	h.Write([]byte(start.UTC().Format(time.RFC3339Nano)))
	n := h.Sum64()
	n ^= n >> 29
	n *= 0xbf58476d1ce4e5b9
	n ^= n >> 32
	return Loaders[n%uint64(len(Loaders))], ForgeVerbs[(n/uint64(len(Loaders)))%uint64(len(ForgeVerbs))]
}

// frameAt is the frame showing after elapsed, the cycle looping.
func frameAt(ms []int, elapsed time.Duration) int {
	total := 0
	for _, m := range ms {
		total += m
	}
	at := int(elapsed.Milliseconds()) % total
	for i, m := range ms {
		if at < m {
			return i
		}
		at -= m
	}
	return 0
}

func (t Theme) toneColor(c byte) color.Color {
	switch c {
	case 'e':
		return MarkEmber(t)
	case 's':
		return t.Muted
	case 'd':
		return t.Dim
	}
	return nil
}

// Glyph is the loader's cells after elapsed, padded to its widest frame so the verb never
// shifts; still holds the first frame. Word loaders have no cells and return "".
func (l Loader) Glyph(t Theme, elapsed time.Duration, still bool) string {
	if l.Word {
		return ""
	}
	if !t.G.Unicode {
		return t.G.Spin[0]
	}
	f := 0
	if !still {
		f = frameAt(l.Ms, elapsed)
	}
	wide := 0
	for _, fr := range l.Frames {
		wide = max(wide, len([]rune(fr)))
	}
	var b strings.Builder
	rs := []rune(l.Frames[f])
	for _, r := range rs {
		if c := t.toneColor(l.tone(f, r)); c != nil {
			b.WriteString(t.Fg(c).Render(string(r)))
		} else {
			b.WriteRune(r)
		}
	}
	b.WriteString(strings.Repeat(" ", wide-len(rs)))
	return b.String()
}

// Shimmer is word in steel with a three-cell ember band stepping across it every 70 ms, then
// plain for 350 ms; still keeps it plain.
func (l Loader) Shimmer(t Theme, word string, elapsed time.Duration, still bool) string {
	rs := []rune(word)
	steps := max(len(rs)-2, 1)
	ms := append(every(70, steps), 350)
	band := -1
	if !still {
		if f := frameAt(ms, elapsed); f < steps {
			band = f
		}
	}
	var b strings.Builder
	for i, r := range rs {
		c := t.Muted
		if band >= 0 && i >= band && i <= band+2 {
			c = MarkEmber(t)
		}
		b.WriteString(t.Fg(c).Render(string(r)))
	}
	return b.String()
}

// TurnLoader is PickTurn for this theme: with no color the shimmer cannot show, so Star Bloom
// stands in for Heat Shimmer.
func (t Theme) TurnLoader(id string, start time.Time) (Loader, string) {
	l, v := PickTurn(id, start)
	if l.Word && t.Plain {
		l = LoaderNamed("Star Bloom")
	}
	return l, v
}

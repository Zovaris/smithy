package chat

import (
	"image/color"
	"math"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
)

// The wordmark is the splash's and the welcome's only figure: "smithy" in steel with one ember
// spark, the dot of the i, over the drifting steel field.

// markStyle is how the letters are drawn.
type markStyle int

const (
	markHalf   markStyle = iota // half-block pixels, square: 7 rows
	markBlock                   // whole blocks, two columns per pixel: 7 rows
	markThin                    // light box-drawing strokes: 4 rows
	markDotted                  // dot-matrix: the half pixels as quarter-block dots, 7 rows
)

// wordmarkStyle is the style the splash and the welcome draw.
var wordmarkStyle = markHalf

// wordmarkMinW is the narrowest screen the drawn wordmark takes; below it the name is plain bold.
const wordmarkMinW = 60

// markCell is one cell of the drawn wordmark: kind 0 is empty, 1 a whole block, 2 the top half,
// 3 the bottom half, 4 the rune r.
type markCell struct {
	r     rune
	kind  int
	ember bool
}

// halfLetters are the letters in square pixels, 14 rows: # steel, @ the ember spark.
var halfLetters = [][]string{
	{"", "", "", "", ".######", "##.....", "##.....", ".#####.", ".....##", ".....##", "######.", "", "", ""},
	{"", "", "", "", "#########.", "##..##..##", "##..##..##", "##..##..##", "##..##..##", "##..##..##", "##..##..##", "", "", ""},
	{"", "@@", "@@", "", "##", "##", "##", "##", "##", "##", "##", "", "", ""},
	{"", ".##...", ".##...", ".##...", "######", ".##...", ".##...", ".##...", ".##...", ".##...", "..####", "", "", ""},
	{"##......", "##......", "##......", "##......", "#######.", "##....##", "##....##", "##....##", "##....##", "##....##", "##....##", "", "", ""},
	{"", "", "", "", "##....##", "##....##", "##....##", "##....##", "##....##", "##....##", ".#######", "......##", "......##", ".######."},
}

// blockLetters are the letters in 7 rows of whole cells, each pixel two columns wide.
var blockLetters = [][]string{
	{"", "", ".###", "##..", "..##", "###.", ""},
	{"", "", "####.", "#.#.#", "#.#.#", "#.#.#", ""},
	{"@", "", "#", "#", "#", "#", ""},
	{".#.", ".#.", "###", ".#.", ".#.", "..#", ""},
	{"#...", "#...", "###.", "#..#", "#..#", "#..#", ""},
	{"", "", "#..#", "#..#", ".###", "...#", "###."},
}

// thinLetters are the letters in light strokes, 4 rows; • is the ember spark.
var thinLetters = [][]string{
	{"   ", "╭──", "╰─╮", "──╯"},
	{"     ", "╭─┬─╮", "│ │ │", "│ │ │"},
	{"•", "│", "│", "│"},
	{" │ ", "─┼─", " │ ", " ╰─"},
	{"│  ", "├─╮", "│ │", "│ │"},
	{"   ", "│ │", "╰─┤", "╶─╯"},
}

// wordmarkGlyphs is the wordmark in style st as rows of cells, letters two columns apart (one in
// the thin style).
func wordmarkGlyphs(st markStyle) [][]markCell {
	var out [][]markCell
	for i := range halfLetters {
		g, gap := halfGlyph(halfLetters[i]), 2
		switch st {
		case markBlock:
			g = blockGlyph(blockLetters[i])
		case markThin:
			g, gap = thinGlyph(thinLetters[i]), 1
		case markDotted:
			g = dotGlyph(halfLetters[i])
		}
		if out == nil {
			out = make([][]markCell, len(g))
		} else {
			for r := range out {
				out[r] = append(out[r], make([]markCell, gap)...)
			}
		}
		w := 0
		for _, r := range g {
			w = max(w, len(r))
		}
		for r := range out {
			out[r] = append(out[r], g[r]...)
			out[r] = append(out[r], make([]markCell, w-len(g[r]))...)
		}
	}
	return out
}

func halfGlyph(px []string) [][]markCell {
	w := 0
	for _, r := range px {
		w = max(w, len(r))
	}
	at := func(x, y int) (bool, bool) {
		if y >= len(px) || x >= len(px[y]) {
			return false, false
		}
		c := px[y][x]
		return c == '#' || c == '@', c == '@'
	}
	out := make([][]markCell, len(px)/2)
	for r := range out {
		out[r] = make([]markCell, w)
		for x := range w {
			top, te := at(x, 2*r)
			bot, be := at(x, 2*r+1)
			c := markCell{ember: te || be}
			switch {
			case top && bot:
				c.kind = 1
			case top:
				c.kind = 2
			case bot:
				c.kind = 3
			}
			out[r][x] = c
		}
	}
	return out
}

// dotGlyph draws the square pixels as dots on a checker, two pixel rows a cell: the top one as
// ▘, the bottom one as ▗, both as ▚, so the letters read as a dot-matrix.
func dotGlyph(px []string) [][]markCell {
	g := halfGlyph(px)
	for _, r := range g {
		for x, c := range r {
			switch c.kind {
			case 1:
				r[x] = markCell{r: '▚', kind: 4, ember: c.ember}
			case 2:
				r[x] = markCell{r: '▘', kind: 4, ember: c.ember}
			case 3:
				r[x] = markCell{r: '▗', kind: 4, ember: c.ember}
			}
		}
	}
	return g
}

// dotHash is a fixed value in [0, 1) for cell x, y: which dots light first, where sparks sit.
func dotHash(x, y int) float64 {
	h := uint32(x)*374761393 + uint32(y)*668265263 //nolint:gosec // a hash: wrapping is intended
	h = (h ^ h>>13) * 1274126177
	return float64(h^h>>16) / float64(1<<32)
}

func blockGlyph(px []string) [][]markCell {
	out := make([][]markCell, len(px))
	for y, r := range px {
		for _, c := range r {
			k := 0
			if c == '#' || c == '@' {
				k = 1
			}
			out[y] = append(out[y], markCell{kind: k, ember: c == '@'}, markCell{kind: k, ember: c == '@'})
		}
	}
	return out
}

func thinGlyph(rows []string) [][]markCell {
	out := make([][]markCell, len(rows))
	for y, r := range rows {
		for _, c := range r {
			if c == ' ' {
				out[y] = append(out[y], markCell{})
				continue
			}
			out[y] = append(out[y], markCell{r: c, kind: 4, ember: c == '•'})
		}
	}
	return out
}

// markSteel is the wordmark's steel: #b4b4bb on a dark terminal, #52525a on a light one.
func markSteel(t kit.Theme) color.Color {
	if t.Dark() {
		return kit.MarkSteel
	}
	return lipgloss.Color("#52525a")
}

// markScene is one frame of the wordmark: ph the field's drift, fade the field's strength, rise
// the letters' light and glow the spark's.
type markScene struct {
	style                markStyle
	ph, fade, rise, glow float64
}

// wordmarkField is the scene as w×h rows: on a dark terminal the dithered steel field, on a light
// one the terminal's own background, and the wordmark centered in the rows from top down (top < 0:
// the whole screen). Under wordmarkMinW columns, or without Unicode, the name is plain bold.
func wordmarkField(t kit.Theme, sc markScene, w, h, top int) []string {
	field := t.Dark() && !t.Plain && len(t.Ramp) > 0
	cold := lipgloss.Color("#e4e4e7")
	if field {
		cold = t.Ramp[len(t.Ramp)-1]
	}
	if top < 0 {
		top = 0
	}
	var glyphs [][]markCell
	if w >= wordmarkMinW && t.G.Unicode && !t.Plain {
		glyphs = wordmarkGlyphs(sc.style)
	} else {
		glyphs = [][]markCell{{}}
		for _, r := range "smithy" {
			glyphs[0] = append(glyphs[0], markCell{r: r, kind: 5})
		}
	}
	gw := len(glyphs[0])
	gx, gy := (w-gw)/2, top+max(0, (h-top-len(glyphs))/2)
	if h-top < len(glyphs) {
		gy = h
	}
	cx, cy := w/2, gy+len(glyphs)/2
	fieldAtPx := func(x, y int) color.Color {
		if !field {
			return nil
		}
		dx, dy := float64(x-cx)/float64(w), float64(y-2*cy)/float64(2*h)
		near := kit.Clamp01(math.Hypot(dx, dy) * 4)
		v := fieldAt(x, y/2, sc.ph) * 0.45 * sc.fade * (0.25 + 0.75*near)
		return kit.Dpick(t.Ramp, kit.Clamp01(v), x, y)
	}
	steel := mix(cold, markSteel(t), sc.rise)
	ember := mix(cold, kit.MarkEmber(t), sc.glow)
	style := func(fg, bg color.Color) lipgloss.Style {
		s := lipgloss.NewStyle()
		if fg != nil && !t.Plain {
			s = s.Foreground(fg)
		}
		if bg != nil {
			s = s.Background(bg)
		}
		return s
	}
	// Render is pure, and a frame repeats a handful of (fg, bg, glyph) combinations across
	// thousands of cells, so each combination is rendered once per frame.
	type cell struct {
		fg, bg color.Color
		s      string
		bold   bool
	}
	seen := make(map[cell]string)
	paint := func(fg, bg color.Color, s string, bold bool) string {
		k := cell{fg, bg, s, bold}
		if v, ok := seen[k]; ok {
			return v
		}
		st := style(fg, bg)
		if bold {
			st = st.Bold(true)
		}
		v := st.Render(s)
		seen[k] = v
		return v
	}
	rows := make([]string, h)
	for row := range rows {
		var b strings.Builder
		for x := range w {
			tp, bt := fieldAtPx(x, 2*row), fieldAtPx(x, 2*row+1)
			var c markCell
			if gr, gc := row-gy, x-gx; gr >= 0 && gr < len(glyphs) && gc >= 0 && gc < gw {
				c = glyphs[gr][gc]
			}
			fg := steel
			if c.ember {
				fg = ember
			}
			if sc.style == markDotted && glyphs[0][0].kind != 5 {
				gr, gc := row-gy, x-gx
				in := gr >= -1 && gr <= len(glyphs) && gc >= -2 && gc < gw+2
				switch {
				case c.kind == 4 && dotHash(x, row) >= sc.rise:
					c = markCell{}
				case c.kind == 4 && !c.ember && dotHash(x+7, row) < 0.06:
					fg = mix(steel, kit.MarkEmber(t), 0.35+0.65*sc.glow)
				case c.kind == 0 && in && dotHash(x, row+11) < 0.05*sc.glow:
					c, fg = markCell{r: '·', kind: 4}, ember
				}
			}
			switch c.kind {
			case 0:
				if field {
					b.WriteString(paint(tp, bt, "▀", false))
				} else {
					b.WriteByte(' ')
				}
			case 1:
				b.WriteString(paint(fg, nil, "█", false))
			case 2:
				b.WriteString(paint(fg, bt, "▀", false))
			case 3:
				b.WriteString(paint(fg, tp, "▄", false))
			case 4:
				b.WriteString(paint(fg, bt, string(c.r), false))
			default:
				b.WriteString(paint(fg, bt, string(c.r), true))
			}
		}
		rows[row] = b.String()
	}
	return rows
}

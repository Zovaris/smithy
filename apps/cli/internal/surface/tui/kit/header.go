package kit

import (
	"image/color"
	"math"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// fps is the frame rate while the splash, the shimmer, the cap meter or a running item move; at rest no frames run.
const Fps = 15

// breathSecs is one slow in-and-out of a running pill's dot.
const BreathSecs = 2.0

// WordB is the name under the splash anvil: plain bold letters, unspaced, so it reads in any font.
var WordB = []string{"smithy"}

// anvilBody is the brand mark's outline (mark-dark.svg) in its 16×16 grid: a broad face tapering
// to the horn, a short thick waist and a wide foot. The billet rests on the face, x 7–12, y 2–4.
var anvilBody = [][2]float64{{0, 4}, {16, 4}, {16, 8}, {13.5, 8}, {12, 9.5}, {12, 11.5}, {13.5, 12.5}, {15, 12.5},
	{15, 15}, {3, 15}, {3, 12.5}, {4.5, 12.5}, {6, 11.5}, {6, 9.5}, {4.6, 8}, {0, 4.8}}

// Sprite is a mark in quarter-cell pixels: two per text column and two per text row, so a slope
// draws with quarter blocks instead of whole-cell steps.
type Sprite struct{ mask []string }

// Anvil is the mark n× its base size: 24 columns by 10 rows, the billet in whole rows on the face.
func Anvil(n int) Sprite {
	if n < 1 {
		n = 1
	}
	cols := 24 * n
	billet := max(1, int(math.Round(1.5*float64(n))))
	body := int(math.Round(8.25 * float64(n)))
	w, h := 2*cols, 2*(billet+body)
	m := make([]string, h)
	for y := range h {
		var v float64
		if fy := float64(y) + 0.5; fy < float64(2*billet) {
			v = 2 + 2*fy/float64(2*billet)
		} else {
			v = 4 + 11*(fy-float64(2*billet))/float64(2*body)
		}
		b := make([]byte, w)
		for x := range w {
			u := 16 * (float64(x) + 0.5) / float64(w)
			switch {
			case v < 4 && u >= 7 && u <= 12:
				b[x] = '+'
			case v >= 4 && inside(anvilBody, u, v):
				b[x] = '#'
			default:
				b[x] = ' '
			}
		}
		m[y] = string(b)
	}
	return Sprite{m}
}

// inside reports whether u, v lies in polygon p (even-odd rule).
func inside(p [][2]float64, u, v float64) bool {
	in := false
	for i, j := 0, len(p)-1; i < len(p); j, i = i, i+1 {
		a, b := p[i], p[j]
		if (a[1] > v) != (b[1] > v) && u < (b[0]-a[0])*(v-a[1])/(b[1]-a[1])+a[0] {
			in = !in
		}
	}
	return in
}

// W and H are the sprite's size in quarter-cell pixels.
func (s Sprite) W() int { return len(s.mask[0]) }
func (s Sprite) H() int { return len(s.mask) }

// Cols and Rows are the sprite's size in text cells.
func (s Sprite) Cols() int { return s.W() / 2 }
func (s Sprite) Rows() int { return s.H() / 2 }

func (s Sprite) On(x, y int) bool {
	return y >= 0 && y < s.H() && x >= 0 && x < s.W() && s.mask[y][x] != ' '
}

// Hot is a pixel of the billet.
func (s Sprite) Hot(x, y int) bool { return s.On(x, y) && s.mask[y][x] == '+' }

// MarkSteel is the anvil's flat steel, the brand mark's dark-mode tone: the dither ramp it stands
// on is dark in every theme and mode.
var MarkSteel color.Color = lipgloss.Color("#b4b4bb")

// MarkEmber is the billet's brand ember, #f2762e on a dark terminal and #c2410c on a light one,
// whatever the theme's accent.
func MarkEmber(t Theme) color.Color {
	if t.Dark() {
		return lipgloss.Color("#f2762e")
	}
	return lipgloss.Color("#c2410c")
}

// Tone is a pixel's lit color: the billet in the brand ember, the anvil in steel.
func (s Sprite) Tone(t Theme, x, y int) color.Color {
	if s.Hot(x, y) {
		return MarkEmber(t)
	}
	return MarkSteel
}

// headBar is the one-row header the chat and the dashboard share: ◆ smithy, the version and the
// project on the left, a state pill and the clock in the corner. When the width runs short the
// pill goes first, then the left side is cut.
func (t Theme) HeadBar(w, gutter int, project string, pill func(bar lipgloss.Style) string, clock string) string {
	bar := lipgloss.NewStyle().Background(t.Raised)
	if t.Plain {
		bar = lipgloss.NewStyle()
	}
	p := strings.Repeat(" ", gutter)
	diamond := "*"
	if t.G.Unicode {
		diamond = "◆"
	}
	block := bar.Foreground(t.Accent).Render(diamond+" ") + bar.Foreground(t.Strong).Bold(true).Render("smithy")
	if !t.Plain && t.Accent != nil {
		block = lipgloss.NewStyle().Background(t.Accent).Foreground(t.Surface).Bold(true).Render(" " + diamond + " smithy ")
	}
	name := block
	if Version != "" {
		name += bar.Foreground(t.Muted).Render(" " + Version)
	}
	left := bar.Render(p) + name
	if project != "" {
		left += bar.Foreground(t.Dim).Render(" "+t.G.Dot+" ") + bar.Foreground(t.Muted).Render(project)
	}
	right := bar.Foreground(t.Text).Render(clock) + bar.Render(p)
	if !t.Plain && t.Overlay != nil {
		right = lipgloss.NewStyle().Background(t.Overlay).Foreground(t.Strong).Render(" "+clock+" ") + bar.Render(p)
	}
	if s := pill(bar); s != "" {
		if full := s + bar.Render(" ") + right; w-ansi.StringWidth(left)-ansi.StringWidth(full) >= 1 {
			right = full
		}
	}
	lw, rw := ansi.StringWidth(left), ansi.StringWidth(right)
	if w-lw-rw >= 1 {
		return left + bar.Render(strings.Repeat(" ", w-lw-rw)) + right
	}
	if room := w - rw - 1; room >= 8 {
		left = ansi.Truncate(left, room, "")
		return left + bar.Render(strings.Repeat(" ", w-ansi.StringWidth(left)-rw)) + right
	}
	return ansi.Truncate(left, w, "")
}

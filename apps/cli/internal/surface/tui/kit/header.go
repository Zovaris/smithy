package kit

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// fps is the frame rate while the splash, the shimmer, the cap meter or a running item move; at rest no frames run.
const Fps = 15

// breathSecs is one slow in-and-out of a running pill's dot.
const BreathSecs = 2.0

// WordB is the name under the splash anvil: plain bold letters, spaced to the mark's width, so it
// reads in any font where the box-drawing line art did not.
var WordB = []string{"s m i t h y"}

// anvilMark is the brand mark in square half-block pixels (6 text rows), drawn after the approved
// concept: wider than tall, a broad face tapering to the horn, a short thick waist, a wide foot,
// and the hot billet (+) resting on the face.
var anvilMark = []string{
	"          +++++++       ",
	"          +++++++       ",
	"########################",
	"  ######################",
	"    ####################",
	"       #################",
	"       ############     ",
	"        ##########      ",
	"      ##############    ",
	"    ##################  ",
	"    ##################  ",
	"                        ",
}

// Sprite is a pixel mark, two pixels per text row.
type Sprite struct{ mask []string }

// Anvil is the mark at n× its pixel grid.
func Anvil(n int) Sprite {
	if n < 1 {
		n = 1
	}
	var m []string
	for _, r := range anvilMark {
		var b strings.Builder
		for _, c := range r {
			b.WriteString(strings.Repeat(string(c), n))
		}
		for range n {
			m = append(m, b.String())
		}
	}
	return Sprite{m}
}

func (s Sprite) W() int { return len(s.mask[0]) }
func (s Sprite) H() int { return len(s.mask) }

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

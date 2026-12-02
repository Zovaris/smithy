package kit

import (
	"image/color"
	"math/rand/v2"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// fps is the frame rate while sparks, the shimmer, the cap meter or a running item move; at rest no frames run.
const Fps = 15

// breathSecs is one slow in-and-out of a running pill's dot.
const BreathSecs = 2.0

// wordB is the Calvin S name.
var WordB = []string{
	"╔═╗╔╦╗╦╔╦╗╦ ╦╦ ╦",
	"╚═╗║║║║ ║ ╠═╣╚╦╝",
	"╚═╝╩ ╩╩ ╩ ╩ ╩ ╩ ",
}

const (
	bandHalf  = 3
	sweepSecs = 2.5
	gravity   = 55.0
)

// flameBig is the 30×14-pixel forge flame (7 text rows of half blocks): two rows of headroom for
// embers, a teardrop body with a side lick on the left, and one inner tongue (+) drawn bright.
var flameBig = []string{
	"                              ",
	"                              ",
	"               #              ",
	"              ##              ",
	"             ###              ",
	"            #####             ",
	"        #   #####             ",
	"        ## #######            ",
	"       ###########            ",
	"       #####++####            ",
	"       ####++++###            ",
	"       ####++++###            ",
	"        ###++++##             ",
	"          #####               ",
}

// Sprite is the header flame in pixels (two per text row) and where embers fly from.
type Sprite struct {
	mask  []string
	FaceY int // the flame tip's row, where embers start
	hitX  float64
}

var BigPlate = Sprite{flameBig, 2, 15}

func (s Sprite) W() int { return len(s.mask[0]) }
func (s Sprite) H() int { return len(s.mask) }

func (s Sprite) On(x, y int) bool {
	return y >= 0 && y < s.H() && x >= 0 && x < s.W() && s.mask[y][x] != ' '
}

// Hot is a pixel of the inner tongue.
func (s Sprite) Hot(x, y int) bool { return s.On(x, y) && s.mask[y][x] == '+' }

// Tone is a flame pixel's color: the accent, the tongue in the strong text tone so it stays clear
// with 16 colours too.
func (s Sprite) Tone(t Theme, x, y int) color.Color {
	if s.Hot(x, y) {
		return t.Strong
	}
	return t.Accent
}

type Spark struct{ X, Y, vx, vy, Age, Life float64 }

// fx is the header's motion: embers off the flame and the name's shimmer.
type fx struct {
	rng     *rand.Rand
	Sparks  []Spark
	shimmer bool
	band    float64
	bandW   int
	maxW    float64
	maxH    float64
}

func NewFX(seed uint64) *fx {
	return &fx{rng: rand.New(rand.NewPCG(seed, seed^0x5eed))}
}

// strike throws n embers up from the flame's tip and starts a shimmer pass over the name.
func (f *fx) Strike(s Sprite, n, nameW int) {
	f.maxW, f.maxH = float64(s.W()), float64(s.H())
	for i := 0; i < n; i++ {
		f.Sparks = append(f.Sparks, Spark{
			X: s.hitX + f.rng.Float64()*4 - 2, Y: float64(s.FaceY) - 0.5,
			vx: (f.rng.Float64()*2 - 1) * 22, vy: -9 - f.rng.Float64()*13,
			Life: 0.55 + f.rng.Float64()*0.6,
		})
	}
	if !f.shimmer {
		f.shimmer, f.band, f.bandW = true, -bandHalf, nameW
	}
}

func (f *fx) Step() {
	dt := 1.0 / Fps
	live := f.Sparks[:0]
	for _, s := range f.Sparks {
		s.vy += gravity * dt
		s.X += s.vx * dt
		s.Y += s.vy * dt
		s.Age += dt
		if s.Age < s.Life && s.X >= 0 && s.X < f.maxW && s.Y < f.maxH {
			live = append(live, s)
		}
	}
	f.Sparks = live
	if f.shimmer {
		f.band += float64(f.bandW+2*bandHalf) / (sweepSecs * Fps)
		if f.band > float64(f.bandW+bandHalf) {
			f.shimmer = false
		}
	}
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

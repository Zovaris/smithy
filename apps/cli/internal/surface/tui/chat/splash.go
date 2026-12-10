package chat

import (
	"image/color"
	"math"
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
)

// splashLen is the entry animation's length in frames: 12 at 15 fps, 800 ms.
const splashLen = 12

// splashMinW and splashMinH are the smallest screen the splash plays on.
const (
	splashMinW = 80
	splashMinH = 24
)

// splashMsg advances the entry animation one frame.
type splashMsg struct{}

func splashTick() tea.Cmd {
	return tick(time.Second/kit.Fps, func(time.Time) tea.Msg { return splashMsg{} })
}

// splashWanted reports whether the entry animation may play: on a terminal with color and
// motion, and ui.splash not false.
func splashWanted(tty bool, noColor, reduceEnv, setting, reduceSetting string) bool {
	return tty && noColor == "" && reduceEnv == "" && setting != "false" && reduceSetting != "true"
}

func isTTY(f *os.File) bool {
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// startSplash precomputes the frames for the first screen size, once per chat; too small a
// screen skips it.
func (m *chatView) startSplash() tea.Cmd {
	if !m.splashOn {
		return nil
	}
	m.splashOn = false
	if m.width < splashMinW || m.height < splashMinH || m.th.Plain || m.th.Ramp == nil || !m.th.G.Unicode {
		return nil
	}
	m.splash = splashFrames(m.th, m.width, m.height)
	return splashTick()
}

// markScale is the anvil's size for a w×h screen: its 16-pixel grid doubled on a large one.
func markScale(w, h int) int {
	if w >= 100 && h >= 36 {
		return 2
	}
	return 1
}

// anvilScene is the anvil s with its top left at quarter-cell pixel ax, ay (two per column and two
// per text row) over the
// dither field at phase ph: fade scales the field, rise the anvil's light and glow the billet's heat.
type anvilScene struct {
	s                    kit.Sprite
	ax, ay               int
	ph, fade, rise, glow float64
}

// anvilField draws the scene as w×h half-block rows: the anvil in steel dithered up out of the
// ramp while it rises, its billet cold until it glows ember, the field darkened around it. The
// splash and the welcome both draw it.
func anvilField(t kit.Theme, sc anvilScene, w, h int) []string {
	return anvilRows(t, sc, w, h, nil)
}

// markPixel is the color of the mark's pixel lx, ly: solid in every frame (no dither inside the
// mark), the anvil warming from the field's cold to steel and the billet from muted to ember.
func markPixel(t kit.Theme, sc anvilScene, lx, ly int) color.Color {
	cold := t.Ramp[len(t.Ramp)-1]
	if sc.s.Hot(lx, ly) {
		if sc.glow > 0 {
			return mix(t.Muted, kit.MarkEmber(t), sc.glow)
		}
		return mix(cold, t.Muted, sc.rise)
	}
	return mix(cold, sc.s.Tone(t, lx, ly), sc.rise)
}

// mix is a blended a→b at f in 0..1.
func mix(a, b color.Color, f float64) color.Color {
	f = kit.Clamp01(f)
	ar, ag, ab, _ := a.RGBA()
	br, bg, bb, _ := b.RGBA()
	l := func(p, q uint32) uint8 { return uint8((float64(p>>8)*(1-f) + float64(q>>8)*f) + 0.5) }
	return color.RGBA{l(ar, br), l(ag, bg), l(ab, bb), 255}
}

// quads is the quarter block for the lit quarters of a cell: bit 1 top left, 2 top right, 4
// bottom left, 8 bottom right.
var quads = []rune(" ▘▝▀▖▌▞▛▗▚▐▜▄▙▟█")

// anvilRows is anvilField with cell, when set, drawing over a cell given the pixel colors below it.
// The field is half-block pixels; a cell the mark touches is a quarter block in the mark's color
// over the field, so the horn's slope steps by quarter cells.
func anvilRows(t kit.Theme, sc anvilScene, w, h int, cell func(x, row int, bot color.Color) (string, bool)) []string {
	s := sc.s
	cx, cy := sc.ax/2+s.Cols()/2, sc.ay+s.H()/2
	field := func(x, y int) color.Color {
		dx, dy := float64(x-cx)/float64(w), float64(y-cy)/float64(2*h)
		near := kit.Clamp01(math.Hypot(dx, dy) * 4)
		v := fieldAt(x, y/2, sc.ph) * 0.45 * sc.fade * (0.25 + 0.75*near)
		return kit.Dpick(t.Ramp, kit.Clamp01(v), x, y)
	}
	mark := func(fx, fy int) (color.Color, bool) {
		lx, ly := fx-sc.ax, fy-sc.ay
		if sc.rise <= 0 || !s.On(lx, ly) {
			return nil, false
		}
		return markPixel(t, sc, lx, ly), true
	}
	rows := make([]string, h)
	for row := range rows {
		var b strings.Builder
		for x := 0; x < w; x++ {
			top, bot := field(x, row*2), field(x, row*2+1)
			if cell != nil {
				if c, ok := cell(x, row, bot); ok {
					b.WriteString(c)
					continue
				}
			}
			var fg color.Color
			bits := 0
			for q := range 4 {
				if c, ok := mark(2*x+q%2, 2*row+q/2); ok {
					if fg == nil {
						fg = c
					}
					bits |= 1 << q
				}
			}
			switch {
			case bits == 0:
				b.WriteString(lipgloss.NewStyle().Foreground(top).Background(bot).Render("▀"))
			case bits == 15:
				b.WriteString(lipgloss.NewStyle().Foreground(fg).Render("█"))
			default:
				bg := bot
				if bits&12 == 12 {
					bg = top
				}
				b.WriteString(lipgloss.NewStyle().Foreground(fg).Background(bg).Render(string(quads[bits])))
			}
		}
		rows[row] = b.String()
	}
	return rows
}

// splashFrames is the entry animation: the welcome's steel field (fieldAt) fades in, the anvil
// rises out of it, the name settles below and the billet glows ember, then the settled frame holds
// for the last third. Each frame is a full screen.
func splashFrames(t kit.Theme, w, h int) []string {
	s := kit.Anvil(markScale(w, h))
	block := s.Rows() + 1 + len(kit.WordB)
	ax, ay := (w-s.Cols())/2*2, max(0, (h-block)/2)*2
	nameY := ay/2 + s.Rows() + 1
	nameW := len([]rune(kit.WordB[0]))
	nx := (w - nameW) / 2
	out := make([]string, splashLen)
	for k := range out {
		sc := anvilScene{s: s, ax: ax, ay: ay, ph: float64(k) / 12,
			fade: min(1, float64(k+1)/4), rise: kit.Clamp01(float64(k-1) / 3), glow: kit.Clamp01(float64(k-4) / 3)}
		name := func(x, row int, bot color.Color) (string, bool) {
			if k < 4 || row < nameY || row >= nameY+len(kit.WordB) || x < nx || x >= nx+nameW {
				return "", false
			}
			r := []rune(kit.WordB[row-nameY])[x-nx]
			return lipgloss.NewStyle().Foreground(kit.MarkSteel).Background(bot).Bold(true).Render(string(r)), true
		}
		out[k] = strings.Join(anvilRows(t, sc, w, h, name), "\n")
	}
	return out
}

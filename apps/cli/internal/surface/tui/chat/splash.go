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

// markScene is the brand mark, p pixels square, with its top left at pixel ax, ay (two pixels
// per text row) over the dither field at phase ph: fade scales the field, grow the dots.
type markScene struct {
	p, ax, ay      int
	ph, fade, grow float64
}

// dotGrow is how far one dot has grown at scene growth g: the bottom-left dot starts first,
// the top-right one halfway through.
func dotGrow(g float64, col, row int) float64 {
	return kit.Clamp01((g - 0.5*kit.MarkOrder(col, row)) / 0.5)
}

// markField draws the scene as w×h half-block rows: the dots in steel gray with the
// bottom-left 2×2 in the accent, each dithered up out of the ramp while it grows, and the field
// darkened around the mark. The splash and the welcome both draw it.
func markField(t kit.Theme, sc markScene, w, h int) []string {
	return markRows(t, sc, w, h, nil)
}

// markRows is markField with cell, when set, drawing over a cell given the pixel colors below it.
func markRows(t kit.Theme, sc markScene, w, h int, cell func(x, row int, bot color.Color) (string, bool)) []string {
	grow := func(c, r int) float64 { return dotGrow(sc.grow, c, r) }
	cx, cy := sc.ax+sc.p/2, sc.ay+sc.p/2
	px := func(x, y int) color.Color {
		if c, r, ok := kit.MarkAt(sc.p, x-sc.ax, y-sc.ay, grow); ok {
			tone := kit.MarkSteel
			if kit.MarkHot(c, r) {
				tone = t.Accent
			}
			if g := grow(c, r); g < 1 {
				return kit.Dpick([]color.Color{t.Ramp[len(t.Ramp)-1], tone}, g, x, y)
			}
			return tone
		}
		dx, dy := float64(x-cx)/float64(w), float64(y-cy)/float64(2*h)
		near := kit.Clamp01(math.Hypot(dx, dy) * 4)
		v := fieldAt(x, y/2, sc.ph) * 0.45 * sc.fade * (0.25 + 0.75*near)
		return kit.Dpick(t.Ramp, kit.Clamp01(v), x, y)
	}
	rows := make([]string, h)
	for row := range rows {
		var b strings.Builder
		for x := 0; x < w; x++ {
			top, bot := px(x, row*2), px(x, row*2+1)
			if cell != nil {
				if c, ok := cell(x, row, bot); ok {
					b.WriteString(c)
					continue
				}
			}
			b.WriteString(lipgloss.NewStyle().Foreground(top).Background(bot).Render("▀"))
		}
		rows[row] = b.String()
	}
	return rows
}

// splashFrames is the entry animation: the welcome's steel field (fieldAt) fades in, the mark's
// dots grow in from the bottom-left accent to the top right, and the name settles below in
// the mark's steel, which reads on the dark field in light themes too. Each
// frame is a full screen.
func splashFrames(t kit.Theme, w, h int) []string {
	p := kit.MarkSize(w, h-len(kit.WordB)-4)
	markH := (p + 1) / 2
	top := max(0, (h-markH-1-len(kit.WordB))/2)
	nameY := top + markH + 1
	nameW := len([]rune(kit.WordB[0]))
	nx := (w - nameW) / 2
	out := make([]string, splashLen)
	for k := range out {
		sc := markScene{p: p, ax: (w - p) / 2, ay: top * 2, ph: float64(k) / 12,
			fade: min(1, float64(k+1)/5), grow: kit.Clamp01(float64(k-1) / 8)}
		name := func(x, row int, bot color.Color) (string, bool) {
			if k < 8 || row < nameY || row >= nameY+len(kit.WordB) || x < nx || x >= nx+nameW {
				return "", false
			}
			r := []rune(kit.WordB[row-nameY])[x-nx]
			return lipgloss.NewStyle().Foreground(kit.MarkSteel).Background(bot).Bold(true).Render(string(r)), true
		}
		out[k] = strings.Join(markRows(t, sc, w, h, name), "\n")
	}
	return out
}

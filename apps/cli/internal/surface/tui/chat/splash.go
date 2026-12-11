package chat

import (
	"image/color"
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
)

// splashLen is the entry animation's length in frames: 12 at 15 fps, 800 ms.
const splashLen = 12

// splashMinW and splashMinH are the smallest screen the splash plays on.
const (
	splashMinW = wordmarkMinW
	splashMinH = 16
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

// mix is a blended a→b at f in 0..1.
func mix(a, b color.Color, f float64) color.Color {
	f = kit.Clamp01(f)
	ar, ag, ab, _ := a.RGBA()
	br, bg, bb, _ := b.RGBA()
	l := func(p, q uint32) uint8 { return uint8((float64(p>>8)*(1-f) + float64(q>>8)*f) + 0.5) }
	return color.RGBA{l(ar, br), l(ag, bg), l(ab, bb), 255}
}

// splashFrames is the entry animation: the field fades in, the wordmark brightens to steel, then
// the ember spark lights, and the settled frame holds for the last half. Each frame is a full screen.
func splashFrames(t kit.Theme, w, h int) []string {
	out := make([]string, splashLen)
	for k := range out {
		sc := markScene{style: wordmarkStyle, ph: float64(k) / 12, fade: min(1, float64(k+1)/3),
			rise: kit.Clamp01(float64(k) / 3), glow: kit.Clamp01(float64(k-2) / 3)}
		out[k] = strings.Join(wordmarkField(t, sc, w, h, -1), "\n")
	}
	return out
}

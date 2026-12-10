package chat

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
)

func splashChat() chatView {
	m := newChatView(nil, "http://127.0.0.1:7477", kit.NewTheme(true, colorprofile.TrueColor, true))
	m.splashOn = true
	return m
}

func TestSplashIsShortPrecomputedDitherAndAnvil(t *testing.T) {
	t.Parallel()
	th := kit.NewTheme(true, colorprofile.TrueColor, true)
	frames := splashFrames(th, 120, 32)
	if d := time.Duration(len(frames)) * time.Second / kit.Fps; d < 600*time.Millisecond || d > 900*time.Millisecond {
		t.Fatalf("splash lasts %v, want 600–900ms", d)
	}
	seen := map[string]bool{}
	for i, f := range frames {
		rows := strings.Split(f, "\n")
		if len(rows) != 32 {
			t.Fatalf("frame %d is %d rows", i, len(rows))
		}
		for _, r := range rows {
			if ansi.StringWidth(r) > 120 {
				t.Fatalf("frame %d row too wide", i)
			}
		}
		seen[f] = true
	}
	if len(seen) < len(frames)-1 {
		t.Fatal("frames repeat: nothing moves")
	}
	if last := ansi.Strip(frames[len(frames)-1]); !strings.Contains(last, strings.TrimRight(kit.WordB[0], " ")) || !strings.ContainsAny(last, "▀▄█") || !strings.Contains(frames[len(frames)-1], rgb(kit.MarkEmber(th))) {
		t.Fatalf("last frame lacks the anvil and name:\n%s", last)
	}
}

func TestSplashPlaysOnOpenThenStops(t *testing.T) {
	t.Parallel()
	m := splashChat()
	m = chatStep(m, tea.WindowSizeMsg{Width: 120, Height: 32})
	if m.splash == nil {
		t.Fatal("no splash on open")
	}
	n := len(m.splash)
	for i := 0; i < n+2; i++ {
		var cmd tea.Cmd
		var next tea.Model
		next, cmd = m.Update(splashMsg{})
		m = next.(chatView)
		if m.splash == nil {
			if cmd != nil {
				t.Fatal("the splash keeps ticking after it ends")
			}
			break
		}
	}
	if m.splash != nil {
		t.Fatal("the splash never ends")
	}
	if !strings.Contains(screen(m), "smithy") || strings.Contains(screen(m), "▀▀▀▀▀▀▀▀▀▀") {
		t.Fatal("chat not shown after the splash")
	}
}

func TestAnyKeySkipsSplashWithoutTyping(t *testing.T) {
	t.Parallel()
	m := splashChat()
	m = chatStep(m, tea.WindowSizeMsg{Width: 120, Height: 32})
	m = chatStep(m, tea.KeyPressMsg{Code: 'x', Text: "x"})
	if m.splash != nil || m.input.Value() != "" {
		t.Fatalf("key did not just skip: splash %v input %q", m.splash != nil, m.input.Value())
	}
}

func TestSplashSkippedWhenNarrowOrOff(t *testing.T) {
	t.Parallel()
	m := splashChat()
	m = chatStep(m, tea.WindowSizeMsg{Width: 70, Height: 32})
	if m.splash != nil {
		t.Fatal("splash in a narrow terminal")
	}
	m = splashChat()
	m.splashOn = false
	if m = chatStep(m, tea.WindowSizeMsg{Width: 120, Height: 32}); m.splash != nil {
		t.Fatal("splash while off")
	}
	m = splashChat()
	m = chatStep(m, tea.WindowSizeMsg{Width: 120, Height: 32})
	m = chatStep(m, tea.WindowSizeMsg{Width: 130, Height: 32})
	m.splash = nil
	if m = chatStep(m, tea.WindowSizeMsg{Width: 140, Height: 40}); m.splash != nil {
		t.Fatal("splash replays on resize")
	}
}

func TestSplashWantedOnlyOnAColorTTYWithMotionAndSetting(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		tty               bool
		noColor, reduce   string
		setting, motionCf string
		want              bool
	}{
		{true, "", "", "true", "false", true},
		{false, "", "", "true", "false", false},
		{true, "1", "", "true", "false", false},
		{true, "", "1", "true", "false", false},
		{true, "", "", "false", "false", false},
		{true, "", "", "true", "true", false},
	} {
		if got := splashWanted(c.tty, c.noColor, c.reduce, c.setting, c.motionCf); got != c.want {
			t.Errorf("%+v: got %v", c, got)
		}
	}
}

func TestFirstRunWelcomeReplacesTheSplash(t *testing.T) {
	t.Parallel()
	m := splashChat()
	m = chatStep(m, tea.WindowSizeMsg{Width: 120, Height: 32})
	m.openWelcome()
	if m.splash != nil {
		t.Fatal("the splash still plays over the first-run welcome")
	}
}

func TestSplashAndWelcomeShareOneDitherField(t *testing.T) {
	t.Parallel()
	if fieldAt(10, 4, 0) != fieldAt(10, 4, 0) || fieldAt(10, 4, 0) == fieldAt(10, 4, 1) {
		t.Fatal("fieldAt is not a drifting function of the phase")
	}
}

func TestSettledSplashBilletIsBrandEmberInEveryTheme(t *testing.T) {
	t.Parallel()
	for _, dark := range []bool{true, false} {
		for _, name := range kit.Themes {
			th := kit.NamedTheme(name, dark, colorprofile.TrueColor, true)
			for _, sz := range [][2]int{{80, 24}, {160, 45}} {
				last := splashFrames(th, sz[0], sz[1])[splashLen-1]
				if !strings.Contains(last, rgb(kit.MarkEmber(th))) {
					t.Fatalf("%s dark=%v %v: settled billet is not the brand ember", name, dark, sz)
				}
				if strings.Contains(last, rgb(th.Muted)) {
					t.Fatalf("%s dark=%v %v: settled billet still blends the cold tone", name, dark, sz)
				}
			}
		}
	}
	if rgb(kit.MarkEmber(kit.NamedTheme("frost", true, colorprofile.TrueColor, true))) != rgb(lipgloss.Color("#f2762e")) ||
		rgb(kit.MarkEmber(kit.NamedTheme("frost", false, colorprofile.TrueColor, true))) != rgb(lipgloss.Color("#c2410c")) {
		t.Fatal("the brand ember is #f2762e dark and #c2410c light, whatever the theme accent")
	}
}

func TestSplashMarkIsSolidInEveryFrame(t *testing.T) {
	t.Parallel()
	th := kit.NewTheme(true, colorprofile.TrueColor, true)
	s := kit.Anvil(1)
	for k := range splashLen {
		sc := anvilScene{s: s, ax: 10, ay: 4, rise: kit.Clamp01(float64(k-1) / 4), glow: kit.Clamp01(float64(k-6) / 4), fade: 1}
		hot, steel := map[string]bool{}, map[string]bool{}
		for y := 0; y < s.H(); y++ {
			for x := 0; x < s.W(); x++ {
				if !s.On(x, y) {
					continue
				}
				c := rgb(markPixel(th, sc, x, y))
				if s.Hot(x, y) {
					hot[c] = true
				} else {
					steel[c] = true
				}
			}
		}
		if len(hot) != 1 || len(steel) != 1 {
			t.Fatalf("frame %d dithers inside the mark: billet %v, anvil %v", k, hot, steel)
		}
	}
}

// rc4: the horn read as a coarse staircase, the billet as beige (the settled frame showed for one
// tick) and the name as tiny spaced letters. The settled anvil holds for several frames with a
// solid ember billet, the horn's slope uses quarter blocks, and the name is plain bold "smithy".
func TestSplashSettlesOnASmoothHornAnEmberBilletAndABoldName(t *testing.T) {
	t.Parallel()
	for _, dark := range []bool{true, false} {
		th := kit.NewTheme(dark, colorprofile.TrueColor, true)
		for _, sz := range [][2]int{{80, 24}, {160, 45}, {220, 60}} {
			frames := splashFrames(th, sz[0], sz[1])
			last := frames[len(frames)-1]
			plain := ansi.Strip(last)
			if !strings.ContainsAny(plain, "▖▗▘▝▚▞▙▛▜▟") {
				t.Errorf("dark=%v %v: the horn has no quarter-block slope", dark, sz)
			}
			if !strings.Contains(plain, "smithy") || strings.Contains(plain, "s m i") {
				t.Errorf("dark=%v %v: the name is not plain bold smithy", dark, sz)
			}
			held := 0
			for k := len(frames) - 1; k >= 0 && strings.Contains(frames[k], rgb(kit.MarkEmber(th))) && !strings.Contains(frames[k], rgb(th.Muted)); k-- {
				held++
			}
			if held < 4 {
				t.Errorf("dark=%v %v: the settled ember billet holds %d frames, want ≥ 4", dark, sz, held)
			}
		}
	}
}

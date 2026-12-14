package chat

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

func chillScene() chatView {
	m := newChatTest(0)
	m.width, m.height = 100, 30
	m.current = "s-1"
	m.sessions = []chatSession{
		{id: "s-1", title: "fix the login", dir: "/tmp/acme/web", state: "running", turn: time.Now().Add(-75 * time.Second)},
		{id: "s-2", title: "docs pass", dir: "/tmp/acme/web", state: "running", turn: time.Now()},
	}
	m = typeIn(m, "/chill")
	return chatStep(m, ckey("enter"))
}

func TestChillOpensAFullScreenSceneWithAQuietStatus(t *testing.T) {
	t.Parallel()
	for _, sc := range []int{0} {
		m := chillScene()
		if m.chill == nil {
			t.Fatalf("scene %d: /chill did not open", sc)
		}
		for range 20 {
			m = chatStep(m, chillMsg{gen: m.chill.gen})
		}
		rows := strings.Split(m.View().Content, "\n")
		if len(rows) != m.height {
			t.Fatalf("scene %d: %d rows", sc, len(rows))
		}
		for i, r := range rows {
			if ansi.StringWidth(r) > m.width {
				t.Fatalf("scene %d: row %d is %d wide", sc, i, ansi.StringWidth(r))
			}
		}
		last := ansi.Strip(rows[len(rows)-1])
		for _, want := range []string{"1m 15s", "2 running", "esc leave"} {
			if !strings.Contains(last, want) {
				t.Fatalf("scene %d: status %q lacks %q", sc, last, want)
			}
		}
		if strings.Contains(last, " tok") { // " tok": the verb may be "stoking"
			t.Fatalf("scene %d: status %q shows tokens before any are known", sc, last)
		}
	}
}

func TestChillTicksAtTwelveFramesASecondOrLess(t *testing.T) {
	t.Parallel()
	if chillEvery < time.Second/12 {
		t.Fatalf("chill frame every %v: over 12 fps", chillEvery)
	}
	m := chillScene()
	g := m.chill.gen
	m = chatStep(m, ckey("esc"))
	if m.chill != nil {
		t.Fatal("esc did not leave /chill")
	}
	if _, cmd := m.Update(chillMsg{gen: g}); cmd != nil {
		t.Fatal("a stale chill tick keeps ticking after esc")
	}
}

func TestChillIgnoresStrayKeysAndUpOpensTheComposer(t *testing.T) {
	t.Parallel()
	m := chillScene()
	m = chatStep(m, ckey("x"))
	m = chatStep(m, ckey("q"))
	if m.chill == nil || m.input.Value() != "" {
		t.Fatal("a stray key left /chill or typed into the composer")
	}
	m = chatStep(m, ckey("up"))
	if !m.chill.compose {
		t.Fatal("up did not open the composer")
	}
	m = typeIn(m, "hi")
	if m.input.Value() != "hi" || !strings.Contains(screen(m), "hi") {
		t.Fatalf("the inline composer does not take text: %q", m.input.Value())
	}
	m = chatStep(m, ckey("esc"))
	if m.chill == nil || m.chill.compose {
		t.Fatal("esc in the composer should close it, not /chill")
	}
}

func TestChillShowsAsksWithTheirSessionAndFinishedCards(t *testing.T) {
	t.Parallel()
	m := chillScene()
	m.pending = []api.Decision{{ID: "d-1", Question: "Merge the PR?", Options: []string{"yes", "no"}, Session: "s-1"}}
	m.offerAsk()
	out := screen(m)
	if m.overlay != overlayAsk || !strings.Contains(out, "Merge the PR?") {
		t.Fatalf("no ask over /chill:\n%s", out)
	}
	m.overlay = overlayNone
	m.convs = map[string][]*chatMsg{"s-2": {{who: "claude", text: "Docs updated and pushed."}}}
	m.track("s-2", "done")
	out = screen(m)
	if !strings.Contains(out, "✓ docs pass") || !strings.Contains(out, "Docs updated and pushed.") || !strings.Contains(out, "┌") {
		t.Fatalf("no finished card:\n%s", out)
	}
}

func TestChillOutsideATurnSaysSo(t *testing.T) {
	t.Parallel()
	m := newChatTest(0)
	m.width, m.height = 100, 30
	m = chatStep(typeIn(m, "/chill"), ckey("enter"))
	if m.chill != nil {
		t.Fatal("/chill opened with nothing running")
	}
}

var _ = tea.KeyPressMsg{}

// The ask over /chill follows chill-tui.png: a bordered box, the state square and the question,
// Skip [Esc], then rows with the focused one marked ▌, descriptions on the right, Other… last.
func TestChillAskIsABorderedPanel(t *testing.T) {
	t.Parallel()
	m := chillScene()
	m.pending = []api.Decision{{ID: "ask:k1", Question: "Which database?", Options: []string{"pg — needs a server", "sqlite"}, Other: true, Session: "s-1"}}
	m.offerAsk()
	out := screen(m)
	for _, want := range []string{"┌", "┘", "■ Which database?", "Skip [Esc]", "▌ 1  pg", "needs a server", "2  sqlite", "3  Other…", "type an answer"} {
		if !strings.Contains(out, want) {
			t.Fatalf("chill ask lacks %q:\n%s", want, out)
		}
	}
}

// The big clock sits on a clear patch: no ember shows between its digits.
func TestChillClockKeepsEmbersOut(t *testing.T) {
	t.Parallel()
	m := chillScene()
	m.width, m.height = 160, 45
	m.chill.step(160, 44)
	m.chill.embers = nil
	for y := range 44 {
		for x := range 160 {
			m.chill.embers = append(m.chill.embers, ember{x: float64(x), y: float64(y), z: 0.9})
		}
	}
	rows := strings.Split(ansi.Strip(m.View().Content), "\n")
	at := -1
	for i, r := range rows {
		if strings.Contains(r, "██") {
			at = i
			break
		}
	}
	if at < 0 {
		t.Fatal("no block clock")
	}
	for _, r := range rows[at : at+5] {
		a, b := strings.Index(r, "█"), strings.LastIndex(r, "█")
		if mid := r[a:b]; strings.ContainsAny(mid, "*·.") {
			t.Fatalf("an ember shows inside the clock: %q\n%s", mid, strings.Join(rows, "\n"))
		}
	}
}

func TestChillStatusShowsTokensOnceKnown(t *testing.T) {
	t.Parallel()
	m := chillScene()
	m.turnOut = map[string]int64{m.current: 3800}
	if got := strings.Join(m.chillParts(), " · "); !strings.Contains(got, "3.8k tok") {
		t.Fatalf("status %q lacks the known tokens", got)
	}
}

package chat

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/daemon"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
	"github.com/charmbracelet/colorprofile"
)

func newChatTest(n int) chatView {
	m := newChatView(nil, "http://127.0.0.1:7477", kit.NewTheme(true, colorprofile.Ascii, false))
	m.width, m.height = 80, 20
	for i := range n {
		m.push(chatMsg{who: "daemon", text: fmt.Sprintf("message %d", i)})
	}
	return m
}

func chatStep(m chatView, msg tea.Msg) chatView {
	n, _ := m.Update(msg)
	return n.(chatView)
}

func TestChatInputPinnedFullscreen(t *testing.T) {
	t.Parallel()
	m := newChatTest(3)
	v := m.View()
	if !v.AltScreen {
		t.Fatal("chat is not fullscreen")
	}
	lines := strings.Split(v.Content, "\n")
	if len(lines) != m.height {
		t.Fatalf("got %d lines, want %d", len(lines), m.height)
	}
	if !strings.Contains(strings.Join(lines[len(lines)-6:], "\n"), "for commands") || !strings.Contains(lines[len(lines)-1], "enter send") {
		t.Fatalf("input and footer not pinned at the bottom:\n%s", v.Content)
	}
	if !strings.Contains(v.Content, "message 2") {
		t.Fatalf("latest message missing:\n%s", v.Content)
	}
}

func TestChatEnterAddsUserMessage(t *testing.T) {
	t.Parallel()
	m := newChatTest(0)
	for _, r := range "hello" {
		m = chatStep(m, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	m = chatStep(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if len(m.msgs) != 1 || m.msgs[0].text != "hello" || m.input.Value() != "" {
		t.Fatalf("msgs %+v input %q", m.msgs, m.input.Value())
	}
}

func TestChatVirtualizedRendersOnlyVisible(t *testing.T) {
	t.Parallel()
	m := newChatTest(10000)
	m.View()
	wrapped := 0
	for _, c := range m.msgs {
		if c.lines != nil {
			wrapped++
		}
	}
	if wrapped > m.height {
		t.Fatalf("wrapped %d messages for a %d-row screen", wrapped, m.height)
	}
}

func TestChatScrollUpAndClampAtTop(t *testing.T) {
	t.Parallel()
	m := newChatTest(100)
	m = chatStep(m, tea.KeyPressMsg{Code: tea.KeyPgUp})
	if m.offset == 0 || strings.Contains(m.View().Content, "message 99") {
		t.Fatalf("pgup did not scroll: offset %d", m.offset)
	}
	m = chatStep(m, tea.MouseWheelMsg{Button: tea.MouseWheelUp})
	m = chatStep(m, tea.KeyPressMsg{Code: tea.KeyHome})
	if out := m.View().Content; !strings.Contains(out, "message 0") {
		t.Fatalf("top not reachable:\n%s", out)
	}
	top := m.offset
	m = chatStep(m, tea.MouseWheelMsg{Button: tea.MouseWheelUp})
	if m.offset != top {
		t.Fatal("offset not clamped at the top")
	}
	m = chatStep(m, tea.KeyPressMsg{Code: tea.KeyEnd})
	if m.offset != 0 {
		t.Fatal("end did not return to the bottom")
	}
}

func TestChatStreamResumesAfterLastSeq(t *testing.T) {
	t.Parallel()
	m := newChatTest(0)
	m = chatStep(m, api.ClientMsg{Connected: true})
	m = chatStep(m, ev(1, "log", map[string]string{"line": "cycle started"}))
	m = chatStep(m, api.ClientMsg{Err: fmt.Errorf("lost")})
	m = chatStep(m, ev(1, "log", map[string]string{"line": "cycle started"}))
	m = chatStep(m, ev(2, daemon.KindAsked, api.Decision{ID: "d1", Question: "merge?"}))
	if len(m.noise) != 2 || len(m.pending) != 1 || m.last != 2 || m.conn != "reconnecting" {
		t.Fatalf("noise %d pending %d last %d conn %s", len(m.noise), len(m.pending), m.last, m.conn)
	}
}

func BenchmarkChatView10k(b *testing.B) {
	m := newChatTest(10000)
	m.width, m.height = 120, 50
	b.ResetTimer()
	for i := range b.N {
		m.offset = (i * 7) % 20000
		m.View()
	}
}

// TestChatView10kFast checks the transcript is virtualized by the work a frame does, not the
// time it takes (which depends on machine load): a frame of a 10k-message chat allocates about
// as much as one of a 100-message chat. BenchmarkChatView10k measures the real time.
func TestChatView10kFast(t *testing.T) {
	allocs := func(n int) float64 {
		m := newChatTest(n)
		m.width, m.height = 120, 50
		i := 0
		return testing.AllocsPerRun(50, func() {
			m.offset = (i * 7) % (2 * n)
			i++
			m.View()
		})
	}
	small, big := allocs(100), allocs(10000)
	if big > 2*small {
		t.Fatalf("a frame of a 10k-message chat made %.0f allocations, of a 100-message one %.0f: the transcript is not virtualized", big, small)
	}
}

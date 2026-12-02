//go:build harness

package chat

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/internal/api"
	"github.com/Zovaris/smithy/internal/daemon"
)

type fakeSessBtw struct {
	fakeSessModel
	asked []string
}

func (f *fakeSessBtw) Btw(_ context.Context, id, q string) (api.BtwAnswer, error) {
	f.asked = append(f.asked, id+"|"+q)
	c := 0.0012
	return api.BtwAnswer{ID: "btw-1", Session: id, Question: q, Answer: "It is adding the /btw route.", Model: "haiku", CostUSD: &c}, nil
}

func btwScene() (*fakeSessBtw, chatView) {
	_, _, m := sessionScene()
	fb := &fakeSessBtw{}
	m.sess = fb
	m.meta("s-1", api.Session{ID: "s-1", Agent: "claude", Model: "sonnet", Status: daemon.StatusWorking})
	return fb, m
}

func btwAsk(m chatView, q string) chatView {
	m2, cmd := m.command("/btw " + q)
	return run(m2.(chatView), cmd)
}

func TestBtwOpensASidePaneAndTheComposerKeepsTyping(t *testing.T) {
	fb, m := btwScene()
	m.width = 180
	m2, cmd := m.command("/btw what is it doing?")
	m = m2.(chatView)
	if m.overlay != overlayNone || !strings.Contains(screen(m), "what is it doing?") || !strings.Contains(screen(m), "thinking") {
		t.Fatalf("the pane opens at once with the question and no overlay:\n%s", screen(m))
	}
	m = run(m, cmd)
	if len(fb.asked) != 1 || fb.asked[0] != "s-1|what is it doing?" {
		t.Fatalf("asked %v", fb.asked)
	}
	sc := screen(m)
	if !strings.Contains(sc, "It is adding the /btw route.") || !strings.Contains(sc, "haiku · $0.0012 · not in the session's context") {
		t.Fatalf("answer pane:\n%s", sc)
	}
	side := false
	for _, l := range strings.Split(sc, "\n") {
		if strings.Contains(l, "│") && strings.Contains(l, "It is adding") {
			side = true
		}
	}
	if !side {
		t.Fatalf("the answer sits in a pane beside the chat:\n%s", sc)
	}
	m = typeIn(m, "still typing")
	if m.input.Value() != "still typing" {
		t.Fatalf("the main composer keeps the keys: %q", m.input.Value())
	}
	if len(fb.sent) != 0 {
		t.Fatalf("nothing reaches the session unless asked: %v", fb.sent)
	}
	m = cpress(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if len(m.btws) != 1 {
		t.Fatal("esc in the composer leaves the pane alone")
	}
	m = cpress(m, tea.KeyPressMsg{Code: '2', Mod: tea.ModAlt})
	m = cpress(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if len(m.btws) != 0 || m.btwFocus || strings.Contains(screen(m), "It is adding") {
		t.Fatalf("alt+2 then esc closes the pane:\n%s", screen(m))
	}
}

func TestBtwStacksNewestLast(t *testing.T) {
	t.Parallel()
	_, m := btwScene()
	m.width = 180
	m = btwAsk(m, "first one?")
	m = btwAsk(m, "second one?")
	sc := screen(m)
	if len(m.btws) != 2 || m.overlay != overlayNone {
		t.Fatalf("two side questions stack: %d overlay %v", len(m.btws), m.overlay)
	}
	if a, b := strings.Index(sc, "first one?"), strings.Index(sc, "second one?"); a < 0 || b < a {
		t.Fatalf("newest last:\n%s", sc)
	}
}

func TestBtwAddToSessionSendsQuestionAndAnswer(t *testing.T) {
	t.Parallel()
	fb, m := btwScene()
	m.width = 180
	m = btwAsk(m, "what is it doing?")
	m = cpress(m, tea.KeyPressMsg{Code: 'a', Text: "a"})
	if len(fb.sent) != 0 || len(m.btws) != 1 {
		t.Fatal("a in the composer is just a letter")
	}
	m.input.SetValue("")
	m = cpress(m, tea.KeyPressMsg{Code: '2', Mod: tea.ModAlt})
	if !m.btwFocus {
		t.Fatal("alt+2 focuses the pane")
	}
	m = cpress(m, tea.KeyPressMsg{Code: 'a', Text: "a"})
	if len(m.btws) != 0 || m.btwFocus {
		t.Fatal("add closes the pane")
	}
	q := m.queues["s-1"]
	text := strings.Join(q, "\n")
	for _, s := range fb.sent {
		text += s[1]
	}
	if !strings.Contains(text, "what is it doing?") || !strings.Contains(text, "It is adding the /btw route.") {
		t.Fatalf("the question and answer become a real message: queued %v sent %v", q, fb.sent)
	}
}

func TestBtwNarrowShowsABlockAboveTheComposer(t *testing.T) {
	t.Parallel()
	_, m := btwScene()
	m.width = 100
	m = btwAsk(m, "what is it doing?")
	sc := screen(m)
	if m.overlay != overlayNone || !strings.Contains(sc, "It is adding the /btw route.") || !strings.Contains(sc, "not in the session's context") {
		t.Fatalf("a block shows the answer:\n%s", sc)
	}
	m = typeIn(m, "hi")
	if m.input.Value() != "hi" {
		t.Fatalf("typing still reaches the composer: %q", m.input.Value())
	}
}

func TestBtwNeedsAQuestionAndASession(t *testing.T) {
	_, m := btwScene()
	m2, _ := m.command("/btw")
	if len(m2.(chatView).btws) != 0 || !strings.Contains(screen(m2.(chatView)), "/btw <question>") {
		t.Fatalf("bare /btw explains itself:\n%s", screen(m2.(chatView)))
	}
	m.current = ""
	m2, _ = m.command("/btw hi")
	if len(m2.(chatView).btws) != 0 {
		t.Fatal("no session, no side question")
	}
}

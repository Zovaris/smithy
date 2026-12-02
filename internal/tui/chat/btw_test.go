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

func TestBtwAsksWhileWorkingAndShowsTheAnswerApart(t *testing.T) {
	fb, m := btwScene()
	m2, cmd := m.command("/btw what is it doing?")
	m = m2.(chatView)
	if m.overlay != overlayBtw || !strings.Contains(screen(m), "what is it doing?") || !strings.Contains(screen(m), "thinking") {
		t.Fatalf("the panel opens at once with the question:\n%s", screen(m))
	}
	m = run(m, cmd)
	if len(fb.asked) != 1 || fb.asked[0] != "s-1|what is it doing?" {
		t.Fatalf("asked %v", fb.asked)
	}
	sc := screen(m)
	if !strings.Contains(sc, "It is adding the /btw route.") || !strings.Contains(sc, "haiku") || !strings.Contains(sc, "add to session") {
		t.Fatalf("answer panel:\n%s", sc)
	}
	if len(fb.sent) != 0 {
		t.Fatalf("nothing reaches the session unless asked: %v", fb.sent)
	}
	m2, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	m = m2.(chatView)
	if m.overlay != overlayNone || strings.Contains(screen(m), "It is adding") {
		t.Fatalf("esc dismisses it and leaves no trace:\n%s", screen(m))
	}
}

func TestBtwAddToSessionSendsQuestionAndAnswer(t *testing.T) {
	t.Parallel()
	fb, m := btwScene()
	m2, cmd := m.command("/btw what is it doing?")
	m = run(m2.(chatView), cmd)
	m2, cmd = m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	m = run(m2.(chatView), cmd)
	if m.overlay != overlayNone {
		t.Fatal("add closes the panel")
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

func TestBtwNeedsAQuestionAndASession(t *testing.T) {
	_, m := btwScene()
	m2, _ := m.command("/btw")
	if m2.(chatView).overlay == overlayBtw || !strings.Contains(screen(m2.(chatView)), "/btw <question>") {
		t.Fatalf("bare /btw explains itself:\n%s", screen(m2.(chatView)))
	}
	m.current = ""
	m2, _ = m.command("/btw hi")
	if m2.(chatView).overlay == overlayBtw {
		t.Fatal("no session, no side question")
	}
}

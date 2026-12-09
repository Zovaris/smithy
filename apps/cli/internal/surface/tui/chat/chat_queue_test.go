package chat

import (
	"encoding/json"
	"slices"
	"strings"

	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/daemon"
)

func status(m *chatView, id, st string) {
	b, _ := json.Marshal(map[string]string{"status": st})
	m.event(daemon.KindSessionStatus, id, time.Now(), b)
}

func TestQueueHoldsMessagesUntilTheTurnEnds(t *testing.T) {
	t.Parallel()
	m := newChatTest(0)
	m.width, m.height = 120, 30
	f := &fakeSessions{}
	m.sess = f
	started(&m, "s-1", "one")
	m.open("s-1")
	status(&m, "s-1", daemon.StatusWorking)
	m = cpress(typeIn(m, "first"), ckey("enter"))
	m = cpress(typeIn(m, "second"), ckey("enter"))
	if len(f.sent) != 0 {
		t.Fatalf("sent during the turn: %v", f.sent)
	}
	for _, c := range m.msgs {
		if c.text == "first" {
			t.Fatal("a queued message is not in the transcript")
		}
	}
	out := strings.Join(m.composerQueue(m.tw()), "\n")
	if !strings.Contains(out, "2 queued · /queue to manage") || len(m.composerQueue(m.tw())) != 1 {
		t.Fatalf("queue under the input:\n%s", out)
	}
	m = cpress(m, ckey("up"))
	if m.input.Value() != "first" || len(m.queues["s-1"]) != 1 {
		t.Fatalf("up takes the next queued one to edit: %q %v", m.input.Value(), m.queues)
	}
	m.input.SetValue("")
	m = cpress(typeIn(m, "first, edited"), ckey("enter"))
	if q := m.queues["s-1"]; len(q) != 2 || q[0] != "first, edited" {
		t.Fatalf("the edited message keeps its place: %v", q)
	}
	b, _ := json.Marshal(map[string]string{"status": daemon.StatusDone})
	m = cpress(m, api.ClientMsg{Event: &store.Event{Seq: 5, Kind: daemon.KindSessionStatus, Session: "s-1", Data: b}})
	if len(f.sent) != 1 || f.sent[0] != [2]string{"s-1", "first, edited"} {
		t.Fatalf("the turn's end sends the next one: %v", f.sent)
	}
	m = cpress(m, ckey("esc"))
	if len(f.stopped) != 1 {
		t.Fatalf("esc with an empty input interrupts the turn: %v", f.stopped)
	}
}

func TestManageQueueFromTheComposer(t *testing.T) {
	t.Parallel()
	m := newChatTest(0)
	m.width, m.height = 100, 24
	f := &fakeSessions{}
	m.sess = f
	started(&m, "s-1", "one")
	m.open("s-1")
	status(&m, "s-1", daemon.StatusWorking)
	for _, text := range []string{"first", "second", "third"} {
		m = cpress(typeIn(m, text), ckey("enter"))
	}
	m = typeIn(m, "draft")
	for y, row := range strings.Split(screen(m), "\n") {
		if x := strings.Index(row, "3 queued"); x >= 0 {
			m = cpress(m, tea.MouseClickMsg(tea.Mouse{X: x, Y: y, Button: tea.MouseLeft}))
			break
		}
	}
	if out := screen(m); !strings.Contains(out, "Queue") || !strings.Contains(out, "third") {
		t.Fatalf("queue panel not open:\n%s", out)
	}
	m = cpress(m, ckey("down"))
	m = cpress(m, ckey("left"))
	m = cpress(m, ckey("enter"))
	m = cpress(m, tea.PasteMsg{Content: "!\nmore"})
	m = cpress(m, ckey("enter"))
	if q := m.queues["s-1"]; !slices.Equal(q, []string{"second!\nmore", "first", "third"}) {
		t.Fatalf("reorder and edit: %v", q)
	}
	m = cpress(m, ckey("x"))
	b, _ := json.Marshal(map[string]string{"status": daemon.StatusDone})
	m = cpress(m, api.ClientMsg{Event: &store.Event{Seq: 5, Kind: daemon.KindSessionStatus, Session: "s-1", Data: b}})
	if len(f.sent) != 0 {
		t.Fatalf("sent with queue panel open: %v", f.sent)
	}
	m = cpress(m, ckey("esc"))
	if len(f.sent) != 1 || f.sent[0] != [2]string{"s-1", "first"} || m.input.Value() != "draft" {
		t.Fatalf("closing resumes the reordered queue and preserves the draft: %v, %q", f.sent, m.input.Value())
	}
	m.input.SetValue("")
	m = cpress(typeIn(m, "/queue"), ckey("enter"))
	m = cpress(m, ckey("c"))
	if q := m.queues["s-1"]; !slices.Equal(q, []string{"third"}) {
		t.Fatalf("clear needs confirmation: %v", q)
	}
	m = cpress(m, ckey("y"))
	if q := m.queues["s-1"]; len(q) != 0 {
		t.Fatalf("clear: %v", q)
	}
}

package chat

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

type inboxSessions struct {
	shellSessions
	list api.NoticeList
	read [][]int64
}

func (f *inboxSessions) Notices(context.Context) (api.NoticeList, error) { return f.list, nil }
func (f *inboxSessions) ReadNotices(_ context.Context, ids []int64) (int, error) {
	f.read = append(f.read, ids)
	for i := range f.list.Notices {
		if len(ids) == 0 || ids[0] == f.list.Notices[i].ID {
			if !f.list.Notices[i].Read {
				f.list.Unread--
			}
			f.list.Notices[i].Read = true
		}
	}
	return f.list.Unread, nil
}

func TestInboxListsNoticesOpensTheDecisionAndMarksRead(t *testing.T) {
	t.Parallel()
	now := time.Now()
	f := &inboxSessions{list: api.NoticeList{Unread: 2, Notices: []api.Notice{
		{ID: 3, Time: now, Kind: "ci_red", Server: "box", Title: "CI red · login"},
		{ID: 2, Time: now.Add(-time.Hour), Kind: "decision", Title: "Decision needed", Decision: "ask:k"},
		{ID: 1, Time: now.Add(-2 * time.Hour), Kind: "session_done", Title: "Session done · docs", Read: true},
	}}}
	m := newChatTest(0)
	m.width, m.height = 120, 36
	m.sess = f
	m.pending = []api.Decision{{ID: "ask:other", Question: "other?"}, {ID: "ask:k", Question: "Which db?", Options: []string{"pg", "sqlite"}}}

	m = cpress(m, api.ClientMsg{Notices: true})
	if !strings.Contains(screen(m), "inbox 2") {
		t.Fatalf("no unread chip in the header:\n%s", screen(m))
	}
	m = typeIn(m, "/inbox")
	m = cpress(m, ckey("enter"))
	out := screen(m)
	if m.overlay != overlayInbox || !strings.Contains(out, "Inbox · 2 unread") || !strings.Contains(out, "CI red · login") || !strings.Contains(out, "box") || !strings.Contains(out, "this machine") {
		t.Fatalf("list:\n%s", out)
	}
	m = cpress(m, ckey("down"))
	m = cpress(m, ckey("enter"))
	if m.overlay != overlayAsk || m.card.id != "ask:k" || m.pending[0].ID != "ask:k" {
		t.Fatalf("enter on a waiting decision opens it: overlay %v card %q", m.overlay, m.card.id)
	}
	if len(f.read) != 1 || len(f.read[0]) != 1 || f.read[0][0] != 2 {
		t.Fatalf("opened notice not marked read: %v", f.read)
	}
	if m.inbox.unread != 1 {
		t.Fatalf("unread after open: %d", m.inbox.unread)
	}
	m = cpress(m, ckey("esc"))
	m = typeIn(m, "/inbox")
	m = cpress(m, ckey("enter"))
	m = cpress(m, ckey("a"))
	if m.inbox.unread != 0 || len(f.read) != 2 || f.read[1] != nil {
		t.Fatalf("mark all: unread %d reads %v", m.inbox.unread, f.read)
	}
	if strings.Contains(screen(m), "inbox 0") {
		t.Fatal("the chip stays at zero")
	}
}

func TestInboxShowsTheLinkOfAnIdeasIssue(t *testing.T) {
	t.Parallel()
	m := newChatTest(0)
	m.width, m.height = 120, 36
	m.openNotice(api.Notice{ID: 1, Kind: "idea", Title: "1 issue created", Text: "TK-1 · Dark mode", URL: "https://linear.app/acme/issue/TK-1"})
	if out := screen(m); !strings.Contains(out, "https://linear.app/acme/issue/TK-1") {
		t.Fatalf("no link:\n%s", out)
	}
}

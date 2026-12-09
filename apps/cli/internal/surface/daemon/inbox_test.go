package daemon

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
)

type noticeList struct {
	Notices []store.Notice `json:"notices"`
	Unread  int            `json:"unread"`
}

func notices(t *testing.T, u string, hdr map[string]string) noticeList {
	t.Helper()
	code, body := status(t, do(t, "GET", u+"/v1/notices", "", hdr))
	var l noticeList
	if err := json.Unmarshal([]byte(body), &l); code != 200 || err != nil {
		t.Fatalf("GET /v1/notices: %d %s", code, body)
	}
	return l
}

func TestInboxKeepsNotesAndReadsArePerDevice(t *testing.T) {
	sv, u := pushServer(t)
	ro, _ := pairDevice(t, sv, "phone", ScopeRO)
	in := sv.Inbox()
	h := &connect.Hub{Conns: []connect.Connector{in}, File: filepath.Join(t.TempDir(), "hub.json"), Free: func(string) bool { return true }}

	n := connect.Note{Key: "asked|decide:b/i/1", Kind: "decision", Session: "b/i", Title: "Decision needed", Text: "which?", Decision: "decide:b/i/1", Options: []string{"a", "b"}}
	h.Notify(context.Background(), n)
	h.Notify(context.Background(), n)
	h.Notify(context.Background(), connect.Note{Key: "ci|x", Kind: "ci_red", Title: "CI red · x", URL: "https://github.com/o/r/pull/1"})
	if sv.Hub().Seq(TopicNotices) != 2 {
		t.Fatalf("live events on new notices: %d, want 2", sv.Hub().Seq(TopicNotices))
	}

	local := bearer(testToken)
	l := notices(t, u, local)
	if len(l.Notices) != 2 || l.Unread != 2 || l.Notices[1].Decision != "decide:b/i/1" || l.Notices[1].Session != "b/i" || l.Notices[1].Text != "which?" {
		t.Fatalf("%+v", l)
	}
	if code, body := status(t, do(t, "POST", u+"/v1/notices/read", `{"ids":[`+itoa(l.Notices[1].ID)+`]}`, local)); code != 200 {
		t.Fatalf("mark one read: %d %s", code, body)
	}
	if l := notices(t, u, local); l.Unread != 1 || !l.Notices[1].Read {
		t.Fatalf("after mark one: %+v", l)
	}
	if l := notices(t, u, bearer(ro)); l.Unread != 2 {
		t.Fatalf("a device shares the local read marks: %+v", l)
	}
	if code, body := status(t, do(t, "POST", u+"/v1/notices/read", `{}`, bearer(ro))); code != 200 {
		t.Fatalf("a read-only device marks its own reads: %d %s", code, body)
	}
	if l := notices(t, u, bearer(ro)); l.Unread != 0 {
		t.Fatalf("mark all: %+v", l)
	}

	h.Resolve(context.Background(), "decide:b/i/1", "a", "ana")
	if l := notices(t, u, local); l.Notices[1].Answered != "a (by ana)" {
		t.Fatalf("the answer is not on the notice: %+v", l.Notices[1])
	}
}

func TestClientFollowsTheInbox(t *testing.T) {
	sv, u := pushServer(t)
	c := &api.Client{Base: u, Token: testToken}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out := make(chan api.ClientMsg, 64)
	go c.Follow(ctx, 0, out)
	for m := range out {
		if m.Connected {
			break
		}
	}
	h := &connect.Hub{Conns: []connect.Connector{sv.Inbox()}, File: filepath.Join(t.TempDir(), "hub.json")}
	h.Notify(ctx, connect.Note{Key: "k", Kind: "stuck", Title: "Stuck"})
	for {
		select {
		case m := <-out:
			if !m.Notices {
				continue
			}
			l, err := c.Notices(ctx)
			if err != nil || l.Unread != 1 || l.Notices[0].Title != "Stuck" {
				t.Fatalf("%+v %v", l, err)
			}
			if n, err := c.ReadNotices(ctx, nil); err != nil || n != 0 {
				t.Fatalf("read all: %d %v", n, err)
			}
			return
		case <-ctx.Done():
			t.Fatal("no notices message on the live channel")
		}
	}
}

func TestInboxTagsASavedServersNotice(t *testing.T) {
	sv, u := pushServer(t)
	h := &connect.Hub{Conns: []connect.Connector{sv.Inbox()}, File: filepath.Join(t.TempDir(), "hub.json")}
	b, _ := json.Marshal(Decision{ID: "ask:k", Question: "Which db?", Options: []string{"pg"}})
	noteEvent(context.Background(), h, "box", map[string]string{}, store.Event{Kind: KindAsked, Data: b})
	l := notices(t, u, bearer(testToken))
	if len(l.Notices) != 1 || l.Notices[0].Server != "box" || l.Notices[0].Decision != "ask:k" {
		t.Fatalf("%+v", l.Notices)
	}
}

func TestInboxTakesSessionEnds(t *testing.T) {
	for _, k := range []string{KindSessionDone, KindSessionFailed, "decision", "ci_red"} {
		if !inboxKinds("inbox")[k] {
			t.Errorf("inbox does not keep %s", k)
		}
	}
	if connect.Kinds("slack")[KindSessionDone] {
		t.Error("chat connectors get every turn end by default")
	}
}

func TestSessionStatusNote(t *testing.T) {
	ev := func(status string) store.Event {
		b, _ := json.Marshal(map[string]string{"status": status, "detail": "boom"})
		return store.Event{Seq: 7, Kind: KindSessionStatus, Session: "s1", Data: b}
	}
	if n, ok := sessionNote(ev(StatusDone), "Fix the login"); !ok || n.Kind != KindSessionDone || n.Session != "s1" || n.Title != "Session done · Fix the login" {
		t.Fatalf("%+v %v", n, ok)
	}
	if n, ok := sessionNote(ev(StatusFailed), "x"); !ok || n.Kind != KindSessionFailed || n.Text != "boom" {
		t.Fatalf("%+v %v", n, ok)
	}
	if _, ok := sessionNote(ev(StatusWorking), "x"); ok {
		t.Fatal("working is no notice")
	}
}

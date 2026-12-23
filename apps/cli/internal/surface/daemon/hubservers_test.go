package daemon

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
)

// btnRec records sent notes with their buttons and titles.
type btnRec struct {
	mu    sync.Mutex
	notes []connect.Note
	btns  [][]connect.Button
	upd   []string
}

func (r *btnRec) Name() string                                          { return "rec" }
func (r *btnRec) Thread(_ context.Context, s, _ string) (string, error) { return "t" + s, nil }
func (r *btnRec) Send(_ context.Context, th string, n connect.Note, b []connect.Button) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.notes = append(r.notes, n)
	r.btns = append(r.btns, b)
	return "m" + n.Key, nil
}
func (r *btnRec) Update(_ context.Context, ref string, n connect.Note) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.upd = append(r.upd, n.Text)
	return nil
}
func (r *btnRec) Receive(context.Context) ([]connect.Inbound, error) { return nil, nil }

func (r *btnRec) find(title string) (connect.Note, []connect.Button, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i, n := range r.notes {
		if strings.Contains(n.Title, title) {
			return n, r.btns[i], true
		}
	}
	return connect.Note{}, nil, false
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatal("timed out waiting for " + what)
}

func TestHubFollowsASavedServerAndAnswersThere(t *testing.T) {
	t.Parallel()
	hubSv, _ := newTest(t, filepath.Join(t.TempDir(), "hub.db"))
	box, boxHS := newTest(t, filepath.Join(t.TempDir(), "box.db"))
	box.Ask("ask:old", "Before the hub followed?", []string{"x"})
	hubSv.Servers = func() ([]RemoteServer, error) {
		return []RemoteServer{{Name: "box", URL: boxHS.URL, Token: testToken}, {Name: "local", URL: "http://127.0.0.1:1"}}, nil
	}
	r := &btnRec{}
	h := &connect.Hub{Conns: []connect.Connector{r}, File: filepath.Join(t.TempDir(), "c.json"), Remotes: hubSv.HubRemotes}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go hubSv.RunRemoteNotes(ctx, h, 50*time.Millisecond)
	eventually(t, "cursor", func() bool { c, _ := hubSv.st.Cursor(remoteNotesSource("box")); return c != "" })

	box.Ask("decide:b/v1/k", "Ship it?", []string{"yes", "no"})
	var n connect.Note
	var bs []connect.Button
	eventually(t, "remote decision note", func() bool { var ok bool; n, bs, ok = r.find("Decision needed"); return ok })
	if n.Title != "[box] Decision needed" || n.Session != "box|b/v1" || n.Decision != "box|decide:b/v1/k" || len(bs) != 2 {
		t.Fatalf("note %+v buttons %v", n, bs)
	}
	if _, _, ok := r.find("old"); ok {
		t.Fatal("history before the first follow is replayed")
	}
	h.Handle(ctx, r, connect.Inbound{Button: bs[0].Data, Ref: "m" + n.Key, By: "5"})
	eventually(t, "answer on box", func() bool {
		box.mu.Lock()
		defer box.mu.Unlock()
		d := box.decisions["decide:b/v1/k"]
		return d != nil && d.Outcome != nil && d.Outcome.Answer == "yes"
	})
	eventually(t, "resolved message", func() bool { r.mu.Lock(); defer r.mu.Unlock(); return len(r.upd) == 1 })

	if names := slices.Sorted(func(yield func(string) bool) {
		for k := range hubSv.HubRemotes() {
			if !yield(k) {
				return
			}
		}
	}); !slices.Equal(names, []string{"box"}) {
		t.Fatalf("remotes %v (local is the hub itself)", names)
	}
}

func TestRemoteChatStartsAndRepliesOnItsServer(t *testing.T) {
	t.Parallel()
	hubSv, _ := newTest(t, filepath.Join(t.TempDir(), "hub.db"))
	box, boxHS := newTest(t, filepath.Join(t.TempDir(), "box.db"))
	hubSv.Servers = func() ([]RemoteServer, error) {
		return []RemoteServer{{Name: "box", URL: boxHS.URL, Token: testToken}}, nil
	}
	b := hubSv.HubRemotes()["box"]
	if err := b.Input("b/v1", "hello", "chat"); err != nil {
		t.Fatal(err)
	}
	evs, _ := box.st.Since(0)
	if last := evs[len(evs)-1]; last.Kind != KindInput || last.Session != "b/v1" || !strings.Contains(string(last.Data), "hello") {
		t.Fatalf("input on box %+v", last)
	}
	planned := make(chan string, 1)
	box.Plan = func(_ context.Context, _ string, q PlanAsk) (PlanReply, error) {
		planned <- q.Idea
		return PlanReply{}, errors.New("stub")
	}
	if err := b.Intake(connect.Request{Text: "dark mode", By: "chat"}); err != nil {
		t.Fatal(err)
	}
	if got := <-planned; got != "dark mode" {
		t.Fatalf("planned %q", got)
	}
	gone, _ := newTest(t, filepath.Join(t.TempDir(), "gone.db"))
	gone.Servers = func() ([]RemoteServer, error) {
		return []RemoteServer{{Name: "box", URL: "http://127.0.0.1:1", Token: testToken}}, nil
	}
	if err := gone.HubRemotes()["box"].Input("s-9", "x", "chat"); err == nil || !strings.Contains(err.Error(), "box") {
		t.Fatalf("offline error %v", err)
	}
}

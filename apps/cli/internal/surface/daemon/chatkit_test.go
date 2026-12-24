package daemon

import (
	"context"
	"fmt"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
	"github.com/Zovaris/smithy/apps/cli/internal/work/linear"
	"github.com/Zovaris/smithy/apps/cli/internal/x/testkit"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// withLinear sets Linear up with settings, over the fake.
func withLinear(t *testing.T, settings map[string]string) *testkit.Linear {
	t.Helper()
	h := t.TempDir()
	t.Setenv("SMITHY_HOME", h)
	t.Setenv("SMITHY_CONFIG", filepath.Join(h, "config.json"))
	t.Setenv("LINEAR_API_KEY", "lin_api_test")
	t.Chdir(t.TempDir())
	for k, v := range settings {
		if err := config.Set(config.UserFile(), k, v); err != nil {
			t.Fatal(err)
		}
	}
	f := &testkit.Linear{Triage: true, States: []string{"Backlog/backlog", "Todo/unstarted", "Triage/triage"}}
	srv := httptest.NewServer(f)
	old := linear.Endpoint
	linear.Endpoint = srv.URL
	t.Cleanup(func() { linear.Endpoint = old; srv.Close() })
	return f
}

// reopen is the daemon started again over the same store.
func reopen(t *testing.T, path string) *Server {
	t.Helper()
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	sv, err := New(st, testToken, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	sv.Route = sv.RouteChat(nil)
	return sv
}

// room is an in-memory chat app: every channel message starts a thread of its own.
type room struct {
	mu    sync.Mutex
	posts []chatPost
	made  []string // the channels asked for, "<near> <name> <who>"
	deny  error    // why it makes none
}

func (r *room) NewChannel(_ context.Context, near, name, _, who string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.deny != nil {
		return "", r.deny
	}
	r.made = append(r.made, near+" "+name+" "+who)
	return "300", nil
}

type chatPost struct {
	place string // "<channel>" or "<channel>/<thread>"
	n     connect.Note
	btns  []connect.Button
	ref   string
	upd   string
}

func (r *room) Thread(_ context.Context, ch, title string) (string, error) {
	return "new-" + title, nil
}
func (r *room) StartChat(_ context.Context, ch string, in connect.Inbound, _ string) (string, error) {
	return "t" + in.Ref, nil
}
func (r *room) Send(_ context.Context, ch, th string, n connect.Note, b []connect.Button) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	place := ch
	if th != "" {
		place += "/" + th
	}
	ref := "m" + strconv.Itoa(len(r.posts))
	r.posts = append(r.posts, chatPost{place: place, n: n, btns: b, ref: ref})
	return ref, nil
}
func (r *room) Update(_ context.Context, _, ref string, n connect.Note) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.posts {
		if r.posts[i].ref == ref {
			r.posts[i].upd = n.Text
		}
	}
	return nil
}
func (r *room) Receive(context.Context) ([]connect.Inbound, error) { return nil, nil }

// last is the newest post in place whose title or text has s.
func (r *room) last(place, s string) (chatPost, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, p := range slices.Backward(r.posts) {
		if p.place == place && strings.Contains(p.n.Title+"\n"+p.n.Text+"\n"+p.n.URL, s) {
			return p, true
		}
	}
	return chatPost{}, false
}

// chat is a daemon with a hub over a chat channel (users 5) and an alerts channel (users 6) of
// one bot, as main wires them, on the in-memory app.
type chat struct {
	*testing.T
	sv   *Server
	h    *connect.Hub
	room *room
	talk *connect.Room
	file string
}

func newChat(t *testing.T, sv *Server) *chat {
	t.Helper()
	if os.Getenv("LINEAR_API_KEY") != "lin_api_test" {
		withLinear(t, nil)
	}
	t.Setenv("DISCORD_API_KEY", strings.Repeat("A", 24)+".AbCdEf."+strings.Repeat("b", 27))
	if err := config.Set(config.UserFile(), config.ChannelsKey, `[{"name":"alerts","app":"discord","channel":"100","mode":"notify","users":["6"]},
		{"name":"talk","app":"discord","channel":"200","mode":"chat","users":["5"]}]`); err != nil {
		t.Fatal(err)
	}
	if _, err := AddProject(t.TempDir(), true); err != nil { // its sessions need a folder
		t.Fatal(err)
	}
	c := &chat{T: t, room: &room{}, file: filepath.Join(t.TempDir(), "connect.json")}
	c.use(sv)
	return c
}

func (c *chat) use(sv *Server) {
	c.Helper()
	conns, err := connect.FromConfig()
	if err != nil || len(conns) != 2 {
		c.Fatalf("%d channels: %v", len(conns), err)
	}
	for _, x := range conns {
		x.(*connect.Room).Bot = c.room
	}
	c.sv, c.talk = sv, conns[1].(*connect.Room)
	c.h = &connect.Hub{Conns: append(conns, sv.Inbox()), File: c.file, Kinds: inboxKinds, Input: sv.Input, Start: sv.ChatStart, Free: FreeAnswer,
		Answer: func(id, a, by string) error { _, err := sv.Answer(id, a, by); return err },
		Log:    func(l string) { c.Log(l) }}
	c.notes()
}

func (c *chat) notes() {
	c.Helper()
	if err := c.sv.NotesOnce(context.Background(), c.h); err != nil {
		c.Fatal(err)
	}
}

func (c *chat) say(ref, thread, text string) {
	c.h.Handle(context.Background(), c.talk, connect.Inbound{Channel: "200", Ref: ref, Thread: thread, Text: text, By: "5"})
}

// see waits for a post with s in thread.
func (c *chat) see(thread, s string) chatPost {
	c.Helper()
	var p chatPost
	eventually(c.T, fmt.Sprintf("%q in %s", s, thread), func() bool {
		c.notes()
		var ok bool
		p, ok = c.room.last("200/"+thread, s)
		return ok
	})
	return p
}

func (c *chat) press(p chatPost, label, by string) {
	c.Helper()
	i := slices.IndexFunc(p.btns, func(b connect.Button) bool { return b.Label == label })
	if i < 0 {
		c.Fatalf("no %s button in %+v", label, p.btns)
	}
	c.h.Handle(context.Background(), c.talk, connect.Inbound{Channel: "200", Ref: p.ref, Button: p.btns[i].Data, By: by})
}

// answering makes every session answer reply; the result lists the messages they got.
func answering(sv *Server, reply string) func() []string {
	var mu sync.Mutex
	var got []string
	sv.Runners = func(string, string, string, string) (Runner, error) {
		return &fakeRunner{fn: func(_ context.Context, msg string, _ []Exchange, e Emit) (string, error) {
			mu.Lock()
			got = append(got, msg)
			mu.Unlock()
			e.Text(reply)
			return reply, nil
		}}, nil
	}
	return func() []string { mu.Lock(); defer mu.Unlock(); return slices.Clone(got) }
}

func talkServer(t *testing.T) (*Server, *chat) {
	t.Helper()
	t.Setenv("WARDEN_HOME", filepath.Join(os.Getenv("SMITHY_HOME"), "warden"))
	path := filepath.Join(t.TempDir(), "s.db")
	newTest(t, path)
	sv := reopen(t, path)
	return sv, newChat(t, sv)
}

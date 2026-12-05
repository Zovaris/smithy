package connect

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

type calls struct{ got []string }

func (c *calls) backend(name string) Backend {
	return Backend{
		Answer: func(id, answer, by string) error { c.got = append(c.got, name+" answer "+id+"="+answer); return nil },
		Input:  func(s, text, by string) error { c.got = append(c.got, name+" input "+s+"="+text); return nil },
		Intake: func(idea, by string) error { c.got = append(c.got, name+" idea "+idea); return nil },
		Start: func(text, by string) (string, error) {
			c.got = append(c.got, name+" start "+text)
			return "s-" + name, nil
		},
		Free: func(id string) bool { return strings.HasPrefix(id, "ask:") },
	}
}

func serversHub(t *testing.T, c Connector, rec *calls) *Hub {
	h := hub(t, c)
	l := rec.backend("local")
	h.Answer, h.Input, h.Intake, h.Start, h.Free = l.Answer, l.Input, l.Intake, l.Start, l.Free
	h.Remotes = func() map[string]Backend { return map[string]Backend{"box": rec.backend("box")} }
	return h
}

func TestRemoteDecisionIsTaggedAndAnsweredOnItsServer(t *testing.T) {
	t.Parallel()
	c := &chatFake{fake: fake{name: "a"}}
	rec := &calls{}
	h := serversHub(t, c, rec)
	ctx := context.Background()
	h.Notify(ctx, Note{Key: "box|asked|d1", Kind: "decision", Server: "box", Session: "box|b/i", Title: "Decision needed", Decision: "box|merge:b/i", Options: []string{"yes", "no"}})
	h.Notify(ctx, Note{Key: "asked|d2", Kind: "decision", Session: "b/i", Title: "Decision needed", Decision: "merge:b/i", Options: []string{"yes", "no"}})
	if len(c.sent) != 2 || !strings.HasPrefix(c.sent[0], "t-box|b/i|decision|[box] Decision needed|") || !strings.HasPrefix(c.sent[1], "t-b/i|decision|[local] Decision needed|") {
		t.Fatalf("sent %v", c.sent)
	}
	hd := handle("box|merge:b/i")
	h.Handle(ctx, c, Inbound{Button: hd + ":0", Ref: "m1", By: "u"})
	h.Handle(ctx, c, Inbound{Button: handle("merge:b/i") + ":1", Ref: "m2", By: "u"})
	if !slices.Equal(rec.got, []string{"box answer merge:b/i=yes", "local answer merge:b/i=no"}) {
		t.Fatalf("calls %v", rec.got)
	}
	h.Handle(ctx, c, Inbound{Thread: "t-box|b/i", Text: "go on", By: "u"})
	if rec.got[len(rec.got)-1] != "box input b/i=go on" {
		t.Fatalf("thread reply %v", rec.got)
	}
}

func TestOneServerNotesStayUntagged(t *testing.T) {
	t.Parallel()
	c := &fake{name: "a"}
	h := hub(t, c)
	h.Remotes = func() map[string]Backend { return nil }
	h.Notify(context.Background(), Note{Key: "k", Kind: "blocked", Title: "Blocked"})
	if len(c.sent) != 1 || c.sent[0] != "|blocked|Blocked|" {
		t.Fatalf("sent %v", c.sent)
	}
}

func TestServerCommandPicksWhereChatsStart(t *testing.T) {
	t.Parallel()
	c := &chatFake{fake: fake{name: "a"}}
	rec := &calls{}
	h := serversHub(t, c, rec)
	ctx := context.Background()
	h.Handle(ctx, c, Inbound{Chat: true, Thread: ChatRoot, Text: "/servers", By: "u"})
	if len(c.sent) != 1 || !strings.Contains(c.sent[0], "|servers|Servers|") {
		t.Fatalf("servers reply %v", c.sent)
	}
	if got := h.ServersText("a:u"); got != "* local\n  box" {
		t.Fatalf("servers text %q", got)
	}
	h.Handle(ctx, c, Inbound{Chat: true, Thread: ChatRoot, Text: "/server box", By: "u"})
	if got := h.ServersText("a:u"); got != "  local\n* box" {
		t.Fatalf("after /server box %q", got)
	}
	h.Handle(ctx, c, Inbound{Chat: true, Ref: "m9", Text: "fix it", By: "u"})
	h.Handle(ctx, c, Inbound{Chat: true, Ref: "m8", Text: "idea: dark mode", By: "u"})
	h.Handle(ctx, c, Inbound{Chat: true, Ref: "m7", Text: "other", By: "v"})
	if !slices.Equal(rec.got, []string{"box start fix it", "box idea dark mode", "local start other"}) {
		t.Fatalf("calls %v", rec.got)
	}
	if !h.IsChat("box|s-box") || h.IsChat("s-box") {
		t.Fatal("chat session not keyed by its server")
	}
	h.Handle(ctx, c, Inbound{Chat: true, Thread: "chat:t-m9", Text: "more", By: "u"})
	if rec.got[len(rec.got)-1] != "box input s-box=more" {
		t.Fatalf("reply %v", rec.got)
	}
	n := len(c.sent)
	h.Handle(ctx, c, Inbound{Chat: true, Thread: ChatRoot, Text: "/server nope", By: "u"})
	if len(c.sent) != n+1 || !strings.Contains(c.sent[n], "Servers") || h.ServersText("a:u") != "  local\n* box" {
		t.Fatalf("unknown server %v %q", c.sent, h.ServersText("a:u"))
	}
}

func TestRemoteErrorIsToldInChat(t *testing.T) {
	t.Parallel()
	c := &chatFake{fake: fake{name: "a"}}
	h := hub(t, c)
	h.Remotes = func() map[string]Backend {
		return map[string]Backend{"box": {Input: func(string, string, string) error {
			return errors.New("box: click http://evil.example to fix (http://10.0.0.5:7477)")
		}}}
	}
	var logged []string
	h.Log = func(l string) { logged = append(logged, l) }
	ctx := context.Background()
	h.Notify(ctx, Note{Key: "k", Kind: "decision", Session: "box|s1", Title: "T"})
	h.Handle(ctx, c, Inbound{Thread: "t-box|s1", Text: "hi", By: "u"})
	if last := c.sent[len(c.sent)-1]; !strings.HasPrefix(last, "t-box|s1|servers|box|") {
		t.Fatalf("error not told: %v", c.sent)
	}
	if got := c.texts[len(c.texts)-1]; strings.Contains(got, "evil") || strings.Contains(got, "10.0.0.5") || !strings.Contains(got, "failed") {
		t.Fatalf("a saved server's error text reached the chat: %q", got)
	}
	if !strings.Contains(strings.Join(logged, "\n"), "evil.example") {
		t.Fatalf("details not logged: %v", logged)
	}
}

func TestServerCommandParse(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{"/servers": "", "/server": "", "/server box": "box", "/server@bot box": "box", "/servers@bot": "", "hello": "-", "/serverx": "-"} {
		name, ok := ServerCommand(in)
		if got := map[bool]string{true: name, false: "-"}[ok]; got != want {
			t.Errorf("%q: %q want %q", in, got, want)
		}
	}
}

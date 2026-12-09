package connect

import (
	"context"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

type fake struct {
	name    string
	threads map[string]string
	sent    []string
	texts   []string
	updated []string
	failT   bool
	failS   int
	in      []Inbound
}

func (f *fake) Name() string { return f.name }
func (f *fake) Thread(_ context.Context, session, title string) (string, error) {
	if f.failT {
		return "", errors.New("not a forum")
	}
	if f.threads == nil {
		f.threads = map[string]string{}
	}
	f.threads[session] = "t-" + session
	return "t-" + session, nil
}
func (f *fake) Send(_ context.Context, thread string, n Note, buttons []Button) (string, error) {
	if f.failS > 0 {
		f.failS--
		return "", errors.New("chat down")
	}
	var bs []string
	for _, b := range buttons {
		bs = append(bs, b.Label+"="+b.Data)
	}
	f.sent = append(f.sent, thread+"|"+n.Kind+"|"+n.Title+"|"+strings.Join(bs, ","))
	f.texts = append(f.texts, n.Text)
	return "m" + string(rune('0'+len(f.sent))), nil
}
func (f *fake) Update(_ context.Context, ref string, n Note) error {
	f.updated = append(f.updated, ref+"|"+n.Text)
	return nil
}
func (f *fake) Receive(context.Context) ([]Inbound, error) { in := f.in; f.in = nil; return in, nil }

func hub(t *testing.T, cs ...Connector) *Hub {
	return &Hub{Conns: cs, File: filepath.Join(t.TempDir(), "connect.json"),
		Kinds: func(name string) map[string]bool {
			if name == "quiet" {
				return map[string]bool{"blocked": true}
			}
			return map[string]bool{"blocked": true, "decision": true}
		}}
}

func TestFailedSendIsRetriedWithBackoffUntilItLands(t *testing.T) {
	t.Parallel()
	a := &fake{name: "a", failS: 2}
	h := hub(t, a)
	now := time.Unix(1000, 0)
	h.Now = func() time.Time { return now }
	ctx := context.Background()
	n := Note{Key: "asked|d1", Kind: "decision", Title: "Decision needed", Decision: "d1", Options: []string{"yes", "no"}}
	h.Notify(ctx, n)
	if len(a.sent) != 0 || h.Queued() != 1 {
		t.Fatalf("sent %v queued %d", a.sent, h.Queued())
	}
	h.Retry(ctx)
	if a.failS != 1 {
		t.Fatal("retried before its backoff")
	}
	now = now.Add(time.Minute)
	h.Retry(ctx)
	if a.failS != 0 || len(a.sent) != 0 || h.Queued() != 1 {
		t.Fatalf("second try: fail %d sent %v queued %d", a.failS, a.sent, h.Queued())
	}
	now = now.Add(time.Hour)
	h2 := hub(t)
	h2.File, h2.Conns, h2.Now = h.File, h.Conns, h.Now
	h2.Retry(ctx)
	if len(a.sent) != 1 || h2.Queued() != 0 || !strings.Contains(a.sent[0], "yes=") {
		t.Fatalf("queue not kept across restart or decision lost: sent %v queued %d", a.sent, h2.Queued())
	}
	h2.Notify(ctx, n)
	if len(a.sent) != 1 {
		t.Fatalf("sent twice: %v", a.sent)
	}
}

func TestRetryQueueIsBounded(t *testing.T) {
	t.Parallel()
	a := &fake{name: "a", failS: 1 << 20}
	h := hub(t, a)
	for i := range MaxQueued + 5 {
		h.Notify(context.Background(), Note{Key: "k" + strconv.Itoa(i), Kind: "blocked"})
	}
	if h.Queued() != MaxQueued {
		t.Fatalf("queued %d, want %d", h.Queued(), MaxQueued)
	}
}

func TestNotifyOncePerConnectorAndKind(t *testing.T) {
	t.Parallel()
	a, b := &fake{name: "a"}, &fake{name: "quiet"}
	h := hub(t, a, b)
	ctx := context.Background()
	n := Note{Key: "blocked|b/1", Kind: "blocked", Session: "b/1", Title: "Blocked"}
	h.Notify(ctx, n)
	h.Notify(ctx, n)
	h.Notify(ctx, Note{Key: "decision|x", Kind: "decision", Session: "b/1", Title: "Pick", Options: []string{"yes", "no"}, Decision: "decide:b/1"})
	if len(a.sent) != 2 || a.sent[0] != "t-b/1|blocked|Blocked|" {
		t.Fatalf("a got %q", a.sent)
	}
	if len(a.threads) != 1 {
		t.Fatalf("one thread per session, got %v", a.threads)
	}
	if len(b.sent) != 1 {
		t.Fatalf("quiet connector takes only its kinds, got %q", b.sent)
	}
	if bs := strings.Split(a.sent[1], "|")[3]; !strings.HasPrefix(bs, "yes=") || !strings.Contains(bs, ":0,no=") || !strings.HasSuffix(bs, ":1") {
		t.Fatalf("decision buttons: %q", a.sent[1])
	}
	h2 := hub(t, a)
	h2.File = h.File
	h2.Notify(ctx, n)
	if len(a.sent) != 2 {
		t.Fatal("sent state must survive a restart")
	}
}

func TestThreadFailureFallsBackToMainChat(t *testing.T) {
	t.Parallel()
	a := &fake{name: "a", failT: true}
	h := hub(t, a)
	h.Notify(context.Background(), Note{Key: "k", Kind: "blocked", Session: "b/1", Title: "x"})
	if len(a.sent) != 1 || !strings.HasPrefix(a.sent[0], "|") {
		t.Fatalf("got %q", a.sent)
	}
}

func TestInboundRoutesButtonsAndReplies(t *testing.T) {
	t.Parallel()
	a := &fake{name: "a"}
	h := hub(t, a)
	var answers, inputs []string
	h.Answer = func(id, ans, by string) error { answers = append(answers, id+"="+ans+"@"+by); return nil }
	h.Input = func(session, text, by string) error { inputs = append(inputs, session+":"+text+"@"+by); return nil }
	ctx := context.Background()
	h.Notify(ctx, Note{Key: "d", Kind: "decision", Session: "b/1", Title: "Pick", Options: []string{"yes", "no"}, Decision: "decide:b/1"})
	data := strings.Split(strings.Split(a.sent[0], "|")[3], ",")[1]
	data = strings.TrimPrefix(data, "no=")
	h.Handle(ctx, a, Inbound{Button: "bogus", By: "u1"})
	h.Handle(ctx, a, Inbound{Button: data, Ref: "m9", By: "u1"})
	h.Handle(ctx, a, Inbound{Button: data, Ref: "m1", By: "u1"})
	h.Handle(ctx, a, Inbound{Thread: "t-b/1", Text: "use redis", By: "u1"})
	h.Handle(ctx, a, Inbound{Thread: "unknown", Text: "lost", By: "u1"})
	if len(answers) != 1 || answers[0] != "decide:b/1=no@a:u1" {
		t.Fatalf("answers %q", answers)
	}
	if len(inputs) != 1 || inputs[0] != "b/1:use redis@a:u1" {
		t.Fatalf("inputs %q", inputs)
	}
}

func TestResolveUpdatesDecisionMessage(t *testing.T) {
	t.Parallel()
	a := &fake{name: "a"}
	h := hub(t, a)
	ctx := context.Background()
	h.Notify(ctx, Note{Key: "d", Kind: "decision", Session: "b/1", Title: "Pick", Options: []string{"yes"}, Decision: "decide:b/1"})
	h.Resolve(ctx, "decide:b/1", "yes", "web")
	h.Resolve(ctx, "decide:other", "yes", "web")
	if len(a.updated) != 1 || !strings.Contains(a.updated[0], "yes") || !strings.Contains(a.updated[0], "web") {
		t.Fatalf("updated %q", a.updated)
	}
}

func TestIdeaOf(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"idea: dark mode for the board": "dark mode for the board",
		"  /idea  export to CSV ":       "export to CSV",
		"IDEA:x":                        "x",
		"/idea@smithy_bot retry":        "retry",
		"idea:   ":                      "",
		"hello there":                   "",
		"an idea: not a prefix":         "",
		"/ideas list":                   "",
	} {
		if got := IdeaOf(in); got != want {
			t.Errorf("IdeaOf(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestHandleMainChatIdeaGoesToIntake(t *testing.T) {
	t.Parallel()
	a := &fake{name: "a"}
	h := hub(t, a)
	var got []string
	h.Intake = func(idea, by string) error { got = append(got, idea+"|"+by); return nil }
	h.Input = func(session, text, by string) error { t.Fatalf("main chat is not session input"); return nil }
	ctx := context.Background()
	h.Handle(ctx, a, Inbound{Text: "idea: weekly digest", By: "5"})
	h.Handle(ctx, a, Inbound{Text: "just chatting", By: "5"})
	h.Handle(ctx, a, Inbound{Thread: "t-x", Text: "idea: in a thread", By: "5"})
	if len(got) != 1 || got[0] != "weekly digest|a:5" {
		t.Fatalf("intake got %v", got)
	}
}

type nativeFake struct{ fake }

func (*nativeFake) MultiSelect() bool { return true }

type toggleFake struct {
	fake
	keyboards []string
}

func (f *toggleFake) Buttons(_ context.Context, ref string, buttons []Button) error {
	var bs []string
	for _, b := range buttons {
		bs = append(bs, b.Label+"="+b.Data)
	}
	f.keyboards = append(f.keyboards, ref+"|"+strings.Join(bs, ","))
	return nil
}

func TestMultiSelectAnswersWithEveryPickInOptionOrder(t *testing.T) {
	t.Parallel()
	a := &nativeFake{fake{name: "a"}}
	h := hub(t, a)
	var answers []string
	h.Answer = func(id, ans, by string) error { answers = append(answers, id+"="+ans+"@"+by); return nil }
	ctx := context.Background()
	h.Notify(ctx, Note{Key: "d", Kind: "decision", Title: "Pick", Options: []string{"x", "y", "z"}, Decision: "ask:1", Multi: true})
	if strings.Contains(a.sent[0], "Done") {
		t.Fatalf("a native select gets no Done button: %q", a.sent[0])
	}
	hd := handle("ask:1")
	h.Handle(ctx, a, Inbound{Picks: hd + ":2," + hd + ":0", Ref: "m9", By: "u1"})
	h.Handle(ctx, a, Inbound{Picks: hd + ":2,bogus:0", Ref: "m1", By: "u1"})
	h.Handle(ctx, a, Inbound{Picks: hd + ":2," + hd + ":0", Ref: "m1", By: "u1"})
	if len(answers) != 1 || answers[0] != "ask:1=x, z@a:u1" {
		t.Fatalf("answers %q", answers)
	}
}

func TestMultiSelectTogglesThenDone(t *testing.T) {
	t.Parallel()
	a := &toggleFake{fake: fake{name: "a"}}
	h := hub(t, a)
	var answers []string
	h.Answer = func(id, ans, by string) error { answers = append(answers, id+"="+ans+"@"+by); return nil }
	ctx := context.Background()
	h.Notify(ctx, Note{Key: "d", Kind: "decision", Title: "Pick", Options: []string{"x", "y", "z"}, Decision: "ask:1", Multi: true})
	hd := handle("ask:1")
	if want := "☐ x=" + hd + ":0,☐ y=" + hd + ":1,☐ z=" + hd + ":2,Done=" + hd + ":done"; !strings.HasSuffix(a.sent[0], want) {
		t.Fatalf("sent %q, want toggles %q", a.sent[0], want)
	}
	h.Handle(ctx, a, Inbound{Button: hd + ":done", Ref: "m1", By: "u1"})
	h.Handle(ctx, a, Inbound{Button: hd + ":2", Ref: "m1", By: "u1"})
	h.Handle(ctx, a, Inbound{Button: hd + ":0", Ref: "m1", By: "u1"})
	h.Handle(ctx, a, Inbound{Button: hd + ":1", Ref: "m1", By: "u1"})
	h.Handle(ctx, a, Inbound{Button: hd + ":1", Ref: "m1", By: "u1"})
	if len(answers) != 0 {
		t.Fatalf("a toggle or an empty Done answered: %q", answers)
	}
	if k := a.keyboards[len(a.keyboards)-1]; !strings.HasPrefix(k, "m1|☑ x=") || !strings.Contains(k, "☐ y=") || !strings.Contains(k, "☑ z=") {
		t.Fatalf("keyboard %q", k)
	}
	h.Handle(ctx, a, Inbound{Button: hd + ":done", Ref: "m1", By: "u1"})
	if len(answers) != 1 || answers[0] != "ask:1=x, z@a:u1" {
		t.Fatalf("answers %q", answers)
	}
}

func TestSingleSelectKeepsOneButtonPerOption(t *testing.T) {
	t.Parallel()
	a := &toggleFake{fake: fake{name: "a"}}
	h := hub(t, a)
	h.Notify(context.Background(), Note{Key: "d", Kind: "decision", Title: "Pick", Options: []string{"x", "y"}, Decision: "ask:1"})
	if strings.Contains(a.sent[0], "Done") || strings.Contains(a.sent[0], "☐") {
		t.Fatalf("sent %q", a.sent[0])
	}
}

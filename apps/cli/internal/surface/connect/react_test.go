package connect

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

type reactBot struct {
	fakeBot
	mu   sync.Mutex
	got  []string
	fail error
}

func (b *reactBot) React(_ context.Context, _, at string, was, now Mark) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.got = append(b.got, at+":"+string(was)+">"+string(now))
	return b.fail
}

// settled waits until every reaction asked for was sent, and returns them since the last call.
func (b *reactBot) settled(t *testing.T, h *Hub) string {
	t.Helper()
	for range 500 {
		h.mu.Lock()
		busy := h.marking
		h.mu.Unlock()
		if !busy {
			b.mu.Lock()
			defer b.mu.Unlock()
			out := strings.Join(b.got, " ")
			b.got = nil
			return out
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatal("reactions never sent")
	return ""
}

func TestReactionsFollowEachMessage(t *testing.T) {
	t.Parallel()
	b := &reactBot{}
	room := &Room{Bot: b, Channel: Channel{Name: "ideas", App: "slack", ID: "C1", Mode: ModeChat, Trigger: TriggerAll, Users: []string{"5"}}}
	h := hub(t, room)
	h.Start = func(Request) (string, error) { return "s1", nil }
	h.Input = func(string, string, string) error { return nil }
	ctx := context.Background()
	say := func(thread, at string) {
		h.Handle(ctx, room, Inbound{Channel: "C1", Thread: thread, Ref: at, Text: "hi", By: "5", At: at})
	}
	want := func(step, w string) {
		t.Helper()
		if got := b.settled(t, h); got != w {
			t.Fatalf("%s: got %q, want %q", step, got, w)
		}
	}
	say("", "m1")
	want("first", "m1:>working")
	th := h.st.Threads[room.Name()+"|s1"]
	say(th, "m2")
	say(th, "m3")
	want("queued", "m2:>queued m3:>queued")
	h.st = nil // the daemon restarts: what waits is in the file
	h.Answered("s1")
	want("answered", "m1:working>done m2:queued>working")
	h.Answered("s1")
	h.Unanswered("s1", MarkFailed, false)
	want("failed", "m2:working>done m3:queued>working m2:done>failed")
	h.Unanswered("s1", MarkNone, true)
	want("stopped", "m3:working>")
	h.Answered("s1")
	want("nothing waits", "")

	h.Input = func(string, string, string) error { return errors.New("no") }
	say(th, "m4")
	want("not taken", "m4:>working m4:working>failed")
	b.fail = errors.New("Missing Permissions")
	h.Input = func(string, string, string) error { return nil }
	say(th, "m5")
	want("no permission", "m5:>working")
	h.Reply(ctx, "s1", "1", "still answers")
	if !slices.Contains(b.texts, "still answers") {
		t.Fatal(b.texts)
	}
}

func TestReactCallsOfEachApp(t *testing.T) {
	t.Parallel()
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_ = r.ParseForm()
		calls = append(calls, r.Method+" "+r.URL.Path+" "+string(body))
		_, _ = w.Write([]byte(`{"ok":true,"result":true}`))
	}))
	t.Cleanup(srv.Close)
	ctx := context.Background()
	d := &Discord{API: srv.URL, Token: dTok}
	if err := d.React(ctx, "500", "700/901", MarkWorking, MarkDone); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(calls, "|"); got != "PUT /channels/700/messages/901/reactions/✅/@me |DELETE /channels/700/messages/901/reactions/🔨/@me " {
		t.Fatal(got)
	}
	calls = nil
	s := &Slack{Base: srv.URL, Token: "x"}
	if err := s.React(ctx, "C1", "10.1", MarkNone, MarkQueued); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(calls, "|"); got != `POST /reactions.add {"channel":"C1","name":"hourglass_flowing_sand","timestamp":"10.1"}` {
		t.Fatal(got)
	}
}

func TestAnswersKeepTheirMarkdown(t *testing.T) {
	t.Parallel()
	in := "## Done\n**Two** things in `a*b*`, see [docs](https://x.io/a) <@U1>\n```go\n\tif a < b {}\n```"
	n := Note{Kind: KindChat, Text: in}
	if got := renderDiscord(n); got != "## Done\n**Two** things in `a*b*`, see docs (https://x.io/a) <@U1>\n```go\n    if a < b {}\n```" {
		t.Errorf("discord %q", got)
	}
	if got := render(n); got != "<b>Done</b>\n<b>Two</b> things in <code>a*b*</code>, see docs (https://x.io/a) &lt;@U1&gt;\n<pre>\n    if a &lt; b {}\n</pre>" {
		t.Errorf("telegram %q", got)
	}
	b, _ := json.Marshal(slackBlocks(n, nil))
	if s := string(b); !strings.Contains(s, `"type":"markdown"`) || strings.Contains(s, `\u003c@U1`) {
		t.Errorf("slack %s", s)
	}
	n.Kind = "blocked"
	if got := renderDiscord(n); strings.Contains(got, "**Two**") {
		t.Errorf("a note from outside keeps its Markdown escaped: %q", got)
	}
}

func TestLongCodeBlockIsClosedInEachMessage(t *testing.T) {
	t.Parallel()
	for _, first := range []string{"```go", "```" + strings.Repeat("x", 2500)} {
		b := &fakeBot{}
		room := &Room{Bot: b, Channel: Channel{App: "slack", ID: "C1", Mode: ModeChat}}
		h := hub(t, room)
		h.load()
		h.bind(room.Name(), "s1", "t1", true)
		h.Reply(context.Background(), "s1", "1", first+"\n"+strings.Repeat("line of code\n", 300)+"```\nend")
		if len(b.texts) < 3 {
			t.Fatal(len(b.texts))
		}
		for i, x := range b.texts {
			if strings.Count(x, "```")%2 != 0 {
				t.Errorf("message %d leaves a block open: %q", i, x)
			}
		}
	}
}

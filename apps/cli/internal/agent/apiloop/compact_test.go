package apiloop

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
)

func bigStep(ctx int64, c ToolCall) step {
	s := toolStep(c)
	s.reply.Usage = usage.Usage{Input: ctx}
	return s
}

func TestCompactsNearTheWindow(t *testing.T) {
	t.Parallel()
	p := &fakeProvider{steps: []step{
		bigStep(900, echoCall("1", "aaa")),
		{reply: Reply{Parts: []Part{{Text: "SUMMARY"}}, Stop: StopEnd}},
		endStep(),
	}}
	var r rec
	res, err := Run(context.Background(), p, Request{Messages: []Message{UserText("task")}}, echoTools{}, &r, Options{Sleep: noSleep, Compact: true, Window: 1000})
	if err != nil {
		t.Fatal(err)
	}
	last := p.seen[2].Messages
	if len(last) != 1 || !strings.Contains(last[0].Parts[0].Text, "task") || !strings.Contains(last[0].Parts[0].Text, "SUMMARY") {
		t.Fatalf("history after compaction: %+v", last)
	}
	if res.Turns != 2 {
		t.Fatalf("turns %d: the summary call is not a turn", res.Turns)
	}
}

func TestNoCompactionByDefault(t *testing.T) {
	t.Parallel()
	p := &fakeProvider{steps: []step{bigStep(900, echoCall("1", "aaa")), endStep()}}
	var r rec
	if _, err := Run(context.Background(), p, Request{Messages: []Message{UserText("task")}}, echoTools{}, &r, Options{Sleep: noSleep, Window: 1000}); err != nil {
		t.Fatal(err)
	}
	if len(p.seen[1].Messages) != 3 {
		t.Fatalf("history %d", len(p.seen[1].Messages))
	}
}

func TestCompactsOnOverflowAndRetries(t *testing.T) {
	t.Parallel()
	over := &StatusError{Code: 400, Err: errors.New("prompt is too long: 300000 tokens > 200000 maximum")}
	p := &fakeProvider{steps: []step{
		toolStep(echoCall("1", "aaa")),
		{err: over},
		{reply: Reply{Parts: []Part{{Text: "SUM"}}, Stop: StopEnd}},
		endStep(),
	}}
	var r rec
	res, err := Run(context.Background(), p, Request{Messages: []Message{UserText("task")}}, echoTools{}, &r, Options{Sleep: noSleep, Compact: true})
	if err != nil || res.Stop != StopEnd {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if len(p.seen[3].Messages) != 1 {
		t.Fatalf("retry history %+v", p.seen[3].Messages)
	}
}

func TestOverflowWithoutCompactFails(t *testing.T) {
	t.Parallel()
	over := &StatusError{Code: 400, Err: errors.New("context length exceeded")}
	p := &fakeProvider{steps: []step{{err: over}}}
	var r rec
	if _, err := Run(context.Background(), p, Request{Messages: []Message{UserText("q")}}, nil, &r, Options{Sleep: noSleep}); err == nil {
		t.Fatal("want the error")
	}
}

func TestMaxElapsedStopsTheRun(t *testing.T) {
	t.Parallel()
	now := time.Unix(0, 0)
	p := &fakeProvider{steps: []step{toolStep(echoCall("1", "a")), toolStep(echoCall("2", "b")), endStep()}}
	var r rec
	o := Options{Sleep: noSleep, MaxElapsed: time.Minute, Now: func() time.Time { n := now; now = now.Add(25 * time.Second); return n }}
	res, err := Run(context.Background(), p, Request{Messages: []Message{UserText("q")}}, echoTools{}, &r, o)
	if !errors.Is(err, ErrMaxElapsed) || res.Turns != 2 {
		t.Fatalf("turns=%d err=%v", res.Turns, err)
	}
}

// CompactPercent moves the point the loop compacts at: 949 of 1000 stays under 95%, 950 reaches it.
func TestCompactsAtCompactPercent(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		used    int64
		compact bool
	}{{949, false}, {950, true}} {
		p := &fakeProvider{steps: []step{
			bigStep(tc.used, echoCall("1", "aaa")),
			{reply: Reply{Parts: []Part{{Text: "SUMMARY"}}, Stop: StopEnd}},
			endStep(),
		}}
		var r rec
		if _, err := Run(context.Background(), p, Request{Messages: []Message{UserText("task")}}, echoTools{}, &r, Options{Sleep: noSleep, Compact: true, Window: 1000, CompactPercent: 95}); err != nil {
			t.Fatal(err)
		}
		m := p.seen[1].Messages
		last := m[len(m)-1].Parts
		if got := strings.Contains(last[len(last)-1].Text, compactPrompt); got != tc.compact {
			t.Errorf("used %d: compacted %v, want %v", tc.used, got, tc.compact)
		}
	}
}

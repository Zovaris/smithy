package live

import (
	"encoding/json"
	"strings"
	"testing"
)

type benchEvent struct {
	Kind, Session, Text string
}

var benchData = benchEvent{Kind: "session_text", Session: "s1", Text: strings.Repeat("x", 300)}

func fullHub() *Hub {
	h := NewHub()
	for range Keep {
		h.Publish("events", benchData)
	}
	return h
}

func TestFrameIsTheMarshaledEnvelope(t *testing.T) {
	h := NewHub()
	for _, name := range []string{"events", `session/"a"<b>`} {
		tp := h.topic(name)
		raw, _ := json.Marshal(benchData)
		got := h.encode(tp, 42, 1700000000000, raw)
		want, _ := json.Marshal(Msg{Topic: name, Seq: 42, Epoch: h.Epoch, TS: 1700000000000, Data: raw})
		if string(got.b) != string(want) || string(got.data()) != string(raw) {
			t.Fatalf("frame\n%s\nwant\n%s", got.b, want)
		}
	}
}

// BenchmarkPublishFullRing is one publish to a topic whose ring is full, with one subscriber.
func BenchmarkPublishFullRing(b *testing.B) {
	h := fullHub()
	s := newSub(1)
	h.topic("events").subs[s] = struct{}{}
	b.ReportAllocs()
	for b.Loop() {
		h.Publish("events", benchData)
		<-s.out
	}
}

// BenchmarkResumeFullRing is a client resuming from the oldest event the ring still holds.
func BenchmarkResumeFullRing(b *testing.B) {
	h := fullHub()
	since := h.Seq("events") - Keep
	b.ReportAllocs()
	for b.Loop() {
		s := newSub(Keep)
		h.subscribe(s, SubscribeParams{Topics: []string{"events"}, Since: map[string]int64{"events": since}, Epoch: h.Epoch})
		if len(s.out) != Keep {
			b.Fatalf("replayed %d", len(s.out))
		}
	}
}

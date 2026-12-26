package live

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/net/wsframe"
)

type client struct {
	t  *testing.T
	c  *wsframe.Conn
	id int64
}

func dial(t *testing.T, srv *httptest.Server) *client {
	t.Helper()
	u, _ := url.Parse(strings.Replace(srv.URL, "http", "ws", 1))
	c, err := wsframe.Dial(context.Background(), u, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return &client{t: t, c: c}
}

func (c *client) call(method string, params any) {
	c.t.Helper()
	c.id++
	p, _ := json.Marshal(params)
	b, _ := json.Marshal(Msg{ID: &c.id, Method: method, Params: p})
	if err := c.c.WriteText(b); err != nil {
		c.t.Fatal(err)
	}
}

func (c *client) next() Msg {
	c.t.Helper()
	b, err := c.c.Read(time.Now().Add(5 * time.Second))
	if err != nil {
		c.t.Fatal(err)
	}
	var m Msg
	if err := json.Unmarshal(b, &m); err != nil {
		c.t.Fatal(err)
	}
	return m
}

// reply reads until the reply to the last call, returning it and the pushes seen before it.
func (c *client) reply() (Msg, []Msg) {
	c.t.Helper()
	var pushed []Msg
	for {
		m := c.next()
		if m.ID != nil && *m.ID == c.id {
			return m, pushed
		}
		pushed = append(pushed, m)
	}
}

func serve(t *testing.T, h *Hub) *httptest.Server {
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func TestSubscribeAndPush(t *testing.T) {
	t.Parallel()
	h := NewHub()
	c := dial(t, serve(t, h))
	c.call("subscribe", SubscribeParams{Topics: []string{"a", "b"}})
	rep, pushed := c.reply()
	if rep.Error != nil || len(pushed) != 0 {
		t.Fatalf("reply %+v pushed %v", rep, pushed)
	}
	h.Publish("a", map[string]int{"n": 1})
	h.Publish("c", 1)
	h.Publish("b", 2)
	if m := c.next(); m.Topic != "a" || m.Seq != 1 || string(m.Data) != `{"n":1}` || m.Epoch != h.Epoch || m.TS == 0 {
		t.Fatalf("first %+v", m)
	}
	if m := c.next(); m.Topic != "b" || string(m.Data) != "2" {
		t.Fatalf("second %+v", m)
	}
	c.call("unsubscribe", UnsubscribeParams{Topics: []string{"a"}})
	c.reply()
	h.Publish("a", 3)
	h.Publish("b", 4)
	if m := c.next(); m.Topic != "b" || string(m.Data) != "4" {
		t.Fatalf("after unsubscribe %+v", m)
	}
}

func TestResumeReplaysMissed(t *testing.T) {
	t.Parallel()
	h := NewHub()
	for i := 1; i <= 5; i++ {
		h.Publish("s", i)
	}
	c := dial(t, serve(t, h))
	c.call("subscribe", SubscribeParams{Topics: []string{"s"}, Since: map[string]int64{"s": 3}, Epoch: h.Epoch})
	rep, pushed := c.reply()
	if len(pushed) != 2 || pushed[0].Seq != 4 || pushed[1].Seq != 5 {
		t.Fatalf("replay %+v", pushed)
	}
	b, _ := json.Marshal(rep.Result)
	if !strings.Contains(string(b), `"s":5`) {
		t.Fatalf("result %s", b)
	}
	if h.Stats().Resumes != 1 {
		t.Fatalf("stats %+v", h.Stats())
	}
}

func TestFromStartWithoutEpoch(t *testing.T) {
	t.Parallel()
	h := NewHub()
	h.Publish("s", 1)
	h.Publish("s", 2)
	c := dial(t, serve(t, h))
	c.call("subscribe", SubscribeParams{Topics: []string{"s"}, Since: map[string]int64{"s": 0}})
	_, pushed := c.reply()
	if len(pushed) != 2 {
		t.Fatalf("from start %+v", pushed)
	}
}

func TestSnapshotWhenTooFarBehindOrNewEpoch(t *testing.T) {
	t.Parallel()
	h := NewHub()
	h.Snapshot = func(topic string) (any, bool) { return map[string]string{"state": topic}, true }
	for i := 0; i < Keep+10; i++ {
		h.Publish("s", i)
	}
	srv := serve(t, h)
	for name, p := range map[string]SubscribeParams{
		"too old":   {Topics: []string{"s"}, Since: map[string]int64{"s": 3}, Epoch: h.Epoch},
		"new epoch": {Topics: []string{"s"}, Since: map[string]int64{"s": Keep + 5}, Epoch: "old"},
	} {
		c := dial(t, srv)
		c.call("subscribe", p)
		_, pushed := c.reply()
		if len(pushed) != 1 || pushed[0].Method != "snapshot" || pushed[0].Seq != Keep+10 || string(pushed[0].Data) != `{"state":"s"}` {
			t.Fatalf("%s: %+v", name, pushed)
		}
	}
	if got := h.Stats().Snapshots; got != 2 {
		t.Fatalf("snapshots %d", got)
	}
}

func TestRingKeepsLast(t *testing.T) {
	t.Parallel()
	h := NewHub()
	for i := 0; i < Keep*2+3; i++ {
		h.Publish("s", i)
	}
	tp := h.topics["s"]
	if len(tp.ring) != Keep || tp.at(0).seq != Keep+4 || tp.at(Keep-1).seq != 2*Keep+3 {
		t.Fatalf("ring %d %d %d", len(tp.ring), tp.at(0).seq, tp.at(Keep-1).seq)
	}
	for i := range Keep {
		f := tp.at(i)
		var m Msg
		if err := json.Unmarshal(f.b, &m); err != nil || m.Seq != f.seq || string(m.Data) != fmt.Sprint(Keep+3+i) || string(f.data()) != string(m.Data) {
			t.Fatalf("frame %d: %+v %v", i, m, err)
		}
	}
}

func TestBadCalls(t *testing.T) {
	t.Parallel()
	c := dial(t, serve(t, NewHub()))
	for method, code := range map[string]int{"nope": CodeNoMethod, "subscribe": CodeParams} {
		c.call(method, map[string]any{})
		if rep, _ := c.reply(); rep.Error == nil || rep.Error.Code != code {
			t.Fatalf("%s: %+v", method, rep)
		}
	}
	_ = c.c.WriteText([]byte("{"))
	if m := c.next(); m.Error == nil || m.Error.Code != CodeParse {
		t.Fatalf("parse: %+v", m)
	}
	c.call("ping", nil)
	if rep, _ := c.reply(); rep.Error != nil {
		t.Fatalf("ping %+v", rep)
	}
}

func TestSlowClientDropped(t *testing.T) {
	t.Parallel()
	h := NewHub()
	s := newSub(2)
	h.subscribe(s, SubscribeParams{Topics: []string{"s"}})
	for i := 0; i < 5; i++ {
		h.Publish("s", i)
	}
	select {
	case <-s.gone:
	default:
		t.Fatal("slow subscriber kept")
	}
	if h.Stats().Dropped != 1 {
		t.Fatalf("stats %+v", h.Stats())
	}
}

func TestSlowClientClosedWithTryLater(t *testing.T) {
	t.Parallel()
	h := NewHub()
	srv := serve(t, h)
	c := dial(t, srv)
	c.call("subscribe", SubscribeParams{Topics: []string{"s"}})
	c.reply()
	big := strings.Repeat("x", 64<<10)
	for i := 0; i < Queue*8; i++ {
		h.Publish("s", big)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		_, err := c.c.Read(deadline)
		if err != nil {
			break
		}
	}
	if h.Stats().Dropped == 0 {
		t.Fatal("never dropped")
	}
}

func TestNotAnUpgrade(t *testing.T) {
	t.Parallel()
	srv := serve(t, NewHub())
	res, err := srv.Client().Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 426 {
		t.Fatalf("status %d", res.StatusCode)
	}
}

func TestConcurrentPublishSubscribe(t *testing.T) {
	t.Parallel()
	h := NewHub()
	srv := serve(t, h)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			c := dial(t, srv)
			topic := fmt.Sprint("t", i%3)
			c.call("subscribe", SubscribeParams{Topics: []string{topic}, Since: map[string]int64{topic: 0}})
			c.reply()
			for j := 0; j < 20; j++ {
				h.Publish(topic, j)
			}
			c.call("unsubscribe", UnsubscribeParams{Topics: []string{topic}})
			c.reply()
		}(i)
	}
	wg.Wait()
	if h.Stats().Published != 160 {
		t.Fatalf("published %d", h.Stats().Published)
	}
}

func FuzzCall(f *testing.F) {
	f.Add([]byte(`{"id":1,"method":"subscribe","params":{"topics":["a"],"since":{"a":0}}}`))
	f.Add([]byte(`{"id":2,"method":"unsubscribe","params":{"topics":["a"]}}`))
	f.Add([]byte(`{"id":3,"method":"subscribe","params":{"topics":["a"],"since":{"a":-5},"epoch":"x"}}`))
	f.Add([]byte(`not json`))
	f.Fuzz(func(t *testing.T, b []byte) {
		h := NewHub()
		h.Publish("a", 1)
		s := newSub(Queue)
		rep := h.call(s, b)
		if rep != nil && rep.Error == nil && rep.Result == nil {
			t.Fatalf("reply with neither result nor error: %s", b)
		}
	})
}

func TestBacklogBatchesAndSkipsWhatItSent(t *testing.T) {
	t.Parallel()
	h := NewHub()
	stored := []Item{}
	for i := int64(1); i <= 450; i++ {
		stored = append(stored, Item{Seq: i, Data: i})
	}
	h.Backlog = func(topic string, since int64, _ bool) ([]Item, bool) {
		if topic != "events" {
			return nil, false
		}
		return stored[since:], true
	}
	srv := serve(t, h)
	a := dial(t, srv)
	a.call("subscribe", SubscribeParams{Topics: []string{"events"}})
	a.reply()
	b := dial(t, srv)
	b.call("subscribe", SubscribeParams{Topics: []string{"events"}, Since: map[string]int64{"events": 10}})
	_, pushed := b.reply()
	if len(pushed) != 3 || pushed[0].Method != "batch" || pushed[0].Seq != 210 || pushed[2].Seq != 450 {
		t.Fatalf("batches %+v", pushed)
	}
	var first []int
	_ = json.Unmarshal(pushed[0].Data, &first)
	if len(first) != Batch || first[0] != 11 {
		t.Fatalf("first batch %v", first[:3])
	}
	h.PublishAt("events", 450, 450)
	h.PublishAt("events", 451, 451)
	if m := a.next(); m.Seq != 450 {
		t.Fatalf("live subscriber missed 450: %+v", m)
	}
	if m := b.next(); m.Seq != 451 {
		t.Fatalf("backlog subscriber got a repeat: %+v", m)
	}
	if h.PublishAt("events", 3, 3) != 0 {
		t.Fatal("old seq published")
	}
}

// A compact backlog is only good whole: until its last batch the client is told it has nothing new.
// However long, it takes one place in the queue, so it never drops the client that asked for it.
func TestCompactBacklogIsWholeOrNothing(t *testing.T) {
	t.Parallel()
	h := NewHub()
	n := int64(Batch*(Queue+20) + 1)
	h.Backlog = func(_ string, since int64, compact bool) ([]Item, bool) {
		if !compact {
			t.Error("compact was not passed on")
		}
		var items []Item
		for i := since + 1; i <= n; i++ {
			items = append(items, Item{Seq: i, Data: i})
		}
		return items, true
	}
	c := dial(t, serve(t, h))
	c.call("subscribe", SubscribeParams{Topics: []string{"events"}, Since: map[string]int64{"events": 5}, Compact: true})
	rep, pushed := c.reply()
	if rep.Error != nil || len(pushed) != Queue+20 {
		t.Fatalf("%d batches, %+v", len(pushed), rep)
	}
	for i, m := range pushed {
		if want := map[bool]int64{true: n, false: 5}[i == len(pushed)-1]; m.Seq != want {
			t.Fatalf("batch %d says %d, want %d", i, m.Seq, want)
		}
	}
	if h.Stats().Dropped != 0 {
		t.Fatal("dropped")
	}
}

func TestSubscribers(t *testing.T) {
	t.Parallel()
	h := NewHub()
	a, b := newSub(1), newSub(1)
	h.subscribe(a, SubscribeParams{Topics: []string{"s"}})
	h.subscribe(b, SubscribeParams{Topics: []string{"s", "x"}})
	if h.Subscribers("s") != 2 || h.Subscribers("x") != 1 || h.Subscribers("none") != 0 {
		t.Fatal("counts")
	}
	h.unsubscribe(a, []string{"s"})
	h.mu.Lock()
	h.stats.Open++
	h.mu.Unlock()
	h.leave(b)
	if h.Subscribers("s") != 0 || h.Subscribers("x") != 0 {
		t.Fatal("after leave")
	}
}

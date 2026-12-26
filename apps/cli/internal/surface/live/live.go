// Package live is the daemon's live channel (ADR 0018): one WebSocket per client carrying any
// number of topics. Each topic numbers its events (seq) and keeps the last Keep of them so a client
// that reconnects with since=<seq> and the same epoch gets what it missed; one that is too far
// behind, or from before a restart, gets a snapshot instead.
package live

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strconv"
	"sync"
	"time"
)

// Keep is how many events a topic remembers for resume.
const Keep = 1000

// Queue is how many frames may wait for one client before it is dropped (it reconnects and resumes).
const Queue = 256

// Msg is the one envelope both directions use: a call {id, method, params}, its reply
// {id, result | error}, or a pushed event {topic, seq, epoch, ts, data} (method "snapshot" when
// data replaces the topic's state).
type Msg struct {
	ID     *int64          `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
	Result any             `json:"result,omitempty"`
	Error  *Error          `json:"error,omitempty"`
	Topic  string          `json:"topic,omitempty"`
	Seq    int64           `json:"seq,omitempty"`
	Epoch  string          `json:"epoch,omitempty"`
	TS     int64           `json:"ts,omitempty"`
	Data   json.RawMessage `json:"data,omitempty"`
}

// Error is a failed call.
type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Error codes, as in JSON-RPC 2.0.
const (
	CodeParse    = -32700
	CodeInvalid  = -32600
	CodeNoMethod = -32601
	CodeParams   = -32602
)

// SubscribeParams is the params of "subscribe": since maps a topic to the last seq the client has.
type SubscribeParams struct {
	Topics []string         `json:"topics"`
	Since  map[string]int64 `json:"since,omitempty"`
	Epoch  string           `json:"epoch,omitempty"`
	// Compact asks for a stored backlog in its short form (Backlog's compact): the same end, fewer events.
	Compact bool `json:"compact,omitempty"`
}

// SubscribeResult tells the client the epoch and, per topic, the seq it is now at.
type SubscribeResult struct {
	Epoch string           `json:"epoch"`
	Seq   map[string]int64 `json:"seq"`
}

// UnsubscribeParams is the params of "unsubscribe".
type UnsubscribeParams struct {
	Topics []string `json:"topics"`
}

// Methods maps each method name to its params and result types; tools/gen-ts reads it.
var Methods = map[string][2]any{
	"subscribe":   {SubscribeParams{}, SubscribeResult{}},
	"unsubscribe": {UnsubscribeParams{}, struct{}{}},
	"ping":        {struct{}{}, struct{}{}},
}

// Snapshot returns a topic's current state for a client that cannot resume; ok false means the
// topic has no state to send and the client should just reset.
type Snapshot func(topic string) (data any, ok bool)

// Item is one stored event a Backlog returns.
type Item struct {
	Seq  int64
	Data any
}

// Backlog returns a topic's events after since from durable storage (ok false: it has none), for
// a topic whose seq outlives the daemon, like the event log. compact lets it join and leave out
// events as long as reading the rest gives the same end. It runs with the hub locked and must not
// call Publish.
type Backlog func(topic string, since int64, compact bool) (items []Item, ok bool)

// Batch is how many backlog events go in one "batch" frame, and BatchBytes about how many bytes,
// so a frame stays under the readers' 1 MiB limit (one larger event goes alone).
const (
	Batch      = 200
	BatchBytes = 256 << 10
)

// Hub fans events out to subscribers. The zero value is not usable; use NewHub.
type Hub struct {
	Epoch    string
	Snapshot Snapshot
	Backlog  Backlog
	Now      func() time.Time

	mu     sync.Mutex
	topics map[string]*topic
	conns  map[*sub]struct{}
	stats  Stats
}

// Stats are counters for the measurement plan.
type Stats struct {
	Conns     int64 `json:"conns"`
	Open      int64 `json:"open"`
	Resumes   int64 `json:"resumes"`
	Snapshots int64 `json:"snapshots"`
	Dropped   int64 `json:"dropped"`
	Published int64 `json:"published"`
	Sent      int64 `json:"sent"`
}

type topic struct {
	seq    int64
	ring   []frame // circular, up to Keep; the oldest is at head once full
	head   int
	quoted []byte // the topic name as a JSON string
	subs   map[*sub]struct{}
}

// frame is one event encoded once: the whole envelope, with its data at b[off:len(b)-1].
type frame struct {
	seq int64
	b   []byte
	off int
}

func (f frame) data() []byte { return f.b[f.off : len(f.b)-1] }

// add keeps f, overwriting the oldest once the ring holds Keep.
func (t *topic) add(f frame) {
	if len(t.ring) < Keep {
		t.ring = append(t.ring, f)
		return
	}
	t.ring[t.head] = f
	t.head = (t.head + 1) % Keep
}

// at is the i-th oldest frame kept.
func (t *topic) at(i int) frame { return t.ring[(t.head+i)%len(t.ring)] }

// find is the kept frame with seq, if any.
func (t *topic) find(seq int64) (frame, bool) {
	n := len(t.ring)
	if n == 0 {
		return frame{}, false
	}
	if i := seq - t.at(0).seq; i >= 0 && i < int64(n) {
		if f := t.at(int(i)); f.seq == seq {
			return f, true
		}
	}
	for j := range n {
		if f := t.at(j); f.seq == seq {
			return f, true
		}
	}
	return frame{}, false
}

// encode builds a pushed event's envelope around raw, the same bytes json.Marshal of
// Msg{Topic, Seq, Epoch, TS, Data: raw} gives, without encoding raw again.
func (h *Hub) encode(t *topic, seq, ts int64, raw []byte) frame {
	epoch, _ := json.Marshal(h.Epoch)
	b := make([]byte, 0, len(raw)+len(t.quoted)+len(epoch)+64)
	b = append(b, `{"topic":`...)
	b = append(b, t.quoted...)
	b = append(b, `,"seq":`...)
	b = strconv.AppendInt(b, seq, 10)
	if h.Epoch != "" {
		b = append(b, `,"epoch":`...)
		b = append(b, epoch...)
	}
	if ts != 0 {
		b = append(b, `,"ts":`...)
		b = strconv.AppendInt(b, ts, 10)
	}
	b = append(b, `,"data":`...)
	off := len(b)
	b = append(b, raw...)
	b = append(b, '}')
	return frame{seq: seq, b: b, off: off}
}

type sub struct {
	after map[string]int64 // per topic, a seq the backlog already sent past the live stream (hub lock)
	out   chan [][]byte    // each a run of frames written together: a whole backlog takes one place
	once  sync.Once
	gone  chan struct{}
}

func newSub(n int) *sub {
	return &sub{after: map[string]int64{}, out: make(chan [][]byte, n), gone: make(chan struct{})}
}

func (s *sub) drop() { s.once.Do(func() { close(s.gone) }) }

// NewHub returns a hub with a fresh random epoch.
func NewHub() *Hub {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return &Hub{Epoch: hex.EncodeToString(b), Now: time.Now, topics: map[string]*topic{}}
}

func (h *Hub) topic(name string) *topic {
	t := h.topics[name]
	if t == nil {
		q, _ := json.Marshal(name)
		t = &topic{subs: map[*sub]struct{}{}, quoted: q}
		h.topics[name] = t
	}
	return t
}

// Publish adds one event to topic and sends it to every subscriber; it never blocks on a client.
func (h *Hub) Publish(name string, data any) int64 {
	return h.PublishAt(name, 0, data)
}

// PublishAt is Publish with the seq given (one from durable storage); 0 means the next one, and a
// seq not above the topic's last is ignored.
func (h *Hub) PublishAt(name string, seq int64, data any) int64 {
	raw, err := json.Marshal(data)
	if err != nil {
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	t := h.topic(name)
	switch {
	case seq == 0:
		t.seq++
	case seq <= t.seq:
		return 0
	default:
		t.seq = seq
	}
	f := h.encode(t, t.seq, h.Now().UnixMilli(), raw)
	t.add(f)
	h.stats.Published++
	for s := range t.subs {
		if t.seq > s.after[name] {
			h.send(s, f.b)
		}
	}
	return t.seq
}

// send queues frames for s as one, dropping s when its queue is full. Called with h.mu held.
func (h *Hub) send(s *sub, frames ...[]byte) {
	select {
	case <-s.gone:
	case s.out <- frames:
		h.stats.Sent += int64(len(frames))
	default:
		h.stats.Dropped++
		s.drop()
	}
}

// Close drops every client (they reconnect and resume elsewhere); for a daemon shutting down,
// since http.Server.Shutdown does not see hijacked connections.
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.conns {
		s.drop()
	}
}

// SetSeq starts a topic at a durable seq (the event log's last one at boot), so clients that
// already have it are up to date and older ones get the backlog.
func (h *Hub) SetSeq(name string, seq int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if t := h.topic(name); seq > t.seq {
		t.seq = seq
	}
}

// Subscribers is how many clients follow topic now.
func (h *Hub) Subscribers(name string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	if t := h.topics[name]; t != nil {
		return len(t.subs)
	}
	return 0
}

// Seq is the topic's last seq (0 when nothing was published).
func (h *Hub) Seq(name string) int64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	if t := h.topics[name]; t != nil {
		return t.seq
	}
	return 0
}

// Stats returns a copy of the counters.
func (h *Hub) Stats() Stats {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.stats
}

func (h *Hub) subscribe(s *sub, p SubscribeParams) SubscribeResult {
	res := SubscribeResult{Epoch: h.Epoch, Seq: map[string]int64{}}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, name := range p.Topics {
		t := h.topic(name)
		if _, on := t.subs[s]; on {
			res.Seq[name] = t.seq
			continue
		}
		since, has := p.Since[name]
		same := p.Epoch == h.Epoch || since == 0
		switch {
		case !has:
		case same && since >= 0 && since >= t.seq:
		case same && since >= 0 && len(t.ring) > 0 && since >= t.at(0).seq-1:
			h.stats.Resumes++
			for i := range len(t.ring) {
				if f := t.at(i); f.seq > since {
					h.send(s, f.b)
				}
			}
		case h.Backlog != nil && h.backlog(s, name, since, p.Compact):
			h.stats.Resumes++
		default:
			h.stats.Snapshots++
			m := Msg{Topic: name, Method: "snapshot", Seq: t.seq, Epoch: h.Epoch, TS: h.Now().UnixMilli()}
			if h.Snapshot != nil {
				if d, ok := h.Snapshot(name); ok {
					m.Data, _ = json.Marshal(d)
				}
			}
			b, _ := json.Marshal(m)
			h.send(s, b)
		}
		t.subs[s] = struct{}{}
		res.Seq[name] = t.seq
	}
	return res
}

// backlog sends since's backlog in batches; false when the topic has no durable backlog. A compact
// one only makes sense whole (an event may carry what earlier ones said), so every batch but the
// last says since: a client cut off in the middle asks for all of it again.
func (h *Hub) backlog(s *sub, name string, since int64, compact bool) bool {
	if since < 0 {
		return false
	}
	items, ok := h.Backlog(name, since, compact)
	if !ok {
		return false
	}
	t := h.topics[name]
	var frames [][]byte
	var part []byte
	n, last := 0, since
	flush := func(end bool) {
		if n == 0 {
			return
		}
		if last > t.seq {
			s.after[name] = last
		}
		seq := last
		if compact && !end {
			seq = since
		}
		b, _ := json.Marshal(Msg{Topic: name, Method: "batch", Seq: seq, Epoch: h.Epoch, TS: h.Now().UnixMilli()})
		frames = append(frames, slices.Concat(b[:len(b)-1], []byte(`,"data":[`), part, []byte("]}")))
		part, n = part[:0], 0
	}
	for _, it := range items {
		var raw []byte
		if f, ok := t.find(it.Seq); ok && !compact {
			raw = f.data()
		} else if b, err := json.Marshal(it.Data); err == nil {
			raw = b
		} else {
			continue
		}
		if n == Batch || n > 0 && len(part)+len(raw) > BatchBytes {
			flush(false)
		}
		if n > 0 {
			part = append(part, ',')
		}
		part, last = append(part, raw...), it.Seq
		n++
	}
	flush(true)
	if len(frames) > 0 {
		h.send(s, frames...)
	}
	return true
}

func (h *Hub) unsubscribe(s *sub, names []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, name := range names {
		if t := h.topics[name]; t != nil {
			delete(t.subs, s)
		}
	}
}

func (h *Hub) leave(s *sub) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, t := range h.topics {
		delete(t.subs, s)
	}
	delete(h.conns, s)
	h.stats.Open--
}

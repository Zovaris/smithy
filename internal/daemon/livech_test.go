//go:build harness

package daemon

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/internal/gitx"
	livech "github.com/Zovaris/smithy/internal/live"
	"github.com/Zovaris/smithy/internal/store"
	"github.com/Zovaris/smithy/internal/wsframe"
)

func liveDial(t *testing.T, base, query string, hdr http.Header) (*wsframe.Conn, error) {
	t.Helper()
	u, _ := url.Parse(strings.Replace(base, "http", "ws", 1) + "/v1/live" + query)
	return wsframe.Dial(context.Background(), u, hdr)
}

func liveNext(t *testing.T, c *wsframe.Conn) livech.Msg {
	t.Helper()
	b, err := c.Read(time.Now().Add(5 * time.Second))
	if err != nil {
		t.Fatal(err)
	}
	var m livech.Msg
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestLiveEventsBacklogThenPush(t *testing.T) {
	sv, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	if _, err := sv.Append("note", "", map[string]string{"n": "before"}); err != nil {
		t.Fatal(err)
	}
	c, err := liveDial(t, hs.URL, "?token="+testToken, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.WriteText([]byte(`{"id":1,"method":"subscribe","params":{"topics":["events"],"since":{"events":0}}}`))
	m := liveNext(t, c)
	if m.Method != "batch" || m.Seq != 1 || !strings.Contains(string(m.Data), "before") {
		t.Fatalf("backlog %+v %s", m, m.Data)
	}
	if m := liveNext(t, c); m.ID == nil || m.Error != nil {
		t.Fatalf("reply %+v", m)
	}
	if _, err := sv.Append("note", "", map[string]string{"n": "after"}); err != nil {
		t.Fatal(err)
	}
	m = liveNext(t, c)
	if m.Topic != TopicEvents || m.Seq != 2 || !strings.Contains(string(m.Data), "after") {
		t.Fatalf("push %+v %s", m, m.Data)
	}
	if sv.Clients() != 1 {
		t.Fatalf("clients %d", sv.Clients())
	}
}

func TestLiveNeedsTokenAndOrigin(t *testing.T) {
	t.Parallel()
	_, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	if _, err := liveDial(t, hs.URL, "", nil); err == nil {
		t.Fatal("no token accepted")
	}
	if _, err := liveDial(t, hs.URL, "?token=wrong", nil); err == nil {
		t.Fatal("wrong token accepted")
	}
	if _, err := liveDial(t, hs.URL, "?token="+testToken, http.Header{"Origin": {"http://evil.example"}}); err == nil {
		t.Fatal("foreign origin accepted")
	}
	c, err := liveDial(t, hs.URL, "", http.Header{"Authorization": {"Bearer " + testToken}})
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
}

func TestMetricsCountRoutes(t *testing.T) {
	t.Parallel()
	_, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	for i := 0; i < 3; i++ {
		do(t, "GET", hs.URL+"/v1/state", "", auth).Body.Close()
	}
	res := do(t, "GET", hs.URL+"/v1/metrics", "", auth)
	defer res.Body.Close()
	var m Metrics
	if err := json.NewDecoder(res.Body).Decode(&m); err != nil {
		t.Fatal(err)
	}
	if m.Requests["GET /v1/state"] != 3 {
		t.Fatalf("requests %v", m.Requests)
	}
}

func followOne(t *testing.T, base string) *store.Event {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	got := make(chan ClientMsg, 16)
	go (&Client{Base: base, Token: testToken, Retry: 20 * time.Millisecond}).Follow(ctx, 0, got)
	for {
		select {
		case m := <-got:
			if m.Event != nil {
				return m.Event
			}
		case <-ctx.Done():
			t.Fatal("no event")
			return nil
		}
	}
}

func TestFollowUsesTheLiveChannel(t *testing.T) {
	t.Parallel()
	sv, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	if _, err := sv.Append("log", "", map[string]string{"line": "one"}); err != nil {
		t.Fatal(err)
	}
	if e := followOne(t, hs.URL); e.Seq != 1 {
		t.Fatalf("event %+v", e)
	}
	if sv.Hub().Stats().Conns == 0 {
		t.Fatal("Follow did not use /v1/live")
	}
}

func TestFollowFallsBackToSSEOnAnOlderDaemon(t *testing.T) {
	t.Parallel()
	sv, _ := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	old := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/live" {
			http.NotFound(w, r)
			return
		}
		sv.Handler().ServeHTTP(w, r)
	}))
	defer old.Close()
	if _, err := sv.Append("log", "", map[string]string{"line": "one"}); err != nil {
		t.Fatal(err)
	}
	if e := followOne(t, old.URL); e.Seq != 1 {
		t.Fatalf("event %+v", e)
	}
}

func TestChangedPublishesOnlyDifferences(t *testing.T) {
	sv, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	c, err := liveDial(t, hs.URL, "?token="+testToken, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.WriteText([]byte(`{"id":1,"method":"subscribe","params":{"topics":["tend"]}}`))
	if m := liveNext(t, c); m.ID == nil {
		t.Fatalf("reply %+v", m)
	}
	if !sv.Changed(TopicTend, map[string]int{"a": 1}) || sv.Changed(TopicTend, map[string]int{"a": 1}) || !sv.Changed(TopicTend, map[string]int{"a": 2}) {
		t.Fatal("Changed should publish the first value and each difference only")
	}
	for want := int64(1); want <= 2; want++ {
		if m := liveNext(t, c); m.Topic != TopicTend || m.Seq != want {
			t.Fatalf("push %d: %+v", want, m)
		}
	}
}

func TestTendTickPublishesWhenAPRMoves(t *testing.T) {
	t.Parallel()
	sv, _ := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	status := "wait"
	sv.Tend = &Tender{
		Mode:    func() string { return "watch" },
		Sources: func() []TendRef { return []TendRef{{URL: "https://github.com/o/r/pull/1"}} },
		Fetch:   func(TendRef) (gitx.PRState, error) { return gitx.PRState{Action: status}, nil },
		Alive:   func(int) bool { return false },
	}
	sv.Tend.OnTick = sv.tendChanged
	before := sv.Hub().Seq(TopicTend)
	sv.Tend.Tick()
	sv.Tend.Tick()
	if got := sv.Hub().Seq(TopicTend) - before; got != 1 {
		t.Fatalf("same state twice: %d pushes", got)
	}
	status = "done"
	sv.Tend.Tick()
	if got := sv.Hub().Seq(TopicTend) - before; got != 2 {
		t.Fatalf("after a change: %d pushes", got)
	}
}

func TestLinkEventsTouchTheLinksTopic(t *testing.T) {
	t.Parallel()
	sv, _ := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	h := sv.Hub()
	for _, k := range []string{KindSessionLinks, KindSessionLink, "note"} {
		if _, err := sv.Append(k, "s-1", map[string]string{}); err != nil {
			t.Fatal(err)
		}
	}
	deadline := time.Now().Add(5 * time.Second)
	for h.Seq(TopicLinks) < 1 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := h.Seq(TopicLinks); got < 1 || got > 2 {
		t.Fatalf("links topic pushes: %d", got)
	}
}

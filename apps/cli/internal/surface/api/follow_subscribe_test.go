package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/net/wsframe"
	livech "github.com/Zovaris/smithy/apps/cli/internal/surface/live"
)

// Connected must mean the daemon has the subscription: a notice published between the
// subscribe request and the daemon's reply would otherwise be lost (TestClientFollowsTheInbox).
func TestFollowSaysConnectedOnlyAfterTheSubscribeReply(t *testing.T) {
	replied := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := wsframe.Accept(w, r)
		if err != nil {
			return
		}
		defer c.Close()
		b, err := c.Read(time.Time{})
		if err != nil {
			return
		}
		var m livech.Msg
		_ = json.Unmarshal(b, &m)
		time.Sleep(300 * time.Millisecond)
		rep, _ := json.Marshal(livech.Msg{ID: m.ID, Result: livech.SubscribeResult{}})
		close(replied)
		_ = c.WriteText(rep)
		_, _ = c.Read(time.Time{})
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out := make(chan ClientMsg, 8)
	go (&Client{Base: srv.URL}).Follow(ctx, 0, out)
	for {
		select {
		case m := <-out:
			if m.Connected {
				select {
				case <-replied:
					return
				default:
					t.Fatal("Connected before the daemon answered the subscribe")
				}
			}
		case <-ctx.Done():
			t.Fatal("never connected")
		}
	}
}

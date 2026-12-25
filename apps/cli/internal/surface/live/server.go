package live

import (
	"encoding/json"
	"errors"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/net/wsframe"
)

// Ping is how often the server pings; a client that misses two pongs is dropped.
var Ping = 30 * time.Second

// ServeHTTP upgrades to a WebSocket and serves calls until the client goes away. Auth and origin
// checks belong to the caller's middleware, as for every other route.
func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c, err := wsframe.Accept(w, r)
	if err != nil {
		return
	}
	s := newSub(Queue)
	h.mu.Lock()
	h.stats.Conns++
	h.stats.Open++
	if h.conns == nil {
		h.conns = map[*sub]struct{}{}
	}
	h.conns[s] = struct{}{}
	h.mu.Unlock()
	var pong atomic.Int64
	pong.Store(time.Now().UnixNano())
	c.OnPong = func() { pong.Store(time.Now().UnixNano()) }
	defer h.leave(s)

	done := make(chan struct{})
	go func() {
		defer close(done)
		t := time.NewTicker(Ping)
		defer t.Stop()
		for {
			select {
			case frames := <-s.out:
				for _, b := range frames {
					if c.WriteText(b) != nil {
						c.Close()
						return
					}
					pong.Store(time.Now().UnixNano()) // it reads: a long backlog on a slow line is not a lost client
				}
			case <-t.C:
				if time.Since(time.Unix(0, pong.Load())) > 2*Ping+Ping/2 || c.Ping() != nil {
					c.Close()
					return
				}
			case <-s.gone:
				_ = c.CloseWith(wsframe.CloseTryLater, "too slow, resume")
				return
			case <-r.Context().Done():
				_ = c.CloseWith(wsframe.ClosePolicy, "access revoked")
				return
			}
		}
	}()

	for {
		b, err := c.Read(time.Time{})
		if err != nil {
			if errors.Is(err, wsframe.ErrTooBig) {
				_ = c.CloseWith(wsframe.CloseTooBig, "message too large")
			}
			break
		}
		pong.Store(time.Now().UnixNano())
		if rep := h.call(s, b); rep != nil {
			out, _ := json.Marshal(rep)
			h.mu.Lock()
			h.send(s, out)
			h.mu.Unlock()
		}
	}
	s.drop()
	c.Close()
	<-done
}

// call runs one client message; it returns the reply, or nil when there is none to send.
func (h *Hub) call(s *sub, b []byte) *Msg {
	var m Msg
	if err := json.Unmarshal(b, &m); err != nil {
		return &Msg{Error: &Error{CodeParse, "parse error"}}
	}
	if m.ID == nil {
		return nil
	}
	rep := &Msg{ID: m.ID}
	bad := func(code int, msg string) *Msg { rep.Error = &Error{code, msg}; return rep }
	switch m.Method {
	case "subscribe":
		var p SubscribeParams
		if json.Unmarshal(m.Params, &p) != nil || len(p.Topics) == 0 {
			return bad(CodeParams, "subscribe needs topics")
		}
		rep.Result = h.subscribe(s, p)
	case "unsubscribe":
		var p UnsubscribeParams
		if json.Unmarshal(m.Params, &p) != nil {
			return bad(CodeParams, "unsubscribe needs topics")
		}
		h.unsubscribe(s, p.Topics)
		rep.Result = struct{}{}
	case "ping":
		rep.Result = struct{}{}
	case "":
		return bad(CodeInvalid, "no method")
	default:
		return bad(CodeNoMethod, "no method "+m.Method)
	}
	return rep
}

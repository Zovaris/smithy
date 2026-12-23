package daemon

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// remoteCall bounds one chat action sent to a saved server.
const remoteCall = 20 * time.Second

// HubRemotes is the chat hub's view of the saved servers: each one's actions go over its API
// with its device token. A server named "local" is the hub itself and is left out.
func (sv *Server) HubRemotes() map[string]connect.Backend {
	ss, err := sv.servers()
	if err != nil {
		return nil
	}
	out := map[string]connect.Backend{}
	for _, s := range ss {
		if s.Name == "" || s.Name == connect.Local {
			continue
		}
		out[s.Name] = remoteBackend(s)
	}
	return out
}

func remoteBackend(s RemoteServer) connect.Backend {
	c := &Client{Base: s.URL, Token: s.Token}
	wrap := func(err error) error {
		if err == nil {
			return nil
		}
		return fmt.Errorf("%s: %s", s.Name, text.Clean(err.Error()))
	}
	call := func(path string, body any) error {
		ctx, cancel := context.WithTimeout(context.Background(), remoteCall)
		defer cancel()
		b, _ := json.Marshal(body)
		r, err := c.NewRequest(ctx, "POST", path, b)
		if err != nil {
			return err
		}
		res, err := c.HTTPClient().Do(r)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		if res.StatusCode/100 != 2 {
			var e struct{ Error string }
			_ = json.NewDecoder(http.MaxBytesReader(nil, res.Body, 4<<10)).Decode(&e)
			if e.Error == "" {
				e.Error = res.Status
			}
			return errors.New(e.Error)
		}
		return nil
	}
	return connect.Backend{
		Answer: func(id, answer, by string) error {
			ctx, cancel := context.WithTimeout(context.Background(), remoteCall)
			defer cancel()
			_, err := c.Decide(ctx, id, answer)
			return wrap(err)
		},
		Input: func(session, msg, by string) error {
			return wrap(call("/v1/chat/input", map[string]string{"session": session, "text": msg}))
		},
		Intake: func(q connect.Request) error {
			return wrap(call("/v1/chat/intake", chatIdea{ID: q.ID, Idea: q.Text, Source: q.Source, By: q.By, Name: q.Name, URL: q.URL, From: q.From}))
		},
		Start: func(q connect.Request) (string, error) {
			ctx, cancel := context.WithTimeout(context.Background(), remoteCall)
			defer cancel()
			s, err := c.StartSession(ctx, "", "", q.Text)
			return s.ID, wrap(err)
		},
		Free: FreeAnswer,
	}
}

// chatInput is POST /v1/chat/input ({"session","text"}): a reply from a chat thread that a hub
// daemon relays, recorded as Input records a local one.
func (sv *Server) chatInput(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	var req struct{ Session, Text string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxMessage+4<<10)).Decode(&req); err != nil || req.Session == "" || req.Text == "" {
		writeJSON(w, 400, map[string]string{"error": "body must be {\"session\":…,\"text\":…}"})
		return
	}
	if err := sv.Input(req.Session, req.Text, r.Header.Get("X-Smithy-Who")); err != nil {
		sessionErr(w, err)
		return
	}
	writeJSON(w, 202, map[string]string{"session": req.Session})
}

// chatIdea is the body of POST /v1/chat/intake, a connect.Request on the wire. Only idea is
// needed, or from: the session or idea in whose thread it was written.
type chatIdea struct {
	ID      string `json:"id,omitempty"`
	Idea    string `json:"idea"`
	Source  string `json:"source,omitempty"`
	By      string `json:"by,omitempty"`
	Name    string `json:"name,omitempty"`
	URL     string `json:"url,omitempty"`
	Project string `json:"project,omitempty"`
	From    string `json:"from,omitempty"`
}

// chatIntake is POST /v1/chat/intake (chatIdea): an idea a hub daemon relays from chat, or one from
// any other source.
func (sv *Server) chatIntake(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	var req chatIdea
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&req); err != nil || req.Idea == "" && req.From == "" {
		writeJSON(w, 400, map[string]string{"error": "body must be {\"idea\":…}"})
		return
	}
	if err := sv.Intake(connect.Request{ID: req.ID, Text: req.Idea, Source: req.Source, By: cmp.Or(req.By, r.Header.Get("X-Smithy-Who")), Name: req.Name, URL: req.URL, Project: req.Project, From: req.From}); err != nil {
		writeJSON(w, 409, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 202, map[string]string{"status": "queued"})
}

func remoteNotesSource(name string) string { return notesSource + ":" + name }

// RunRemoteNotes follows every saved server's event log into h until ctx ends, starting a
// follower for a server once it is saved and stopping it once it is removed (checked every
// interval). Each follower resumes from its own cursor; its first run starts at the server's
// newest event, so history is not replayed.
func (sv *Server) RunRemoteNotes(ctx context.Context, h *connect.Hub, every time.Duration) {
	running := map[string]context.CancelFunc{}
	defer func() {
		for _, stop := range running {
			stop()
		}
	}()
	for ctx.Err() == nil {
		ss, err := sv.servers()
		if err == nil {
			want := map[string]RemoteServer{}
			for _, s := range ss {
				if s.Name != "" && s.Name != connect.Local {
					want[s.Name] = s
				}
			}
			for name, stop := range running {
				if _, ok := want[name]; !ok {
					stop()
					delete(running, name)
				}
			}
			for name, s := range want {
				if running[name] == nil {
					fctx, stop := context.WithCancel(ctx)
					running[name] = stop
					go sv.followServer(fctx, h, s)
				}
			}
		}
		select {
		case <-ctx.Done():
		case <-time.After(every):
		}
	}
}

// followServer turns one saved server's events into notes through h until ctx ends.
func (sv *Server) followServer(ctx context.Context, h *connect.Hub, s RemoteServer) {
	src := remoteNotesSource(s.Name)
	c := &Client{Base: s.URL, Token: s.Token}
	logged := ""
	logf := func(msg string) {
		if msg != logged && msg != "" && sv.log != nil {
			sv.log("notes " + s.Name + ": " + text.Clean(msg))
		}
		logged = msg
	}
	cur, err := sv.st.Cursor(src)
	for cur == "" && ctx.Err() == nil {
		if err == nil {
			rctx, cancel := context.WithTimeout(ctx, remoteCall)
			var st State
			st, err = c.State(rctx)
			cancel()
			if err == nil {
				cur = strconv.FormatInt(st.LastSeq, 10)
				_, err = sv.st.AppendCursor(nil, src, cur)
			}
		}
		if err != nil {
			logf(err.Error())
			select {
			case <-ctx.Done():
			case <-time.After(30 * time.Second):
			}
			cur, err = sv.st.Cursor(src)
		}
	}
	from, _ := strconv.ParseInt(cur, 10, 64)
	out := make(chan ClientMsg, 64)
	go c.Follow(ctx, from, out)
	buf := map[string]string{}
	for {
		select {
		case <-ctx.Done():
			return
		case m := <-out:
			switch {
			case m.Err != nil:
				logf(m.Err.Error())
			case m.Connected:
				logf("")
			case m.Event != nil:
				noteEvent(ctx, h, s.Name, buf, *m.Event)
				if _, err := sv.st.AppendCursor(nil, src, strconv.FormatInt(m.Event.Seq, 10)); err != nil {
					logf(err.Error())
				}
			}
		}
	}
}

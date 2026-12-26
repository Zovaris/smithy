package daemon

import (
	"bytes"
	"encoding/json"

	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	livech "github.com/Zovaris/smithy/apps/cli/internal/surface/live"
)

// replaced are the kinds whose newest event of a session is all a reader keeps of them.
var replaced = map[string]bool{KindSessionDiff: true, KindSessionChanges: true, KindSessionCache: true, KindSessionLimits: true, KindSessionLinks: true}

// unread are the kinds that change nothing in what a page shows: the workers' raw log and the record
// that an answer was handed back.
var unread = map[string]bool{"event": true, KindRouted: true}

// historyLogs is how many log lines a page keeps (apps/web/src/lib/store.ts).
const historyLogs = 200

// textRun is a session's streamed answer while its parts are joined.
type textRun struct {
	at   int // its place in the list, -1 until a second part comes
	body []byte
}

// shortHistory is the event log after since as few events as give a reader that folds them the same
// end: an answer that was streamed in hundreds of parts comes in two (the first says when it began),
// what a later event replaces is left out. An event keeps the seq of the last one it stands for.
func (sv *Server) shortHistory(since int64) ([]livech.Item, error) {
	var out []*store.Event // nil: a later one stands for it
	runs := map[string]*textRun{}
	newest := map[string]int{}
	var logs []int
	err := sv.st.Each(since, func(e store.Event) error {
		if unread[e.Kind] {
			return nil
		}
		if e.Kind == KindSessionText {
			if body, ok := plainText(e.Data); ok {
				r := runs[e.Session]
				if r == nil {
					runs[e.Session] = &textRun{at: -1}
					out = append(out, &e)
					return nil
				}
				if r.at >= 0 {
					out[r.at] = nil
				}
				r.at, r.body = len(out), append(r.body, body...)
				e.Data = nil
				out = append(out, &e)
				return nil
			}
		}
		if e.Session == "" && e.Kind == KindAsked { // its id names the session
			for s := range runs {
				endRun(out, runs, s)
			}
		} else {
			endRun(out, runs, e.Session)
		}
		switch {
		case replaced[e.Kind]:
			k := e.Kind + " " + e.Session
			if i, ok := newest[k]; ok {
				out[i] = nil
			}
			newest[k] = len(out)
		case e.Kind == "log":
			if logs = append(logs, len(out)); len(logs) > historyLogs {
				out[logs[0]], logs = nil, logs[1:]
			}
		}
		out = append(out, &e)
		return nil
	})
	if err != nil {
		return nil, err
	}
	for s := range runs {
		endRun(out, runs, s)
	}
	items := make([]livech.Item, 0, len(out))
	for _, e := range out {
		if e != nil {
			items = append(items, livech.Item{Seq: e.Seq, Data: *e})
		}
	}
	return items, nil
}

func endRun(out []*store.Event, runs map[string]*textRun, session string) {
	r := runs[session]
	if r == nil {
		return
	}
	if r.at >= 0 {
		out[r.at].Data = json.RawMessage(`{"text":"` + string(r.body) + `"}`)
	}
	delete(runs, session)
}

// plainText is the inside of the JSON string in {"text":"…"}, the way the daemon writes a part of an
// answer; two of them side by side are the inside of the joined string. ok false: it says more.
func plainText(b []byte) (inside []byte, ok bool) {
	b, ok = bytes.CutPrefix(b, []byte(`{"text":"`))
	if !ok {
		return nil, false
	}
	if b, ok = bytes.CutSuffix(b, []byte(`"}`)); !ok {
		return nil, false
	}
	for i := 0; i < len(b); i++ {
		switch b[i] {
		case '\\':
			i++
		case '"':
			return nil, false
		}
	}
	return b, true
}

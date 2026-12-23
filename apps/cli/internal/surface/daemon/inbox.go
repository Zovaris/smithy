package daemon

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// TopicNotices pushes a new notice (the notice itself) and {"read": reader} or {"id": n} when
// marks or an answer changed: clients read /v1/notices again.
const TopicNotices = "notices"

// Session turn ends are inbox kinds; chat connectors take them only when connect.<name>.kinds
// names them.
const (
	KindSessionDone   = "session_done"
	KindSessionFailed = "session_failed"
)

// inboxKinds is the kinds the hub sends to name: the inbox keeps every default kind plus session
// ends whatever notify.kinds says (muting kinds in the inbox is later work); others use connect.Kinds.
func inboxKinds(name string) map[string]bool {
	if name != "inbox" {
		return connect.Kinds(name)
	}
	k := map[string]bool{KindSessionDone: true, KindSessionFailed: true, connect.KindIdea: true}
	for _, x := range connect.DefaultKinds() {
		k[x] = true
	}
	return k
}

// Inbox is the "inbox" connector: it keeps every note in the store so the bell panel and /inbox
// list what happened. The same note drives the toast (from the live event) and the push.
type Inbox struct{ sv *Server }

// Inbox is the daemon's inbox connector.
func (sv *Server) Inbox() *Inbox { return &Inbox{sv: sv} }

// Name is the connector name.
func (in *Inbox) Name() string { return "inbox" }

// Thread keeps the session as its own thread.
func (in *Inbox) Thread(_ context.Context, session, _ string) (string, error) { return session, nil }

// chatHints are what the hub and NoteOf add for chat threads; the inbox answers elsewhere.
var chatHints = []string{"Or reply to this message to answer in your own words.", "Reply in this thread to answer.", replyChanges}

// Send keeps n and publishes it; the ref is the notice id.
func (in *Inbox) Send(_ context.Context, _ string, n connect.Note, _ []connect.Button) (string, error) {
	body := n.Text
	for _, hint := range chatHints {
		body = strings.TrimSpace(strings.TrimSuffix(body, hint))
	}
	session, link := unqualify(n.Server, n.Session), n.URL
	if connect.IsIdea(session) {
		session = "" // there is none to open
		for _, w := range strings.Fields(body) {
			if link == "" && strings.HasPrefix(w, "https://") {
				link = w // of several issues, the first
			}
		}
	}
	got, err := in.sv.st.AddNotice(store.Notice{Key: n.Key, Kind: n.Kind, Server: n.Server, Session: session,
		Title: text.Cut(n.Title, 200), Text: text.Cut(body, 2000), URL: link, Decision: unqualify(n.Server, n.Decision)})
	if err != nil {
		return "", err
	}
	in.sv.Hub().Publish(TopicNotices, got)
	return strconv.FormatInt(got.ID, 10), nil
}

// Update records a decision's answer: the hub appends "Answered: <answer> (by <who>)".
func (in *Inbox) Update(_ context.Context, ref string, n connect.Note) error {
	id, err := strconv.ParseInt(ref, 10, 64)
	if err != nil {
		return nil
	}
	_, ans, ok := strings.Cut(n.Text, "\nAnswered: ")
	if !ok {
		return nil
	}
	if err := in.sv.st.AnswerNotice(id, text.Cut(ans, 300)); err != nil {
		return err
	}
	in.sv.Hub().Publish(TopicNotices, map[string]int64{"id": id})
	return nil
}

// Receive waits for ctx: the inbox is answered through the decisions API, not here.
func (in *Inbox) Receive(ctx context.Context) ([]connect.Inbound, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

// unqualify is id as server itself names it: the hub keys a saved server's ids "<server>|<id>",
// and a client opens them on that server.
func unqualify(server, id string) string {
	if server == "" {
		return id
	}
	return strings.TrimPrefix(id, server+"|")
}

// sessionNote is a session's turn end as a note: done or failed, keyed by its event.
func sessionNote(e store.Event, title string) (connect.Note, bool) {
	var d map[string]string
	if json.Unmarshal(e.Data, &d) != nil {
		return connect.Note{}, false
	}
	n := connect.Note{Key: "session|" + e.Session + "|" + strconv.FormatInt(e.Seq, 10), Session: e.Session}
	switch d["status"] {
	case StatusDone:
		n.Kind, n.Title = KindSessionDone, "Session done"
	case StatusFailed:
		n.Kind, n.Title, n.Text = KindSessionFailed, "Session failed", line1(d["detail"], 300)
	default:
		return connect.Note{}, false
	}
	if title != "" {
		n.Title += " · " + line1(title, 80)
	}
	return n, true
}

// sessionTitle is session id's title, "" when unknown.
func (sv *Server) sessionTitle(id string) string {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	if l := sv.sessions[id]; l != nil {
		return l.s.Title
	}
	return ""
}

// reader is whose read marks a request uses: its paired device, else its login ("local" for
// this machine's token, so the TUI and the local web share them).
func reader(r *http.Request) string {
	if d := r.Header.Get("X-Smithy-Device"); d != "" {
		return "device:" + d
	}
	return r.Header.Get("X-Smithy-Who")
}

// MaxNoticesShown caps one GET /v1/notices.
const MaxNoticesShown = 100

// listNotices is GET /v1/notices: {notices (newest first), unread} for the caller.
func (sv *Server) listNotices(w http.ResponseWriter, r *http.Request) {
	ns, unread, err := sv.st.Notices(reader(r), MaxNoticesShown)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"notices": ns, "unread": unread})
}

// readNotices is POST /v1/notices/read {ids}: marks them read for the caller (no ids: all). A
// read-only device may: the marks are its own.
func (sv *Server) readNotices(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	var b struct {
		IDs []int64 `json:"ids"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&b); err != nil || len(b.IDs) > store.MaxNotices {
		writeJSON(w, 400, map[string]string{"error": "bad request"})
		return
	}
	who := reader(r)
	if err := sv.st.MarkNoticesRead(who, b.IDs); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	sv.Hub().Publish(TopicNotices, map[string]string{"read": who})
	_, unread, err := sv.st.Notices(who, 0)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]int{"unread": unread})
}

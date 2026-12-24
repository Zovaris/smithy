package daemon

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/bots"
	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/notify"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
	"github.com/Zovaris/smithy/apps/cli/internal/work/report"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// KindInput is a user's message to a session (a reply in its chat thread).
const KindInput = "user_input"

const notesSource = "notes:connect"

// noteLine is the most runes that every chat app shows of one line of a note.
const noteLine = 500

func session(id string) string {
	kind, rest, _ := strings.Cut(id, ":")
	if kind == "perm" {
		s, _, _ := strings.Cut(rest, "/")
		return s
	}
	if kind != "merge" && kind != "decide" {
		return ""
	}
	p := strings.Split(rest, "/")
	if len(p) < 2 {
		return ""
	}
	return p[0] + "/" + p[1]
}

// NoteOf maps one store event to a notification. A ready or needs_decision stage is sent as the
// decision the daemon asks for it (with buttons), never twice.
func NoteOf(e store.Event) (connect.Note, bool) {
	switch e.Kind {
	case KindWorkflowNote:
		return workflowNoteOf(e)
	case KindAsked:
		var d Decision
		if json.Unmarshal(e.Data, &d) != nil || d.ID == "" {
			return connect.Note{}, false
		}
		n := connect.Note{Key: "asked|" + d.ID, Kind: "decision", Session: session(d.ID), Title: "Decision needed",
			Text: line1(d.Question, 500), Decision: d.ID, Options: d.Options, Multi: d.Multi}
		if strings.HasPrefix(d.ID, "perm:") {
			n.Text = lines(d.Question, 3500)
		}
		if d.Session != "" { // it is asked where that session talks
			n.Session = d.Session
		}
		if strings.HasPrefix(d.ID, events.SecretPrefix) {
			n.Title, n.Text = "Approve a call with a stored key", lines(d.Question, 3500)
		}
		_, _, isMode := modeOf(d.ID)
		_, _, isMerge := pullOf(d.ID)
		if _, isModel := modelOf(d.ID); isMode || isModel || isMerge || d.Starts != nil || d.Makes != nil {
			n.Title, n.Text, _ = strings.Cut(lines(d.Question, 1000), "\n")
		}
		if d.Makes != nil && strings.HasSuffix(n.Text, "…") { // all of it can be read before the yes
			n.File = &connect.Attachment{Name: d.Makes.Name + ".md", Text: d.Makes.Text}
		}
		// What a chat's line would cut is in a file, so nobody says yes to what they could not read.
		if n.File == nil && strings.HasPrefix(d.ID, "perm:") && len([]rune(d.Question)) > noteLine {
			n.File = &connect.Attachment{Name: "question.md", Text: d.Question}
		}
		if strings.HasPrefix(d.ID, "merge:") {
			n.Kind, n.Title = "pr_ready", "PR ready for review"
		}
		if len(d.Options) == 0 {
			n.Text += "\nReply in this thread to answer."
		}
		return n, true
	case "event":
		var ev events.Event
		if json.Unmarshal(e.Data, &ev) != nil {
			return connect.Note{}, false
		}
		if ev.Kind == "stage" && (ev.Detail == "ready" || ev.Detail == "needs_decision") {
			return connect.Note{}, false
		}
		sess := ""
		if ev.Batch != "" && ev.Item != "" {
			sess = ev.Batch + "/" + ev.Item
		}
		switch {
		case ev.Kind == "merged":
			return connect.Note{Key: "merged|" + sess + "|" + ev.PR, Kind: "pr_merged", Session: sess, Title: "PR merged · " + line1(ev.Item, 80), URL: ev.PR}, true
		case ev.Kind == "ci" && (ev.Detail == "red" || ev.Detail == "failing" || ev.Detail == "failure"):
			return connect.Note{Key: "ci_red|" + sess + "|" + ev.PR + "|" + ev.T.Format(time.RFC3339), Kind: "ci_red", Session: sess, Title: "CI red · " + line1(ev.Item, 80), URL: ev.PR}, true
		}
		a, ok := notify.Classify(ev)
		if !ok {
			return connect.Note{}, false
		}
		n := connect.Note{Key: a.Dedupe, Kind: a.Kind, Title: a.Label, Text: line1(a.Reason, 300), URL: a.Link}
		n.Session = sess
		if a.Key != "" {
			n.Title += " · " + line1(a.Key, 80)
		}
		return n, true
	}
	return connect.Note{}, false
}

// lines cleans each line of s (keeping the line breaks and leading indent) and caps it at n runes.
func lines(s string, n int) string {
	ls := strings.Split(s, "\n")
	for i, l := range ls {
		ls[i] = strings.Repeat(" ", len(l)-len(strings.TrimLeft(l, " "))) + text.Clean(l)
	}
	return text.Cut(strings.Join(ls, "\n"), n)
}

// Input records text from a chat thread as the session's user input.
func (sv *Server) Input(session, text, by string) error {
	sv.mu.Lock()
	_, ok := sv.sessions[session]
	sv.mu.Unlock()
	if ok {
		return sv.SendSession(session, text, by)
	}
	if strings.HasPrefix(session, sessionIDPrefix) {
		return errNoSession
	}
	_, err := sv.Append(KindInput, session, map[string]string{"text": text, "by": by, "via": "chat"})
	return err
}

// NotesOnce sends every store event since the notes cursor through h; an answered decision
// edits its messages. The first run starts at the newest event, so history is not replayed.
func (sv *Server) NotesOnce(ctx context.Context, h *connect.Hub) error {
	c, err := sv.st.Cursor(notesSource)
	if err != nil {
		return err
	}
	if c == "" {
		sv.mu.Lock()
		last := sv.lastSeq
		sv.mu.Unlock()
		_, err := sv.st.AppendCursor(nil, notesSource, strconv.FormatInt(last, 10))
		return err
	}
	from, _ := strconv.ParseInt(c, 10, 64)
	evs, err := sv.st.Since(from)
	if err != nil {
		return err
	}
	if sv.chatBuf == nil {
		sv.chatBuf = map[string]string{}
	}
	for _, e := range evs {
		if sv.routineNote(ctx, h, sv.chatBuf, e) {
			if _, err := sv.st.AppendCursor(nil, notesSource, strconv.FormatInt(e.Seq, 10)); err != nil {
				return err
			}
			continue
		}
		noteEvent(ctx, h, "", sv.chatBuf, e)
		if n, ok := sessionNote(e, sv.sessionTitle(e.Session)); e.Kind == KindSessionStatus && ok {
			h.Notify(ctx, n)
		}
		if _, err := sv.st.AppendCursor(nil, notesSource, strconv.FormatInt(e.Seq, 10)); err != nil {
			return err
		}
	}
	return nil
}

// noteEvent sends one event of server ("" is this daemon) through h: a chat session's text,
// an answered decision (editing its messages) or a note. A saved server's sessions, decisions and
// keys are qualified with its name, so they never meet this daemon's.
func noteEvent(ctx context.Context, h *connect.Hub, server string, buf map[string]string, e store.Event) {
	chatStatus(ctx, h, server, buf, e)
	switch {
	case e.Kind == KindSessionText || e.Kind == KindSessionMessage || e.Kind == KindSessionStatus || e.Kind == KindSessionCache || e.Kind == KindSessionTool:
		chatNote(ctx, h, server, buf, e)
	case e.Kind == KindAnswered:
		var o Outcome
		if json.Unmarshal(e.Data, &o) == nil {
			h.Resolve(ctx, connect.Qualify(server, o.ID), line1(o.Answer, 200), line1(o.By, 80))
		}
	default:
		n, ok := NoteOf(e)
		if !ok {
			return
		}
		if server != "" && server != connect.Local {
			if strings.HasPrefix(n.Decision, events.SecretPrefix) { // that server takes only a denial over its API
				n.Options, n.Text = []string{"deny"}, n.Text+"\n"+secretByAPI(n.Decision)
			}
			n.Server, n.Key = server, server+"|"+n.Key
			n.Session, n.Decision = connect.Qualify(server, n.Session), connect.Qualify(server, n.Decision)
		}
		h.Notify(ctx, n)
	}
}

// maxChatBuf caps how much of one turn's answer is kept for the chat thread (the end is kept).
const maxChatBuf = 64 << 10

// chatNote collects a chat session's text in buf and sends it back through h once its turn ends
// (the session stops working). Sessions not started from a chat channel are skipped.
func chatNote(ctx context.Context, h *connect.Hub, server string, buf map[string]string, e store.Event) {
	s := connect.Qualify(server, e.Session)
	if e.Session == "" || !h.IsChat(s) {
		return
	}
	seq := strconv.FormatInt(e.Seq, 10)
	if e.Kind == KindSessionTool { // what it says after using a tool is another paragraph
		if b := strings.TrimRight(buf[s], "\n "); b != "" {
			buf[s] = b + "\n\n"
		}
		return
	}
	if e.Kind == KindSessionCache { // a turn ended: each message gets its own answer, also when more wait
		mine, rest, _ := strings.Cut(buf["asked|"+s], ",")
		if mine != "itself" || !quiet(buf[s]) {
			h.Reply(ctx, s, seq, strings.ToValidUTF8(buf[s], ""))
		}
		delete(buf, s)
		if buf["asked|"+s] = rest; mine != "other" && mine != "itself" {
			h.Answered(s)
		}
		return
	}
	var d map[string]string
	if json.Unmarshal(e.Data, &d) != nil {
		return
	}
	if working := e.Kind == KindSessionText || d["status"] == StatusWorking; working && time.Since(e.Time) < 30*time.Second {
		h.Typing(ctx, s)
	}
	if e.Kind == KindSessionMessage {
		if d["role"] == "agent" && buf[s] == "" { // a CLI that gives its answer only at the end
			buf[s] = d["text"]
		}
		if d["role"] == "user" { // turns take the messages in this order, some written outside the chat
			app, _, _ := strings.Cut(d["by"], ":")
			switch {
			case connect.AppName(app) != "":
				buf["asked|"+s] += "chat,"
			case byPerson(d["by"]):
				buf["asked|"+s] += "other,"
			default:
				buf["asked|"+s] += "itself,"
			}
		}
		return
	}
	if e.Kind == KindSessionText {
		b := buf[s] + d["text"]
		if len(b) > maxChatBuf {
			b = b[len(b)-maxChatBuf:]
		}
		buf[s] = b
		return
	}
	if d["status"] == StatusWorking {
		return
	}
	h.Reply(ctx, s, seq, strings.ToValidUTF8(buf[s], ""))
	delete(buf, s)
	if d["status"] == StatusDone && d["detail"] == "stopped" {
		h.Unanswered(s, connect.MarkNone, true)
		delete(buf, "asked|"+s)
	}
	if d["status"] == StatusFailed {
		h.Unanswered(s, connect.MarkFailed, false)
		h.Reply(ctx, s, "failed-"+seq, "That failed: "+cmp.Or(line1(d["detail"], 300), "the agent gave no reason")+"\nWrite again to go on.")
	}
	if key, said, ok := strings.Cut(buf["after|"+s], "|"); ok {
		h.Reply(ctx, s, key, said)
		delete(buf, "after|"+s)
	}
}

// ChatStart starts a session for a message in a chat channel, in the channel's project (else the
// default one), as the channel's bot and with the channel's prompt, and returns its id.
func (sv *Server) ChatStart(q connect.Request) (string, error) {
	if err := hasFolder(q.Project); err != nil {
		return "", err
	}
	b, err := bots.Load(q.As)
	if err != nil {
		return "", err
	}
	agent, model, effort, err := botModel(b)
	if err != nil {
		return "", err
	}
	s, err := sv.newSessionIn(seat{bot: b.Name, channel: q.Channel}, "", agent, model, effort, q.Project, q.Text, q.By, chatInstructions(b, q.Prompt))
	return s.ID, err
}

// hasFolder says what to set when neither the channel nor smithy has a project folder.
func hasFolder(project string) error {
	if project == "" && Projects().Default == "" {
		return errors.New("this channel has no project folder; set it as project in the channel's settings")
	}
	return nil
}

// RunNotes runs NotesOnce on every new event (or every interval) until ctx ends.
func (sv *Server) RunNotes(ctx context.Context, h *connect.Hub, every time.Duration) {
	for ctx.Err() == nil {
		sv.mu.Lock()
		wake := sv.wake
		sv.mu.Unlock()
		if err := sv.NotesOnce(ctx, h); err != nil && sv.log != nil {
			sv.log("notes: " + err.Error())
		}
		select {
		case <-ctx.Done():
		case <-wake:
		case <-time.After(every):
		}
	}
}

// WeeklyNote is the Monday report as a main-chat note, keyed by its week so each connector gets
// it once; ok is false outside Monday 09:00 onwards.
func WeeklyNote(es []events.Event, now time.Time) (connect.Note, bool) {
	if !report.Due(now) {
		return connect.Note{}, false
	}
	r := report.Week(es, now)
	return connect.Note{Key: "report|" + r.From.Format("2006-01-02"), Kind: "report", Title: "Weekly report", Text: r.Text()}, true
}

// RunReport posts the weekly report through h when it is due, checking every interval until ctx ends.
func RunReport(ctx context.Context, h *connect.Hub, every time.Duration) {
	for ctx.Err() == nil {
		now := time.Now()
		if report.Due(now) {
			es, err := events.Read(report.Start(now).AddDate(0, 0, -60), 0)
			if n, ok := WeeklyNote(es, now); ok && err == nil {
				h.Notify(ctx, n)
			}
		}
		select {
		case <-ctx.Done():
		case <-time.After(every):
		}
	}
}

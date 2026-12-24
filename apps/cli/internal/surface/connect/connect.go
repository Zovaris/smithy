// Package connect is the daemon's chat layer: a list of channels (Channel) on one connection per bot
// token (Bot). Every note worth a human goes once to each channel that takes its kind, in a thread
// per session, with buttons for a decision's options. Inbound button presses answer the decision; a
// reply to a decision message answers it in the user's own words when the decision allows that; a
// reply in a session's thread goes to that session as user input, and #smithy there makes an idea of
// it. Any other message does what its channel's mode says: in chat a message starts a session in a
// thread of its own, whose answers come back there, and #smithy goes to Intake; in ideas what its
// trigger lets in goes to Intake; notify starts nothing. A message a chat or ideas channel leaves
// alone gets one hint a day. State (sent notes,
// threads, decision buttons) is a JSON file keyed by channel, so channels never meet.
package connect

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// Note is one notification. Key makes it unique (sent once per connector); Session groups it in
// a thread ("" is the main chat). Decision and Options make it answerable; Multi lets several
// options be picked together (the answer joins them with ", "). File goes with it, so everything the
// decision covers can be read in the chat. Server names the saved server a
// note came from ("" is the local one); Session and Decision are then Qualify'd with it.
type Note struct {
	Key, Kind, Session, Title, Text, URL string
	Server                               string
	Decision                             string
	Options                              []string
	Multi                                bool
	File                                 *Attachment
	Media                                []string // paths of files to show with it, such as screenshots
}

// Button is one decision option; Data is opaque to the connector and comes back in Inbound.Button.
type Button struct{ Label, Data string }

// Inbound is what a connector received: a button press (Button, on the message Ref), a
// multi-select submit (Picks: the picked buttons' Data, comma-separated, on Ref) or a text
// message (Thread, Text; Thread "" is the channel itself, Ref the message). ReplyTo is the ref of
// the message it replies to, if any, Mention the bot's own mention as Text spells it. By is the
// sender's id on that app. Channel is the app's id of the channel, "" when the app names only the
// thread (Discord). Others says the text mentions some other account. Chat marks a message in the
// chat channel of a Connector that is no Room.
type Inbound struct {
	Thread, Text, Button, Picks, Ref, By string
	Name                                 string // what the app calls the sender: shown, never trusted
	ReplyTo, Mention, Channel            string
	Others, Chat                         bool
	At                                   string // the message itself, as React takes it; "" for a button
}

// Request is what a message asks a server to do: Text without its tag, By who sent it, and the
// channel's Project ("" for the default one), Prompt and bot (As). An idea has the same shape whatever it
// comes from: its Source ("discord"), the message's URL ("" when it has none) and an ID
// (IdeaPrefix…) that is the same when the same message comes again. From is the session or idea in
// whose thread the idea was written ("" for a message in the channel); Text may then be empty.
type Request struct{ Text, By, Name, Project, Prompt, As, ID, Source, URL, From string }

// ChatRoot is the thread value that means the chat channel itself (not a thread in it).
const ChatRoot = "chat:"

// KindChat is a session's answer going back to the chat thread it was started from.
const KindChat = "chat"

// ChatStarter is a connector whose chat channel needs a thread made for a new conversation
// started by a top-level message (in.Ref); it returns the thread, as Receive reports it.
type ChatStarter interface {
	StartChat(ctx context.Context, in Inbound, title string) (string, error)
}

// MultiSelect is a Connector with a native multi-select (it renders a Note with Multi as one
// menu and reports the submit as Inbound.Picks).
type MultiSelect interface{ MultiSelect() bool }

// Rebuttoner is a Connector that can replace a sent message's buttons; without a native
// multi-select it gets one toggle button per option (☐/☑) and a Done button.
type Rebuttoner interface {
	Buttons(ctx context.Context, ref string, buttons []Button) error
}

// Connector is one chat service. Thread makes a thread for a session; Send posts a note (with
// buttons) and returns a ref Update can edit; Receive blocks up to its poll timeout.
type Connector interface {
	Name() string
	Thread(ctx context.Context, session, title string) (string, error)
	Send(ctx context.Context, thread string, n Note, buttons []Button) (ref string, err error)
	Update(ctx context.Context, ref string, n Note) error
	Receive(ctx context.Context) ([]Inbound, error)
}

type decision struct {
	ID      string            `json:"id"`
	Options []string          `json:"options,omitempty"`
	Refs    map[string]string `json:"refs,omitempty"`
	Multi   bool              `json:"multi,omitempty"`
	Picked  map[string][]int  `json:"picked,omitempty"` // toggled options per connector
	Note    Note              `json:"note"`
	At      time.Time         `json:"at"`
}

type state struct {
	Sent    map[string]time.Time `json:"sent"`
	Threads map[string]string    `json:"threads"`
	Chats   map[string]bool      `json:"chats,omitempty"`
	// Hears is who a message in a thread goes to ("<conn>|<thread>" to a session or idea), as several
	// can write in one: Threads says where each of them writes.
	Hears     map[string]string    `json:"hears,omitempty"`
	Decisions map[string]*decision `json:"decisions"`
	Queue     []*queued            `json:"queue,omitempty"`
	// Targets is the server each chat user's new chats and ideas go to (absent: local).
	Targets map[string]string `json:"targets,omitempty"`
	// Owners is whose a thread is where a second bot was called into it ("<app>/<id>|<thread>": the
	// channel that had it first).
	Owners map[string]string `json:"owners,omitempty"`
	// Asked is the messages that wait for an answer in each thread ("<conn>|<thread>"), oldest first.
	Asked map[string][]string `json:"asked,omitempty"`
}

// queued is a send that failed, waiting for its next try.
type queued struct {
	Conn  string    `json:"conn"`
	Note  Note      `json:"note"`
	Tries int       `json:"tries"`
	Next  time.Time `json:"next"`
}

// Hub fans notes out to Conns and routes what they receive. Kinds gives the enabled kinds of a
// connector that is no Room (a Room's channel names its own); Answer, Input and Intake (any may be nil) take a decision answer, a session's user input
// and an idea from the main chat.
type Hub struct {
	Conns  []Connector
	File   string
	Kinds  func(name string) map[string]bool
	Answer func(id, answer, by string) error
	Input  func(session, text, by string) error
	Intake func(Request) error
	// Start starts a session for a new chat-channel message and returns its id (nil: chat
	// messages that start nothing are dropped).
	Start func(Request) (string, error)
	// Free says whether decision id takes an answer in the user's own words.
	Free func(id string) bool
	Log  func(string)
	Now  func() time.Time // nil: time.Now; the retry backoff's clock
	// Remotes are the saved servers this hub also controls, by name (nil: only the local one);
	// read on every use so a server added or removed counts at once.
	Remotes func() map[string]Backend

	mu     sync.Mutex
	st     *state
	logged map[string]string
	people map[string]string    // what the app calls each sender heard, by "app:id"
	typed  map[string]time.Time // when each thread was last told that smithy works
	link   links

	marks   []func()          // reactions to send, in order
	marking bool              // mark runs
	last    map[string]string // the last message settled in each thread
}

// Keep is how long sent keys and decision buttons are remembered.
const Keep = 14 * 24 * time.Hour

func (h *Hub) load() *state {
	if h.st != nil {
		return h.st
	}
	s := &state{}
	if b, err := os.ReadFile(h.File); err == nil {
		_ = json.Unmarshal(b, s)
	}
	if s.Sent == nil {
		s.Sent = map[string]time.Time{}
	}
	if s.Threads == nil {
		s.Threads = map[string]string{}
	}
	if s.Decisions == nil {
		s.Decisions = map[string]*decision{}
	}
	if s.Chats == nil {
		s.Chats = map[string]bool{}
	}
	if s.Hears == nil {
		s.Hears = map[string]string{}
	}
	if s.Targets == nil {
		s.Targets = map[string]string{}
	}
	if s.Owners == nil {
		s.Owners = map[string]string{}
	}
	h.st = s
	h.adopt()
	return s
}

func (h *Hub) save() {
	now := time.Now()
	for k, t := range h.st.Sent {
		if now.Sub(t) > Keep {
			delete(h.st.Sent, k)
		}
	}
	for k, d := range h.st.Decisions {
		if now.Sub(d.At) > Keep {
			delete(h.st.Decisions, k)
		}
	}
	b, _ := json.MarshalIndent(h.st, "", "  ")
	if err := os.MkdirAll(filepath.Dir(h.File), 0o700); err != nil {
		return
	}
	tmp := h.File + ".tmp"
	if os.WriteFile(tmp, append(b, '\n'), 0o600) == nil {
		_ = os.Rename(tmp, h.File)
	}
}

func (h *Hub) logOnce(conn string, err error) {
	if h.logged == nil {
		h.logged = map[string]string{}
	}
	if err == nil {
		delete(h.logged, conn)
		return
	}
	if h.logged[conn] != err.Error() && h.Log != nil {
		h.Log("connect " + conn + ": " + err.Error())
	}
	h.logged[conn] = err.Error()
}

func handle(id string) string {
	s := sha256.Sum256([]byte(id))
	return hex.EncodeToString(s[:6])
}

// MaxQueued bounds the retry queue; past it the oldest failed send is dropped (and logged).
const MaxQueued = 256

func (h *Hub) now() time.Time {
	if h.Now != nil {
		return h.Now()
	}
	return time.Now()
}

// Queued is how many failed sends wait for a retry.
func (h *Hub) Queued() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.load().Queue)
}

// backoff is the wait after the tries-th failed send: 5s doubling, at most 10 minutes.
func backoff(tries int) time.Duration {
	d := 5 * time.Second
	for i := 1; i < tries && d < 10*time.Minute; i++ {
		d *= 2
	}
	return min(d, 10*time.Minute)
}

// Notify sends n to every connector that has n.Kind on and has not sent n.Key yet. A failed send
// is logged once and queued (kept in the state file, at most MaxQueued); Retry sends it again
// with backoff until it lands, so a chat outage loses no decision prompt.
func (h *Hub) Notify(ctx context.Context, n Note) {
	h.mu.Lock()
	defer h.mu.Unlock()
	st := h.load()
	for _, c := range h.Conns {
		name := c.Name()
		if h.refused(c) {
			continue
		}
		if n.Kind == KindChat {
			if !st.Chats[name+"|"+n.Session] {
				continue
			}
		} else if !h.wants(c, n) {
			continue
		}
		key := name + "|" + n.Key
		if _, done := st.Sent[key]; done || slices.ContainsFunc(st.Queue, func(q *queued) bool { return q.Conn+"|"+q.Note.Key == key }) {
			continue
		}
		if err := h.send(ctx, c, n); err != nil {
			st.Queue = append(st.Queue, &queued{Conn: name, Note: n, Tries: 1, Next: h.now().Add(backoff(1))})
			if len(st.Queue) > MaxQueued {
				if h.Log != nil {
					h.Log("connect " + st.Queue[0].Conn + ": retry queue full, dropped " + st.Queue[0].Note.Key)
				}
				st.Queue = st.Queue[1:]
			}
		}
	}
	h.save()
}

// wants reports whether c takes n. A note about a session a channel started goes to its thread
// there, not to the other channels of the same bot or place.
func (h *Hub) wants(c Connector, n Note) bool {
	if IsIdea(n.Session) {
		return h.wantsIdea(c, n)
	}
	r, ok := c.(*Room)
	if !ok {
		return h.Kinds == nil || h.Kinds(c.Name())[n.Kind]
	}
	own := h.st.Chats[r.Name()+"|"+n.Session]
	if !own && slices.ContainsFunc(h.Conns, func(x Connector) bool {
		o, ok := x.(*Room)
		return ok && (o.BotKey() == r.BotKey() || o.place() == r.place()) && h.st.Chats[o.Name()+"|"+n.Session]
	}) {
		return false
	}
	return r.wants(n.Kind, own)
}

// Retry sends every queued note whose backoff has passed; one that fails again waits longer.
func (h *Hub) Retry(ctx context.Context) {
	h.mu.Lock()
	defer h.mu.Unlock()
	st := h.load()
	if len(st.Queue) == 0 {
		return
	}
	now := h.now()
	keep := st.Queue[:0]
	for _, q := range st.Queue {
		i := slices.IndexFunc(h.Conns, func(c Connector) bool { return c.Name() == q.Conn })
		switch {
		case i < 0:
			continue
		case q.Next.After(now) || h.refused(h.Conns[i]):
		case h.send(ctx, h.Conns[i], q.Note) == nil:
			continue
		default:
			q.Tries++
			q.Next = now.Add(backoff(q.Tries))
		}
		keep = append(keep, q)
	}
	st.Queue = keep
	h.save()
}

// send posts n on c (making its session thread first) and records it as sent; h.mu is held.
func (h *Hub) send(ctx context.Context, c Connector, n Note) error {
	st := h.st
	name := c.Name()
	var buttons []Button
	hd := ""
	if n.Decision != "" {
		hd = handle(n.Decision)
		if toggled(c, n) {
			buttons = toggles(hd, n.Options, nil)
		} else {
			for i, o := range n.Options {
				buttons = append(buttons, Button{Label: o, Data: hd + ":" + strconv.Itoa(i)})
			}
		}
		if len(n.Options) > 0 && h.free(n.Decision) {
			n.Text = strings.TrimSpace(n.Text + "\nOr reply to this message to answer in your own words.")
		}
	}
	key := name + "|" + n.Key
	if n.Title != "" && len(h.remotes()) > 0 {
		n.Title = "[" + cmp.Or(n.Server, Local) + "] " + n.Title
	}
	{
		thread := ""
		if n.Session != "" {
			tk := name + "|" + n.Session
			thread = st.Threads[tk]
			if thread == "" {
				t, err := c.Thread(ctx, n.Session, strings.Replace(n.Session, "|", "/", 1))
				h.logOnce(name+" thread", err)
				if err == nil && t != "" {
					thread = t
					st.Threads[tk] = t
				}
			}
		}
		ref, err := c.Send(ctx, thread, n, buttons)
		h.logOnce(name, err)
		if err != nil {
			return err
		}
		st.Sent[key] = time.Now()
		for IsIdea(n.Session) && len(st.Asked[name+"|"+thread]) > 0 { // an idea answers with its plan or what became of it
			h.settle(name+"|"+thread, 0, MarkDone)
		}
		if hd != "" {
			d := st.Decisions[hd]
			if d == nil {
				n.File, n.Media = nil, nil // sent, and an edit keeps it
				d = &decision{ID: n.Decision, Options: n.Options, Note: n, At: time.Now(), Refs: map[string]string{}, Multi: n.Multi}
				st.Decisions[hd] = d
			}
			d.Refs[name] = ref
		}
	}
	return nil
}

// toggled reports whether c shows multi-select note n as toggle buttons plus Done.
func toggled(c Connector, n Note) bool {
	if !n.Multi || len(n.Options) < 2 {
		return false
	}
	if m, ok := c.(MultiSelect); ok && m.MultiSelect() {
		return false
	}
	_, ok := c.(Rebuttoner)
	return ok
}

// toggles is one ☐/☑ button per option (picked are checked) and a Done button.
func toggles(hd string, options []string, picked []int) []Button {
	var bs []Button
	for i, o := range options {
		box := "☐ "
		if slices.Contains(picked, i) {
			box = "☑ "
		}
		bs = append(bs, Button{Label: box + o, Data: hd + ":" + strconv.Itoa(i)})
	}
	return append(bs, Button{Label: "Done", Data: hd + ":done"})
}

// joinPicks is d's picked options in option order, joined with ", "; "" when none.
func joinPicks(d *decision, picked []int) string {
	var out []string
	for i, o := range d.Options {
		if slices.Contains(picked, i) {
			out = append(out, o)
		}
	}
	return strings.Join(out, ", ")
}

// ShownName is a sender's name as chosen in the app, made safe to show in a message or an issue.
func ShownName(s string) string {
	s = strings.Map(func(c rune) rune {
		if strings.ContainsRune("[]()<>{}*_`|#\\~@", c) {
			return -1
		}
		return c
	}, text.Clean(s))
	return text.Clip(strings.TrimSpace(s), 40)
}

// who is by as people read it: the name of a chat user, or their app when it gave none.
func (h *Hub) who(by string) string {
	app, _, ok := strings.Cut(by, ":")
	if name := AppName(app); ok && name != "" {
		return cmp.Or(h.people[by], "someone") + " on " + name
	}
	return by
}

// AppName is how a chat app writes its own name, "" for anything else.
func AppName(app string) string {
	return map[string]string{"discord": "Discord", "slack": "Slack", "telegram": "Telegram"}[app]
}

// Resolve edits every message that asked decision id to show its answer and drops its buttons.
func (h *Hub) Resolve(ctx context.Context, id, answer, by string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	st := h.load()
	hd := handle(id)
	d := st.Decisions[hd]
	if d == nil || d.ID != id {
		return
	}
	n := d.Note
	n.Options = nil
	n.Text = strings.TrimSpace(n.Text + "\nAnswered: " + text.Clip(text.FirstLine(answer), 200) + " (by " + h.who(by) + ")")
	for _, c := range h.Conns {
		if ref := d.Refs[c.Name()]; ref != "" {
			h.logOnce(c.Name(), c.Update(ctx, ref, n))
		}
	}
	delete(st.Decisions, hd)
	h.save()
}

// Handle routes one inbound message from c: a known button answers its decision; a reply to a
// decision message answers it in the sender's words (when Free allows); a text in a known thread
// goes to that thread's session (or idea), or with #smithy becomes an idea in the same thread. Any
// other text may start something: #smithy an idea for Intake, else by mode and trigger (a session in
// a thread of its own, or an idea). The rest gets a hint once a day, with no model call; a user the
// channel does not list gets nothing.
func (h *Hub) Handle(ctx context.Context, c Connector, in Inbound) {
	h.mu.Lock()
	st := h.load()
	name := c.Name()
	ch := Channel{App: name, Mode: ModeNotify, commands: true}
	if in.Chat {
		ch.Mode = ModeChat
	}
	if r, ok := c.(*Room); ok {
		if ch = r.Channel; !ch.allows(in.By) || in.Channel != "" && in.Channel != ch.ID || ch.shared && !h.mine(r, in) {
			h.mu.Unlock()
			return
		}
	}
	by := ch.App + ":" + in.By
	if n := ShownName(in.Name); n != "" {
		if h.people == nil {
			h.people = map[string]string{}
		}
		h.people[by] = n
	}
	// Slack gives a message in the channel itself its own id as thread.
	root := in.Thread == "" || in.Thread == ChatRoot || in.Thread == in.Ref
	msg, called := strings.TrimSpace(in.Text), true
	if ch.Trigger == TriggerTag {
		msg, called = Tagged(in.Text, in.Mention)
	}
	build, hash := hashtag(in.Text, in.Mention)
	var id, answer, session, from, idea, start, hint, cmdName string
	cmd, outdated := false, false
	switch {
	case in.Picks != "":
		var d *decision
		var picked []int
		for _, p := range strings.Split(in.Picks, ",") {
			hd, idx, _ := strings.Cut(p, ":")
			i, err := strconv.Atoi(idx)
			pd := st.Decisions[hd]
			if pd == nil || err != nil || i < 0 || i >= len(pd.Options) || (d != nil && pd != d) {
				d = nil
				break
			}
			d, picked = pd, append(picked, i)
		}
		if d != nil && d.Multi && d.Refs[name] == in.Ref {
			id, answer = d.ID, joinPicks(d, picked)
		}
	case in.Button != "":
		hd, idx, _ := strings.Cut(in.Button, ":")
		i, err := strconv.Atoi(idx)
		d := st.Decisions[hd]
		switch {
		case d == nil: // answered, or its plan was replaced, before the app dropped the buttons
			outdated = !root && h.sessionOf(name, in.Thread) != "" && st.Sent[name+"|outdated|"+in.Ref].IsZero()
			if outdated {
				st.Sent[name+"|outdated|"+in.Ref] = time.Now()
				h.save()
			}
		case d.Refs[name] != in.Ref:
		case d.Multi && idx == "done":
			id, answer = d.ID, joinPicks(d, d.Picked[name])
		case err != nil || i < 0 || i >= len(d.Options):
		case d.Multi && toggled(c, d.Note):
			if d.Picked == nil {
				d.Picked = map[string][]int{}
			}
			p := d.Picked[name]
			if j := slices.Index(p, i); j >= 0 {
				p = slices.Delete(p, j, j+1)
			} else {
				p = append(p, i)
			}
			d.Picked[name] = p
			h.save()
			h.logOnce(name, c.(Rebuttoner).Buttons(ctx, in.Ref, toggles(hd, d.Options, p)))
		default:
			id, answer = d.ID, d.Options[i]
		}
		if answer == "" {
			id = ""
		}
	case strings.TrimSpace(in.Text) == "":
	case h.freeReply(name, cmp.Or(in.ReplyTo, in.Thread)) != "":
		id, answer = h.freeReply(name, cmp.Or(in.ReplyTo, in.Thread)), strings.TrimSpace(in.Text)
	case !root && h.sessionOf(name, in.Thread) != "":
		if session = h.sessionOf(name, in.Thread); hash && st.Chats[name+"|"+session] {
			from, session = session, ""
		}
	case hash && build == "" && ch.Mode != ModeNotify:
		hint = "Write what to build after #smithy."
	case ch.Mode == ModeChat && hash:
		idea = cmp.Or(IdeaOf(build), build)
	case !called || msg == "":
		hint = ch.hint()
	case root && ch.commands && isServerCommand(msg):
		cmdName, cmd = ServerCommand(msg)
	case root && ch.commands && IdeaOf(msg) != "":
		idea = IdeaOf(msg)
	case ch.Mode == ModeIdeas:
		idea = cmp.Or(IdeaOf(msg), msg)
	case ch.Mode == ModeChat:
		start = msg
	}
	var reply Note
	if cmd {
		reply = h.command(by, cmdName)
	}
	target := h.target(by)
	if ch.pinned() {
		target = Local
		reply.Text += "\nThis channel has its own project, prompt or bot, so it always uses " + Local + "."
	}
	req := Request{By: by, Name: h.people[by], Source: ch.App, Project: ch.Project, Prompt: ch.Prompt, As: ch.As}
	if hint != "" {
		key := name + "|hint|" + in.Thread + "|" + h.now().Format(time.DateOnly)
		if in.Thread == in.Ref { // a message in the channel itself, as Slack gives it
			key = name + "|hint||" + h.now().Format(time.DateOnly)
		}
		if _, said := st.Sent[key]; said {
			hint = ""
		} else {
			st.Sent[key] = time.Now()
			h.save()
		}
	}
	place := name + "|" + in.Thread
	if root { // its thread is still to be made
		place = name + "|at:" + in.At
	}
	waits := session != "" || from != "" || idea != "" || start != ""
	if waits {
		h.ask(place, in.At)
		h.save()
	}
	h.mu.Unlock()
	if hint != "" {
		h.tell(ctx, c, in.Thread, Note{Kind: KindIdeaNote, Text: hint})
		return
	}
	if outdated {
		h.tell(ctx, c, in.Thread, Note{Kind: KindIdeaNote, Text: "That button no longer works: its question was answered or replaced by a newer one."})
		return
	}
	if cmd {
		h.tell(ctx, c, in.Thread, reply)
		return
	}
	var err error
	server := target
	switch {
	case id != "":
		var b Backend
		server, b, id = h.backend(id)
		if b.Answer == nil {
			return
		}
		err = b.Answer(id, answer, by)
	case session != "":
		var b Backend
		server, b, session = h.backend(session)
		if b.Input == nil {
			return
		}
		said := in.Text
		if IsIdea(session) {
			said, _ = Tagged(said, in.Mention)
		}
		if err = b.Input(session, said, by); err != nil && server == Local {
			h.tell(ctx, c, in.Thread, Note{Kind: KindChat, Text: "That message was not taken: " + text.Clean(err.Error())})
		}
	case from != "":
		_, b, of := h.backend(from)
		if b.Intake == nil {
			return
		}
		req.Text, req.From, req.ID, req.URL = build, of, ideaID(name, in), linkOf(ctx, c, in)
		if err = b.Intake(req); err != nil {
			h.tell(ctx, c, in.Thread, notTaken(err))
		}
		server = Local // told here
	case idea != "":
		b, _ := h.server(target)
		if b.Intake == nil {
			return
		}
		req.Text = idea
		err = h.startIdea(ctx, c, in, req, target, b.Intake)
		server = Local // startIdea says what failed itself
	case start != "":
		b, _ := h.server(target)
		if b.Start == nil {
			return
		}
		req.Text = start
		err = h.startChat(ctx, c, in, req, target, b.Start)
	default:
		return
	}
	h.mu.Lock()
	h.logOnce(name+" inbound", err)
	if waits && err != nil {
		h.settle(place, slices.Index(h.st.Asked[place], in.At), MarkFailed)
		h.save()
	} else if id != "" && err == nil {
		h.react(name, in.At, MarkNone, MarkDone)
	}
	h.mu.Unlock()
	if err != nil && server != Local {
		h.tell(ctx, c, in.Thread, Note{Kind: KindServers, Title: server, Text: "The action failed on " + server + "; the daemon log has the details."})
	}
}

// sessionOf is the session (or idea) that hears thread on connector name, or ""; h.mu is held.
func (h *Hub) sessionOf(name, thread string) string {
	if s := h.st.Hears[name+"|"+thread]; s != "" {
		return s
	}
	prefix, first := name+"|", ""
	for k, t := range h.st.Threads {
		if s, ok := strings.CutPrefix(k, prefix); ok && t == thread && (first == "" || s < first) {
			first = s
		}
	}
	return first
}

// bind gives session the thread on connector name: it writes there, and hears it when hears is set;
// h.mu is held.
func (h *Hub) bind(name, session, thread string, hears bool) {
	h.st.Chats[name+"|"+session] = true
	if thread == "" {
		return
	}
	h.st.Threads[name+"|"+session] = thread
	if hears {
		h.st.Hears[name+"|"+thread] = session
	}
}

// Join lets session write in the chat thread of another one, of. With hears, messages in the thread
// go to session from now on. Joining twice changes nothing, so an event that comes again is harmless.
func (h *Hub) Join(session, of string, hears bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	st := h.load()
	joined := false
	for _, c := range h.Conns {
		if name := c.Name(); st.Chats[name+"|"+of] && !st.Chats[name+"|"+session] {
			h.bind(name, session, st.Threads[name+"|"+of], hears)
			joined = true
		}
	}
	if joined {
		h.save()
	}
}

// Typing shows in the chat thread of session that smithy works, on the apps that can. They drop it
// after 5 to 10 s, so it is sent again as the session goes on, at most every 4 s.
func (h *Hub) Typing(ctx context.Context, session string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	st := h.load()
	for _, c := range h.Conns {
		r, ok := c.(*Room)
		if !ok || !st.Chats[r.Name()+"|"+session] || h.refused(c) {
			continue
		}
		t, ok := r.Bot.(typer)
		key := r.Name() + "|" + st.Threads[r.Name()+"|"+session]
		if !ok || h.now().Sub(h.typed[key]) < 4*time.Second {
			continue
		}
		if h.typed == nil {
			h.typed = map[string]time.Time{}
		}
		h.typed[key] = h.now()
		go func(thread string) {
			ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
			defer cancel()
			_ = t.Typing(ctx, r.ID, thread)
		}(st.Threads[r.Name()+"|"+session])
	}
}

// typer is a Bot that can show that it is writing.
type typer interface {
	Typing(ctx context.Context, channel, thread string) error
}

// freeReply is the open decision whose message on connector name is ref, when it takes an answer
// in the user's own words; h.mu is held.
func (h *Hub) freeReply(name, ref string) string {
	if ref == "" {
		return ""
	}
	for _, d := range h.st.Decisions {
		if d.Refs[name] == ref && h.free(d.ID) {
			return d.ID
		}
	}
	return ""
}

// startChat makes the conversation's thread (when the connector needs one made), starts its
// session on server with req and binds the two, so replies continue the session and its answers
// come back.
func (h *Hub) startChat(ctx context.Context, c Connector, in Inbound, req Request, server string, start func(Request) (string, error)) error {
	name := c.Name()
	thread := in.Thread
	if thread == "" || thread == ChatRoot {
		cs, ok := c.(ChatStarter)
		if !ok {
			return errors.New("chat: this connector cannot start a thread")
		}
		t, err := cs.StartChat(ctx, in, line(req.Text, 80))
		if err != nil {
			h.tell(ctx, c, in.Thread, Note{Kind: KindChat, Text: "No conversation was started: " + text.Clean(err.Error())})
			return err
		}
		thread = t
	}
	session, err := start(req)
	if err != nil && server == Local {
		h.tell(ctx, c, thread, Note{Kind: KindChat, Text: "No conversation was started: " + text.Clean(err.Error())})
	}
	if err != nil || session == "" {
		return err
	}
	session = Qualify(server, session)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.load()
	h.own(c, thread)
	h.bind(name, session, thread, true)
	h.moveAsked(name+"|at:"+in.At, name+"|"+thread)
	h.save()
	return nil
}

// line is the first line of s, at most n runes.
func line(s string, n int) string {
	return text.Clip(text.FirstLine(s), n)
}

// ChatChunk is the most runes of a session answer sent in one message; a longer answer is split.
const ChatChunk = 1800

// Reply sends a chat session's answer back to the thread it was started from, split into chunks
// of at most ChatChunk runes; key makes it unique. Sessions not started from chat get nothing.
func (h *Hub) Reply(ctx context.Context, session, key, text string) {
	r := []rune(strings.TrimSpace(text))
	for i := 0; len(r) > 0; i++ {
		n := min(len(r), ChatChunk)
		if n < len(r) {
			if j := lastBreak(r[:n]); j > n/2 {
				n = j
			}
		}
		said, rest := keepFence(string(r[:n]), strings.TrimLeft(string(r[n:]), "\n"))
		h.Notify(ctx, Note{Key: "chat|" + session + "|" + key + "|" + strconv.Itoa(i), Kind: KindChat, Session: session, Text: said})
		r = []rune(rest)
	}
}

func lastBreak(r []rune) int {
	for i := len(r) - 1; i > 0; i-- {
		if r[i] == '\n' {
			return i
		}
	}
	return -1
}

// IsChat reports whether session was started from a chat channel on any connector.
func (h *Hub) IsChat(session string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	st := h.load()
	for _, c := range h.Conns {
		if st.Chats[c.Name()+"|"+session] {
			return true
		}
	}
	return false
}

// Test sends a test message to every channel, or to the one whose name or key is only; the result
// names each one and how it went.
func (h *Hub) Test(ctx context.Context, only string) []string {
	var out []string
	for _, c := range h.Conns {
		where := c.Name() + " notifications"
		if r, ok := c.(*Room); ok {
			where = r.Channel.Name
		}
		if only != "" && only != c.Name() && !strings.EqualFold(only, where) {
			continue
		}
		res := ": sent"
		if _, err := c.Send(ctx, "", Note{Kind: "test", Title: "smithy test", Text: "This is the " + where + " channel."}, nil); err != nil {
			res = ": " + err.Error()
		}
		out = append(out, where+res)
	}
	return out
}

// route is the channel an inbound of c's bot belongs to: the one the app named, else the one whose
// session thread it came from. nil: no channel of ours, so it is dropped.
func (h *Hub) route(c Connector, in Inbound) Connector {
	r, ok := c.(*Room)
	if !ok {
		return c
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.load()
	for _, x := range h.Conns {
		if o, ok := x.(*Room); ok && o.BotKey() == r.BotKey() &&
			(in.Channel == o.ID || in.Channel == "" && in.Thread != "" && (h.sessionOf(o.Name(), in.Thread) != "" || o.shared && h.owner(o.place(), in.Thread) != "")) {
			return o
		}
	}
	return nil
}

// IdeaOf returns the idea in a main-chat message that starts with "idea:" or "/idea" (a bot
// suffix like /idea@name is allowed), or "" for any other message.
func IdeaOf(msg string) string {
	s := strings.TrimSpace(msg)
	low := strings.ToLower(s)
	switch {
	case strings.HasPrefix(low, "idea:"):
		s = s[len("idea:"):]
	case strings.HasPrefix(low, "/idea@"):
		_, s, _ = strings.Cut(s, " ")
	case low == "/idea" || strings.HasPrefix(low, "/idea "):
		s = s[len("/idea"):]
	default:
		return ""
	}
	return strings.TrimSpace(s)
}

package connect

import (
	"context"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Mark is how a chat message stands, shown as a reaction on it. smithy sets them itself; no model
// is involved.
type Mark string

const (
	MarkNone    Mark = ""
	MarkQueued  Mark = "queued"  // taken, and waiting for the ones before it
	MarkWorking Mark = "working" // the one being answered
	MarkDone    Mark = "done"
	MarkFailed  Mark = "failed"
)

// reactor is a Bot that can react to message at (Inbound.At), which shows was, with now.
type reactor interface {
	React(ctx context.Context, channel, at string, was, now Mark) error
}

// maxAsked bounds the messages one thread keeps waiting for an answer.
const maxAsked = 50

// react changes the reaction on message at from was to now, in the order asked and without holding
// up the caller; h.mu is held.
func (h *Hub) react(conn, at string, was, now Mark) {
	i := slices.IndexFunc(h.Conns, func(c Connector) bool { return c.Name() == conn })
	if i < 0 || at == "" || was == now {
		return
	}
	r, ok := h.Conns[i].(*Room)
	if !ok || h.refused(r) {
		return
	}
	b, ok := r.Bot.(reactor)
	if !ok {
		return
	}
	h.marks = append(h.marks, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		err := b.React(ctx, r.ID, at, was, now)
		h.mu.Lock()
		defer h.mu.Unlock()
		h.logOnce(conn+" reactions", err)
	})
	if !h.marking {
		h.marking = true
		go h.mark()
	}
}

// mark sends the reactions asked for until none is left.
func (h *Hub) mark() {
	for {
		h.mu.Lock()
		if len(h.marks) == 0 {
			h.marking = false
			h.mu.Unlock()
			return
		}
		f := h.marks[0]
		h.marks = h.marks[1:]
		h.mu.Unlock()
		f()
	}
}

// ask notes that message at waits for an answer in place ("<conn>|<thread>"); h.mu is held.
func (h *Hub) ask(place, at string) {
	q := h.st.Asked[place]
	if at == "" || len(q) >= maxAsked || slices.Contains(q, at) {
		return
	}
	if h.st.Asked == nil {
		h.st.Asked = map[string][]string{}
	}
	h.st.Asked[place] = append(q, at)
	m := MarkQueued
	if len(q) == 0 {
		m = MarkWorking
	}
	h.react(connOf(place), at, MarkNone, m)
}

// settle marks the message at i of place with m, and the next one as the one being worked on; h.mu is held.
func (h *Hub) settle(place string, i int, m Mark) {
	q := h.st.Asked[place]
	if i < 0 || i >= len(q) {
		return
	}
	was := MarkQueued
	if i == 0 {
		was = MarkWorking
	}
	h.react(connOf(place), q[i], was, m)
	if h.last == nil {
		h.last = map[string]string{}
	}
	h.last[place] = q[i]
	if q = slices.Delete(slices.Clone(q), i, i+1); len(q) == 0 {
		delete(h.st.Asked, place)
		return
	}
	h.st.Asked[place] = q
	if i == 0 {
		h.react(connOf(place), q[0], MarkQueued, MarkWorking)
	}
}

// moveAsked gives what waits in place to another one: the thread made for a message.
func (h *Hub) moveAsked(from, to string) {
	if q := h.st.Asked[from]; from != to && len(q) > 0 {
		h.st.Asked[to] = append(h.st.Asked[to], q...)
		delete(h.st.Asked, from)
	}
}

func connOf(place string) string { return place[:strings.LastIndexByte(place, '|')] }

// places are the threads session writes in; h.mu is held.
func (h *Hub) places(session string) []string {
	var out []string
	for _, c := range h.Conns {
		if t := h.st.Threads[c.Name()+"|"+session]; t != "" && h.st.Chats[c.Name()+"|"+session] {
			out = append(out, c.Name()+"|"+t)
		}
	}
	return out
}

// Answered marks the oldest message waiting in session's thread as answered.
func (h *Hub) Answered(session string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.load()
	for _, p := range h.places(session) {
		h.settle(p, 0, MarkDone)
	}
	h.save()
}

// Unanswered marks the turn that just ended with m instead. Every message still waiting gets it too
// when all is set, or when no turn ended (the daemon was restarted during one).
func (h *Hub) Unanswered(session string, m Mark, all bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.load()
	for _, p := range h.places(session) {
		at := h.last[p]
		if at != "" {
			h.react(connOf(p), at, MarkDone, m)
			delete(h.last, p)
		}
		for (all || at == "") && len(h.st.Asked[p]) > 0 {
			h.settle(p, len(h.st.Asked[p])-1, m)
			delete(h.last, p)
		}
	}
	h.save()
}

var discordMark = map[Mark]string{MarkQueued: "⚪", MarkWorking: "🔵", MarkDone: "✅", MarkFailed: "🔴"}

// React needs the permission Add Reactions, which a server gives everyone unless it is taken away.
func (d *Discord) React(ctx context.Context, _, at string, was, now Mark) error {
	ch, id, ok := strings.Cut(at, "/")
	if !ok || !snowflakeRe.MatchString(ch) || !snowflakeRe.MatchString(id) {
		return nil
	}
	do := func(method string, m Mark) error {
		if discordMark[m] == "" {
			return nil
		}
		return d.call(ctx, method, "/channels/"+ch+"/messages/"+id+"/reactions/"+url.PathEscape(discordMark[m])+"/@me", nil, nil)
	}
	if err := do("PUT", now); err != nil {
		return err
	}
	return do("DELETE", was)
}

var slackMark = map[Mark]string{MarkQueued: "white_circle", MarkWorking: "large_blue_circle", MarkDone: "white_check_mark", MarkFailed: "red_circle"}

// React needs the scope reactions:write.
func (s *Slack) React(ctx context.Context, channel, at string, was, now Mark) error {
	do := func(method string, m Mark) error {
		if slackMark[m] == "" {
			return nil
		}
		err := s.call(ctx, method, s.Token, map[string]any{"channel": channel, "timestamp": at, "name": slackMark[m]}, nil)
		if err != nil && (strings.HasSuffix(err.Error(), "already_reacted") || strings.HasSuffix(err.Error(), "no_reaction")) {
			return nil
		}
		return err
	}
	if err := do("reactions.add", now); err != nil {
		return err
	}
	return do("reactions.remove", was)
}

// Telegram lets bots react only with the emoji of its own list, which has no circles and no check mark.
var telegramMark = map[Mark]string{MarkQueued: "👀", MarkWorking: "✍", MarkDone: "👍", MarkFailed: "👎"}

// React replaces the bot's reaction: Telegram keeps one per message.
func (t *Telegram) React(ctx context.Context, channel, at string, _, now Mark) error {
	chat, _ := spot(channel, "")
	r := "[]"
	if e := telegramMark[now]; e != "" {
		r = `[{"type":"emoji","emoji":"` + e + `"}]`
	}
	return t.call(ctx, "setMessageReaction", url.Values{"chat_id": {chat}, "message_id": {at}, "reaction": {r}}, nil)
}

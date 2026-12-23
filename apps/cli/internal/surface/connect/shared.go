package connect

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

// Where several bots have a channel in the same place each of them hears every message, and one
// answers:
//
//  1. a message that mentions a bot is that bot's; one that mentions only somebody else is nobody's;
//  2. a reply to a question goes to the bot that asked it, a message in a thread to the bot whose
//     thread it is;
//  3. anything else (#smithy, smithy: and untagged messages) goes to the first channel in the list
//     that is on, hears the sender and whose trigger lets it in.

// mine reports whether in is r's to act on, r being a channel in a shared place; h.mu is held.
func (h *Hub) mine(r *Room, in Inbound) bool {
	switch {
	case in.Button != "" || in.Picks != "": // an app sends a press only to the bot whose button it is
		return true
	case in.Mention != "":
		return true
	case in.Others:
		return false
	}
	var here []*Room
	for _, c := range h.Conns {
		if o, ok := c.(*Room); ok && o.place() == r.place() {
			here = append(here, o)
		}
	}
	ref := cmp.Or(in.ReplyTo, in.Thread)
	if i := slices.IndexFunc(here, func(o *Room) bool { return h.freeReply(o.Name(), ref) != "" }); i >= 0 {
		return here[i].Name() == r.Name()
	}
	if in.Thread != "" && in.Thread != ChatRoot {
		if own := h.owner(r.place(), in.Thread); own != "" {
			return own == r.Name()
		}
	}
	i := slices.IndexFunc(here, func(o *Room) bool { return !h.refused(o) && o.starts(in) })
	if i < 0 { // the first that would say how to start something
		i = slices.IndexFunc(here, func(o *Room) bool { return !h.refused(o) && o.allows(in.By) && o.hint() != "" })
	}
	if i < 0 || here[i].Name() != r.Name() {
		return false
	}
	if in.Ref == "" {
		return true
	}
	// The first channel can change while a message waits for a bot that was off: it starts one thing.
	key := "taken|" + r.place() + "|" + in.Ref
	if _, taken := h.st.Sent[key]; taken {
		return false
	}
	h.st.Sent[key] = time.Now()
	h.save()
	return true
}

// starts reports whether in, which mentions nobody, would start something in the channel.
func (r *Room) starts(in Inbound) bool {
	msg, called := strings.TrimSpace(in.Text), true
	if r.Trigger == TriggerTag {
		msg, called = Tagged(in.Text, "")
	}
	if !called || msg == "" || !r.allows(in.By) {
		return false
	}
	root := in.Thread == "" || in.Thread == ChatRoot
	return r.Mode != ModeNotify || root && r.commands && (isServerCommand(msg) || IdeaOf(msg) != "")
}

// owner is the channel whose thread it is in place, "" for a thread smithy has no session in. A
// second bot called into it with a mention does not take it over. h.mu is held.
func (h *Hub) owner(place, thread string) string {
	if own := h.st.Owners[place+"|"+thread]; own != "" {
		return own
	}
	var names []string
	for k, t := range h.st.Threads {
		name, _, _ := strings.Cut(k, "|")
		if t == thread && placeOf(name) == place {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return ""
	}
	return slices.Min(names)
}

// placeOf is a channel key without its bot.
func placeOf(key string) string {
	bot, id, _ := strings.Cut(key, "/")
	app, _, _ := strings.Cut(bot, ":")
	return app + "/" + id
}

// own notes whose thread is before c, called into it, gets a session there too; h.mu is held.
func (h *Hub) own(c Connector, thread string) {
	r, ok := c.(*Room)
	if !ok || !r.shared {
		return
	}
	if was := h.owner(r.place(), thread); was != "" && was != r.Name() {
		h.st.Owners[r.place()+"|"+thread] = was
	}
}

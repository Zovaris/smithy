package connect

import (
	"slices"
	"strings"
)

// adopt moves state written before channels had keys of their own (under the bare app name, with
// a "chat:" mark for the chat channel) to the channels connect.<app>.notify and .chat name, so open
// threads and buttons go on after the update. An app whose old settings are gone is left as it is.
// h.mu is held.
func (h *Hub) adopt() {
	st := h.st
	for _, app := range Apps {
		var notify, chat *Room
		for _, c := range h.Conns {
			if r, ok := c.(*Room); ok && r.App == app {
				if r.wasNotify {
					notify = r
				}
				if r.wasChat {
					chat = r
				}
			}
		}
		p := app + "|"
		// home is the channel a thread or ref of session lived in, and its value without the mark.
		home := func(session, v string) (*Room, string) {
			rest, marked := strings.CutPrefix(v, ChatRoot)
			place, _, _ := strings.Cut(v, "/")
			if marked || chat != nil && place == chat.ID || session != "" && st.Chats[p+session] {
				return chat, rest
			}
			return notify, v
		}
		for k, v := range st.Threads {
			session, ok := strings.CutPrefix(k, p)
			if !ok {
				continue
			}
			if r, t := home(session, v); r != nil {
				st.Threads[r.Name()+"|"+session] = t
				delete(st.Threads, k)
			}
		}
		for _, d := range st.Decisions {
			ref, ok := d.Refs[app]
			if !ok {
				continue
			}
			r, ref := home(d.Note.Session, ref)
			if r == nil {
				continue
			}
			d.Refs[r.Name()] = ref
			delete(d.Refs, app)
			if picked, ok := d.Picked[app]; ok {
				d.Picked[r.Name()] = picked
				delete(d.Picked, app)
			}
		}
		for _, q := range st.Queue {
			if q.Conn == app {
				if r, _ := home(q.Note.Session, ""); r != nil {
					q.Conn = r.Name()
				}
			}
		}
		for k, at := range st.Sent {
			key, ok := strings.CutPrefix(k, p)
			if !ok {
				continue
			}
			for _, r := range slices.Compact([]*Room{notify, chat}) {
				if r != nil {
					st.Sent[r.Name()+"|"+key] = at
					delete(st.Sent, k)
				}
			}
		}
		if chat != nil {
			for k, v := range st.Chats {
				if session, ok := strings.CutPrefix(k, p); ok {
					st.Chats[chat.Name()+"|"+session] = v
					delete(st.Chats, k)
				}
			}
		}
	}
}

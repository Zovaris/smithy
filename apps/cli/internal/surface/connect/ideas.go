package connect

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// IdeaPrefix starts an idea's id, which the hub uses as the session of the idea's thread: its
// questions, plan and result are notes of that session, and a reply there is its input.
const IdeaPrefix = "idea-"

const (
	// KindIdea is how an idea ended: created, or not and why.
	KindIdea = "idea"
	// KindIdeaNote is a word on an idea under way, for its thread only.
	KindIdeaNote = "idea_note"
)

// IsIdea reports whether session (qualified or not) is an idea.
func IsIdea(session string) bool {
	return strings.HasPrefix(session[strings.LastIndex(session, "|")+1:], IdeaPrefix)
}

// linker is a Bot that knows the web link of a message.
type linker interface {
	Link(ctx context.Context, channel string, in Inbound) string
}

// Link is the web link of message in, "" when the app gives none.
func (r *Room) Link(ctx context.Context, in Inbound) string {
	l, ok := r.Bot.(linker)
	if !ok || in.Ref == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return l.Link(ctx, r.ID, in)
}

// ideaID names the idea of message in on connector name. The same message always gives the same
// id, so one delivered twice is one idea.
func ideaID(name string, in Inbound) string {
	b := make([]byte, 8)
	if in.Ref == "" {
		_, _ = rand.Read(b)
	} else {
		s := sha256.Sum256([]byte(name + "|" + in.Ref))
		b = s[:8]
	}
	return IdeaPrefix + hex.EncodeToString(b)
}

// startIdea gives the idea in message in a thread, bound before intake runs so nothing the server
// says about it is lost, and hands req to intake. An idea that was not taken says why in the thread.
func (h *Hub) startIdea(ctx context.Context, c Connector, in Inbound, req Request, server string, intake func(Request) error) error {
	name := c.Name()
	req.ID = ideaID(name, in)
	key := name + "|" + Qualify(server, req.ID)
	h.mu.Lock()
	known := h.load().Chats[key]
	h.mu.Unlock()
	if known {
		return nil
	}
	thread := ""
	if cs, ok := c.(ChatStarter); ok {
		t, err := cs.StartChat(ctx, in, line(req.Text, 80))
		h.mu.Lock()
		h.logOnce(name+" thread", err)
		h.mu.Unlock()
		thread = t // "" when it failed: send tries once more, then uses the channel itself
	}
	req.URL = linkOf(ctx, c, in)
	h.mu.Lock()
	h.bind(name, Qualify(server, req.ID), thread, true)
	if thread != "" {
		h.moveAsked(name+"|at:"+in.At, name+"|"+thread)
	}
	h.save()
	h.mu.Unlock()
	err := intake(req)
	if err == nil {
		return nil
	}
	h.mu.Lock()
	delete(h.st.Chats, key)
	delete(h.st.Threads, key)
	delete(h.st.Hears, name+"|"+thread)
	h.save()
	h.mu.Unlock()
	h.tell(ctx, c, cmp.Or(thread, in.Thread), notTaken(err))
	return err
}

func notTaken(err error) Note {
	return Note{Kind: KindIdea, Title: "Idea not taken", Text: text.Clean(err.Error())}
}

// linkOf is the web link of message in on c, "" when there is none.
func linkOf(ctx context.Context, c Connector, in Inbound) string {
	l, ok := c.(interface {
		Link(context.Context, Inbound) string
	})
	if !ok {
		return ""
	}
	return l.Link(ctx, in)
}

// wantsIdea reports whether c takes n, a note about an idea. The channel the idea came from takes
// all of them whatever its kinds, and no other channel does, so only its users can say yes. An idea
// from no channel here goes where decisions go. h.mu is held.
func (h *Hub) wantsIdea(c Connector, n Note) bool {
	if h.st.Chats[c.Name()+"|"+n.Session] {
		return true
	}
	r, ok := c.(*Room)
	if !ok {
		return h.Kinds == nil || h.Kinds(c.Name())[n.Kind]
	}
	for _, x := range h.Conns {
		if h.st.Chats[x.Name()+"|"+n.Session] {
			return false
		}
	}
	return n.Kind != KindIdeaNote && r.wants("decision", false)
}

// Link is the message on discord.com.
func (d *Discord) Link(_ context.Context, channel string, in Inbound) string {
	d.mu.Lock()
	guild := d.guilds[channel]
	d.mu.Unlock()
	if guild == "" {
		return ""
	}
	return "https://discord.com/channels/" + guild + "/" + channel + "/" + in.Ref
}

// Link is the message on t.me, which only supergroups (ids that start with -100) have.
func (t *Telegram) Link(_ context.Context, chat string, in Inbound) string {
	id, ok := strings.CutPrefix(chat, "-100")
	if !ok {
		return ""
	}
	if in.Thread != "" {
		id += "/" + in.Thread
	}
	return "https://t.me/c/" + id + "/" + in.Ref
}

// Link asks Slack for the message's permalink (chat.getPermalink, which needs no scope and takes no
// JSON).
func (s *Slack) Link(ctx context.Context, channel string, in Inbound) string {
	var r struct {
		Permalink string `json:"permalink"`
	}
	q := url.Values{"channel": {channel}, "message_ts": {in.Ref}}
	if err := s.call(ctx, "chat.getPermalink?"+q.Encode(), s.Token, nil, &r); err != nil {
		return ""
	}
	return r.Permalink
}

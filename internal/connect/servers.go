package connect

import (
	"context"
	"slices"
	"strings"
)

// Local is the name of the hub's own server, the one its plain callbacks act on.
const Local = "local"

// KindServers is the hub's own answer in chat: the server list, or a saved server's error.
const KindServers = "servers"

// Backend is one server the hub controls; any func may be nil (that action is not offered).
type Backend struct {
	Answer func(id, answer, by string) error
	Input  func(session, text, by string) error
	Intake func(idea, by string) error
	Start  func(text, by string) (string, error)
	Free   func(id string) bool
}

// Qualify is id (a session or decision) on server as the hub keys it: a saved server's ids are
// "<server>|<id>", the local server's stay bare so state written before many servers still works.
func Qualify(server, id string) string {
	if server == "" || server == Local || id == "" {
		return id
	}
	return server + "|" + id
}

func (h *Hub) local() Backend {
	return Backend{Answer: h.Answer, Input: h.Input, Intake: h.Intake, Start: h.Start, Free: h.Free}
}

func (h *Hub) remotes() map[string]Backend {
	if h.Remotes == nil {
		return nil
	}
	m := h.Remotes()
	delete(m, Local)
	return m
}

// backend is the server a qualified id lives on, its backend and the id on that server.
func (h *Hub) backend(id string) (string, Backend, string) {
	if name, rest, ok := strings.Cut(id, "|"); ok {
		if b, ok := h.remotes()[name]; ok {
			return name, b, rest
		}
	}
	return Local, h.local(), id
}

// server is the backend by name; ok is false for a name that is not saved.
func (h *Hub) server(name string) (Backend, bool) {
	if name == "" || name == Local {
		return h.local(), true
	}
	b, ok := h.remotes()[name]
	return b, ok
}

// free says whether qualified decision id takes an answer in the user's own words.
func (h *Hub) free(id string) bool {
	_, b, rest := h.backend(id)
	return b.Free != nil && b.Free(rest)
}

// names is the local server then the saved ones, sorted.
func (h *Hub) names() []string {
	var out []string
	for n := range h.remotes() {
		out = append(out, n)
	}
	slices.Sort(out)
	return append([]string{Local}, out...)
}

// target is where by's new chats and ideas go; h.mu is held.
func (h *Hub) target(by string) string {
	t := h.st.Targets[by]
	if _, ok := h.server(t); !ok || t == "" {
		return Local
	}
	return t
}

// ServersText lists the servers one per line, "* " marking where by's new chats go.
func (h *Hub) ServersText(by string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.load()
	return h.serversText(by)
}

func (h *Hub) serversText(by string) string {
	cur := h.target(by)
	var b strings.Builder
	for i, n := range h.names() {
		if i > 0 {
			b.WriteByte('\n')
		}
		if n == cur {
			b.WriteString("* ")
		} else {
			b.WriteString("  ")
		}
		b.WriteString(n)
	}
	return b.String()
}

// command runs /servers or /server [name] from by; h.mu is held. It returns the reply.
func (h *Hub) command(by, name string) Note {
	n := Note{Kind: KindServers, Title: "Servers"}
	switch _, ok := h.server(name); {
	case name == "":
	case !ok:
		n.Text = "No saved server " + name + ".\n"
	default:
		if name == Local {
			delete(h.st.Targets, by)
		} else {
			h.st.Targets[by] = name
		}
		h.save()
	}
	n.Text += h.serversText(by) + "\n/server <name> picks where new chats and ideas go."
	return n
}

// ServerCommand parses "/servers" and "/server [name]" (a bot suffix like /server@bot is
// allowed); name is "" when none was given, ok is false for any other message.
func ServerCommand(msg string) (name string, ok bool) {
	f := strings.Fields(msg)
	if len(f) == 0 {
		return "", false
	}
	cmd, _, _ := strings.Cut(strings.ToLower(f[0]), "@")
	switch {
	case cmd == "/servers" && len(f) == 1:
		return "", true
	case cmd == "/server" && len(f) <= 2:
		if len(f) == 2 {
			return f[1], true
		}
		return "", true
	}
	return "", false
}

func isServerCommand(msg string) bool { _, ok := ServerCommand(msg); return ok }

// tell posts the hub's own reply n in thread on c, outside the sent-once bookkeeping.
func (h *Hub) tell(ctx context.Context, c Connector, thread string, n Note) {
	_, err := c.Send(ctx, thread, n, nil)
	h.mu.Lock()
	h.logOnce(c.Name(), err)
	h.mu.Unlock()
}

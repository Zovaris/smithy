package chat

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/net/remote"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
)

// connectPicker is /connect's state inside the palette box: every server with its agents and
// sessions, the Tailscale peers running smithy, and a typed host.
type connectPicker struct {
	loading  bool
	entering bool
	loaded   connectLoadedMsg
	code     *remote.Invite // a daemon that needs a pairing code: the box asks for it
	joining  bool
	joinErr  string
	// /servers: enter on a server opens its actions (detail) instead of switching there.
	manage   bool
	detail   string
	renaming bool
	confirm  string       // the action waiting for a second enter: "remove" or a device id
	devices  *devicesView // this machine's devices page, when open
	note     string       // what the last change did
}

// connectJoinedMsg is a join from /connect: the saved server, or why not (remote.ErrNeedsCode
// asks for the code).
type connectJoinedMsg struct {
	inv    remote.Invite
	server remote.Server
	err    error
}

// connectLoadedMsg is what /connect found: each saved server's status (local first) and the
// Tailscale peers not saved yet.
type connectLoadedMsg struct {
	statuses []remote.Status
	def      string // the saved default ("" is local)
	found    []remote.Found
	ferr     error
	err      error
}

// chatSwitch is where the chat goes once this program ends: a server name, local or a URL, and
// a session to open there.
type chatSwitch struct{ server, open string }

// defaultConnectLoad reads the servers file, probes every server and runs discovery, all at once.
// local is this machine's daemon URL and token ("" when none runs).
func defaultConnectLoad(local func() (string, string)) func() tea.Msg {
	return func() tea.Msg {
		ctx := context.Background()
		localURL, localTok := local()
		l, err := remote.Load(remote.File())
		if err != nil {
			return connectLoadedMsg{err: err}
		}
		all := append([]remote.Server{{Name: remote.Local, URL: localURL, Token: localTok}}, l.Servers...)
		type disc struct {
			f   []remote.Found
			err error
		}
		dc := make(chan disc, 1)
		go func() {
			f, err := remote.Discoverer{Status: remote.TailscaleStatus}.Discover(ctx)
			dc <- disc{f, err}
		}()
		var sts []remote.Status
		if localURL == "" {
			sts = append([]remote.Status{{Server: all[0]}}, remote.ProbeAll(ctx, all[1:], 2*time.Second)...)
		} else {
			sts = remote.ProbeAll(ctx, all, 2*time.Second)
		}
		d := <-dc
		var fresh []remote.Found
		for _, f := range d.f {
			known := false
			for _, s := range l.Servers {
				known = known || s.URL == f.URL
			}
			if !known {
				fresh = append(fresh, f)
			}
		}
		return connectLoadedMsg{statuses: sts, def: l.Default, found: fresh, ferr: d.err}
	}
}

// connectJoin pairs (when the invite carries a code) and saves a server from /connect.
func connectJoin(inv remote.Invite) (remote.Server, error) {
	h, _ := os.Hostname()
	return remote.Join(context.Background(), remote.File(), inv, h, false)
}

// showConnect is /connect: opens the server picker and loads it.
func (m *chatView) showConnect() tea.Cmd {
	m.overlay, m.pal = overlayPalette, palette{}
	m.picker = &connectPicker{loading: true}
	if m.connectLoad == nil {
		return nil
	}
	return m.connectLoad
}

func (m *chatView) connectLoaded(msg connectLoadedMsg) {
	if m.picker == nil {
		return
	}
	m.picker.loading, m.picker.loaded = false, msg
	m.pal.sel = 0
}

func serverKey(s remote.Server) string {
	if s.Name != "" {
		return s.Name
	}
	return s.URL
}

// switchServer ends this program so Chat reconnects to key. The saved default stays: smithy
// servers use (or smithy join) changes it, so a pick never strands the next bare smithy.
func (m *chatView) switchServer(key, open string) tea.Cmd {
	if key == m.server && open == "" {
		return nil
	}
	if key == m.server {
		m.open(open)
		return nil
	}
	m.switchTo = &chatSwitch{server: key, open: open}
	return tea.Quit
}

// join pairs (or checks it is let in) and saves inv's daemon, keeping the box open meanwhile.
func (m *chatView) join(inv remote.Invite) tea.Cmd {
	m.overlay = overlayPalette
	m.picker.joining, m.picker.joinErr = true, ""
	j := m.connectJoin
	return func() tea.Msg {
		if j == nil {
			return connectJoinedMsg{inv: inv, err: errors.New("joining is not available here")}
		}
		s, err := j(inv)
		return connectJoinedMsg{inv: inv, server: s, err: err}
	}
}

func (m *chatView) joined(msg connectJoinedMsg) tea.Cmd {
	if m.picker == nil {
		return nil
	}
	m.picker.joining = false
	switch {
	case errors.Is(msg.err, remote.ErrNeedsCode):
		inv := msg.inv
		m.picker.code, m.picker.entering, m.picker.joinErr = &inv, false, ""
		m.overlay, m.pal = overlayPalette, palette{}
		return nil
	case msg.err != nil:
		m.picker.joinErr = msg.err.Error()
		m.overlay, m.pal = overlayPalette, palette{}
		return nil
	}
	m.picker = nil
	m.overlay = overlayNone
	return m.switchServer(msg.server.Name, "")
}

// connectItems are the picker's rows, filtered by the typed query.
func (m chatView) connectItems() []palItem {
	t := m.th
	p := m.picker
	var errRow []palItem
	if p.joinErr != "" {
		errRow = []palItem{{group: "ERROR", glyph: t.G.Fail, color: t.Err, label: kit.Short(p.joinErr, 90), run: func(m *chatView) tea.Cmd {
			m.overlay = overlayPalette
			return nil
		}}}
	}
	if p.note != "" {
		errRow = append(errRow, palItem{group: "DONE", glyph: t.G.On, color: t.Ok, label: p.note, run: func(m *chatView) tea.Cmd { m.keep(); return nil }})
	}
	if p.joining {
		return []palItem{{group: "CONNECTING", glyph: t.G.Dot, color: t.Dim, label: "pairing…", run: func(m *chatView) tea.Cmd { m.overlay = overlayPalette; return nil }}}
	}
	if p.code != nil {
		inv := *p.code
		code := strings.TrimSpace(m.pal.query)
		label := "Pair with " + code
		if code == "" {
			label = "Pair with …"
		}
		return append(errRow, palItem{group: "PAIRING CODE FOR " + strings.ToUpper(inv.Name), glyph: "→", color: t.Accent, label: label,
			hint: "the code smithy remote on (or smithy pair) prints on " + inv.Name,
			run: func(m *chatView) tea.Cmd {
				if code == "" {
					m.overlay = overlayPalette
					return nil
				}
				inv.Code = remote.NormalizeCode(code)
				return m.join(inv)
			}})
	}
	if rows := m.serversItems(errRow); rows != nil {
		return rows
	}
	if p.entering {
		host := strings.TrimSpace(m.pal.query)
		label, hint := "Connect to "+kit.Short(host, 60), "a join string from smithy remote on, or http(s)://host:port"
		if host == "" {
			label = "Connect to …"
		}
		return append(errRow, palItem{group: "ENTER HOST", glyph: "→", color: t.Accent, label: label, hint: hint, run: func(m *chatView) tea.Cmd {
			inv, err := remote.ParseInvite(host, "")
			if err != nil {
				m.overlay = overlayPalette
				m.picker.joinErr = err.Error()
				return nil
			}
			return m.join(inv)
		}})
	}
	all := append([]palItem(nil), errRow...)
	if p.loading {
		all = append(all, palItem{group: "SERVERS", glyph: t.G.Dot, color: t.Dim, label: "checking servers…", run: func(*chatView) tea.Cmd { return nil }})
	}
	if p.loaded.err != nil {
		all = append(all, palItem{group: "SERVERS", glyph: t.G.Fail, color: t.Err, label: p.loaded.err.Error(), run: func(*chatView) tea.Cmd { return nil }})
	}
	for _, st := range p.loaded.statuses {
		key := serverKey(st.Server)
		g, c := t.G.On, t.Ok
		if !st.Online {
			g, c = t.G.Fail, t.Dim
		}
		label := key
		if key == m.server {
			label += "  (this chat)"
		}
		if key == p.loaded.def || key == remote.Local && p.loaded.def == "" {
			label += "  ★ default"
		}
		hint := remote.StatusLine(st)
		if key == remote.Local {
			hint = "this machine " + t.G.Dot + " " + hint
		} else {
			hint = st.Server.URL + " " + t.G.Dot + " " + hint
		}
		all = append(all, palItem{group: "SERVERS", glyph: g, color: c, label: label, hint: hint, run: func(m *chatView) tea.Cmd {
			if m.picker.manage {
				m.keep()
				m.picker.detail, m.picker.note = key, ""
				return nil
			}
			return m.switchServer(key, "")
		}})
		for _, s := range st.Sessions {
			sg, sc := m.sessionGlyph(s.Status)
			title, id := kit.Short(s.Title, 44), s.ID
			if title == "" {
				title = s.ID
			}
			all = append(all, palItem{group: "SERVERS", glyph: "  " + sg, color: sc, label: "  " + title, hint: strings.Trim(s.Agent+" "+t.G.Dot+" "+s.Status, " "+t.G.Dot),
				run: func(m *chatView) tea.Cmd { return m.switchServer(key, id) }})
		}
	}
	for _, f := range p.loaded.found {
		f := f
		all = append(all, palItem{group: "TAILSCALE", glyph: "+", color: t.Muted, label: f.Host, hint: f.URL + " " + t.G.Dot + " smithy " + f.Version,
			run: func(m *chatView) tea.Cmd {
				return m.join(remote.Invite{Routes: []string{f.URL}, Name: f.Host})
			}})
	}
	if p.loaded.ferr != nil && !p.loading {
		all = append(all, palItem{group: "TAILSCALE", glyph: t.G.Dot, color: t.Dim, label: kit.Short(p.loaded.ferr.Error(), 100), run: func(*chatView) tea.Cmd { return nil }})
	}
	all = append(all, palItem{group: "OTHER", glyph: "→", color: t.Muted, label: "Enter host…", hint: "paste a join string from smithy remote on, or a daemon URL",
		run: func(m *chatView) tea.Cmd {
			m.overlay, m.pal = overlayPalette, palette{}
			m.picker.entering = true
			return nil
		}})
	q := strings.ToLower(m.pal.query)
	var out []palItem
	for _, it := range all {
		if q == "" || strings.Contains(strings.ToLower(it.label+" "+it.hint), q) {
			out = append(out, it)
		}
	}
	return out
}

// connectTitle is the picker box's placeholder.
func (m chatView) connectTitle() string {
	switch p := m.picker; {
	case p.renaming:
		return "Type the new name for " + p.detail
	case p.devices != nil:
		return "Devices paired with this machine"
	case p.detail != "":
		return "Server " + p.detail
	case p.manage && p.code == nil && !p.entering:
		return "Servers: enter opens one, Enter host adds one"
	}
	if m.picker.code != nil {
		return "Type the pairing code"
	}
	if m.picker.entering {
		return "Paste a join string or a daemon URL"
	}
	return fmt.Sprintf("Pick a server (now: %s)", m.server)
}

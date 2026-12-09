package chat

import (
	"context"
	"errors"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/net/remote"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
)

// serversOps are what /servers changes: the saved servers (this device's servers.json) and the
// devices paired with this machine's daemon.
type serversOps struct {
	rename  func(old, name string) error
	use     func(name string) error
	remove  func(name string) error
	devices func() ([]api.Device, error)
	revoke  func(id string) error
	pair    func(scope string) (api.PairCode, error)
}

// defaultServersOps edits remote.File() and reaches this machine's daemon with its token.
func defaultServersOps(local func() (string, string)) serversOps {
	client := func() (*api.Client, error) {
		u, tok := local()
		if u == "" {
			return nil, errors.New("no daemon runs on this machine")
		}
		return &api.Client{Base: u, Token: tok}, nil
	}
	ctx := func() (context.Context, context.CancelFunc) {
		return context.WithTimeout(context.Background(), 5*time.Second)
	}
	return serversOps{
		rename: func(o, n string) error { return remote.Rename(remote.File(), o, n) },
		use:    func(n string) error { return remote.Use(remote.File(), n) },
		remove: func(n string) error { return remote.Remove(remote.File(), n) },
		devices: func() ([]api.Device, error) {
			c, err := client()
			if err != nil {
				return nil, err
			}
			x, cancel := ctx()
			defer cancel()
			return c.Devices(x)
		},
		revoke: func(id string) error {
			c, err := client()
			if err != nil {
				return err
			}
			x, cancel := ctx()
			defer cancel()
			return c.RevokeDevice(x, id)
		},
		pair: func(scope string) (api.PairCode, error) {
			c, err := client()
			if err != nil {
				return api.PairCode{}, err
			}
			x, cancel := ctx()
			defer cancel()
			return c.PairCode(x, scope)
		},
	}
}

// devicesView is /servers' Devices page for this machine's daemon.
type devicesView struct {
	list    []api.Device
	err     error
	loading bool
	pairing *api.PairCode
}

// serversDoneMsg ends a /servers change: what it did, or why not.
type serversDoneMsg struct {
	note string
	err  error
}

type devicesLoadedMsg struct {
	list []api.Device
	err  error
}

type pairedMsg struct {
	code api.PairCode
	err  error
}

// showServers is /servers: the /connect box where enter opens a server's actions.
func (m *chatView) showServers() tea.Cmd {
	c := m.showConnect()
	m.picker.manage = true
	return c
}

// keep holds the box open with an empty query, as each /servers step does.
func (m *chatView) keep() {
	m.overlay, m.pal = overlayPalette, palette{}
	m.picker.confirm = ""
}

// serversRun runs op off the loop, then reloads the list.
func (m *chatView) serversRun(note string, op func() error) tea.Cmd {
	m.keep()
	m.picker.detail, m.picker.renaming = "", false
	return func() tea.Msg {
		if op == nil {
			return serversDoneMsg{err: errors.New("not available here")}
		}
		return serversDoneMsg{note: note, err: op()}
	}
}

func (m *chatView) serversDone(msg serversDoneMsg) tea.Cmd {
	if m.picker == nil {
		return nil
	}
	m.picker.note, m.picker.joinErr = msg.note, ""
	if msg.err != nil {
		m.picker.note, m.picker.joinErr = "", msg.err.Error()
	}
	if m.picker.devices != nil {
		return m.loadDevices()
	}
	return m.connectLoad
}

func (m *chatView) loadDevices() tea.Cmd {
	m.keep()
	if m.picker.devices == nil {
		m.picker.devices = &devicesView{}
	}
	m.picker.devices.loading = true
	f := m.serverOps.devices
	return func() tea.Msg {
		if f == nil {
			return devicesLoadedMsg{err: errors.New("not available here")}
		}
		l, err := f()
		return devicesLoadedMsg{list: l, err: err}
	}
}

func (m *chatView) devicesLoaded(msg devicesLoadedMsg) {
	if m.picker == nil || m.picker.devices == nil {
		return
	}
	d := m.picker.devices
	d.loading, d.list, d.err = false, msg.list, msg.err
}

func (m *chatView) pairDevice(scope string) tea.Cmd {
	m.keep()
	f := m.serverOps.pair
	return func() tea.Msg {
		if f == nil {
			return pairedMsg{err: errors.New("not available here")}
		}
		c, err := f(scope)
		return pairedMsg{code: c, err: err}
	}
}

func (m *chatView) paired(msg pairedMsg) {
	if m.picker == nil || m.picker.devices == nil {
		return
	}
	if msg.err != nil {
		m.picker.joinErr = msg.err.Error()
		return
	}
	m.picker.joinErr = ""
	m.picker.devices.pairing = &msg.code
}

// serversItems are /servers' own pages: a rename, a server's actions or the devices page; nil
// when the server list shows.
func (m chatView) serversItems(errRow []palItem) []palItem {
	t := m.th
	p := m.picker
	back := palItem{group: "OTHER", glyph: "←", color: t.Muted, label: "Back", hint: "the server list", run: func(m *chatView) tea.Cmd {
		m.keep()
		m.picker.detail, m.picker.renaming, m.picker.devices = "", false, nil
		return nil
	}}
	switch {
	case p.renaming:
		old, name := p.detail, strings.TrimSpace(m.pal.query)
		label := "Rename " + old + " to " + name
		if name == "" {
			label = "Rename " + old + " to …"
		}
		return append(errRow, palItem{group: "RENAME", glyph: "→", color: t.Accent, label: label, hint: "one lower-case word", run: func(m *chatView) tea.Cmd {
			if name == "" {
				m.keep()
				return nil
			}
			f := m.serverOps.rename
			return m.serversRun("renamed "+old+" to "+strings.ToLower(name), func() error {
				if f == nil {
					return errors.New("not available here")
				}
				return f(old, name)
			})
		}}, back)
	case p.devices != nil:
		return append(errRow, m.devicesItems(back)...)
	case p.detail != "":
		return append(errRow, m.detailItems(back)...)
	}
	return nil
}

func (m chatView) detailItems(back palItem) []palItem {
	t := m.th
	p := m.picker
	key := p.detail
	g := "SERVER " + strings.ToUpper(key)
	var st remote.Status
	for _, s := range p.loaded.statuses {
		if serverKey(s.Server) == key {
			st = s
		}
	}
	var out []palItem
	if key != m.server {
		out = append(out, palItem{group: g, glyph: "→", color: t.Accent, label: "Connect", hint: "this chat moves to " + key, run: func(m *chatView) tea.Cmd { return m.switchServer(key, "") }})
	}
	if key != p.loaded.def && !(key == remote.Local && p.loaded.def == "") {
		out = append(out, palItem{group: g, glyph: "★", color: t.Muted, label: "Make default", hint: "a bare smithy opens here", run: func(m *chatView) tea.Cmd {
			f := m.serverOps.use
			return m.serversRun(key+" is the default", func() error {
				if f == nil {
					return errors.New("not available here")
				}
				return f(key)
			})
		}})
	}
	if key == remote.Local {
		out = append(out, palItem{group: g, glyph: "→", color: t.Muted, label: "Devices", hint: "paired devices: last seen, revoke, pair a new one", run: func(m *chatView) tea.Cmd { return m.loadDevices() }})
	} else {
		out = append(out, palItem{group: g, glyph: "✎", color: t.Muted, label: "Rename…", hint: st.Server.URL, run: func(m *chatView) tea.Cmd {
			m.keep()
			m.picker.renaming = true
			return nil
		}})
		if p.confirm == "remove" {
			out = append(out, palItem{group: g, glyph: t.G.Fail, color: t.Err, label: "Remove " + key + "? enter again", hint: "forgets its token on this device", run: func(m *chatView) tea.Cmd {
				f := m.serverOps.remove
				return m.serversRun("removed "+key, func() error {
					if f == nil {
						return errors.New("not available here")
					}
					return f(key)
				})
			}})
		} else {
			out = append(out, palItem{group: g, glyph: t.G.Fail, color: t.Muted, label: "Remove", hint: "forget this server", run: func(m *chatView) tea.Cmd {
				m.keep()
				m.picker.confirm = "remove"
				return nil
			}})
		}
	}
	return append(out, back)
}

func (m chatView) devicesItems(back palItem) []palItem {
	t := m.th
	d := m.picker.devices
	var out []palItem
	if pc := d.pairing; pc != nil {
		g := "PAIR (one use, until " + pc.Expires.Local().Format("15:04") + ")"
		if pc.Join != "" {
			js := "smithy join " + pc.Join
			out = append(out, palItem{group: g, glyph: "→", color: t.Accent, label: js, hint: "enter copies it: run it on the other machine (code " + pc.Code + ")", run: func(m *chatView) tea.Cmd {
				m.keep()
				m.picker.note = "copied the join string"
				return tea.SetClipboard(js)
			}})
		} else {
			out = append(out, palItem{group: g, glyph: "→", color: t.Accent, label: "code " + pc.Code, hint: "smithy remote on makes this daemon reachable and prints a join string", run: func(m *chatView) tea.Cmd { m.keep(); return nil }})
		}
	}
	switch {
	case d.loading:
		out = append(out, palItem{group: "DEVICES", glyph: t.G.Dot, color: t.Dim, label: "loading…", run: func(m *chatView) tea.Cmd { m.keep(); return nil }})
	case d.err != nil:
		out = append(out, palItem{group: "DEVICES", glyph: t.G.Fail, color: t.Err, label: kit.Short(d.err.Error(), 90), run: func(m *chatView) tea.Cmd { m.keep(); return nil }})
	case len(d.list) == 0:
		out = append(out, palItem{group: "DEVICES", glyph: t.G.Dot, color: t.Dim, label: "no paired devices yet", run: func(m *chatView) tea.Cmd { m.keep(); return nil }})
	}
	for _, dv := range d.list {
		scope := "full access"
		if dv.Scope == "ro" {
			scope = "read only"
		}
		seen := "never seen"
		if !dv.LastSeen.IsZero() {
			seen = "seen " + ago(time.Since(dv.LastSeen))
			if dv.LastAddr != "" {
				seen += " from " + dv.LastAddr
			}
		}
		hint := scope + " " + t.G.Dot + " " + seen
		id, name := dv.ID, dv.Name
		if m.picker.confirm == id {
			out = append(out, palItem{group: "DEVICES", glyph: t.G.Fail, color: t.Err, label: "Revoke " + name + "? enter again", hint: "its token stops working at once", run: func(m *chatView) tea.Cmd {
				f := m.serverOps.revoke
				return m.serversRun("revoked "+name, func() error {
					if f == nil {
						return errors.New("not available here")
					}
					return f(id)
				})
			}})
			continue
		}
		out = append(out, palItem{group: "DEVICES", glyph: t.G.On, color: t.Ok, label: name, hint: hint, run: func(m *chatView) tea.Cmd {
			m.keep()
			m.picker.confirm = id
			return nil
		}})
	}
	out = append(out,
		palItem{group: "ADD", glyph: "+", color: t.Muted, label: "Pair a device, full access", hint: "a one-use join string for another machine or phone", run: func(m *chatView) tea.Cmd { return m.pairDevice("rw") }},
		palItem{group: "ADD", glyph: "+", color: t.Muted, label: "Pair a device, read only", hint: "it can watch, never change", run: func(m *chatView) tea.Cmd { return m.pairDevice("ro") }},
		back)
	return out
}

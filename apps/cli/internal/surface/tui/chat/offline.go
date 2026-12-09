package chat

import (
	"fmt"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/net/remote"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/daemon"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
	"github.com/charmbracelet/colorprofile"
)

// offlineView is what bare smithy opens when its server does not answer: the cause and every
// server to switch to, instead of exiting before the user can pick another one.
type offlineView struct {
	th            kit.Theme
	server, url   string
	cause         string
	load          func() tea.Msg
	loading       bool
	rows          []remote.Status
	sel           int
	width, height int
	switchTo      *chatSwitch
}

func newOfflineView(th kit.Theme, server, url string, err error) offlineView {
	return offlineView{th: th, server: server, url: url, cause: offlineCause(err), loading: true}
}

// offlineCause is why the server did not answer, in words that say what to do.
func offlineCause(err error) string {
	s := err.Error()
	low := strings.ToLower(s)
	switch {
	case strings.Contains(s, "401"):
		return "is up but this device is not paired: run smithy remote on there, then smithy join <string> here"
	case strings.Contains(low, "refused"), strings.Contains(low, "deadline"), strings.Contains(low, "timeout"),
		strings.Contains(low, "no such host"), strings.Contains(low, "unreachable"), strings.Contains(low, "eof"):
		return "is offline (" + s + ")"
	}
	return "did not answer: " + s
}

func (o offlineView) Init() tea.Cmd { return o.load }

func (o offlineView) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		o.width, o.height = m.Width, m.Height
	case connectLoadedMsg:
		o.loading, o.rows = false, m.statuses
		for i, r := range o.rows {
			if serverKey(r.Server) == o.server {
				o.sel = i
			}
		}
	case tea.KeyPressMsg:
		switch m.String() {
		case "q", "esc", "ctrl+c":
			return o, tea.Quit
		case "up", "k":
			o.sel = wrapStep(o.sel, -1, len(o.rows))
		case "down", "j":
			o.sel = wrapStep(o.sel, 1, len(o.rows))
		case "r":
			o.switchTo = &chatSwitch{server: o.server}
			return o, tea.Quit
		case "l":
			o.switchTo = &chatSwitch{server: remote.Local}
			return o, tea.Quit
		case "enter":
			if o.sel < len(o.rows) {
				o.switchTo = &chatSwitch{server: serverKey(o.rows[o.sel].Server)}
				return o, tea.Quit
			}
		}
	}
	return o, nil
}

func (o offlineView) View() tea.View {
	t := o.th
	w := max(o.width, 40)
	var b strings.Builder
	where := o.server
	if o.url != "" && o.url != o.server {
		where += " (" + o.url + ")"
	}
	b.WriteString("\n  " + t.Fg(t.Err).Bold(true).Render(t.G.Fail+" "+where) + "\n")
	b.WriteString("  " + t.Fg(t.Text).Render(kit.Short(o.cause, w-4)) + "\n\n")
	b.WriteString("  " + t.Fg(t.Muted).Render("SERVERS") + "\n")
	if o.loading {
		b.WriteString("  " + t.Fg(t.Dim).Render("checking servers…") + "\n")
	}
	for i, st := range o.rows {
		key := serverKey(st.Server)
		g, c := t.G.On, t.Ok
		if !st.Online || st.Err != "" {
			g, c = t.G.Fail, t.Dim
		}
		mark := "  "
		if i == o.sel {
			mark = t.G.Sel + " "
		}
		hint := remote.StatusLine(st)
		if key == remote.Local {
			hint = "this machine " + t.G.Dot + " " + hint
		}
		line := fmt.Sprintf("%s%s %-12s %s", mark, g, key, hint)
		b.WriteString("  " + t.Fg(c).Render(kit.Short(line, w-4)) + "\n")
	}
	b.WriteString("\n  " + t.Fg(t.Dim).Render("enter connect "+t.G.Dot+" r retry "+o.server+" "+t.G.Dot+" l local "+t.G.Dot+" q quit") + "\n")
	b.WriteString("  " + t.Fg(t.Dim).Render("the saved default stays; smithy servers use <name> changes it") + "\n")
	v := tea.NewView(b.String())
	v.AltScreen = true
	return v
}

// runOffline shows the offline screen for server; a pick comes back as the next server to run.
func runOffline(server, url string, err error) (int, *chatSwitch) {
	p := colorprofile.TrueColor
	if os.Getenv("NO_COLOR") != "" {
		p = colorprofile.Ascii
	}
	o := newOfflineView(kit.NewTheme(true, p, kit.Utf8Locale()), server, url, err)
	o.load = defaultConnectLoad(func() (string, string) {
		i := daemon.Running()
		if i == nil {
			return "", ""
		}
		t, _ := daemon.LoadToken(daemon.TokenFile(), false)
		return i.URL(), t
	})
	fm, rerr := tea.NewProgram(o).Run()
	if rerr != nil {
		fmt.Fprintln(os.Stderr, "smithy chat:", rerr)
		return 1, nil
	}
	if fm, ok := fm.(offlineView); ok && fm.switchTo != nil {
		return 0, fm.switchTo
	}
	fmt.Fprintf(os.Stderr, "smithy chat: %s %s\n", server, o.cause)
	return 1, nil
}

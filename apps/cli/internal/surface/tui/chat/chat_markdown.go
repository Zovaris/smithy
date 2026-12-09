package chat

import (
	"hash/maphash"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
)

// mdRender draws sources as markdown in one helper run; tests swap it.
var mdRender = kit.MarkdownBatch

// mdSettle is how long a resize waits before the replies off screen render again.
var mdSettle = 300 * time.Millisecond

// mdMax caps the cache; past it the cache starts over.
const mdMax = 4096

// mdKey is one reply's render: its content hash at a width in a theme.
type mdKey struct {
	sum   uint64
	width int
	theme string
}

// mdCache keeps finished agent replies drawn as markdown. Renders run off the UI goroutine in
// one batch: a chat opening renders all its replies at once, a finished reply once, a resize the
// visible replies first and the rest once it settles. Scrolling only reads the cache.
type mdCache struct {
	rows     map[mdKey][]string // nil rows: the helper failed, keep the plain text
	busy     map[mdKey]bool
	width    int
	theme    string
	seq      int  // bumped per resize; a settle tick for an older one is dropped
	settling bool // a resize rendered the visible replies; the rest wait for the settle
}

func newMDCache() *mdCache {
	return &mdCache{rows: map[mdKey][]string{}, busy: map[mdKey]bool{}}
}

type mdDoneMsg struct {
	keys []mdKey
	out  []string
	ok   bool
}

type mdSettleMsg struct{ seq int }

var mdSeed = maphash.MakeSeed()

// mdText is the source of c when it is a finished agent reply drawn as markdown.
func mdText(c *chatMsg) (string, bool) {
	if c.who != "agent" || c.kind != "" || c.tool != nil || c.sh != nil {
		return "", false
	}
	return hideGoalMark(c.text), true
}

func (m chatView) mdKeyOf(c *chatMsg, src string) mdKey {
	if c.mdSrc != src || c.mdSum == 0 {
		c.mdSrc, c.mdSum = src, maphash.String(mdSeed, src)|1
	}
	return mdKey{c.mdSum, m.mdc.width, m.mdc.theme}
}

// mdRows is c's rendered rows at width bw, or false when they are not ready.
func (m chatView) mdRows(c *chatMsg, bw int) ([]string, bool) {
	if m.mdc == nil || bw != m.mdc.width {
		return nil, false
	}
	src, ok := mdText(c)
	if !ok {
		return nil, false
	}
	rows := m.mdc.rows[m.mdKeyOf(c, src)]
	return rows, rows != nil
}

// mdScan asks for the renders the view lacks: after a resize or theme change only the visible
// replies, until the settle tick; otherwise every finished reply not drawn yet. Nil when there is
// nothing to render, which is every scroll.
func (m chatView) mdScan() tea.Cmd {
	md := m.mdc
	if md == nil || m.width <= 0 || len(m.msgs) == 0 {
		return nil
	}
	bw, th := m.textWidth(m.tw()), m.th.MarkdownKey()
	if bw != md.width || th != md.theme {
		first := md.width == 0
		md.width, md.theme = bw, th
		if !first {
			md.seq++
			md.settling = true
			seq := md.seq
			return tea.Batch(m.mdRun(m.mdVisible()), tea.Tick(mdSettle, func(time.Time) tea.Msg { return mdSettleMsg{seq} }))
		}
	}
	if md.settling {
		return nil
	}
	return m.mdRun(m.msgs)
}

// mdVisible is the messages on screen, bottom up.
func (m chatView) mdVisible() []*chatMsg {
	i, r := m.seek()
	var out []*chatMsg
	for rows := -r; i >= 0 && rows < m.height; i-- {
		out = append(out, m.msgs[i])
		rows += len(m.wrap(i))
	}
	return out
}

// mdRun renders the replies in msgs that are neither drawn nor on their way, in one batch.
func (m chatView) mdRun(msgs []*chatMsg) tea.Cmd {
	md := m.mdc
	var keys []mdKey
	var srcs []string
	for _, c := range msgs {
		src, ok := mdText(c)
		if !ok {
			continue
		}
		k := m.mdKeyOf(c, src)
		if _, done := md.rows[k]; done || md.busy[k] {
			continue
		}
		md.busy[k] = true
		keys, srcs = append(keys, k), append(srcs, src)
	}
	if len(keys) == 0 {
		return nil
	}
	th, w := m.th, md.width
	return func() tea.Msg {
		out, ok := mdRender(th, srcs, w)
		return mdDoneMsg{keys: keys, out: out, ok: ok && len(out) == len(srcs)}
	}
}

// mdDone stores a batch; rows already wrapped are redrawn.
func (m *chatView) mdDone(d mdDoneMsg) {
	md := m.mdc
	if len(md.rows)+len(d.keys) > mdMax {
		md.rows = map[mdKey][]string{}
	}
	for i, k := range d.keys {
		delete(md.busy, k)
		if !d.ok {
			md.rows[k] = nil
			continue
		}
		md.rows[k] = mdLines(d.out[i])
	}
	if d.ok {
		m.ver++
	}
}

// mdLines is a render split into rows without the blank rows and the left margin glamour puts
// around a document, so a reply lines up with the plain notes beside it.
func mdLines(s string) []string {
	rows := strings.Split(strings.TrimRight(s, "\n"), "\n")
	blank := func(l string) bool { return strings.TrimSpace(ansi.Strip(l)) == "" }
	for len(rows) > 0 && blank(rows[0]) {
		rows = rows[1:]
	}
	for len(rows) > 0 && blank(rows[len(rows)-1]) {
		rows = rows[:len(rows)-1]
	}
	if rows == nil {
		return []string{}
	}
	cut := -1
	for _, l := range rows {
		p := ansi.Strip(l)
		if strings.TrimSpace(p) == "" {
			continue
		}
		if n := len(p) - len(strings.TrimLeft(p, " ")); cut < 0 || n < cut {
			cut = n
		}
	}
	if cut > 0 {
		for i, l := range rows {
			rows[i] = ansi.Cut(l, cut, ansi.StringWidth(l))
		}
	}
	return rows
}

// mdLanes is rows in the reply lane.
func (m chatView) mdLanes(rows []string, w int) []string {
	t := m.th
	out := make([]string, 0, len(rows)+1)
	for _, r := range rows {
		out = append(out, m.lane(w, "", m.railMark(false), t.Border, r, nil))
	}
	return append(out, m.gap(w))
}

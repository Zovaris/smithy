package chat

import (
	"fmt"
	"image/color"
	"math"
	"math/rand/v2"
	"strings"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
)

// /chill is a calm full-screen forge while turns run, dark in either theme: embers drifting up
// from a warm floor, a big clock, finished sessions as toasts, the ask panel low on the screen and
// one status line. ↑ opens the composer over the scene, Esc leaves; every other key does nothing.

// chillEvery is the frame interval: 10 fps, under the 12 fps cap.
const chillEvery = time.Second / 10

// chillMsg advances the scene one frame; gen drops ticks from an earlier /chill.
type chillMsg struct{ gen int }

type ember struct{ x, y, z, vy, ph float64 }

// chillCard is a session that finished while /chill showed.
type chillCard struct {
	title, text string
	at          time.Time
}

type chillState struct {
	gen, frame int
	compose    bool
	w, h       int
	embers     []ember
	cards      []chillCard
	rng        *rand.Rand
}

var chillGen atomic.Int64

// startChill opens /chill while a session works; reduced motion draws one still frame.
func (m *chatView) startChill() tea.Cmd {
	if len(m.workingIDs()) == 0 {
		m.status("/chill plays while a turn runs")
		return nil
	}
	c := &chillState{gen: int(chillGen.Add(1)), rng: rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), 7))}
	m.chill = c
	m.input.SetValue("")
	if len(m.pending) > 0 && m.overlay == overlayNone {
		m.card.id = ""
		m.offerAsk()
	}
	if m.still {
		for range 40 {
			c.step(max(m.width, 20), max(m.height-1, 1))
		}
		return nil
	}
	return chillTick(c.gen)
}

func chillTick(gen int) tea.Cmd {
	return tick(chillEvery, func(time.Time) tea.Msg { return chillMsg{gen: gen} })
}

// chillStep moves the scene one frame and asks for the next; a stale tick stops.
func (m *chatView) chillStep(msg chillMsg) tea.Cmd {
	if m.chill == nil || msg.gen != m.chill.gen || m.still {
		return nil
	}
	m.chill.step(max(m.width, 20), max(m.height-1, 1))
	return chillTick(msg.gen)
}

// chillKey: esc leaves (or closes the composer), ↑ opens the composer, ctrl+c still quits, and
// every other key does nothing unless the composer is open.
func (m chatView) chillKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd, bool) {
	c := m.chill
	k := msg.String()
	switch {
	case k == "ctrl+c":
		return m, nil, false
	case k == "esc" && c.compose:
		c.compose = false
		m.input.SetValue("")
		return m, nil, true
	case k == "esc":
		m.chill = nil
		return m, nil, true
	case c.compose:
		if k == "enter" && len(m.popup()) == 0 {
			c.compose = false
		}
		return m, nil, false
	case k == "up":
		c.compose = true
		return m, m.input.Focus(), true
	}
	return m, nil, true
}

// chillFinished leaves a card for session id when it finishes under /chill: its title and its
// last agent message.
func (m *chatView) chillFinished(id string) {
	if m.chill == nil {
		return
	}
	prev := m.convs[id]
	if id == m.current {
		prev = m.msgs
	}
	text := ""
	for j := len(prev) - 1; j >= 0; j-- {
		if c := prev[j]; c.who != "you" && c.kind == "" && strings.TrimSpace(c.text) != "" {
			text = c.text
			break
		}
	}
	title := shortSessionID(id)
	if s := m.sessionByID(id); s != nil && s.title != "" {
		title = s.title
	}
	m.chill.cards = append(m.chill.cards, chillCard{title: title, text: text, at: m.clockNow()})
	if len(m.chill.cards) > 3 {
		m.chill.cards = m.chill.cards[1:]
	}
}

func (c *chillState) step(w, h int) {
	c.frame++
	if c.w != w || c.h != h {
		c.w, c.h, c.embers = w, h, nil
	}
	if c.embers == nil {
		n := max(24, w*h/40)
		for range n {
			c.embers = append(c.embers, c.ember(w, h, true))
		}
	}
	t := float64(c.frame)
	for i := range c.embers {
		e := &c.embers[i]
		e.y += e.vy
		e.x += math.Sin(t*0.04+e.ph) * 0.05 * (0.5 + e.z)
		if e.y < 0 || e.x < -1 || e.x > float64(w) {
			*e = c.ember(w, h, false)
		}
	}
}

func (c *chillState) ember(w, h int, any bool) ember {
	e := ember{x: c.rng.Float64() * float64(w), z: c.rng.Float64(), ph: c.rng.Float64() * 2 * math.Pi}
	e.y = float64(h) - 1 - c.rng.Float64()*1.5
	if any {
		e.y = c.rng.Float64() * float64(h)
	}
	e.vy = -(0.03 + 0.1*e.z)
	return e
}

// The scene's fixed dark colors: /chill is dark in either theme (chill-tui.png).
var (
	chBG    = lipgloss.Color("#0e1116")
	chEmber = lipgloss.Color("#f2762e")
	chSteel = lipgloss.Color("#b4b4bb")
	chDim   = lipgloss.Color("#4e5460")
	chInk   = lipgloss.Color("#e6e6ea")
	chPanel = lipgloss.Color("#1a1b1e")
	chSel   = lipgloss.Color("#26272a")
	chOK    = lipgloss.Color("#4cc38a")
	chWait  = lipgloss.Color("#e3b341")
	chLine  = lipgloss.Color("#464a54")
	chClock = lipgloss.Color("#60626a")
)

// heatColor is the embers' ramp: dark, deep red, ember, gold.
func heatColor(f float64) color.Color {
	stops := []color.Color{chBG, lipgloss.Color("#4a2616"), lipgloss.Color("#a8552c"), lipgloss.Color("#d99a6c")}
	at := []float64{0, 0.4, 0.8, 1}
	for i := 1; i < len(at); i++ {
		if f <= at[i] {
			return mix(stops[i-1], stops[i], (f-at[i-1])/(at[i]-at[i-1]))
		}
	}
	return stops[len(stops)-1]
}

// cell is one character of the scene with its colors.
type cell struct {
	ch     string
	fg, bg color.Color
}

// canvas is the scene as cells, drawn back to front and rendered once.
type canvas struct {
	w, h  int
	cells []cell
}

func newCanvas(w, h int) *canvas {
	c := &canvas{w: w, h: h, cells: make([]cell, w*h)}
	for i := range c.cells {
		c.cells[i] = cell{" ", chSteel, chBG}
	}
	return c
}

func (c *canvas) put(x, y int, ch string, fg color.Color) {
	if x >= 0 && y >= 0 && x < c.w && y < c.h {
		c.cells[y*c.w+x].ch, c.cells[y*c.w+x].fg = ch, fg
	}
}

func (c *canvas) bg(x, y int, bg color.Color) {
	if x >= 0 && y >= 0 && x < c.w && y < c.h {
		c.cells[y*c.w+x].bg = bg
	}
}

// text writes s from x on row y and returns the column after it.
func (c *canvas) text(x, y int, s string, fg color.Color) int {
	for _, r := range s {
		c.put(x, y, string(r), fg)
		x++
	}
	return x
}

// box fills a w×h panel and draws its square border.
func (c *canvas) box(x, y, w, h int, line, fill color.Color) {
	for j := range h {
		for i := range w {
			c.put(x+i, y+j, " ", line)
			c.bg(x+i, y+j, fill)
		}
	}
	for i := 1; i < w-1; i++ {
		c.put(x+i, y, "─", line)
		c.put(x+i, y+h-1, "─", line)
	}
	for j := 1; j < h-1; j++ {
		c.put(x, y+j, "│", line)
		c.put(x+w-1, y+j, "│", line)
	}
	c.put(x, y, "┌", line)
	c.put(x+w-1, y, "┐", line)
	c.put(x, y+h-1, "└", line)
	c.put(x+w-1, y+h-1, "┘", line)
}

// rows renders the canvas, one style per run of equal colors.
func (c *canvas) rows() []string {
	out := make([]string, c.h)
	for y := range c.h {
		var b strings.Builder
		run := strings.Builder{}
		var fg, bg color.Color
		flush := func() {
			if run.Len() > 0 {
				b.WriteString(lipgloss.NewStyle().Foreground(fg).Background(bg).Render(run.String()))
				run.Reset()
			}
		}
		for x := range c.w {
			e := c.cells[y*c.w+x]
			if e.fg != fg || e.bg != bg {
				flush()
				fg, bg = e.fg, e.bg
			}
			run.WriteString(e.ch)
		}
		flush()
		out[y] = b.String()
	}
	return out
}

// clockGlyphs are the big clock's 3×5 digits; each pixel is two cells.
var clockGlyphs = map[rune][5]string{
	'0': {"███", "█ █", "█ █", "█ █", "███"}, '1': {" █ ", "██ ", " █ ", " █ ", "███"},
	'2': {"███", "  █", "███", "█  ", "███"}, '3': {"███", "  █", "███", "  █", "███"},
	'4': {"█ █", "█ █", "███", "  █", "  █"}, '5': {"███", "█  ", "███", "  █", "███"},
	'6': {"███", "█  ", "███", "█ █", "███"}, '7': {"███", "  █", "  █", "  █", "  █"},
	'8': {"███", "█ █", "███", "█ █", "███"}, '9': {"███", "█ █", "███", "  █", "███"},
	':': {"   ", " █ ", "   ", " █ ", "   "},
}

// clock draws HH:MM in block digits centred on row y, on a cleared patch so no ember shows
// between the digits.
func (c *canvas) clock(now time.Time, y int) {
	s := now.Format("15:04")
	cw := len(s)*8 - 2
	x0 := (c.w - cw) / 2
	for j := -1; j <= 5; j++ {
		for i := -2; i < cw+2; i++ {
			c.put(x0+i, y+j, " ", chSteel)
		}
	}
	x := x0
	for _, r := range s {
		for j, row := range clockGlyphs[r] {
			for i, p := range []rune(row) {
				if p != ' ' {
					c.put(x+i*2, y+j, "█", chClock)
					c.put(x+i*2+1, y+j, "█", chClock)
				}
			}
		}
		x += 8
	}
}

// chillView is the scene: drifting embers over a warm floor, the big clock, the finished
// sessions as toasts top right, the ask panel low, the status line and the key hints ("↑ reply · esc leave").
func (m chatView) chillView(w int) tea.View {
	c := m.chill
	h := max(m.height, 2)
	sh := h - 1
	cv := newCanvas(w, h)
	tt := float64(c.frame)
	for _, e := range c.embers {
		x, y := int(math.Round(e.x)), int(math.Round(e.y))
		if y >= sh {
			continue
		}
		fade := (1 - 0.55*kit.Clamp01(e.y/float64(sh))) * (0.6 + 0.4*math.Sin(tt*0.3+e.ph))
		g := "."
		if e.z > 0.7 {
			g = "*"
		} else if e.z > 0.35 {
			g = "·"
		}
		cv.put(x, y, g, heatColor(fade*(0.6+0.4*e.z)))
	}
	if sh >= 16 && w >= 44 {
		cv.clock(m.clockNow(), sh*13/49)
	}
	m.chillToasts(cv)
	if m.overlay == overlayAsk {
		m.chillAskBox(cv)
	}
	x := cv.text(2, h-1, m.chillVerb(), chEmber)
	for _, p := range m.chillParts() {
		x = cv.text(x, h-1, " · ", chDim)
		x = cv.text(x, h-1, p, chSteel)
	}
	keys := []string{"esc", "leave"}
	if !c.compose && len(m.pending) == 0 && m.current != "" {
		keys = append([]string{"↑", "reply"}, keys...)
	}
	kw := 0
	for i := 0; i < len(keys); i += 2 {
		kw += ansi.StringWidth(keys[i]) + 1 + len(keys[i+1]) + 3
	}
	x = w - 2 - (kw - 3)
	for i := 0; i < len(keys); i += 2 {
		if i > 0 {
			x = cv.text(x, h-1, " · ", chDim)
		}
		x = cv.text(x, h-1, keys[i], chSteel)
		x = cv.text(x, h-1, " "+keys[i+1], chDim)
	}
	rows := cv.rows()
	if c.compose {
		comp := m.composer(w)
		for i, r := range comp {
			if y := h - 1 - len(comp) + i; y >= 0 {
				rows[y] = r + strings.Repeat(" ", max(w-ansi.StringWidth(r), 0))
			}
		}
	}
	v := tea.NewView(strings.Join(rows, "\n"))
	v.AltScreen = true
	return v
}

// chillToasts draws the finished sessions top right: ✓ title, how long ago, the last message in
// two lines; the older ones fade.
func (m chatView) chillToasts(cv *canvas) {
	tw := min(44, cv.w-4)
	if tw < 20 {
		return
	}
	n := len(m.chill.cards)
	for i, card := range m.chill.cards {
		op := []float64{1, 0.7, 0.45}[min(n-1-i, 2)]
		x, y := cv.w-tw-2, 1+i*6
		if y+5 > cv.h-2 {
			return
		}
		fill := mix(chBG, chPanel, op)
		cv.box(x, y, tw, 5, mix(chBG, lipgloss.Color("#3c404a"), op), fill)
		ago := shortAgo(m.clockNow().Sub(card.at))
		cv.text(x+2, y+1, "✓", mix(chBG, chOK, op))
		cv.text(x+4, y+1, kit.Short(card.title, tw-8-len(ago)), mix(chBG, chInk, op))
		cv.text(x+tw-2-len(ago), y+1, ago, mix(chBG, chDim, op))
		ls := strings.Split(ansi.Wrap(kit.Clean(card.text), tw-7, ""), "\n")
		if len(ls) > 2 {
			ls = []string{ls[0], kit.Short(ls[1], tw-8) + "…"}
		}
		for j, l := range ls {
			if strings.TrimSpace(l) != "" {
				cv.text(x+4, y+2+j, l, mix(chBG, chSteel, op*0.8))
			}
		}
	}
}

// shortAgo is "now", "2m" or "1h".
func shortAgo(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
	return fmt.Sprintf("%dh", int(d.Hours()))
}

// chillVerb and chillParts are the status line: the forge verb, then the turn's elapsed time,
// its tokens and tok/s, and how many sessions run.
func (m chatView) chillVerb() string {
	if len(m.workingIDs()) == 0 {
		return "all quiet"
	}
	_, verb := m.th.TurnLoader(m.current, m.turnSince())
	return verb
}

func (m chatView) turnSince() time.Time {
	for _, s := range m.sessions {
		if s.id == m.current {
			return s.turn
		}
	}
	return time.Time{}
}

func (m chatView) chillParts() []string {
	var parts []string
	n := len(m.workingIDs())
	if since := m.turnSince(); n > 0 && !since.IsZero() {
		d := m.since(since).Round(time.Second)
		parts = append(parts, fmt.Sprintf("%dm %02ds", int(d.Minutes()), int(d.Seconds())%60))
	}
	if out := m.turnOut[m.current]; out > 0 {
		parts = append(parts, strings.ToLower(kTok(out))+" tok")
	}
	if r := m.liveTPS(m.current).String(); r != "" {
		parts = append(parts, r)
	}
	return append(parts, fmt.Sprintf("%d running", n))
}

// chillAskBox is the waiting ask or decision as chill-tui.png draws it: a bordered box low on the
// scene, the state square and the question, Skip [Esc], then the options with the focused one
// marked ▌ and its number in ember, descriptions on the right, and Other… last.
func (m chatView) chillAskBox(cv *canvas) {
	if len(m.pending) == 0 {
		return
	}
	d := m.askCur()
	pw := min(72, cv.w-4)
	type row struct{ label, desc string }
	var rs []row
	for _, o := range d.Options {
		l, desc, _ := strings.Cut(o, " — ")
		rs = append(rs, row{l, desc})
	}
	other := isAsk(d) || d.Other
	if other {
		l := "Other…"
		if m.card.other != "" {
			l = m.card.other + "▏"
		}
		rs = append(rs, row{l, "type an answer"})
	}
	head := "Skip "
	if n := len(d.Questions); n > 1 {
		head = fmt.Sprintf("%d of %d   Skip ", m.card.step+1, n)
	}
	qs := []string{kit.Short(d.Question, pw-10-len(head)-5)}
	if strings.Contains(d.Question, "\n") { // a plan is read whole before its yes
		qs = strings.Split(ansi.Wrap(d.Question, pw-10-len(head)-5, ""), "\n")
		if room := max(cv.h-len(rs)-9, 1); len(qs) > room {
			qs = append(qs[:room-1:room-1], fmt.Sprintf("… %d more lines: leave /chill to read them", len(qs)-room+1))
		}
		if d.Detail != "" {
			qs = append(qs, "ctrl+o leaves /chill and shows the whole plan")
		}
	}
	ph := len(rs) + len(qs) + 3
	px, py := (cv.w-pw)/2, cv.h-ph-4
	if py < 1 {
		py = 1
	}
	cv.box(px, py, pw, ph, chLine, chPanel)
	cv.text(px+2, py+1, "■", chWait)
	for i, q := range qs {
		cv.text(px+4, py+1+i, q, chInk)
	}
	x := cv.text(px+pw-4-len(head)-5, py+1, head, chSteel)
	cv.text(x, py+1, "[Esc]", chDim)
	for j, r := range rs {
		y, f := py+2+len(qs)+j, j == m.card.sel
		fill := chPanel
		if f {
			fill = chSel
			cv.put(px+1, y, "▌", chEmber)
		}
		for i := 1; i < pw-1; i++ {
			cv.bg(px+i, y, fill)
		}
		num := chDim
		if f {
			num = chEmber
		}
		cv.text(px+3, y, fmt.Sprint(j+1), num)
		lc := chInk
		if other && j == len(rs)-1 && m.card.other == "" {
			lc = chDim
		}
		desc := kit.Short(r.desc, pw/2)
		cv.text(px+6, y, kit.Short(r.label, pw-10-len([]rune(desc))), lc)
		cv.text(px+pw-2-len([]rune(desc)), y, desc, chDim)
	}
}

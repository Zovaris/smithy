package chat

import (
	"context"
	"fmt"
	"image/color"
	"math"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
	"github.com/charmbracelet/colorprofile"
)

// lifeAPI is the daemon's GET /v1/usage/life: lifetime totals and the day series.
type lifeAPI interface {
	Life(ctx context.Context) (events.LifeReport, error)
}

// lifeMsg carries the lifetime report to /usage.
type lifeMsg struct{ r events.LifeReport }

// usageLifetime is the index of the lifetime chip in usagePeriods.
const usageLifetime = 5

// loadLife asks for the lifetime report; nil when the daemon client cannot.
func (m chatView) loadLife() tea.Cmd {
	a, ok := m.cfg.(lifeAPI)
	if !ok {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		r, err := a.Life(ctx)
		if err != nil {
			return sessionErrMsg{what: "/usage", err: err}
		}
		return lifeMsg{r}
	}
}

// lifeKey moves the heatmap selection: left and right a week, up and down a day, kept inside
// the weeks on screen.
func (m chatView) lifeKey(k string) chatView {
	if m.life == nil || len(m.life.Series) == 0 {
		return m
	}
	n := len(m.life.Series)
	sel := m.lifeSel
	if sel < 0 || sel >= n {
		sel = n - 1
	}
	switch k {
	case "left", "h":
		sel -= 7
	case "right", "l":
		sel += 7
	case "up", "k":
		sel--
	case "down", "j":
		sel++
	case "end":
		sel = n - 1
	}
	lo := (lifeWeeks(n) - m.lifeShown()) * 7
	m.lifeSel = max(min(sel, n-1), lo)
	return m
}

// lifeWeeks is how many week columns n days starting on a Sunday fill.
func lifeWeeks(n int) int { return (n + 6) / 7 }

// lifeShown is how many weeks fit the box: two cells each after the weekday labels.
func (m chatView) lifeShown() int {
	bw := max(min(120, m.width-6), min(m.width, 40))
	n := events.SeriesWeeks
	if m.life != nil {
		n = lifeWeeks(len(m.life.Series))
	}
	return max(min(n, (bw-10)/2), 1)
}

// lifeRamp is the heatmap's levels 0-4: the empty cell, then one hue from faint to the accent.
func (m chatView) lifeRamp() []color.Color {
	t := m.th
	if t.Plain || t.Accent == nil {
		return nil
	}
	step := func(f float64) color.Color {
		c := mixRGB(t.Raised, t.Accent, f)
		if t.Profile() < colorprofile.TrueColor {
			c = nearHue(c, t.Accent)
		}
		return c
	}
	return []color.Color{t.Border, step(0.35), step(0.58), step(0.8), t.Accent}
}

// nearHue is the xterm-256 cube colour closest to c whose hue is within 20 degrees of accent's,
// so a 256-colour terminal does not round a dim orange to olive; c when none is.
func nearHue(c, accent color.Color) color.Color {
	h0, _ := hueOf(accent)
	cr, cg, cb, _ := c.RGBA()
	lv := [6]uint8{0, 95, 135, 175, 215, 255}
	best, bd := c, -1
	for _, r := range lv {
		for _, g := range lv {
			for _, b := range lv {
				x := color.RGBA{r, g, b, 255}
				h, sat := hueOf(x)
				if dh := math.Abs(math.Mod(h-h0+540, 360) - 180); sat < 0.3 || dh > 20 {
					continue
				}
				dr, dg, db := int(r)-int(cr>>8), int(g)-int(cg>>8), int(b)-int(cb>>8)
				if d := dr*dr + dg*dg + db*db; bd < 0 || d < bd {
					best, bd = x, d
				}
			}
		}
	}
	return best
}

// hueOf is c's hue in degrees and its HSV saturation.
func hueOf(c color.Color) (float64, float64) {
	r, g, b, _ := c.RGBA()
	R, G, B := float64(r>>8)/255, float64(g>>8)/255, float64(b>>8)/255
	hi, lo := max(R, G, B), min(R, G, B)
	if hi == 0 || hi == lo {
		return 0, 0
	}
	d := hi - lo
	var h float64
	switch hi {
	case R:
		h = math.Mod((G-B)/d, 6)
	case G:
		h = (B-R)/d + 2
	default:
		h = (R-G)/d + 4
	}
	return math.Mod(h*60+360, 360), d / hi
}

// mixRGB is f of the way from a to b in straight RGB, which keeps b's hue as it fades (a
// perceptual blend between a grey and an orange passes through olive).
func mixRGB(a, b color.Color, f float64) color.Color {
	ar, ag, ab, _ := a.RGBA()
	br, bg, bb, _ := b.RGBA()
	m := func(x, y uint32) uint8 { return uint8((float64(x>>8)*(1-f) + float64(y>>8)*f) + 0.5) }
	return color.RGBA{m(ar, br), m(ag, bg), m(ab, bb), 255}
}

// lifeView is the lifetime chip of /usage: six tiles, the day heatmap with the selected day's
// detail and a legend, then the last 7 days as a table.
func (m chatView) lifeView(bw int) []string {
	t := m.th
	bg := on(t.Raised)
	row := func(s string) string { return fill(bg, bw, s) }
	if m.life == nil {
		return []string{row("  " + t.Fg(t.Muted).Render("reading the events log…")), row("")}
	}
	r := *m.life
	cost := fmt.Sprintf("$%.2f", r.Cost)
	costLab := "spent"
	if r.Estimated {
		costLab = "spent, est."
	}
	peak, peakSub := "—", ""
	if r.PeakDay != "" {
		peak, peakSub = r.PeakDay, kilo(r.PeakTokens)+" tokens"
	}
	first := r.First
	if first == "" {
		first = "—"
	}
	tiles := []lifeTile{
		{kilo(r.Tokens), "tokens", fmt.Sprintf("%d messages", r.Runs)},
		{cost, costLab, ""},
		{peak, "peak day", peakSub},
		{fmt.Sprint(r.DaysUsed), "days used", ""},
		{fmt.Sprintf("%d days", r.Streak), "streak", fmt.Sprintf("longest %d", r.Longest)},
		{first, "first used", ""},
	}
	per := 6
	if bw < 100 {
		per = 3
	}
	if bw < 54 {
		per = 2
	}
	var out []string
	for i := 0; i < len(tiles); i += per {
		out = append(out, m.lifeTiles(tiles[i:min(i+per, len(tiles))], bw, per)...)
		out = append(out, row(""))
	}
	out = append(out, m.lifeHeat(r, bw)...)
	out = append(out, row(""))
	out = append(out, m.lifeWeek(r.Week, bw)...)
	return out
}

type lifeTile struct{ big, lab, sub string }

// lifeTiles is one row of tiles, per to a row: an accent tick, the number, its label and a note.
func (m chatView) lifeTiles(ts []lifeTile, bw, per int) []string {
	t := m.th
	tw := (bw - 4 - (per-1)*2) / per
	ov := on(t.Overlay)
	var out []string
	for line := range 4 {
		s := on(t.Raised).Render("  ")
		for i, tl := range ts {
			var c string
			switch line {
			case 0:
				if t.G.Unicode {
					c = t.Fg(t.Accent).Render("▀▀")
				}
			case 1:
				c = " " + t.Fg(t.Strong).Bold(true).Render(tl.big)
			case 2:
				c = " " + t.Fg(t.Text).Render(tl.lab)
			case 3:
				c = " " + t.Fg(t.Dim).Render(tl.sub)
			}
			s += fill(ov, tw, c)
			if i < len(ts)-1 {
				s += on(t.Raised).Render("  ")
			}
		}
		out = append(out, fill(on(t.Raised), bw, s))
	}
	return out
}

// lifeHeat is the heatmap: a row per weekday, a column per week (the newest on the right, as
// many as fit), month names above, the selected day's numbers and a less-to-more legend below.
func (m chatView) lifeHeat(r events.LifeReport, bw int) []string {
	t := m.th
	bg := on(t.Raised)
	row := func(s string) string { return fill(bg, bw, s) }
	n := len(r.Series)
	if n == 0 {
		return nil
	}
	sel := m.lifeSel
	if sel < 0 || sel >= n {
		sel = n - 1
	}
	shown := m.lifeShown()
	w0 := lifeWeeks(n) - shown
	ramp := m.lifeRamp()
	glyph, mark := "■", "▣"
	if !t.G.Unicode {
		glyph, mark = "#", "@"
	}
	plain := []string{"·", "-", "+", "*", "#"}
	cell := func(i int) string {
		d := r.Series[i]
		switch {
		case i == sel && ramp != nil:
			return lipgloss.NewStyle().Foreground(t.Strong).Render(mark)
		case i == sel:
			return mark
		case ramp == nil:
			return plain[d.Level]
		}
		return lipgloss.NewStyle().Foreground(ramp[d.Level]).Render(glyph)
	}
	head := fmt.Sprintf("%d active days in %d weeks", usedIn(r.Series[w0*7:]), shown)
	out := []string{row("  " + t.Fg(t.Strong).Bold(true).Render("Activity") + "  " + t.Fg(t.Dim).Render(head))}
	months := []byte(strings.Repeat(" ", shown*2))
	last := ""
	for w := range shown {
		day, _ := time.Parse(time.DateOnly, r.Series[(w0+w)*7].Day)
		if mo := day.Format("Jan"); mo != last {
			if last != "" && w*2+3 <= len(months) {
				copy(months[w*2:], mo)
			}
			last = mo
		}
	}
	out = append(out, row("  "+"     "+t.Fg(t.Dim).Render(string(months))))
	names := [7]string{"", "Mon", "", "Wed", "", "Fri", ""}
	for wd := range 7 {
		s := "  " + t.Fg(t.Dim).Render(fmt.Sprintf("%-4s ", names[wd]))
		for w := range shown {
			i := (w0+w)*7 + wd
			if i >= n {
				break
			}
			s += cell(i) + " "
		}
		out = append(out, row(s))
	}
	d := r.Series[sel]
	day, _ := time.Parse(time.DateOnly, d.Day)
	info := t.Fg(t.Strong).Render(day.Format("Mon ")+d.Day) + t.Fg(t.Muted).Render(fmt.Sprintf(" %s %s tok %s %d sess %s $%.2f",
		t.G.Dot, kilo(d.Total()), t.G.Dot, d.Sessions, t.G.Dot, d.Cost))
	if bw >= 80 {
		info = t.Fg(t.Strong).Render(day.Format("Mon ")+d.Day) + t.Fg(t.Muted).Render(fmt.Sprintf(" %s %s tokens %s %d session%s %s %d messages %s $%.2f",
			t.G.Dot, kilo(d.Total()), t.G.Dot, d.Sessions, plural(d.Sessions), t.G.Dot, d.Runs, t.G.Dot, d.Cost))
	}
	if d.Total() == 0 {
		info = t.Fg(t.Strong).Render(day.Format("Mon ")+d.Day) + t.Fg(t.Muted).Render(" "+t.G.Dot+" no activity")
	}
	legend := t.Fg(t.Dim).Render("less ")
	for lv := range 5 {
		if ramp == nil {
			legend += plain[lv]
		} else {
			legend += lipgloss.NewStyle().Foreground(ramp[lv]).Render(glyph)
		}
		legend += " "
	}
	legend += t.Fg(t.Dim).Render("more") + "  "
	out = append(out, row(""), row("  "+info))
	note := ""
	if bw >= 80 {
		note = "  " + t.Fg(t.Dim).Render("levels are quarters of your active days")
	}
	out = append(out, row(spread(note, legend, bw)))
	return out
}

func usedIn(s []events.LifeDay) int {
	n := 0
	for _, d := range s {
		if d.Runs > 0 {
			n++
		}
	}
	return n
}

// lifeWeek is the last 7 days as a table, today last; narrow boxes drop the input columns.
func (m chatView) lifeWeek(week []events.LifeDay, bw int) []string {
	t := m.th
	bg := on(t.Raised)
	row := func(s string) string { return fill(bg, bw, s) }
	cols := []string{"Messages", "Input", "Cache read", "Output", "Total"}
	val := func(d events.LifeDay) []string {
		return []string{fmt.Sprint(d.Runs), kilo(d.Input), kilo(d.CacheRead), kilo(d.Output), kilo(d.Total())}
	}
	keep := []int{0, 1, 2, 3, 4}
	if bw < 70 {
		keep = []int{0, 3, 4}
	}
	cw := max(min((bw-18)/len(keep), 14), 8)
	line := func(first string, cells []string, st func(string) string) string {
		s := "  " + st(fmt.Sprintf("%-14s", first))
		for _, k := range keep {
			s += st(fmt.Sprintf("%*s", cw, kit.Short(cells[k], cw-1)))
		}
		return row(s)
	}
	out := []string{row("  " + t.Fg(t.Strong).Bold(true).Render("Last 7 days"))}
	out = append(out, line("Day", cols, func(s string) string { return t.Fg(t.Dim).Render(s) }))
	var sum events.LifeDay
	for _, d := range week {
		day, _ := time.Parse(time.DateOnly, d.Day)
		st := func(s string) string { return t.Fg(t.Text).Render(s) }
		if d.Runs == 0 {
			st = func(s string) string { return t.Fg(t.Muted).Render(s) }
		}
		out = append(out, line(day.Format("Mon Jan 2"), val(d), st))
		sum.Runs += d.Runs
		sum.Input += d.Input
		sum.CacheRead += d.CacheRead
		sum.CacheWrite += d.CacheWrite
		sum.Output += d.Output
	}
	out = append(out, line("Total", val(sum), func(s string) string { return t.Fg(t.Strong).Bold(true).Render(s) }))
	return out
}

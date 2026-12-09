package kit

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// fps is the frame rate while the splash, the shimmer, the cap meter or a running item move; at rest no frames run.
const Fps = 15

// breathSecs is one slow in-and-out of a running pill's dot.
const BreathSecs = 2.0

// wordB is the Calvin S name.
var WordB = []string{
	"╔═╗╔╦╗╦╔╦╗╦ ╦╦ ╦",
	"╚═╗║║║║ ║ ╠═╣╚╦╝",
	"╚═╝╩ ╩╩ ╩ ╩ ╩ ╩ ",
}

// markR is each dot's radius in the favicon's 16-unit box (apps/web/public/favicon.svg), top
// row first: the halftone grows toward the bottom left.
var markR = [5][5]float64{
	{0.60, 0.60, 0.60, 0.60, 0.60},
	{0.85, 0.81, 0.70, 0.60, 0.60},
	{1.10, 1.04, 0.89, 0.70, 0.60},
	{1.35, 1.25, 1.04, 0.81, 0.60},
	{1.60, 1.35, 1.10, 0.85, 0.60},
}

// MarkAt reports which dot of a p×p-pixel brand mark covers pixel x, y, each dot scaled by
// grow(col, row) in 0..1: a pixel is on when half its area is inside the dot.
func MarkAt(p, x, y int, grow func(col, row int) float64) (col, row int, ok bool) {
	if x < 0 || y < 0 || x >= p || y >= p {
		return 0, 0, false
	}
	k := 16 / float64(p)
	col, row = min(int((float64(x)+0.5)*k/3.2), 4), min(int((float64(y)+0.5)*k/3.2), 4)
	r := markR[row][col] * grow(col, row)
	if r <= 0 {
		return col, row, false
	}
	cx, cy := 1.6+3.2*float64(col), 1.6+3.2*float64(row)
	in := 0
	for i := range 4 {
		for j := range 4 {
			dx, dy := (float64(x)+(float64(i)+0.5)/4)*k-cx, (float64(y)+(float64(j)+0.5)/4)*k-cy
			if dx*dx+dy*dy <= r*r {
				in++
			}
		}
	}
	return col, row, in >= 8
}

// MarkSteel is the mark's steel gray (the favicon's dark-scheme fill): the field it sits on is
// the steel ramp, dark in light and dark themes alike.
var MarkSteel color.Color = lipgloss.Color("#B4B4BB")

// MarkHot is a dot drawn in the accent: the bottom-left 2×2.
func MarkHot(col, row int) bool { return col <= 1 && row >= 3 }

// MarkOrder is when a dot grows in, 0 for the bottom-left one to 1 for the top-right one.
func MarkOrder(col, row int) float64 { return float64(col+4-row) / 8 }

// MarkSize is the mark's side in pixels (two per text row) for a w-wide room of rows text
// rows: 45, 35 or 25, 0 when even the smallest does not fit.
func MarkSize(w, rows int) int {
	for _, p := range []int{45, 35, 25} {
		if p*3 <= w && (p+1)/2 <= rows {
			return p
		}
	}
	return 0
}

// headBar is the one-row header the chat and the dashboard share: ◆ smithy, the version and the
// project on the left, a state pill and the clock in the corner. When the width runs short the
// pill goes first, then the left side is cut.
func (t Theme) HeadBar(w, gutter int, project string, pill func(bar lipgloss.Style) string, clock string) string {
	bar := lipgloss.NewStyle().Background(t.Raised)
	if t.Plain {
		bar = lipgloss.NewStyle()
	}
	p := strings.Repeat(" ", gutter)
	diamond := "*"
	if t.G.Unicode {
		diamond = "◆"
	}
	block := bar.Foreground(t.Accent).Render(diamond+" ") + bar.Foreground(t.Strong).Bold(true).Render("smithy")
	if !t.Plain && t.Accent != nil {
		block = lipgloss.NewStyle().Background(t.Accent).Foreground(t.Surface).Bold(true).Render(" " + diamond + " smithy ")
	}
	name := block
	if Version != "" {
		name += bar.Foreground(t.Muted).Render(" " + Version)
	}
	left := bar.Render(p) + name
	if project != "" {
		left += bar.Foreground(t.Dim).Render(" "+t.G.Dot+" ") + bar.Foreground(t.Muted).Render(project)
	}
	right := bar.Foreground(t.Text).Render(clock) + bar.Render(p)
	if !t.Plain && t.Overlay != nil {
		right = lipgloss.NewStyle().Background(t.Overlay).Foreground(t.Strong).Render(" "+clock+" ") + bar.Render(p)
	}
	if s := pill(bar); s != "" {
		if full := s + bar.Render(" ") + right; w-ansi.StringWidth(left)-ansi.StringWidth(full) >= 1 {
			right = full
		}
	}
	lw, rw := ansi.StringWidth(left), ansi.StringWidth(right)
	if w-lw-rw >= 1 {
		return left + bar.Render(strings.Repeat(" ", w-lw-rw)) + right
	}
	if room := w - rw - 1; room >= 8 {
		left = ansi.Truncate(left, room, "")
		return left + bar.Render(strings.Repeat(" ", w-ansi.StringWidth(left)-rw)) + right
	}
	return ansi.Truncate(left, w, "")
}

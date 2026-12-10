package chat

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
	"github.com/charmbracelet/colorprofile"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// gfxOut runs what Update answered msg with and records the bytes written to the terminal: raw
// sequences as they are, a full clear as <CLEAR>, in order. Commands that wait (ticks) are skipped.
func gfxOut(m chatView, msg tea.Msg) (chatView, string) {
	n, cmd := m.Update(msg)
	var b strings.Builder
	var walk func(tea.Cmd)
	walk = func(c tea.Cmd) {
		if c == nil {
			return
		}
		ch := make(chan tea.Msg, 1)
		go func() { ch <- c() }()
		var out tea.Msg
		select {
		case out = <-ch:
		case <-time.After(100 * time.Millisecond):
			return
		}
		switch v := out.(type) {
		case tea.BatchMsg:
			for _, c := range v {
				walk(c)
			}
			return
		case tea.RawMsg:
			fmt.Fprint(&b, v.Msg)
			return
		}
		if rv := reflect.ValueOf(out); rv.IsValid() && rv.Kind() == reflect.Slice && rv.Type().Elem() == reflect.TypeOf(tea.Cmd(nil)) {
			for i := range rv.Len() {
				walk(rv.Index(i).Interface().(tea.Cmd))
			}
			return
		}
		if strings.Contains(fmt.Sprintf("%T", out), "clearScreen") {
			b.WriteString("<CLEAR>")
		}
	}
	walk(cmd)
	return n.(chatView), b.String()
}

func kittyChat(t *testing.T) (chatView, int) {
	m, _ := imageChat(t)
	m.imgGfx = gfxKitty
	return m, chipRow(t, m)
}

func TestKittyPreviewDrawsAndDeletesItsImage(t *testing.T) {
	t.Parallel()
	m, y := kittyChat(t)
	m, out := gfxOut(m, tea.MouseMotionMsg{X: 12, Y: y})
	if !strings.Contains(out, "\x1b_Ga=T") {
		t.Fatalf("hover draws the picture: %q", out)
	}
	_, _, cols, rows := m.popBox(m.hoverImg, y)
	if !strings.Contains(out, fmt.Sprintf("c=%d,r=%d", cols, rows)) {
		t.Fatalf("the picture is scaled to the %dx%d box: %q", cols, rows, out[:80])
	}
	_, out = gfxOut(m, tea.MouseMotionMsg{X: 12, Y: 0})
	if !strings.Contains(out, kittyDelete(kittyImageID)) || strings.Contains(out, "a=T") {
		t.Fatalf("leaving the chip deletes the picture: %q", out)
	}
}

func TestKittyPreviewRedrawsOnResizeAndScroll(t *testing.T) {
	t.Parallel()
	m, _ := kittyChat(t)
	m, out := gfxOut(m, tea.KeyPressMsg{Code: tea.KeyUp})
	if m.focus != 0 || !strings.Contains(out, "a=T") {
		t.Fatalf("selecting the image message draws it (focus %d): %q", m.focus, out)
	}
	_, out = gfxOut(m, tea.WindowSizeMsg{Width: 90, Height: 26})
	if d, a := strings.Index(out, kittyDelete(kittyImageID)), strings.Index(out, "a=T"); d < 0 || a < d {
		t.Fatalf("resize: the old picture is deleted, then drawn again: %q", out)
	}
	m.push(chatMsg{who: "agent", text: "more"})
	m.push(chatMsg{who: "you", text: m.msgs[0].text})
	before := m.gfxKey()
	m, out = gfxOut(m, tea.KeyPressMsg{Code: tea.KeyDown})
	if m.gfxKey() == before {
		t.Fatalf("selecting the next image moves the picture: %q", before)
	}
	if d, a := strings.Index(out, kittyDelete(kittyImageID)), strings.Index(out, "a=T"); d < 0 || a < d {
		t.Fatalf("moved: delete then draw: %q", out)
	}
	_, out = gfxOut(m, tea.KeyPressMsg{Code: 'l', Mod: tea.ModCtrl})
	if !strings.Contains(out, kittyDelete(kittyImageID)) || strings.Contains(out, "a=T") {
		t.Fatalf("an overlay over the preview deletes it: %q", out)
	}
	m.focus = -1
	m, out = gfxOut(m, tea.KeyPressMsg{Code: tea.KeyDown})
	if strings.Contains(out, "a=T") {
		t.Fatalf("no picture once nothing is selected: %q", out)
	}
}

func TestKittyNonPNGStillDeletesTheOldPicture(t *testing.T) {
	t.Parallel()
	m, y := kittyChat(t)
	m, _ = gfxOut(m, tea.MouseMotionMsg{X: 12, Y: y})
	before := m.gfxKey()
	m.hoverImg = "/nonexistent/x.jpg"
	cmd := m.gfxCmd(before)
	if cmd == nil {
		t.Fatal("a picture that cannot be drawn still clears the old one")
	}
	if s := fmt.Sprint(cmd().(tea.RawMsg).Msg); !strings.Contains(s, kittyDelete(kittyImageID)) {
		t.Fatalf("delete kept: %q", s)
	}
}

func TestITermPreviewClearsTheScreenBeforeDrawing(t *testing.T) {
	t.Parallel()
	m, _ := imageChat(t)
	m.imgGfx = gfxITerm
	y := chipRow(t, m)
	m, out := gfxOut(m, tea.MouseMotionMsg{X: 12, Y: y})
	if !strings.Contains(out, "\x1b]1337;File=") {
		t.Fatalf("hover draws: %q", out)
	}
	_, out = gfxOut(m, tea.WindowSizeMsg{Width: 90, Height: 26})
	c, d := strings.Index(out, "<CLEAR>"), strings.Index(out, "\x1b]1337;File=")
	if c < 0 || d < c {
		t.Fatalf("a moved picture clears the old cells first: %q", out[:min(len(out), 80)])
	}
	_, out = gfxOut(m, tea.MouseMotionMsg{X: 12, Y: 0})
	if out != "<CLEAR>" {
		t.Fatalf("closing clears the screen: %q", out)
	}
}

func TestPopoverFitsTheWholePictureOnScreen(t *testing.T) {
	t.Parallel()
	m, p := imageChat(t)
	for _, h := range []int{16, 24, 30, 50} {
		m.height = h
		for y := headRows; y < h-1; y++ {
			_, top, cols, rows := m.popBox(p, y)
			if top < headRows || top+rows+2 > h {
				t.Fatalf("height %d row %d: box rows %d..%d off screen", h, y, top, top+rows+2)
			}
			if top <= y && top+rows+2 > y {
				t.Fatalf("height %d row %d: the box covers its chip (%d..%d)", h, y, top, top+rows+2)
			}
			if cols != 2*rows && cols != 48 && cols != m.width/2 {
				t.Fatalf("height %d row %d: %dx%d cells lose a square image's shape", h, y, cols, rows)
			}
		}
	}
}

func TestFitBoxKeepsTheShapeForTheCellSize(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name                 string
		w, h, cw, ch, mc, mr int
		cols, rows           int
	}{
		{"square, 2:1 cells", 100, 100, 10, 20, 48, 24, 48, 24},
		{"square, short room", 100, 100, 10, 20, 48, 10, 20, 10},
		{"wide screenshot, 2:1", 1218, 496, 10, 20, 48, 24, 48, 10},
		{"wide screenshot, 2.2:1", 1218, 496, 10, 22, 48, 24, 48, 9},
		{"wide screenshot, wezterm 16x34", 1218, 496, 16, 34, 48, 24, 48, 9},
		{"tall picture", 100, 400, 10, 20, 48, 10, 5, 10},
		{"narrow terminal", 1600, 900, 10, 20, 22, 24, 22, 6},
		{"panorama never zero rows", 4000, 100, 10, 20, 20, 24, 20, 1},
		{"unknown cell size: 2:1", 100, 100, 0, 0, 48, 24, 48, 24},
		{"unknown image size: the room", 0, 0, 10, 20, 30, 12, 30, 12},
	}
	for _, c := range cases {
		cols, rows := fitBox(c.w, c.h, c.cw, c.ch, c.mc, c.mr)
		if cols != c.cols || rows != c.rows {
			t.Errorf("%s: %dx%d cells, want %dx%d", c.name, cols, rows, c.cols, c.rows)
		}
	}
}

func TestCellSizeReportResizesTheBox(t *testing.T) {
	t.Parallel()
	m, _ := imageChat(t)
	m.imgGfx = gfxITerm
	m.msgs[0].text = "see\n\nAttached images:\n" + writePNG(t, 1218, 496)
	m.msgs[0].lines = nil
	y := chipRow(t, m)
	m, _ = gfxOut(m, tea.MouseMotionMsg{X: 12, Y: y})
	_, _, _, r1 := m.popBox(m.hoverImg, y)
	m, out := gfxOut(m, uv.CellSizeEvent{Width: 10, Height: 30})
	_, _, cols, r2 := m.popBox(m.hoverImg, y)
	if r2 >= r1 || cols != 48 {
		t.Fatalf("taller cells, fewer rows: %d then %dx%d", r1, cols, r2)
	}
	if !strings.Contains(out, fmt.Sprintf("width=%d;height=%d;preserveAspectRatio=1", cols, r2)) {
		t.Fatalf("the new box is drawn again: %q", out[:min(len(out), 120)])
	}
}

func TestInitAsksForTheCellSizeOnlyWithGraphics(t *testing.T) {
	t.Parallel()
	m, _ := imageChat(t)
	if m.cellSizeQuery() != nil {
		t.Fatal("half blocks need no cell size")
	}
	m.imgGfx = gfxITerm
	if c := m.cellSizeQuery(); c == nil || fmt.Sprint(c().(tea.RawMsg).Msg) != "\x1b[16t" {
		t.Fatal("a graphics terminal is asked for its cell size")
	}
}

func TestPopoverFrameHugsThePicture(t *testing.T) {
	t.Parallel()
	for _, g := range []gfx{gfxITerm, gfxKitty, gfxBlocks} {
		m, _ := imageChat(t)
		m.imgGfx = g
		m.msgs[0].text = "pong pong pong pong pong pong pong pong pong pong pong pong pong pong\n\nAttached images:\n" + writePNG(t, 1218, 496)
		m.msgs[0].lines = nil
		y := chipRow(t, m)
		m, _ = gfxOut(m, tea.MouseMotionMsg{X: 12, Y: y})
		x, top, cols, rows := m.popBox(m.hoverImg, y)
		_, tx, _ := m.grid(m.width)
		if x != tx-1 {
			t.Fatalf("gfx %d: the box starts at %d, covering the text column from %d", g, x, tx-1)
		}
		if cols != 48 || rows != 10 {
			t.Fatalf("gfx %d: a 1218x496 picture in 2:1 cells is 48x10, got %dx%d", g, cols, rows)
		}
		all := strings.Split(screen(m), "\n")
		if l := ansi.Cut(all[top], x, x+cols+2); !strings.HasPrefix(l, " image ") {
			t.Fatalf("gfx %d: the title opens the frame: %q", g, l)
		}
		for r := top + 1; g != gfxBlocks && r < top+rows+2; r++ {
			if l := ansi.Cut(all[r], 0, x+cols+2); strings.Contains(l, "po") {
				t.Fatalf("gfx %d row %d: no chat text shows inside or beside the box: %q", g, r-top, l)
			}
		}
	}
}

func TestPopoverRowsAreOneWidthOnOneBackground(t *testing.T) {
	t.Parallel()
	m, _ := imageChat(t)
	m.th = kit.NewTheme(true, colorprofile.TrueColor, false)
	m.imgGfx = gfxITerm
	y := chipRow(t, m)
	m, _ = gfxOut(m, tea.MouseMotionMsg{X: 12, Y: y})
	x, top, cols, rows := m.popBox(m.hoverImg, y)
	raw := strings.Split(m.View().Content, "\n")
	bg := strings.TrimSuffix(strings.TrimPrefix(bgSGR(m.th.Focus), "\x1b["), "m")
	for r := top; r < top+rows+2; r++ {
		cell := ansi.Cut(raw[r], x, x+cols+2)
		if w := ansi.StringWidth(cell); w != cols+2 {
			t.Fatalf("row %d is %d wide, want %d", r-top, w, cols+2)
		}
		if strings.Contains(ansi.Strip(cell), " ") && !strings.Contains(cell, bg) {
			t.Fatalf("row %d: cells without the frame background: %q", r-top, cell)
		}
	}
}

func TestGraphicsDrawClearsTheBoxThenDrawsIntoIt(t *testing.T) {
	t.Parallel()
	for _, g := range []gfx{gfxITerm, gfxKitty} {
		m, _ := imageChat(t)
		m.th = kit.NewTheme(true, colorprofile.TrueColor, false)
		m.imgGfx = g
		y := chipRow(t, m)
		m, out := gfxOut(m, tea.MouseMotionMsg{X: 12, Y: y})
		x, top, cols, rows := m.popBox(m.hoverImg, y)
		bg := bgSGR(m.th.Focus)
		img := strings.Index(out, "\x1b]1337;File=")
		want := fmt.Sprintf("width=%d;height=%d;preserveAspectRatio=1:", cols, rows)
		if g == gfxKitty {
			img = strings.Index(out, "\x1b_Ga=T")
			want = fmt.Sprintf("c=%d,r=%d,", cols, rows)
		}
		if img < 0 || !strings.Contains(out[img:], want) {
			t.Fatalf("gfx %d: drawn with %q: %q", g, want, out[:min(len(out), 160)])
		}
		for r := top; r < top+rows+2; r++ {
			clr := fmt.Sprintf("\x1b[%d;%dH%s%s", r+1, x+1, bg, strings.Repeat(" ", cols+2))
			if i := strings.Index(out, clr); i < 0 || i > img {
				t.Fatalf("gfx %d: row %d of the box is cleared before the picture", g, r-top)
			}
		}
		if !strings.HasSuffix(out[:img], fmt.Sprintf("\x1b[m\x1b[%d;%dH", top+2, x+2)) {
			t.Fatalf("gfx %d: the picture starts inside the border: %q", g, out[max(img-30, 0):img])
		}
	}
}

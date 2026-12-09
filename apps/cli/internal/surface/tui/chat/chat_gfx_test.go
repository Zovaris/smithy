package chat

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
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

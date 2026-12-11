package chat

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/charmbracelet/x/ansi"
)

func TestDetectGraphics(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		env  map[string]string
		want gfx
	}{
		"kitty":         {map[string]string{"TERM": "xterm-kitty"}, gfxKitty},
		"kitty window":  {map[string]string{"KITTY_WINDOW_ID": "1"}, gfxKitty},
		"ghostty":       {map[string]string{"TERM_PROGRAM": "ghostty"}, gfxKitty},
		"wezterm":       {map[string]string{"TERM_PROGRAM": "WezTerm"}, gfxITerm},
		"wezterm kitty": {map[string]string{"TERM_PROGRAM": "WezTerm", "SMITHY_IMAGES": "kitty"}, gfxKitty},
		"wezterm iterm": {map[string]string{"TERM_PROGRAM": "WezTerm", "SMITHY_IMAGES": "iterm"}, gfxITerm},
		"forced kitty":  {map[string]string{"TERM_PROGRAM": "iTerm.app", "SMITHY_IMAGES": "kitty"}, gfxKitty},
		"iterm2":        {map[string]string{"TERM_PROGRAM": "iTerm.app"}, gfxITerm},
		"iterm2 lc":     {map[string]string{"LC_TERMINAL": "iTerm2"}, gfxITerm},
		"tmux hides":    {map[string]string{"TERM_PROGRAM": "iTerm.app", "TMUX": "/tmp/x"}, gfxBlocks},
		"screen hides":  {map[string]string{"TERM": "xterm-kitty", "STY": "1.x"}, gfxBlocks},
		"apple term":    {map[string]string{"TERM_PROGRAM": "Apple_Terminal"}, gfxBlocks},
		"forced off":    {map[string]string{"TERM": "xterm-kitty", "SMITHY_IMAGES": "blocks"}, gfxBlocks},
		"nothing":       {map[string]string{}, gfxBlocks},
	} {
		if got := detectGfx(func(k string) string { return c.env[k] }); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

func TestImageRefs(t *testing.T) {
	t.Parallel()
	for _, s := range []string{"look\n\nAttached images:\n/a/paste-1.png", "look  Attached images: /a/paste-1.png"} {
		text, imgs := splitAttached(s)
		if text != "look" || len(imgs) != 1 || imgs[0] != "/a/paste-1.png" {
			t.Fatalf("attached %q: %q %v", s, text, imgs)
		}
	}
	got := imageRefs("wrote /tmp/out/chart.png and `/r/x.JPG`; not a.png, https://x.dev/y.png or /etc/../z.png", "")
	if strings.Join(got, ",") != "/tmp/out/chart.png,/r/x.JPG" {
		t.Fatalf("refs: %v", got)
	}
}

func writePNG(t *testing.T, w, h int) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.RGBA{uint8(x * 255 / w), uint8(y * 255 / h), 80, 255})
		}
	}
	var b bytes.Buffer
	png.Encode(&b, img)
	p := filepath.Join(t.TempDir(), "shot.png")
	os.WriteFile(p, b.Bytes(), 0o600)
	return p
}

func TestImageChipNamesSize(t *testing.T) {
	t.Parallel()
	p := writePNG(t, 64, 32)
	m := newChatTest(0)
	m.push(chatMsg{who: "you", text: "see this\n\nAttached images:\n" + p})
	s := ansi.Strip(screen(m))
	if !strings.Contains(s, "image shot.png 64x32") || strings.Contains(s, "Attached images:") {
		t.Fatalf("a chip, not the raw block:\n%s", s)
	}
	m = newChatTest(0)
	m.push(chatMsg{who: "agent", text: "missing /nowhere/gone.png"})
	if s := ansi.Strip(screen(m)); !strings.Contains(s, "image gone.png") {
		t.Fatalf("a missing image still gets a chip:\n%s", s)
	}
}

func TestHalfBlocksDrawTwoPixelsPerCell(t *testing.T) {
	t.Parallel()
	p := writePNG(t, 40, 40)
	rows, err := halfBlocks(p, 10, 5)
	if err != nil || len(rows) != 5 {
		t.Fatalf("%d rows %v", len(rows), err)
	}
	for _, r := range rows {
		if ansi.Strip(r) != strings.Repeat("▀", 10) || !strings.Contains(r, "38;2;") || !strings.Contains(r, "48;2;") {
			t.Fatalf("row %q", r)
		}
	}
	if _, err := halfBlocks(filepath.Join(t.TempDir(), "none.png"), 10, 5); err == nil {
		t.Fatal("a missing file is an error")
	}
}

func TestGraphicsSequences(t *testing.T) {
	t.Parallel()
	data := bytes.Repeat([]byte{1}, 5000)
	k := kittySeq(data, 7, 20, 10)
	if !strings.HasPrefix(k, "\x1b_G") || !strings.Contains(k, "a=T") || !strings.Contains(k, "c=20,r=10") || strings.Count(k, "\x1b\\") < 2 || !strings.Contains(k, "m=1") {
		t.Fatalf("kitty: %q", k[:60])
	}
	i := itermSeq(data, 20, 10)
	if !strings.HasPrefix(i, "\x1b]1337;File=inline=1;") || !strings.HasSuffix(i, "\a") {
		t.Fatalf("iterm: %q", i[:40])
	}
}

func imageChat(t *testing.T) (chatView, string) {
	p := writePNG(t, 32, 32)
	m := newChatTest(0)
	m.width, m.height = 100, 30
	m.push(chatMsg{who: "you", text: "see\n\nAttached images:\n" + p})
	return m, p
}

func chipRow(t *testing.T, m chatView) int {
	t.Helper()
	for y, l := range strings.Split(ansi.Strip(screen(m)), "\n") {
		if strings.Contains(l, "image shot.png") {
			return y
		}
	}
	t.Fatalf("no chip:\n%s", ansi.Strip(screen(m)))
	return -1
}

func TestHoverOnChipShowsPreview(t *testing.T) {
	t.Parallel()
	m, _ := imageChat(t)
	if m.View().MouseMode != tea.MouseModeAllMotion {
		t.Fatal("an image on screen turns on hover reports")
	}
	y := chipRow(t, m)
	if strings.Contains(screen(m), "▀") {
		t.Fatal("no preview before hover")
	}
	m = chatStep(m, tea.MouseMotionMsg{X: 12, Y: y})
	if !strings.Contains(screen(m), "▀") {
		t.Fatalf("hover shows the preview:\n%s", ansi.Strip(screen(m)))
	}
	m = chatStep(m, tea.MouseMotionMsg{X: 12, Y: 0})
	if strings.Contains(screen(m), "▀") {
		t.Fatal("leaving the chip hides it")
	}
}

func TestFocusOnImageMessageShowsPreview(t *testing.T) {
	t.Parallel()
	m, _ := imageChat(t)
	m.setFocus(0)
	if !strings.Contains(screen(m), "▀") {
		t.Fatalf("the selected message previews its image:\n%s", ansi.Strip(screen(m)))
	}
}

func TestInlineImagesSetting(t *testing.T) {
	t.Parallel()
	m, _ := imageChat(t)
	m.imgInline = true
	m.ver++
	if !strings.Contains(screen(m), "▀") {
		t.Fatalf("inline draws the image in the transcript:\n%s", ansi.Strip(screen(m)))
	}
}

func TestNarrowHasNoPreview(t *testing.T) {
	t.Parallel()
	m, _ := imageChat(t)
	m.width = 36
	m.ver++
	m.setFocus(0)
	if strings.Contains(screen(m), "▀") {
		t.Fatal("too narrow for a preview: the chip alone")
	}
}

func TestImagesSettingSwitchesInline(t *testing.T) {
	t.Parallel()
	m, _ := imageChat(t)
	n, _ := m.applySetting(api.SettingRow{Key: "ui.images", Default: "hover"}, "inline")
	if m = n.(chatView); !m.imgInline || !strings.Contains(screen(m), "▀") {
		t.Fatalf("ui.images inline draws pictures at once:\n%s", ansi.Strip(screen(m)))
	}
}

func TestArrowsSelectImageMessages(t *testing.T) {
	t.Parallel()
	m, _ := imageChat(t)
	m.push(chatMsg{who: "agent", text: "plain reply"})
	m = chatStep(m, tea.KeyPressMsg{Code: tea.KeyUp})
	if m.focus != 0 || !strings.Contains(screen(m), "▀") {
		t.Fatalf("up from an empty composer selects the image message (focus %d)", m.focus)
	}
	m = chatStep(m, tea.KeyPressMsg{Code: tea.KeyDown})
	if m.focus != -1 || strings.Contains(screen(m), "▀") {
		t.Fatalf("down past the last image goes back to the composer (focus %d)", m.focus)
	}
}

func TestUpSelectsAnAgentImage(t *testing.T) {
	t.Parallel()
	p := writePNG(t, 32, 32)
	m := newChatTest(0)
	m.width, m.height = 100, 30
	m.push(chatMsg{who: "you", text: "draw"})
	m.push(chatMsg{who: "agent", text: "Wrote " + p + "."})
	m = chatStep(m, tea.KeyPressMsg{Code: tea.KeyUp})
	if m.focus != 1 || !strings.Contains(screen(m), "▀") {
		t.Fatalf("focus %d:\n%s", m.focus, ansi.Strip(screen(m)))
	}
}

func TestRelativeAndToolImages(t *testing.T) {
	t.Parallel()
	p := writePNG(t, 8, 8)
	m := newChatTest(0)
	m.dir = filepath.Dir(p)
	if got := m.msgImages(&chatMsg{who: "you", text: "x  Attached images: shot.png"}); len(got) != 1 || got[0] != p {
		t.Fatalf("an attached path shown relative to the chat folder: %v", got)
	}
	tool := &chatMsg{who: "daemon", tool: &chatTool{Name: "Bash", Arg: "python3 gen.py", Lines: []string{"wrote ./shot.png", "and /nowhere/x.png"}}}
	if got := m.msgImages(tool); len(got) != 1 || got[0] != p {
		t.Fatalf("a tool shows the images that exist: %v", got)
	}
}

func TestOpenImageRefusesFoldersAndHugeFiles(t *testing.T) {
	t.Parallel()
	if _, err := openImage(t.TempDir()); err == nil {
		t.Fatal("a folder is not an image")
	}
	big := filepath.Join(t.TempDir(), "big.png")
	f, _ := os.Create(big)
	f.Truncate(clipMaxBytes + 1)
	f.Close()
	if _, err := openImage(big); err == nil {
		t.Fatal("a file over 32 MiB is not read")
	}
}

package chat

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	_ "image/gif" // decoders for image.DecodeConfig and image.Decode
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// gfx is how the terminal can draw a picture: kitty's graphics protocol, iTerm2's inline images,
// or truecolor half blocks anywhere else.
type gfx int

const (
	gfxBlocks gfx = iota
	gfxKitty
	gfxITerm
)

// detectGfx reads the environment once: only terminals known to draw images get escape
// sequences, never a multiplexer in between (it would pass them on as garbage). WezTerm gets
// iTerm2's protocol: its kitty graphics are off unless enable_kitty_graphics is set, and iTerm2's
// always draw. SMITHY_IMAGES=blocks, kitty or iterm forces one.
func detectGfx(env func(string) string) gfx {
	switch env("SMITHY_IMAGES") {
	case "blocks":
		return gfxBlocks
	case "kitty":
		return gfxKitty
	case "iterm":
		return gfxITerm
	}
	if env("TMUX") != "" || env("STY") != "" {
		return gfxBlocks
	}
	term, prog := env("TERM"), env("TERM_PROGRAM")
	switch {
	case term == "xterm-kitty" || env("KITTY_WINDOW_ID") != "" || strings.EqualFold(prog, "ghostty") || term == "xterm-ghostty":
		return gfxKitty
	case prog == "iTerm.app" || prog == "WezTerm" || env("LC_TERMINAL") == "iTerm2":
		return gfxITerm
	}
	return gfxBlocks
}

const attachedMark = "\n\nAttached images:"

// splitAttached takes the "Attached images:" block a sent message carries off its text, also once
// the transcript has folded its lines into spaces.
func splitAttached(s string) (string, []string) {
	i := strings.LastIndex(s, strings.TrimSpace(attachedMark))
	if i < 0 || i > 0 && !strings.ContainsAny(s[i-1:i], " \n") {
		return s, nil
	}
	var imgs []string
	for _, f := range strings.Fields(s[i+len(strings.TrimSpace(attachedMark)):]) {
		if !imageExt.MatchString(f) {
			return s, nil
		}
		imgs = append(imgs, f)
	}
	return strings.TrimRight(s[:i], " \n"), imgs
}

var imageRef = regexp.MustCompile("(?i)(?:^|[\\s(`'\"\\[<])((?:/|[\\w.-]+/)[^\\s()`'\"<>\\]]*?\\.(?:png|jpe?g|gif|webp))(?:$|[\\s)`'\".,;:\\]>])")

var imageExt = regexp.MustCompile(`(?i)\.(?:png|jpe?g|gif|webp)$`)

// imageRefs is every image path text names, once each: absolute, or relative to dir (the chat
// shows paths under its folder relative to it) when dir is set.
func imageRefs(s string, dir string) []string {
	var out []string
	for _, m := range imageRef.FindAllStringSubmatch(s, -1) {
		p := m[1]
		if !filepath.IsAbs(p) {
			if dir == "" || slices.Contains(strings.Split(p, "/"), "..") {
				continue
			}
			p = filepath.Join(dir, p)
		}
		if filepath.Clean(p) != p || slices.Contains(out, p) {
			continue
		}
		out = append(out, p)
	}
	return out
}

// msgImages are the images a message shows: the ones you attached, the ones the agent named, and
// the files a tool wrote or printed that are there.
func (m chatView) msgImages(c *chatMsg) []string {
	switch {
	case c.who == "you":
		_, imgs := splitAttached(c.text)
		for i, p := range imgs {
			if !filepath.IsAbs(p) && m.dir != "" {
				imgs[i] = filepath.Join(m.dir, p)
			}
		}
		return imgs
	case c.tool != nil:
		var out []string
		for _, p := range imageRefs(c.tool.Arg+"\n"+strings.Join(c.tool.Lines, "\n"), m.dir) {
			if m.imgs.size(p).ok {
				out = append(out, p)
			}
		}
		return out
	case c.who == "agent":
		return imageRefs(c.text, m.dir)
	}
	return nil
}

type imgMeta struct {
	w, h int
	ok   bool
}

// imgCache keeps what was read from disk: sizes for chips and rendered previews.
type imgCache struct {
	mu   sync.Mutex
	meta map[string]imgMeta
	rows map[string][]string
}

func (c *imgCache) size(p string) imgMeta {
	c.mu.Lock()
	defer c.mu.Unlock()
	if m, ok := c.meta[p]; ok {
		return m
	}
	var m imgMeta
	if f, err := openImage(p); err == nil {
		if cfg, _, err := image.DecodeConfig(f); err == nil {
			m = imgMeta{cfg.Width, cfg.Height, true}
		}
		f.Close()
	}
	if c.meta == nil {
		c.meta = map[string]imgMeta{}
	}
	c.meta[p] = m
	return m
}

func (c *imgCache) blocks(p string, cols, rows int) []string {
	k := fmt.Sprintf("%s\n%dx%d", p, cols, rows)
	c.mu.Lock()
	r, ok := c.rows[k]
	c.mu.Unlock()
	if ok {
		return r
	}
	r, _ = halfBlocks(p, cols, rows)
	c.mu.Lock()
	if c.rows == nil {
		c.rows = map[string][]string{}
	}
	c.rows[k] = r
	c.mu.Unlock()
	return r
}

// openImage opens p only when it is a regular file of at most 32 MiB: a path an agent named may be
// a pipe, a device or huge.
func openImage(p string) (*os.File, error) {
	fi, err := os.Stat(p)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() || fi.Size() > clipMaxBytes {
		return nil, fmt.Errorf("%s: not an image file", p)
	}
	return os.Open(p)
}

// chipText is the compact chip: "image name.png 1024x768".
func (m chatView) chipText(p string) string {
	s := "image " + filepath.Base(p)
	if z := m.imgs.size(p); z.ok {
		s += fmt.Sprintf(" %dx%d", z.w, z.h)
	}
	return s
}

// halfBlocks draws the image cols wide and rows high, two pixels per cell: the upper one as the
// foreground of ▀, the lower as its background, in 24-bit color (the renderer downsamples).
func halfBlocks(p string, cols, rows int) ([]string, error) {
	f, err := openImage(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	at := func(x, y int) (uint32, uint32, uint32) {
		r, g, bl, _ := img.At(b.Min.X+x*b.Dx()/cols, b.Min.Y+y*b.Dy()/(rows*2)).RGBA()
		return r >> 8, g >> 8, bl >> 8
	}
	out := make([]string, rows)
	var sb strings.Builder
	for y := range rows {
		sb.Reset()
		for x := range cols {
			r1, g1, b1 := at(x, 2*y)
			r2, g2, b2 := at(x, 2*y+1)
			fmt.Fprintf(&sb, "\x1b[38;2;%d;%d;%d;48;2;%d;%d;%dm▀", r1, g1, b1, r2, g2, b2)
		}
		sb.WriteString("\x1b[m")
		out[y] = sb.String()
	}
	return out, nil
}

// fitBox sizes a picture w×h pixels to the most cells it fills within cols×rows, its shape kept for
// cells cw×ch pixels (0: unknown, taken as twice as tall as wide).
func fitBox(w, h, cw, ch, cols, rows int) (int, int) {
	if w <= 0 || h <= 0 {
		return cols, rows
	}
	if cw <= 0 || ch <= 0 {
		cw, ch = 1, 2
	}
	r := max((2*cols*h*cw+w*ch)/(2*w*ch), 1)
	if r <= rows {
		return cols, r
	}
	return min(max((2*rows*w*ch+h*cw)/(2*h*cw), 1), cols), rows
}

// cellSizeQuery asks a terminal that draws pictures for its cell size in pixels (CSI 16 t); the
// answer comes back as a uv.CellSizeEvent.
func (m chatView) cellSizeQuery() tea.Cmd {
	if m.imgGfx == gfxBlocks {
		return nil
	}
	return tea.Raw(ansi.WindowOp(16))
}

// bgSGR sets the background to c, or to the terminal's own when the theme has no color.
func bgSGR(c color.Color) string {
	if c == nil {
		return "\x1b[49m"
	}
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("\x1b[48;2;%d;%d;%dm", r>>8, g>>8, b>>8)
}

// kittySeq draws png data with kitty's graphics protocol over cols×rows cells as image id, sent in
// 4096-byte chunks; the cursor stays put.
func kittySeq(data []byte, id, cols, rows int) string {
	enc := base64.StdEncoding.EncodeToString(data)
	var b strings.Builder
	for i := 0; i < len(enc); i += 4096 {
		chunk := enc[i:min(i+4096, len(enc))]
		more := 0
		if i+4096 < len(enc) {
			more = 1
		}
		if i == 0 {
			fmt.Fprintf(&b, "\x1b_Ga=T,f=100,t=d,i=%d,q=2,C=1,c=%d,r=%d,m=%d;%s\x1b\\", id, cols, rows, more, chunk)
		} else {
			fmt.Fprintf(&b, "\x1b_Gm=%d;%s\x1b\\", more, chunk)
		}
	}
	return b.String()
}

func kittyDelete(id int) string { return fmt.Sprintf("\x1b_Ga=d,d=I,i=%d,q=2\x1b\\", id) }

// itermSeq draws an image with iTerm2's inline image protocol (WezTerm reads it too).
func itermSeq(data []byte, cols, rows int) string {
	return fmt.Sprintf("\x1b]1337;File=inline=1;size=%d;width=%d;height=%d;preserveAspectRatio=1:%s\a", len(data), cols, rows, base64.StdEncoding.EncodeToString(data))
}

const kittyImageID = 7477

// previewMin is the narrowest terminal that gets a preview; below it the chip stands alone.
const previewMin = 48

// preview is the image to show in the popover and the screen row it hangs from: the chip under
// the mouse, else the first image of the selected message.
func (m chatView) preview() (string, int) {
	if m.overlay != overlayNone || m.imgInline || m.width < previewMin {
		return "", 0
	}
	if m.hoverImg != "" {
		return m.hoverImg, m.hoverY
	}
	if m.focus < 0 || m.focus >= len(m.msgs) {
		return "", 0
	}
	imgs := m.msgImages(m.msgs[m.focus])
	if len(imgs) == 0 {
		return "", 0
	}
	_, idx := m.visible()
	y := -1
	for j, i := range idx {
		if i == m.focus {
			y = headRows + m.lead(len(idx)) + j
		}
	}
	if y < 0 {
		return "", 0
	}
	return imgs[0], y
}

// popBox is the preview popover's place and size for p hanging from row y: above the row when the
// picture fits there, else on the side with more room, shrunk (aspect kept) so the whole picture
// and its title and border rows stay on screen.
func (m chatView) popBox(p string, y int) (x, top, cols, rows int) {
	cols = min(48, m.width/2)
	want := max(cols/2, 1)
	above, below := y-headRows-2, m.height-y-3
	up := above >= want || above >= below
	rows = max(min(want, max(above, below)), 1)
	if z := m.imgs.size(p); z.ok {
		cols, rows = fitBox(z.w, z.h, m.cellW, m.cellH, cols, rows)
	}
	_, tx, _ := m.grid(m.width)
	x = min(max(tx-1, 0), max(m.width-cols-2, 0))
	top = y + 1
	if up {
		top = y - rows - 2
	}
	return x, top, cols, rows
}

// withPreview lays the popover over the screen: a frame one cell wide around the picture (half
// blocks, or blank cells a graphics protocol draws on) with the title in its top row, on one
// background, covering the chat text from its column on.
func (m chatView) withPreview(out []string, w int) []string {
	p, y := m.preview()
	if p == "" {
		return out
	}
	t := m.th
	x, top, cols, rows := m.popBox(p, y)
	frame := on(t.Focus)
	title := " " + ansi.Truncate(m.chipText(p), cols, "…")
	box := []string{frame.Foreground(t.Strong).Render(title + strings.Repeat(" ", max(cols+2-ansi.StringWidth(title), 0)))}
	var pic []string
	if m.imgGfx == gfxBlocks {
		pic = m.imgs.blocks(p, cols, rows)
	}
	for r := range rows {
		line := frame.Render(strings.Repeat(" ", cols))
		if r < len(pic) {
			line = pic[r]
		} else if r == rows/2 && len(pic) == 0 && m.imgGfx == gfxBlocks {
			line = frame.Foreground(t.Dim).Render(ansi.Truncate(" no preview for this file", cols, "") + strings.Repeat(" ", max(cols-25, 0)))
		}
		box = append(box, frame.Render(" ")+line+frame.Render(" "))
	}
	box = append(box, frame.Render(strings.Repeat(" ", cols+2)))
	for i, b := range box {
		if r := top + i; r >= 0 && r < len(out) {
			out[r] = splice(out[r], b, x, w)
		}
	}
	return out
}

// gfxKey names the picture a graphics protocol has on screen: the image and its box, so a scroll,
// resize or moved selection draws it again; "" when none shows.
func (m chatView) gfxKey() string {
	if m.imgGfx == gfxBlocks {
		return ""
	}
	p, y := m.preview()
	if p == "" {
		return ""
	}
	x, top, cols, rows := m.popBox(p, y)
	return fmt.Sprintf("%s@%d,%d,%dx%d/%dx%d/%dx%d", p, x, top, cols, rows, m.width, m.height, m.cellW, m.cellH)
}

// gfxCmd brings the terminal from the picture before (a gfxKey) to the one the view shows now.
// kitty deletes its image by id before drawing the next; iTerm2 images cannot be deleted, so the
// whole screen is cleared and repainted first. Nothing stale stays on screen.
func (m chatView) gfxCmd(before string) tea.Cmd {
	if m.imgGfx == gfxBlocks {
		return nil
	}
	now := m.gfxKey()
	if now == before {
		return nil
	}
	var b strings.Builder
	if before != "" && m.imgGfx == gfxKitty {
		b.WriteString(kittyDelete(kittyImageID))
	}
	if now != "" {
		b.WriteString(m.gfxDraw())
	}
	var cmds []tea.Cmd
	if before != "" && m.imgGfx == gfxITerm {
		cmds = append(cmds, tea.ClearScreen)
	}
	if b.Len() > 0 {
		cmds = append(cmds, tea.Raw(b.String()))
	}
	switch len(cmds) {
	case 0:
		return nil
	case 1:
		return cmds[0]
	}
	return tea.Sequence(cmds...)
}

// gfxDraw is the escape sequence that draws the preview into its popover box, or "" when the file
// cannot be drawn: every cell of the box is painted with the frame background first, so no chat
// text shows through, then the picture is drawn exactly cols×rows cells inside the border.
func (m chatView) gfxDraw() string {
	p, y := m.preview()
	f, err := openImage(p)
	if err != nil {
		return ""
	}
	data, err := io.ReadAll(f)
	f.Close()
	if err != nil || !m.imgs.size(p).ok {
		return ""
	}
	if m.imgGfx == gfxKitty && !bytes.HasPrefix(data, []byte("\x89PNG")) {
		return ""
	}
	x, top, cols, rows := m.popBox(p, y)
	seq := itermSeq(data, cols, rows)
	if m.imgGfx == gfxKitty {
		seq = kittySeq(data, kittyImageID, cols, rows)
	}
	var b strings.Builder
	b.WriteString("\x1b7")
	for row := top; row < top+rows+2; row++ {
		fmt.Fprintf(&b, "\x1b[%d;%dH%s%s", row+1, x+1, bgSGR(m.th.Focus), strings.Repeat(" ", cols+2))
	}
	fmt.Fprintf(&b, "\x1b[m\x1b[%d;%dH%s\x1b8", top+2, x+2, seq)
	return b.String()
}

// chipRows adds message i's image chips (and with ui.images inline, the pictures) before its
// trailing blank row.
func (m chatView) chipRows(i int, rows []string, w int) []string {
	if len(rows) == 0 {
		return rows
	}
	c := m.msgs[i]
	imgs := m.msgImages(c)
	if len(imgs) == 0 {
		return rows
	}
	t := m.th
	tail := rows[len(rows)-1:]
	rows = slices.Clone(rows[:len(rows)-1])
	rail, railC := m.railMark(c.who == "you"), t.Border
	if c.who == "you" {
		railC = t.Accent
	}
	for _, p := range imgs {
		var bg = t.Raised
		if p == m.hoverImg {
			bg = t.Focus
		}
		chip := on(bg).Render(" " + t.G.Dot + " " + m.chipText(p) + " ")
		rows = append(rows, m.lane(w, "", rail, railC, chip, nil))
		if m.imgInline && w >= previewMin {
			cols, n := fitBox(m.imgs.size(p).w, m.imgs.size(p).h, 0, 0, min(48, m.textWidth(w)), 16)
			for _, l := range m.imgs.blocks(p, cols, n) {
				rows = append(rows, m.lane(w, "", rail, railC, l, nil))
			}
		}
	}
	return append(rows, tail...)
}

// imagesOnScreen reports whether a visible message has an image, so the mouse reports hover.
func (m chatView) imagesOnScreen() bool {
	if m.imgInline || m.overlay != overlayNone {
		return false
	}
	_, idx := m.visible()
	seen := -1
	for _, i := range idx {
		if i != seen && len(m.msgImages(m.msgs[i])) > 0 {
			return true
		}
		seen = i
	}
	return false
}

// hover is a mouse move: over an image chip it opens that image's preview, off it closes it.
func (m chatView) hover(msg tea.MouseMotionMsg) (tea.Model, tea.Cmd) {
	before := m.gfxKey()
	p := ""
	if m.overlay == overlayNone {
		vis, idx := m.visible()
		j := msg.Y - headRows - m.lead(len(vis))
		if j >= 0 && j < len(idx) {
			row := ansi.Strip(vis[j])
			for _, im := range m.msgImages(m.msgs[idx[j]]) {
				if strings.Contains(row, m.chipText(im)) {
					p = im
				}
			}
		}
	}
	if p == m.hoverImg {
		return m, nil
	}
	for _, c := range m.msgs {
		if slices.Contains(m.msgImages(c), m.hoverImg) || slices.Contains(m.msgImages(c), p) {
			c.lines = nil
		}
	}
	m.hoverImg, m.hoverY = p, msg.Y
	return m, m.gfxCmd(before)
}

// imageKey moves the selection between messages with images: up from an empty composer selects
// the last one, up and down step between them, down past the last goes back to the composer.
func (m chatView) imageKey(k string) (chatView, tea.Cmd, bool) {
	if k != "up" && k != "down" {
		return m, nil, false
	}
	has := func(i int) bool { return len(m.msgImages(m.msgs[i])) > 0 && len(m.wrap(i)) > 0 }
	if m.input.Focused() || m.focus < 0 || m.focus >= len(m.msgs) {
		if k != "up" || m.input.Value() != "" || len(m.queues[m.current]) > 0 {
			return m, nil, false
		}
		for i := len(m.msgs) - 1; i >= 0; i-- {
			if has(i) {
				m.setFocus(i)
				return m, nil, true
			}
		}
		return m, nil, false
	}
	if !has(m.focus) {
		return m, nil, false
	}
	d := -1
	if k == "down" {
		d = 1
	}
	for i := m.focus + d; i >= 0 && i < len(m.msgs); i += d {
		if has(i) {
			m.setFocus(i)
			return m, nil, true
		}
	}
	if d == 1 {
		m.setFocus(-1)
	}
	return m, nil, true
}

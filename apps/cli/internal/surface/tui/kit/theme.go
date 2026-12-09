// Package kit is what the stats dashboard and the chat share: themes, the dither ramp, charts,
// the header and text helpers.
package kit

import (
	"image/color"
	"os"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
)

// theme is the Steel palette (TK-28) and glyph set for one background, color profile and charset.
// Depth comes from the background tiers, not boxes; the one ember marks what runs or has focus.
type Theme struct {
	Accent, Ok, Warn, Err, Info             color.Color   // ember and the signals: ok, waits on you, failed, link
	Dim, Text, Strong, Muted                color.Color   // text tiers
	Surface, Raised, Focus, Overlay, Border color.Color   // background tiers: screen, blocks, open block, panels
	Ramp                                    []color.Color // steel ramp for dither, dark → light
	Plain                                   bool          // no color: lean on bold and reverse
	G                                       glyphs
	Name                                    string // one of Themes
	dark, Uni                               bool
	prof                                    colorprofile.Profile
}

// Themes are the ui.theme choices; steel is the default. Each theme is a whole palette: surfaces,
// text tiers, borders, the accent, the signals and the dither ramp.
var Themes = []string{"steel", "frost", "plum", "moss", "dune", "dusk", "rose", "flexoki", "tinta"}

// pal is one theme: each token as light and dark hex (256-color terminals get the nearest match), the
// dark dither ramp, and the accent for 16 and 256 colors; 16-color terminals keep steel's other tokens.
type pal struct {
	Accent, ok, warn, err, info, dim, text, strong, muted, Surface, raised, focus, overlay, border [2]string
	ramp                                                                                           []string
	a16, a256                                                                                      string
}

// The 16-colour text tiers: xterm's 7, 15 and 8 on black clear 4.5:1.
const (
	ansiText   = "7"
	ansiStrong = "15"
	ansiMuted  = "8"
	ansiDim    = "8"
)

// steelPal is the default theme's palette.
var steelPal = pal{Accent: [2]string{"#C2541A", "#F2762E"}, ok: [2]string{"#1F8A5B", "#4CC38A"}, warn: [2]string{"#9A6B00", "#E3B341"},
	err: [2]string{"#C2362F", "#F47067"}, info: [2]string{"#1F6FCF", "#6CB6FF"}, dim: [2]string{"#75808F", "#7A879A"},
	text: [2]string{"#2C3746", "#B4C0CE"}, strong: [2]string{"#0E1116", "#E6EDF5"}, muted: [2]string{"#566273", "#8593A6"},
	Surface: [2]string{"#F4F6F9", "#0E1116"}, raised: [2]string{"#EBEFF4", "#131820"}, focus: [2]string{"#E1E7EE", "#1A212B"},
	overlay: [2]string{"#D8E0E9", "#222B37"}, border: [2]string{"#C3CDD9", "#2C3746"}}

var Palettes = map[string]pal{
	"frost": {Accent: [2]string{"#0E7C86", "#3DD6D0"}, ok: [2]string{"#1A8A58", "#5BD69A"}, warn: [2]string{"#956A00", "#E8C063"},
		err: [2]string{"#C23A3A", "#F27A7A"}, info: [2]string{"#1F68C4", "#7AB8FF"}, dim: [2]string{"#688087", "#6F8C95"},
		text: [2]string{"#24404A", "#B0C8CF"}, strong: [2]string{"#0A171B", "#E4F3F6"}, muted: [2]string{"#49656E", "#7F9EA8"},
		Surface: [2]string{"#F2F7F8", "#0B1418"}, raised: [2]string{"#E8F1F3", "#101C21"}, focus: [2]string{"#DCE9EC", "#162630"},
		overlay: [2]string{"#D0E1E5", "#1E313B"}, border: [2]string{"#B8CED4", "#28404B"},
		ramp: []string{"#0B1418", "#101C21", "#162630", "#1E313B", "#28404B", "#36566A"}, a16: "14", a256: "44"},
	"plum": {Accent: [2]string{"#9333EA", "#C084FC"}, ok: [2]string{"#1E8759", "#4CC38A"}, warn: [2]string{"#9A6B00", "#E3B341"},
		err: [2]string{"#C2364F", "#F47089"}, info: [2]string{"#3B5FCF", "#8AB4FF"}, dim: [2]string{"#80708C", "#8A7799"},
		text: [2]string{"#3A2A47", "#C9B9D4"}, strong: [2]string{"#160E1C", "#F2E9F7"}, muted: [2]string{"#685477", "#9A86A9"},
		Surface: [2]string{"#F8F4FA", "#130E17"}, raised: [2]string{"#F1EAF5", "#1A1320"}, focus: [2]string{"#E7DDEE", "#221A2A"},
		overlay: [2]string{"#DCCFE6", "#2C2236"}, border: [2]string{"#C8B6D6", "#3A2D47"},
		ramp: []string{"#130E17", "#1A1320", "#221A2A", "#2C2236", "#3A2D47", "#4E3D60"}, a16: "13", a256: "170"},
	"moss": {Accent: [2]string{"#4D7C0F", "#9BD35A"}, ok: [2]string{"#147D64", "#5CC7A8"}, warn: [2]string{"#946300", "#E3B341"},
		err: [2]string{"#BB3A2A", "#EF6F5E"}, info: [2]string{"#2366B8", "#6CB6FF"}, dim: [2]string{"#708170", "#74897A"},
		text: [2]string{"#2C3B2C", "#B5C7B4"}, strong: [2]string{"#0D150E", "#E8F2E5"}, muted: [2]string{"#536555", "#84998A"},
		Surface: [2]string{"#F4F7F2", "#0D130F"}, raised: [2]string{"#EBF0E8", "#121A14"}, focus: [2]string{"#E0E8DC", "#18231B"},
		overlay: [2]string{"#D4DFCE", "#202E23"}, border: [2]string{"#BCCCB4", "#2A3B2D"},
		ramp: []string{"#0D130F", "#121A14", "#18231B", "#202E23", "#2A3B2D", "#3A5040"}, a16: "10", a256: "149"},
	"dune": {Accent: [2]string{"#A86A00", "#F0B429"}, ok: [2]string{"#3F7D20", "#8CC56A"}, warn: [2]string{"#B9561A", "#F08A4B"},
		err: [2]string{"#BF3328", "#F0645A"}, info: [2]string{"#2F6AA8", "#7FB2E5"}, dim: [2]string{"#807460", "#8C7F68"},
		text: [2]string{"#43382A", "#CFC2A8"}, strong: [2]string{"#1A140B", "#F5EDDC"}, muted: [2]string{"#665A46", "#A0927A"},
		Surface: [2]string{"#FAF6EE", "#16130E"}, raised: [2]string{"#F3EDE1", "#1D1912"}, focus: [2]string{"#EAE2D2", "#262118"},
		overlay: [2]string{"#DFD4C0", "#312A1F"}, border: [2]string{"#CCBFA6", "#3F3628"},
		ramp: []string{"#16130E", "#1D1912", "#262118", "#312A1F", "#3F3628", "#56493A"}, a16: "3", a256: "214"},
	"dusk": {Accent: [2]string{"#4153D6", "#7C8CFF"}, ok: [2]string{"#1F8A5B", "#4CC38A"}, warn: [2]string{"#9A6B00", "#E3B341"},
		err: [2]string{"#C2362F", "#F47067"}, info: [2]string{"#137A99", "#5BC8E8"}, dim: [2]string{"#72789B", "#757CA3"},
		text: [2]string{"#2D3358", "#B6BCE0"}, strong: [2]string{"#0D1024", "#E8EAFB"}, muted: [2]string{"#555B84", "#888FB6"},
		Surface: [2]string{"#F4F5FB", "#0E1020"}, raised: [2]string{"#EBEDF7", "#13162A"}, focus: [2]string{"#E0E3F2", "#1A1E36"},
		overlay: [2]string{"#D3D8EC", "#232844"}, border: [2]string{"#BCC2DE", "#2E3456"},
		ramp: []string{"#0E1020", "#13162A", "#1A1E36", "#232844", "#2E3456", "#404872"}, a16: "12", a256: "105"},
	"rose": {Accent: [2]string{"#C2255C", "#FF6B9A"}, ok: [2]string{"#1E8759", "#4CC38A"}, warn: [2]string{"#9A6B00", "#E3B341"},
		err: [2]string{"#B8321F", "#E8553E"}, info: [2]string{"#2C66C2", "#7CB4FF"}, dim: [2]string{"#8B6F79", "#927580"},
		text: [2]string{"#46303A", "#D3B9C3"}, strong: [2]string{"#1C0D13", "#F8E8EE"}, muted: [2]string{"#70535D", "#A6858F"},
		Surface: [2]string{"#FBF4F6", "#160F12"}, raised: [2]string{"#F5EAEE", "#1D1418"}, focus: [2]string{"#ECDDE3", "#271B20"},
		overlay: [2]string{"#E1CFD6", "#32232A"}, border: [2]string{"#CFB5BF", "#412E37"},
		ramp: []string{"#160F12", "#1D1418", "#271B20", "#32232A", "#412E37", "#5A4150"}, a16: "5", a256: "204"},
	// flexoki's signals are its official terminal colours (kepano/flexoki alacritty), 600s on light and 400s on dark,
	// except light warn (yellow 700) and dark err (red 300), one step further out to clear 3:1 on the overlay.
	"flexoki": {Accent: [2]string{"#A84A12", "#DA702C"}, ok: [2]string{"#66800B", "#879A39"}, warn: [2]string{"#8E6B01", "#D0A215"},
		err: [2]string{"#AF3029", "#E8705F"}, info: [2]string{"#205EA6", "#4385BE"}, dim: [2]string{"#6F6E69", "#878580"},
		text: [2]string{"#403E3C", "#B7B5AC"}, strong: [2]string{"#100F0F", "#CECDC3"}, muted: [2]string{"#575653", "#9F9D96"},
		Surface: [2]string{"#FFFCF0", "#100F0F"}, raised: [2]string{"#F2F0E5", "#1C1B1A"}, focus: [2]string{"#E6E4D9", "#282726"},
		overlay: [2]string{"#DAD8CE", "#343331"}, border: [2]string{"#B7B5AC", "#403E3C"},
		ramp: []string{"#100F0F", "#1C1B1A", "#282726", "#343331", "#403E3C", "#575653"}, a16: "11", a256: "166"},
	"tinta": {Accent: [2]string{"#1F5F86", "#5AA9D6"}, ok: [2]string{"#2A7E3B", "#71D083"}, warn: [2]string{"#985800", "#FFCA16"},
		err: [2]string{"#CE2C31", "#FF9592"}, info: [2]string{"#0D74CE", "#70B8FF"}, dim: [2]string{"#82827C", "#8F8E89"},
		text: [2]string{"#43423E", "#B5B3AD"}, strong: [2]string{"#21201C", "#EEEEEC"}, muted: [2]string{"#63635E", "#9E9C96"},
		Surface: [2]string{"#FDFDFC", "#111110"}, raised: [2]string{"#F9F9F8", "#191918"}, focus: [2]string{"#F1F0EF", "#222221"},
		overlay: [2]string{"#E9E8E6", "#2A2A28"}, border: [2]string{"#DAD9D6", "#3B3A37"},
		ramp: []string{"#111110", "#191918", "#222221", "#2A2A28", "#3B3A37", "#494844"}, a16: "12", a256: "74"},
}

// namedTheme is newTheme in the palette of theme n; an unknown or empty name is steel.
func NamedTheme(n string, dark bool, p colorprofile.Profile, unicode bool) Theme {
	t := NewTheme(dark, p, unicode)
	pl, ok := Palettes[n]
	if !ok {
		return t
	}
	t.Name = n
	if t.Plain {
		return t
	}
	c := lipgloss.Color
	full := lipgloss.Complete(p)
	ld := lipgloss.LightDark(dark)
	t.Accent = ld(full(c(pl.a16), c(pl.a256), c(pl.Accent[0])), full(c(pl.a16), c(pl.a256), c(pl.Accent[1])))
	if p < colorprofile.ANSI256 {
		return t
	}
	hex := func(v [2]string) color.Color { return ld(c(v[0]), c(v[1])) }
	t.Ok, t.Warn, t.Err, t.Info = hex(pl.ok), hex(pl.warn), hex(pl.err), hex(pl.info)
	t.Dim, t.Text, t.Strong, t.Muted = hex(pl.dim), hex(pl.text), hex(pl.strong), hex(pl.muted)
	t.Surface, t.Raised, t.Focus, t.Overlay, t.Border = hex(pl.Surface), hex(pl.raised), hex(pl.focus), hex(pl.overlay), hex(pl.border)
	t.Ramp = make([]color.Color, len(pl.ramp))
	for i, h := range pl.ramp {
		t.Ramp[i] = c(h)
	}
	return t
}

// ForTerminal is t redrawn for a terminal's background and colour profile; NO_COLOR stays plain.
func (t Theme) ForTerminal(dark bool, p colorprofile.Profile) Theme {
	if t.Plain {
		return t
	}
	return NamedTheme(t.Name, dark, p, t.Uni)
}

// Dark reports whether t is drawn for a dark background.
func (t Theme) Dark() bool { return t.dark }

// Profile is the colour profile t is drawn for.
func (t Theme) Profile() colorprofile.Profile { return t.prof }

// renamed is t in theme n, same background, profile and glyphs.
func (t Theme) Renamed(n string) Theme { return NamedTheme(n, t.dark, t.prof, t.Uni) }

type glyphs struct {
	Sel, open, On, Half, Off, Pass, Fail, Wait, Dot, Tee, Elbow, Pipe, bar, Prompt string
	Shades                                                                         []string // light → full
	Ticks                                                                          []rune   // sparkline levels
	Spin                                                                           []string // spinner frames, one per tick
	Unicode                                                                        bool
}

var UniGlyphs = glyphs{Sel: "▸", open: "▾", On: "▪", Half: "▪", Off: "▫", Pass: "✓", Fail: "✗", Wait: "?", Dot: "·", Tee: "├─", Elbow: "└─",
	Pipe: "│", bar: "━", Prompt: "›", Shades: []string{"░", "▒", "▓", "█"}, Ticks: []rune("▁▂▃▄▅▆▇█"), Spin: []string{"·", "✢", "✶", "✻", "✽", "✻", "✶", "✢"}, Unicode: true}

var AsciiGlyphs = glyphs{Sel: ">", open: "v", On: "*", Half: "~", Off: "o", Pass: "+", Fail: "x", Wait: "?", Dot: "-", Tee: "|-", Elbow: "`-",
	Pipe: "|", bar: "=", Prompt: ">", Shades: []string{".", "-", "=", "#"}, Ticks: []rune("_.-=+*#@"), Spin: []string{".", "+", "*", "+"}}

// utf8Locale reports whether the locale can draw box and block glyphs.
func Utf8Locale() bool {
	for _, k := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if v := os.Getenv(k); v != "" {
			v = strings.ToLower(v)
			return strings.Contains(v, "utf-8") || strings.Contains(v, "utf8")
		}
	}
	return true
}

func NewTheme(dark bool, p colorprofile.Profile, unicode bool) Theme {
	c := lipgloss.Color
	full := lipgloss.Complete(p)
	ld := lipgloss.LightDark(dark)
	tok := func(a16, a256, light, darkHex string) color.Color {
		return ld(full(c(a16), c(a256), c(light)), full(c(a16), c(a256), c(darkHex)))
	}
	sp := steelPal
	t := Theme{
		Accent:  tok("11", "208", sp.Accent[0], sp.Accent[1]),
		Ok:      tok("10", "78", sp.ok[0], sp.ok[1]),
		Warn:    tok("3", "178", sp.warn[0], sp.warn[1]),
		Err:     tok("9", "203", sp.err[0], sp.err[1]),
		Info:    tok("12", "75", sp.info[0], sp.info[1]),
		Dim:     tok(ansiDim, "103", sp.dim[0], sp.dim[1]),
		Text:    tok(ansiText, "251", sp.text[0], sp.text[1]),
		Strong:  tok(ansiStrong, "255", sp.strong[0], sp.strong[1]),
		Muted:   tok(ansiMuted, "103", sp.muted[0], sp.muted[1]),
		Surface: tok("0", "233", sp.Surface[0], sp.Surface[1]),
		Raised:  tok("0", "234", sp.raised[0], sp.raised[1]),
		Focus:   tok("0", "235", sp.focus[0], sp.focus[1]),
		Overlay: tok("0", "236", sp.overlay[0], sp.overlay[1]),
		Border:  tok(ansiDim, "237", sp.border[0], sp.border[1]),
		G:       AsciiGlyphs,
		Name:    "steel", dark: dark, Uni: unicode, prof: p,
	}
	if unicode {
		t.G = UniGlyphs
	}
	t.Ramp = []color.Color{c("#0E1116"), c("#131820"), c("#1A212B"), c("#222B37"), c("#2C3746"), c("#3B4A5E")}
	switch {
	case p == colorprofile.ANSI256:
		t.Ramp = []color.Color{c("233"), c("234"), c("235"), c("236"), c("237"), c("239")}
	case p == colorprofile.ANSI:
		t.Ramp = []color.Color{c("0"), c("0"), c("0"), c(ansiDim), c(ansiDim), c(ansiDim)}
	}
	if p <= colorprofile.Ascii {
		t.Plain = true
		t.Accent, t.Ok, t.Warn, t.Err, t.Info = nil, nil, nil, nil, nil
		t.Dim, t.Text, t.Strong, t.Muted = nil, nil, nil, nil
		t.Surface, t.Raised, t.Focus, t.Overlay, t.Border = nil, nil, nil, nil, nil
	}
	return t
}

func (t Theme) Fg(c color.Color) lipgloss.Style {
	if c == nil {
		return lipgloss.NewStyle()
	}
	return lipgloss.NewStyle().Foreground(c)
}

// Spinner is the one-cell running mark at frame n (tool rows, badges): Star Bloom's glyphs,
// about 130 ms each at 15 fps. The working row uses the turn's loader from the catalog instead.
func (t Theme) Spinner(n int) string { return t.G.Spin[(n/2)%len(t.G.Spin)] }

// Still is the one-cell running mark held still.
func (t Theme) Still() string { return t.G.Spin[len(t.G.Spin)/2-1] }

// Shade is the colour under a panel's offset shadow: a step darker than the surface.
func (t Theme) Shade() color.Color {
	if t.Plain || t.Surface == nil {
		return nil
	}
	return lipgloss.Darken(t.Surface, 0.45)
}

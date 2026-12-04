package kit

import (
	"fmt"
	"image/color"
	"regexp"

	"github.com/Zovaris/smithy/internal/mdrender"
)

// MarkdownPalette is t as the colours smithy-md draws markdown with.
func (t Theme) MarkdownPalette() mdrender.Palette {
	return mdrender.Palette{Dark: t.dark, Accent: hexOf(t.Accent), OnAccent: hexOf(t.Surface), Text: hexOf(t.Text),
		Strong: hexOf(t.Strong), Muted: hexOf(t.Muted), Info: hexOf(t.Info), CodeBg: hexOf(t.Focus), Rule: hexOf(t.Border)}
}

// Markdown is src rendered by smithy-md in t's palette, wrapped at width. A theme without colour
// or Unicode gets the ascii style; a helper that predates --theme gets the stock style; with no
// helper, or when it fails, the source comes back unchanged and ok is false. Hyperlinks are
// dropped so a link's shown text never hides its target.
func Markdown(t Theme, src string, width int) (out string, ok bool) {
	bin := mdrender.BinDir()
	if t.Plain || !t.Uni {
		if s, err := mdrender.Render(bin, src, "ascii", width); err == nil {
			return osc8.ReplaceAllString(s, ""), true
		}
		return src, false
	}
	if s, err := mdrender.RenderTheme(bin, src, t.MarkdownPalette(), width); err == nil {
		return osc8.ReplaceAllString(s, ""), true
	}
	style := map[bool]string{true: "dark", false: "light"}[t.dark]
	if s, err := mdrender.Render(bin, src, style, width); err == nil {
		return osc8.ReplaceAllString(s, ""), true
	}
	return src, false
}

func hexOf(c color.Color) string {
	if c == nil {
		return ""
	}
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("#%02X%02X%02X", r>>8, g>>8, b>>8)
}

// osc8 matches terminal hyperlink sequences.
var osc8 = regexp.MustCompile("\x1b\\]8;[^\x07\x1b]*(?:\x07|\x1b\\\\)")

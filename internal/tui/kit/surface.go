package kit

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Fill fits s to w cells on st's background, keeping that background through the resets inside s.
func Fill(st lipgloss.Style, w int, s string) string {
	s = ansi.Truncate(s, w, "")
	pad := strings.Repeat(" ", max(w-ansi.StringWidth(s), 0))
	c := st.GetBackground()
	if _, none := c.(lipgloss.NoColor); none {
		return s + pad
	}
	r, g, b, _ := c.RGBA()
	on := fmt.Sprintf("\x1b[48;2;%d;%d;%dm", r>>8, g>>8, b>>8)
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\x1b[0m", "\x1b[m"), "\x1b[m", "\x1b[m"+on)
	return on + s + pad + "\x1b[m"
}

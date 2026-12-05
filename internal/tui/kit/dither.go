package kit

import (
	"image/color"
	"math"
	"strings"
)

// The dither kit: a 4×4 Bayer threshold turns a level between two colors into a stable pattern,
// so gradients, edges and moving bands read smoothly even at 256 colors.

var bayer4 = [4][4]float64{{0, 8, 2, 10}, {12, 4, 14, 6}, {3, 11, 1, 9}, {15, 7, 13, 5}}

// bayerAt is the threshold in (0, 1) for cell x, y.
func bayerAt(x, y int) float64 { return (bayer4[y&3][x&3] + 0.5) / 16 }

// dpick picks the ramp color for level v in [0, 1], dithered at x, y.
func Dpick(r []color.Color, v float64, x, y int) color.Color {
	lv := Clamp01(v) * float64(len(r)-1)
	i := int(lv)
	if lv-float64(i) > bayerAt(x, y) && i < len(r)-1 {
		i++
	}
	return r[i]
}

func Clamp01(v float64) float64 { return math.Max(0, math.Min(1, v)) }

// shimmerHalf is how far the shimmer band reaches each side of its center, in cells.
const ShimmerHalf = 5

// shimmer draws running text dim with a strong band centered on cell pos; the band's edge is
// dithered so it slides without jumping.
func (t Theme) Shimmer(s string, pos float64) string {
	if t.Plain {
		return s
	}
	var b strings.Builder
	for x, r := range []rune(s) {
		c := t.Dim
		if d := math.Abs(float64(x) - pos); d <= ShimmerHalf && 1-d/(ShimmerHalf+1) > bayerAt(x, 0) {
			c = t.Strong
		}
		b.WriteString(t.Fg(c).Render(string(r)))
	}
	return b.String()
}

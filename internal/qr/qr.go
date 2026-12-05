// Package qr encodes short text as a QR code (byte mode, error correction level M, versions 1 to
// 10) and draws it in a terminal, so smithy remote on can show a pairing string a phone scans.
package qr

import (
	"errors"
	"strings"
)

// Quiet is the light border, in modules, Terminal draws around the code.
const Quiet = 2

// Code is an encoded QR symbol: dark[y][x] is true for a dark module.
type Code struct {
	version int
	dark    [][]bool
}

// Size is the symbol's width in modules, without the quiet zone.
func (c Code) Size() int { return len(c.dark) }

// Dark reports whether the module at column x, row y is dark.
func (c Code) Dark(x, y int) bool { return c.dark[y][x] }

// block layout for level M: error correction codewords per block, then (count, data codewords)
// for the two block groups.
type layout struct{ ec, n1, d1, n2, d2 int }

var levelM = [11]layout{{}, {10, 1, 16, 0, 0}, {16, 1, 28, 0, 0}, {26, 1, 44, 0, 0}, {18, 2, 32, 0, 0},
	{24, 2, 43, 0, 0}, {16, 4, 27, 0, 0}, {18, 4, 31, 0, 0}, {22, 2, 38, 2, 39}, {22, 3, 36, 2, 37}, {26, 4, 43, 1, 44}}

var alignAt = [11][]int{{}, {}, {6, 18}, {6, 22}, {6, 26}, {6, 30}, {6, 34}, {6, 22, 38}, {6, 24, 42}, {6, 26, 46}, {6, 28, 50}}

func (l layout) data() int { return l.n1*l.d1 + l.n2*l.d2 }

// Encode makes the smallest code that holds text, with the mask the standard's penalty picks.
func Encode(text string) (Code, error) {
	best, bestScore := Code{}, -1
	for mask := range 8 {
		c, err := encode([]byte(text), mask)
		if err != nil {
			return Code{}, err
		}
		if s := c.penalty(); bestScore < 0 || s < bestScore {
			best, bestScore = c, s
		}
	}
	return best, nil
}

func encode(b []byte, mask int) (Code, error) {
	v := 0
	for i := 1; i <= 10; i++ {
		count := 8
		if i >= 10 {
			count = 16
		}
		if 4+count+8*len(b) <= levelM[i].data()*8 {
			v = i
			break
		}
	}
	if v == 0 {
		return Code{}, errors.New("qr: text too long for a version 10 code")
	}
	words := codewords(b, v)
	c := Code{version: v}
	n := 17 + 4*v
	c.dark = make([][]bool, n)
	fn := make([][]bool, n)
	for i := range n {
		c.dark[i], fn[i] = make([]bool, n), make([]bool, n)
	}
	set := func(x, y int, d bool) { c.dark[y][x], fn[y][x] = d, true }
	for i := range n {
		set(6, i, i%2 == 0)
		set(i, 6, i%2 == 0)
	}
	finder := func(cx, cy int) {
		for dy := -4; dy <= 4; dy++ {
			for dx := -4; dx <= 4; dx++ {
				x, y := cx+dx, cy+dy
				if x < 0 || y < 0 || x >= n || y >= n {
					continue
				}
				d := max(abs(dx), abs(dy))
				set(x, y, d != 2 && d != 4)
			}
		}
	}
	finder(3, 3)
	finder(n-4, 3)
	finder(3, n-4)
	as := alignAt[v]
	for i, ay := range as {
		for j, ax := range as {
			if (i == 0 && j == 0) || (i == 0 && j == len(as)-1) || (i == len(as)-1 && j == 0) {
				continue
			}
			for dy := -2; dy <= 2; dy++ {
				for dx := -2; dx <= 2; dx++ {
					set(ax+dx, ay+dy, max(abs(dx), abs(dy)) != 1)
				}
			}
		}
	}
	c.format(set, mask)
	if v >= 7 {
		rem := v
		for range 12 {
			rem = (rem << 1) ^ ((rem >> 11) * 0x1F25)
		}
		bits := v<<12 | rem
		for i := range 18 {
			d := (bits>>i)&1 == 1
			a, b := n-11+i%3, i/3
			set(a, b, d)
			set(b, a, d)
		}
	}
	i := 0
	for right := n - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		for vert := range n {
			for j := range 2 {
				x := right - j
				y := vert
				if (right+1)&2 == 0 {
					y = n - 1 - vert
				}
				if fn[y][x] {
					continue
				}
				if i < len(words)*8 {
					c.dark[y][x] = (words[i>>3]>>(7-i&7))&1 == 1
					i++
				}
				if maskBit(mask, x, y) {
					c.dark[y][x] = !c.dark[y][x]
				}
			}
		}
	}
	return c, nil
}

func (c Code) format(set func(x, y int, d bool), mask int) {
	n := len(c.dark)
	data := 0<<3 | mask
	rem := data
	for range 10 {
		rem = (rem << 1) ^ ((rem >> 9) * 0x537)
	}
	bits := (data<<10 | rem) ^ 0x5412
	bit := func(i int) bool { return (bits>>i)&1 == 1 }
	for i := range 6 {
		set(8, i, bit(i))
	}
	set(8, 7, bit(6))
	set(8, 8, bit(7))
	set(7, 8, bit(8))
	for i := 9; i < 15; i++ {
		set(14-i, 8, bit(i))
	}
	for i := range 8 {
		set(n-1-i, 8, bit(i))
	}
	for i := 8; i < 15; i++ {
		set(8, n-15+i, bit(i))
	}
	set(8, n-8, true)
}

func maskBit(m, x, y int) bool {
	switch m {
	case 0:
		return (x+y)%2 == 0
	case 1:
		return y%2 == 0
	case 2:
		return x%3 == 0
	case 3:
		return (x+y)%3 == 0
	case 4:
		return (x/3+y/2)%2 == 0
	case 5:
		return x*y%2+x*y%3 == 0
	case 6:
		return (x*y%2+x*y%3)%2 == 0
	default:
		return ((x+y)%2+x*y%3)%2 == 0
	}
}

// codewords is the data bit stream padded to the version's capacity, split into blocks with
// Reed-Solomon error correction, then interleaved.
func codewords(b []byte, v int) []byte {
	l := levelM[v]
	var bits []bool
	put := func(val, n int) {
		for i := n - 1; i >= 0; i-- {
			bits = append(bits, (val>>i)&1 == 1)
		}
	}
	put(4, 4)
	if v >= 10 {
		put(len(b), 16)
	} else {
		put(len(b), 8)
	}
	for _, x := range b {
		put(int(x), 8)
	}
	capBits := l.data() * 8
	put(0, min(4, capBits-len(bits)))
	for len(bits)%8 != 0 {
		bits = append(bits, false)
	}
	for pad := 0xEC; len(bits) < capBits; pad ^= 0xEC ^ 0x11 {
		put(pad, 8)
	}
	data := make([]byte, l.data())
	for i, d := range bits {
		if d {
			data[i>>3] |= 1 << (7 - i&7)
		}
	}
	var blocks, ecs [][]byte
	gen := divisor(l.ec)
	at := 0
	for g, cnt := range []int{l.n1, l.n2} {
		size := l.d1
		if g == 1 {
			size = l.d2
		}
		for range cnt {
			blk := data[at : at+size]
			at += size
			blocks = append(blocks, blk)
			ecs = append(ecs, remainder(blk, gen))
		}
	}
	var out []byte
	for i := range max(l.d1, l.d2) {
		for _, blk := range blocks {
			if i < len(blk) {
				out = append(out, blk[i])
			}
		}
	}
	for i := range l.ec {
		for _, e := range ecs {
			out = append(out, e[i])
		}
	}
	return out
}

func gfMul(x, y byte) byte {
	z := 0
	for i := 7; i >= 0; i-- {
		z = (z << 1) ^ ((z >> 7) * 0x11D)
		z ^= int((y>>i)&1) * int(x)
	}
	return byte(z)
}

func divisor(deg int) []byte {
	r := make([]byte, deg)
	r[deg-1] = 1
	root := byte(1)
	for range deg {
		for j := range r {
			r[j] = gfMul(r[j], root)
			if j+1 < len(r) {
				r[j] ^= r[j+1]
			}
		}
		root = gfMul(root, 2)
	}
	return r
}

func remainder(data, div []byte) []byte {
	r := make([]byte, len(div))
	for _, b := range data {
		f := b ^ r[0]
		copy(r, r[1:])
		r[len(r)-1] = 0
		for i := range r {
			r[i] ^= gfMul(div[i], f)
		}
	}
	return r
}

// penalty scores the symbol by the standard's four rules; the lowest score wins.
func (c Code) penalty() int {
	n := len(c.dark)
	s := 0
	at := func(x, y int, col bool) bool {
		if col {
			return c.dark[x][y]
		}
		return c.dark[y][x]
	}
	for _, col := range []bool{false, true} {
		for y := range n {
			run := 1
			for x := 1; x <= n; x++ {
				if x < n && at(x, y, col) == at(x-1, y, col) {
					run++
					continue
				}
				if run >= 5 {
					s += run - 2
				}
				run = 1
			}
			for x := 0; x+11 <= n; x++ {
				var p strings.Builder
				for k := range 11 {
					if at(x+k, y, col) {
						p.WriteByte('1')
					} else {
						p.WriteByte('0')
					}
				}
				if p.String() == "10111010000" || p.String() == "00001011101" {
					s += 40
				}
			}
		}
	}
	dark := 0
	for y := range n {
		for x := range n {
			if c.dark[y][x] {
				dark++
			}
			if x+1 < n && y+1 < n {
				d := c.dark[y][x]
				if c.dark[y][x+1] == d && c.dark[y+1][x] == d && c.dark[y+1][x+1] == d {
					s += 3
				}
			}
		}
	}
	s += abs(dark*20-n*n*10) / (n * n) * 10
	return s
}

// Terminal draws the code with half blocks, two module rows per line, light modules filled so it
// reads on a dark terminal, inside a Quiet-module light border.
func (c Code) Terminal() string {
	n := len(c.dark) + 2*Quiet
	light := func(x, y int) bool {
		x, y = x-Quiet, y-Quiet
		if x < 0 || y < 0 || x >= len(c.dark) || y >= len(c.dark) {
			return true
		}
		return !c.dark[y][x]
	}
	var sb strings.Builder
	for y := 0; y < n; y += 2 {
		for x := range n {
			top, bot := light(x, y), y+1 < n && light(x, y+1)
			switch {
			case top && bot:
				sb.WriteString("█")
			case top:
				sb.WriteString("▀")
			case bot:
				sb.WriteString("▄")
			default:
				sb.WriteByte(' ')
			}
		}
		sb.WriteByte('\n')
	}
	return sb.String()
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

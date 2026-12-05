package qr

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

type golden struct {
	Text    string   `json:"text"`
	Mask    int      `json:"mask"`
	Version int      `json:"version"`
	Rows    []string `json:"rows"`
}

// testdata/golden.json comes from the python-qrcode reference encoder (level M, byte mode, a
// fixed mask), so every stage here is checked module for module against another implementation.
func TestEncodeMatchesReference(t *testing.T) {
	b, err := os.ReadFile("testdata/golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var gs []golden
	if err := json.Unmarshal(b, &gs); err != nil {
		t.Fatal(err)
	}
	for _, g := range gs {
		c, err := encode([]byte(g.Text), g.Mask)
		if err != nil {
			t.Fatalf("%q: %v", g.Text, err)
		}
		if c.version != g.Version {
			t.Errorf("%q: version %d, want %d", g.Text, c.version, g.Version)
			continue
		}
		for y, row := range g.Rows {
			var got strings.Builder
			for x := range row {
				if c.dark[y][x] {
					got.WriteByte('1')
				} else {
					got.WriteByte('0')
				}
			}
			if got.String() != row {
				t.Errorf("%q v%d mask %d: row %d\n got %s\nwant %s", g.Text, g.Version, g.Mask, y, got.String(), row)
				break
			}
		}
	}
}

func TestEncodeTooLong(t *testing.T) {
	if _, err := Encode(strings.Repeat("x", 300)); err == nil {
		t.Fatal("300 bytes fit no version up to 10")
	}
}

func TestTerminalIsSquareWithQuietZone(t *testing.T) {
	c, err := Encode("smithy")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(c.Terminal(), "\n"), "\n")
	w := 21 + 2*Quiet
	if len(lines) != (w+1)/2 {
		t.Fatalf("%d lines, want %d", len(lines), (w+1)/2)
	}
	for _, l := range lines {
		if n := len([]rune(l)); n != w {
			t.Fatalf("line width %d, want %d", n, w)
		}
	}
	if !strings.HasPrefix(lines[0], strings.Repeat("█", w)) {
		t.Fatalf("first line is not the light quiet zone: %q", lines[0])
	}
}

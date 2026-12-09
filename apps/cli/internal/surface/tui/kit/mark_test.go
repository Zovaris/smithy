package kit

import "testing"

func full(int, int) float64 { return 1 }

func TestMarkIsTheFaviconDotGrid(t *testing.T) {
	t.Parallel()
	const p = 35
	area := map[[2]int]int{}
	for y := range p {
		for x := range p {
			if c, r, ok := MarkAt(p, x, y, full); ok {
				area[[2]int{c, r}]++
			}
		}
	}
	if len(area) != 25 {
		t.Fatalf("want 25 dots, got %d", len(area))
	}
	if area[[2]int{0, 4}] <= area[[2]int{4, 0}] || area[[2]int{0, 4}] <= area[[2]int{2, 2}] {
		t.Fatalf("dots do not grow toward the bottom left: %v", area)
	}
	for c := range 5 {
		for r := range 5 {
			if MarkHot(c, r) != (c <= 1 && r >= 3) {
				t.Fatalf("dot %d,%d accent %v; the accent is the bottom-left 2x2", c, r, MarkHot(c, r))
			}
		}
	}
}

func TestMarkGrowsInFromTheBottomLeft(t *testing.T) {
	t.Parallel()
	if MarkOrder(0, 4) != 0 || MarkOrder(4, 0) != 1 || MarkOrder(1, 3) >= MarkOrder(2, 2) {
		t.Fatal("the bottom-left dot does not come first")
	}
	none := func(int, int) float64 { return 0 }
	for y := range 25 {
		for x := range 25 {
			if _, _, ok := MarkAt(25, x, y, none); ok {
				t.Fatal("a dot at growth 0 still draws")
			}
		}
	}
}

func TestMarkSizeFitsTheScreen(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ w, rows, want int }{{80, 16, 25}, {120, 24, 35}, {220, 40, 45}, {60, 10, 0}} {
		if got := MarkSize(c.w, c.rows); got != c.want {
			t.Errorf("MarkSize(%d, %d) = %d, want %d", c.w, c.rows, got, c.want)
		}
	}
}

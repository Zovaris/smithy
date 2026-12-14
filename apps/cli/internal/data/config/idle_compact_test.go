package config

import "testing"

func TestIdleCompactMinutes(t *testing.T) {
	for _, c := range []struct {
		in   string
		want int
		bad  bool
	}{{"", 30, false}, {"off", 0, false}, {"15m", 15, false}, {"40", 40, false}, {"0", 0, true}, {"soon", 0, true}} {
		n, err := IdleCompactMinutes(c.in)
		if n != c.want || (err != nil) != c.bad {
			t.Errorf("IdleCompactMinutes(%q) = %d, %v", c.in, n, err)
		}
	}
	if v, err := typed(IdleCompactKey, "40"); err != nil || v != "40m" {
		t.Errorf("typed 40 = %q, %v", v, err)
	}
}

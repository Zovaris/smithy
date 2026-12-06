package daemon

import "testing"

func TestLocalOn(t *testing.T) {
	for v, want := range map[string]bool{"": true, "on": true, "true": true, "ON": true, "off": false, "false": false, "0": false, "no": false, " off ": false} {
		if got := localOn(v); got != want {
			t.Errorf("localOn(%q) = %v, want %v", v, got, want)
		}
	}
}

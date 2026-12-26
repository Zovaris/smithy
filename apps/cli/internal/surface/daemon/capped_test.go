package daemon

import "testing"

func TestCappedOutputKeepsOnlyTheCap(t *testing.T) {
	t.Parallel()
	var w capped
	w.n = 10
	if n, err := w.Write([]byte("0123456789abcdef")); n != 16 || err != nil {
		t.Fatalf("write %d %v", n, err)
	}
	w.Write([]byte("more"))
	if w.b.String() != "0123456789" {
		t.Fatalf("kept %q", w.b.String())
	}
}

package p

import (
	"slices"
	"testing"
)

func TestTokenize(t *testing.T) {
	t.Parallel()
	got, err := Tokenize("12 + (3*4)")
	if err != nil || !slices.Equal(got, []string{"12", "+", "(", "3", "*", "4", ")"}) {
		t.Fatalf("Tokenize = %v %v", got, err)
	}
	if _, err := Tokenize("2 $ 3"); err == nil {
		t.Fatal("bad character accepted")
	}
}

func TestEval(t *testing.T) {
	t.Parallel()
	cases := map[string]int{"1+2*3": 7, "(1+2)*3": 9, "10/3": 3, "-4+10": 6, " 2 * (3 + 4) - 5 ": 9}
	for in, want := range cases {
		if got, err := Eval(in); err != nil || got != want {
			t.Errorf("Eval(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"1/0", "(1+2", "1+", "1 2", "a"} {
		if _, err := Eval(in); err == nil {
			t.Errorf("Eval(%q) = nil error", in)
		}
	}
}

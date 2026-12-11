package p

import "testing"

func TestReport(t *testing.T) {
	t.Parallel()
	in := `# march
rent, 90000
Food, 2550
food, 1000
  tea ,  500
broken line
coffee, x
bus, 500
`
	want := "rent: 900.00 (1)\nFood: 35.50 (2)\nbus: 5.00 (1)\ntea: 5.00 (1)\n"
	if got := Report(in); got != want {
		t.Fatalf("Report =\n%s\nwant\n%s", got, want)
	}
}

func TestParseTrimsAmount(t *testing.T) {
	t.Parallel()
	es := Parse("a,  12 \n")
	if len(es) != 1 || es[0].Amount != 12 {
		t.Fatalf("Parse = %+v", es)
	}
}

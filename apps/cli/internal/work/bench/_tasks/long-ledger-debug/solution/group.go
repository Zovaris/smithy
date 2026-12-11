package p

import "strings"

// Total is one name with the sum of its amounts; names match ignoring case and keep the
// spelling of their first entry.
type Total struct {
	Name   string
	Amount int
	Count  int
}

// Group sums entries by name, in order of first appearance.
func Group(es []Entry) []Total {
	idx := map[string]int{}
	var out []Total
	for _, e := range es {
		k := strings.ToLower(strings.TrimSpace(e.Name))
		i, ok := idx[k]
		if !ok {
			i = len(out)
			idx[k] = i
			out = append(out, Total{Name: e.Name})
		}
		out[i].Amount += e.Amount
		out[i].Count++
	}
	return out
}

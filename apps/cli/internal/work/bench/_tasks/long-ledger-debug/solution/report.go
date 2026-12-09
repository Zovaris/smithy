package p

import (
	"fmt"
	"sort"
	"strings"
)

// Report lists the totals largest first (ties by name), one "name: dollars.cents (n)" line each.
func Report(text string) string {
	ts := Group(Parse(text))
	sort.Slice(ts, func(i, j int) bool {
		if ts[i].Amount != ts[j].Amount {
			return ts[i].Amount > ts[j].Amount
		}
		return ts[i].Name < ts[j].Name
	})
	var b strings.Builder
	for _, t := range ts {
		fmt.Fprintf(&b, "%s: %d.%02d (%d)\n", t.Name, t.Amount/100, t.Amount%100, t.Count)
	}
	return b.String()
}

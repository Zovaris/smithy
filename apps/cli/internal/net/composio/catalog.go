package composio

import (
	"cmp"
	"context"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Docs is where Composio publishes the list of its apps, one row of a table each. It needs no key, and
// it is the only list there is for a personal one.
const Docs = "https://docs.composio.dev"

const catalogAge = 12 * time.Hour

// Catalog keeps that list between calls. The zero value is empty and reads it when it is first needed.
type Catalog struct {
	mu   sync.Mutex
	at   time.Time
	apps []Toolkit
}

// | [Gmail](/toolkits/gmail.md) | `GMAIL` | 63 | 2 | OAUTH2, S2S_OAUTH2 | Yes |
var rowRe = regexp.MustCompile("(?m)^\\| \\[(.+)\\]\\(/toolkits/[^)]+\\) \\| `([A-Z0-9_]+)` \\| (\\d+) \\| (\\d+) \\| ([^|\n]*) \\| ([^|\n]*) \\|\\s*$")

func (c *Catalog) list(ctx context.Context, by *http.Client, base string) ([]Toolkit, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.apps) > 0 && time.Since(c.at) < catalogAge {
		return c.apps, nil
	}
	r, err := http.NewRequestWithContext(ctx, "GET", cmp.Or(base, Docs)+"/toolkits.md", nil)
	if err != nil {
		return nil, &Error{msg: "the request to Composio could not be made"}
	}
	b, err := send(ctx, by, r)
	apps := readCatalog(string(b))
	if err == nil && len(apps) == 0 {
		err = unread()
	}
	if err != nil {
		if len(c.apps) > 0 { // yesterday's list is better than none
			return c.apps, nil
		}
		return nil, err
	}
	c.apps, c.at = apps, time.Now()
	return apps, nil
}

// readCatalog reads the table: first the apps that Composio follows closely and that anybody can sign in to
// at once, then the others of those, then the rest, each by name.
func readCatalog(md string) []Toolkit {
	type row struct {
		Toolkit
		rank int
	}
	var rows []row
	for _, m := range rowRe.FindAllStringSubmatch(md, -1) {
		t := row{Toolkit{Slug: strings.ToLower(m[2]), Name: m[1], Schemes: strings.Split(m[5], ", ")}, 2}
		t.Meta.Tools, _ = strconv.ParseFloat(m[3], 64)
		t.NoAuth = slices.Equal(t.Schemes, []string{"NO_AUTH"})
		if m[6] == "Yes" {
			t.Managed, t.rank = t.Schemes, 1
			if m[4] != "0" { // it also has triggers
				t.rank = 0
			}
		}
		rows = append(rows, t)
	}
	slices.SortStableFunc(rows, func(a, b row) int {
		return cmp.Or(a.rank-b.rank, strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)))
	})
	out := make([]Toolkit, len(rows))
	for i, r := range rows {
		out[i] = r.Toolkit
	}
	return out
}

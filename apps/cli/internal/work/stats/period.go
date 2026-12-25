package stats

import (
	"sort"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
)

// Period is how far back the stats count (?period=): the last 24 hours, or the last 7 or 30 days,
// today included, the days being those of the zone the snapshot was read in. "" is Day.
type Period string

// The periods.
const (
	Day   Period = "24h"
	Week  Period = "7d"
	Month Period = "30d"
)

// Periods are every period, the shortest first.
var Periods = []Period{Day, Week, Month}

// kept is how far back Load reads the log: Month and the 30 days before it, to compare with.
const kept = 60

// ParsePeriod is s as a period, "" the default; false when there is no such period.
func ParsePeriod(s string) (Period, bool) {
	if s == "" {
		return Day, true
	}
	for _, p := range Periods {
		if string(p) == s {
			return p, true
		}
	}
	return "", false
}

func (p Period) days() int {
	return map[Period]int{Week: 7, Month: 30}[p]
}

// Words is the period in a sentence: "last 7 days".
func (p Period) Words() string {
	switch p {
	case Week:
		return "last 7 days"
	case Month:
		return "last 30 days"
	}
	return "last 24 hours"
}

// midnight is when the day back days before t's began in t's zone. Where the clocks jump over
// midnight, that is the first moment of the day there is.
func midnight(t time.Time, back int) time.Time {
	y, m, d := t.Date()
	at := time.Date(y, m, d-back, 0, 0, 0, 0, t.Location())
	if want := time.Date(y, m, d-back, 12, 0, 0, 0, t.Location()); at.Day() != want.Day() {
		_, at = at.ZoneBounds()
	}
	return at
}

// Start is when the period that ends now began.
func (p Period) Start(now time.Time) time.Time {
	if n := p.days(); n > 0 {
		return midnight(now, n-1)
	}
	return now.Add(-24 * time.Hour)
}

// before is the same stretch one period earlier: a week that is three hours into its last day is
// compared with one that was too.
func (p Period) before(now time.Time) (from, to time.Time) {
	if n := p.days(); n > 0 {
		return midnight(now, 2*n-1), now.AddDate(0, 0, -n)
	}
	return now.Add(-48 * time.Hour), now.Add(-24 * time.Hour)
}

// Slot is a stretch of the period, from At until the next one's (the last, until now), and how many
// started in it; Failed is how many of them failed.
type Slot struct {
	At     time.Time `json:"at"`
	N      int       `json:"n"`
	Failed int       `json:"failed,omitempty"`
}

// slots cuts the period into empty slots: day is their length over 24 hours, hours their length
// over days, counted by the clock so that each day begins a slot.
func (p Period) slots(now time.Time, day time.Duration, hours int) []Slot {
	var out []Slot
	if p.days() == 0 {
		for at := p.Start(now); at.Before(now); at = at.Add(day) {
			out = append(out, Slot{At: at})
		}
		return out
	}
	for back := p.days() - 1; back >= 0; back-- {
		first := midnight(now, back)
		y, m, d := first.Date()
		for h := 0; h < 24; h += hours {
			at := time.Date(y, m, d, h, 0, 0, 0, now.Location())
			if h == 0 {
				at = first
			}
			if at.After(now) {
				break
			}
			if len(out) == 0 || at.After(out[len(out)-1].At) {
				out = append(out, Slot{At: at})
			}
		}
	}
	return out
}

// slotOf is the index in ss of the slot t falls in, -1 when t is outside the period that ends now.
func slotOf(ss []Slot, t, now time.Time) int {
	if t.After(now) {
		return -1
	}
	return sort.Search(len(ss), func(i int) bool { return ss[i].At.After(t) }) - 1
}

// launchedIn is the workers launched in each slot of the period: 15 minutes, 2 hours or 8.
func launchedIn(p Period, es []events.Event, now time.Time) []Slot {
	ss := p.slots(now, 15*time.Minute, map[Period]int{Week: 2, Month: 8}[p])
	for _, e := range es {
		if e.Kind != "launched" {
			continue
		}
		if i := slotOf(ss, e.T, now); i >= 0 {
			ss[i].N++
		}
	}
	return ss
}

// Session is a session of the daemon, as Sessions counts it.
type Session struct {
	ID, Title string
	Created   time.Time
	Failed    bool
}

// SessionUse is what one session used in the period.
type SessionUse struct {
	ID    string  `json:"id"`
	Title string  `json:"title"`
	Value float64 `json:"value"`
}

// Sessions is what the daemon's sessions did in the period: how many started (each hour, or each
// day), and what their turns in it reported, whenever the session started. Cost is nil when none
// reported one; ByCost and ByTokens are the sessions that used most.
type Sessions struct {
	Started  []Slot       `json:"started"`
	Cost     *float64     `json:"cost,omitempty"`
	Input    int64        `json:"input"`
	Output   int64        `json:"output"`
	ByCost   []SessionUse `json:"by_cost"`
	ByTokens []SessionUse `json:"by_tokens"`
}

// topSessions is how many sessions ByCost and ByTokens name.
const topSessions = 6

func sessionsIn(p Period, ss []Session, es []events.Event, now time.Time) Sessions {
	out := Sessions{Started: p.slots(now, time.Hour, 24)}
	title := map[string]string{}
	for _, s := range ss {
		title[s.ID] = s.Title
		if i := slotOf(out.Started, s.Created, now); i >= 0 {
			out.Started[i].N++
			if s.Failed {
				out.Started[i].Failed++
			}
		}
	}
	cost, tokens := map[string]float64{}, map[string]float64{}
	for _, e := range within(es, p.Start(now), now) {
		if e.Kind != "usage" || e.Usage == nil || e.Session == "" {
			continue
		}
		out.Input += e.Usage.Input
		out.Output += e.Usage.Output
		tokens[e.Session] += float64(e.Usage.Input + e.Usage.Output)
		if c := e.Usage.CostUSD; c != nil {
			if out.Cost == nil {
				out.Cost = new(float64)
			}
			*out.Cost += *c
			cost[e.Session] += *c
		}
	}
	top := func(m map[string]float64) []SessionUse {
		l := []SessionUse{}
		for id, v := range m {
			if t, ok := title[id]; ok && v > 0 { // a deleted session is in the sums only
				l = append(l, SessionUse{ID: id, Title: t, Value: v})
			}
		}
		sort.Slice(l, func(i, j int) bool {
			if l[i].Value != l[j].Value {
				return l[i].Value > l[j].Value
			}
			return l[i].ID < l[j].ID
		})
		return l[:min(len(l), topSessions)]
	}
	out.ByCost, out.ByTokens = top(cost), top(tokens)
	return out
}

// within is the events of es, sorted by time, from from to to, both included.
func within(es []events.Event, from, to time.Time) []events.Event {
	i := sort.Search(len(es), func(i int) bool { return !es[i].T.Before(from) })
	j := sort.Search(len(es), func(i int) bool { return es[i].T.After(to) })
	return es[i:max(i, j)]
}

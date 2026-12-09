package events

import (
	"slices"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
)

// LifeDay is one local day of "usage" events: runs (agent turns), distinct sessions, the token
// split, the cost (recorded or estimated) and its heatmap level, 0 (none) to 4 (top quarter).
type LifeDay struct {
	Day        string  `json:"day"`
	Runs       int     `json:"runs,omitempty"`
	Sessions   int     `json:"sessions,omitempty"`
	Input      int64   `json:"input,omitempty"`
	CacheRead  int64   `json:"cache_read,omitempty"`
	CacheWrite int64   `json:"cache_write,omitempty"`
	Output     int64   `json:"output,omitempty"`
	Cost       float64 `json:"cost,omitempty"`
	Level      int     `json:"level,omitempty"`
}

// Total is the day's tokens: input, output and both cache kinds.
func (d LifeDay) Total() int64 { return d.Input + d.Output + d.CacheRead + d.CacheWrite }

// Budget is today's reported spend against auto.max_cost_per_day (Cap nil when unset).
type Budget struct {
	Today float64  `json:"today"`
	Cap   *float64 `json:"cap,omitempty"`
}

// LifeReport is everything the log holds: lifetime totals, streaks of days with any use, the
// last 53 weeks day by day (Series starts on a Sunday, ends today) and the last 7 days.
type LifeReport struct {
	Tokens     int64     `json:"tokens"`
	Runs       int       `json:"runs"`
	Cost       float64   `json:"cost"`
	Estimated  bool      `json:"estimated,omitempty"` // some of Cost is priced from the model feed
	DaysUsed   int       `json:"days_used"`
	First      string    `json:"first,omitempty"`
	PeakDay    string    `json:"peak_day,omitempty"`
	PeakTokens int64     `json:"peak_tokens,omitempty"`
	Streak     int       `json:"streak"`
	Longest    int       `json:"longest"`
	Series     []LifeDay `json:"series"`
	Week       []LifeDay `json:"week"`
}

// SeriesWeeks is how many week columns LifeReport.Series spans.
const SeriesWeeks = 53

type lifeDay struct {
	LifeDay
	sessions map[string]bool
}

// Life sums "usage" events per local day as they are added, so a caller can feed it a growing
// log once and ask for a report any time.
type Life struct {
	days      map[string]*lifeDay
	estimated bool
}

// Add counts e when it is a "usage" event, on its day in loc; price, when set, estimates the
// cost of an event that recorded none (nil: unknown, left out).
func (l *Life) Add(e Event, loc *time.Location, price func(model string, u usage.Usage) *float64) {
	if e.Kind != "usage" || e.Usage == nil {
		return
	}
	if l.days == nil {
		l.days = map[string]*lifeDay{}
	}
	k := e.T.In(loc).Format(time.DateOnly)
	d := l.days[k]
	if d == nil {
		d = &lifeDay{LifeDay: LifeDay{Day: k}, sessions: map[string]bool{}}
		l.days[k] = d
	}
	u := *e.Usage
	d.Runs++
	d.Input += u.Input
	d.Output += u.Output
	d.CacheRead += u.CacheRead
	d.CacheWrite += u.CacheWrite
	switch {
	case u.CostUSD != nil:
		d.Cost += *u.CostUSD
	case price != nil:
		if c := price(e.Model, u); c != nil {
			d.Cost += *c
			l.estimated = true
		}
	}
	s := e.Session
	if s == "" && e.Batch != "" {
		s = e.Batch + "/" + e.Item
	}
	if s != "" {
		d.sessions[s] = true
	}
}

// Report is the lifetime summary as of now, days in now's location.
func (l *Life) Report(now time.Time) LifeReport {
	r := LifeReport{Estimated: l.estimated}
	keys := make([]string, 0, len(l.days))
	for k := range l.days {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	run, prev := 0, time.Time{}
	for _, k := range keys {
		d := l.days[k]
		r.Tokens += d.Total()
		r.Runs += d.Runs
		r.Cost += d.Cost
		r.DaysUsed++
		if d.Total() > r.PeakTokens {
			r.PeakDay, r.PeakTokens = k, d.Total()
		}
		t, _ := time.ParseInLocation(time.DateOnly, k, now.Location())
		if !prev.IsZero() && prev.AddDate(0, 0, 1).Equal(t) {
			run++
		} else {
			run = 1
		}
		r.Longest, prev = max(r.Longest, run), t
	}
	if len(keys) > 0 {
		r.First = keys[0]
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	start := today.AddDate(0, 0, -int(today.Weekday())-7*(SeriesWeeks-1))
	for t := start; !t.After(today); t = t.AddDate(0, 0, 1) {
		k := t.Format(time.DateOnly)
		d := LifeDay{Day: k}
		if x := l.days[k]; x != nil {
			d = x.LifeDay
			d.Sessions = len(x.sessions)
		}
		r.Series = append(r.Series, d)
	}
	t := today
	if l.days[t.Format(time.DateOnly)] == nil {
		t = t.AddDate(0, 0, -1)
	}
	for ; l.days[t.Format(time.DateOnly)] != nil; t = t.AddDate(0, 0, -1) {
		r.Streak++
	}
	levels(r.Series)
	r.Week = slices.Clone(r.Series[len(r.Series)-7:])
	return r
}

// levels gives each used day of s a level 1-4 by the quartiles of the used days' tokens.
func levels(s []LifeDay) {
	var v []int64
	for _, d := range s {
		if d.Total() > 0 {
			v = append(v, d.Total())
		}
	}
	if len(v) == 0 {
		return
	}
	slices.Sort(v)
	q := [3]int64{v[len(v)/4], v[len(v)/2], v[len(v)*3/4]}
	for i := range s {
		t := s[i].Total()
		if t == 0 {
			continue
		}
		s[i].Level = 1
		for _, x := range q {
			if t > x {
				s[i].Level++
			}
		}
	}
}

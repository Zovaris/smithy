package stats

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
)

func zone(t *testing.T, name string) *time.Location {
	t.Helper()
	l, err := time.LoadLocation(name)
	if err != nil {
		t.Skip(err) // no zone files here
	}
	return l
}

func TestParsePeriod(t *testing.T) {
	for in, want := range map[string]Period{"": Day, "24h": Day, "7d": Week, "30d": Month} {
		if p, ok := ParsePeriod(in); !ok || p != want {
			t.Errorf("%q: %q %v", in, p, ok)
		}
	}
	if _, ok := ParsePeriod("1y"); ok {
		t.Error("1y is no period")
	}
}

func TestPeriodStartsAtTheDaysOfTheZone(t *testing.T) {
	// The same moment is the 24th in Tokyo and still the 23rd in Bogota.
	at := time.Date(2026, 11, 23, 20, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		zone string
		p    Period
		want string
	}{
		{"UTC", Day, "2026-11-22T20:00:00Z"},
		{"UTC", Week, "2026-11-17T00:00:00Z"},
		{"UTC", Month, "2026-10-25T00:00:00Z"},
		{"Asia/Tokyo", Day, "2026-11-22T20:00:00Z"},
		{"Asia/Tokyo", Week, "2026-11-17T15:00:00Z"},
		{"America/Bogota", Week, "2026-11-17T05:00:00Z"},
		{"Asia/Kathmandu", Week, "2026-11-17T18:15:00Z"},
		{"Europe/Madrid", Month, "2026-10-24T22:00:00Z"}, // the 25th, when the clocks went back
	} {
		if got := c.p.Start(at.In(zone(t, c.zone))).UTC().Format(time.RFC3339); got != c.want {
			t.Errorf("%s %s starts %s, want %s", c.zone, c.p, got, c.want)
		}
	}
}

func TestMidnightThatTheClocksJumpOver(t *testing.T) {
	// In Santiago the 6th of September 2026 begins at 01:00.
	l := zone(t, "America/Santiago")
	got := midnight(time.Date(2026, 9, 8, 12, 0, 0, 0, l), 2)
	if got.Day() != 6 || got.Hour() != 1 {
		t.Errorf("the day begins %s", got)
	}
}

func TestSlotsCoverThePeriodOnce(t *testing.T) {
	for _, name := range []string{"UTC", "America/Santiago", "Europe/Madrid", "Australia/Lord_Howe"} {
		l := zone(t, name)
		for _, now := range []time.Time{time.Date(2026, 9, 8, 0, 0, 0, 0, l), time.Date(2026, 10, 25, 13, 7, 0, 0, l), time.Date(2026, 4, 2, 23, 59, 0, 0, l)} {
			for _, p := range Periods {
				ss := launchedIn(p, nil, now)
				if !ss[0].At.Equal(p.Start(now)) || ss[len(ss)-1].At.After(now) || len(ss) > 96 {
					t.Errorf("%s %s %s: %d slots from %s to %s", name, now, p, len(ss), ss[0].At, ss[len(ss)-1].At)
				}
				for i := 1; i < len(ss); i++ {
					if !ss[i].At.After(ss[i-1].At) {
						t.Errorf("%s %s: slot %d does not follow the one before", name, p, i)
					}
				}
				if p != Day {
					if n := len(sessionsIn(p, nil, nil, now).Started); n != p.days() {
						t.Errorf("%s %s: %d days", name, p, n)
					}
				}
			}
		}
	}
}

func TestPeriodEdges(t *testing.T) {
	l := zone(t, "America/Bogota")
	now := time.Date(2026, 11, 23, 9, 30, 0, 0, l)
	start := time.Date(2026, 11, 17, 0, 0, 0, 0, l)
	cost := 0.5
	var es []events.Event
	for _, at := range []time.Time{
		start.AddDate(0, 0, -7),                   // the first moment of the week before
		start.AddDate(0, 0, -7).Add(-time.Second), // two weeks back
		now.AddDate(0, 0, -7).Add(time.Second),    // later in that week than now is in this one
		start.Add(-time.Second), start, now, now.Add(time.Minute),
	} {
		es = append(es, events.Event{T: at.UTC(), Kind: "launched", ID: "x"}, events.Event{T: at.UTC(), Kind: "usage", Session: "s1", Usage: &usage.Usage{Input: 10, Output: 1, CostUSD: &cost}})
	}
	sortEvents(es)
	s := Snapshot{At: now, Period: Week, Events: es, First: es[0].T, Sessions: []Session{
		{ID: "s1", Title: "Old one", Created: start.Add(-time.Second)}, {ID: "s2", Title: "New", Created: start}, {ID: "s3", Created: now, Failed: true}}}
	r := Build(s)
	if n := total(r.Launched); n != 2 {
		t.Errorf("%d launched, want the first moment of the period and now", n)
	}
	row := rowOf(t, r, "launched, last 7 days")
	if row.Cells[1] != "2" || row.Prev != "1" {
		t.Errorf("launched %s, before %s", row.Cells[1], row.Prev)
	}
	ss := r.Sessions
	if total(ss.Started) != 2 || ss.Started[0].N != 1 || ss.Started[6].N != 1 || ss.Started[6].Failed != 1 {
		t.Errorf("sessions started: %+v", ss.Started)
	}
	// What a session used counts when it used it, not when the session began.
	if ss.Cost == nil || *ss.Cost != 1 || ss.Input != 20 || ss.Output != 2 || len(ss.ByCost) != 1 || ss.ByCost[0] != (SessionUse{"s1", "Old one", 1}) {
		t.Errorf("used: %+v", ss)
	}
	if n := len(viewOf(t, r, "Activity").Rows); n != 4 {
		t.Errorf("%d activity rows, want 4", n)
	}
}

func TestDoneKeepsWhatStartedBeforeThePeriod(t *testing.T) {
	at := func(h int) time.Time { return fixedNow.Add(-time.Duration(h) * time.Hour) }
	s := Snapshot{At: fixedNow, First: at(90), Events: []events.Event{
		{T: at(40), Kind: "queued", Source: "github", ID: "#1", Detail: "A long one"},
		{T: at(30), Kind: "launched", Source: "github", ID: "#1", Batch: "a", Item: "01"},
		{T: at(28), Kind: "ci", Batch: "a", Item: "01", Detail: "pending"},
		{T: at(27), Kind: "stage", Batch: "b", Item: "02", Detail: "ready"},
		{T: at(20), Kind: "ci", Batch: "a", Item: "01", Detail: "green"},
		{T: at(10), Kind: "stage", Batch: "a", Item: "01", Detail: "ready"},
		{T: at(5), Kind: "merged", Batch: "a", Item: "01"},
	}}
	r := Build(s)
	rows := viewOf(t, r, "Done").Rows
	if len(rows) != 1 || rows[0].Cells[1] != "A long one" || rows[0].Cells[4] != "25h00m" {
		t.Errorf("done: %+v", rows)
	}
	for k, want := range map[string]string{"done, last 24 hours": "1", "green": "100% of 1 run", "CI time": "median 8h00m, slowest 10% 8h00m",
		"issue → PR ready": "median 30h00m, slowest 10% 30h00m, 1 item"} {
		if got := rowOf(t, r, k).Cells[1]; got != want {
			t.Errorf("%s: %q, want %q", k, got, want)
		}
	}
	s.Period = Week
	if n := len(viewOf(t, Build(s), "Done").Rows); n != 2 {
		t.Errorf("%d done in 7 days, want 2", n)
	}
}

func TestNoteSaysWhenTheRecordStartsLate(t *testing.T) {
	l := zone(t, "Asia/Tokyo")
	s := Snapshot{At: fixedNow.In(l), First: fixedNow.Add(-50 * time.Hour)}
	s.Events = []events.Event{{T: s.First, Kind: "launched"}}
	r := Build(s)
	if r.Note != "" || rowOf(t, r, "launched, last 24 hours").Prev != "0" {
		t.Errorf("the record holds two days: %q", r.Note)
	}
	s.Period = Week
	r = Build(s)
	if want := "The record starts on 21 November 2026, 22:00. Nothing before that is counted."; r.Note != want {
		t.Errorf("note %q, want %q", r.Note, want)
	}
	if p := rowOf(t, r, "launched, last 7 days").Prev; p != "" {
		t.Errorf("compared with a week that was not recorded: %q", p)
	}
}

func TestEveryViewSaysWhatItCovers(t *testing.T) {
	for _, p := range Periods {
		s := Demo(fixedNow)
		s.Period = p
		for _, v := range Build(s).Views {
			if !strings.Contains(v.Meaning, p.Words()) && !strings.Contains(v.Meaning, "now") && v.Name != "History" {
				t.Errorf("%s in %s: %q", v.Name, p, v.Meaning)
			}
		}
	}
}

// A full log, thousands of sessions and items: a report every few seconds must stay cheap.
func BenchmarkBuildMonth(b *testing.B) {
	s := Snapshot{At: fixedNow, Period: Month, First: fixedNow.AddDate(0, 0, -60)}
	for i := range maxEvents {
		k := []string{"poll", "launched", "ci", "merged", "usage"}[i%5]
		s.Events = append(s.Events, events.Event{T: s.First.Add(time.Duration(i) * 86 * time.Second), Kind: k, Batch: "b", Item: fmt.Sprint(i % 3000), Session: fmt.Sprint(i % 5000),
			Usage: &usage.Usage{Input: 1}})
	}
	for i := range 5000 {
		s.Sessions = append(s.Sessions, Session{ID: fmt.Sprint(i), Created: s.Events[i*10].T})
	}
	for b.Loop() {
		Build(Sanitize(s))
	}
}

func total(ss []Slot) (n int) {
	for _, s := range ss {
		n += s.N
	}
	return n
}

func viewOf(t *testing.T, r Report, name string) View {
	t.Helper()
	for _, v := range r.Views {
		if v.Name == name {
			return v
		}
	}
	t.Fatalf("no view %s", name)
	return View{}
}

func rowOf(t *testing.T, r Report, label string) Row {
	t.Helper()
	for _, x := range viewOf(t, r, "Overview").Rows {
		if x.Cells[0] == label {
			return x
		}
	}
	t.Fatalf("no row %q", label)
	return Row{}
}

func sortEvents(es []events.Event) {
	for i := range es {
		for j := i; j > 0 && es[j].T.Before(es[j-1].T); j-- {
			es[j], es[j-1] = es[j-1], es[j]
		}
	}
}

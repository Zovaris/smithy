package events

import (
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
)

func TestLifeSumsDaysStreaksPeakAndLevels(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 27, 15, 0, 0, 0, time.Local)
	c := 0.5
	ev := func(daysAgo int, tok int64, cost *float64, sess string) Event {
		return Event{T: now.AddDate(0, 0, -daysAgo), Kind: "usage", Session: sess,
			Usage: &usage.Usage{Input: tok, Output: 1, CacheRead: 2, CostUSD: cost}, Model: "m"}
	}
	var l Life
	for _, e := range []Event{
		ev(400, 1000, &c, "a"), // before the heatmap window, still lifetime
		ev(10, 100, nil, "a"), ev(9, 100, nil, "a"), ev(8, 100, nil, "a"),
		ev(2, 5000, &c, "b"), ev(1, 10, nil, "b"), ev(0, 20, nil, "c"), ev(0, 20, nil, "d"),
		{T: now, Kind: "launch"},
	} {
		l.Add(e, time.Local, func(string, usage.Usage) *float64 { f := 0.25; return &f })
	}
	r := l.Report(now)
	if r.Tokens != 1000+300+5000+10+40+8*3 || r.Runs != 8 || r.DaysUsed != 7 {
		t.Fatalf("totals %+v", r)
	}
	if r.Cost != 1+6*0.25 || !r.Estimated {
		t.Fatalf("cost %v %v", r.Cost, r.Estimated)
	}
	if r.First != now.AddDate(0, 0, -400).Format(time.DateOnly) || r.PeakDay != now.AddDate(0, 0, -2).Format(time.DateOnly) || r.PeakTokens != 5003 {
		t.Fatalf("first/peak %+v", r)
	}
	if r.Streak != 3 || r.Longest != 3 {
		t.Fatalf("streaks %d %d", r.Streak, r.Longest)
	}
	last := r.Series[len(r.Series)-1]
	if last.Day != now.Format(time.DateOnly) || last.Sessions != 2 || last.Runs != 2 || last.Level == 0 {
		t.Fatalf("today %+v", last)
	}
	if first, _ := time.ParseInLocation(time.DateOnly, r.Series[0].Day, time.Local); first.Weekday() != time.Sunday || len(r.Series) > 371 || len(r.Series) < 365 {
		t.Fatalf("series starts %s len %d", r.Series[0].Day, len(r.Series))
	}
	peak := r.Series[len(r.Series)-3]
	if peak.Level != 4 || r.Series[len(r.Series)-2].Level != 1 {
		t.Fatalf("levels %+v %+v", peak, r.Series[len(r.Series)-2])
	}
	if len(r.Week) != 7 || r.Week[6].Input != 40 || r.Week[6].Runs != 2 || r.Week[6].Total() != 46 {
		t.Fatalf("week %+v", r.Week)
	}
}

func TestLifeStreakCountsFromYesterdayWhenTodayIsEmpty(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 27, 9, 0, 0, 0, time.Local)
	var l Life
	for _, d := range []int{1, 2, 5} {
		l.Add(Event{T: now.AddDate(0, 0, -d), Kind: "usage", Usage: &usage.Usage{Output: 1}}, time.Local, nil)
	}
	if r := l.Report(now); r.Streak != 2 || r.Longest != 2 || r.Cost != 0 || r.Estimated {
		t.Fatalf("%+v", r)
	}
	if r := (&Life{}).Report(now); r.DaysUsed != 0 || r.First != "" || len(r.Series) == 0 {
		t.Fatalf("empty %+v", r)
	}
}

func TestLifeLogReadsOnlyNewLinesAndKeepsCountsAcrossRotation(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	now := time.Now()
	add := func() {
		if err := Append(Event{T: now, Kind: "usage", Usage: &usage.Usage{Output: 10}}); err != nil {
			t.Fatal(err)
		}
	}
	var g LifeLog
	add()
	if r, err := g.Report(now, nil); err != nil || r.Tokens != 10 {
		t.Fatalf("first read %+v %v", r, err)
	}
	add()
	add()
	if r, _ := g.Report(now, nil); r.Tokens != 30 || g.off == 0 {
		t.Fatalf("appended %+v", r)
	}
	old := MaxBytes
	MaxBytes = 1
	t.Cleanup(func() { MaxBytes = old })
	add() // rotates: the three counted lines move to .1, this one starts a new file
	if r, _ := g.Report(now, nil); r.Tokens != 40 {
		t.Fatalf("after rotation %+v", r)
	}
	if r, _ := (&LifeLog{}).Report(now, nil); r.Tokens != 40 {
		t.Fatalf("fresh read %+v", r)
	}
}

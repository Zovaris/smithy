package workflow

import (
	"testing"
	"time"
)

func at(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, time.Local)
	if err != nil {
		panic(err)
	}
	return t
}

func TestCronNext(t *testing.T) {
	t.Parallel()
	cases := []struct{ spec, from, want string }{
		{"0 17 * * *", "2026-11-27 16:59", "2026-11-27 17:00"},
		{"0 17 * * *", "2026-11-27 17:00", "2026-11-28 17:00"},
		{"*/15 * * * *", "2026-11-27 10:07", "2026-11-27 10:15"},
		{"0 9 * * 1-5", "2026-11-28 10:00", "2026-11-30 09:00"},
		{"30 8 1 * *", "2026-11-27 00:00", "2026-12-01 08:30"},
		{"0 0 29 2 *", "2026-03-01 00:00", "2028-02-29 00:00"},
		{"5,10 12 * * sun", "2026-11-27 00:00", "2026-11-29 12:05"},
		{"@daily", "2026-11-27 10:00", "2026-11-28 00:00"},
		{"@hourly", "2026-11-27 10:00", "2026-11-27 11:00"},
		{"0 12 13 * 5", "2026-11-27 13:00", "2026-12-04 12:00"},
	}
	for _, c := range cases {
		s, err := ParseCron(c.spec)
		if err != nil {
			t.Fatalf("%s: %v", c.spec, err)
		}
		if got := s.Next(at(c.from)); !got.Equal(at(c.want)) {
			t.Errorf("%s from %s: got %s want %s", c.spec, c.from, got.Format("2006-01-02 15:04"), c.want)
		}
	}
}

func TestCronInvalid(t *testing.T) {
	t.Parallel()
	for _, spec := range []string{"", "* * * *", "60 * * * *", "* 24 * * *", "* * 0 * *", "* * * 13 *", "* * * * 8",
		"*/0 * * * *", "5-1 * * * *", "a * * * *", "0 0 31 2 *", "@weird", "1,,2 * * * *"} {
		if _, err := ParseCron(spec); err == nil {
			t.Errorf("%q: want error", spec)
		}
	}
}

func TestOften(t *testing.T) {
	for spec, want := range map[string]bool{"*/15 * * * *": false, "*/10 * * * *": true, "0 9 * * 1-5": false, "55 23 * * *": false, "0,55 0,23 * * *": true, "0,5 9 1 6 *": true} {
		c, err := ParseCron(spec)
		if err != nil {
			t.Fatal(err)
		}
		if c.often(MinGap) != want {
			t.Errorf("%s: %v", spec, !want)
		}
	}
}

// Where the clock goes forward at midnight, that day has no 00:00: the schedule goes on past it.
func TestNextRunWhereADayHasNoMidnight(t *testing.T) {
	for _, c := range []struct{ tz, cron, from, want string }{
		{"America/Santiago", "0 9 * * *", "2026-09-05T09:00:00-04:00", "2026-09-06T09:00:00-03:00"},
		{"America/Santiago", "0 9 * * 1", "2026-08-31T09:00:00-04:00", "2026-09-07T09:00:00-03:00"},
		{"America/Santiago", "30 0 * * 0", "2026-09-05T12:00:00-04:00", "2026-09-06T01:30:00-03:00"},
		{"America/Santiago", "30 0 * * 0", "2026-09-06T01:30:00-03:00", "2026-09-13T00:30:00-03:00"},
		{"America/Havana", "@daily", "2026-03-07T00:00:00-05:00", "2026-03-08T01:00:00-04:00"},
	} {
		from, _ := time.Parse(time.RFC3339, c.from)
		if n := (Schedule{Cron: c.cron, TZ: c.tz}).NextRun(from).Format(time.RFC3339); n != c.want {
			t.Errorf("%s %q after %s: %s, want %s", c.tz, c.cron, c.from, n, c.want)
		}
	}
}

func TestNextRunInItsZone(t *testing.T) {
	s := Schedule{Cron: "0 9 * * *", TZ: "America/Bogota"}
	if n := s.NextRun(time.Date(2026, 7, 1, 13, 0, 0, 0, time.UTC)); !n.Equal(time.Date(2026, 7, 1, 14, 0, 0, 0, time.UTC)) {
		t.Fatal(n)
	}
}

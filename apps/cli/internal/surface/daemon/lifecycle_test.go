package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

func TestExitAtIsTheLaterOfCloseAndWorkEnd(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	lin := Lifecycle{Mode: Linger, Linger: 5 * time.Minute}
	cases := []struct {
		name          string
		l             Lifecycle
		seen, workEnd time.Time
		want          time.Time
	}{
		{"linger, no work", lin, t0, time.Time{}, t0.Add(5 * time.Minute)},
		{"linger, work ended inside the linger changes nothing", lin, t0, t0.Add(time.Minute), t0.Add(5 * time.Minute)},
		{"linger, work past the linger exits at its end", lin, t0, t0.Add(time.Hour), t0.Add(time.Hour)},
		{"attached waits the grace after close", Lifecycle{Mode: Attached}, t0, time.Time{}, t0.Add(AttachedGrace)},
		{"attached with work: grace after the work ends", Lifecycle{Mode: Attached}, t0, t0.Add(time.Hour), t0.Add(time.Hour + AttachedGrace)},
		{"persistent never", Lifecycle{Mode: Persistent}, t0, time.Time{}, time.Time{}},
	}
	for _, c := range cases {
		if got := c.l.ExitAt(c.seen, c.workEnd); !got.Equal(c.want) {
			t.Errorf("%s: ExitAt = %v, want %v", c.name, got, c.want)
		}
	}
}

func watch(t *testing.T, sv *Server) <-chan struct{} {
	t.Helper()
	stopped := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go sv.WatchLife(ctx, 5*time.Millisecond, func() { close(stopped) })
	return stopped
}

func stopsWithin(t *testing.T, c <-chan struct{}, d time.Duration) bool {
	t.Helper()
	select {
	case <-c:
		return true
	case <-time.After(d):
		return false
	}
}

func TestLingerHoldsForClientsAndWork(t *testing.T) {
	t.Parallel()
	sv, _ := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	var busy atomic.Bool
	busy.Store(true)
	sv.Life, sv.Busy = Lifecycle{Mode: Linger, Linger: 80 * time.Millisecond}, busy.Load
	stopped := watch(t, sv)
	if stopsWithin(t, stopped, 250*time.Millisecond) {
		t.Fatal("stopped while work was running")
	}
	busy.Store(false)
	sv.clients.Add(1)
	if stopsWithin(t, stopped, 250*time.Millisecond) {
		t.Fatal("stopped while a client was connected")
	}
	sv.clients.Add(-1)
	sv.touch()
	start := time.Now()
	if !stopsWithin(t, stopped, 2*time.Second) {
		t.Fatal("did not stop after the linger with no clients and no work")
	}
	if since := time.Since(start); since < 70*time.Millisecond {
		t.Fatalf("stopped %v after the last client left, before the 80ms linger", since)
	}
}

func TestLingerWorkEndingAfterTheLingerExitsAtOnce(t *testing.T) {
	t.Parallel()
	sv, _ := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	var busy atomic.Bool
	busy.Store(true)
	sv.Life, sv.Busy = Lifecycle{Mode: Linger, Linger: 50 * time.Millisecond}, busy.Load
	sv.touch()
	stopped := watch(t, sv)
	if stopsWithin(t, stopped, 200*time.Millisecond) {
		t.Fatal("stopped while work ran past the linger")
	}
	busy.Store(false)
	if !stopsWithin(t, stopped, 40*time.Millisecond) {
		t.Fatal("work ended past the linger: the daemon should exit right away, not wait the linger again")
	}
}

func TestPersistentNeverStops(t *testing.T) {
	t.Parallel()
	sv, _ := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	sv.Life = Lifecycle{Mode: Persistent}
	sv.seen.Store(time.Now().Add(-time.Hour).UnixNano())
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	sv.WatchLife(ctx, time.Millisecond, func() { t.Fatal("a persistent daemon stopped") })
}

func TestAttachedSurvivesAReload(t *testing.T) {
	t.Parallel()
	sv, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	sv.Life = Lifecycle{Mode: Attached}
	stopped := watch(t, sv)
	c, err := liveDial(t, hs.URL, "?ticket="+ticketFor(t, hs.URL, auth), nil)
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return sv.Clients() == 1 })
	c.Close()
	waitFor(t, func() bool { return sv.Clients() == 0 })
	if stopsWithin(t, stopped, 300*time.Millisecond) {
		t.Fatal("attached exited at once when a client dropped: a reload would kill it")
	}
	if at := sv.exitAt(false); at.Before(time.Now().Add(AttachedGrace - time.Second)) {
		t.Fatalf("attached exit at %v, want about %v from now", at, AttachedGrace)
	}
	c, err = liveDial(t, hs.URL, "?ticket="+ticketFor(t, hs.URL, auth), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	waitFor(t, func() bool { return sv.Clients() == 1 })
	if !sv.exitAt(false).IsZero() {
		t.Fatal("a reconnected client still has an exit time")
	}
}

func TestStateReportsLifecycle(t *testing.T) {
	t.Parallel()
	sv, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	sv.Life = Lifecycle{Mode: Linger, Linger: 5 * time.Minute}
	var st State
	res := do(t, "GET", hs.URL+"/v1/state", "", auth)
	defer res.Body.Close()
	if err := json.NewDecoder(res.Body).Decode(&st); err != nil {
		t.Fatal(err)
	}
	if st.Mode != "linger" || st.Linger != "5m" || st.Working || st.ExitAt == nil {
		t.Fatalf("state = %+v", st)
	}
	if d := time.Until(*st.ExitAt); d < 4*time.Minute || d > 5*time.Minute+time.Second {
		t.Fatalf("exit_at %v from now, want about 5m", d)
	}
	sv.Busy = func() bool { return true }
	res2 := do(t, "GET", hs.URL+"/v1/state", "", auth)
	defer res2.Body.Close()
	st = State{}
	_ = json.NewDecoder(res2.Body).Decode(&st)
	if !st.Working || st.ExitAt != nil {
		t.Fatalf("with work running: %+v", st)
	}
}

func TestLifecycleFromConfig(t *testing.T) {
	t.Parallel()
	get := func(set map[string]string) func(string) (string, string, error) {
		return func(k string) (string, string, error) {
			if v, ok := set[k]; ok {
				return v, "user", nil
			}
			switch k {
			case "daemon.mode":
				return "linger", "default", nil
			case "daemon.linger":
				return "5m", "default", nil
			}
			return "", "", config.ErrUnset
		}
	}
	cases := []struct {
		set  map[string]string
		want Lifecycle
		warn bool
	}{
		{nil, Lifecycle{Linger, 5 * time.Minute}, false},
		{map[string]string{"daemon.mode": "attached"}, Lifecycle{Attached, 0}, false},
		{map[string]string{"daemon.mode": "persistent", "daemon.linger": "1h"}, Lifecycle{Persistent, 0}, false},
		{map[string]string{"daemon.linger": "2h"}, Lifecycle{Linger, 2 * time.Hour}, false},
		{map[string]string{"daemon.idle_exit": "30m"}, Lifecycle{Linger, 30 * time.Minute}, true},
		{map[string]string{"daemon.idle_exit": "0"}, Lifecycle{Persistent, 0}, true},
		{map[string]string{"daemon.idle_exit": "off"}, Lifecycle{Persistent, 0}, true},
		{map[string]string{"daemon.idle_exit": "0", "daemon.mode": "attached"}, Lifecycle{Attached, 0}, false},
	}
	for _, c := range cases {
		got, warn, err := lifecycleFrom(get(c.set))
		if err != nil || got != c.want || (warn != "") != c.warn {
			t.Errorf("%v: got %+v warn %q err %v; want %+v warn %v", c.set, got, warn, err, c.want, c.warn)
		}
	}
	for _, bad := range []map[string]string{{"daemon.mode": "sometimes"}, {"daemon.linger": "0"}, {"daemon.linger": "soon"}, {"daemon.idle_exit": "-1m"}} {
		if _, _, err := lifecycleFrom(get(bad)); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
	if _, _, err := lifecycleFrom(func(string) (string, string, error) { return "", "", errors.New("x") }); err != nil {
		t.Errorf("no settings at all: %v", err)
	}
}

func TestLifecycleFlags(t *testing.T) {
	t.Parallel()
	cases := map[string]Lifecycle{
		"--mode attached":           {Attached, 0},
		"--mode linger --linger 2h": {Linger, 2 * time.Hour},
		"--linger 30s":              {Linger, 30 * time.Second},
		"--persist":                 {Persistent, 0},
		"--idle-exit 0":             {Persistent, 0},
		"--idle-exit 45m":           {Linger, 45 * time.Minute},
	}
	for in, want := range cases {
		f, _, err := splitFlags(strings.Fields(in))
		if err != nil || !f.lifeSet || f.life != want {
			t.Errorf("%s: %+v %v; want %+v", in, f.life, err, want)
		}
	}
	for _, bad := range []string{"--mode never", "--mode attached --linger 5m", "--linger 0", "--mode"} {
		if _, _, err := splitFlags(strings.Fields(bad)); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
	for _, l := range []Lifecycle{{Attached, 0}, {Linger, 90 * time.Second}, {Persistent, 0}} {
		f, _, err := splitFlags(l.Args())
		if err != nil || f.life != l {
			t.Errorf("Args round trip %+v: %+v %v", l, f.life, err)
		}
	}
}

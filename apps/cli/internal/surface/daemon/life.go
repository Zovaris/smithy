package daemon

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
)

// Mode is daemon.mode: how long a daemon a client starts lives.
type Mode string

const (
	// Attached exits when the last client closes (after AttachedGrace).
	Attached Mode = "attached"
	// Linger stays Linger after the last client closes, or until running work ends.
	Linger Mode = "linger"
	// Persistent runs until smithy stop.
	Persistent Mode = "persistent"
)

// AttachedGrace is how long an attached daemon waits after the last client closes, so a web
// reload or a TUI /connect switch does not end it.
const AttachedGrace = 10 * time.Second

// DefaultLinger is daemon.linger's default.
const DefaultLinger = 5 * time.Minute

// Lifecycle is when a daemon exits on its own: Linger is used only in Linger mode.
type Lifecycle struct {
	Mode   Mode
	Linger time.Duration
}

// DefaultLifecycle is linger 5m.
var DefaultLifecycle = Lifecycle{Mode: Linger, Linger: DefaultLinger}

// ParseMode reads daemon.mode.
func ParseMode(s string) (Mode, error) {
	switch m := Mode(strings.ToLower(strings.TrimSpace(s))); m {
	case Attached, Linger, Persistent:
		return m, nil
	}
	return "", fmt.Errorf("daemon.mode takes attached, linger or persistent (got %q)", s)
}

// ParseLinger reads daemon.linger: a positive duration like 30s, 5m or 2h (0 is attached).
func ParseLinger(s string) (time.Duration, error) {
	d, err := time.ParseDuration(strings.TrimSpace(s))
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("daemon.linger takes a positive duration like 5m or 2h; for none use daemon.mode attached (got %q)", s)
	}
	return d, nil
}

// LegacyIdle maps the deprecated daemon.idle_exit (or --idle-exit): a duration is linger, 0 or
// off is persistent.
func LegacyIdle(s string) (Lifecycle, error) {
	s = strings.TrimSpace(s)
	if s == "0" || s == "0s" || strings.EqualFold(s, "off") {
		return Lifecycle{Mode: Persistent}, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil || d < 0 {
		return Lifecycle{}, fmt.Errorf("daemon.idle_exit takes a duration like 30m, or 0/off (got %q)", s)
	}
	return Lifecycle{Mode: Linger, Linger: d}, nil
}

// ConfigLifecycle reads daemon.mode and daemon.linger. With neither set and the deprecated
// daemon.idle_exit set, it maps that and returns a warning naming the new keys.
func ConfigLifecycle() (Lifecycle, string, error) {
	return lifecycleFrom(config.Effective)
}

func lifecycleFrom(get func(string) (string, string, error)) (Lifecycle, string, error) {
	mode, msrc, merr := get("daemon.mode")
	lin, lsrc, lerr := get("daemon.linger")
	explicit := (merr == nil && msrc != "default") || (lerr == nil && lsrc != "default")
	if old, src, err := get("daemon.idle_exit"); !explicit && err == nil && src != "default" && old != "" {
		l, err := LegacyIdle(old)
		if err != nil {
			return Lifecycle{}, "", err
		}
		return l, fmt.Sprintf("daemon.idle_exit is deprecated: set daemon.mode (and daemon.linger) instead; read as %s", l), nil
	}
	l := DefaultLifecycle
	if merr == nil && mode != "" {
		m, err := ParseMode(mode)
		if err != nil {
			return Lifecycle{}, "", err
		}
		l.Mode = m
	}
	if lerr == nil && lin != "" {
		d, err := ParseLinger(lin)
		if err != nil {
			return Lifecycle{}, "", err
		}
		l.Linger = d
	}
	if l.Mode != Linger {
		l.Linger = 0
	}
	return l, "", nil
}

// Grace is how long after the last client closes the daemon may exit; 0 for persistent.
func (l Lifecycle) Grace() time.Duration {
	switch l.Mode {
	case Attached:
		return AttachedGrace
	case Linger:
		return l.Linger
	}
	return 0
}

// String is "attached", "linger 5m" or "persistent".
func (l Lifecycle) String() string {
	if l.Mode == Linger {
		return "linger " + ShortDur(l.Linger)
	}
	return string(l.Mode)
}

// Args are the daemon flags that start a daemon with this lifecycle.
func (l Lifecycle) Args() []string {
	if l.Mode == Linger {
		return []string{"--mode", string(l.Mode), "--linger", l.Linger.String()}
	}
	return []string{"--mode", string(l.Mode)}
}

// ExitAt is when a daemon with no client may exit: the later of the last client activity plus
// the grace and the end of its last work (plus the grace again in attached, so a reload right
// after the work ends still finds it). Zero for persistent.
func (l Lifecycle) ExitAt(seen, workEnd time.Time) time.Time {
	if l.Mode != Attached && l.Mode != Linger {
		return time.Time{}
	}
	at := seen.Add(l.Grace())
	end := workEnd
	if l.Mode == Attached && !workEnd.IsZero() {
		end = workEnd.Add(AttachedGrace)
	}
	if end.After(at) {
		return end
	}
	return at
}

// ShortDur is d without trailing zero units: 30m, 1h, 1h30m, 90s.
func ShortDur(d time.Duration) string {
	s := d.String()
	if strings.HasSuffix(s, "m0s") {
		s = strings.TrimSuffix(s, "0s")
	}
	if strings.HasSuffix(s, "h0m") {
		s = strings.TrimSuffix(s, "0m")
	}
	return s
}

func (sv *Server) touch() { sv.seen.Store(time.Now().UnixNano()) }

// Clients is how many event streams (TUI, web, attach) are open.
func (sv *Server) Clients() int { return int(sv.clients.Load()) }

// working reports running work: planning, a working session or Busy.
func (sv *Server) working() bool {
	if sv.planning.Load() || sv.SessionsWorking() {
		return true
	}
	return sv.Busy != nil && sv.Busy()
}

// exitAt is when this daemon exits on its own: zero while a client is connected, work runs or
// it is persistent.
func (sv *Server) exitAt(work bool) time.Time {
	if work || sv.clients.Load() > 0 {
		return time.Time{}
	}
	var end time.Time
	if n := sv.workEnd.Load(); n > 0 {
		end = time.Unix(0, n)
	}
	return sv.Life.ExitAt(time.Unix(0, sv.seen.Load()), end)
}

// WatchLife calls stop once no client is connected, no work runs and sv.Life's exit time has
// passed, checking every tick; a persistent daemon only waits for ctx. Only client activity (a
// stream closing, an API request) moves the exit time; work holds the exit until it ends.
func (sv *Server) WatchLife(ctx context.Context, tick time.Duration, stop func()) {
	if sv.Life.Mode != Attached && sv.Life.Mode != Linger {
		<-ctx.Done()
		return
	}
	t := time.NewTicker(tick)
	defer t.Stop()
	was := false
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		work := sv.working()
		if was && !work {
			sv.workEnd.Store(time.Now().UnixNano())
		}
		was = work
		if at := sv.exitAt(work); !at.IsZero() && !time.Now().Before(at) {
			stop()
			return
		}
	}
}

// Ensure returns the live daemon, or starts one; fresh is true when it was just started.
func Ensure(running func() *Info, start func() (*Info, error)) (i *Info, fresh bool, err error) {
	if i := running(); i != nil {
		return i, false, nil
	}
	i, err = start()
	if err != nil {
		return nil, false, err
	}
	if i == nil {
		return nil, false, errors.New("daemon started but wrote no daemon.json")
	}
	return i, true, nil
}

// identifiedAsSmithy reports whether i's pid is still the smithy daemon it records: alive, still
// the process that started then, and running a binary named smithy. A pid that fails any of
// these belongs to another program now, and must never be signaled. Where the OS gives no
// process name (Windows), a smithy hello answer at the recorded address stands in for it.
func identifiedAsSmithy(i *Info) bool {
	if !auto.Alive(i.PID) {
		return false
	}
	if i.PIDStart != "" && auto.ProcStart(i.PID) != i.PIDStart {
		return false
	}
	if name := procName(i.PID); name != "" {
		return strings.Contains(strings.ToLower(filepath.Base(name)), "smithy")
	}
	return runtime.GOOS == "windows" && answersAsSmithy(i.URL())
}

// IdentifiedAsSmithy is identifiedAsSmithy for other commands (smithy uninstall): true only when
// the recorded pid may be signaled as the smithy daemon.
func IdentifiedAsSmithy(i *Info) bool { return identifiedAsSmithy(i) }

// daemonStopGrace is how long `smithy stop` waits after SIGTERM before it kills the daemon.
const daemonStopGrace = 5 * time.Second

// Stop is `smithy stop`: it ends the local daemon and waits for it to exit, killing it only if it
// ignores SIGTERM for daemonStopGrace. A daemon.json whose pid is gone or belongs to another program is
// removed without signaling anything. With none recorded it says so and succeeds.
func Stop(w io.Writer) int {
	i, _ := ReadInfo()
	if i == nil {
		fmt.Fprintln(w, "smithy stop: no daemon running")
		return 0
	}
	if !auto.Alive(i.PID) {
		_ = os.Remove(InfoFile())
		fmt.Fprintf(w, "smithy stop: no daemon running (pid %d is gone; removed daemon.json)\n", i.PID)
		return 0
	}
	if !identifiedAsSmithy(i) {
		_ = os.Remove(InfoFile())
		fmt.Fprintf(w, "smithy stop: pid %d is not the recorded smithy daemon (the pid was reused by another program); not signaled; removed the stale daemon.json\n", i.PID)
		return 0
	}
	if err := terminate(i.PID); err != nil {
		fmt.Fprintf(w, "smithy stop: pid %d: %v\n", i.PID, err)
		return 1
	}
	if waitGone(i, daemonStopGrace) {
		fmt.Fprintf(w, "smithy daemon stopped (pid %d)\n", i.PID)
	} else {
		// Re-check identity before the kill: the pid may have been reused since the SIGTERM.
		if !identifiedAsSmithy(i) {
			fmt.Fprintf(w, "smithy stop: pid %d did not exit and is no longer the smithy daemon; not killed\n", i.PID)
			return 1
		}
		if err := killHard(i.PID); err != nil {
			fmt.Fprintf(w, "smithy stop: pid %d: %v\n", i.PID, err)
			return 1
		}
		if !waitGone(i, 2*time.Second) {
			fmt.Fprintf(w, "smithy stop: pid %d survived SIGKILL\n", i.PID)
			return 1
		}
		fmt.Fprintf(w, "smithy daemon killed (pid %d) after it ignored SIGTERM for %s\n", i.PID, daemonStopGrace)
	}
	if cur, _ := ReadInfo(); cur != nil && cur.PID == i.PID {
		_ = os.Remove(InfoFile())
	}
	return 0
}

// waitGone polls until i's pid has exited or wait has passed; it reports whether it exited.
func waitGone(i *Info, wait time.Duration) bool {
	deadline := time.Now().Add(wait)
	for auto.AliveAs(i.PID, i.PIDStart) {
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(50 * time.Millisecond)
	}
	return true
}

// StopUsage is the text for `smithy stop --help`.
const StopUsage = `usage: smithy stop
Stops the local background daemon (the one bare smithy starts, or smithy daemon started detached):
SIGTERM, then SIGKILL after 5s if it is still running. It signals only a process it can verify as
the recorded smithy daemon; a stale daemon.json is removed. Running workers keep going; the next
smithy starts a new daemon. With no daemon running it says so and exits 0.`

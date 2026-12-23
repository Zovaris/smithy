package stats

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/pool"
	"github.com/Zovaris/smithy/apps/cli/internal/data/auth"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/notify"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// System is the read-only health report of the System view: versions, paths, keys, notify and the
// account pool. smithy doctor and the settings live in the harness's own /doctor and /settings.
type System struct {
	Binary string
	Skills string
	Home   string
	Events string   // events.jsonl path and size
	Auth   []string // "<service> ****abcd"
	Notify []string // notify.Status lines (token masked)
	Pool   []pool.Row
	Err    []string
}

// Version is the binary's version, which the caller sets.
var Version = "dev"

// skillsVersion is the installed skills' VERSION, "" when unknown.
func skillsVersion() string {
	d := os.Getenv("SMITHY_SKILL_DIR")
	if d == "" {
		return ""
	}
	b, err := os.ReadFile(filepath.Join(d, "VERSION"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// LoadSystem reads the versions, paths, auth, notify state and pool.
func LoadSystem(now time.Time) System {
	s := System{Binary: Version, Skills: or(skillsVersion()), Home: layout.Home()}
	if l, err := auth.List(); err == nil {
		s.Auth = cleanAll(l)
	} else {
		s.Err = append(s.Err, "auth: "+text.Clean(err.Error()))
	}
	s.Notify = cleanAll(notify.Status())
	if rows, err := pool.Rows(now); err == nil {
		s.Pool = rows
	} else {
		s.Err = append(s.Err, "pool: "+text.Clean(err.Error()))
	}
	s.Events = events.File() + "  (none yet)"
	if fi, err := os.Stat(events.File()); err == nil {
		s.Events = fmt.Sprintf("%s  (%.1f KB)", events.File(), float64(fi.Size())/1024)
	}
	return s
}

func demoSystem() System {
	return System{
		Auth: []string{"github ****9f2c", "linear ****a41b"},
		Notify: []string{"token  ****x7Qa (/home/dev/.smithy/auth.json)", "chat 123456789", "kinds  pr_ready,blocked,stuck,decision,orchestrator_failed,serve_down,cap_reached,limited,spec_written,spec_failed",
			"state  on (smithy auto serve sends)", "last sent 2026-11-23 09:12"},
		Pool: []pool.Row{{Name: "work", Harness: "claude", Status: "ok", Resets: "-", Runs: 6, Cost: ptr(3.42)},
			{Name: "home", Harness: "claude", Status: "limited", Resets: "11-23 14:00", Runs: 9, Cost: ptr(5.10)},
			{Name: "codex", Harness: "codex", Status: "ok", Resets: "-", Runs: 2}},
		Binary: "0.15.0", Skills: "0.15.0", Home: "/home/dev/.smithy", Events: "/home/dev/.smithy/events.jsonl  (412.7 KB)",
	}
}

func ptr(f float64) *float64 { return &f }

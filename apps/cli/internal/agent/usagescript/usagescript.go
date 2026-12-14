// Package usagescript runs a user's own usage scripts: a file in ~/.smithy/usage/ that prints one
// small JSON report of a provider's plan windows (5-hour, weekly, monthly…) and today's spend, for
// agents whose limits smithy cannot read itself. A script is run as the user with an argv (never a
// shell line), a timeout and a capped output; the one API key it may see is its bound provider's,
// in its environment only, and that key is struck out of everything the script says back.
// docs/usage-scripts.md is the contract.
package usagescript

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/Zovaris/smithy/apps/cli/internal/x/lazyre"
)

const (
	maxOutput  = 256 << 10
	maxWindows = 8
	maxLabel   = 40
	struck     = "[key]"
)

// Window is one usage window a script reported: Used is the share used, 0 to 1.
type Window struct {
	ID       string
	Label    string
	Minutes  int
	Used     float64
	ResetsAt int64
}

// Report is one run's answer. SpendToday is nil when the script gave none.
type Report struct {
	Windows    []Window
	SpendToday *float64
}

// WindowID names a window by its length: five_hour, seven_day, month, else "<n>m".
func WindowID(minutes int) string {
	switch {
	case minutes == 300:
		return "five_hour"
	case minutes == 7*24*60:
		return "seven_day"
	case minutes >= 28*24*60 && minutes <= 31*24*60:
		return "month"
	}
	return fmt.Sprintf("%dm", minutes)
}

var (
	idRe   = lazyre.Lazy(`^[a-z0-9][a-z0-9_-]{0,31}$`)
	nameRe = lazyre.Lazy(`^[a-z0-9][a-z0-9_-]*$`)
	known  = map[string]int{"five_hour": 300, "seven_day": 7 * 24 * 60}
)

// Parse reads a script's stdout. A window needs "used" and an "id" or "minutes"; with "limit" the
// two are amounts (used/limit), without it "used" is the share itself. Anything that is not a
// number smithy can show is an error, never a guess.
func Parse(b []byte) (Report, error) {
	var in struct {
		Windows *[]struct {
			ID       string          `json:"id"`
			Label    string          `json:"label"`
			Minutes  int             `json:"minutes"`
			Used     *float64        `json:"used"`
			Limit    *float64        `json:"limit"`
			ResetsAt json.RawMessage `json:"resets_at"`
		} `json:"windows"`
		Spend *struct {
			Today *float64 `json:"today"`
		} `json:"spend"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(b), &in); err != nil {
		return Report{}, fmt.Errorf("stdout is not the JSON report: %w", err)
	}
	var r Report
	if in.Spend != nil && in.Spend.Today != nil {
		if *in.Spend.Today < 0 {
			return Report{}, errors.New("spend.today is negative")
		}
		r.SpendToday = in.Spend.Today
	}
	if in.Windows == nil && r.SpendToday == nil {
		return Report{}, errors.New("the report has no windows and no spend")
	}
	if in.Windows == nil {
		return r, nil
	}
	if len(*in.Windows) > maxWindows {
		return Report{}, fmt.Errorf("%d windows; at most %d", len(*in.Windows), maxWindows)
	}
	for i, w := range *in.Windows {
		bad := func(why string) (Report, error) { return Report{}, fmt.Errorf("window %d: %s", i+1, why) }
		out := Window{ID: w.ID, Label: label(w.Label), Minutes: w.Minutes}
		switch {
		case w.Minutes < 0:
			return bad("minutes is negative")
		case out.ID == "" && w.Minutes == 0:
			return bad("needs an id or minutes")
		case out.ID == "":
			out.ID = WindowID(w.Minutes)
		case !idRe.MatchString(out.ID):
			return bad("id must be lower-case letters, digits, _ or -")
		case w.Minutes == 0:
			out.Minutes = known[out.ID]
		}
		switch {
		case w.Used == nil:
			return bad("needs used")
		case *w.Used < 0:
			return bad("used is negative")
		case w.Limit != nil && *w.Limit <= 0:
			return bad("limit must be over 0")
		case w.Limit != nil:
			out.Used = min(1, *w.Used / *w.Limit)
		case *w.Used > 1:
			return bad("used is a share from 0 to 1 unless limit is given")
		default:
			out.Used = *w.Used
		}
		if len(w.ResetsAt) > 0 && string(w.ResetsAt) != "null" {
			at, err := resetTime(w.ResetsAt)
			if err != nil {
				return bad(err.Error())
			}
			out.ResetsAt = at
		}
		r.Windows = append(r.Windows, out)
	}
	return r, nil
}

// resetTime is resets_at as Unix seconds or an RFC 3339 time.
func resetTime(raw json.RawMessage) (int64, error) {
	var n float64
	if json.Unmarshal(raw, &n) == nil && n >= 0 {
		return int64(n), nil
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			return t.Unix(), nil
		}
	}
	return 0, errors.New("resets_at must be Unix seconds or an RFC 3339 time")
}

func label(s string) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s))
	if r := []rune(s); len(r) > maxLabel {
		s = string(r[:maxLabel])
	}
	return s
}

// Script is one file of the usage folder and the argv that runs it. Err says why it cannot run
// (its interpreter is not installed).
type Script struct {
	Name string
	Path string
	Argv []string
	Err  string
}

// runners is the interpreter tried for each extension, first found wins; a file with any other
// name runs itself when it is executable.
var runners = map[string][]string{
	".sh": {"sh"}, ".bash": {"bash"}, ".zsh": {"zsh"}, ".py": {"python3", "python"}, ".rb": {"ruby"},
	".js": {"node", "bun"}, ".mjs": {"node", "bun"}, ".ts": {"bun", "deno"}, ".ps1": {"pwsh", "powershell"},
}

// CodexBarExt marks a CodexBar custom provider script (defineProvider…), run through the adapter.
const CodexBarExt = ".codexbar.js"

// List is the scripts of dir, by name: the file's name up to its first dot. look finds an
// interpreter (exec.LookPath); adapter is the CodexBar adapter's path.
func List(dir string, look func(string) (string, error), adapter string) []Script {
	es, _ := os.ReadDir(dir)
	var out []Script
	seen := map[string]bool{}
	for _, e := range es {
		file := e.Name()
		name, _, _ := strings.Cut(file, ".")
		p := filepath.Join(dir, file)
		st, err := os.Stat(p)
		if err != nil || !st.Mode().IsRegular() || !nameRe.MatchString(name) || seen[name] {
			continue
		}
		s := Script{Name: name, Path: p}
		ext := filepath.Ext(file)
		bins, pre := runners[ext], []string(nil)
		if strings.HasSuffix(file, CodexBarExt) {
			bins, pre = []string{"node", "bun"}, []string{adapter}
		}
		switch {
		case bins != nil:
			s.Err = strings.Join(bins, " or ") + " is not installed"
			for _, b := range bins {
				if bin, err := look(b); err == nil {
					s.Argv, s.Err = append(append([]string{bin}, pre...), p), ""
					break
				}
			}
		case st.Mode()&0o111 != 0 && (ext == "" || ext == ".exe"):
			s.Argv = []string{p}
		default:
			continue
		}
		seen[name] = true
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b Script) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// Bind is the provider a script is bound to: its name, base URL and stored key, the only key the
// script is given. The zero Bind gives none. Env is the environment to start from (nil: this
// process's).
type Bind struct {
	Provider, BaseURL, Key string
	Env                    []string
}

var bound = []string{"SMITHY_API_KEY", "SMITHY_PROVIDER", "SMITHY_BASE_URL"}

func (b Bind) env() []string {
	base := b.Env
	if base == nil {
		base = os.Environ()
	}
	var env []string
	for _, kv := range base {
		if k, _, _ := strings.Cut(kv, "="); !slices.Contains(bound, k) {
			env = append(env, kv)
		}
	}
	if b.Provider != "" {
		env = append(env, "SMITHY_PROVIDER="+b.Provider, "SMITHY_BASE_URL="+b.BaseURL)
		if b.Key != "" {
			env = append(env, "SMITHY_API_KEY="+b.Key)
		}
	}
	return env
}

// strike takes the key out of text a script produced.
func (b Bind) strike(s string) string {
	if len(b.Key) < 4 {
		return s
	}
	return strings.ReplaceAll(s, b.Key, struck)
}

// Run runs s once and parses its report. The script gets b's key in SMITHY_API_KEY (with
// SMITHY_PROVIDER and SMITHY_BASE_URL) and no other smithy key; its stderr goes to log line by
// line. It is stopped at timeout. The key never appears in the log, the report or the error.
func Run(ctx context.Context, s Script, b Bind, timeout time.Duration, log func(string)) (Report, error) {
	if s.Err != "" {
		return Report{}, errors.New(s.Err)
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, s.Argv[0], s.Argv[1:]...)
	cmd.Env = b.env()
	cmd.Dir = filepath.Dir(s.Path)
	cmd.WaitDelay = time.Second
	// The output goes through writers, not pipes read here, so Wait's own deadline (WaitDelay)
	// ends a run whose child kept the pipes open after the script was stopped.
	out := &capped{stop: cancel}
	said := &lines{emit: func(t string) {
		if log != nil {
			log("usage script " + s.Name + ": " + b.strike(t))
		}
	}}
	cmd.Stdout, cmd.Stderr = out, said
	if err := cmd.Start(); err != nil {
		return Report{}, errors.New(b.strike(err.Error()))
	}
	werr := cmd.Wait()
	said.flush()
	switch {
	case out.over:
		return Report{}, fmt.Errorf("too much output (over %d KB)", maxOutput>>10)
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return Report{}, fmt.Errorf("timed out after %s", timeout)
	case werr != nil:
		if said.last == "" {
			return Report{}, errors.New(b.strike(werr.Error()))
		}
		return Report{}, errors.New(b.strike(said.last))
	}
	r, err := Parse([]byte(b.strike(out.b.String())))
	if err != nil {
		return Report{}, errors.New(b.strike(err.Error()))
	}
	return r, nil
}

// capped keeps a script's stdout up to maxOutput and stops the script past it.
type capped struct {
	b    bytes.Buffer
	over bool
	stop func()
}

func (c *capped) Write(p []byte) (int, error) {
	if c.b.Len()+len(p) > maxOutput {
		c.over = true
		c.stop()
		return 0, errors.New("too much output")
	}
	return c.b.Write(p)
}

// lines hands a script's stderr on line by line (whole lines, so a key split across two writes
// is still struck out) and keeps the last one for the error.
type lines struct {
	buf  []byte
	n    int
	last string
	emit func(string)
}

func (l *lines) Write(p []byte) (int, error) {
	if l.n += len(p); l.n > maxOutput {
		return len(p), nil
	}
	l.buf = append(l.buf, p...)
	for {
		i := bytes.IndexByte(l.buf, '\n')
		if i < 0 {
			return len(p), nil
		}
		l.line(string(l.buf[:i]))
		l.buf = l.buf[i+1:]
	}
}

func (l *lines) flush() {
	l.line(string(l.buf))
	l.buf = nil
}

func (l *lines) line(t string) {
	if t = strings.TrimSpace(t); t != "" {
		l.last = t
		l.emit(t)
	}
}

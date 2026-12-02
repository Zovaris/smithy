// Package usage reads the token use and cost an agent CLI reports for one headless run and keeps
// it in a `<log>.usage.json` sidecar next to the run's log. Only what the CLI reports is kept:
// an unknown cost stays nil and shows as "-", never an estimate.
package usage

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Usage is the token use of one run (or a sum of runs) and its cost in USD when known.
type Usage struct {
	Input               int64      `json:"input_tokens"`
	Output              int64      `json:"output_tokens"`
	CacheRead           int64      `json:"cache_read_tokens"`
	CacheWrite          int64      `json:"cache_write_tokens"`
	CacheReadKnown      bool       `json:"cache_read_known,omitempty"`
	CacheReadIncomplete bool       `json:"cache_read_incomplete,omitempty"`
	CacheExpiryMinimum  bool       `json:"cache_expiry_minimum,omitempty"`
	CacheExpiresAt      *time.Time `json:"cache_expires_at,omitempty"`
	CostUSD             *float64   `json:"cost_usd,omitempty"`
	// Context is the prompt size of the run's last model call (input and cache): the context in
	// use. A multi-step turn's totals sum every call's prompt, so they overstate it. 0 when unknown.
	Context int64 `json:"context_tokens,omitempty"`
}

// CacheHitRate reports the percentage of input served from cache when measured.
func (u Usage) CacheHitRate() (float64, bool) {
	input := u.Input + u.CacheRead + u.CacheWrite
	if input <= 0 || u.CacheReadIncomplete || (!u.CacheReadKnown && u.CacheRead == 0) {
		return 0, false
	}
	return 100 * float64(u.CacheRead) / float64(input), true
}

// Add sums two usages; the cost is the sum of the known costs, nil when neither is known.
func (u Usage) Add(o Usage) Usage {
	s := Usage{Input: u.Input + o.Input, Output: u.Output + o.Output, CacheRead: u.CacheRead + o.CacheRead, CacheWrite: u.CacheWrite + o.CacheWrite}
	_, leftKnown := u.CacheHitRate()
	_, rightKnown := o.CacheHitRate()
	s.CacheReadKnown = leftKnown || rightKnown
	s.CacheReadIncomplete = (u.Input+u.CacheRead+u.CacheWrite > 0 && !leftKnown) ||
		(o.Input+o.CacheRead+o.CacheWrite > 0 && !rightKnown)
	s.Context = o.Context
	if s.Context == 0 {
		s.Context = u.Context
	}
	s.CacheExpiresAt, s.CacheExpiryMinimum = o.CacheExpiresAt, o.CacheExpiryMinimum
	if o.Input+o.CacheRead+o.CacheWrite == 0 {
		s.CacheExpiresAt, s.CacheExpiryMinimum = u.CacheExpiresAt, u.CacheExpiryMinimum
	}
	if u.CostUSD != nil || o.CostUSD != nil {
		c := 0.0
		for _, p := range []*float64{u.CostUSD, o.CostUSD} {
			if p != nil {
				c += *p
			}
		}
		s.CostUSD = &c
	}
	return s
}

// String is a one-line summary for logs and detail panes.
func (u Usage) String() string {
	return fmt.Sprintf("in %d, out %d, cache read %d, cache write %d, cost %s", u.Input, u.Output, u.CacheRead, u.CacheWrite, Cost(u.CostUSD))
}

// Cost formats a cost: "-" when unknown.
func Cost(c *float64) string {
	if c == nil {
		return "-"
	}
	return fmt.Sprintf("$%.2f", *c)
}

// FromClaude parses the result object `claude -p --output-format json` prints when it ends:
// usage.{input_tokens, output_tokens, cache_read_input_tokens, cache_creation_input_tokens}
// and total_cost_usd. text is the run's final answer (the `result` field).
func FromClaude(line []byte) (u Usage, text string, ok bool) {
	var r struct {
		Type    string            `json:"type"`
		Subtype string            `json:"subtype"`
		IsError bool              `json:"is_error"`
		Errors  []json.RawMessage `json:"errors"`
		Result  string            `json:"result"`
		Cost    *float64          `json:"total_cost_usd"`
		Usage   *struct {
			Input      int64  `json:"input_tokens"`
			Output     int64  `json:"output_tokens"`
			CacheRead  *int64 `json:"cache_read_input_tokens"`
			CacheWrite int64  `json:"cache_creation_input_tokens"`
		} `json:"usage"`
	}
	line = bytes.TrimSpace(line)
	if len(line) == 0 || line[0] != '{' || json.Unmarshal(line, &r) != nil || r.Type != "result" || r.Usage == nil {
		return u, "", false
	}
	text = r.Result
	if strings.TrimSpace(text) == "" && (r.IsError || (r.Subtype != "" && r.Subtype != "success")) {
		text = "error: " + r.Subtype
		if r.Subtype == "" {
			text = "error"
		}
		if len(r.Errors) > 0 {
			var s string
			if json.Unmarshal(r.Errors[0], &s) != nil {
				s = string(r.Errors[0])
			}
			if s = strings.TrimSpace(strings.SplitN(s, "\n", 2)[0]); s != "" {
				text += ": " + s
			}
		}
	}
	u = Usage{Input: r.Usage.Input, Output: r.Usage.Output, CacheWrite: r.Usage.CacheWrite, CostUSD: r.Cost}
	if r.Usage.CacheRead != nil && *r.Usage.CacheRead >= 0 {
		u.CacheRead = *r.Usage.CacheRead
		u.CacheReadKnown = true
	}
	return u, text, true
}

// writeAtomic replaces file through a temp file and a rename, so a reader never sees half a log.
func writeAtomic(file string, b []byte) error {
	f, err := os.CreateTemp(filepath.Dir(file), filepath.Base(file)+".tmp*")
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		_ = os.Chmod(f.Name(), 0o600)
		err = os.Rename(f.Name(), file)
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}

// Sidecar is the usage file of a log.
func Sidecar(log string) string { return log + ".usage.json" }

// Finish turns a claude json run's log back into text: the last result line becomes its
// `result` text, so the log reads as it did with text output, and the usage goes to the
// sidecar. ok is false (and nothing changes) when the log has no result line.
func Finish(log string) (Usage, bool) {
	b, err := os.ReadFile(log)
	if err != nil {
		return Usage{}, false
	}
	lines := strings.Split(string(b), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		u, text, ok := FromClaude([]byte(lines[i]))
		if !ok {
			continue
		}
		lines[i] = strings.TrimRight(text, "\n")
		out := strings.Join(lines, "\n")
		if !strings.HasSuffix(out, "\n") {
			out += "\n"
		}
		if err := writeAtomic(log, []byte(out)); err != nil {
			return Usage{}, false
		}
		j, _ := json.Marshal(u)
		if writeAtomic(Sidecar(log), append(j, '\n')) != nil {
			return u, false
		}
		return u, true
	}
	return Usage{}, false
}

// Write saves u as log's sidecar (for CLIs whose usage smithy collects itself, such as ACP agents).
func Write(log string, u Usage) error {
	j, err := json.Marshal(u)
	if err != nil {
		return err
	}
	return writeAtomic(Sidecar(log), append(j, '\n'))
}

// Read loads a log's sidecar; ok is false when there is none.
func Read(log string) (Usage, bool) {
	var u Usage
	b, err := os.ReadFile(Sidecar(log))
	if err != nil || json.Unmarshal(b, &u) != nil {
		return Usage{}, false
	}
	return u, true
}

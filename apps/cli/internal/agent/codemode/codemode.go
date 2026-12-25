// Package codemode lets the API loop's model write one short JavaScript program instead of many
// tool calls. The program runs in QuickJS compiled to WebAssembly (fastschema/qjs on wazero, no
// cgo) with a memory cap, a time cap, no filesystem and no network: its only way out is the
// `tools` object, one function per tool the loop already offers, and every call still goes
// through that tool's permission check. Off by default (setting agent.code_mode).
package codemode

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/fastschema/qjs"
	"github.com/tetratelabs/wazero/experimental"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// ToolName is the tool the model calls with its program.
const ToolName = "run_code"

const (
	defaultMemory = 64 << 20
	defaultTime   = 30 * time.Second
	maxOutput     = 50 << 10
)

// Limits cap one program run; zero values take the defaults (64 MB, 30 s).
type Limits struct {
	Memory int
	Time   time.Duration
}

// Wrap returns tools plus run_code, whose program reaches tools only through their Permit and Call.
func Wrap(tools apiloop.Tools, l Limits) apiloop.Tools {
	if l.Memory <= 0 {
		l.Memory = defaultMemory
	}
	if l.Time <= 0 {
		l.Time = defaultTime
	}
	return &wrapped{inner: tools, lim: l}
}

type wrapped struct {
	inner apiloop.Tools
	lim   Limits
}

func (w *wrapped) Specs() []apiloop.ToolSpec {
	specs := append([]apiloop.ToolSpec(nil), w.inner.Specs()...)
	return append(specs, apiloop.ToolSpec{
		Name:        ToolName,
		Description: describe(w.inner.Specs()),
		Schema:      json.RawMessage(`{"type":"object","properties":{"code":{"type":"string","description":"JavaScript program; its last expression is the result"}},"required":["code"]}`),
	})
}

func (w *wrapped) Permit(ctx context.Context, c apiloop.ToolCall) (bool, string) {
	if c.Name == ToolName {
		return true, ""
	}
	return w.inner.Permit(ctx, c)
}

func (w *wrapped) Call(ctx context.Context, c apiloop.ToolCall) (string, error) {
	if c.Name != ToolName {
		return w.inner.Call(ctx, c)
	}
	var a struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(c.Args, &a); err != nil || strings.TrimSpace(a.Code) == "" {
		return "", errors.New("run_code needs {\"code\": \"<program>\"}")
	}
	return w.exec(ctx, a.Code)
}

func describe(specs []apiloop.ToolSpec) string {
	var b strings.Builder
	b.WriteString("Run a short JavaScript program instead of many tool calls. No filesystem, network or timers; " +
		"console.log is captured. Calls are synchronous and return parsed JSON (or the text); a failed call throws. " +
		"The last expression is the result. Available:\n")
	for _, s := range specs {
		fmt.Fprintf(&b, "- tools.%s: %s\n", Signature(s.Name, s.Schema), text.FirstLine(s.Description))
	}
	return b.String()
}

type schema struct {
	Type       any                `json:"type"`
	Properties map[string]*schema `json:"properties"`
	Required   []string           `json:"required"`
	Items      *schema            `json:"items"`
	Enum       []any              `json:"enum"`
	Default    any                `json:"default"`
}

func tsType(raw json.RawMessage) string {
	var s schema
	if len(raw) == 0 || json.Unmarshal(raw, &s) != nil {
		return "object"
	}
	return s.ts(0)
}

func (s *schema) ts(depth int) string {
	if s == nil || depth > 4 {
		return "any"
	}
	if len(s.Enum) > 0 {
		var vs []string
		for _, e := range s.Enum {
			b, _ := json.Marshal(e)
			vs = append(vs, string(b))
		}
		return strings.Join(vs, " | ")
	}
	t, _ := s.Type.(string)
	switch t {
	case "string":
		return "string"
	case "integer", "number":
		return "number"
	case "boolean":
		return "boolean"
	case "array":
		return s.Items.ts(depth+1) + "[]"
	case "object", "":
		if len(s.Properties) == 0 {
			return "object"
		}
		req := map[string]bool{}
		for _, r := range s.Required {
			req[r] = true
		}
		names := make([]string, 0, len(s.Properties))
		for n := range s.Properties {
			names = append(names, n)
		}
		sort.Strings(names)
		var fs []string
		for _, n := range names {
			opt := "?"
			if req[n] {
				opt = ""
			}
			fs = append(fs, n+opt+": "+s.Properties[n].ts(depth+1))
		}
		return "{ " + strings.Join(fs, "; ") + " }"
	}
	return "any"
}

// The QuickJS build mounts a host folder as "/"; exec gives it an empty read-only temp dir.
// prelude builds the tools object over the one host function, then removes every other way out.
const prelude = `(() => {
  const call = globalThis.__smithy_call;
  delete globalThis.__smithy_call;
  const names = JSON.parse(__smithy_names);
  delete globalThis.__smithy_names;
  const tools = {};
  for (const n of names) {
    tools[n] = (args) => {
      const out = call(n, JSON.stringify(args === undefined ? {} : args));
      try { return JSON.parse(out); } catch (_) { return out; }
    };
  }
  // A name that is no tool is called all the same, so the answer can say which one is close.
  const any = new Proxy(Object.freeze(tools), {
    get: (t, n) => (n in t || typeof n !== "string" || n === "then" || n === "toJSON" ? t[n] : () => call(n, "{}")),
  });
  Object.defineProperty(globalThis, "tools", { value: any, enumerable: true });
  for (const k of ["std", "os", "bjson", "setTimeout", "clearTimeout", "setInterval", "clearInterval", "fetch", "require"]) {
    try { delete globalThis[k]; } catch (_) {}
  }
})();`

func (w *wrapped) exec(ctx context.Context, code string) (out string, err error) {
	compileEngine()
	ctx, cancel := context.WithTimeoutCause(ctx, w.lim.Time, errTime)
	defer cancel()
	var logs bytes.Buffer
	var did ran
	rt, done, err := sandbox(ctx, w.lim, &logs)
	if err != nil {
		return "", err
	}
	defer done()
	defer func() {
		if r := recover(); r != nil {
			out, err = logs.String(), stopped(ctx, fmt.Errorf("%v", r), false, code, did, logs.String())
		}
		func() {
			defer func() { _ = recover() }()
			rt.Close()
		}()
	}()
	jc := rt.Context()
	names := []string{}
	specs := w.inner.Specs()
	offered := map[string]json.RawMessage{}
	for _, s := range specs {
		names = append(names, s.Name)
		offered[s.Name] = s.Schema
	}
	nb, _ := json.Marshal(names)
	jc.Global().SetPropertyStr("__smithy_names", jc.NewString(string(nb)))
	jc.SetFunc("__smithy_call", func(this *qjs.This) (*qjs.Value, error) {
		args := this.Args()
		if len(args) < 2 {
			return nil, errors.New("tool call needs a name and arguments")
		}
		c := apiloop.ToolCall{Name: args[0].String(), Args: json.RawMessage(args[1].String())}
		input, ok := offered[c.Name]
		if !ok {
			return nil, noSuch(c.Name, specs)
		}
		sink := apiloop.SinkFrom(ctx)
		if ok, why := w.inner.Permit(ctx, c); !ok {
			if sink != nil {
				sink.Permission(c, false, why)
			}
			return nil, fmt.Errorf("permission denied for %s: %s", c.Name, why)
		}
		res, err := w.inner.Call(ctx, c)
		if sink != nil {
			r := apiloop.ToolResult{ID: c.ID, Name: c.Name, Output: res}
			if err != nil {
				r.Output, r.IsError = err.Error(), true
			}
			sink.Tool(c, r)
		}
		if err != nil {
			var a map[string]any
			_ = json.Unmarshal(c.Args, &a)
			if why := Misfit(input, a); why != "" {
				err = fmt.Errorf("%w (%s: tools.%s)", err, why, Signature(c.Name, input))
			}
			return nil, err
		}
		did.add(c.Name)
		return this.Context().NewString(res), nil
	})
	pv, err := rt.Eval("prelude.js", qjs.Code(prelude))
	if err != nil {
		return "", fmt.Errorf("code mode setup: %w", err)
	}
	pv.Free()
	v, fn, err := evalStep(rt, code)
	if err != nil {
		return logs.String(), stopped(ctx, err, fn, code, did, logs.String())
	}
	defer v.Free()
	res := v.String()
	if !fn && !v.IsUndefined() { // a function's result is text already
		if s, jerr := stringify(rt, v); jerr == nil && s != "" {
			res = s
		}
	}
	if logs.Len() > 0 {
		res = logs.String() + "\nresult: " + res
	}
	if len(res) > maxOutput {
		res = fmt.Sprintf("%s\n[output truncated: %d of %d KB; return only what you need]", res[:maxOutput], maxOutput>>10, len(res)>>10)
	}
	return res, nil
}

var errTime = errors.New("time limit reached")

// sandbox starts a QuickJS runtime under l's memory cap whose "/" is an empty read-only temp dir
// and whose console writes to logs; done removes that dir.
var engine sync.Once

// compileEngine compiles QuickJS once per process before any program's time limit starts: the
// compile takes seconds (far longer under the race detector) and is not the program's time. It
// goes through sandbox because qjs keeps the first runtime's options for every later one.
func compileEngine() {
	engine.Do(func() {
		if rt, done, err := sandbox(context.Background(), Limits{Memory: defaultMemory}, &bytes.Buffer{}); err == nil {
			rt.Close()
			done()
		}
	})
}

func sandbox(ctx context.Context, l Limits, logs *bytes.Buffer) (*qjs.Runtime, func(), error) {
	jail, err := os.MkdirTemp("", "smithy-codemode-")
	if err != nil {
		return nil, nil, err
	}
	done := func() { os.RemoveAll(jail) }
	if err := os.Chmod(jail, 0o500); err != nil {
		done()
		return nil, nil, err
	}
	rt, err := qjs.New(qjs.Option{
		CWD:                jail,
		Context:            experimental.WithMemoryAllocator(ctx, capAlloc(l.Memory)),
		CloseOnContextDone: true,
		MemoryLimit:        l.Memory,
		Stdout:             &capped{b: logs},
		Stderr:             &capped{b: logs},
	})
	if err != nil {
		done()
		return nil, nil, limitErr(ctx, err)
	}
	return rt, done, nil
}

// capAlloc backs the WebAssembly memory and refuses to grow it past max bytes: QuickJS's own
// limit misses ArrayBuffer storage, so this is the cap that holds. A refused grow is an
// out-of-memory error inside the program.
type capAlloc int

func (c capAlloc) Allocate(capacity, max uint64) experimental.LinearMemory {
	return &linear{buf: make([]byte, 0, capacity), max: min(max, uint64(c))} //nolint:gosec // c is a positive byte cap
}

type linear struct {
	buf []byte
	max uint64
}

func (l *linear) Reallocate(size uint64) []byte {
	if size > l.max {
		return nil
	}
	if size > uint64(cap(l.buf)) {
		nb := make([]byte, size, size+size/4)
		copy(nb, l.buf)
		l.buf = nb
	}
	l.buf = l.buf[:size]
	return l.buf
}

func (l *linear) Free() { l.buf = nil }

func limitErr(ctx context.Context, err error) error {
	if c := context.Cause(ctx); c != nil {
		return fmt.Errorf("code mode: %w", c)
	}
	return fmt.Errorf("code mode: %w", err)
}

// maxTail is how much of what a program printed its error tells.
const maxTail = 2 << 10

// stopped is the error of a program that did not end: what went wrong and in which line, what it printed, and the
// calls that already ran, so the next program does not do them again.
func stopped(ctx context.Context, err error, fn bool, code string, did ran, logs string) error {
	if context.Cause(ctx) == nil {
		err = jsErr(err, fn, code)
	}
	err = limitErr(ctx, err)
	if len(did) > 0 {
		err = fmt.Errorf("%w\nAlready ran, so do not do it again: %s", err, did)
	}
	if logs = strings.TrimSpace(logs); logs != "" {
		if len(logs) > maxTail {
			logs = "…" + strings.ToValidUTF8(logs[len(logs)-maxTail:], "")
		}
		err = fmt.Errorf("%w\nIt printed: %s", err, logs)
	}
	return err
}

type capped struct{ b *bytes.Buffer }

func (c *capped) Write(p []byte) (int, error) {
	if room := maxOutput - c.b.Len(); room > 0 {
		if len(p) > room {
			c.b.Write(p[:room])
		} else {
			c.b.Write(p)
		}
	}
	return len(p), nil
}

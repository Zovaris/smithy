// Package apiloop is smithy's own agent loop for `smithy agent --backend api`: it sends the
// conversation to a provider, runs the tool calls the model asks for (each through a permission
// check), feeds the results back and repeats until the model ends its turn. Providers (the
// clients in aihost) stream text and report token usage; the loop retries 429 and 5xx
// answers with backoff and prices the usage. It never sees or logs a key: providers are built
// with one already.
package apiloop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

const (
	RoleUser      = "user"
	RoleAssistant = "assistant"
)

const (
	StopEnd   = "end_turn"
	StopTool  = "tool_use"
	StopLimit = "max_tokens"
)

// ToolCall is one tool the model asked to run, with its JSON arguments.
type ToolCall struct {
	ID   string          `json:"id"`
	Name string          `json:"name"`
	Args json.RawMessage `json:"args,omitempty"`
}

// ToolResult answers the ToolCall with the same ID.
type ToolResult struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Output  string `json:"output"`
	IsError bool   `json:"is_error,omitempty"`
}

// Part is one piece of a message: text, a tool call or a tool result.
type Part struct {
	Text       string      `json:"text,omitempty"`
	ToolCall   *ToolCall   `json:"tool_call,omitempty"`
	ToolResult *ToolResult `json:"tool_result,omitempty"`
}

// Message is one turn of the conversation.
type Message struct {
	Role  string `json:"role"`
	Parts []Part `json:"parts"`
}

// UserText is a user message holding only text.
func UserText(s string) Message { return Message{Role: RoleUser, Parts: []Part{{Text: s}}} }

// ToolSpec describes a tool to the model; Schema is its arguments' JSON schema.
type ToolSpec struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Schema      json.RawMessage `json:"schema,omitempty"`
}

// Request is one call to a provider.
type Request struct {
	Model     string
	System    string
	Messages  []Message
	Tools     []ToolSpec
	MaxTokens int
}

// Reply is a provider's answer to one Request. Usage.CostUSD is set only when the provider
// reports the cost itself.
type Reply struct {
	Parts []Part
	Stop  string
	Usage usage.Usage
}

// Provider streams one model reply; onText gets the text as it arrives.
type Provider interface {
	Stream(ctx context.Context, r Request, onText func(string)) (Reply, error)
}

// StatusError is a provider's HTTP error; 429 and 5xx are retried.
type StatusError struct {
	Code       int
	RetryAfter time.Duration
	Err        error
}

func (e *StatusError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("HTTP %d: %v", e.Code, e.Err)
	}
	return fmt.Sprintf("HTTP %d", e.Code)
}

func (e *StatusError) Unwrap() error { return e.Err }

// Retryable reports whether err is a rate limit or a server error.
func Retryable(err error) bool {
	var se *StatusError
	return errors.As(err, &se) && (se.Code == 429 || se.Code >= 500)
}

// Tools are the tools the loop may run. Permit decides each call first (a rejected call is
// answered with an error result and reported as a permission); Call runs it.
type Tools interface {
	Specs() []ToolSpec
	Permit(ctx context.Context, c ToolCall) (bool, string)
	Call(ctx context.Context, c ToolCall) (string, error)
}

// Sink receives what the loop does: streamed text, finished tool calls, permission verdicts and
// each reply's priced usage.
type Sink interface {
	Text(t string)
	Tool(c ToolCall, r ToolResult)
	Permission(c ToolCall, allowed bool, why string)
	Usage(u usage.Usage)
}

// Options tune a run: Provider names the provider for pricing, MaxTurns caps the replies
// (default 50), MaxElapsed caps the wall-clock time (0: none) and Retries the retries per reply
// on 429/5xx (default 5). Compact lets the loop summarize its history when the last prompt
// reached CompactPercent of Window (default 80; Window 0: no such check) and when the provider
// says the prompt is too long.
type Options struct {
	Provider   string
	MaxTurns   int
	MaxElapsed time.Duration
	Compact    bool
	NoForget   bool
	Window     int
	// CompactPercent is the share of Window, 1 to 99, at which the loop compacts; 0 means 80.
	CompactPercent int
	Retries        int
	Sleep          func(ctx context.Context, d time.Duration) error
	Now            func() time.Time
}

// Result is how a run ended.
type Result struct {
	Stop     string
	Turns    int
	Usage    usage.Usage
	Messages []Message
}

// ErrMaxTurns means the model was still calling tools after Options.MaxTurns replies.
var ErrMaxTurns = errors.New("stopped: too many turns")

// ErrMaxElapsed means the run hit Options.MaxElapsed.
var ErrMaxElapsed = errors.New("stopped: time limit reached")

// Backoff is the wait before retry n (0-based): exponential from 1s with jitter, at most 60s.
func Backoff(n int) time.Duration {
	d := time.Second << min(n, 6)
	d = d/2 + time.Duration(rand.Int64N(int64(d/2)+1))
	return min(d, 60*time.Second)
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// Run drives the conversation in req until the model ends its turn. tools may be nil.
func Run(ctx context.Context, p Provider, req Request, tools Tools, sink Sink, o Options) (Result, error) {
	if o.MaxTurns <= 0 {
		o.MaxTurns = 50
	}
	if o.Retries <= 0 {
		o.Retries = 5
	}
	if o.Sleep == nil {
		o.Sleep = sleepCtx
	}
	if tools != nil {
		req.Tools = tools.Specs()
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	start := o.Now()
	if tools != nil && !o.NoForget {
		req.Tools = append(req.Tools, forgetSpec)
	}
	callCtx := ctx
	if o.MaxElapsed > 0 {
		var cancel context.CancelFunc
		callCtx, cancel = context.WithTimeout(ctx, o.MaxElapsed)
		defer cancel()
	}
	var (
		res       Result
		pending   []*undo
		pendingTo []*ToolResult
		lastCtx   int64
	)
	for res.Turns < o.MaxTurns {
		if o.MaxElapsed > 0 && o.Now().Sub(start) >= o.MaxElapsed {
			return res, ErrMaxElapsed
		}
		if o.Compact && o.Window > 0 && lastCtx*100 >= int64(compactPercent(o))*int64(o.Window) {
			if msgs, u, err := compact(callCtx, p, req, o); err == nil {
				req.Messages, pending, pendingTo = msgs, nil, nil
				res.Usage = res.Usage.Add(u)
				sink.Usage(u)
			}
		}
		compacted := false
		var rep Reply
		for {
			var err error
			rep, err = stream(callCtx, p, req, sink, o)
			if err == nil {
				break
			}
			res.Messages = req.Messages
			if o.MaxElapsed > 0 && ctx.Err() == nil && callCtx.Err() != nil {
				return res, ErrMaxElapsed
			}
			if len(pending) > 0 && rejected(err) {
				for i := len(pending) - 1; i >= 0; i-- {
					pending[i].revert(req.Messages)
					pendingTo[i].Output = "reverted: the provider rejected the history without these results, so they are back"
				}
				pending, pendingTo = nil, nil
				continue
			}
			if o.Compact && !compacted && overflow(err) {
				msgs, u, cerr := compact(callCtx, p, req, o)
				if cerr != nil {
					return res, err
				}
				compacted = true
				req.Messages, pending, pendingTo = msgs, nil, nil
				res.Usage = res.Usage.Add(u)
				sink.Usage(u)
				continue
			}
			return res, err
		}
		pending, pendingTo = nil, nil
		res.Turns++
		if rep.Usage.CostUSD == nil {
			rep.Usage.CostUSD = Cost(o.Provider, req.Model, rep.Usage)
		}
		if rep.Usage.Context == 0 {
			rep.Usage.Context = rep.Usage.Input + rep.Usage.CacheRead + rep.Usage.CacheWrite
		}
		lastCtx = rep.Usage.Context
		res.Usage = res.Usage.Add(rep.Usage)
		sink.Usage(rep.Usage)
		res.Stop = rep.Stop
		req.Messages = append(req.Messages, Message{Role: RoleAssistant, Parts: rep.Parts})
		res.Messages = req.Messages
		calls := toolCalls(rep.Parts)
		if len(calls) == 0 {
			return res, nil
		}
		results := make([]Part, 0, len(calls))
		for _, c := range calls {
			if c.Name == ForgetTool && tools != nil && !o.NoForget {
				r, u := runForget(req.Messages, c)
				sink.Tool(c, r)
				results = append(results, Part{ToolResult: &r})
				if u != nil {
					pending, pendingTo = append(pending, u), append(pendingTo, &r)
				}
				continue
			}
			r := run(callCtx, tools, c, sink)
			results = append(results, Part{ToolResult: &r})
		}
		req.Messages = append(req.Messages, Message{Role: RoleUser, Parts: results})
		res.Messages = req.Messages
	}
	return res, ErrMaxTurns
}

// stream asks p for one reply, retrying 429 and 5xx. Text reaches the sink live; after a retry,
// text the sink already got is not sent again: a retry's text is held until it succeeds and only
// what goes past the earlier attempts is sent (a reply that took another turn starts on a new line).
func stream(ctx context.Context, p Provider, req Request, sink Sink, o Options) (Reply, error) {
	var sent strings.Builder
	for n := 0; ; n++ {
		var held strings.Builder
		onText := func(t string) {
			if n == 0 {
				sent.WriteString(t)
				sink.Text(t)
				return
			}
			held.WriteString(t)
		}
		rep, err := p.Stream(ctx, req, onText)
		if n > 0 && err == nil {
			h, s := held.String(), sent.String()
			if rest, ok := strings.CutPrefix(h, s); ok {
				sink.Text(rest)
			} else if h != "" {
				sink.Text("\n" + h)
			}
		}
		if err == nil || !Retryable(err) || n >= o.Retries || ctx.Err() != nil {
			return rep, err
		}
		wait := Backoff(n)
		var se *StatusError
		if errors.As(err, &se) && se.RetryAfter > 0 {
			wait = min(se.RetryAfter, 5*time.Minute)
		}
		if err := o.Sleep(ctx, wait); err != nil {
			return Reply{}, err
		}
	}
}

func toolCalls(ps []Part) []ToolCall {
	var out []ToolCall
	for _, p := range ps {
		if p.ToolCall != nil {
			out = append(out, *p.ToolCall)
		}
	}
	return out
}

func run(ctx context.Context, tools Tools, c ToolCall, sink Sink) ToolResult {
	r := ToolResult{ID: c.ID, Name: c.Name}
	if tools == nil {
		r.Output, r.IsError = "no tools are available", true
		sink.Permission(c, false, "no tools are available")
		return r
	}
	if ok, why := tools.Permit(ctx, c); !ok {
		r.Output, r.IsError = "permission denied: "+why, true
		sink.Permission(c, false, why)
		return r
	}
	if s, ok := sink.(interface{ ToolStart(ToolCall) }); ok {
		s.ToolStart(c)
	}
	out, err := tools.Call(WithSink(ctx, sink), c)
	if err != nil {
		r.Output, r.IsError = err.Error(), true
	} else {
		r.Output = out
	}
	sink.Tool(c, r)
	return r
}

type sinkKey struct{}

// WithSink carries the loop's sink to a tool, so tools that run inner calls (code mode) report
// them as events and permission decisions too.
func WithSink(ctx context.Context, s Sink) context.Context {
	return context.WithValue(ctx, sinkKey{}, s)
}

// SinkFrom is the loop's sink in ctx, or nil.
func SinkFrom(ctx context.Context) Sink {
	s, _ := ctx.Value(sinkKey{}).(Sink)
	return s
}

// Wire protocols a provider speaks: each is one client in aihost.
const (
	ProtoAnthropic = "anthropic" // Anthropic Messages (anthropic-sdk-go)
	ProtoOpenAI    = "openai"    // OpenAI Chat Completions (our client), the common compatible API
	ProtoResponses = "responses" // OpenAI Responses (our client)
	ProtoGemini    = "gemini"    // Gemini API (our client)
)

// ProviderInfo is one API provider: the service `smithy auth set` keeps its key under ("" when it
// needs none), its endpoint (always explicit, so an SDK's *_BASE_URL env var can't redirect the
// key), its protocol and, for a custom provider, the models to offer when its /models is silent.
type ProviderInfo struct {
	Service, BaseURL, Protocol string
	Models                     []string
	Custom                     bool
}

// Providers are the built-in presets; a custom provider is the same thing read from the user's
// settings (provider.<name>.url and .protocol, see Lookup).
var Providers = map[string]ProviderInfo{
	"anthropic":  {Service: "anthropic", BaseURL: "https://api.anthropic.com/", Protocol: ProtoAnthropic},
	"openai":     {Service: "openai", BaseURL: "https://api.openai.com/v1/", Protocol: ProtoResponses},
	"gemini":     {Service: "gemini", BaseURL: "https://generativelanguage.googleapis.com/", Protocol: ProtoGemini},
	"openrouter": {Service: "openrouter", BaseURL: "https://openrouter.ai/api/v1", Protocol: ProtoOpenAI},
	"deepseek":   {Service: "deepseek", BaseURL: "https://api.deepseek.com/v1", Protocol: ProtoOpenAI},
	"ollama":     {BaseURL: "http://localhost:11434/v1", Protocol: ProtoOpenAI},
}

// Lookup is provider name: a built-in preset, else a custom provider from the user's settings
// file (never a repo's, so a checkout can't point a stored key elsewhere) with a valid url and
// protocol. Its key is under provider-<name>, like a claude CLI gateway's.
func Lookup(name string) (ProviderInfo, bool) {
	if p, ok := Providers[name]; ok {
		return p, true
	}
	get := func(k string) string { v, _ := config.UserGet("provider."+name+"."+k, ""); return strings.TrimSpace(v) }
	proto := get("protocol")
	if proto != ProtoOpenAI && proto != ProtoAnthropic {
		return ProviderInfo{}, false
	}
	raw := get("url")
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "https" && (u.Scheme != "http" || !config.Loopback(u.Hostname()))) {
		return ProviderInfo{}, false
	}
	p := ProviderInfo{Service: "provider-" + name, BaseURL: raw, Protocol: proto, Custom: true}
	for m := range strings.SplitSeq(get("models"), ",") {
		if m = strings.TrimSpace(m); m != "" {
			p.Models = append(p.Models, m)
		}
	}
	return p, true
}

// Names are the built-in providers, sorted, then the custom ones.
func Names() []string {
	out := slices.Sorted(maps.Keys(Providers))
	for _, n := range config.ProviderNames() {
		if _, builtin := Providers[n]; !builtin {
			if _, ok := Lookup(n); ok {
				out = append(out, n)
			}
		}
	}
	return out
}

// ParseTarget splits "[api:]<provider>/<model>" (the model may hold slashes).
func ParseTarget(s string) (provider, model string, err error) {
	s = strings.TrimPrefix(s, "api:")
	provider, model, ok := strings.Cut(s, "/")
	if !ok || model == "" {
		return "", "", fmt.Errorf("api backend: want <provider>/<model>, got %q", s)
	}
	if _, ok := Lookup(provider); !ok {
		return "", "", fmt.Errorf("api backend: unknown provider %q (known: %s)", provider, strings.Join(Names(), ", "))
	}
	return provider, model, nil
}

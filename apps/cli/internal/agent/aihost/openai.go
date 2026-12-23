package aihost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
)

// openaiC calls one OpenAI-style endpoint: the Responses API for OpenAI
// (https://platform.openai.com/docs/api-reference/responses-streaming) and Chat Completions for the
// compatible ones (https://platform.openai.com/docs/api-reference/chat-streaming).
type openaiC struct{ key, base string }

// open posts body to path under the base URL. It sends the headers the official SDK takes from
// OPENAI_ORG_ID, OPENAI_PROJECT_ID and OPENAI_CUSTOM_HEADERS ("Name: value" lines).
func (c openaiC) open(ctx context.Context, path string, body any) (io.ReadCloser, error) {
	u, err := url.Parse(c.base)
	if err != nil {
		return nil, fmt.Errorf("base URL: %w", err)
	}
	if u.Path != "" && !strings.HasSuffix(u.Path, "/") {
		u.Path += "/"
	}
	if u, err = u.Parse(path); err != nil {
		return nil, fmt.Errorf("base URL: %w", err)
	}
	h := http.Header{}
	h.Set("Accept", "application/json")
	if v := os.Getenv("OPENAI_ORG_ID"); v != "" {
		h.Set("OpenAI-Organization", v)
	}
	if v := os.Getenv("OPENAI_PROJECT_ID"); v != "" {
		h.Set("OpenAI-Project", v)
	}
	for line := range strings.SplitSeq(os.Getenv("OPENAI_CUSTOM_HEADERS"), "\n") {
		if k, v, ok := strings.Cut(line, ":"); ok {
			h.Set(strings.TrimSpace(k), strings.TrimSpace(v))
		}
	}
	if c.key != "" {
		h.Set("Authorization", "Bearer "+c.key)
	}
	return post(ctx, u, h, body, openaiStatusErr)
}

// openaiStatusErr keeps the provider's message: the loop reads it to tell a prompt that is too long.
func openaiStatusErr(resp *http.Response, body []byte) error {
	msg := strings.TrimSpace(fmt.Sprintf("OpenAI API error: %d %s", resp.StatusCode, http.StatusText(resp.StatusCode)))
	var e struct {
		Error openaiError `json:"error"`
	}
	if _ = json.Unmarshal(body, &e); e.Error.Message != "" {
		msg += ": " + string(e.Error.Message)
	}
	return &apiloop.StatusError{Code: resp.StatusCode, RetryAfter: retryAfter(resp.Header), Err: errors.New(msg)}
}

// openaiError is the "error" of an HTTP error, an event or a failed response; some servers send
// just the message as a string. raw is what was sent, "" when there was none.
type openaiError struct {
	Code, Message looseString
	raw           string
}

func (e *openaiError) UnmarshalJSON(b []byte) error {
	*e = openaiError{}
	if string(b) == "null" {
		return nil
	}
	e.raw = string(b)
	if b[0] != '{' {
		err := e.Message.UnmarshalJSON(b)
		e.raw = string(e.Message)
		return err
	}
	var f struct {
		Code    looseString `json:"code"`
		Message looseString `json:"message"`
	}
	err := json.Unmarshal(b, &f)
	e.Code, e.Message = f.Code, f.Message
	return err
}

func (e openaiError) streamErr() error {
	return fmt.Errorf("received error while streaming: %s", e.raw)
}

type openaiFunction struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

type responsesP struct{ c openaiC }

type responsesRequest struct {
	Model           string           `json:"model,omitempty"`
	Instructions    string           `json:"instructions,omitempty"`
	Input           []map[string]any `json:"input,omitempty"`
	Tools           []responsesTool  `json:"tools,omitempty"`
	MaxOutputTokens int64            `json:"max_output_tokens"`
	Store           bool             `json:"store"`
	Stream          bool             `json:"stream"`
}

type responsesTool struct {
	Type string `json:"type"`
	openaiFunction
	Strict bool `json:"strict"`
}

type responsesEvent struct {
	Type     looseString `json:"type"`
	Delta    looseString `json:"delta"`
	Code     looseString `json:"code"`
	Message  looseString `json:"message"`
	Error    openaiError `json:"error"`
	Response response    `json:"response"`
}

type response struct {
	Status looseString `json:"status"`
	Error  openaiError `json:"error"`
	Output []struct {
		Type      looseString `json:"type"`
		CallID    looseString `json:"call_id"`
		Name      looseString `json:"name"`
		Arguments looseString `json:"arguments"`
		Content   []struct {
			Type looseString `json:"type"`
			Text looseString `json:"text"`
		} `json:"content"`
	} `json:"output"`
	PromptCacheOptions struct {
		TTL looseString `json:"ttl"`
	} `json:"prompt_cache_options"`
	Usage struct {
		InputTokens        looseInt `json:"input_tokens"`
		OutputTokens       looseInt `json:"output_tokens"`
		InputTokensDetails struct {
			CachedTokens     looseInt `json:"cached_tokens"`
			CacheWriteTokens looseInt `json:"cache_write_tokens"`
		} `json:"input_tokens_details"`
	} `json:"usage"`
}

func (p responsesP) Stream(ctx context.Context, r apiloop.Request, onText func(string)) (apiloop.Reply, error) {
	body := responsesRequest{Model: r.Model, Instructions: r.System, MaxOutputTokens: maxTokens(r), Stream: true}
	for _, t := range r.Tools {
		body.Tools = append(body.Tools, responsesTool{Type: "function", openaiFunction: openaiFunction{t.Name, t.Description, schema(t.Schema)}})
	}
	for _, m := range r.Messages {
		for _, pt := range m.Parts {
			switch {
			case pt.ToolCall != nil:
				body.Input = append(body.Input, map[string]any{"type": "function_call", "call_id": pt.ToolCall.ID, "name": pt.ToolCall.Name, "arguments": args(pt.ToolCall.Args)})
			case pt.ToolResult != nil:
				body.Input = append(body.Input, map[string]any{"type": "function_call_output", "call_id": pt.ToolResult.ID, "output": pt.ToolResult.Output})
			case pt.Text != "":
				role := "user"
				if m.Role == apiloop.RoleAssistant {
					role = "assistant"
				}
				body.Input = append(body.Input, map[string]any{"role": role, "content": pt.Text})
			}
		}
	}
	started := time.Now()
	stream, err := p.c.open(ctx, "responses", body)
	if err != nil {
		return apiloop.Reply{}, err
	}
	defer stream.Close()
	var done *response
	s := newSSEReader(stream)
	for {
		data, ok := s.next()
		if !ok {
			break
		}
		var ev responsesEvent
		if err := unmarshal(data, &ev); err != nil {
			return apiloop.Reply{}, err
		}
		if ev.Error.raw != "" {
			return apiloop.Reply{}, ev.Error.streamErr()
		}
		switch ev.Type {
		case "response.output_text.delta":
			onText(string(ev.Delta))
		case "response.completed", "response.incomplete":
			done = &ev.Response
		case "response.failed":
			return apiloop.Reply{}, fmt.Errorf("openai: %s %s", ev.Response.Error.Code, ev.Response.Error.Message)
		case "error":
			return apiloop.Reply{}, fmt.Errorf("openai: %s %s", ev.Code, ev.Message)
		}
	}
	if s.err != nil {
		return apiloop.Reply{}, s.err
	}
	if done == nil {
		return apiloop.Reply{}, errors.New("openai: the stream ended without a response")
	}
	return done.reply(started), nil
}

func (done *response) reply(started time.Time) apiloop.Reply {
	u := done.Usage
	cached, write := u.InputTokensDetails.CachedTokens, u.InputTokensDetails.CacheWriteTokens.n
	rep := apiloop.Reply{Stop: apiloop.StopEnd, Usage: usage.Usage{Input: u.InputTokens.n, Output: u.OutputTokens.n}}
	if cached.known && cached.n >= 0 && cached.n <= rep.Usage.Input {
		rep.Usage.CacheReadKnown = true
		rep.Usage.CacheRead = cached.n
		rep.Usage.Input -= cached.n
	}
	if write > 0 && write <= rep.Usage.Input {
		rep.Usage.CacheWrite = write
		rep.Usage.Input -= write
	}
	if done.PromptCacheOptions.TTL == "30m" && (rep.Usage.CacheRead > 0 || rep.Usage.CacheWrite > 0) {
		minimum := started.Add(30 * time.Minute)
		rep.Usage.CacheExpiresAt = &minimum
		rep.Usage.CacheExpiryMinimum = true
	}
	for _, it := range done.Output {
		switch it.Type {
		case "message":
			for _, c := range it.Content {
				if c.Type == "output_text" {
					rep.Parts = append(rep.Parts, apiloop.Part{Text: string(c.Text)})
				}
			}
		case "function_call":
			rep.Parts = append(rep.Parts, apiloop.Part{ToolCall: &apiloop.ToolCall{ID: string(it.CallID), Name: string(it.Name), Args: json.RawMessage(args(json.RawMessage(it.Arguments)))}})
			rep.Stop = apiloop.StopTool
		}
	}
	if done.Status == "incomplete" && rep.Stop == apiloop.StopEnd {
		rep.Stop = apiloop.StopLimit
	}
	return rep
}

type chatP struct {
	c          openaiC
	reportCost bool
}

type chatRequest struct {
	Model         string          `json:"model,omitempty"`
	Messages      []chatMessage   `json:"messages,omitempty"`
	Tools         []chatTool      `json:"tools,omitempty"`
	MaxTokens     int64           `json:"max_tokens"`
	Stream        bool            `json:"stream"`
	StreamOptions map[string]bool `json:"stream_options"`
	Usage         map[string]bool `json:"usage,omitempty"` // OpenRouter: report the cost
}

type chatMessage struct {
	Role       string         `json:"role"`
	Content    *string        `json:"content,omitempty"`
	ToolCallID *string        `json:"tool_call_id,omitempty"`
	ToolCalls  []chatToolCall `json:"tool_calls,omitempty"`
}

type chatToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type chatTool struct {
	Type     string         `json:"type"`
	Function openaiFunction `json:"function"`
}

type chatChunk struct {
	ID      looseString  `json:"id"`
	Error   openaiError  `json:"error"`
	Choices []chatChoice `json:"choices"`
	Usage   struct {
		PromptTokens        looseInt `json:"prompt_tokens"`
		CompletionTokens    looseInt `json:"completion_tokens"`
		PromptTokensDetails struct {
			CachedTokens looseInt `json:"cached_tokens"`
		} `json:"prompt_tokens_details"`
		CacheHitTokens json.RawMessage `json:"prompt_cache_hit_tokens"` // DeepSeek
		Cost           json.RawMessage `json:"cost"`                    // OpenRouter
	} `json:"usage"`
}

type chatChoice struct {
	Index looseInt `json:"index"`
	Delta struct {
		Content   looseString `json:"content"`
		ToolCalls []struct {
			Index    looseInt    `json:"index"`
			ID       looseString `json:"id"`
			Function struct {
				Name      looseString `json:"name"`
				Arguments looseString `json:"arguments"`
			} `json:"function"`
		} `json:"tool_calls"`
	} `json:"delta"`
	FinishReason looseString `json:"finish_reason"`
}

func (p chatP) request(r apiloop.Request) chatRequest {
	body := chatRequest{Model: r.Model, MaxTokens: maxTokens(r), Stream: true, StreamOptions: map[string]bool{"include_usage": true}}
	if p.reportCost {
		body.Usage = map[string]bool{"include": true}
	}
	if r.System != "" {
		body.Messages = append(body.Messages, chatMessage{Role: "system", Content: &r.System})
	}
	for _, t := range r.Tools {
		body.Tools = append(body.Tools, chatTool{Type: "function", Function: openaiFunction{t.Name, t.Description, schema(t.Schema)}})
	}
	for _, m := range r.Messages {
		if m.Role == apiloop.RoleAssistant {
			a := chatMessage{Role: "assistant"}
			var text strings.Builder
			for _, pt := range m.Parts {
				if pt.ToolCall != nil {
					tc := chatToolCall{ID: pt.ToolCall.ID, Type: "function"}
					tc.Function.Name, tc.Function.Arguments = pt.ToolCall.Name, args(pt.ToolCall.Args)
					a.ToolCalls = append(a.ToolCalls, tc)
				}
				text.WriteString(pt.Text)
			}
			if text.Len() > 0 {
				s := text.String()
				a.Content = &s
			}
			body.Messages = append(body.Messages, a)
			continue
		}
		for _, pt := range m.Parts {
			switch {
			case pt.ToolResult != nil:
				body.Messages = append(body.Messages, chatMessage{Role: "tool", Content: &pt.ToolResult.Output, ToolCallID: &pt.ToolResult.ID})
			case pt.Text != "":
				body.Messages = append(body.Messages, chatMessage{Role: "user", Content: &pt.Text})
			}
		}
	}
	return body
}

// maxToolGap bounds how many tool calls one event may add beyond those it carries, so a wild index
// can't make smithy allocate without end.
const maxToolGap = 127

// chatReply collects the chunks of one reply. Only choice 0 is kept: smithy asks for one.
type chatReply struct {
	id     string
	text   strings.Builder
	calls  []chatToolCall
	finish string
	ended  bool // some chunk gave a finish reason
}

// add takes one chunk, or reports false for a chunk that isn't part of this reply (another id) or
// has an impossible index.
func (a *chatReply) add(ch *chatChunk) bool {
	if a.id != "" && a.id != string(ch.ID) {
		return false
	}
	size := len(a.calls)
	for _, c := range ch.Choices {
		if c.Index.n < 0 || c.Index.n > 127 {
			return false
		}
		most := len(a.calls) + len(c.Delta.ToolCalls) + maxToolGap
		for _, tc := range c.Delta.ToolCalls {
			if tc.Index.n < -1 || tc.Index.n >= int64(most) {
				return false
			}
			if c.Index.n == 0 {
				size = max(size, int(tc.Index.n)+1, 1)
			}
		}
	}
	a.id = string(ch.ID)
	a.calls = append(a.calls, make([]chatToolCall, size-len(a.calls))...)
	for _, c := range ch.Choices {
		a.ended = a.ended || c.FinishReason != ""
		if c.Index.n != 0 {
			continue
		}
		a.finish = string(c.FinishReason)
		a.text.WriteString(string(c.Delta.Content))
		for _, d := range c.Delta.ToolCalls {
			tc := &a.calls[max(d.Index.n, 0)] // some servers send -1 for their only call
			if d.ID != "" {
				tc.ID = string(d.ID)
			}
			tc.Function.Name += string(d.Function.Name)
			tc.Function.Arguments += string(d.Function.Arguments)
		}
	}
	return true
}

func (p chatP) Stream(ctx context.Context, r apiloop.Request, onText func(string)) (apiloop.Reply, error) {
	stream, err := p.c.open(ctx, "chat/completions", p.request(r))
	if err != nil {
		return apiloop.Reply{}, err
	}
	defer stream.Close()
	var (
		acc            chatReply
		prompt, output int64
		cost           *float64
		cached         int64
		cachedKnown    bool
	)
	s := newSSEReader(stream)
	for {
		data, ok := s.next()
		if !ok {
			break
		}
		var ch chatChunk
		if err := unmarshal(data, &ch); err != nil {
			return apiloop.Reply{}, err
		}
		if ch.Error.raw != "" {
			return apiloop.Reply{}, ch.Error.streamErr()
		}
		if s.plain || !acc.add(&ch) {
			continue
		}
		u := ch.Usage
		prompt += u.PromptTokens.n
		output += u.CompletionTokens.n
		if c := u.PromptTokensDetails.CachedTokens; c.known {
			cached += c.n
			cachedKnown = true
		} else if hits, err := strconv.ParseInt(string(u.CacheHitTokens), 10, 64); err == nil && hits >= 0 {
			cached += hits
			cachedKnown = true
		}
		for _, c := range ch.Choices {
			if c.Delta.Content != "" {
				onText(string(c.Delta.Content))
			}
		}
		if v, err := strconv.ParseFloat(string(u.Cost), 64); err == nil {
			cost = &v
		}
	}
	if s.err != nil {
		return apiloop.Reply{}, s.err
	}
	if !s.done && !acc.ended {
		return apiloop.Reply{}, errEarlyEnd
	}
	cachedKnown = cachedKnown && cached >= 0 && cached <= prompt
	if !cachedKnown {
		cached = 0
	}
	rep := apiloop.Reply{Stop: apiloop.StopEnd, Usage: usage.Usage{Input: prompt - cached, Output: output, CacheRead: cached, CacheReadKnown: cachedKnown, CostUSD: cost}}
	if acc.text.Len() > 0 {
		rep.Parts = append(rep.Parts, apiloop.Part{Text: acc.text.String()})
	}
	for _, tc := range acc.calls {
		rep.Parts = append(rep.Parts, apiloop.Part{ToolCall: &apiloop.ToolCall{ID: tc.ID, Name: tc.Function.Name, Args: json.RawMessage(args(json.RawMessage(tc.Function.Arguments)))}})
		rep.Stop = apiloop.StopTool
	}
	if acc.finish == "length" {
		rep.Stop = apiloop.StopLimit
	}
	return rep, nil
}

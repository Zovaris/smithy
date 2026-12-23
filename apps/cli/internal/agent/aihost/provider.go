// Package aihost holds the provider clients. Only the smithy-ai helper links it, so an ordinary
// smithy command never loads them. Anthropic goes through its official SDK (prompt caching on);
// OpenAI (Responses API), OpenAI-compatible endpoints (Chat Completions on a base URL: OpenRouter,
// DeepSeek, Ollama) and Gemini through our own clients on net/http (docs/adr/0012). None of them
// retries: apiloop retries 429/5xx itself.
package aihost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go"
	aoption "github.com/anthropics/anthropic-sdk-go/option"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
)

// DefaultMaxTokens caps one reply when the request sets none.
const DefaultMaxTokens = 16384

// errEarlyEnd is a stream that closed cleanly before the model finished its reply.
var errEarlyEnd = errors.New("the stream ended before the reply was complete")

// Open builds the provider name (a preset or a custom provider, apiloop.Lookup) with key; baseURL
// overrides the endpoint ("" = the provider's own). Its protocol picks the client.
func Open(name, key, baseURL string) (apiloop.Provider, error) {
	info, ok := apiloop.Lookup(name)
	if !ok {
		return nil, fmt.Errorf("unknown provider %q", name)
	}
	if baseURL == "" {
		baseURL = info.BaseURL
	}
	var p apiloop.Provider
	switch info.Protocol {
	case apiloop.ProtoAnthropic:
		// our client, or a redirect to another host would carry x-api-key along
		opts := []aoption.RequestOption{aoption.WithAPIKey(key), aoption.WithMaxRetries(0), aoption.WithHTTPClient(httpClient)}
		if baseURL != "" {
			opts = append(opts, aoption.WithBaseURL(baseURL))
		}
		p = anthropicP{anthropic.NewClient(opts...)}
	case apiloop.ProtoGemini:
		g, err := openGemini(key, baseURL)
		if err != nil {
			return nil, err
		}
		p, key = g, g.key
	case apiloop.ProtoResponses:
		p = responsesP{openaiC{key, baseURL}}
	default:
		p = chatP{openaiC{key, baseURL}, name == "openrouter"}
	}
	return safeP{p, key}, nil
}

func maxTokens(r apiloop.Request) int64 {
	if r.MaxTokens > 0 {
		return int64(r.MaxTokens)
	}
	return DefaultMaxTokens
}

func schema(s json.RawMessage) map[string]any {
	m := map[string]any{}
	if len(s) > 0 {
		_ = json.Unmarshal(s, &m)
	}
	if m == nil { // the schema was a JSON null
		m = map[string]any{}
	}
	if m["type"] == nil {
		m["type"] = "object"
	}
	return m
}

func args(a json.RawMessage) string {
	if len(a) == 0 {
		return "{}"
	}
	return string(a)
}

func retryAfter(h http.Header) time.Duration {
	if s, err := strconv.Atoi(strings.TrimSpace(h.Get("Retry-After"))); err == nil && s > 0 {
		return time.Duration(s) * time.Second
	}
	return 0
}

func statusErr(err error) error {
	if err == nil {
		return nil
	}
	var ae *anthropic.Error
	if errors.As(err, &ae) {
		se := &apiloop.StatusError{Code: ae.StatusCode, Err: err}
		if ae.Response != nil {
			se.RetryAfter = retryAfter(ae.Response.Header)
		}
		return se
	}
	return err
}

type anthropicP struct{ c anthropic.Client }

func (p anthropicP) Stream(ctx context.Context, r apiloop.Request, onText func(string)) (apiloop.Reply, error) {
	params := anthropic.MessageNewParams{Model: r.Model, MaxTokens: maxTokens(r)}
	if r.System != "" {
		params.System = []anthropic.TextBlockParam{{Text: r.System, CacheControl: anthropic.NewCacheControlEphemeralParam()}}
	}
	for _, t := range r.Tools {
		s := schema(t.Schema)
		in := anthropic.ToolInputSchemaParam{Properties: s["properties"]}
		if req, ok := s["required"].([]any); ok {
			for _, x := range req {
				if n, ok := x.(string); ok {
					in.Required = append(in.Required, n)
				}
			}
		}
		params.Tools = append(params.Tools, anthropic.ToolUnionParam{OfTool: &anthropic.ToolParam{Name: t.Name, Description: anthropic.String(t.Description), InputSchema: in}})
	}
	if n := len(params.Tools); n > 0 {
		params.Tools[n-1].OfTool.CacheControl = anthropic.NewCacheControlEphemeralParam()
	}
	for i, m := range r.Messages {
		var blocks []anthropic.ContentBlockParamUnion
		for _, pt := range m.Parts {
			switch {
			case pt.ToolCall != nil:
				var in any = map[string]any{}
				_ = json.Unmarshal([]byte(args(pt.ToolCall.Args)), &in)
				blocks = append(blocks, anthropic.NewToolUseBlock(pt.ToolCall.ID, in, pt.ToolCall.Name))
			case pt.ToolResult != nil:
				blocks = append(blocks, anthropic.NewToolResultBlock(pt.ToolResult.ID, pt.ToolResult.Output, pt.ToolResult.IsError))
			case pt.Text != "":
				blocks = append(blocks, anthropic.NewTextBlock(pt.Text))
			}
		}
		if len(blocks) == 0 {
			continue
		}
		if i == len(r.Messages)-1 {
			if cc := blocks[len(blocks)-1].GetCacheControl(); cc != nil {
				*cc = anthropic.NewCacheControlEphemeralParam()
			}
		}
		role := anthropic.MessageParamRoleUser
		if m.Role == apiloop.RoleAssistant {
			role = anthropic.MessageParamRoleAssistant
		}
		params.Messages = append(params.Messages, anthropic.MessageParam{Role: role, Content: blocks})
	}
	started := time.Now()
	s := p.c.Messages.NewStreaming(ctx, params)
	defer s.Close()
	var msg anthropic.Message
	var readKnown, stopped bool
	for s.Next() {
		ev := s.Current()
		if ev.Type == "message_start" {
			readKnown = ev.Message.Usage.JSON.CacheReadInputTokens.Valid()
		} else if ev.Type == "message_delta" {
			readKnown = readKnown || ev.Usage.JSON.CacheReadInputTokens.Valid()
		}
		stopped = stopped || ev.Type == "message_stop"
		if err := msg.Accumulate(ev); err != nil {
			return apiloop.Reply{}, err
		}
		if d, ok := ev.AsAny().(anthropic.ContentBlockDeltaEvent); ok && d.Delta.Text != "" {
			onText(d.Delta.Text)
		}
	}
	if err := s.Err(); err != nil {
		return apiloop.Reply{}, statusErr(err)
	}
	if !stopped && msg.StopReason == "" {
		return apiloop.Reply{}, errEarlyEnd
	}
	rep := apiloop.Reply{Usage: usage.Usage{Input: msg.Usage.InputTokens, Output: msg.Usage.OutputTokens,
		CacheRead: msg.Usage.CacheReadInputTokens, CacheWrite: msg.Usage.CacheCreationInputTokens, CacheReadKnown: readKnown}}
	if rep.Usage.CacheRead > 0 || rep.Usage.CacheWrite > 0 {
		expires := started.Add(5 * time.Minute)
		rep.Usage.CacheExpiresAt = &expires
	}
	for _, b := range msg.Content {
		switch v := b.AsAny().(type) {
		case anthropic.TextBlock:
			rep.Parts = append(rep.Parts, apiloop.Part{Text: v.Text})
		case anthropic.ToolUseBlock:
			rep.Parts = append(rep.Parts, apiloop.Part{ToolCall: &apiloop.ToolCall{ID: v.ID, Name: v.Name, Args: v.Input}})
		}
	}
	switch msg.StopReason {
	case anthropic.StopReasonToolUse:
		rep.Stop = apiloop.StopTool
	case anthropic.StopReasonMaxTokens:
		rep.Stop = apiloop.StopLimit
	default:
		rep.Stop = apiloop.StopEnd
	}
	return rep, nil
}

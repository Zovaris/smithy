package aihost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
)

// geminiP calls the Gemini API's streamGenerateContent
// (https://ai.google.dev/api/generate-content).
type geminiP struct{ key, base, version string }

// openGemini takes the key and the API version from the environment the way Google's SDK does.
func openGemini(key, base string) (geminiP, error) {
	for _, env := range []string{"GOOGLE_API_KEY", "GEMINI_API_KEY"} {
		if key == "" {
			key = os.Getenv(env)
		}
	}
	if key == "" {
		return geminiP{}, errors.New("api key is required for Google AI backend")
	}
	version := os.Getenv("GOOGLE_GENAI_API_VERSION")
	switch version {
	case "":
		version = "v1"
	case "beta":
		version = "v1beta"
	}
	return geminiP{key, base, version}, nil
}

type geminiRequest struct {
	Contents          []geminiContent  `json:"contents,omitempty"`
	SystemInstruction *geminiContent   `json:"systemInstruction,omitempty"`
	Tools             []geminiTool     `json:"tools,omitempty"`
	GenerationConfig  map[string]int64 `json:"generationConfig"`
	ContinuationToken string           `json:"continuationToken,omitempty"`
}

type geminiContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []geminiPart `json:"parts"`
}

type geminiPart struct {
	Text             string                  `json:"text,omitempty"`
	Thought          bool                    `json:"thought,omitempty"`
	FunctionCall     *geminiFunctionCall     `json:"functionCall,omitempty"`
	FunctionResponse *geminiFunctionResponse `json:"functionResponse,omitempty"`
}

type geminiFunctionCall struct {
	ID   string         `json:"id,omitempty"`
	Name string         `json:"name,omitempty"`
	Args map[string]any `json:"args,omitempty"`
}

type geminiFunctionResponse struct {
	ID       string            `json:"id,omitempty"`
	Name     string            `json:"name,omitempty"`
	Response map[string]string `json:"response"`
}

type geminiTool struct {
	FunctionDeclarations []geminiFunction `json:"functionDeclarations"`
}

type geminiFunction struct {
	Name                 string         `json:"name,omitempty"`
	Description          string         `json:"description,omitempty"`
	ParametersJSONSchema map[string]any `json:"parametersJsonSchema"`
}

type geminiChunk struct {
	Error      json.RawMessage `json:"error"`
	Candidates []struct {
		Content           geminiContent `json:"content"`
		FinishReason      string        `json:"finishReason"`
		ContinuationToken string        `json:"continuationToken"`
	} `json:"candidates"`
	PromptFeedback *struct{}    `json:"promptFeedback"`
	UsageMetadata  *geminiUsage `json:"usageMetadata"`
}

type geminiUsage struct {
	PromptTokenCount        int64 `json:"promptTokenCount"`
	CachedContentTokenCount int64 `json:"cachedContentTokenCount"`
	CandidatesTokenCount    int64 `json:"candidatesTokenCount"`
	ThoughtsTokenCount      int64 `json:"thoughtsTokenCount"`
}

func (u geminiUsage) plus(o geminiUsage) geminiUsage {
	return geminiUsage{u.PromptTokenCount + o.PromptTokenCount, u.CachedContentTokenCount + o.CachedContentTokenCount,
		u.CandidatesTokenCount + o.CandidatesTokenCount, u.ThoughtsTokenCount + o.ThoughtsTokenCount}
}

// geminiErr reads {"error": {code, message, status, details}}, from an HTTP error or an event. With
// no such object, or no code in it, the HTTP status and the text as it came stand in.
func geminiErr(code int, status, text string, raw json.RawMessage) error {
	e := struct {
		Code    int              `json:"code"`
		Message string           `json:"message"`
		Status  string           `json:"status"`
		Details []map[string]any `json:"details"`
	}{}
	if len(raw) == 0 || raw[0] != '{' || json.Unmarshal(raw, &e) != nil {
		e.Code, e.Message, e.Status, e.Details = code, text, status, nil
	}
	if e.Code == 0 {
		e.Code = code
	}
	err := fmt.Errorf("Error %d, Message: %s, Status: %s, Details: %v", e.Code, e.Message, e.Status, e.Details) //nolint:staticcheck // the text users already know from Google's SDK
	if e.Code == 0 {
		return err
	}
	return &apiloop.StatusError{Code: e.Code, Err: err}
}

func geminiStatusErr(resp *http.Response, body []byte) error {
	var e struct {
		Error json.RawMessage `json:"error"`
	}
	_ = json.Unmarshal(body, &e)
	return geminiErr(resp.StatusCode, resp.Status, string(body), e.Error)
}

func (p geminiP) url(model string) (*url.URL, error) {
	if model == "" {
		return nil, errors.New("gemini: no model")
	}
	bad := func(r rune) bool { return r <= ' ' || r == 0x7f || strings.ContainsRune(`?#&%\{}`, r) }
	if strings.ContainsFunc(model, bad) || strings.Contains(model, "..") {
		return nil, fmt.Errorf("gemini: invalid model name %q", model)
	}
	if !strings.HasPrefix(model, "models/") && !strings.HasPrefix(model, "tunedModels/") {
		model = "models/" + model
	}
	u, err := url.Parse(p.base)
	if err != nil {
		return nil, fmt.Errorf("base URL: %w", err)
	}
	u = u.JoinPath(p.version, model+":streamGenerateContent") //nolint:gosec // G125: model was checked above, no "..", escape or query
	u.RawQuery = "alt=sse"
	return u, nil
}

func (p geminiP) request(r apiloop.Request) geminiRequest {
	body := geminiRequest{GenerationConfig: map[string]int64{"maxOutputTokens": min(maxTokens(r), math.MaxInt32)}}
	if r.System != "" {
		body.SystemInstruction = &geminiContent{Role: "user", Parts: []geminiPart{{Text: r.System}}}
	}
	if len(r.Tools) > 0 {
		var t geminiTool
		for _, s := range r.Tools {
			t.FunctionDeclarations = append(t.FunctionDeclarations, geminiFunction{s.Name, s.Description, schema(s.Schema)})
		}
		body.Tools = []geminiTool{t}
	}
	for _, m := range r.Messages {
		c := geminiContent{Role: "user"}
		if m.Role == apiloop.RoleAssistant {
			c.Role = "model"
		}
		for _, pt := range m.Parts {
			switch {
			case pt.ToolCall != nil:
				a := map[string]any{}
				_ = json.Unmarshal([]byte(args(pt.ToolCall.Args)), &a)
				c.Parts = append(c.Parts, geminiPart{FunctionCall: &geminiFunctionCall{pt.ToolCall.ID, pt.ToolCall.Name, a}})
			case pt.ToolResult != nil:
				key := "output"
				if pt.ToolResult.IsError {
					key = "error"
				}
				c.Parts = append(c.Parts, geminiPart{FunctionResponse: &geminiFunctionResponse{pt.ToolResult.ID, pt.ToolResult.Name, map[string]string{key: pt.ToolResult.Output}}})
			case pt.Text != "":
				c.Parts = append(c.Parts, geminiPart{Text: pt.Text})
			}
		}
		if len(c.Parts) > 0 {
			body.Contents = append(body.Contents, c)
		}
	}
	return body
}

// geminiReply collects the reply across the requests a continued stream takes.
type geminiReply struct {
	rep    apiloop.Reply
	text   strings.Builder
	calls  int
	before geminiUsage // the requests already finished: Google counts each on its own
	onText func(string)
}

// geminiHop is what one request's stream showed.
type geminiHop struct {
	any      bool   // an event arrived
	content  bool   // the model sent content
	blocked  bool   // the prompt was refused
	finish   string // the last finish reason, "" while unfinished
	token    string // where a next request can continue
	usage    *geminiUsage
	anyFinal bool // a finish reason arrived, "unspecified" included
}

const (
	geminiUnspecified  = "FINISH_REASON_UNSPECIFIED"
	geminiContinuation = "CONTINUATION"
)

func (g *geminiReply) add(h *geminiHop, ch *geminiChunk) {
	h.any = true
	h.blocked = h.blocked || ch.PromptFeedback != nil
	if len(ch.Candidates) > 0 {
		c := ch.Candidates[0]
		h.content = h.content || len(c.Content.Parts) > 0
		h.anyFinal = h.anyFinal || c.FinishReason != ""
		reason := c.FinishReason
		if reason == geminiUnspecified {
			reason = ""
		}
		if reason != "" {
			h.finish = reason
		}
		if c.ContinuationToken != "" {
			h.token = c.ContinuationToken
		} else if reason != "" && reason != geminiContinuation {
			h.token = ""
		}
	}
	if ch.UsageMetadata != nil {
		u := g.before.plus(*ch.UsageMetadata)
		h.usage = &u
		g.rep.Usage = usage.Usage{Input: u.PromptTokenCount - u.CachedContentTokenCount, Output: u.CandidatesTokenCount + u.ThoughtsTokenCount, CacheRead: u.CachedContentTokenCount}
	}
	for _, c := range ch.Candidates {
		if c.FinishReason == "MAX_TOKENS" {
			g.rep.Stop = apiloop.StopLimit
		}
		for _, pt := range c.Content.Parts {
			switch {
			case pt.FunctionCall != nil:
				b, _ := json.Marshal(pt.FunctionCall.Args)
				id := pt.FunctionCall.ID
				if id == "" {
					g.calls++
					id = fmt.Sprintf("call_%d", g.calls)
				}
				g.rep.Parts = append(g.rep.Parts, apiloop.Part{ToolCall: &apiloop.ToolCall{ID: id, Name: pt.FunctionCall.Name, Args: b}})
				g.rep.Stop = apiloop.StopTool
			case pt.Text != "" && !pt.Thought:
				g.onText(pt.Text)
				g.text.WriteString(pt.Text)
			}
		}
	}
}

// hop sends one request and reads its stream to the end.
func (p geminiP) hop(ctx context.Context, u *url.URL, body geminiRequest, g *geminiReply) (geminiHop, error) {
	var h geminiHop
	stream, err := post(ctx, u, http.Header{"X-Goog-Api-Key": {p.key}}, body, geminiStatusErr)
	if err != nil {
		return h, err
	}
	defer stream.Close()
	s := newSSEReader(stream)
	for {
		data, ok := s.next()
		if !ok {
			return h, s.err
		}
		var ch geminiChunk
		if err := json.Unmarshal(data, &ch); err != nil {
			return h, fmt.Errorf("gemini: bad event: %w", err)
		}
		if len(ch.Error) > 0 && string(ch.Error) != "null" {
			return h, geminiErr(0, "", string(ch.Error), ch.Error)
		}
		if !s.plain {
			g.add(&h, &ch)
		}
	}
}

// maxIdleHops is how many requests in a row may continue a stream without getting anywhere.
const maxIdleHops = 3

// Stream follows Google's continuation protocol: a stream that ends unfinished after giving a
// continuationToken goes on in a new request with that token, also when the connection dropped.
func (p geminiP) Stream(ctx context.Context, r apiloop.Request, onText func(string)) (apiloop.Reply, error) {
	u, err := p.url(r.Model)
	if err != nil {
		return apiloop.Reply{}, err
	}
	body := p.request(r)
	g := &geminiReply{rep: apiloop.Reply{Stop: apiloop.StopEnd}, onText: onText}
	idle := 0
	var lastErr error // the last failure since the stream got further
	for {
		h, err := p.hop(ctx, u, body, g)
		if h.usage != nil {
			g.before = *h.usage
		}
		var se *apiloop.StatusError
		if err != nil && (ctx.Err() != nil || (!h.any && errors.As(err, &se))) {
			return apiloop.Reply{}, err // cancelled, or refused by the API: apiloop decides on a retry
		}
		moved := h.token != "" && h.token != body.ContinuationToken
		if err != nil {
			lastErr = err
		} else if h.content || moved {
			lastErr = nil
		}
		next := ""
		switch {
		case h.blocked || (h.finish != "" && h.finish != geminiContinuation):
		case moved:
			next, idle = h.token, 0
		case h.finish == "" && !h.content && idle < maxIdleHops:
			next = body.ContinuationToken
			idle++
		}
		if next != "" {
			body.ContinuationToken = next
			continue
		}
		if err == nil && !h.anyFinal && !h.blocked {
			if err = lastErr; err == nil {
				err = errEarlyEnd
			}
		}
		if err != nil {
			return apiloop.Reply{}, err
		}
		if g.text.Len() > 0 {
			g.rep.Parts = append([]apiloop.Part{{Text: g.text.String()}}, g.rep.Parts...)
		}
		return g.rep, nil
	}
}

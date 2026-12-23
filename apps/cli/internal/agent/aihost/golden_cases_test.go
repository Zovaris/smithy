package aihost

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop"
)

func one(body string) []serverReply { return []serverReply{{body: body}} }

// data joins events as "data:" lines, each ended by a blank line.
func data(events ...string) string {
	var b strings.Builder
	for _, e := range events {
		b.WriteString("data: " + e + "\n\n")
	}
	return b.String()
}

func user(parts ...apiloop.Part) apiloop.Message {
	return apiloop.Message{Role: apiloop.RoleUser, Parts: parts}
}

func assistant(parts ...apiloop.Part) apiloop.Message {
	return apiloop.Message{Role: apiloop.RoleAssistant, Parts: parts}
}
func text(s string) apiloop.Part { return apiloop.Part{Text: s} }
func call(id, name, args string) apiloop.Part {
	return apiloop.Part{ToolCall: &apiloop.ToolCall{ID: id, Name: name, Args: json.RawMessage(args)}}
}

func result(id, name, out string, isErr bool) apiloop.Part {
	return apiloop.Part{ToolResult: &apiloop.ToolResult{ID: id, Name: name, Output: out, IsError: isErr}}
}

type namedRequest struct {
	name string
	req  apiloop.Request
}

// requestShapes are the requests each protocol must send unchanged.
func requestShapes() []namedRequest {
	hi := []apiloop.Message{apiloop.UserText("hi")}
	tool := func(name, desc, schema string) apiloop.ToolSpec {
		return apiloop.ToolSpec{Name: name, Description: desc, Schema: json.RawMessage(schema)}
	}
	return []namedRequest{
		{"conversation", req()},
		{"minimal", apiloop.Request{Model: "m-1", Messages: hi}},
		{"no messages", apiloop.Request{Model: "m-1"}},
		{"system only", apiloop.Request{Model: "m-1", System: "be brief"}},
		{"negative max tokens", apiloop.Request{Model: "m-1", Messages: hi, MaxTokens: -5}},
		{"huge max tokens", apiloop.Request{Model: "m-1", Messages: hi, MaxTokens: 1 << 40}},
		{"parallel tools", apiloop.Request{Model: "m-1", Messages: []apiloop.Message{
			user(text("one"), text("two")),
			assistant(text("let me "), text("look"), call("a", "read", `{"p":"x","n":9007199254740993,"f":1.50}`), call("b", "list", `{}`)),
			user(result("a", "read", "ok", false), result("b", "list", "no such file", true), text("and then?")),
			assistant(call("c", "read", ""), text("after")),
			user(result("c", "read", "", false)),
			assistant(text("done")),
			user(text("thanks")),
		}}},
		{"empty parts", apiloop.Request{Model: "m-1", Messages: []apiloop.Message{
			user(), user(text("")), assistant(), assistant(text("")), user(text("x")), {Role: "system", Parts: []apiloop.Part{text("other role")}}, assistant(text("tail")),
		}}},
		{"odd characters", apiloop.Request{Model: "m-1", System: "<b>&\u2028\u2029é 🙂 \"q\" \\ \t\x01", Messages: []apiloop.Message{
			user(text("a<b>&c \u2028 \xff bad utf-8 \x00 nul")), assistant(call("i<d", "n&m", `{"k<":"<&>\u2028é"}`)), user(result("i<d", "n&m", "\xfe<&>\n", false)),
		}}},
		{"odd tool args", apiloop.Request{Model: "m-1", Messages: []apiloop.Message{
			apiloop.UserText("hi"),
			assistant(call("1", "t", `[1,2]`), call("2", "t", `null`), call("3", "t", `not json`), call("4", "t", `"s"`), call("5", "t", `{"a":{"b":[]},"n":null}`), call("", "", `{"a":1}`)),
			user(result("1", "t", "r", false), result("", "", "r", false)),
		}}},
		{"odd schemas", apiloop.Request{Model: "m-1", Messages: hi, Tools: []apiloop.ToolSpec{
			tool("none", "", ""), tool("no type", "d", `{"properties":{"a":{"type":"string","description":"<x> & y"}}}`),
			tool("bad", "d", `{"type":`), tool("array", "d", `[1]`), tool("null", "d", `null`), tool("null type", "d", `{"type":null}`),
			tool("numbers", "d", `{"type":"object","properties":{"n":{"type":"integer","maximum":9007199254740993,"minimum":-1e21,"multipleOf":0.1,"enum":[1.0,1e2]}}}`),
			tool("deep", "d", `{"type":"object","properties":{"o":{"type":"object","properties":{},"required":[],"additionalProperties":false,"default":null}},"required":["o"],"$defs":{"x":{"$ref":"#/$defs/x"}}}`),
			tool("", "no name", `{"type":"object"}`),
		}}},
		{"model with slash", apiloop.Request{Model: "vendor/model-1:free", Messages: hi}},
		{"model with prefix", apiloop.Request{Model: "models/m-1", Messages: hi}},
		{"model with odd characters", apiloop.Request{Model: "a b%20#é+", Messages: hi}},
		{"model with a query", apiloop.Request{Model: "m?x=1&y", Messages: hi}},
		{"model with dots", apiloop.Request{Model: "../../m", Messages: hi}},
		{"no model", apiloop.Request{Messages: hi}},
	}
}

func requestCases(provider, ok string) []goldenCase {
	var out []goldenCase
	for _, r := range requestShapes() {
		out = append(out, goldenCase{name: "request: " + r.name, provider: provider, req: r.req, replies: one(ok)})
	}
	hi := apiloop.Request{Model: "m-1", Messages: []apiloop.Message{apiloop.UserText("hi")}}
	for _, b := range []string{"/", "/v1", "/v1/", "/a/b//", "/v1?x=1", "/v1/?x=1", "/v1#f", "/a%2Fb/c", "ftp://host/", "http://[::1", "://", "/a/../b"} {
		out = append(out, goldenCase{name: "base URL: " + b, provider: provider, base: b, req: hi, replies: one(ok)})
	}
	env := map[string]string{
		"OPENAI_API_KEY": "env-key", "OPENAI_ADMIN_KEY": "env-admin", "OPENAI_ORG_ID": "org-1", "OPENAI_PROJECT_ID": "proj-1",
		"OPENAI_BASE_URL": "http://127.0.0.1:1/", "OPENAI_CUSTOM_HEADERS": "X-Extra: a:b \nbad line\n Openai-Organization : org-2\nAuthorization: Bearer custom\nAccept: text/plain",
		"GOOGLE_API_KEY": "env-google", "GEMINI_API_KEY": "env-gemini", "GOOGLE_GEMINI_BASE_URL": "http://127.0.0.1:1/", "GOOGLE_GENAI_USE_VERTEXAI": "true", "GOOGLE_GENAI_API_VERSION": "v1alpha",
	}
	return append(out,
		goldenCase{name: "environment", provider: provider, env: env, req: hi, replies: one(ok)},
		goldenCase{name: "environment without a key", provider: provider, key: "-", env: env, req: hi, replies: one(ok)},
		goldenCase{name: "environment admin key only", provider: provider, key: "-", env: map[string]string{"OPENAI_ADMIN_KEY": "env-admin"}, req: hi, replies: one(ok)},
		goldenCase{name: "environment beta version", provider: provider, env: map[string]string{"GOOGLE_GENAI_API_VERSION": "beta"}, req: hi, replies: one(ok)},
		goldenCase{name: "no key", provider: provider, key: "-", req: hi, replies: one(ok)},
		goldenCase{name: "redirect on the same host", provider: provider, req: hi, replies: []serverReply{{status: 307, header: map[string]string{"Location": "/moved?y=1"}}, {body: ok}}},
		goldenCase{name: "redirect 303", provider: provider, req: hi, replies: []serverReply{{status: 303, header: map[string]string{"Location": "/moved"}}, {body: ok}}},
		goldenCase{name: "redirect without a location", provider: provider, req: hi, replies: []serverReply{{status: 304}}},
	)
}

// errorCases are the HTTP failures each protocol maps to an error event.
func errorCases(provider string) []goldenCase {
	js := map[string]string{"Content-Type": "application/json"}
	var out []goldenCase
	add := func(name string, r serverReply) {
		out = append(out, goldenCase{name: "error: " + name, provider: provider, req: req(), replies: []serverReply{r}})
	}
	for _, code := range []int{400, 401, 403, 404, 408, 409, 413, 422, 429, 500, 502, 503, 504, 529, 599} {
		add(fmt.Sprint("HTTP ", code), serverReply{status: code, header: js, body: fmt.Sprintf(`{"error":{"code":%d,"message":"why %d","status":"SOME_STATUS","type":"t","param":null}}`, code, code)})
	}
	msg := `{"error":{"message":"m","type":"t","code":"c"}}`
	for _, v := range []string{"7", " 7 ", "0", "-3", "1.5", "Wed, 21 Oct 2099 07:28:00 GMT", "soon"} {
		add("Retry-After "+v, serverReply{status: 429, header: map[string]string{"Retry-After": v}, body: msg})
	}
	add("retry-after-ms", serverReply{status: 429, header: map[string]string{"Retry-After-Ms": "1500", "X-Should-Retry": "true"}, body: msg})
	add("context length", serverReply{status: 400, header: js, body: `{"error":{"message":"This model's maximum context length is 128000 tokens.","type":"invalid_request_error","param":"messages","code":"context_length_exceeded"}}`})
	add("empty body", serverReply{status: 500})
	add("plain text", serverReply{status: 502, header: map[string]string{"Content-Type": "text/plain"}, body: "bad gateway\n"})
	add("html", serverReply{status: 503, header: map[string]string{"Content-Type": "text/html"}, body: "<html>busy</html>"})
	add("no error field", serverReply{status: 500, header: js, body: `{"detail":"x"}`})
	add("string error", serverReply{status: 400, header: js, body: `{"error":"model \"m-1\" not found"}`})
	add("null error", serverReply{status: 400, header: js, body: `{"error":null}`})
	add("array body", serverReply{status: 400, header: js, body: `[{"error":{"code":400,"message":"in a list","status":"INVALID_ARGUMENT"}}]`})
	add("details", serverReply{status: 429, header: js, body: `{"error":{"code":429,"message":"quota","status":"RESOURCE_EXHAUSTED","details":[{"@type":"type.googleapis.com/google.rpc.RetryInfo","retryDelay":"30s"}]}}`})
	add("code differs from the status", serverReply{status: 500, header: js, body: `{"error":{"code":400,"message":"m"}}`})
	add("no code", serverReply{status: 503, header: js, body: `{"error":{"message":"busy","status":"UNAVAILABLE"}}`})
	add("cut body", serverReply{status: 500, header: js, body: `{"error":{"mess`, cut: true})
	return out
}

// framingCases send the events in ev through every legal and broken SSE framing.
func framingCases(provider string, ev []string) []goldenCase {
	lf := data(ev...)
	c := func(name, body string) goldenCase {
		return goldenCase{name: "framing: " + name, provider: provider, req: req(), replies: one(body)}
	}
	cut := c("cut connection", lf[:len(lf)/2])
	cut.replies[0].cut = true
	cutStart := c("cut before any event", "")
	cutStart.replies[0].cut = true
	return []goldenCase{
		c("lf", lf),
		c("crlf", strings.ReplaceAll(lf, "\n", "\r\n")),
		c("no space after the colon", strings.ReplaceAll(lf, "data: ", "data:")),
		c("extra blank lines", "\n\n"+strings.ReplaceAll(lf, "\n\n", "\n\n\n\n")),
		c("comments", ": keep-alive\n\n"+strings.ReplaceAll(lf, "data: ", ": keep-alive\ndata: ")),
		c("event, id and retry fields", strings.ReplaceAll(lf, "data: ", "event: message\nid: 1\nretry: 10\ndata: ")),
		c("no blank line at the end", strings.TrimRight(lf, "\n")),
		c("one newline at the end", strings.TrimRight(lf, "\n")+"\n"),
		c("data over two lines", strings.Replace(lf, `,"`, ",\ndata: \"", 1)),
		c("bad json", data(ev[0], `{"broken":`)),
		c("empty data", "data:\n\n"+lf),
		c("json null", data("null")+lf),
		c("json array", data("[]")+lf),
		c("empty object", data("{}")+lf),
		c("nothing at all", ""),
		c("error json without data", `{"error":{"code":503,"message":"overloaded","status":"UNAVAILABLE"}}`),
		c("indented error json without data", "{\n  \"error\": {\n    \"code\": 503,\n    \"message\": \"overloaded\"\n  }\n}\n"),
		c("html with status 200", "<html>\n<p>log in</p>\n</html>\n"),
		c("done only", data("[DONE]")),
		c("done after the events", lf+data("[DONE]", ev[0])),
		c("one event then the end", data(ev[0])),
		cut, cutStart,
	}
}

func long(n int) string { return strings.Repeat("0123456789abcdef", n/16) }

func goldenCases() map[string][]goldenCase {
	return map[string][]goldenCase{"chat": chatCases(), "responses": responsesCases(), "gemini": geminiCases(), "anthropic": anthropicCases()}
}

func chatCases() []goldenCase {
	chunk := func(rest string) string {
		return `{"id":"x","object":"chat.completion.chunk","created":1,"model":"m-1",` + rest + `}`
	}
	delta := func(d, finish string) string {
		return chunk(`"choices":[{"index":0,"delta":` + d + `,"finish_reason":` + finish + `}]`)
	}
	use := func(u string) string { return chunk(`"choices":[],"usage":` + u) }
	ev := []string{
		delta(`{"role":"assistant","content":""}`, "null"), delta(`{"content":"hel"}`, "null"), delta(`{"content":"lo"}`, "null"),
		delta(`{}`, `"stop"`), use(`{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15,"prompt_tokens_details":{"cached_tokens":4}}`),
	}
	const done = "[DONE]"
	out := requestCases("deepseek", data(append(ev, done)...))
	out = append(out, errorCases("deepseek")...)
	out = append(out, framingCases("deepseek", ev)...)
	add := func(name string, events ...string) {
		out = append(out, goldenCase{name: "stream: " + name, provider: "openrouter", req: req(), replies: one(data(events...))})
	}
	tool := func(s string) string { return delta(`{"tool_calls":[`+s+`]}`, "null") }
	add("split tool arguments", delta(`{"role":"assistant","content":null}`, "null"),
		tool(`{"index":0,"id":"c1","type":"function","function":{"name":"echo","arguments":""}}`), tool(`{"index":0,"function":{"arguments":"{\"s\""}}`),
		tool(`{"index":0,"function":{"arguments":":1}"}}`), delta(`{}`, `"tool_calls"`), done)
	add("parallel tools interleaved", tool(`{"index":0,"id":"c1","type":"function","function":{"name":"a","arguments":"{\"x\":"}},{"index":1,"id":"c2","type":"function","function":{"name":"b","arguments":"{"}}`),
		tool(`{"index":1,"function":{"arguments":"}"}}`), tool(`{"index":0,"function":{"arguments":"1}"}}`), delta(`{}`, `"tool_calls"`), done)
	add("tool without an index", tool(`{"id":"c1","function":{"name":"a","arguments":"{}"}}`), delta(`{}`, `"tool_calls"`), done)
	add("tool index -1", tool(`{"index":-1,"id":"c1","function":{"name":"a","arguments":"{}"}}`), delta(`{}`, `"tool_calls"`), done)
	add("tool index -1 then more", tool(`{"index":-1,"id":"c1","function":{"name":"a","arguments":"{"}}`), tool(`{"index":-1,"function":{"arguments":"}"}}`), delta(`{}`, `"tool_calls"`), done)
	add("tool index -2", tool(`{"index":-2,"id":"c1","function":{"name":"a","arguments":"{}"}}`), delta(`{"content":"x"}`, `"stop"`), done)
	add("sparse tool index", tool(`{"index":2,"id":"c1","function":{"name":"a","arguments":"{}"}}`), delta(`{}`, `"tool_calls"`), done)
	add("tool index 127", tool(`{"index":127,"id":"c1","function":{"name":"a","arguments":"{}"}}`), delta(`{}`, `"tool_calls"`), done)
	add("tool index 128", tool(`{"index":128,"id":"c1","function":{"name":"a","arguments":"{}"}}`), delta(`{"content":"x"}`, `"tool_calls"`), done)
	add("tool index from one", tool(`{"index":1,"id":"c1","function":{"name":"a","arguments":"{}"}}`), delta(`{}`, `"tool_calls"`), done)
	add("tool name in pieces", tool(`{"index":0,"id":"c1","function":{"name":"ec","arguments":""}}`), tool(`{"index":0,"id":"c2","function":{"name":"ho"}}`), delta(`{}`, `"tool_calls"`), done)
	add("tool with empty arguments", tool(`{"index":0,"id":"c1","function":{"name":"a","arguments":""}}`), delta(`{}`, `"tool_calls"`), done)
	add("tool with object arguments", tool(`{"index":0,"id":"c1","function":{"name":"a","arguments":{"s":1}}}`), delta(`{}`, `"tool_calls"`), done)
	add("tool with bad arguments", tool(`{"index":0,"id":"c1","function":{"name":"a","arguments":"{\"s\":"}}`), delta(`{}`, `"length"`), done)
	add("tool with finish stop", tool(`{"index":0,"id":"c1","function":{"name":"a","arguments":"{}"}}`), delta(`{}`, `"stop"`), done)
	add("text and tool", ev[1], tool(`{"index":0,"id":"c1","function":{"name":"a","arguments":"{}"}}`), ev[2], delta(`{}`, `"tool_calls"`), done)
	add("tool on choice 1", chunk(`"choices":[{"index":1,"delta":{"tool_calls":[{"index":0,"id":"c1","function":{"name":"a","arguments":"{}"}}]},"finish_reason":"tool_calls"},{"index":0,"delta":{"content":"A"},"finish_reason":"stop"}]`), done)
	add("tool with a null name", tool(`{"index":0,"id":"c1","function":{"name":"a","arguments":"{"}}`), tool(`{"index":0,"id":null,"function":{"name":null,"arguments":"}"}}`), delta(`{}`, `"tool_calls"`), done)
	add("two far tool indices", tool(`{"index":100,"id":"c1","function":{"name":"a","arguments":"{}"}},{"index":200,"id":"c2","function":{"name":"b","arguments":"{}"}}`), delta(`{"content":"x"}`, `"stop"`), done)
	add("reasoning", delta(`{"reasoning_content":"hmm","reasoning":"hmm"}`, "null"), delta(`{"content":"x"}`, `"stop"`), use(`{"prompt_tokens":10,"completion_tokens":50,"completion_tokens_details":{"reasoning_tokens":40}}`), done)
	add("refusal", delta(`{"refusal":"I can't"}`, "null"), delta(`{"refusal":" help"}`, `"stop"`), done)
	add("content filter", delta(`{"content":"x"}`, `"content_filter"`), done)
	add("length", delta(`{"content":"x"}`, `"length"`), done)
	add("finish then empty finish", delta(`{"content":"x"}`, `"length"`), delta(`{"content":"y"}`, "null"), done)
	add("finish then usage chunk with a choice", delta(`{"content":"x"}`, `"length"`), chunk(`"choices":[{"index":0,"delta":{},"finish_reason":"length"}],"usage":{"prompt_tokens":3,"completion_tokens":2}`), done)
	add("two choices", chunk(`"choices":[{"index":1,"delta":{"content":"B"},"finish_reason":"length"},{"index":0,"delta":{"content":"A"},"finish_reason":"stop"}]`), done)
	add("only choice 1", chunk(`"choices":[{"index":1,"delta":{"content":"B"},"finish_reason":"stop"}]`), done)
	add("choice index out of range", chunk(`"choices":[{"index":128,"delta":{"content":"B"},"finish_reason":"stop"}]`), delta(`{"content":"x"}`, `"stop"`), done)
	add("negative choice index", chunk(`"choices":[{"index":-1,"delta":{"content":"B"},"finish_reason":"stop"}]`), delta(`{"content":"x"}`, `"stop"`), done)
	add("chunk with another id", ev[1], `{"id":"y","choices":[{"index":0,"delta":{"content":"zz"}}]}`, ev[2], ev[3], done)
	add("chunk without an id", ev[1], `{"choices":[{"index":0,"delta":{"content":"zz"}}]}`, ev[2], ev[3], done)
	add("no ids", `{"choices":[{"index":0,"delta":{"content":"a"}}]}`, `{"choices":[{"index":0,"delta":{"content":"b"},"finish_reason":"stop"}]}`, `{"choices":[],"usage":{"prompt_tokens":3,"completion_tokens":1}}`, done)
	add("id appears late", `{"choices":[{"index":0,"delta":{"content":"a"}}]}`, delta(`{"content":"b"}`, `"stop"`), done)
	add("cost", ev[1], ev[3], use(`{"prompt_tokens":10,"completion_tokens":5,"cost":0.25}`), done)
	add("cost zero", ev[1], ev[3], use(`{"prompt_tokens":10,"completion_tokens":5,"cost":0}`), done)
	add("cost null", ev[1], ev[3], use(`{"prompt_tokens":10,"completion_tokens":5,"cost":null}`), done)
	add("cost string", ev[1], ev[3], use(`{"prompt_tokens":10,"completion_tokens":5,"cost":"0.5"}`), done)
	add("cost exponent", ev[1], ev[3], use(`{"prompt_tokens":10,"completion_tokens":5,"cost":1.5e-7}`), done)
	add("usage null then set", chunk(`"choices":[{"index":0,"delta":{"content":"x"},"finish_reason":"stop"}],"usage":null`), use(`{"prompt_tokens":10,"completion_tokens":5}`), done)
	add("usage twice", ev[1], ev[3], use(`{"prompt_tokens":10,"completion_tokens":5,"prompt_tokens_details":{"cached_tokens":4}}`), use(`{"prompt_tokens":1,"completion_tokens":2,"prompt_tokens_details":{"cached_tokens":1}}`), done)
	add("usage odd types", ev[1], ev[3], use(`{"prompt_tokens":"10","completion_tokens":5.0,"prompt_tokens_details":{"cached_tokens":"4"}}`), done)
	add("usage wrong types", ev[1], ev[3], use(`{"prompt_tokens":{},"completion_tokens":"many","prompt_tokens_details":[]}`), done)
	add("usage fractions", ev[1], ev[3], use(`{"prompt_tokens":10.7,"completion_tokens":1e2,"prompt_tokens_details":{"cached_tokens":true}}`), done)
	add("cached null", ev[1], ev[3], use(`{"prompt_tokens":10,"completion_tokens":5,"prompt_tokens_details":{"cached_tokens":null}}`), done)
	add("cached details null with hits", ev[1], ev[3], use(`{"prompt_tokens":10,"completion_tokens":5,"prompt_tokens_details":null,"prompt_cache_hit_tokens":3}`), done)
	add("cached over the prompt", ev[1], ev[3], use(`{"prompt_tokens":10,"completion_tokens":5,"prompt_tokens_details":{"cached_tokens":11}}`), done)
	add("cached negative", ev[1], ev[3], use(`{"prompt_tokens":10,"completion_tokens":5,"prompt_tokens_details":{"cached_tokens":-1}}`), done)
	add("cache hits negative", ev[1], ev[3], use(`{"prompt_tokens":10,"completion_tokens":5,"prompt_cache_hit_tokens":-1}`), done)
	add("cache hits string", ev[1], ev[3], use(`{"prompt_tokens":10,"completion_tokens":5,"prompt_cache_hit_tokens":"3"}`), done)
	add("content odd types", delta(`{"content":5}`, "null"), delta(`{"content":true}`, "null"), delta(`{"content":["a"]}`, "null"), delta(`{"content":{"a":1}}`, "null"), ev[3], done)
	add("choices wrong types", chunk(`"choices":{}`), chunk(`"choices":null`), chunk(`"choices":[null]`), chunk(`"choices":[5]`), chunk(`"choices":[{"index":0,"delta":null,"finish_reason":7}]`), ev[1], ev[3], done)
	add("escapes", delta(`{"content":"\u00e9\ud83d\ude42\n\u0000 \ud83d <&> \/"}`, `"stop"`), done)
	add("invalid utf-8", delta("{\"content\":\"a\xffb\"}", `"stop"`), done)
	add("duplicate keys", delta(`{"content":"a","content":"b"}`, `"stop"`), done)
	add("key case", `{"ID":"x","Choices":[{"index":0,"delta":{"Content":"no"}}],"choices":[{"index":0,"delta":{"content":"yes"},"finish_reason":"stop"}]}`, done)
	add("error mid-stream", ev[1], chunk(`"error":{"code":502,"message":"Provider disconnected unexpectedly"},"choices":[{"index":0,"delta":{"content":""},"finish_reason":"error"}]`))
	add("error string mid-stream", ev[1], `{"error":"boom"}`)
	add("error null mid-stream", ev[1], chunk(`"error":null,"choices":[{"index":0,"delta":{"content":"lo"},"finish_reason":"stop"}]`), done)
	add("error 429 mid-stream", `{"error":{"code":429,"message":"rate limited"}}`)
	add("ends without a finish reason", ev[1], ev[2])
	add("ends without a finish reason but done", ev[1], ev[2], done)
	add("ends without done", ev...)
	add("ends in the middle of a tool", tool(`{"index":0,"id":"c1","function":{"name":"a","arguments":"{\"s\":"}}`))
	add("long line", delta(`{"content":"`+long(3<<20)+`"}`, `"stop"`), done)
	add("line over 32 MB", delta(`{"content":"`+long(33<<20)+`"}`, `"stop"`), done)
	out = append(out, goldenCase{name: "stream: json content type", provider: "deepseek", req: req(), replies: []serverReply{{header: map[string]string{"Content-Type": "application/json"}, body: data(append(ev, done)...)}}})
	for _, p := range []string{"openrouter", "ollama"} {
		out = append(out, goldenCase{name: "provider: " + p, provider: p, key: map[string]string{"ollama": "-"}[p], base: "/v1", req: req(), replies: one(data(append(ev, done)...))})
	}
	return out
}

func responsesCases() []goldenCase {
	txt := func(s string) string {
		return `{"type":"response.output_text.delta","item_id":"i","output_index":0,"content_index":0,"delta":` + s + `,"sequence_number":1}`
	}
	end := func(kind, rest string) string {
		return `{"type":"response.` + kind + `","sequence_number":3,"response":{"id":"r","object":"response","model":"m-1",` + rest + `}}`
	}
	msg := `{"type":"message","id":"i","role":"assistant","status":"completed","content":[{"type":"output_text","text":"hello","annotations":[]}]}`
	fn := func(id, args string) string {
		return `{"type":"function_call","id":"f` + id + `","call_id":"` + id + `","name":"echo","arguments":` + args + `,"status":"completed"}`
	}
	use := `"usage":{"input_tokens":10,"input_tokens_details":{"cached_tokens":4},"output_tokens":5,"output_tokens_details":{"reasoning_tokens":3},"total_tokens":15}`
	ev := []string{
		`{"type":"response.created","sequence_number":0,"response":{"id":"r","status":"in_progress","output":[]}}`, txt(`"hel"`), txt(`"lo"`),
		end("completed", `"status":"completed","output":[`+msg+`],`+use),
	}
	out := requestCases("openai", data(ev...))
	out = append(out, errorCases("openai")...)
	out = append(out, framingCases("openai", ev)...)
	add := func(name string, events ...string) {
		out = append(out, goldenCase{name: "stream: " + name, provider: "openai", req: req(), replies: one(data(events...))})
	}
	add("all event kinds", ev[0], `{"type":"response.in_progress","response":{"id":"r"}}`, `{"type":"response.output_item.added","output_index":0,"item":{"type":"reasoning","id":"rs","summary":[]}}`,
		`{"type":"response.reasoning_summary_text.delta","item_id":"rs","output_index":0,"summary_index":0,"delta":"think"}`, `{"type":"response.reasoning_text.delta","item_id":"rs","delta":"think"}`,
		`{"type":"response.content_part.added","part":{"type":"output_text","text":""}}`, txt(`"hello"`), `{"type":"response.output_text.done","text":"hello"}`,
		`{"type":"response.function_call_arguments.delta","item_id":"f","output_index":1,"delta":"{\"s\""}`, `{"type":"response.function_call_arguments.delta","item_id":"f","output_index":1,"delta":":1}"}`,
		`{"type":"response.function_call_arguments.done","item_id":"f","output_index":1,"arguments":"{\"s\":1}"}`, `{"type":"response.brand_new.event","x":[1]}`,
		end("completed", `"status":"completed","output":[{"type":"reasoning","id":"rs","summary":[{"type":"summary_text","text":"think"}]},`+msg+`,`+fn("c1", `"{\"s\":1}"`)+`],`+use))
	add("parallel tools", end("completed", `"status":"completed","output":[`+fn("c1", `"{\"s\":1}"`)+`,`+fn("c2", `"{}"`)+`],`+use))
	add("tool with empty arguments", end("completed", `"status":"completed","output":[`+fn("c1", `""`)+`]`))
	add("tool with object arguments", end("completed", `"status":"completed","output":[`+fn("c1", `{"s":1}`)+`]`))
	add("tool with null arguments", end("completed", `"status":"completed","output":[`+fn("c1", `null`)+`]`))
	add("tool with bad arguments", end("completed", `"status":"completed","output":[`+fn("c1", `"{\"s\""`)+`]`))
	add("incomplete", txt(`"hel"`), end("incomplete", `"status":"incomplete","incomplete_details":{"reason":"max_output_tokens"},"output":[`+msg+`],`+use))
	add("incomplete with a tool", end("incomplete", `"status":"incomplete","incomplete_details":{"reason":"max_output_tokens"},"output":[`+fn("c1", `"{\"s\""`)+`],`+use))
	add("incomplete content filter", end("incomplete", `"status":"incomplete","incomplete_details":{"reason":"content_filter"},"output":[],`+use))
	add("refusal", `{"type":"response.refusal.delta","delta":"I can't"}`, end("completed", `"status":"completed","output":[{"type":"message","id":"i","role":"assistant","content":[{"type":"refusal","refusal":"I can't"}]}],`+use))
	add("several texts", txt(`"a"`), txt(`"b"`), end("completed", `"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"a"},{"type":"output_text","text":""},{"type":"output_text","text":"b"}]},`+msg+`]`))
	add("no output", end("completed", `"status":"completed"`))
	add("null output", end("completed", `"status":"completed","output":null,"usage":null`))
	add("unknown items", end("completed", `"status":"completed","output":[{"type":"web_search_call","id":"w"},null,5,{"type":"message","content":null},{"type":"message","content":"text"},`+msg+`]`))
	for _, u := range []string{
		`"input_tokens":200,"output_tokens":2,"input_tokens_details":{"cached_tokens":0,"cache_write_tokens":150}`,
		`"input_tokens":200,"output_tokens":2,"input_tokens_details":{"cached_tokens":50,"cache_write_tokens":150}`,
		`"input_tokens":200,"output_tokens":2,"input_tokens_details":{"cached_tokens":100,"cache_write_tokens":150}`,
		`"input_tokens":10,"output_tokens":2,"input_tokens_details":{"cached_tokens":11}`,
		`"input_tokens":10,"output_tokens":2,"input_tokens_details":{"cached_tokens":-1}`,
		`"input_tokens":10,"output_tokens":2,"input_tokens_details":{"cached_tokens":null}`,
		`"input_tokens":10,"output_tokens":2,"input_tokens_details":null`,
		`"input_tokens":"10","output_tokens":2.0,"input_tokens_details":{"cached_tokens":"3"}`,
		`"input_tokens":{},"output_tokens":"x"`,
	} {
		add("usage "+u, end("completed", `"status":"completed","prompt_cache_options":{"mode":"implicit","ttl":"30m"},"output":[`+msg+`],"usage":{`+u+`}`))
	}
	add("cache with another ttl", end("completed", `"status":"completed","prompt_cache_options":{"ttl":"24h"},"output":[`+msg+`],`+use))
	add("text odd types", txt(`5`), txt(`null`), txt(`["a"]`), txt(`{"a":1}`), ev[3])
	add("escapes", txt(`"\u00e9\ud83d\ude42\n <&>"`), end("completed", `"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"\u00e9\ud83d\ude42\n <&>"}]}]`))
	add("events after completed", append(ev, txt(`"late"`))...)
	add("completed twice", ev[3], end("completed", `"status":"completed","output":[]`))
	add("failed", txt(`"hel"`), end("failed", `"status":"failed","error":{"code":"server_error","message":"The model failed to generate a response."},"output":[]`))
	add("failed rate limit", end("failed", `"status":"failed","error":{"code":"rate_limit_exceeded","message":"slow down"}`))
	add("error event", txt(`"hel"`), `{"type":"error","code":"ERR_SOMETHING","message":"Something went wrong","param":null,"sequence_number":1}`)
	add("error event with an error object", `{"type":"error","error":{"type":"invalid_request_error","code":"context_length_exceeded","message":"Your input exceeds the context window of this model."}}`)
	add("ends without completed", ev[:3]...)
	add("ends without completed but done", ev[0], ev[1], "[DONE]")
	add("long line", txt(`"`+long(3<<20)+`"`), ev[3])
	return out
}

func geminiCases() []goldenCase {
	cand := func(parts, rest string) string {
		return `{"candidates":[{"content":{"role":"model","parts":[` + parts + `]}` + rest + `}]}`
	}
	const stop = `,"finishReason":"STOP"`
	use := `"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":5,"cachedContentTokenCount":4,"thoughtsTokenCount":2,"totalTokenCount":17}`
	ev := []string{cand(`{"text":"hel"}`, `,"index":0`), cand(`{"text":"lo"}`, ""), `{"candidates":[{"content":{"role":"model","parts":[{"text":""}]},"finishReason":"STOP"}],` + use + `,"modelVersion":"m-1","responseId":"r"}`}
	out := requestCases("gemini", data(ev...))
	out = append(out, errorCases("gemini")...)
	out = append(out, framingCases("gemini", ev)...)
	add := func(name string, events ...string) {
		out = append(out, goldenCase{name: "stream: " + name, provider: "gemini", req: req(), replies: one(data(events...))})
	}
	fn := func(id, args string) string {
		if id != "" {
			id = `"id":"` + id + `",`
		}
		return `{"functionCall":{` + id + `"name":"echo"` + args + `}}`
	}
	add("tools with and without ids", cand(fn("", `,"args":{"s":1}`)+`,`+fn("x", `,"args":{"b":2,"a":[1,2.50,1e21,9007199254740993]}`), ""), cand(fn("", "")+`,`+fn("", `,"args":{}`)+`,`+fn("", `,"args":null`), stop))
	add("text around tools", cand(`{"text":"a"},`+fn("", `,"args":{"h":"<&>"}`)+`,{"text":"b"}`, stop))
	add("thoughts", cand(`{"text":"hmm","thought":true},{"text":"x","thoughtSignature":"c2ln"},{"thoughtSignature":"c2ln"}`, stop))
	add("tool with a thought signature", cand(`{"functionCall":{"name":"echo","args":{}},"thoughtSignature":"c2ln","thought":true}`, stop))
	add("bad thought signature", cand(`{"text":"x","thoughtSignature":"***"}`, stop))
	add("other parts", cand(`{"inlineData":{"mimeType":"image/png","data":"AAAA"}},{"executableCode":{"language":"PYTHON","code":"1"}},{"text":"x"},{"brandNew":{"a":1}},null`, stop))
	add("max tokens", cand(`{"text":"x"}`, `,"finishReason":"MAX_TOKENS"`))
	add("max tokens then a tool", cand(`{"text":"x"}`, `,"finishReason":"MAX_TOKENS"`), cand(fn("", ""), ""))
	add("max tokens with a tool", cand(fn("", ""), `,"finishReason":"MAX_TOKENS"`))
	for _, r := range []string{"SAFETY", "MALFORMED_FUNCTION_CALL", "BRAND_NEW", "FINISH_REASON_UNSPECIFIED"} {
		add("finish "+r, cand(`{"text":"x"}`, `,"finishReason":"`+r+`","finishMessage":"why"`))
	}
	add("no content", `{"candidates":[{"finishReason":"SAFETY","safetyRatings":[{"category":"HARM_CATEGORY_HARASSMENT","probability":"HIGH","blocked":true}]}],`+use+`}`)
	add("prompt blocked", `{"promptFeedback":{"blockReason":"PROHIBITED_CONTENT","safetyRatings":[]},`+use+`}`)
	add("two candidates", `{"candidates":[{"content":{"parts":[{"text":"A"}]},"finishReason":"STOP"},{"content":{"parts":[{"text":"B"}]},"finishReason":"MAX_TOKENS"}]}`)
	add("empty candidates", `{"candidates":[]}`, `{"candidates":null}`, cand(`{"text":"x"}`, stop))
	add("null candidate", `{"candidates":[null]}`, cand(`{"text":"x"}`, stop))
	add("citations", cand(`{"text":"x"}`, stop+`,"citationMetadata":{"citationSources":[{"startIndex":1,"uri":"u"}]},"groundingMetadata":{"webSearchQueries":["q"]}`))
	add("usage every chunk", `{"candidates":[{"content":{"parts":[{"text":"a"}]}}],"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":1}}`, `{"candidates":[{"content":{"parts":[{"text":"b"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":3,"cachedContentTokenCount":10}}`)
	add("usage null", cand(`{"text":"x"}`, stop), `{"usageMetadata":null}`)
	add("usage string", `{"usageMetadata":{"promptTokenCount":"10"}}`, cand(`{"text":"x"}`, stop))
	add("usage float", `{"usageMetadata":{"promptTokenCount":10.5}}`, cand(`{"text":"x"}`, stop))
	add("text number", cand(`{"text":5}`, stop))
	add("candidates object", `{"candidates":{}}`)
	add("key case", `{"Candidates":[{"content":{"parts":[{"text":"no"}]}}],"candidates":[{"content":{"parts":[{"Text":"yes"}]},"finishReason":"STOP"}]}`)
	add("escapes", cand(`{"text":"\u00e9\ud83d\ude42\n <&>"}`, stop))
	add("error mid-stream", ev[0], `{"error":{"code":503,"message":"overloaded","status":"UNAVAILABLE"}}`)
	add("error 400 mid-stream", ev[0], `{"error":{"code":400,"message":"The input token count exceeds the maximum","status":"INVALID_ARGUMENT","details":[{"a":1}]}}`)
	add("error first", `{"error":{"code":429,"message":"quota","status":"RESOURCE_EXHAUSTED"}}`)
	add("error string mid-stream", ev[0], `{"error":"boom"}`)
	add("ends without a finish reason", ev[0], ev[1])
	add("ends without a finish reason but usage", ev[0], `{`+use+`}`)
	add("long line", cand(`{"text":"`+long(3<<20)+`"}`, stop))

	// Automatic continuation: a stream that ends with a token goes on in a second request.
	multi := func(name string, rs ...serverReply) {
		out = append(out, goldenCase{name: "continuation: " + name, provider: "gemini", req: req(), replies: rs})
	}
	hop := func(text, reason, token string) serverReply {
		rest := ""
		if reason != "" {
			rest += `,"finishReason":"` + reason + `"`
		}
		if token != "" {
			rest += `,"continuationToken":"` + token + `"`
		}
		return serverReply{body: data(`{"candidates":[{"content":{"parts":[{"text":"` + text + `"}]}` + rest + `}],"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":3,"cachedContentTokenCount":4,"thoughtsTokenCount":1}}`)}
	}
	cut := func(r serverReply) serverReply { r.cut = true; return r }
	none := serverReply{}
	bad := serverReply{status: 503, body: `{"error":{"code":503,"message":"busy","status":"UNAVAILABLE"}}`}
	multi("two hops", hop("a", "CONTINUATION", "dDE="), hop("b", "STOP", ""))
	multi("three hops", hop("a", "CONTINUATION", "dDE="), hop("b", "CONTINUATION", "dDI="), hop("c", "MAX_TOKENS", ""))
	multi("same token again", hop("a", "CONTINUATION", "dDE="), hop("b", "CONTINUATION", "dDE="), hop("c", "STOP", ""))
	multi("no token", hop("a", "CONTINUATION", ""), hop("b", "STOP", ""))
	multi("token with stop", hop("a", "STOP", "dDE="), hop("b", "STOP", ""))
	multi("token without a reason", hop("a", "", "dDE="), hop("b", "STOP", ""))
	multi("cut after a token", cut(hop("a", "", "dDE=")), hop("b", "STOP", ""))
	multi("cut without a token", cut(hop("a", "", "")), hop("b", "STOP", ""))
	multi("rejected second hop", hop("a", "CONTINUATION", "dDE="), bad, hop("b", "STOP", ""))
	multi("empty second hop", hop("a", "CONTINUATION", "dDE="), none, hop("b", "STOP", ""))
	multi("empty hops until it gives up", hop("a", "CONTINUATION", "dDE="), none, none, none, none, none, none)
	multi("cut then empty hops", cut(hop("a", "", "dDE=")), none, none, none, none, none, none)
	multi("cut hops until it gives up", hop("a", "", "dDE="), cut(none), cut(none), cut(none), cut(none), cut(none))
	multi("prompt feedback stops it", serverReply{body: data(`{"promptFeedback":{"blockReason":"OTHER"},"candidates":[{"continuationToken":"dDE="}]}`)}, hop("b", "STOP", ""))
	multi("error event after a token", serverReply{body: hop("a", "", "dDE=").body + data(`{"error":{"code":503,"message":"busy"}}`)}, hop("b", "STOP", ""))
	multi("later chunk without a token", serverReply{body: hop("a", "", "dDE=").body + hop("b", "", "").body}, hop("c", "STOP", ""))
	multi("usage only in the first hop", hop("a", "CONTINUATION", "dDE="), serverReply{body: data(cand(`{"text":"b"}`, stop))})
	multi("cut then progress then empty", cut(hop("a", "", "dDE=")), hop("b", "", "dDI="), none, none, none, none)
	return out
}

// anthropicCases pin the client that still uses its SDK, so a dependency bump shows here too.
func anthropicCases() []goldenCase {
	ev := func(kind, rest string) string {
		return "event: " + kind + "\ndata: {\"type\":\"" + kind + "\"" + rest + "}\n\n"
	}
	ok := ev("message_start", `,"message":{"id":"m","type":"message","role":"assistant","model":"m-1","content":[],"stop_reason":null,"usage":{"input_tokens":6,"output_tokens":0,"cache_read_input_tokens":4}}`) +
		ev("ping", "") + ev("content_block_start", `,"index":0,"content_block":{"type":"text","text":""}`) + ev("content_block_delta", `,"index":0,"delta":{"type":"text_delta","text":"hello"}`) +
		ev("content_block_stop", `,"index":0`) + ev("message_delta", `,"delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":5}`) + ev("message_stop", "")
	early, _, _ := strings.Cut(ok, "event: message_delta")
	var out []goldenCase
	for _, r := range requestShapes() {
		out = append(out, goldenCase{name: "request: " + r.name, provider: "anthropic", req: r.req, replies: one(ok)})
	}
	out = append(out, errorCases("anthropic")...)
	return append(out,
		goldenCase{name: "stream: ends early", provider: "anthropic", req: req(), replies: one(early)},
		goldenCase{name: "stream: error event", provider: "anthropic", req: req(), replies: one(ev("error", `,"error":{"type":"overloaded_error","message":"Overloaded"}`))})
}

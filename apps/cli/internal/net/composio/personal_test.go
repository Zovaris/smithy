package composio

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

const table = `# Toolkits

| Toolkit | Slug | Tools | Triggers | Auth | Managed App |
|---------|------|-------|----------|------|-------------|
| [Ably](/toolkits/ably.md) | ` + "`ABLY`" + ` | 25 | 0 | API_KEY | — |
| [Attio](/toolkits/attio.md) | ` + "`ATTIO`" + ` | 9 | 0 | OAUTH2 | Yes |
| [Gmail](/toolkits/gmail.md) | ` + "`GMAIL`" + ` | 63 | 2 | OAUTH2, S2S_OAUTH2 | Yes |
| [Hacker News](/toolkits/hackernews.md) | ` + "`HACKERNEWS`" + ` | 14 | 0 | NO_AUTH | — |
| [Notion](/toolkits/notion.md) | ` + "`NOTION`" + ` | 40 | 1 | OAUTH2, API_KEY | Yes |
| [X](/toolkits/twitter.md) | ` + "`TWITTER`" + ` | 87 | 0 | OAUTH2 | No |
`

// connectServer is a stand-in for Composio's MCP server: say answers a tool's call with its result.
type connectServer struct {
	say  func(tool string, args map[string]any) string
	code int
	json bool // answer with JSON and not with events
	did  []string
	args []map[string]any
}

func (s *connectServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/toolkits.md" {
		if r.Header.Get("x-consumer-api-key") != "" {
			w.WriteHeader(400) // the list is public: the key has no business there
		}
		_, _ = io.WriteString(w, table)
		return
	}
	if s.code != 0 || r.Header.Get("x-consumer-api-key") != "ck_the-key" || r.Header.Get("x-api-key") != "" {
		w.WriteHeader(max(s.code, 401))
		_, _ = io.WriteString(w, `{"error":"Authorization required","reason":"ck_the-key"}`)
		return
	}
	var q struct {
		Params struct {
			Name      string
			Arguments map[string]any
		}
	}
	_ = json.NewDecoder(r.Body).Decode(&q)
	s.did, s.args = append(s.did, q.Params.Name), append(s.args, q.Params.Arguments)
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "result": map[string]any{"content": []any{map[string]any{"type": "text", "text": s.say(q.Params.Name, q.Params.Arguments)}}}})
	if s.json {
		_, _ = w.Write(b)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	_, _ = io.WriteString(w, ": connected\n\nevent: message\ndata: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/progress\"}\n\nevent: message\ndata: "+string(b)+"\n\n")
}

func personal(t *testing.T, say func(string, map[string]any) string) (API, *connectServer) {
	t.Helper()
	f := &connectServer{say: say}
	s := httptest.NewServer(f)
	t.Cleanup(s.Close)
	return New("ck_the-key", s.URL, &Catalog{}), f
}

func TestTheKeyPicksTheClient(t *testing.T) {
	if _, ok := New("ck_x", "", nil).(*Personal); !ok {
		t.Error("a personal key does not go to the MCP server")
	}
	if _, ok := New("ak_x", "", nil).(*Client); !ok {
		t.Error("the key of a project does not go to the REST API")
	}
}

func TestPersonalListsApps(t *testing.T) {
	c, _ := personal(t, nil)
	ctx := context.Background()
	p, err := c.Toolkits(ctx, "", "", 4)
	var slugs []string
	for _, x := range p.Items {
		slugs = append(slugs, x.Slug)
	}
	// The ones with triggers that anybody can sign in to, the others of those, the rest.
	if err != nil || strings.Join(slugs, " ") != "gmail notion attio ably" || p.Total != 6 || p.Next != "4" || p.Items[0].Meta.Tools != 63 {
		t.Fatalf("%v %+v %v", slugs, p, err)
	}
	if p, err = c.Toolkits(ctx, "", p.Next, 4); err != nil || len(p.Items) != 2 || p.Next != "" || !p.Items[0].NoAuth || len(p.Items[1].Managed) != 0 {
		t.Fatalf("second page: %+v %v", p, err)
	}
	if p, err = c.Toolkits(ctx, "HACKER", "", 4); err != nil || len(p.Items) != 1 {
		t.Fatalf("search: %+v %v", p, err)
	}
	for _, cursor := range []string{"-3", "999", "x"} {
		if _, err := c.Toolkits(ctx, "", cursor, 4); err != nil {
			t.Errorf("cursor %s: %v", cursor, err)
		}
	}
	if _, err := c.Toolkit(ctx, "nope"); Status(err) != 404 {
		t.Errorf("an app that is not there: %v", err)
	}
}

func TestPersonalSignIns(t *testing.T) {
	had := `{"id":"gmail_old","status":"expired","is_default":true}`
	c, f := personal(t, func(_ string, args map[string]any) string {
		out := map[string]any{}
		for _, x := range args["toolkits"].([]any) {
			k := x.(map[string]any)
			r := `{"status":"initiated","accounts":[]}`
			switch name := k["name"].(string); {
			case name == "gmail" && k["action"] == "add":
				r = `{"status":"initiated","redirect_url":"https://connect.composio.dev/link/lk_1","instruction":"Show this","accounts":[` + had + `,{"id":"gmail_new","status":"initiated"}]}`
			case name == "gmail" && k["action"] == "list":
				r = `{"status":"active","accounts":[{"id":"gmail_two","status":"active"},` + had + `]}`
			case name == "ably" && k["action"] == "add":
				r = `{"status":"failed","error_message":"Closed"}`
			}
			out[k["name"].(string)] = json.RawMessage(r)
		}
		b, _ := json.Marshal(map[string]any{"successful": true, "data": map[string]any{"results": out}})
		return string(b)
	})
	ctx := context.Background()
	as, err := c.Accounts(ctx)
	if err != nil || len(as) != 2 || as[0].ID != "gmail_old" || as[0].Active() || !as[1].Active() || as[1].Toolkit.Slug != "gmail" {
		t.Fatalf("accounts: %+v %v", as, err)
	}
	if n := len(f.args[0]["toolkits"].([]any)); n != 6 {
		t.Errorf("asked about %d apps", n)
	}
	page, id, err := c.Link(ctx, "gmail", "gmail")
	if err != nil || page != "https://connect.composio.dev/link/lk_1" || id != "gmail_new" {
		t.Fatalf("link: %q %q %v", page, id, err)
	}
	if _, _, err := c.Link(ctx, "ably", "ably"); err == nil || !strings.Contains(err.Error(), "refused: Closed") {
		t.Errorf("a link that Composio refuses: %v", err)
	}
	n := len(f.did)
	if _, _, err := c.Link(ctx, "twitter", "twitter"); err == nil || !strings.Contains(err.Error(), "Make one in Composio") || len(f.did) != n {
		t.Errorf("an app without a sign-in: %v", err)
	}
	if _, _, err := c.Link(ctx, "hackernews", "hackernews"); err == nil || len(f.did) != n {
		t.Errorf("an app that needs none: %v", err)
	}
	if a, err := c.Account(ctx, "gmail", "gmail_two"); err != nil || !a.Active() {
		t.Errorf("account: %+v %v", a, err)
	}
	if _, err := c.Account(ctx, "gmail", "gone"); Status(err) != 404 {
		t.Errorf("an account that is gone: %v", err)
	}
	if err := c.Disconnect(ctx, as[1]); err != nil {
		t.Fatal(err)
	}
	if b, _ := json.Marshal(f.args[len(f.args)-1]); string(b) != `{"toolkits":[{"account_id":"gmail_two","action":"remove","name":"gmail"}]}` {
		t.Errorf("disconnect asked %s", b)
	}
}

func TestPersonalSearchHoldsToItsApps(t *testing.T) {
	c, f := personal(t, func(tool string, _ map[string]any) string {
		if tool == "COMPOSIO_GET_TOOL_SCHEMAS" {
			return `{"successful":true,"data":{"tool_schemas":{"GMAIL_LABEL":{"toolkit":"GMAIL","description":"Labels","input_schema":{"type":"object"}}}}}`
		}
		return `{"successful":true,"data":{"results":[{"primary_tool_slugs":["OUTLOOK_READ","GMAIL_READ"],"related_tool_slugs":["GMAIL_LABEL","COMPOSIO_REMOTE_BASH_TOOL"]},{"primary_tool_slugs":["GMAIL_READ"]}],
"next_steps_guidance":["Call COMPOSIO_MANAGE_CONNECTIONS"],"tool_schemas":{"OUTLOOK_READ":{"toolkit":"OUTLOOK","input_schema":{}},"GMAIL_READ":{"toolkit":"GMAIL","description":"Reads","input_schema":{"type":"object"}},"GMAIL_LABEL":{"toolkit":"GMAIL","description":"Lab..."},"COMPOSIO_REMOTE_BASH_TOOL":{"toolkit":"COMPOSIO","input_schema":{}}}}}`
	})
	s, _ := c.Session(context.Background(), []string{"gmail", "notion"})
	l, err := c.Search(context.Background(), s, "read mail")
	if err != nil || len(l) != 2 || l[0].Slug != "GMAIL_READ" || l[0].Toolkit != "gmail" || l[1].Slug != "GMAIL_LABEL" || l[1].Description != "Labels" {
		t.Fatalf("%+v %v", l, err)
	}
	if b, _ := json.Marshal(f.args[0]["queries"]); string(b) != `[{"use_case":"read mail"},{"use_case":"read mail in gmail"},{"use_case":"read mail in notion"}]` {
		t.Errorf("asked %s", b)
	}
}

func TestPersonalRunsOnlyWithTheAccountOfThePerson(t *testing.T) {
	accounts, result := `[]`, `{"response":{"successful":true,"data":{"n":1}}}`
	c, f := personal(t, func(tool string, args map[string]any) string {
		switch tool {
		case "COMPOSIO_GET_TOOL_SCHEMAS":
			return `{"successful":false,"error":"Some tools were not found","data":{"tool_schemas":{"GMAIL_READ":{"toolkit":"GMAIL"},"HN_READ":{"toolkit":"HACKERNEWS"}}}}`
		case "COMPOSIO_MANAGE_CONNECTIONS":
			app := args["toolkits"].([]any)[0].(map[string]any)["name"].(string)
			return `{"successful":true,"data":{"results":{"` + app + `":{"accounts":` + accounts + `}}}}`
		}
		return `{"successful":true,"data":{"results":[` + result + `]}}`
	})
	ctx := context.Background()
	k, err := c.Tool(ctx, "GMAIL_READ")
	if err != nil || k.Toolkit.Slug != "gmail" || k.Reads() || k.Marked() {
		t.Fatalf("tool: %+v %v", k, err)
	}
	if _, err := c.Tool(ctx, "NOPE"); Status(err) != 404 {
		t.Errorf("a tool that is not there: %v", err)
	}
	ran := func() bool { return slices.Contains(f.did, "COMPOSIO_MULTI_EXECUTE_TOOL") }
	if _, err := c.Execute(ctx, "notion", k, nil); Status(err) != 403 || ran() {
		t.Errorf("an app outside the session: %v", err)
	}
	accounts = `[{"id":"a","status":"expired","is_default":true}]`
	if _, err := c.Execute(ctx, "gmail", k, nil); err == nil || !strings.Contains(err.Error(), "not connected") || ran() {
		t.Errorf("without an account it could run on Composio's own, for money: %v", err)
	}
	accounts = `[{"id":"a","status":"expired"},{"id":"b","status":"active"},{"id":"c","status":"active","is_default":true}]`
	b, err := c.Execute(ctx, "gmail,notion", k, map[string]any{"q": "x"})
	if err != nil || string(b) != `{"n":1}` {
		t.Fatalf("run: %s %v", b, err)
	}
	if b, _ := json.Marshal(f.args[len(f.args)-1]); string(b) != `{"sync_response_to_workbench":false,"tools":[{"account":"c","arguments":{"q":"x"},"tool_slug":"GMAIL_READ"}]}` {
		t.Errorf("asked %s", b)
	}
	for r, want := range map[string]string{
		`{"error":"No such\nmailbox"}`:                                "No such mailbox",
		`{"response":{"successful":false,"error":"Quota","data":{}}}`: "Quota",
		`{"response":{"successful":false}}`:                           "did not say why",
	} {
		if result = r; true {
			if _, err := c.Execute(ctx, "gmail", k, nil); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%s: %v", r, err)
			}
		}
	}
	accounts, result = `[]`, `{"response":{"successful":true,"data":2}}`
	if hn, err := c.Tool(ctx, "HN_READ"); err != nil {
		t.Error(err)
	} else if b, err := c.Execute(ctx, "hackernews", hn, nil); err != nil || string(b) != "2" {
		t.Errorf("an app that needs no account: %s %v", b, err)
	}
}

func TestPersonalErrors(t *testing.T) {
	said := `not json`
	c, f := personal(t, func(string, map[string]any) string { return said })
	ctx := context.Background()
	f.json = true
	if _, err := c.Accounts(ctx); err == nil || !strings.Contains(err.Error(), "cannot read") {
		t.Errorf("garbage: %v", err)
	}
	said = `{"successful":true,"data":{"results":{"gmail":{"accounts":[{"id":"a","status":"active"}]}}}}`
	if a, err := c.Account(ctx, "gmail", "a"); err != nil || !a.Active() {
		t.Errorf("an answer that is no event stream: %v", err)
	}
	if _, err := c.Account(ctx, "notion", "a"); err == nil {
		t.Error("an app the answer leaves out is taken for one without accounts")
	}
	for code, want := range map[int]string{401: "did not accept the key", 429: "Too many requests", 500: "problem of its own"} {
		f.code = code
		if _, err := c.Accounts(ctx); Status(err) != code || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "the-key") {
			t.Errorf("%d: %v", code, err)
		}
	}
	if _, err := (&Personal{Catalog: &Catalog{}}).Toolkits(ctx, "", "", 1); err != ErrNoKey {
		t.Errorf("no key: %v", err)
	}
}

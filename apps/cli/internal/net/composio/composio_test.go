package composio

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// fake answers each "METHOD /path" with a status and a body, and keeps what it was asked.
type fake struct {
	t     *testing.T
	reply map[string]func(w http.ResponseWriter, r *http.Request, body map[string]any)
	seen  []string
	last  map[string]any
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if k := r.Header.Get("x-api-key"); k != "the-key" {
		f.t.Errorf("%s %s came with the key %q", r.Method, r.URL.Path, k)
	}
	b, _ := io.ReadAll(r.Body)
	var body map[string]any
	_ = json.Unmarshal(b, &body)
	f.last = body
	f.seen = append(f.seen, r.Method+" "+r.URL.RequestURI())
	do := f.reply[r.Method+" "+r.URL.Path]
	if do == nil {
		w.WriteHeader(404)
		_, _ = io.WriteString(w, `{"error":{"message":"No such thing","status":404,"suggested_fix":"Look again"}}`)
		return
	}
	do(w, r, body)
}

func says(code int, body string) func(http.ResponseWriter, *http.Request, map[string]any) {
	return func(w http.ResponseWriter, _ *http.Request, _ map[string]any) {
		w.WriteHeader(code)
		_, _ = io.WriteString(w, body)
	}
}

func start(t *testing.T, reply map[string]func(http.ResponseWriter, *http.Request, map[string]any)) (*Client, *fake) {
	t.Helper()
	f := &fake{t: t, reply: reply}
	s := httptest.NewServer(f)
	t.Cleanup(s.Close)
	return &Client{Key: "the-key", Base: s.URL, HTTP: s.Client()}, f
}

type replies = map[string]func(http.ResponseWriter, *http.Request, map[string]any)

func TestListsAppsAndAccounts(t *testing.T) {
	page := 0
	c, f := start(t, replies{
		"GET /toolkits":       says(200, `{"items":[{"slug":"gmail","name":"Gmail","no_auth":false,"composio_managed_auth_schemes":["OAUTH2"],"meta":{"description":"Mail","tools_count":60}}],"next_cursor":"n2","total_items":1200}`),
		"GET /toolkits/gmail": says(200, `{"slug":"gmail","name":"Gmail","meta":{"description":"Mail"}}`),
		"GET /connected_accounts": func(w http.ResponseWriter, r *http.Request, _ map[string]any) {
			if page++; r.URL.Query().Get("user_ids") != User {
				t.Errorf("accounts of %q", r.URL.Query().Get("user_ids"))
			}
			if r.URL.Query().Get("cursor") == "" {
				_, _ = io.WriteString(w, `{"items":[{"id":"ca_1","toolkit":{"slug":"gmail"},"status":"ACTIVE","created_at":"x","state":{"val":{"access_token":"never"}}}],"next_cursor":"b"}`)
				return
			}
			_, _ = io.WriteString(w, `{"items":[{"id":"ca_2","toolkit":{"slug":"notion"},"status":"INITIATED"}],"next_cursor":null}`)
		},
		"GET /connected_accounts/ca_1":    says(200, `{"id":"ca_1","toolkit":{"slug":"gmail"},"status":"ACTIVE"}`),
		"DELETE /connected_accounts/ca_1": says(200, `{"success":true}`),
	})
	ctx := context.Background()
	p, err := c.Toolkits(ctx, "mail box", "", 20)
	if err != nil || len(p.Items) != 1 || p.Items[0].Meta.Tools != 60 || p.Next != "n2" || p.Total != 1200 {
		t.Fatalf("toolkits: %+v %v", p, err)
	}
	if !strings.Contains(f.seen[0], "search=mail+box") || !strings.Contains(f.seen[0], "limit=20") {
		t.Fatalf("asked %s", f.seen[0])
	}
	if k, err := c.Toolkit(ctx, "gmail"); err != nil || k.Name != "Gmail" {
		t.Fatalf("toolkit: %+v %v", k, err)
	}
	as, err := c.Accounts(ctx)
	if err != nil || len(as) != 2 || page != 2 || !as[0].Active() || !as[1].Pending() {
		t.Fatalf("accounts: %+v %v", as, err)
	}
	if b, _ := json.Marshal(as); strings.Contains(string(b), "never") {
		t.Fatalf("an account carries its sign-in: %s", b)
	}
	if a, err := c.Account(ctx, "ca_1"); err != nil || !a.Active() {
		t.Fatalf("account: %+v %v", a, err)
	}
	if err := c.Disconnect(ctx, "ca_1"); err != nil || !strings.HasSuffix(f.seen[len(f.seen)-1], "?revoke_on_delete=true") {
		t.Fatalf("disconnect: %v %v", err, f.seen)
	}
}

func TestSessionReachesOnlyItsApps(t *testing.T) {
	c, f := start(t, replies{
		"POST /tool_router/session":              says(201, `{"session_id":"trs_1","mcp":{"type":"http","url":"https://x"}}`),
		"POST /tool_router/session/trs_1/link":   says(201, `{"link_token":"l","redirect_url":"https://connect.composio.dev/link/l","connected_account_id":"ca_9"}`),
		"POST /tool_router/session/trs_2/link":   says(201, `{"redirect_url":"http://connect.composio.dev/link/l","connected_account_id":"ca_9"}`),
		"POST /tool_router/session/trs_1/search": says(200, `{"success":true,"error":null,"results":[{"primary_tool_slugs":["GMAIL_SEND_EMAIL"],"related_tool_slugs":["GMAIL_FETCH_EMAILS","GONE"]}],"tool_schemas":{"GMAIL_SEND_EMAIL":{"toolkit":"gmail","tool_slug":"GMAIL_SEND_EMAIL","description":"Sends","input_schema":{"type":"object"}},"GMAIL_FETCH_EMAILS":{"toolkit":"gmail","description":"Reads"}}}`),
	})
	ctx := context.Background()
	id, err := c.Session(ctx, []string{"gmail"})
	if err != nil || id != "trs_1" {
		t.Fatalf("session: %q %v", id, err)
	}
	got, _ := json.Marshal(f.last)
	want := `{"instant":false,"manage_connections":{"enable":false},"proxy_execute":{"enable":false},"toolkits":{"enable":["gmail"]},"user_id":"smithy","workbench":{"enable":false}}`
	if string(got) != want {
		t.Fatalf("session asked for %s\nwant %s", got, want)
	}
	if _, err := c.Session(ctx, nil); err != nil {
		t.Fatal(err)
	}
	// No list at all would mean every app; none has to be an empty list.
	if got, _ := json.Marshal(f.last["toolkits"]); string(got) != `{"enable":[]}` {
		t.Fatalf("no apps was sent as %s", got)
	}
	page, account, err := c.Link(ctx, id, "gmail")
	if err != nil || page != "https://connect.composio.dev/link/l" || account != "ca_9" {
		t.Fatalf("link: %q %q %v", page, account, err)
	}
	if _, _, err := c.Link(ctx, "trs_2", "gmail"); err == nil {
		t.Fatal("a link without https was taken")
	}
	found, err := c.Search(ctx, id, "send a mail")
	if err != nil || len(found) != 2 || found[0].Slug != "GMAIL_SEND_EMAIL" || found[1].Slug != "GMAIL_FETCH_EMAILS" {
		t.Fatalf("search: %+v %v", found, err)
	}
}

func TestExecuteTellsFailureFromSuccess(t *testing.T) {
	reply := ""
	c, f := start(t, replies{"POST /tool_router/session/s/execute": func(w http.ResponseWriter, _ *http.Request, _ map[string]any) { _, _ = io.WriteString(w, reply) }})
	run := func(r string) (string, error) {
		reply = r
		b, err := c.Execute(context.Background(), "s", "GMAIL_SEND_EMAIL", map[string]any{"to": "a"})
		return string(b), err
	}
	if b, err := run(`{"result_type":"completed","data":{"id":"m1"},"error":null}`); err != nil || b != `{"id":"m1"}` {
		t.Fatalf("completed: %s %v", b, err)
	}
	if f.last["tool_slug"] != "GMAIL_SEND_EMAIL" || f.last["arguments"].(map[string]any)["to"] != "a" {
		t.Fatalf("asked %v", f.last)
	}
	for r, want := range map[string]string{
		`{"result_type":"failed","data":{},"error":"No such\nmailbox"}`: "No such mailbox",
		`{"result_type":"blocked","message":"A rule stopped it"}`:       "A rule stopped it",
		`{"result_type":"input_required","input_requests":{}}`:          "approval",
		`{"result_type":"failed","data":{},"error":null}`:               "did not say why",
	} {
		if _, err := run(r); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", r, err)
		}
	}
}

func TestToolReads(t *testing.T) {
	for tags, want := range map[string]bool{"readOnlyHint": true, "readOnlyHint,openWorldHint": true, "": false, "important": false, "createHint": false, "readOnlyHint,destructiveHint": false} {
		if got := (Tool{Tags: strings.Split(tags, ",")}).Reads(); got != want {
			t.Errorf("%q reads: %v", tags, got)
		}
	}
}

func TestPersonalKeyIsNamed(t *testing.T) {
	hs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(401) }))
	defer hs.Close()
	for key, want := range map[string]string{"ck_abc": "personal Composio key", "ak_abc": "did not accept the key"} {
		if _, err := (&Client{Key: key, Base: hs.URL}).Accounts(context.Background()); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", key, err)
		}
	}
}

func TestErrorsSayWhatToDo(t *testing.T) {
	ctx := context.Background()
	if _, err := (&Client{}).Accounts(ctx); err != ErrNoKey {
		t.Fatalf("no key: %v", err)
	}
	for _, x := range []struct {
		code int
		body string
		want string
	}{
		{401, `{"error":{"message":"Invalid API key the-key"}}`, "did not accept the key"},
		{403, ``, "not allowed"},
		{402, ``, "no calls left"},
		{429, `{"message":"Rate limit exceeded"}`, "Try again in 12 seconds"},
		{503, `<html>`, "problem of its own (503)"},
		{404, `{"error":{"message":"No auth config.","suggested_fix":"Make one"}}`, "refused (404): No auth config. Make one"},
		{400, `{"message":"bad"}`, "refused (400): bad"},
		{302, ``, "refused (302)"},
		{200, `not json`, "cannot read"},
	} {
		c, _ := start(t, replies{"GET /toolkits": func(w http.ResponseWriter, _ *http.Request, _ map[string]any) {
			w.Header().Set("Retry-After", "12")
			w.Header().Set("Location", "/elsewhere")
			w.WriteHeader(x.code)
			_, _ = io.WriteString(w, x.body)
		}})
		_, err := c.Toolkits(ctx, "", "", 1)
		if err == nil || !strings.Contains(err.Error(), x.want) || strings.Contains(err.Error(), "the-key") {
			t.Errorf("%d: %v", x.code, err)
		}
		if x.code >= 300 && Status(err) != x.code {
			t.Errorf("%d: status %d", x.code, Status(err))
		}
		if x.code == 429 && err.(*Error).After != 12*time.Second {
			t.Errorf("429 waits %v", err.(*Error).After)
		}
	}
}

func TestNoNetwork(t *testing.T) {
	s := httptest.NewServer(http.NotFoundHandler())
	c := &Client{Key: "the-key", Base: s.URL}
	s.Close()
	_, err := c.Toolkits(context.Background(), "", "", 1)
	if err == nil || Status(err) != 0 || !strings.Contains(err.Error(), "Could not reach Composio") || strings.Contains(err.Error(), "127.0.0.1") {
		t.Fatalf("no network: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.Toolkits(ctx, "", "", 1); err != context.Canceled {
		t.Fatalf("cancelled: %v", err)
	}
}

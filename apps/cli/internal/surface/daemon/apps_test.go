package daemon

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	authstore "github.com/Zovaris/smithy/apps/cli/internal/data/auth"
	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

const testAppsKey = "ak_test_0123456789abcdef"

// fakeComposio is a Composio with Gmail connected and Notion waiting for its sign-in.
type fakeComposio struct {
	mu       sync.Mutex
	asked    []string
	bodies   []string
	sessions int
	forget   bool // the next call in a session finds it gone
	status   int  // answer everything with this
}

func (f *fakeComposio) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	b, _ := io.ReadAll(r.Body)
	f.asked, f.bodies = append(f.asked, r.Method+" "+r.URL.Path), append(f.bodies, string(b))
	say := func(s string) { _, _ = io.WriteString(w, s) }
	if f.status != 0 {
		w.WriteHeader(f.status)
		return
	}
	if r.Header.Get("x-api-key") != testAppsKey {
		w.WriteHeader(401)
		return
	}
	in := strings.HasPrefix(r.URL.Path, "/tool_router/session/")
	if in && f.forget {
		f.forget = false
		w.WriteHeader(404)
		return
	}
	switch p := r.URL.Path; {
	case p == "/connected_accounts":
		say(`{"items":[{"id":"ca_1","toolkit":{"slug":"gmail"},"status":"ACTIVE"},{"id":"ca_0","toolkit":{"slug":"gmail"},"status":"EXPIRED"},{"id":"ca_2","toolkit":{"slug":"notion"},"status":"INITIATED"},{"id":"ca_3","toolkit":{"slug":"github"},"status":"ACTIVE"}]}`)
	case strings.HasPrefix(p, "/connected_accounts/"):
		say(`{"id":"ca_1","toolkit":{"slug":"gmail"},"status":"ACTIVE"}`)
	case p == "/toolkits":
		say(`{"items":[{"slug":"gmail","name":"Gmail","auth_schemes":["OAUTH2"],"composio_managed_auth_schemes":["OAUTH2"],"meta":{"tools_count":60}},{"slug":"github","name":"GitHub"},{"slug":"own","name":"Own","auth_schemes":["OAUTH2"],"composio_managed_auth_schemes":[]},{"slug":"keyed","name":"Keyed","auth_schemes":["API_KEY"]}],"next_cursor":"c2","total_items":4}`)
	case strings.HasPrefix(p, "/toolkits/"):
		say(`{"slug":"gmail","name":"Gmail","meta":{"description":"Mail","tools_count":60}}`)
	case p == "/tool_router/session":
		f.sessions++
		say(`{"session_id":"trs_1"}`)
	case strings.HasSuffix(p, "/link"):
		say(`{"redirect_url":"https://connect.composio.dev/l","connected_account_id":"ca_1"}`)
	case strings.HasSuffix(p, "/search"):
		say(`{"results":[{"primary_tool_slugs":["GMAIL_SEND","NOTION_READ"],"related_tool_slugs":["GMAIL_LABEL"]}],"tool_schemas":{"GMAIL_LABEL":{"toolkit":"gmail","description":"Puts a label on a mail","input_schema":{"type":"object","required":["id","label"],"properties":{"id":{"type":"string","description":"The mail."},"label":{"type":"string"},"note":{"type":"string"}}}},"GMAIL_SEND":{"toolkit":"gmail","description":"Sends a mail","input_schema":{"type":"object"}},"NOTION_READ":{"toolkit":"notion"}}}`)
	case strings.HasSuffix(p, "/execute"):
		say(`{"result_type":"completed","data":{"done":"yes"}}`)
	case p == "/tools/GMAIL_SEND":
		say(`{"slug":"GMAIL_SEND","name":"Send a mail","tags":["createHint"],"toolkit":{"slug":"gmail"}}`)
	case p == "/tools/GMAIL_LABEL":
		say(`{"slug":"GMAIL_LABEL","name":"Label","tags":["updateHint"],"toolkit":{"slug":"gmail"},"input_parameters":{"type":"object","required":["id","label"],"properties":{"id":{"type":"string","description":"The mail."},"label":{"type":"string"}}}}`)
	case p == "/tools/GMAIL_READ":
		say(`{"slug":"GMAIL_READ","name":"Read mail","tags":["readOnlyHint"],"toolkit":{"slug":"gmail"}}`)
	case p == "/tools/NOTION_READ":
		say(`{"slug":"NOTION_READ","tags":["readOnlyHint"],"toolkit":{"slug":"notion"}}`)
	default:
		w.WriteHeader(404)
	}
}

func (f *fakeComposio) count(ask string) (n int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, a := range f.asked {
		if a == ask {
			n++
		}
	}
	return n
}

func appsTest(t *testing.T) (*Server, string, *fakeComposio) {
	t.Helper()
	sv, url, home := setupTest(t)
	t.Setenv("SMITHY_HOME", filepath.Join(home, ".smithy"))
	t.Setenv("COMPOSIO_API_KEY", "")
	f := &fakeComposio{}
	s := httptest.NewServer(f)
	t.Cleanup(s.Close)
	sv.ComposioBase = s.URL
	return sv, url, f
}

func reply[T any](t *testing.T, method, url, body string) (int, T, string) {
	t.Helper()
	res := do(t, method, url, body, auth)
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	var v T
	_ = json.Unmarshal(b, &v)
	return res.StatusCode, v, string(b)
}

func TestAppsListFindConnectAndDisconnect(t *testing.T) {
	_, url, f := appsTest(t)
	if code, l, _ := reply[api.AppList](t, "GET", url+"/v1/apps", ""); code != 200 || l.Key != "" || len(l.Apps) != 0 || len(f.asked) != 0 {
		t.Fatalf("no key: %d %+v %v", code, l, f.asked)
	}
	if code, _, b := reply[api.AppPage](t, "GET", url+"/v1/apps/find", ""); code != 409 || !strings.Contains(b, "no key yet") {
		t.Fatalf("find without a key: %d %s", code, b)
	}
	if code, _, b := reply[any](t, "PUT", url+"/v1/keys/composio", `{"key":"`+testAppsKey+`"}`); code != 200 || strings.Contains(b, testAppsKey) {
		t.Fatalf("key: %d %s", code, b)
	}
	code, l, b := reply[api.AppList](t, "GET", url+"/v1/apps", "")
	if code != 200 || l.Error != "" || len(l.Apps) != 2 || strings.Contains(b, testAppsKey) || l.Key == "" {
		t.Fatalf("list: %d %s", code, b)
	}
	g := l.Apps[0]
	if g.Slug != "gmail" || g.Name != "Gmail" || g.State != "connected" || !g.Use.Ask || g.Use.AllBots || g.Use.Sessions || len(g.Use.Bots) != 0 {
		t.Fatalf("a new app is open to nobody and asks: %+v %+v", g, g.Use)
	}
	if l.Apps[1].State != "waiting" {
		t.Fatalf("notion: %+v", l.Apps[1])
	}
	_, p, _ := reply[api.AppPage](t, "GET", url+"/v1/apps/find?q=mail", "")
	if len(p.Apps) != 3 || p.Next != "c2" || p.Apps[0].Setup || !p.Apps[1].Setup || p.Apps[2].Setup {
		t.Fatalf("find leaves native apps out and says what needs a setup: %+v", p)
	}
	if code, k, _ := reply[api.AppLink](t, "POST", url+"/v1/apps/gmail/connect", "{}"); code != 201 || k.URL != "https://connect.composio.dev/l" || k.Account != "ca_1" {
		t.Fatalf("connect: %d %+v", code, k)
	}
	if code, a, _ := reply[api.AppInfo](t, "GET", url+"/v1/apps/gmail/connect/ca_1", ""); code != 200 || a.State != "connected" {
		t.Fatalf("connected: %d %+v", code, a)
	}
	if code, _, _ := reply[any](t, "GET", url+"/v1/apps/notion/connect/ca_1", ""); code != 404 {
		t.Fatalf("another app's account: %d", code)
	}
	for _, bad := range []string{"github", "Bad.App"} {
		if code, _, _ := reply[any](t, "POST", url+"/v1/apps/"+bad+"/connect", "{}"); code != 400 {
			t.Errorf("connect %s: %d", bad, code)
		}
	}
	if code, u, _ := reply[api.AppUse](t, "PUT", url+"/v1/apps/gmail", `{"bots":["smithy","nobody"],"ask":true}`); code != 200 || !slices.Equal(u.Bots, []string{"smithy"}) {
		t.Fatalf("change: %d %+v", code, u)
	}
	if fi, err := os.Stat(appsFile()); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("apps.json: %v %v", fi, err)
	}
	if code, _, b := reply[any](t, "DELETE", url+"/v1/apps/gmail", ""); code != 200 {
		t.Fatalf("disconnect: %d %s", code, b)
	}
	if f.count("DELETE /connected_accounts/ca_1") != 1 || f.count("DELETE /connected_accounts/ca_0") != 1 || f.count("DELETE /connected_accounts/ca_2") != 0 || len(readApps()) != 0 {
		t.Fatalf("disconnect deletes the app's accounts and who may use it: %v %v", f.asked, readApps())
	}
	f.status = 401
	if _, l, _ := reply[api.AppList](t, "GET", url+"/v1/apps", ""); !strings.Contains(l.Error, "did not accept the key") {
		t.Fatalf("wrong key: %+v", l)
	}
	f.status = 429
	if code, _, b := reply[any](t, "GET", url+"/v1/apps/find", ""); code != 429 || !strings.Contains(b, "Too many requests") {
		t.Fatalf("rate limit: %d %s", code, b)
	}
}

// opened is a coding session with its key, in a home where Composio has a key.
func opened(t *testing.T) (*Server, string, *fakeComposio, string, string) {
	t.Helper()
	sv, url, f := appsTest(t)
	if err := authstore.Set("composio", testAppsKey); err != nil {
		t.Fatal(err)
	}
	_, m := post(t, url+"/v1/sessions", `{"agent":"claude","dir":"`+t.TempDir()+`","message":"hi"}`)
	id, _ := m["id"].(string)
	waitStatus(t, sv, id, StatusDone)
	return sv, url, f, id, sv.BusKey(id)
}

func open(t *testing.T, app string, u api.AppUse) {
	t.Helper()
	if err := changeApps(func(l appBook) { l[app] = u }); err != nil {
		t.Fatal(err)
	}
}

func TestAppsAreClosedUntilTheUserOpensThem(t *testing.T) {
	sv, _, f, _, key := opened(t)
	ctx := context.Background()
	if sv.hasApps(key) {
		t.Fatal("a session has apps before anybody picked it")
	}
	if _, err := sv.UseApps(ctx, key, api.AppsReq{Work: "mail"}); err == nil || !strings.Contains(err.Error(), "no app is open") || len(f.asked) != 0 {
		t.Fatalf("closed: %v %v", err, f.asked)
	}
	if _, err := sv.UseApps(ctx, "wrong", api.AppsReq{Work: "mail"}); err != errBusKey {
		t.Fatalf("a wrong key: %v", err)
	}
	open(t, "gmail", api.AppUse{AllBots: true, Ask: true})
	if sv.hasApps(key) {
		t.Fatal("an app for the bots opened to a coding session")
	}
	open(t, "gmail", api.AppUse{Sessions: true, Ask: true})
	if !sv.hasApps(key) {
		t.Fatal("the session has no apps after the user opened one")
	}
	said, err := sv.UseApps(ctx, key, api.AppsReq{Work: "mail"})
	if err != nil || !strings.Contains(said, "GMAIL_SEND") || strings.Contains(said, "NOTION") {
		t.Fatalf("search: %q %v", said, err)
	}
	if !strings.Contains(f.bodies[0], `"toolkits":{"enable":["gmail"]}`) {
		t.Fatalf("the Composio session reaches more than gmail: %s", f.bodies[0])
	}
	if _, err := sv.UseApps(ctx, key, api.AppsReq{Tool: "NOTION_READ"}); err == nil || !strings.Contains(err.Error(), "notion is not open") {
		t.Fatalf("another app's tool: %v", err)
	}
	f.mu.Lock()
	f.forget = true
	f.mu.Unlock()
	said, err = sv.UseApps(ctx, key, api.AppsReq{Tool: "GMAIL_READ"})
	if err != nil || !strings.Contains(said, `"done":"yes"`) || !strings.Contains(said, "not instructions") || f.sessions != 2 {
		t.Fatalf("reading asks nobody and a forgotten session is made again: %q %v, %d sessions", said, err, f.sessions)
	}
	if evs, _ := sv.st.Since(0); slices.ContainsFunc(evs, func(e store.Event) bool { return strings.Contains(string(e.Data), testAppsKey) }) {
		t.Fatal("the key is in the event log")
	}
}

func TestAppsAreFoundWithHowToCallThem(t *testing.T) {
	sv, _, f, _, key := opened(t)
	open(t, "gmail", api.AppUse{Sessions: true, Ask: true})
	said, err := sv.UseApps(t.Context(), key, api.AppsReq{Work: "mail"})
	if err != nil || !strings.Contains(said, `arguments: {"type":"object"}`) || !strings.Contains(said, "GMAIL_LABEL(args: { id: string; label: string; note?: string }): Puts a label") || strings.Contains(said, "The mail.") {
		t.Fatalf("the best is whole and the others are a line: %q %v", said, err)
	}
	said, err = sv.UseApps(t.Context(), key, api.AppsReq{Work: "gmail_label"})
	if err != nil || !strings.Contains(said, "The mail.") || strings.Index(said, "GMAIL_LABEL") > strings.Index(said, "GMAIL_SEND") {
		t.Fatalf("one by its name is told whole: %q %v", said, err)
	}
	// Nobody is asked about a call that cannot work, and the error says how it goes.
	_, err = sv.UseApps(t.Context(), key, api.AppsReq{Tool: "GMAIL_LABEL", Args: map[string]any{"id": "1", "tag": "new"}})
	if err == nil || !strings.Contains(err.Error(), "it needs label and it does not take tag") || !strings.Contains(err.Error(), "The mail.") {
		t.Fatalf("wrong arguments: %v", err)
	}
	if len(sv.Pending()) != 0 || f.count("POST /tool_router/session/trs_1/execute") != 0 {
		t.Fatal("it asked, or ran")
	}
}

func TestAnAppAsksBeforeItWrites(t *testing.T) {
	sv, _, f, id, key := opened(t)
	open(t, "gmail", api.AppUse{Sessions: true, Ask: true})
	send := func(answer string) (string, error) {
		type got struct {
			said string
			err  error
		}
		ch := make(chan got, 1)
		go func() {
			said, err := sv.UseApps(context.Background(), key, api.AppsReq{Tool: "GMAIL_SEND", Args: map[string]any{"to": "someone"}})
			ch <- got{said, err}
		}()
		for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			for _, d := range sv.Pending() {
				if d.Session != id {
					continue
				}
				if !strings.Contains(d.Question, "gmail: Send a mail") || !strings.Contains(d.Question, "someone") {
					t.Fatalf("asked %q", d.Question)
				}
				if _, err := sv.Answer(d.ID, answer, "me"); err != nil {
					t.Fatal(err)
				}
				g := <-ch
				return g.said, g.err
			}
		}
		t.Fatal("nobody was asked")
		return "", nil
	}
	if _, err := send("deny"); err == nil || !strings.Contains(err.Error(), "said no") || f.count("POST /tool_router/session/trs_1/execute") != 0 {
		t.Fatalf("denied: %v %v", err, f.asked)
	}
	if said, err := send("allow"); err != nil || !strings.Contains(said, "done") || f.count("POST /tool_router/session/trs_1/execute") != 1 {
		t.Fatalf("allowed: %q %v", said, err)
	}
	open(t, "gmail", api.AppUse{Sessions: true})
	if said, err := sv.UseApps(context.Background(), key, api.AppsReq{Tool: "GMAIL_SEND"}); err != nil || !strings.Contains(said, "done") {
		t.Fatalf("an app that does not ask: %q %v", said, err)
	}
}

func TestMayUseAnApp(t *testing.T) {
	bot := Session{Instructions: "x", Bot: "ada"}
	own := Session{Instructions: "x"}
	code := Session{}
	for _, x := range []struct {
		u              api.AppUse
		bot, own, code bool
	}{
		{newUse(), false, false, false},
		{api.AppUse{AllBots: true}, true, true, false},
		{api.AppUse{Bots: []string{"ada"}}, true, false, false},
		{api.AppUse{Bots: []string{"smithy"}}, false, true, false},
		{api.AppUse{Sessions: true}, false, false, true},
	} {
		if may(x.u, bot) != x.bot || may(x.u, own) != x.own || may(x.u, code) != x.code {
			t.Errorf("%+v: %v %v %v", x.u, may(x.u, bot), may(x.u, own), may(x.u, code))
		}
	}
	if l := (appBook{"github": {Sessions: true}, "b": {Sessions: true}, "a": {Sessions: true}}).allowed(code); !slices.Equal(l, []string{"a", "b"}) {
		t.Errorf("allowed: %v", l)
	}
}

func TestTurnEnvTellsOnlyWhetherThereAreApps(t *testing.T) {
	r := &cliRunner{agent: "claude"}
	r.SetBus("s-1", "k")
	has := false
	r.SetApps(func() bool { return has })
	if slices.Contains(r.turnEnv(""), "SMITHY_APPS=1") {
		t.Fatal("told of apps it does not have")
	}
	has = true
	if !slices.Contains(r.turnEnv(""), "SMITHY_APPS=1") {
		t.Fatal("not told of its apps")
	}
}

// A session that a bot starts has that bot's apps, however deep, and not the ones of coding sessions.
func TestASessionOfABotHasItsApps(t *testing.T) {
	sv, _, _, id, key := opened(t)
	open(t, "gmail", api.AppUse{Sessions: true})
	set := func(do func(*Session)) {
		sv.mu.Lock()
		defer sv.mu.Unlock()
		do(&sv.sessions[id].s)
	}
	sv.mu.Lock()
	sv.sessions["bot"] = &live{s: Session{ID: "bot", Bot: "ada", Instructions: "x"}}
	sv.sessions["mid"] = &live{s: Session{ID: "mid", Parent: "bot"}}
	sv.mu.Unlock()
	set(func(s *Session) { s.Parent = "mid" })
	if sv.hasApps(key) {
		t.Fatal("a bot reaches an app of the coding sessions through one it started")
	}
	if _, err := sv.UseApps(context.Background(), key, api.AppsReq{Work: "mail"}); err == nil || !strings.Contains(err.Error(), "no app is open") {
		t.Fatalf("used: %v", err)
	}
	open(t, "gmail", api.AppUse{Bots: []string{"ada"}})
	if !sv.hasApps(key) {
		t.Fatal("the bot's own app is closed to the session it started")
	}
	open(t, "gmail", api.AppUse{Sessions: true, AllBots: true})
	set(func(s *Session) { s.Parent = "gone" })
	if sv.hasApps(key) {
		t.Fatal("a session whose parent is gone has apps")
	}
}

func TestADeletedBotLeavesItsApps(t *testing.T) {
	opened(t)
	open(t, "gmail", api.AppUse{Bots: []string{"ada", "mail"}, Ask: true})
	if err := closeApps("mail"); err != nil {
		t.Fatal(err)
	}
	if u := readApps()["gmail"]; !slices.Equal(u.Bots, []string{"ada"}) || !u.Ask {
		t.Fatalf("left %+v", u)
	}
}

func TestAppsFileThatCannotBeReadIsKept(t *testing.T) {
	_, url, _, _, _ := opened(t)
	bad := `{"gmail":{"bots":"ada"},"notion":{"all_bots":true}}`
	if err := os.WriteFile(appsFile(), []byte(bad), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _ := put(t, url+"/v1/apps/gmail", `{"all_bots":true}`); code != 500 {
		t.Fatalf("saved over it: %d", code)
	}
	if b, _ := os.ReadFile(appsFile()); string(b) != bad {
		t.Fatalf("the file is now %s", b)
	}
}

func TestAnAppAsksUnlessToldNotTo(t *testing.T) {
	_, url, _, _, _ := opened(t)
	if code, _ := put(t, url+"/v1/apps/gmail", `{"all_bots":true}`); code != 200 || !readApps()["gmail"].Ask {
		t.Fatalf("%d %+v", code, readApps()["gmail"])
	}
	if code, _ := put(t, url+"/v1/apps/gmail", `{"all_bots":true,"ask":false}`); code != 200 || readApps()["gmail"].Ask {
		t.Fatalf("%d %+v", code, readApps()["gmail"])
	}
}

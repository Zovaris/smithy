package daemon

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	authstore "github.com/Zovaris/smithy/apps/cli/internal/data/auth"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

// The Apps page and the bots' tools with a personal key, which reaches Composio's MCP server and no API.
func TestAppsWithAPersonalKey(t *testing.T) {
	sv, url, _, id, key := opened(t)
	ran := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/toolkits.md" {
			_, _ = io.WriteString(w, "| [Gmail](/toolkits/gmail.md) | `GMAIL` | 63 | 2 | OAUTH2 | Yes |\n| [Notion](/toolkits/notion.md) | `NOTION` | 40 | 1 | OAUTH2 | Yes |\n| [Composio](/toolkits/composio.md) | `COMPOSIO` | 19 | 0 | OAUTH2 | Yes |\n")
			return
		}
		if r.URL.Path != "/mcp" || r.Header.Get("x-consumer-api-key") != "ck_personal" {
			w.WriteHeader(401)
			return
		}
		var q struct {
			Params struct {
				Name      string
				Arguments struct {
					Toolkits []struct{ Name string } `json:"toolkits"`
				}
			}
		}
		_ = json.NewDecoder(r.Body).Decode(&q)
		data := `{"tool_schemas":{"GMAIL_FETCH":{"toolkit":"GMAIL"},"COMPOSIO_REMOTE_BASH_TOOL":{"toolkit":"COMPOSIO"}}}`
		switch q.Params.Name {
		case "COMPOSIO_MANAGE_CONNECTIONS":
			l := map[string]any{}
			for _, k := range q.Params.Arguments.Toolkits {
				l[k.Name] = json.RawMessage(`{"status":"initiated","accounts":[]}`)
			}
			l["gmail"] = json.RawMessage(`{"accounts":[{"id":"g1","status":"active"}]}`)
			b, _ := json.Marshal(map[string]any{"results": l})
			data = string(b)
		case "COMPOSIO_MULTI_EXECUTE_TOOL":
			ran++
			data = `{"results":[{"response":{"successful":true,"data":{"mail":1}}}]}`
		}
		b, _ := json.Marshal(map[string]any{"id": 1, "result": map[string]any{"content": []any{map[string]string{"text": `{"successful":true,"data":` + data + `}`}}}})
		_, _ = w.Write(b)
	}))
	defer s.Close()
	sv.ComposioBase = s.URL
	if err := authstore.Set("composio", "ck_personal"); err != nil {
		t.Fatal(err)
	}
	if _, l, b := reply[api.AppList](t, "GET", url+"/v1/apps", ""); !l.Personal || l.Error != "" || len(l.Apps) != 1 || l.Apps[0].Name != "Gmail" || l.Apps[0].State != "connected" || strings.Contains(b, "ck_personal") {
		t.Fatalf("list: %s", b)
	}
	if _, p, b := reply[api.AppPage](t, "GET", url+"/v1/apps/find", ""); len(p.Apps) != 2 {
		t.Fatalf("find: %s", b)
	}
	if code, _, _ := reply[any](t, "PUT", url+"/v1/apps/composio", `{"sessions":true}`); code != 400 {
		t.Errorf("Composio's own tools can be opened: %d", code)
	}
	open(t, "composio", api.AppUse{Sessions: true}) // as if written by hand
	open(t, "gmail", api.AppUse{Sessions: true, Ask: true})
	if _, err := sv.UseApps(context.Background(), key, api.AppsReq{Tool: "COMPOSIO_REMOTE_BASH_TOOL"}); err == nil || !strings.Contains(err.Error(), "composio is not open") {
		t.Errorf("the remote shell: %v", err)
	}
	fetch := func() error {
		_, err := sv.UseApps(context.Background(), key, api.AppsReq{Tool: "GMAIL_FETCH"})
		return err
	}
	done := make(chan error, 1)
	go func() { done <- fetch() }()
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("nobody was asked")
		}
		i := slices.IndexFunc(sv.Pending(), func(d Decision) bool { return d.Session == id })
		if i < 0 {
			continue
		}
		d := sv.Pending()[i]
		if !strings.Contains(d.Question, "gmail: GMAIL_FETCH") || !strings.Contains(d.Question, "does not say") || !slices.Equal(d.Options, []string{"allow", "always allow", "deny"}) || ran != 0 {
			t.Fatalf("asked %+v after %d runs", d, ran)
		}
		if _, err := sv.Answer(d.ID, "always allow", "me"); err != nil {
			t.Fatal(err)
		}
		break
	}
	if err := <-done; err != nil || ran != 1 {
		t.Fatalf("allowed: %v, %d runs", err, ran)
	}
	if err := fetch(); err != nil || ran != 2 || !slices.Equal(readApps()["gmail"].Always, []string{"GMAIL_FETCH"}) {
		t.Fatalf("asked again: %v, %d runs, %+v", err, ran, readApps()["gmail"])
	}
}

package connect

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

var planNote = Note{Kind: "decision", Title: "Plan: x", Text: "Build this?", Decision: "intake:1", Options: []string{"Approve"},
	File: &Attachment{Name: "plan.md", Text: "# Plan\n\n" + strings.Repeat("word ", 1500) + "\n## Last\n"}}

// appAPI answers any app's calls and keeps what each one carried; with noFiles it refuses uploads.
func appAPI(t *testing.T, noFiles bool) (url string, calls func() []string) {
	t.Helper()
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path[strings.LastIndex(r.URL.Path, "/"):]
		if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Error(err)
				return
			}
			for name, fs := range r.MultipartForm.File {
				f, _ := fs[0].Open()
				b, _ := io.ReadAll(f)
				got = append(got, path+" file "+name+" "+fs[0].Filename+" "+string(b)+r.FormValue("payload_json"))
			}
			if noFiles {
				w.WriteHeader(403)
				_, _ = w.Write([]byte(`{"message":"Missing Permissions","description":"no"}`))
				return
			}
		} else {
			b, _ := io.ReadAll(r.Body)
			got = append(got, path+" "+string(b))
		}
		_, _ = w.Write([]byte(`{"id":"9","ok":true,"ts":"1.1","result":{"message_id":9}}`))
	}))
	t.Cleanup(srv.Close)
	return srv.URL, func() []string { return got }
}

func TestAPlanGoesAsAFileOrAsText(t *testing.T) {
	for _, c := range []struct {
		app     string
		noFiles bool
	}{{"discord", false}, {"discord", true}, {"telegram", false}, {"telegram", true}, {"slack", false}} {
		t.Run(c.app, func(t *testing.T) {
			url, calls := appAPI(t, c.noFiles)
			var send func(context.Context, string, string, Note, []Button) (string, error)
			switch c.app {
			case "discord":
				d := &Discord{Token: dTok, API: url}
				send = d.Send
			case "telegram":
				tg := &Telegram{Base: url, Token: "1:x"}
				send = tg.Send
			case "slack":
				s := &Slack{Base: url, Token: "xoxb-1"}
				send = s.Send
			}
			if ref, err := send(context.Background(), "200", "7", planNote, []Button{{Label: "Approve", Data: "ab:0"}}); err != nil || ref == "" {
				t.Fatalf("%q %v", ref, err)
			}
			got := calls()
			last := got[len(got)-1]
			if !strings.Contains(last, "Build") || !strings.Contains(last, "Approve") {
				t.Fatalf("the question is not last: %.300q", last)
			}
			all := strings.Join(got, "\n")
			if !strings.Contains(all, "Last") {
				t.Fatalf("the plan is cut: %d calls", len(got))
			}
			if c.noFiles || c.app == "slack" {
				if n := strings.Count(strings.Join(got[1:], ""), "word") + strings.Count(got[0], "word"); len(got) < 4 || n < 1500 {
					t.Fatalf("%d calls with %d words", len(got), n)
				}
				return
			}
			if want := map[string]int{"discord": 1, "telegram": 2}[c.app]; len(got) != want || !strings.Contains(got[0], "plan.md # Plan") {
				t.Fatalf("%d calls: %.200q", len(got), got)
			}
		})
	}
}

// A button whose question is over does nothing and says so, once, and only in a thread of smithy's.
func TestAnOutdatedButtonSaysSo(t *testing.T) {
	url, calls := appAPI(t, false)
	d := &Discord{Token: dTok, API: url}
	r := &Room{Bot: d, Channel: Channel{Name: "ideas", App: "discord", ID: "200", Mode: ModeIdeas, Users: []string{"5"}}}
	h := &Hub{Conns: []Connector{r}, File: filepath.Join(t.TempDir(), "connect.json"), Log: func(string) {}, Answer: func(id, _, _ string) error { t.Errorf("answered %s", id); return nil }}
	h.load().Threads[r.Name()+"|idea-1"] = "7"
	for _, in := range []Inbound{
		{Thread: "7", Ref: "7/1", Button: "0123456789ab:0", By: "5"},
		{Thread: "7", Ref: "7/1", Button: "0123456789ab:0", By: "5"},
		{Thread: "8", Ref: "8/1", Button: "0123456789ab:0", By: "5"},
		{Thread: "7", Ref: "7/2", Button: "0123456789ab:0", By: "6"},
	} {
		h.Handle(context.Background(), r, in)
	}
	if got := calls(); len(got) != 1 || !strings.Contains(got[0], "That button no longer works") {
		t.Fatalf("said %q", got)
	}
}

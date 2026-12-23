package connect

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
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
			if r.MultipartForm.File["files[1]"] != nil {
				got = append(got, path+" two files")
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
		_, _ = w.Write([]byte(`{"id":"9","ok":true,"ts":"1.1","result":{"message_id":9},"file_id":"F1","upload_url":"http://` + r.Host + `/put"}`))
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

func TestScreenshotsGoWithANote(t *testing.T) {
	dir := t.TempDir()
	shot, log := filepath.Join(dir, "phone.png"), filepath.Join(dir, "run.txt")
	for p, b := range map[string]string{shot: "PNGDATA", log: "200 OK"} {
		if err := os.WriteFile(p, []byte(b), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	n := Note{Kind: KindChat, Text: "Look", Media: []string{shot, log, filepath.Join(dir, "gone.png")}}
	for _, noFiles := range []bool{false, true} {
		for _, app := range []string{"discord", "telegram", "slack"} {
			t.Run(app, func(t *testing.T) {
				url, calls := appAPI(t, noFiles)
				send := map[string]func(context.Context, string, string, Note, []Button) (string, error){
					"discord": (&Discord{Token: dTok, API: url}).Send, "telegram": (&Telegram{Base: url, Token: "1:x"}).Send, "slack": (&Slack{Base: url, Token: "xoxb-1"}).Send}[app]
				if ref, err := send(context.Background(), "200", "7", n, nil); err != nil || ref == "" {
					t.Fatalf("%q %v", ref, err)
				}
				all := strings.ReplaceAll(strings.Join(calls(), "\n"), "+", " ")
				want := []string{"PNGDATA", "200 OK", "Look", "1 file could not be attached."}
				if noFiles && app != "slack" { // this fake refuses only forms
					want = []string{"Look", "2 files could not be attached."}
					if app == "telegram" {
						want[1] = "3 files could not be attached."
					}
				}
				for _, w := range want {
					if !strings.Contains(all, w) {
						t.Fatalf("no %q in %.600q", w, all)
					}
				}
				if app == "telegram" && !noFiles && !strings.Contains(all, "/sendPhoto file photo phone.png") {
					t.Fatalf("a screenshot is not a photo: %.300q", all)
				}
			})
		}
	}
	big := filepath.Join(dir, "big.png")
	if err := os.WriteFile(big, make([]byte, maxMediaBytes), 0o600); err != nil {
		t.Fatal(err)
	}
	if fs, left := readMedia([]string{shot, big}); len(fs) != 1 || left != 1 {
		t.Fatalf("%d files, %d left", len(fs), left)
	}
}

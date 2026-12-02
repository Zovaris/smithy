//go:build harness

package daemon

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/internal/gitx"
)

func sign(secret, body string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(body))
	return hex.EncodeToString(m.Sum(nil))
}

func hookPost(t *testing.T, url, body string, hdr map[string]string) int {
	t.Helper()
	r, _ := http.NewRequest("POST", url, strings.NewReader(body))
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return res.StatusCode
}

func TestGitHubHookNeedsASecretAndAValidSignature(t *testing.T) {
	sv, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	body := `{"action":"opened","repository":{"full_name":"o/r"},"pull_request":{"number":7,"html_url":"https://github.com/o/r/pull/7"}}`
	t.Setenv("GITHUB_WEBHOOK_API_KEY", "")
	if c := hookPost(t, hs.URL+"/v1/hooks/github", body, nil); c != 404 {
		t.Fatalf("no secret: %d", c)
	}
	t.Setenv("GITHUB_WEBHOOK_API_KEY", "s3cret")
	if c := hookPost(t, hs.URL+"/v1/hooks/github", body, map[string]string{"X-Hub-Signature-256": "sha256=" + sign("wrong", body)}); c != 401 {
		t.Fatalf("bad signature: %d", c)
	}
	if sv.HooksLive("github") {
		t.Fatal("live before a verified delivery")
	}
	before := sv.Hub().Seq("gh/o/r")
	hdr := map[string]string{"X-Hub-Signature-256": "sha256=" + sign("s3cret", body), "X-GitHub-Event": "pull_request"}
	if c := hookPost(t, hs.URL+"/v1/hooks/github", body, hdr); c != 202 {
		t.Fatalf("good delivery: %d", c)
	}
	if sv.Hub().Seq("gh/o/r") != before+1 || !sv.HooksLive("github") {
		t.Fatal("delivery not published or not marked live")
	}
}

func TestLinearHookChecksSignatureAndTimestamp(t *testing.T) {
	sv, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	sv.Now = func() time.Time { return now }
	t.Setenv("LINEAR_WEBHOOK_API_KEY", "lin")
	body := func(ts time.Time) string {
		return fmt.Sprintf(`{"type":"Issue","action":"update","url":"https://linear.app/x/issue/TK-12","webhookTimestamp":%d,"data":{"identifier":"TK-12","team":{"key":"TK"}}}`, ts.UnixMilli())
	}
	fresh, stale := body(now.Add(-10*time.Second)), body(now.Add(-5*time.Minute))
	if c := hookPost(t, hs.URL+"/v1/hooks/linear", fresh, map[string]string{"Linear-Signature": sign("nope", fresh)}); c != 401 {
		t.Fatalf("bad signature: %d", c)
	}
	if c := hookPost(t, hs.URL+"/v1/hooks/linear", stale, map[string]string{"Linear-Signature": sign("lin", stale)}); c != 401 {
		t.Fatalf("stale timestamp: %d", c)
	}
	if c := hookPost(t, hs.URL+"/v1/hooks/linear", fresh, map[string]string{"Linear-Signature": sign("lin", fresh)}); c != 202 {
		t.Fatalf("good delivery: %d", c)
	}
	if sv.Hub().Seq("linear/TK") != 1 || !sv.HooksLive("linear") {
		t.Fatal("delivery not published or not marked live")
	}
	now = now.Add(hookFresh + time.Minute)
	if sv.HooksLive("linear") {
		t.Fatal("still live long after the last delivery")
	}
}

func TestKickedTenderTicksNowAndSlowStretchesLinks(t *testing.T) {
	t.Parallel()
	ticks := make(chan struct{}, 8)
	tn := &Tender{Mode: func() string { return "watch" }, Sources: func() []TendRef { ticks <- struct{}{}; return nil },
		Fetch: func(TendRef) (gitx.PRState, error) { return gitx.PRState{}, nil }, Alive: func(int) bool { return false },
		Slow: func() bool { return true }}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go tn.Run(ctx, time.Hour)
	<-ticks
	tn.Kick()
	select {
	case <-ticks:
	case <-time.After(2 * time.Second):
		t.Fatal("kick did not tick")
	}
	k := &Linker{Base: time.Minute, Max: 10 * time.Minute, Now: func() time.Time { return time.Unix(0, 0) }, Slow: func() bool { return true }}
	k.schedule("s", true)
	if k.next["s"] != time.Unix(0, 0).Add(10*time.Minute) {
		t.Fatalf("slow links next %v", k.next["s"])
	}
	k.Kick()
	if !k.due("s") {
		t.Fatal("kick did not make the session due")
	}
}

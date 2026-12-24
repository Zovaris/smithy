package daemon

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/web"
)

// TestWebScreensServed walks what a browser does on the served UI: the shell, every first-load
// asset, each lazy screen chunk, the event stream the screens fold, and an answer from the
// decisions screen.
func TestWebScreensServed(t *testing.T) {
	t.Parallel()
	if !web.Built() {
		if os.Getenv("SMITHY_REQUIRE_WEB_BUILD") != "" {
			t.Fatal("SMITHY_REQUIRE_WEB_BUILD is set but the web UI is the placeholder: build it (npm ci && npm run build in apps/web/) before the harness tests")
		}
		t.Skip("only the placeholder web UI is embedded: run npm ci && npm run build in apps/web/ to test the screens")
	}
	sv, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	body := func(url string) string {
		t.Helper()
		res := do(t, "GET", url, "", nil)
		b, _ := io.ReadAll(res.Body)
		if res.StatusCode != 200 {
			t.Fatalf("GET %s: %d", url, res.StatusCode)
		}
		return string(b)
	}
	html := body(hs.URL + "/")
	entry := regexp.MustCompile(`src="/(assets/index-[^"]+\.js)"`).FindStringSubmatch(html)
	if entry == nil {
		t.Fatalf("no entry script in %q", html)
	}
	// The entry asks for the frame at once; every page and the palette is a lazy chunk the frame imports.
	fr := regexp.MustCompile(`frame-[A-Za-z0-9_-]+\.js`).FindString(body(hs.URL + "/" + entry[1]))
	if fr == "" {
		t.Fatal("the entry does not import the frame")
	}
	js := body(hs.URL + "/assets/" + fr)
	for _, screen := range []string{"decisions", "agents", "board", "bench", "setup", "palette"} {
		// Vite names a chunk "assets/x-hash.js" in its preload list and "./x-hash.js" in the import.
		m := regexp.MustCompile(`(?:assets/|\./)(` + screen + `-[A-Za-z0-9_-]+\.js)`).FindStringSubmatch(js)
		if m == nil {
			t.Errorf("the frame does not import the %s chunk", screen)
			continue
		}
		body(hs.URL + "/assets/" + m[1])
	}

	if err := sv.Ask("d1", "Merge #142 into release/v0.17?", []string{"merge", "later"}); err != nil {
		t.Fatal(err)
	}
	if _, err := sv.Append("tool", "TK-6", map[string]any{"name": "Read", "status": "ok"}); err != nil {
		t.Fatal(err)
	}
	auth := map[string]string{"Authorization": "Bearer " + testToken}
	c, err := liveDial(t, hs.URL, "?ticket="+ticketFor(t, hs.URL, auth), nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = c.WriteText([]byte(`{"id":1,"method":"subscribe","params":{"topics":["events"],"since":{"events":0}}}`))
	m := liveNext(t, c)
	c.Close()
	if d := string(m.Data); m.Method != "batch" || !strings.Contains(d, `"decision_asked"`) || !strings.Contains(d, `"tool"`) {
		t.Fatalf("live events: %+v %s", m, d)
	}

	if res := do(t, "POST", hs.URL+"/v1/decisions", `{"id":"d1","answer":"merge"}`, auth); res.StatusCode != 200 {
		t.Fatalf("answer: %d", res.StatusCode)
	}
	if p := sv.Pending(); len(p) != 0 {
		t.Errorf("still pending: %v", p)
	}
}

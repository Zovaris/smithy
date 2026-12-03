//go:build harness

package web

import (
	"compress/gzip"
	"io"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
)

func TestHandler(t *testing.T) {
	h := Handler()
	for _, p := range []string{"/", "/board"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", p, nil))
		if w.Code != 200 || !strings.Contains(w.Body.String(), `id="app"`) || w.Header().Get("Cache-Control") != "no-cache" {
			t.Errorf("%s: %d %q", p, w.Code, w.Header().Get("Cache-Control"))
		}
	}
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/", nil)
	r.URL.Path = "/../../etc/passwd"
	h.ServeHTTP(w, r)
	if strings.Contains(w.Body.String(), "root:") {
		t.Error("path traversal")
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/", nil))
	if w.Code != 405 {
		t.Errorf("POST: %d", w.Code)
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/assets/nope.js", nil))
	if w.Code != 404 {
		t.Errorf("missing asset: %d", w.Code)
	}
}

func TestAssetsAreImmutable(t *testing.T) {
	if !Built() {
		t.Skip("web UI not built (npm run build in web/)")
	}
	ents, err := dist.ReadDir("dist/app/assets")
	if err != nil || len(ents) == 0 {
		t.Fatalf("dist/app/assets is empty: %v", err)
	}
	w := httptest.NewRecorder()
	Handler().ServeHTTP(w, httptest.NewRequest("GET", "/assets/"+ents[0].Name(), nil))
	if w.Code != 200 || !strings.Contains(w.Header().Get("Cache-Control"), "immutable") {
		t.Errorf("%s: %d %q", ents[0].Name(), w.Code, w.Header().Get("Cache-Control"))
	}
}

func TestHandlerPlaceholderAndBuild(t *testing.T) {
	placeholder := fstest.MapFS{"dist/placeholder.html": {Data: []byte("web UI not built")}}
	real := fstest.MapFS{
		"dist/placeholder.html":    {Data: []byte("web UI not built")},
		"dist/app/index.html":      {Data: []byte(`<div id="app"></div>`)},
		"dist/app/assets/index.js": {Data: []byte("x")},
	}
	get := func(fsys fstest.MapFS, p string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		handler(fsys).ServeHTTP(w, httptest.NewRequest("GET", p, nil))
		return w
	}
	if built(placeholder) || !built(real) {
		t.Fatal("built() wrong")
	}
	for _, p := range []string{"/", "/board"} {
		if w := get(placeholder, p); w.Code != 200 || !strings.Contains(w.Body.String(), "web UI not built") {
			t.Errorf("placeholder %s: %d %q", p, w.Code, w.Body.String())
		}
		if w := get(real, p); w.Code != 200 || !strings.Contains(w.Body.String(), `id="app"`) {
			t.Errorf("real %s: %d %q", p, w.Code, w.Body.String())
		}
	}
	if w := get(real, "/assets/index.js"); w.Code != 200 || !strings.Contains(w.Header().Get("Cache-Control"), "immutable") {
		t.Errorf("asset: %d", w.Code)
	}
	if w := get(placeholder, "/assets/index.js"); w.Code != 404 {
		t.Errorf("placeholder asset: %d", w.Code)
	}
}

// The release workflow sets SMITHY_REQUIRE_WEB_BUILD so a binary never ships the placeholder.
func TestReleaseEmbedsBuild(t *testing.T) {
	if os.Getenv("SMITHY_REQUIRE_WEB_BUILD") == "" {
		t.Skip("only in the release workflow")
	}
	if !Built() {
		t.Fatal("embedded web UI is the placeholder: run npm ci && npm run build in web/ first")
	}
}

func TestHandlerServesPWAFiles(t *testing.T) {
	fsys := fstest.MapFS{
		"dist/app/index.html":           {Data: []byte(`<div id="app"></div>`)},
		"dist/app/sw.js":                {Data: []byte("self")},
		"dist/app/manifest.webmanifest": {Data: []byte("{}")},
		"dist/app/favicon.svg":          {Data: []byte("<svg/>")},
	}
	cases := map[string]string{
		"/sw.js":                "javascript",
		"/manifest.webmanifest": "application/manifest+json",
		"/favicon.svg":          "image/svg+xml",
	}
	for p, ct := range cases {
		w := httptest.NewRecorder()
		handler(fsys).ServeHTTP(w, httptest.NewRequest("GET", p, nil))
		if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Type"), ct) || w.Header().Get("Cache-Control") != "no-cache" || strings.Contains(w.Body.String(), `id="app"`) {
			t.Errorf("%s: %d %q %q", p, w.Code, w.Header().Get("Content-Type"), w.Header().Get("Cache-Control"))
		}
	}
}

var (
	bigJS    = strings.Repeat("const plain = 'js';\n", 100)
	bigIndex = `<div id="app"></div>` + strings.Repeat("<!-- pad -->", 100)
)

func encodedFS() fstest.MapFS {
	return fstest.MapFS{
		"dist/app/index.html":       {Data: []byte(bigIndex)},
		"dist/app/index.html.br":    {Data: []byte("BR-INDEX")},
		"dist/app/assets/a.js":      {Data: []byte(bigJS)},
		"dist/app/assets/a.js.br":   {Data: []byte("BR-JS")},
		"dist/app/assets/plain.css": {Data: []byte(strings.Repeat("a{}", 500))},
		"dist/app/assets/a.js.gz":   {Data: []byte("STALE-GZ")},
		"dist/app/sw.js":            {Data: []byte("self")},
		"dist/app/sw.js.br":         {Data: []byte("BR-SW")},
	}
}

// body returns the response body, gunzipped when it was sent gzip-encoded.
func body(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	if w.Header().Get("Content-Encoding") != "gzip" {
		return w.Body.String()
	}
	zr, err := gzip.NewReader(w.Body)
	if err != nil {
		t.Fatalf("gzip body: %v", err)
	}
	b, err := io.ReadAll(zr)
	if err != nil {
		t.Fatalf("gzip body: %v", err)
	}
	return string(b)
}

func TestHandlerServesPrecompressed(t *testing.T) {
	h := handler(encodedFS())
	cases := []struct{ path, accept, body, enc, ct string }{
		{"/assets/a.js", "gzip, deflate, br", "BR-JS", "br", "javascript"},
		{"/assets/a.js", "gzip", bigJS, "gzip", "javascript"},
		{"/assets/a.js", "", bigJS, "", "javascript"},
		{"/assets/a.js", "br;q=0, gzip", bigJS, "gzip", "javascript"},
		{"/assets/a.js", "br;q=0.5, gzip;q=0.9", bigJS, "gzip", "javascript"},
		{"/assets/a.js", "br;q=0, gzip;q=0", bigJS, "", "javascript"},
		{"/assets/a.js", "*", "BR-JS", "br", "javascript"},
		{"/assets/a.js", "*, br;q=0", bigJS, "gzip", "javascript"},
		{"/assets/a.js", "BR", "BR-JS", "br", "javascript"},
		{"/assets/a.js", "identity", bigJS, "", "javascript"},
		{"/assets/plain.css", "br, gzip", strings.Repeat("a{}", 500), "", "text/css"},
		{"/", "br", "BR-INDEX", "br", "text/html"},
		{"/board", "gzip", bigIndex, "gzip", "text/html"},
		{"/sw.js", "br", "BR-SW", "br", "javascript"},
		{"/sw.js", "gzip", "self", "", "javascript"},
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", c.path, nil)
		if c.accept != "" {
			r.Header.Set("Accept-Encoding", c.accept)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		hd := w.Header()
		if w.Code != 200 || body(t, w) != c.body || hd.Get("Content-Encoding") != c.enc ||
			!strings.Contains(hd.Get("Content-Type"), c.ct) || hd.Get("Vary") != "Accept-Encoding" ||
			hd.Get("Content-Security-Policy") != CSP || hd.Get("ETag") == "" {
			t.Errorf("%s %q: %d %.20q enc=%q ct=%q vary=%q etag=%q", c.path, c.accept, w.Code, body(t, w), hd.Get("Content-Encoding"), hd.Get("Content-Type"), hd.Get("Vary"), hd.Get("ETag"))
		}
	}
}

func TestHandlerPrecompressedETagHEADAndVariants(t *testing.T) {
	h := handler(encodedFS())
	get := func(method, p, accept, inm string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, p, nil)
		r.Header.Set("Accept-Encoding", accept)
		if inm != "" {
			r.Header.Set("If-None-Match", inm)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	br, gz, id := get("GET", "/assets/a.js", "br", ""), get("GET", "/assets/a.js", "gzip", ""), get("GET", "/assets/a.js", "", "")
	if e := br.Header().Get("ETag"); e == gz.Header().Get("ETag") || e == id.Header().Get("ETag") {
		t.Errorf("ETag not per encoding: %q %q %q", e, gz.Header().Get("ETag"), id.Header().Get("ETag"))
	}
	if !strings.Contains(br.Header().Get("Cache-Control"), "immutable") {
		t.Errorf("asset cache: %q", br.Header().Get("Cache-Control"))
	}
	if w := get("GET", "/assets/a.js", "br", br.Header().Get("ETag")); w.Code != 304 {
		t.Errorf("If-None-Match: %d", w.Code)
	}
	if w := get("HEAD", "/assets/a.js", "br", ""); w.Code != 200 || w.Body.Len() != 0 || w.Header().Get("Content-Encoding") != "br" || w.Header().Get("Content-Length") != "5" {
		t.Errorf("HEAD: %d %q %q", w.Code, w.Header().Get("Content-Encoding"), w.Header().Get("Content-Length"))
	}
	for _, p := range []string{"/assets/a.js.br", "/assets/a.js.gz"} {
		if w := get("GET", p, "", ""); w.Code != 404 {
			t.Errorf("%s served directly: %d", p, w.Code)
		}
	}
	if w := get("GET", "/sw.js.br", "", ""); w.Body.String() != bigIndex {
		t.Errorf("/sw.js.br served directly: %q", w.Body.String())
	}
	r := httptest.NewRequest("GET", "/assets/a.js", nil)
	r.Header.Set("Range", "bytes=0-1")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 206 || w.Body.String() != "co" {
		t.Errorf("Range: %d %q", w.Code, w.Body.String())
	}
}

func TestHandlerGzipIsCompressedOnceAndStable(t *testing.T) {
	h := handler(encodedFS())
	get := func(inm string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/assets/a.js", nil)
		r.Header.Set("Accept-Encoding", "gzip")
		if inm != "" {
			r.Header.Set("If-None-Match", inm)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	a, b := get(""), get("")
	if a.Body.String() != b.Body.String() || a.Header().Get("ETag") != b.Header().Get("ETag") {
		t.Fatalf("gzip not stable across requests")
	}
	if a.Body.Len() >= len(bigJS) || a.Header().Get("Content-Length") != strconv.Itoa(a.Body.Len()) {
		t.Errorf("gzip size %d of %d, Content-Length %q", a.Body.Len(), len(bigJS), a.Header().Get("Content-Length"))
	}
	if w := get(a.Header().Get("ETag")); w.Code != 304 {
		t.Errorf("If-None-Match gzip: %d", w.Code)
	}
}

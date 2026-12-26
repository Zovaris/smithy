package daemon

import (
	"compress/gzip"
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"
)

func TestAnswersAreCompressedForAnotherMachineOnly(t *testing.T) {
	t.Parallel()
	_, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	get := func(path, from string) *http.Response {
		h := map[string]string{"Authorization": auth["Authorization"], "Accept-Encoding": "gzip"}
		if from != "" {
			h["X-Forwarded-For"] = from
		}
		res := do(t, "GET", hs.URL+path, "", h)
		t.Cleanup(func() { res.Body.Close() })
		return res
	}
	if e := get("/v1/settings", "").Header.Get("Content-Encoding"); e != "" {
		t.Fatalf("here: %q", e)
	}
	res := get("/v1/settings", "10.0.0.9")
	if res.Header.Get("Content-Encoding") != "gzip" || res.StatusCode != 200 {
		t.Fatalf("far: %d %v", res.StatusCode, res.Header)
	}
	zr, err := gzip.NewReader(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	var v any
	if err := json.NewDecoder(zr).Decode(&v); err != nil {
		t.Fatal(err)
	}
	if res := get("/v1/sessions/none", "10.0.0.9"); res.StatusCode != 404 || res.Header.Get("Content-Encoding") != "" {
		t.Fatalf("an error: %d %v", res.StatusCode, res.Header)
	}
}

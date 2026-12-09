package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSaveImageUsesTheSessionStoreOrThePasteStore(t *testing.T) {
	t.Parallel()
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Data []byte }
		_ = json.NewDecoder(r.Body).Decode(&req)
		got = append(got, r.Method+" "+r.URL.EscapedPath()+" "+string(req.Data)+" "+r.Header.Get("Content-Type"))
		w.Write([]byte(`{"path":"/srv/x.png"}`))
	}))
	defer srv.Close()
	c := &Client{Base: srv.URL}
	for _, s := range []string{"s 1", ""} {
		if p, err := c.SaveImage(context.Background(), s, []byte("png")); err != nil || p != "/srv/x.png" {
			t.Fatalf("%q: %q %v", s, p, err)
		}
	}
	want := []string{"POST /v1/sessions/s%201/images png application/json", "POST /v1/images png application/json"}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("requests %q", got)
	}
}

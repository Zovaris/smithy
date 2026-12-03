//go:build harness

// Package web embeds the built web shell (web/, built by Vite into dist) for the daemon to serve
// at /. The build lands in dist/app and is not committed (docs/adr/0011); without it the
// committed dist/placeholder.html is served, so `go build` needs no Node.
package web

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed all:dist
var dist embed.FS

// CSP allows only the daemon's own origin; inline styles cover the header's per-cell colours.
const CSP = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

// encodings are the variants served in place of a file, in order of preference. The build writes
// name.br next to each compressible file (web/scripts/compress.mjs); the gzip variant of such a
// file is compressed from the original on first request and kept in memory, so the binary does not
// carry a second compressed copy.
var encodings = []struct{ token, ext string }{{"br", ".br"}, {"gzip", ".gz"}}

// Built reports whether the real web build is embedded rather than the placeholder.
func Built() bool { return built(dist) }

func built(fsys fs.FS) bool {
	_, err := fs.Stat(fsys, "dist/app/index.html")
	return err == nil
}

// Handler serves the web build: hashed assets as immutable, any other path as index.html
// (client routing). Without a build every page is the placeholder.
func Handler() http.Handler { return handler(dist) }

func handler(fsys fs.FS) http.Handler {
	sub, _ := fs.Sub(fsys, "dist/app")
	index := "index.html"
	if !built(fsys) {
		sub, _ = fs.Sub(fsys, "dist")
		index = "placeholder.html"
	}
	var etags, gzips sync.Map
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", CSP)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			h.Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		p := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if strings.HasPrefix(p, "assets/") {
			if !servable(sub, p) {
				http.NotFound(w, r)
				return
			}
			h.Set("Cache-Control", "public, max-age=31536000, immutable")
			serve(w, r, sub, p, &etags, &gzips)
			return
		}
		h.Set("Cache-Control", "no-cache")
		if p != "" && p != index && !strings.Contains(p, "/") && servable(sub, p) {
			serve(w, r, sub, p, &etags, &gzips)
			return
		}
		serve(w, r, sub, index, &etags, &gzips)
	})
}

// servable reports whether p is a file of the build a client may ask for by name: the
// precompressed variants are only served in place of their original.
func servable(fsys fs.FS, p string) bool {
	for _, e := range encodings {
		if strings.HasSuffix(p, e.ext) {
			return false
		}
	}
	st, err := fs.Stat(fsys, p)
	return err == nil && !st.IsDir()
}

// serve writes name, or its precompressed variant the client accepts best, with the original's
// Content-Type and an ETag of the bytes sent; ServeContent handles HEAD, Range and If-None-Match.
func serve(w http.ResponseWriter, r *http.Request, fsys fs.FS, name string, etags, gzips *sync.Map) {
	h := w.Header()
	h.Add("Vary", "Accept-Encoding")
	var data []byte
	file := name
	for _, e := range preferred(r.Header.Get("Accept-Encoding")) {
		if e.token == "gzip" {
			if gz := gzipped(fsys, name, gzips); gz != nil {
				data, file = gz, name+e.ext
				h.Set("Content-Encoding", e.token)
				break
			}
			continue
		}
		if _, err := fs.Stat(fsys, name+e.ext); err == nil {
			file = name + e.ext
			h.Set("Content-Encoding", e.token)
			break
		}
	}
	if data == nil {
		var err error
		if data, err = fs.ReadFile(fsys, file); err != nil {
			http.NotFound(w, r)
			return
		}
	}
	ct := mime.TypeByExtension(path.Ext(name))
	if strings.HasSuffix(name, ".webmanifest") {
		ct = "application/manifest+json"
	}
	if ct != "" {
		h.Set("Content-Type", ct)
	}
	tag, ok := etags.Load(file)
	if !ok {
		sum := sha256.Sum256(data)
		tag, _ = etags.LoadOrStore(file, `"`+hex.EncodeToString(sum[:8])+`"`)
	}
	h.Set("ETag", tag.(string))
	if h.Get("Content-Encoding") != "" && r.Header.Get("Range") == "" {
		h.Set("Content-Length", strconv.Itoa(len(data)))
	}
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
}

// gzipped returns the gzip variant of name, compressed once and cached, or nil when name has no
// brotli variant (the build's mark of a compressible file) or gzip would not be smaller.
func gzipped(fsys fs.FS, name string, cache *sync.Map) []byte {
	if v, ok := cache.Load(name); ok {
		return v.([]byte)
	}
	var out []byte
	if _, err := fs.Stat(fsys, name+".br"); err == nil {
		if raw, err := fs.ReadFile(fsys, name); err == nil {
			var buf bytes.Buffer
			zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
			if _, err := zw.Write(raw); err == nil && zw.Close() == nil && buf.Len() < len(raw) {
				out = buf.Bytes()
			}
		}
	}
	v, _ := cache.LoadOrStore(name, out)
	return v.([]byte)
}

// preferred lists the encodings the Accept-Encoding header allows, best first: higher q wins,
// ties keep brotli before gzip, q=0 refuses, and * covers encodings not named.
func preferred(accept string) []struct{ token, ext string } {
	q := map[string]float64{}
	for _, part := range strings.Split(accept, ",") {
		tok, params, _ := strings.Cut(part, ";")
		tok = strings.ToLower(strings.TrimSpace(tok))
		v := 1.0
		if k, val, ok := strings.Cut(strings.TrimSpace(params), "="); ok && strings.TrimSpace(k) == "q" {
			if f, err := strconv.ParseFloat(strings.TrimSpace(val), 64); err == nil {
				v = f
			}
		}
		if tok != "" {
			q[tok] = v
		}
	}
	type cand struct {
		token, ext string
		q          float64
	}
	var out []cand
	for _, e := range encodings {
		v, ok := q[e.token]
		if !ok {
			v, ok = q["*"]
		}
		if ok && v > 0 {
			out = append(out, cand{e.token, e.ext, v})
		}
	}
	if len(out) == 2 && out[1].q > out[0].q {
		out[0], out[1] = out[1], out[0]
	}
	res := make([]struct{ token, ext string }, len(out))
	for i, c := range out {
		res[i] = struct{ token, ext string }{c.token, c.ext}
	}
	return res
}

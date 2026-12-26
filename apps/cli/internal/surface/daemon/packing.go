package daemon

import (
	"compress/gzip"
	"net/http"
	"strings"
)

// packFrom is the smallest answer worth compressing.
const packFrom = 1 << 10

// nearby reports a client on this machine, which gains nothing from compression.
func nearby(r *http.Request) bool {
	loopback, _ := hostKind(r)
	return loopback && r.Header.Get("X-Forwarded-For") == ""
}

// packing is w compressing the JSON it is given for a client that reads gzip from somewhere else;
// done ends the answer. The live channel and a saved server's answers pass as they are.
func packing(w http.ResponseWriter, r *http.Request) (_ http.ResponseWriter, done func()) {
	if r.Method != http.MethodGet || nearby(r) || r.URL.Path == "/v1/live" || strings.HasPrefix(r.URL.Path, "/v1/servers/") ||
		!strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		return w, func() {}
	}
	p := &packer{ResponseWriter: w}
	return p, p.done
}

// packer decides at the first write, when the kind and the size of the answer are known.
type packer struct {
	http.ResponseWriter
	code int
	sent bool
	zw   *gzip.Writer
}

func (p *packer) WriteHeader(code int) {
	if p.code == 0 {
		p.code = code
	}
}

func (p *packer) Write(b []byte) (int, error) {
	if !p.sent {
		h := p.Header()
		if (p.code == 0 || p.code == http.StatusOK) && len(b) >= packFrom && h.Get("Content-Encoding") == "" && strings.HasPrefix(h.Get("Content-Type"), "application/json") {
			h.Set("Content-Encoding", "gzip")
			h.Add("Vary", "Accept-Encoding")
			h.Del("Content-Length")
			p.zw, _ = gzip.NewWriterLevel(p.ResponseWriter, gzip.BestSpeed)
		}
		p.head()
	}
	if p.zw != nil {
		return p.zw.Write(b)
	}
	return p.ResponseWriter.Write(b)
}

func (p *packer) head() {
	if !p.sent && p.code != 0 {
		p.ResponseWriter.WriteHeader(p.code)
	}
	p.sent = true
}

// Flush is for the handlers that stream.
func (p *packer) Flush() {
	p.head()
	if p.zw != nil {
		_ = p.zw.Flush()
	}
	if f, ok := p.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap lets http.ResponseController reach the connection.
func (p *packer) Unwrap() http.ResponseWriter { return p.ResponseWriter }

func (p *packer) done() {
	p.head()
	if p.zw != nil {
		_ = p.zw.Close()
	}
}

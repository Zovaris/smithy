package daemon

import (
	"encoding/json"
	"fmt"
	"image"
	_ "image/gif" // decoders for image.DecodeConfig and image.Decode
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// sessionFolders are the session's own folders: its working folder and smithy's folder for it.
func (sv *Server) sessionFolders(id string) (work, own string, ok bool) {
	sv.mu.Lock()
	l := sv.sessions[id]
	if l != nil {
		work = l.s.Dir
	}
	sv.mu.Unlock()
	return work, filepath.Join(SessionsDir(), id), l != nil
}

// saveSessionImage is POST /v1/sessions/{id}/images {data: base64}: an image attached from any
// client, a paired device's too, saved 0600 under the session's smithy folder; the path goes into
// the next message.
func (sv *Server) saveSessionImage(w http.ResponseWriter, r *http.Request) {
	_, own, ok := sv.sessionFolders(r.PathValue("id"))
	if !ok {
		sessionErr(w, errNoSession)
		return
	}
	data, ext, ok := sentImage(w, r)
	if !ok {
		return
	}
	dir := filepath.Join(own, "images")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		writeJSON(w, 500, map[string]string{"error": text.Clean(err.Error())})
		return
	}
	if dirBytes(dir)+int64(len(data)) > sessionImagesMax {
		writeJSON(w, 413, map[string]string{"error": "this session's images are over 256 MiB; start a new session"})
		return
	}
	p := filepath.Join(dir, fmt.Sprintf("image-%d%s", time.Now().UnixNano(), ext))
	if err := writeNew(p, data); err != nil {
		writeJSON(w, 500, map[string]string{"error": text.Clean(err.Error())})
		return
	}
	writeJSON(w, 200, map[string]string{"path": p})
}

// sentImage is the image in the body {data: base64}; ok false: the refusal is written.
func sentImage(w http.ResponseWriter, r *http.Request) (data []byte, ext string, ok bool) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return nil, "", false
	}
	var req struct {
		Data []byte `json:"data"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, imageMaxBytes/3*4+4<<10)).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]string{"error": `body must be {"data":base64}, at most 32 MiB`})
		return nil, "", false
	}
	if ext = imageExt[http.DetectContentType(req.Data)]; ext == "" {
		writeJSON(w, 400, map[string]string{"error": "not a png, jpeg, gif or webp image"})
		return nil, "", false
	}
	return req.Data, ext, true
}

// takePastes moves the images msg attaches that were added before session id was there into its own
// folder, so they last as long as its history, and gives msg with where they are now.
func (sv *Server) takePastes(id, msg string) string {
	sv.pastes.mu.Lock()
	defer sv.pastes.mu.Unlock()
	if sv.pastes.dir == "" || !strings.Contains(msg, sv.pastes.dir) {
		return msg
	}
	dir := filepath.Join(SessionsDir(), id, "images")
	lines := strings.Split(msg, "\n")
	for i, p := range lines {
		if filepath.Dir(p) != sv.pastes.dir || os.MkdirAll(dir, 0o700) != nil {
			continue
		}
		if to := filepath.Join(dir, filepath.Base(p)); os.Rename(p, to) == nil {
			lines[i] = to
		}
	}
	return strings.Join(lines, "\n")
}

func writeNew(p string, b []byte) error {
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// broad reports whether a session's working folder is too wide to serve images from: the root,
// the home folder or a folder holding it, where every photo the user has would be in reach.
func broad(dir string) bool {
	if dir == "" {
		return true
	}
	d, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return true
	}
	home, _ := os.UserHomeDir()
	if h, err := filepath.EvalSymlinks(home); err == nil {
		home = h
	}
	return filepath.Dir(d) == d || home != "" && underAny(home, d)
}

// sessionImagesMax caps what one session's uploaded images may take on disk.
const sessionImagesMax = 256 << 20

func dirBytes(dir string) int64 {
	var n int64
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if fi, err := e.Info(); err == nil && fi.Mode().IsRegular() {
			n += fi.Size()
		}
	}
	return n
}

// underAny reports whether p, with every link resolved, lies under one of roots (links resolved too).
func underAny(p string, roots ...string) bool {
	for _, root := range roots {
		if root == "" {
			continue
		}
		rr, err := filepath.EvalSymlinks(root)
		if err != nil {
			continue
		}
		if rel, err := filepath.Rel(rr, p); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
			return true
		}
	}
	return false
}

// sessionImage is GET /v1/sessions/{id}/image?path=: an image file under the session's working
// folder, its smithy folder or the paste folder, so a client shows attached and generated images.
// The path must be absolute and stay inside those folders as written and with links resolved;
// the bytes must sniff as png, jpeg, gif or webp. Nothing else is served.
func (sv *Server) sessionImage(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		writeJSON(w, 403, map[string]string{"error": "cross-site request"})
		return
	}
	work, own, ok := sv.sessionFolders(r.PathValue("id"))
	if !ok {
		sessionErr(w, errNoSession)
		return
	}
	if broad(work) {
		work = ""
	}
	p := r.URL.Query().Get("path")
	refuse := func() { writeJSON(w, 404, map[string]string{"error": "no such image in this session"}) }
	if !filepath.IsAbs(p) || filepath.Clean(p) != p {
		refuse()
		return
	}
	roots := []string{work, own, PasteRoot()}
	real, err := filepath.EvalSymlinks(p)
	if err != nil || !underAny(real, roots...) {
		refuse()
		return
	}
	f, err := os.Open(real)
	if err != nil {
		refuse()
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > imageMaxBytes {
		refuse()
		return
	}
	head := make([]byte, 512)
	n, _ := f.Read(head)
	ct := http.DetectContentType(head[:n])
	if imageExt[ct] == "" {
		refuse()
		return
	}
	if _, err := f.Seek(0, 0); err != nil {
		refuse()
		return
	}
	if _, _, err := image.DecodeConfig(f); err != nil && ct != "image/webp" {
		refuse()
		return
	}
	if _, err := f.Seek(0, 0); err != nil {
		refuse()
		return
	}
	h := w.Header()
	h.Set("Content-Type", ct)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "private, max-age=300")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	http.ServeContent(w, r, "", fi.ModTime(), f)
}

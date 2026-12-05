// Package tunnel runs a Cloudflare quick tunnel (ADR 0023): it finds cloudflared, downloads the
// version pinned here only when asked, checks its sha256 and reads the public URL cloudflared
// prints. It never logs in to Cloudflare or creates an account.
package tunnel

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Version is the cloudflared release smithy downloads. Each smithy release updates it and Assets.
const Version = "2026.12.0"

// ReleaseBase is where the pinned assets live: <ReleaseBase>/<Version>/<asset>.
const ReleaseBase = "https://github.com/cloudflare/cloudflared/releases/download"

// Asset is one pinned download: Sum is the sha256 of the file served, Bin that of the cloudflared
// binary inside it (the same for a raw binary, the extracted file for a .tgz).
type Asset struct {
	Name, Sum, Bin string
}

// Assets are the pinned cloudflared downloads per GOOS/GOARCH, checked with gh api and by hashing
// the downloads.
var Assets = map[string]Asset{
	"darwin/arm64":  {"cloudflared-darwin-arm64.tgz", "898c3fbb9660b56c1badc03e9cb978e9c503c206dc9ce611126da681de726d60", "95b34a85e06aa1d11e3b62fc305fa41078f33db0774f9c6ef5a298f52b1ba9dc"},
	"darwin/amd64":  {"cloudflared-darwin-amd64.tgz", "09d1bf18ac1659e14d008e4111be2e312b0227173ace39f96219c8e1fa3bf5a7", "0a36e20797f48bf8db09baa95a99a5f1293ebdc027b46ad9bc82b3166e0d791b"},
	"linux/amd64":   {"cloudflared-linux-amd64", "55a73f40dfac9bee4a3bde83d8e8ff9364ba35816c4921adca949dc4fb9ba3ef", "55a73f40dfac9bee4a3bde83d8e8ff9364ba35816c4921adca949dc4fb9ba3ef"},
	"linux/arm64":   {"cloudflared-linux-arm64", "113022beb797eb4bb1fa4a32f451aac7ea013dbfad1a55ee22b59c424bf2d373", "113022beb797eb4bb1fa4a32f451aac7ea013dbfad1a55ee22b59c424bf2d373"},
	"windows/amd64": {"cloudflared-windows-amd64.exe", "d0e5ea55d46d0d28e5b55029f5a960b08751594634eb75e43652aeeb0082bcba", "d0e5ea55d46d0d28e5b55029f5a960b08751594634eb75e43652aeeb0082bcba"},
}

// maxDownload caps a download; the largest pinned asset is about 56 MB.
const maxDownload = 200 << 20

// ErrNotFound is no cloudflared on PATH, in SMITHY_CLOUDFLARED or downloaded to the bin dir.
var ErrNotFound = errors.New("cloudflared not found")

// BinName is cloudflared's file name on this OS.
func BinName() string {
	if runtime.GOOS == "windows" {
		return "cloudflared.exe"
	}
	return "cloudflared"
}

// Find is the cloudflared to run: $SMITHY_CLOUDFLARED, then PATH, then the copy in binDir, which
// must still match its pinned sha256. SMITHY_CLOUDFLARED=off turns the transport off.
func Find(binDir string) (string, error) {
	switch env := strings.TrimSpace(os.Getenv("SMITHY_CLOUDFLARED")); env {
	case "off":
		return "", errors.New("cloudflared is off (SMITHY_CLOUDFLARED=off)")
	case "":
	default:
		if _, err := os.Stat(env); err != nil {
			return "", fmt.Errorf("SMITHY_CLOUDFLARED: %w", err)
		}
		return env, nil
	}
	if p, err := exec.LookPath(BinName()); err == nil {
		return p, nil
	}
	p := filepath.Join(binDir, BinName())
	if _, err := os.Stat(p); err != nil {
		return "", ErrNotFound
	}
	a, ok := Assets[runtime.GOOS+"/"+runtime.GOARCH]
	if !ok {
		return "", fmt.Errorf("no pinned cloudflared for %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	if err := checkFile(p, a.Bin); err != nil {
		return "", fmt.Errorf("%s: %w; delete it and run smithy remote on --cloudflare again", p, err)
	}
	return p, nil
}

func checkFile(p, sum string) error {
	f, err := os.Open(p)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != sum {
		return fmt.Errorf("sha256 %s does not match the pinned %s", got, sum)
	}
	return nil
}

// Download fetches the pinned cloudflared for this platform from base (ReleaseBase in use) into
// binDir. It refuses a file whose sha256 differs from the pin and marks the binary executable only
// after the check; the file appears under its name only when complete (temp file, then rename).
func Download(ctx context.Context, client *http.Client, base, binDir string) (string, error) {
	return download(ctx, client, base, binDir, runtime.GOOS+"/"+runtime.GOARCH)
}

func download(ctx context.Context, client *http.Client, base, binDir, platform string) (string, error) {
	a, ok := Assets[platform]
	if !ok {
		return "", fmt.Errorf("no pinned cloudflared for %s; install it yourself (https://developers.cloudflare.com/cloudflare-one/networks/connectors/cloudflare-tunnel/downloads/)", platform)
	}
	url := strings.TrimRight(base, "/") + "/" + Version + "/" + a.Name
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	res, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download %s: %s", url, res.Status)
	}
	h := sha256.New()
	var buf bytes.Buffer
	n, err := io.Copy(io.MultiWriter(&buf, h), io.LimitReader(res.Body, maxDownload+1))
	if err != nil {
		return "", fmt.Errorf("download %s: %w", url, err)
	}
	if n > maxDownload {
		return "", fmt.Errorf("download %s: larger than %d MB", url, maxDownload>>20)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != a.Sum {
		return "", fmt.Errorf("refusing %s: sha256 %s does not match the pinned %s", a.Name, got, a.Sum)
	}
	bin := buf.Bytes()
	if strings.HasSuffix(a.Name, ".tgz") {
		if bin, err = untar(bin, "cloudflared"); err != nil {
			return "", fmt.Errorf("%s: %w", a.Name, err)
		}
	}
	if sum := sha256.Sum256(bin); hex.EncodeToString(sum[:]) != a.Bin {
		return "", fmt.Errorf("refusing %s: the binary inside does not match the pinned sha256", a.Name)
	}
	if err := os.MkdirAll(binDir, 0o700); err != nil {
		return "", err
	}
	name := "cloudflared"
	if strings.HasPrefix(platform, "windows/") {
		name += ".exe"
	}
	dst := filepath.Join(binDir, name)
	tmp, err := os.CreateTemp(binDir, ".cloudflared-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(bin); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Chmod(tmp.Name(), 0o755); err != nil {
		return "", err
	}
	if err := os.Rename(tmp.Name(), dst); err != nil {
		return "", err
	}
	return dst, nil
}

// untar returns the regular file called name at the top of a gzipped tar; nothing is written to
// disk from the archive's own paths.
func untar(b []byte, name string) ([]byte, error) {
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(zr)
	for {
		hd, err := tr.Next()
		if err == io.EOF {
			return nil, fmt.Errorf("no %s in the archive", name)
		}
		if err != nil {
			return nil, err
		}
		if hd.Typeflag == tar.TypeReg && strings.TrimPrefix(hd.Name, "./") == name {
			return io.ReadAll(io.LimitReader(tr, maxDownload))
		}
	}
}

var urlRe = regexp.MustCompile(`https://[a-z0-9-]+\.trycloudflare\.com`)

// Tunnel is a running quick tunnel: cloudflared as a child process.
type Tunnel struct {
	URL     string
	Started time.Time
	cmd     *exec.Cmd
	done    chan struct{}
	err     error
	mu      sync.Mutex
}

// Start runs `cloudflared tunnel --no-autoupdate --url <target>` and waits up to wait for the
// trycloudflare URL it prints. The child stops when ctx ends or Stop is called.
func Start(ctx context.Context, bin, target string, wait time.Duration) (*Tunnel, error) {
	cmd := exec.CommandContext(ctx, bin, "tunnel", "--no-autoupdate", "--metrics", "127.0.0.1:0", "--url", target)
	cmd.Stdout = io.Discard
	r, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	t := &Tunnel{cmd: cmd, done: make(chan struct{}), Started: time.Now()}
	found := make(chan string, 1)
	var tail []string
	go func() {
		sc := bufio.NewScanner(r)
		for sc.Scan() {
			l := sc.Text()
			if u := urlRe.FindString(l); u != "" {
				select {
				case found <- u:
				default:
				}
			}
			t.mu.Lock()
			if tail = append(tail, l); len(tail) > 5 {
				tail = tail[1:]
			}
			t.mu.Unlock()
		}
		t.err = cmd.Wait()
		close(t.done)
	}()
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case u := <-found:
		t.URL = u
		return t, nil
	case <-t.done:
		t.mu.Lock()
		defer t.mu.Unlock()
		return nil, fmt.Errorf("cloudflared exited before it printed a URL: %v\n%s", t.err, strings.Join(tail, "\n"))
	case <-timer.C:
		t.Stop()
		return nil, fmt.Errorf("cloudflared printed no trycloudflare URL within %s", wait)
	}
}

// Done is closed when cloudflared has exited.
func (t *Tunnel) Done() <-chan struct{} { return t.done }

// Stop ends cloudflared and waits for it, at most 5 seconds.
func (t *Tunnel) Stop() {
	if t.cmd.Process != nil {
		_ = t.cmd.Process.Kill()
	}
	select {
	case <-t.done:
	case <-time.After(5 * time.Second):
	}
}

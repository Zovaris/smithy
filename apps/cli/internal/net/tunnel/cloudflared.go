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
const Version = "2026.12.2"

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
	"darwin/arm64":  {"cloudflared-darwin-arm64.tgz", "9a01239dc2fbdb1af4b7ea7230db612069ae2e6a2ca4466ee70e18b04b7156e3", "fc141a98e7ea45a691b9c5b72fde614b1e5f17bf4ae3e499084a8da6d6595082"},
	"darwin/amd64":  {"cloudflared-darwin-amd64.tgz", "f64432dc7b116f78f70853900cc2bb2fd8bc2d9b38acd704b23dcdce2cacfa97", "9baf2bba0c2d8e7cf4e78e7a452cd69a045d4c02d4b46e2267d2bb8e5230bbe7"},
	"linux/amd64":   {"cloudflared-linux-amd64", "758796d8fdea3c095a6899865e50a7a80b99d12d63a6e0e881ac14dcb1da51c2", "758796d8fdea3c095a6899865e50a7a80b99d12d63a6e0e881ac14dcb1da51c2"},
	"linux/arm64":   {"cloudflared-linux-arm64", "4dcab96c353485a9b7f3919c2762f2875560553469460c821a696b6f16e2d947", "4dcab96c353485a9b7f3919c2762f2875560553469460c821a696b6f16e2d947"},
	"windows/amd64": {"cloudflared-windows-amd64.exe", "6957105acaf646bd45a85f651057bde93738a7124dc41d6324f8abfe530a7264", "6957105acaf646bd45a85f651057bde93738a7124dc41d6324f8abfe530a7264"},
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

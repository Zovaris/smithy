package tunnel

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/x/testkit"
)

func sum(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

func tgz(t *testing.T, name string, body []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	tw.WriteHeader(&tar.Header{Name: "../evil", Mode: 0o755, Size: 4, Typeflag: tar.TypeReg})
	tw.Write([]byte("evil"))
	tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg})
	tw.Write(body)
	tw.Close()
	zw.Close()
	return buf.Bytes()
}

// serve pins one fake asset for a fake platform and serves files from a map.
func serve(t *testing.T, platform string, a Asset, files map[string][]byte) string {
	t.Helper()
	old := Assets[platform]
	Assets[platform] = a
	t.Cleanup(func() {
		if old.Name == "" {
			delete(Assets, platform)
		} else {
			Assets[platform] = old
		}
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, ok := files[strings.TrimPrefix(r.URL.Path, "/"+Version+"/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(b)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestDownloadRawChecksAndMarksExecutable(t *testing.T) {
	bin := []byte("#!/bin/sh\necho hi\n")
	base := serve(t, "test/raw", Asset{"cf-raw", sum(bin), sum(bin)}, map[string][]byte{"cf-raw": bin})
	dir := t.TempDir()
	p, err := download(context.Background(), http.DefaultClient, base, dir, "test/raw")
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(p)
	fi, _ := os.Stat(p)
	if !bytes.Equal(got, bin) || (runtime.GOOS != "windows" && fi.Mode().Perm()&0o100 == 0) {
		t.Fatalf("%q %v", got, fi.Mode())
	}
}

func TestDownloadRefusesAChecksumMismatch(t *testing.T) {
	bin := []byte("tampered")
	base := serve(t, "test/bad", Asset{"cf-bad", sum([]byte("original")), sum([]byte("original"))}, map[string][]byte{"cf-bad": bin})
	dir := t.TempDir()
	_, err := download(context.Background(), http.DefaultClient, base, dir, "test/bad")
	if err == nil || !strings.Contains(err.Error(), "does not match the pinned") {
		t.Fatalf("a mismatch refuses: %v", err)
	}
	if ents, _ := os.ReadDir(dir); len(ents) != 0 {
		t.Fatalf("nothing is left behind: %v", ents)
	}
}

func TestDownloadTgzTakesOnlyTheBinary(t *testing.T) {
	bin := []byte("the binary")
	arch := tgz(t, "cloudflared", bin)
	base := serve(t, "test/tgz", Asset{"cf.tgz", sum(arch), sum(bin)}, map[string][]byte{"cf.tgz": arch})
	dir := t.TempDir()
	p, err := download(context.Background(), http.DefaultClient, base, filepath.Join(dir, "bin"), "test/tgz")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(p); !bytes.Equal(got, bin) {
		t.Fatalf("%q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "evil")); err == nil {
		t.Fatal("an archive path never reaches the disk")
	}
}

func TestDownloadRefusesAnArchiveWithTheWrongBinary(t *testing.T) {
	arch := tgz(t, "cloudflared", []byte("swapped"))
	base := serve(t, "test/tgz2", Asset{"cf.tgz", sum(arch), sum([]byte("expected"))}, map[string][]byte{"cf.tgz": arch})
	if _, err := download(context.Background(), http.DefaultClient, base, t.TempDir(), "test/tgz2"); err == nil {
		t.Fatal("the binary inside is checked too")
	}
}

func TestFindRechecksTheDownloadedCopy(t *testing.T) {
	a, ok := Assets[runtime.GOOS+"/"+runtime.GOARCH]
	if !ok {
		t.Skip("no pin for this platform")
	}
	t.Setenv("PATH", t.TempDir())
	t.Setenv("SMITHY_CLOUDFLARED", "")
	dir := t.TempDir()
	if _, err := Find(dir); err != ErrNotFound {
		t.Fatalf("none: %v", err)
	}
	testkit.Exe(filepath.Join(dir, BinName()), "changed")
	if _, err := Find(dir); err == nil || !strings.Contains(err.Error(), a.Bin) {
		t.Fatalf("a changed copy is refused: %v", err)
	}
	t.Setenv("SMITHY_CLOUDFLARED", "off")
	if _, err := Find(dir); err == nil {
		t.Fatal("off turns it off")
	}
}

func TestPinsCoverTheReleasePlatforms(t *testing.T) {
	for _, p := range []string{"darwin/arm64", "darwin/amd64", "linux/amd64", "linux/arm64", "windows/amd64"} {
		a := Assets[p]
		if a.Name == "" || len(a.Sum) != 64 || len(a.Bin) != 64 {
			t.Errorf("%s: %+v", p, a)
		}
	}
}

func TestStartReadsTheURLAndStops(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script")
	}
	p := filepath.Join(t.TempDir(), "cloudflared")
	testkit.Exe(p, "#!/bin/sh\necho 'INF |  https://abc-def-1.trycloudflare.com  |' >&2\nexec sleep 60\n")
	tn, err := Start(context.Background(), p, "http://127.0.0.1:1", 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if tn.URL != "https://abc-def-1.trycloudflare.com" {
		t.Fatal(tn.URL)
	}
	tn.Stop()
	select {
	case <-tn.Done():
	default:
		t.Fatal("Stop ends the child")
	}
}

func TestStartReportsAnEarlyExit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script")
	}
	p := filepath.Join(t.TempDir(), "cloudflared")
	testkit.Exe(p, "#!/bin/sh\necho 'failed to request quick Tunnel' >&2\nexit 1\n")
	if _, err := Start(context.Background(), p, "http://127.0.0.1:1", 5*time.Second); err == nil || !strings.Contains(err.Error(), "quick Tunnel") {
		t.Fatalf("%v", err)
	}
}

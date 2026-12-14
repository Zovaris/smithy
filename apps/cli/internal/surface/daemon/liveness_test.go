package daemon

import (
	"context"
	"net/http"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/mdrender"
	"github.com/Zovaris/smithy/apps/cli/internal/x/testkit"
)

// hangingTool writes a stand-in program that never answers, for the helpers the views run.
func hangingTool(t *testing.T, name string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell stand-in")
	}
	p := filepath.Join(t.TempDir(), name)
	if err := testkit.Exe(p, "#!/bin/sh\nexec sleep 30\n"); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPRViewDoesNotWaitOnASlowGitHub(t *testing.T) {
	release := make(chan struct{})
	u, id, _, sv := prTest(t, func(d, branch, known string) (*PRInfo, error) {
		<-release
		return &PRInfo{Number: 9, Title: "Late", State: "OPEN"}, nil
	})
	sv.Changes.ReviewWait = 100 * time.Millisecond
	start := time.Now()
	var v PRView
	if c := getJSONAt(t, u+"/v1/sessions/"+id+"/pr", &v); c != 200 {
		t.Fatalf("code %d", c)
	}
	if time.Since(start) > 5*time.Second || v.PR != nil || !strings.Contains(v.GitHub, "slow") || v.Branch != "feat" || len(v.Files) == 0 {
		t.Fatalf("a slow GitHub: took %v, view %+v", time.Since(start), v)
	}
	close(release)
	deadline := time.Now().Add(5 * time.Second)
	for v = (PRView{}); v.PR == nil && time.Now().Before(deadline); {
		time.Sleep(20 * time.Millisecond)
		v = PRView{}
		getJSONAt(t, u+"/v1/sessions/"+id+"/pr", &v)
	}
	if v.PR == nil || v.PR.Number != 9 || v.GitHub != "" {
		t.Fatalf("the late answer shows on the next look: %+v", v)
	}
}

func TestSearchFilesStopsAHangingRg(t *testing.T) {
	t.Setenv("SMITHY_RG", hangingTool(t, "rg"))
	u, id, dir := filesTest(t)
	write(t, filepath.Join(dir, "a.go"), "needle\n")
	old := searchTimeout
	searchTimeout = 200 * time.Millisecond
	t.Cleanup(func() { searchTimeout = old })
	start := time.Now()
	var s FileSearch
	if c := getJSONAt(t, u+"/v1/sessions/"+id+"/files/search?q=needle", &s); c != 200 {
		t.Fatalf("code %d", c)
	}
	if time.Since(start) > 5*time.Second || !strings.Contains(s.Notice, "stopped") {
		t.Fatalf("a hanging rg: took %v, %+v", time.Since(start), s)
	}
}

// TestViewEndpointsLeakNoGoroutines reads every v0.29 view endpoint (files, search, PR, plans,
// stats) with hanging helpers and with requests the client gives up on, then checks the daemon
// is back to the goroutines it had before.
func TestViewEndpointsLeakNoGoroutines(t *testing.T) {
	// Set the globals before the server starts: cleanups run last-in first-out, so the restore
	// runs only after the server has closed and its abandoned handlers have returned.
	oldMD, oldSearch := mdrender.Timeout, searchTimeout
	mdrender.Timeout, searchTimeout = 200*time.Millisecond, 300*time.Millisecond
	t.Cleanup(func() { mdrender.Timeout, searchTimeout = oldMD, oldSearch })
	u, id, _, sv := prTest(t, func(d, branch, known string) (*PRInfo, error) { return &PRInfo{Number: 1}, nil })
	sv.Changes.ReviewWait = 100 * time.Millisecond
	t.Setenv("SMITHY_RG", hangingTool(t, "rg"))
	t.Setenv("SMITHY_MD", hangingTool(t, "smithy-md"))
	s := "/v1/sessions/" + id
	paths := []string{s + "/files", s + "/file?path=a.go&hl=1", s + "/files/marks", s + "/files/diff?path=a.go",
		s + "/files/find?q=a", s + "/files/search?q=B", s + "/pr", s + "/pr/diff?page=0", s + "/commits", s + "/commits/refs", s + "/commits?q=a&path=a.go", "/v1/plans", "/v1/stats"}
	// A round reads every path at once, so it lasts as long as the slowest view, not their sum.
	round := func(giveUp time.Duration) {
		var wg sync.WaitGroup
		for _, p := range paths {
			wg.Go(func() {
				ctx, cancel := context.WithTimeout(context.Background(), giveUp)
				defer cancel()
				r, _ := http.NewRequestWithContext(ctx, "GET", u+p, nil)
				r.Header.Set("Authorization", auth["Authorization"])
				if res, err := http.DefaultClient.Do(r); err == nil {
					res.Body.Close()
				}
			})
		}
		wg.Wait()
		http.DefaultClient.CloseIdleConnections()
	}
	round(10 * time.Second)
	base := settle(0)
	for range 3 {
		round(10 * time.Second)
		round(50 * time.Millisecond)
	}
	if n := settle(base); n > base {
		buf := make([]byte, 1<<20)
		t.Fatalf("goroutines: %d before, %d after\n%s", base, n, buf[:runtime.Stack(buf, true)])
	}
}

// settle waits up to 5s for the goroutine count to drop to want (0: until it stops falling) and
// returns it.
func settle(want int) int {
	n := runtime.NumGoroutine()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); {
		time.Sleep(50 * time.Millisecond)
		m := runtime.NumGoroutine()
		if want > 0 && m <= want || want == 0 && m == n {
			return m
		}
		n = m
	}
	return n
}

// A branch with no PR, no origin/HEAD and no upstream still diffs against origin/main, and with
// no base at all the view says why every file shows as added.
func TestPRViewFindsABaseWithoutGitHubOrSaysWhy(t *testing.T) {
	u, id, dir, _ := prTest(t, func(d, branch, known string) (*PRInfo, error) { return nil, nil })
	git(t, dir, "remote", "set-head", "origin", "-d")
	var v PRView
	getJSONAt(t, u+"/v1/sessions/"+id+"/pr", &v)
	if v.Base != "origin/main" || v.Ahead != 2 || v.Notice != "" {
		t.Fatalf("base: %+v", v)
	}
	git(t, dir, "update-ref", "-d", "refs/remotes/origin/main")
	v = PRView{}
	getJSONAt(t, u+"/v1/sessions/"+id+"/pr", &v)
	if v.Base != "" || !strings.Contains(v.Notice, "No base branch") {
		t.Fatalf("no base: %+v", v)
	}
}

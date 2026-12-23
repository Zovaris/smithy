package proxy

import (
	"bytes"
	"context"
	"encoding/base64"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/harness"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
)

// ownTerminal clears the variables an agent's shell has: these tests may run in one.
func ownTerminal(t *testing.T) {
	t.Helper()
	for v := harness.UnderAgent(); v != ""; v = harness.UnderAgent() {
		t.Setenv(v, "")
	}
}

func TestEventsApproverApproveDenyTimeout(t *testing.T) {
	ownTerminal(t)
	t.Setenv("SMITHY_HOME", filepath.Join(t.TempDir(), "h"))
	approve := EventsApprover(2*time.Second, 20*time.Millisecond, "me", "")
	answer := func(verb string) {
		for i := 0; i < 100; i++ {
			es, _ := events.Read(time.Time{}, 0)
			for j := len(es) - 1; j >= 0; j-- {
				if es[j].Kind == "secret_ask" && !answered[es[j].ID] {
					answered[es[j].ID] = true
					var out, errb bytes.Buffer
					if rc := Main([]string{verb, es[j].ID}, &out, &errb); rc != 0 {
						t.Errorf("%s rc %d %s", verb, rc, errb.String())
					}
					return
				}
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	go answer("approve")
	if !approve(context.Background(), Ask{Name: "linear", Host: "api.linear.app", Method: "POST", Path: "/graphql"}) {
		t.Error("approved ask denied")
	}
	go answer("deny")
	if approve(context.Background(), Ask{Name: "linear", Host: "api.linear.app", Method: "POST", Path: "/graphql"}) {
		t.Error("denied ask approved")
	}
	short := EventsApprover(100*time.Millisecond, 20*time.Millisecond, "me", "")
	if short(context.Background(), Ask{Name: "linear", Host: "api.linear.app", Method: "DELETE"}) {
		t.Error("timed-out ask approved")
	}
	es, _ := events.Read(time.Time{}, 0)
	for _, e := range es {
		if e.Kind == "secret_ask" && !strings.Contains(e.Detail, "POST api.linear.app/graphql with the key linear") && !strings.Contains(e.Detail, "DELETE") {
			t.Errorf("detail %q", e.Detail)
		}
	}
}

var answered = map[string]bool{}

func TestMainRefusesBadArgs(t *testing.T) {
	t.Parallel()
	var out, errb bytes.Buffer
	for _, a := range [][]string{{}, {"approve"}, {"approve", "x y"}, {"serve", "--addr"}} {
		if rc := Main(a, &out, &errb); rc == 0 {
			t.Errorf("%q accepted", a)
		}
	}
}

func TestAnswersRefusedInAnAgentsShell(t *testing.T) {
	t.Setenv("SMITHY_HOME", filepath.Join(t.TempDir(), "h"))
	ownTerminal(t)
	id := "0123456789abcdef"
	events.AppendProxy(events.Event{Kind: "secret_ask", ID: id, Until: time.Now().Add(time.Minute)})
	// An unattended worker, a chat session's agent, a task, a harness's own shell, the daemon's shell.
	for _, v := range []string{"SMITHY_AGENT_PROFILE", "SMITHY_SESSION_KEY", "SMITHY_TASK_ID", "CLAUDECODE", "CODEX_SANDBOX", harness.DaemonChild} {
		for _, verb := range []string{"approve", "deny"} {
			t.Run(v+" "+verb, func(t *testing.T) {
				t.Setenv(v, "1")
				var out, errb bytes.Buffer
				if rc := Main([]string{verb, id}, &out, &errb); rc != 1 || !strings.Contains(errb.String(), v+" is set") {
					t.Fatalf("rc %d %q", rc, errb.String())
				}
			})
		}
	}
	if e, _ := events.SecretAnswer(id); e != nil {
		t.Fatalf("an agent answered: %+v", e)
	}
}

func TestAnswerOnceFromTheCLI(t *testing.T) {
	t.Setenv("SMITHY_HOME", filepath.Join(t.TempDir(), "h"))
	ownTerminal(t)
	id := "0123456789abcdef"
	run := func(verb string) (int, string) {
		var out, errb bytes.Buffer
		rc := Main([]string{verb, id}, &out, &errb)
		return rc, out.String() + errb.String()
	}
	if rc, out := run("approve"); rc != 1 || !strings.Contains(out, "no such ask") {
		t.Fatalf("an ask nobody made: %d %q", rc, out)
	}
	events.AppendProxy(events.Event{Kind: "secret_ask", ID: id, Until: time.Now().Add(time.Minute)})
	if rc, out := run("deny"); rc != 0 || out != "secret_denied "+id+"\n" {
		t.Fatalf("deny: %d %q", rc, out)
	}
	if rc, out := run("approve"); rc != 1 || !strings.Contains(out, "already closed: denied, answered by smithy proxy") {
		t.Fatalf("a second answer: %d %q", rc, out)
	}
}

func TestAnAskerThatLeftIsDenied(t *testing.T) {
	t.Setenv("SMITHY_HOME", filepath.Join(t.TempDir(), "h"))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if EventsApprover(time.Minute, time.Millisecond, "me", "")(ctx, Ask{Name: "k", Host: "a.test", Method: "POST"}) {
		t.Fatal("approved with nobody waiting")
	}
	es, _ := events.Read(time.Time{}, 0)
	if len(es) != 2 || es[1].Kind != "secret_denied" {
		t.Fatalf("the ask stays open: %+v", es)
	}
}

func TestAskSaysWhatIsApproved(t *testing.T) {
	t.Parallel()
	a := Ask{Name: "linear", Host: "api.linear.app", Method: "POST", Path: "/graphql?q=\u202e\x1b[2Jx", Body: 85}
	if got, want := a.String(), "POST api.linear.app/graphql?q=%E2%80%AE%1B[2Jx with the key linear and a body of 85 bytes, not shown"; got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
	a.Path, a.Body = "/"+strings.Repeat("a", 400), -1
	got := a.String()
	if !strings.Contains(got, "… (cut: 101 more characters) with the key linear and a body of unknown size, not shown") {
		t.Fatalf("a cut path does not say so: %q", got)
	}
	if len([]rune(got)) > events.MaxAsk {
		t.Fatalf("%d runes: the log would cut it silently", len([]rune(got)))
	}
}

func TestShownPathNeverHoldsTheKey(t *testing.T) {
	t.Parallel()
	key := "k3y/with+odd=chars"
	for _, p := range []string{"/x?t=" + key, "/x?t=" + url.QueryEscape(key), "/x/" + url.PathEscape(key), "/x?t=" + base64.StdEncoding.EncodeToString([]byte(key)),
		"/x?t=%6b3y%2fwith%2Bodd%3dchars", "/x?t=%zz"} {
		got := shown(p, "k", key)
		if plain, _ := url.QueryUnescape(got); strings.Contains(got, key) || strings.Contains(plain, key) || strings.Contains(got, "%zz") {
			t.Errorf("%s is shown as %s", p, got)
		}
	}
	if got := shown("/v1/items?a=1%202", "k", key); got != "/v1/items?a=1%202" {
		t.Errorf("a plain path changed: %s", got)
	}
}

func TestServeDefaultAddrIsLoopback(t *testing.T) {
	t.Parallel()
	if DefaultAddr != "127.0.0.1:8877" {
		t.Fatalf("DefaultAddr = %q: the native proxy must not listen beyond this machine by default", DefaultAddr)
	}
}

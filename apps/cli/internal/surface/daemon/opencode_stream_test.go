package daemon

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/x/testkit"
)

// testdata/opencode-stream.jsonl is a recorded `opencode run --format json` turn: a read, a
// shell call, then the answer.
func TestOpencodeStreamReportsToolsOnceAndOneReply(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile("testdata/opencode-stream.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	o, r := &opencodeStream{}, &streamEmit{}
	for _, l := range bytes.SplitAfter(b, []byte("\n")) {
		if len(bytes.TrimSpace(l)) > 0 && !o.line(l, r) {
			t.Fatalf("not taken: %s", l)
		}
	}
	if len(r.tools) != 2 || r.tools[0].Name != "Read" || r.tools[1].Name != "Bash" || !strings.Contains(string(r.tools[1].Args), "ls /tmp") || r.tools[0].Took == "" {
		t.Fatalf("tools: %+v", r.tools)
	}
	if len(r.texts) != 1 || !strings.HasPrefix(o.reply(), "The `go.mod` declares") || strings.Contains(o.reply(), "> build") {
		t.Fatalf("texts %q reply %q", r.texts, o.reply())
	}
	if o.usage == nil || o.usage.Input != 11344+2296 || o.usage.CacheRead != 11264 || o.usage.GenMS != 556+675 {
		t.Fatalf("usage: %+v", o.usage)
	}
	if o.line([]byte("> build · hy4-flash-free\n"), r) {
		t.Fatal("plain lines are left to the caller")
	}
}

func TestOpencodeStreamKeepsTheErrorEvent(t *testing.T) {
	t.Parallel()
	o, r := &opencodeStream{}, &streamEmit{}
	l := `{"type":"error","error":{"type":"provider.free-limit","message":"Free usage limit reached. Connect a provider or subscribe to OpenCode Go to keep going, or switch models.","status":429}}`
	if !o.line([]byte(l), r) {
		t.Fatal("error event not taken")
	}
	if !strings.HasPrefix(o.err, "Free usage limit reached.") {
		t.Fatalf("err = %q", o.err)
	}
}

func TestTurnErrorNamesTheRealCauseOnce(t *testing.T) {
	t.Parallel()
	stderr := "smithy agent: opencode has no effort flag; it runs at its own default (AGENT_EFFORT=medium is set)\nsmithy agent: pool: none\n"
	if got := turnError(stderr, "Free usage limit reached.", errors.New("exit status 1")).Error(); got != "smithy agent: Free usage limit reached." {
		t.Errorf("stream error first: %q", got)
	}
	if got := turnError("smithy agent: boom\n", "", errors.New("exit status 1")).Error(); got != "smithy agent: boom" {
		t.Errorf("no double prefix: %q", got)
	}
	if got := turnError("", "", errors.New("exit status 1")).Error(); got != "smithy agent: exit status 1" {
		t.Errorf("fallback: %q", got)
	}
}

// testdata/opencode-free-limit.jsonl is the line `opencode run --format json` prints on stdout when
// the free usage limit is hit; the failed turn must name it, with when to retry.
func TestOpencodeFreeLimitFixtureIsTheTurnError(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile("testdata/opencode-free-limit.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	o, r := &opencodeStream{}, &streamEmit{}
	if !o.line(b, r) {
		t.Fatal("error event not taken")
	}
	want := "Free usage limit reached. Connect a provider or subscribe to OpenCode Go to keep going, or switch models. (retry in ~9h 41m)"
	if o.err != want {
		t.Fatalf("err = %q", o.err)
	}
	if got := turnError("smithy agent: exit status 1\n", o.err, errors.New("exit status 1")).Error(); got != "smithy agent: "+want {
		t.Errorf("turn error = %q", got)
	}
}

func TestOpencodeTurnWithAnErrorEventFailsWithItsMessage(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	exe := filepath.Join(dir, "fake")
	src, _ := filepath.Abs("testdata/opencode-free-limit.jsonl")
	script := "#!/bin/sh\nwhile [ \"$1\" != --log ]; do shift; done\ncat '" + src + "' > \"$2\"\necho 'smithy agent: exit status 1' >&2\nexit 1\n"
	if err := testkit.Exe(exe, script); err != nil {
		t.Fatal(err)
	}
	r := &cliRunner{exe: exe, agent: "opencode", dir: dir, sdir: dir}
	_, err := r.Turn(context.Background(), "hi", nil, &streamEmit{})
	if err == nil || !strings.Contains(err.Error(), "Free usage limit reached.") || !strings.Contains(err.Error(), "retry in ~9h 41m") {
		t.Fatalf("err = %v", err)
	}
}

func TestOpencodeStreamContextAndKnownZeroCache(t *testing.T) {
	t.Parallel()
	o, r := &opencodeStream{}, &streamEmit{}
	o.line([]byte(`{"type":"step_finish","part":{"tokens":{"input":9471,"output":76,"reasoning":0,"cache":{"read":0,"write":0}}}}`), r)
	if rate, ok := o.usage.CacheHitRate(); !ok || rate != 0 {
		t.Fatalf("a reported 0 cache read is 0%%, not unknown: %+v", o.usage)
	}
	o.line([]byte(`{"type":"step_finish","part":{"tokens":{"input":448,"output":49,"reasoning":0,"cache":{"read":10240,"write":0}}}}`), r)
	if o.usage.Context != 448+10240 || o.usage.Input != 9471+448 {
		t.Fatalf("context is the last step's prompt, totals the sum: %+v", o.usage)
	}
	o2 := &opencodeStream{}
	o2.line([]byte(`{"type":"step_finish","part":{"tokens":{"input":10,"output":1}}}`), r)
	if _, ok := o2.usage.CacheHitRate(); ok {
		t.Fatalf("no cache field is unknown: %+v", o2.usage)
	}
}

// opencode run --standalone starts a private server whose model catalog can miss a model the
// background service (what `opencode models` asks) lists; the failed turn must say so and how to go on.
func TestOpencodeModelUnavailableSaysWhyAndWhatToDo(t *testing.T) {
	t.Parallel()
	got := turnError("", "Model unavailable: opencode/muse-ember-1.1-free", errors.New("exit status 1")).Error()
	for _, want := range []string{"Model unavailable: opencode/muse-ember-1.1-free", "--standalone", "retry", "/model"} {
		if !strings.Contains(got, want) {
			t.Errorf("turn error %q lacks %q", got, want)
		}
	}
	if len(got) > 320 {
		t.Errorf("turn error too long for the status line: %d", len(got))
	}
}

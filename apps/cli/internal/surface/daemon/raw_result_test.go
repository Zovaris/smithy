package daemon

import (
	"context"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/x/testkit"
)

// A role's turn logs claude's result object, which smithy agent then replaces with its text. Read
// in between, the object must not reach the conversation, whatever the order of its keys.
func TestClaudesRawResultIsNeverText(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("shell script stand-in")
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "fake")
	raw := `{"duration_api_ms":951,"usage":{"input_tokens":2,"output_tokens":30},"is_error":false,"result":"Hello!","type":"result","subtype":"success"}`
	script := "#!/bin/sh\nwhile [ \"$1\" != --log ]; do shift; done\nprintf '%s\\n' 'working' '" + raw + "' > \"$2\"\nsleep 1\necho 'Hello!' > \"$2\"\n"
	if err := testkit.Exe(exe, script); err != nil {
		t.Fatal(err)
	}
	e := &streamEmit{}
	reply, err := (&cliRunner{exe: exe, agent: "default", dir: dir, sdir: dir}).Turn(context.Background(), "hi", nil, e)
	if got := strings.Join(e.texts, ""); err != nil || reply != "Hello!\n" || got != "working\n" {
		t.Fatalf("reply %q, streamed %q, err %v", reply, got, err)
	}
}

func TestCodexStartIsReadInAnyKeyOrder(t *testing.T) {
	t.Parallel()
	for l, want := range map[string]bool{
		`{"type":"turn.started"}`:                   true,
		`{"id":"1","type":"turn.started"}` + "\n":   true,
		`{"type":"item","text":"\"turn.started\""}`: false,
		`{"type":"item","text":"turn.started"}`:     false,
		`"turn.started"`:                            false,
	} {
		if codexStarted([]byte(l)) != want {
			t.Errorf("%s: want %v", l, want)
		}
	}
}

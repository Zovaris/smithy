package daemon

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
)

type startEmit struct {
	streamEmit
	log []string
}

func (r *startEmit) ToolStart(t ToolEvent) {
	r.log = append(r.log, "start "+t.ID+" "+t.Name+" "+string(t.Args))
}
func (r *startEmit) Tool(t ToolEvent) {
	r.log = append(r.log, "end "+t.ID+" "+t.Name+" "+string(t.Args)+" "+t.Output+" "+t.Took)
}

func TestClaudeSaysWhenACallStarts(t *testing.T) {
	t.Parallel()
	c, r := newClaudeStream(), &startEmit{}
	c.line([]byte(`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"go vet"}}]}}`), r)
	if len(r.log) != 1 || r.log[0] != `start t1 Bash {"command":"go vet"}` {
		t.Fatalf("%q", r.log)
	}
	c.line([]byte(`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"ok"}]}}`), r)
	if len(r.log) != 2 || !strings.HasPrefix(r.log[1], "end t1 Bash") {
		t.Fatalf("%q", r.log)
	}
}

func TestCodexReportsItsCalls(t *testing.T) {
	t.Parallel()
	c, r, at := codexTools{}, &startEmit{}, time.Unix(100, 0)
	for i, l := range []string{
		`{"type":"item.started","item":{"id":"i1","type":"command_execution","command":"/bin/zsh -lc 'go test ./...'","aggregated_output":"","exit_code":null,"status":"in_progress"}}`,
		`{"type":"item.completed","item":{"id":"i1","type":"command_execution","command":"/bin/zsh -lc 'go test ./...'","aggregated_output":"ok","exit_code":0,"status":"completed"}}`,
		`{"type":"item.completed","item":{"id":"i2","type":"file_change","changes":[{"path":"a.go","kind":"update"},{"path":"b.go","kind":"add"}],"status":"completed"}}`,
		`{"type":"item.completed","item":{"id":"i3","type":"mcp_tool_call","server":"linear","tool":"get_issue","arguments":{"id":"A-1"},"result":{"content":[{"type":"text","text":"found"}]},"error":null,"status":"completed"}}`,
		`{"type":"item.completed","item":{"id":"i4","type":"agent_message","text":"Done."}}`,
		`{"type":"item.completed","item":{"id":"i5","type":"reasoning","text":"Thinking"}}`,
		`{"type":"turn.completed","usage":{"input_tokens":1,"output_tokens":1}}`,
		`not json`,
	} {
		c.line([]byte(l), r, at.Add(time.Duration(i)*2*time.Second))
	}
	want := []string{
		`start i1 Bash {"command":"go test ./..."}`,
		`end i1 Bash {"command":"go test ./..."} ok 2.0s`,
		`end i2/0 Edit {"file_path":"a.go"}  `,
		`end i2/1 Edit {"file_path":"b.go"}  `,
		`end i3 mcp__linear__get_issue {"id":"A-1"} found `,
	}
	if strings.Join(r.log, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(r.log, "\n"), strings.Join(want, "\n"))
	}
	for in, out := range map[string]string{"ls -a": "ls -a", `bash -lc "a && b"`: "a && b", `/bin/sh -c 'a' && 'b'`: `'a' && 'b'`} {
		if got := plainCommand(in); got != out {
			t.Errorf("%q: %q, want %q", in, got, out)
		}
	}
}

func TestAStartCarriesShortArgumentsWithoutKeys(t *testing.T) {
	t.Parallel()
	key := "sk-ant-" + strings.Repeat("a", 40)
	raw, _ := json.Marshal(map[string]any{"file_path": "a.go", "content": strings.Repeat("x", 9000), "command": "echo " + key, "deep": map[string]string{"a": "b"}})
	got := string(shortArgs(raw))
	if len(got) > 800 || !strings.Contains(got, `"file_path":"a.go"`) || strings.Contains(got, key) || strings.Contains(got, "deep") {
		t.Fatal(got)
	}
	if shortArgs(json.RawMessage(`"text"`)) != nil || shortArgs(nil) != nil {
		t.Fatal("what is not an object has no short arguments")
	}
}

func TestTheReplayHasOnlyTheStartsThatStillRun(t *testing.T) {
	t.Parallel()
	ev := func(seq int64, kind, session, id string) store.Event {
		b, _ := json.Marshal(ToolEvent{ID: id, Name: "Bash"})
		return store.Event{Seq: seq, Kind: kind, Session: session, Data: b}
	}
	var got []int64
	for _, e := range openStarts([]store.Event{
		ev(1, KindSessionToolStart, "s-1", "a"), ev(2, KindSessionTool, "s-1", "a"),
		ev(3, KindSessionToolStart, "s-1", "stopped"), ev(4, KindSessionCache, "s-1", ""),
		ev(5, KindSessionToolStart, "s-1", "b"), ev(6, KindSessionToolStart, "s-2", "a"),
	}) {
		got = append(got, e.Seq)
	}
	if want := []int64{2, 4, 5, 6}; len(got) != 4 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] || got[3] != want[3] {
		t.Fatalf("kept %v, want %v", got, want)
	}
}

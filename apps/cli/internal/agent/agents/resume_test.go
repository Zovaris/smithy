package agents

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents/catalog"
	"github.com/Zovaris/smithy/apps/cli/internal/x/testkit"
)

func TestResumeArgsForEveryHarnessThatCan(t *testing.T) {
	t.Parallel()
	for _, a := range catalog.Known {
		if (len(a.Resume) > 0) != (a.SessionKey != "") {
			t.Errorf("%s: a harness that continues a session must also name it", a.Name)
		}
		if len(a.Resume) == 0 {
			continue
		}
		s, err := Build(a.Name, Options{Resume: "id-1", Effort: "low"}, "new message", nil, "", func(string) string { return "" })
		if err != nil {
			t.Fatal(err)
		}
		line := strings.Join(s.Argv, " ")
		if want := strings.ReplaceAll(strings.Join(a.Resume, " "), "{id}", "id-1"); !strings.Contains(line, want) {
			t.Errorf("%s: %q lacks %q", a.Name, line, want)
		}
		s, _ = Build(a.Name, Options{Effort: "low"}, "new message", nil, "", func(string) string { return "" })
		if slices.Contains(s.Argv, a.Resume[0]) {
			t.Errorf("%s continues a session nobody asked for: %v", a.Name, s.Argv)
		}
	}
	s, _ := Build("codex", Options{Resume: "id-1"}, "", []string{"--json"}, "", func(string) string { return "" })
	if n := len(s.Argv); !slices.Equal(s.Argv[n-3:], []string{"resume", "id-1", "-"}) {
		t.Errorf("codex takes the subcommand after its flags: %v", s.Argv)
	}
}

func TestResumeRefusesWhatIsNotAnID(t *testing.T) {
	for _, bad := range []string{"--yolo", "a b", "$(x)", ""} {
		if rc := AgentMain([]string{"--resume", bad, "p.md"}); rc != 2 {
			t.Errorf("--resume %q: exit %d", bad, rc)
		}
	}
}

func TestNoteSession(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		cli, log string
		rc       int
		id       string
		lost     bool
	}{
		"claude opened":     {"claude", `{"type":"system","subtype":"init","session_id":"c-1"}` + "\n" + `{"type":"result","session_id":"c-1"}`, 0, "c-1", false},
		"claude result":     {"claude", `{"session_id":"c-1","type":"result"}`, 0, "c-1", false},
		"claude has none":   {"claude", "No conversation found\n" + `{"type":"result","num_turns":0,"session_id":"c-1"}`, 1, "", true},
		"claude failed mid": {"claude", `{"type":"system","session_id":"c-1"}` + "\nboom", 1, "c-1", false},
		"codex":             {"codex", `{"type":"thread.started","thread_id":"t-1"}`, 0, "t-1", false},
		"opencode":          {"opencode", `{"type":"step_start","sessionID":"ses_1"}`, 0, "ses_1", false},
		"opencode has none": {"opencode", "Error: Session not found", 1, "", true},
		"no such harness":   {"pi", "hello", 1, "", false},
	} {
		log := filepath.Join(t.TempDir(), "a.log")
		if err := os.WriteFile(log, []byte(c.log), 0o600); err != nil {
			t.Fatal(err)
		}
		if lost := noteSession(c.cli, log, c.rc); lost != c.lost || ReadSession(log) != c.id {
			t.Errorf("%s: lost %v, id %q", name, lost, ReadSession(log))
		}
	}
}

func TestAnOpencodeSessionThatIsGoneIsNotContinued(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script")
	}
	dir := t.TempDir()
	ran := filepath.Join(dir, "ran")
	fake := "#!/bin/sh\nif [ \"$1\" = session ]; then [ \"$4\" = ses_known ]; exit; fi\ntouch '" + ran + "'\necho '{\"type\":\"step_start\",\"sessionID\":\"ses_known\"}'\n"
	if err := testkit.Exe(filepath.Join(dir, "opencode"), fake); err != nil {
		t.Fatal(err)
	}
	prompt := filepath.Join(dir, "p.md")
	if err := os.WriteFile(prompt, []byte("hi"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("AGENT_CLI", "opencode")
	t.Setenv("SMITHY_HOME", dir)
	t.Setenv("HOME", dir)
	log := filepath.Join(dir, "a.log")
	if rc := run(Options{Resume: "ses_gone", Cwd: dir, PromptFile: prompt, Log: log}); rc != ExitLost || isFile(ran) {
		t.Errorf("gone: exit %d, ran %v", rc, isFile(ran))
	}
	if rc := run(Options{Resume: "ses_known", Cwd: dir, PromptFile: prompt, Log: log}); rc != 0 || !isFile(ran) || ReadSession(log) != "ses_known" {
		t.Errorf("known: exit %d, ran %v", rc, isFile(ran))
	}
}

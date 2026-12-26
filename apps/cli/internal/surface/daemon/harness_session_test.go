package daemon

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
	"github.com/Zovaris/smithy/apps/cli/internal/x/testkit"
)

type costEmit struct {
	streamEmit
	cost []float64
}

func (c *costEmit) Usage(u usage.Usage) {
	if u.CostUSD != nil {
		c.cost = append(c.cost, *u.CostUSD)
	}
}

// fakeHarness stands in for `smithy agent` on claude: it notes each call's arguments and prompt,
// reports the total cost in $dir/cost and says the session is gone while $dir/gone exists.
func fakeHarness(t *testing.T) (dir string, runner func() *cliRunner, calls func() []string) {
	t.Helper()
	dir = t.TempDir()
	exe := filepath.Join(dir, "fake")
	script := `#!/bin/sh
d='` + dir + `'
r=new
while [ "$1" != --log ]; do [ "$1" = --resume ] && r=$2; shift; done
{ echo "== $r"; cat "$3"; echo; } >> "$d/calls"
if [ $r != new ] && [ -e "$d/gone" ]; then echo 'No conversation found' > "$2"; exit 76; fi
id=c-1; [ $r = new ] && [ -e "$d/gone" ] && id=c-2
if [ -e "$d/broken" ]; then echo '{"type":"system"}' > "$2"; exit 1; fi
echo $id > "$2.session"
printf '{"type":"system","subtype":"init","session_id":"%s"}\n{"type":"result","subtype":"success","result":"ok","session_id":"%s","total_cost_usd":%s,"usage":{"input_tokens":1,"output_tokens":1}}\n' $id $id "$(cat $d/cost)" > "$2"
`
	if err := testkit.Exe(exe, script); err != nil {
		t.Fatal(err)
	}
	setCost(t, dir, "0.05")
	runner = func() *cliRunner { return &cliRunner{exe: exe, agent: "claude", dir: dir, sdir: dir} }
	calls = func() []string {
		b, _ := os.ReadFile(filepath.Join(dir, "calls"))
		return strings.Split(string(b), "== ")[1:]
	}
	return dir, runner, calls
}

func setCost(t *testing.T, dir, c string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "cost"), []byte(c), 0o600); err != nil {
		t.Fatal(err)
	}
}

func runTurnOn(t *testing.T, r *cliRunner, msg string, h []Exchange, e Emit) {
	t.Helper()
	if got, err := r.Turn(context.Background(), msg, h, e); err != nil || got != "ok" {
		t.Fatalf("%s: %q, %v", msg, got, err)
	}
}

func TestTheNextMessageContinuesTheHarnessSession(t *testing.T) {
	t.Parallel()
	dir, runner, calls := fakeHarness(t)
	e := &costEmit{}
	runTurnOn(t, runner(), "one", nil, e)
	setCost(t, dir, "0.054")
	h := []Exchange{{"user", "one"}, {"agent", "ok"}}
	runTurnOn(t, runner(), "two", h, e) // a new runner, as after a daemon restart
	c := calls()
	if len(c) != 2 || !strings.HasPrefix(c[0], "new\n") || c[1] != "c-1\ntwo\n" {
		t.Fatalf("calls = %q", c)
	}
	if len(e.cost) != 2 || e.cost[0] != 0.05 || e.cost[1] < 0.0039 || e.cost[1] > 0.0041 {
		t.Errorf("each turn must cost its own part of the session's total: %v", e.cost)
	}
	h = append(h, Exchange{"user", "two"}, Exchange{"user", "three"}, Exchange{"agent", "ok"}, Exchange{"agent", "The pull request is ready."})
	runTurnOn(t, runner(), "four", h, e)
	got := calls()[2]
	for _, want := range []string{"c-1\n", "User: three", "Smithy, in your name: The pull request is ready.", "four"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q lacks %q", got, want)
		}
	}
	if strings.Contains(got, "two") {
		t.Errorf("said again: %q", got)
	}
}

func TestALostHarnessSessionLosesNoMessage(t *testing.T) {
	t.Parallel()
	dir, runner, calls := fakeHarness(t)
	e := &costEmit{}
	runTurnOn(t, runner(), "one", nil, e)
	if err := os.WriteFile(filepath.Join(dir, "gone"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	runTurnOn(t, runner(), "two", []Exchange{{"user", "one"}, {"agent", "ok"}}, e)
	c := calls()
	if len(c) != 3 || c[1] != "c-1\ntwo\n" || !strings.HasPrefix(c[2], "new\n") || !strings.Contains(c[2], "User: one") || !strings.Contains(c[2], "two") {
		t.Fatalf("calls = %q", c)
	}
	if s := strings.Join(e.texts, ""); strings.Contains(s, "No conversation") {
		t.Errorf("the harness's complaint reached the chat: %q", s)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "harness.json")); !strings.Contains(string(b), `"c-2"`) {
		t.Errorf("the new session is not kept: %s", b)
	}
}

func TestWhatStartsANewHarnessSession(t *testing.T) {
	t.Parallel()
	said := []Exchange{{"user", "one"}, {"agent", "ok"}}
	for name, c := range map[string]struct {
		change  func(*cliRunner)
		history []Exchange
	}{
		"another model":             {func(r *cliRunner) { r.model = "opus" }, said},
		"new standing instructions": {func(r *cliRunner) { r.instr = "be brief" }, said},
		"a compaction":              {func(*cliRunner) {}, []Exchange{{"summary", "they said one"}}},
		"a side question":           {func(r *cliRunner) { r.side = true }, said},
	} {
		_, runner, calls := fakeHarness(t)
		runTurnOn(t, runner(), "one", nil, &costEmit{})
		r := runner()
		c.change(r)
		runTurnOn(t, r, "two", c.history, &costEmit{})
		if got := calls(); len(got) != 2 || !strings.HasPrefix(got[1], "new\n") {
			t.Errorf("%s: calls = %q", name, got)
		}
	}
}

func TestAFailedTurnDoesNotFailTheNextOnes(t *testing.T) {
	t.Parallel()
	dir, runner, calls := fakeHarness(t)
	runTurnOn(t, runner(), "one", nil, &costEmit{})
	broken := filepath.Join(dir, "broken")
	if err := os.WriteFile(broken, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	h := []Exchange{{"user", "one"}, {"agent", "ok"}}
	if _, err := runner().Turn(context.Background(), "two", h, &costEmit{}); err == nil {
		t.Fatal("want an error")
	}
	if err := os.Remove(broken); err != nil {
		t.Fatal(err)
	}
	runTurnOn(t, runner(), "three", append(h, Exchange{"user", "two"}), &costEmit{})
	if c := calls(); len(c) != 3 || !strings.HasPrefix(c[2], "new\n") || !strings.Contains(c[2], "User: two") {
		t.Fatalf("calls = %q", c)
	}
}

func TestASessionWithNoNamedAgentContinuesToo(t *testing.T) {
	bin := t.TempDir()
	if err := testkit.Exe(filepath.Join(bin, "codex"), "#!/bin/sh\n"); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{"PATH": bin, "HOME": bin, "AGENT_CLI": "", "AGENT_CMD": "", "AGENT_PROTOCOL": ""} {
		t.Setenv(k, v)
	}
	r, err := DefaultRunner("", "", bin, bin)
	if err != nil {
		t.Fatal(err)
	}
	if c := r.(*cliRunner); c.agent != "codex" || !c.keepsSession() {
		t.Errorf("agent %q, continues %v", c.agent, c.keepsSession())
	}
	t.Setenv("AGENT_CMD", "my-agent")
	if r, _ = DefaultRunner("", "", bin, bin); r.(*cliRunner).agent != "" || r.(*cliRunner).keepsSession() {
		t.Error("a custom command has no name and no session smithy can continue")
	}
}

// The harness keeps its own conversation, so what it was told of the person is kept with it: said once,
// also after a restart of the daemon, and again to a conversation that starts over.
func TestAHarnessIsToldOfThePersonOnce(t *testing.T) {
	t.Parallel()
	dir, runner, calls := fakeHarness(t)
	turn := func(msg, note string, h []Exchange) string {
		t.Helper()
		r := runner()
		r.SetPerson(note, "")
		runTurnOn(t, r, msg, h, &costEmit{})
		c := calls()
		return c[len(c)-1]
	}
	h := []Exchange{{"user", "one"}, {"agent", "ok"}}
	if c := turn("one", "NOTE", nil); c != "new\nNOTE\n\none\n" {
		t.Fatalf("%q", c)
	}
	if c := turn("two", "NOTE", h); c != "c-1\ntwo\n" {
		t.Fatalf("told again: %q", c)
	}
	h = append(h, Exchange{"user", "two"}, Exchange{"agent", "ok"})
	if c := turn("three", "OTHER", h); c != "c-1\nOTHER\n\nthree\n" {
		t.Fatalf("a change: %q", c)
	}
	if err := os.WriteFile(filepath.Join(dir, "gone"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	h = append(h, Exchange{"user", "three"}, Exchange{"agent", "ok"})
	if c := turn("four", "OTHER", h); !strings.HasPrefix(c, "new\n") || strings.Count(c, "OTHER") != 1 {
		t.Fatalf("a conversation that starts over: %q", c)
	}
}

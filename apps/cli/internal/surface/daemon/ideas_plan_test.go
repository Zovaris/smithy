package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
	"github.com/Zovaris/smithy/apps/cli/internal/work/board"
	"github.com/Zovaris/smithy/apps/cli/internal/work/cards"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
)

// ideaServer is a daemon whose planner gives r, with a chat over it.
func ideaServer(t *testing.T, r PlanReply) (*Server, *chat) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "s.db")
	newTest(t, path)
	sv := reopen(t, path)
	sv.Plan = planner(r)
	return sv, newChat(t, sv)
}

// What stops the build is said once, in the message that lists the issues.
func TestApproveSaysWhatIsMissing(t *testing.T) {
	on := map[string]string{"linear.team": "TK", "auto.enabled": "true", "auto.sources": "linear", "auto.statuses": "Approved"}
	for _, c := range []struct {
		name string
		set  map[string]string
		want string
	}{
		{"nothing", nil, ""},
		{"auto off", map[string]string{"auto.enabled": "false"}, "Auto mode is off: smithy auto on"},
		{"paused", map[string]string{"auto.paused": "true"}, "Auto mode is paused: smithy config set auto.paused false"},
		{"another source", map[string]string{"auto.sources": "github"}, "Auto mode does not read linear: smithy config set auto.sources github,linear"},
		{"one cycle", map[string]string{"linear.cycle": "current"}, "Auto mode reads only the issues linear.cycle names: add these to it"},
	} {
		t.Run(c.name, func(t *testing.T) {
			set := map[string]string{}
			for _, m := range []map[string]string{on, c.set} {
				for k, v := range m {
					set[k] = v
				}
			}
			f := withLinear(t, set)
			f.States = append(f.States, "Approved/unstarted")
			_, ch := ideaServer(t, plans("a"))
			ch.say("1", "", "#smithy x")
			ch.see("t1", "Build this?")
			ch.say("2", "t1", "Approve!")
			got := ch.see("t1", "1 issue created").n.Text
			if want := strings.TrimSuffix("TK-1 · a · https://linear.app/acme/issue/TK-1\n"+c.want, "\n"); got != want {
				t.Fatalf("told %q, want %q", got, want)
			}
			if is := f.Issues(); len(is) != 1 || is[0].State != "Approved" || len(is[0].Labels) != 0 {
				t.Fatalf("issues %+v", is)
			}
		})
	}
}

func TestApproveWithoutAStatusUsesTheLabel(t *testing.T) {
	f := withLinear(t, map[string]string{"linear.team": "TK", "auto.enabled": "true", "auto.sources": "linear", "auto.label": "go"})
	sv, _ := ideaServer(t, plans("a", "b"))
	it := takeIdea(t, sv, connect.Request{Text: "x", By: "discord:5"})
	if _, err := sv.Answer(it.planID(), planApprove, "me"); err != nil {
		t.Fatal(err)
	}
	if it = rest(t, sv); it.State != ideaDone || it.Next != "" {
		t.Fatalf("%+v", it)
	}
	if is := f.Issues(); len(is) != 2 || is[0].State != "Todo" || !slices.Equal(is[1].Labels, []string{"go"}) {
		t.Fatalf("issues %+v", is)
	}
}

func TestApproveOnTheBoardKeepsTheOrder(t *testing.T) {
	r := plans("a", "b")
	r.Tasks[1].After = []int{1}
	sv, _ := ideaServer(t, r)
	it := takeIdea(t, sv, connect.Request{Text: "x", By: "a:1"})
	if _, err := sv.Answer(it.planID(), planApprove, "me"); err != nil {
		t.Fatal(err)
	}
	rest(t, sv)
	ts, _ := board.New(sv.st).List("")
	if len(ts) != 2 || !slices.Equal(ts[0].Labels, []string{"auto"}) || !slices.Equal(ts[1].BlockedBy, []int64{ts[0].ID}) {
		t.Fatalf("tasks %+v", ts)
	}
	st, err := auto.Load()
	if i := st.Ideas[it.ID]; err != nil || i == nil || !i.Ready || len(i.PRs) != 1 || i.Issues[0].PR != 0 || i.Issues[1].After[0].Key != strconv.FormatInt(ts[0].ID, 10) {
		t.Fatalf("smithy auto knows %+v %v", i, err)
	}
}

// Each change gives a new plan under a new id; the answers to the old one count no more, a change that
// fails leaves the plan, and at the limit only the three answers are left.
func TestAPlanIsChangedUpToTheLimit(t *testing.T) {
	withLinear(t, nil)
	var asked []PlanAsk
	fail := false
	sv, c := ideaServer(t, PlanReply{})
	sv.Plan = func(_ context.Context, _ string, q PlanAsk) (PlanReply, error) {
		asked = append(asked, q)
		if fail {
			return PlanReply{}, errors.New("no plan came")
		}
		return plans("v" + strconv.Itoa(len(asked))), nil
	}
	c.say("1", "", "#smithy x")
	first := c.see("t1", "1. v1")
	old := sv.Pending()[0].ID
	if !strings.HasSuffix(first.n.Text, "Build this? Reply to ask or to change it.") || len(first.btns) != 3 || first.n.File == nil || !strings.Contains(first.n.File.Text, "do v1") {
		t.Fatalf("plan %+v", first)
	}
	c.say("2", "t1", "use 123456789:"+strings.Repeat("A", 35))
	c.see("t1", "That message was not taken: it looks like it carries a secret")
	c.say("3", "t1", "no login please")
	c.see("t1", "1. v2")
	if q := asked[1]; q.Change != "no login please" || !strings.Contains(q.Plan, "do v1") || q.Idea != "x" {
		t.Fatalf("the planner got %+v", q)
	}
	fail = true
	c.say("4", "t1", "another way")
	c.see("t1", "The plan was not changed: no plan came")
	eventually(t, "the same plan again", func() bool { return len(sv.Pending()) == 1 && strings.Contains(sv.Pending()[0].Question, "v2") })
	fail = false
	for i := 3; i <= MaxChanges+1; i++ { // the one that failed did not count
		rest(t, sv)
		c.say(strconv.Itoa(10+i), "t1", "and again")
		c.see("t1", "1. v"+strconv.Itoa(i+1))
	}
	rest(t, sv)
	last := c.see("t1", "This plan was changed 5 times, which is the limit.\n\nBuild this?")
	if strings.Contains(last.n.Text, "Reply to ask") || sv.Pending()[0].Other {
		t.Fatalf("at the limit %+v", last.n)
	}
	n := len(asked)
	heard := answering(sv, "It is Go.")
	c.say("30", "t1", "once more")
	c.see("t1", "It is Go.")
	if got := heard(); len(got) != 1 || !strings.Contains(got[0], "can be changed no more") {
		t.Fatalf("the session heard %q", got)
	}
	if _, err := sv.Answer(sv.Pending()[0].ID, "once more", "me"); err == nil {
		t.Fatal("a sixth change was taken")
	}
	if o, err := sv.Answer(old, planApprove, "me"); err != nil || o.Won {
		t.Fatalf("the first plan was answered twice: %+v %v", o, err)
	}
	if err := sv.RouteIntake(nil)(Decision{ID: old}, Outcome{Answer: planApprove}); err != nil {
		t.Fatal(err)
	}
	if it := rest(t, sv); it.State != ideaPlanned || len(asked) != n {
		t.Fatalf("an old answer counted: %+v", it)
	}
	c.press(last, planCancel, "5")
	if it := rest(t, sv); it.State != ideaDropped {
		t.Fatalf("after cancel %+v", it)
	}
	if ts, _ := board.New(sv.st).List(""); len(ts) != 0 {
		t.Fatalf("tasks %+v", ts)
	}
}

func TestThePlanIDCoversAllOfThePlan(t *testing.T) {
	base := func() idea {
		return idea{ID: "idea-0", Rev: 1, Team: "TK", Stack: "Go", Tasks: []ideaTask{{PlanTask: PlanTask{Title: "a", Body: "spec", PR: 1}}}}
	}
	was := base()
	for name, f := range map[string]func(*idea){
		"team": func(i *idea) { i.Team = "OPS" }, "stack": func(i *idea) { i.Stack = "Bun" }, "spec": func(i *idea) { i.Tasks[0].Body = "spec!" },
		"pull request": func(i *idea) { i.Tasks[0].PR = 2 }, "round": func(i *idea) { i.Rev = 2 }, "decision": func(i *idea) { i.Decisions = []string{"d"} },
	} {
		if it := base(); it.planID() != was.planID() {
			t.Fatal("not stable")
		} else if f(&it); it.planID() == was.planID() {
			t.Errorf("a plan with another %s has the same id", name)
		}
	}
}

func TestStopAfterAFailureBuildsNothing(t *testing.T) {
	f := withLinear(t, map[string]string{"linear.team": "TK", "auto.enabled": "true", "auto.sources": "linear", "auto.statuses": "Approved"})
	f.States = append(f.States, "Approved/unstarted")
	f.Fault = func(n int) string {
		if n > 1 {
			return "error"
		}
		return ""
	}
	sv, c := ideaServer(t, plans("a", "b"))
	c.say("1", "", "#smithy x")
	c.press(c.see("t1", "Build this?"), planApprove, "5")
	p := c.see("t1", "Not created:")
	st, _ := auto.Load()
	if len(st.Ideas) != 1 {
		t.Fatalf("ideas %+v", st.Ideas)
	}
	for _, i := range st.Ideas {
		if i.Ready {
			t.Fatal("half an idea may start")
		}
	}
	c.press(p, stopHere, "5")
	c.see("t1", "Stopped. These were created and will not be built:\nTK-1 · a")
	if st, _ := auto.Load(); len(st.Ideas) != 0 || len(st.Seen["linear"]) == 0 {
		t.Fatalf("after stop %+v", st)
	}
	if it := rest(t, sv); it.State != ideaDropped {
		t.Fatalf("%+v", it)
	}
}

// What stops a build is told in the idea's thread, with the reason and what to do.
func TestTheThreadHearsWhatStopsABuild(t *testing.T) {
	f := withLinear(t, map[string]string{"linear.team": "TK", "auto.enabled": "true", "auto.sources": "linear", "auto.statuses": "Approved"})
	f.States = append(f.States, "Approved/unstarted")
	sv, c := ideaServer(t, plans("a", "b"))
	t.Setenv("WARDEN_HOME", t.TempDir())
	c.say("1", "", "#smithy x")
	c.press(c.see("t1", "Build this?"), planApprove, "5")
	c.see("t1", "2 issues created")
	st, _ := auto.Load()
	var key string
	for _, i := range st.Ideas {
		key = i.Issues[0].Key
	}
	b, _ := os.ReadFile(auto.StateFile())
	var raw map[string]any
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatal(err)
	}
	raw["launched"] = map[string]any{"2026-01-01": []auto.Launch{{Source: "linear", Key: key, ID: "TK-1", Batch: "auto-1", Item: "01"}}}
	b, _ = json.Marshal(raw)
	if err := os.WriteFile(auto.StateFile(), b, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := cards.Set("auto-1", "01", []string{"state=blocked", "note=the worker may not run bun"}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	ev := func(kind, detail, pr string) {
		sv.Ingest(events.Event{T: now, Kind: kind, Batch: "auto-1", Item: "01", Detail: detail, PR: pr}, "tail:events")
	}
	ev("stage", "blocked", "")
	p := c.see("t1", "the worker may not run bun. The rest of that pull request waits for it.\nWrite here to sort it out with me. When it is fixed, press Try again.")
	if p.n.Title != "TK-1 is blocked" || len(p.btns) != 2 {
		t.Fatalf("told %+v", p)
	}
	ev("retry_stronger", "", "")
	c.see("t1", "TK-1 is tried once more with a stronger model.")
	if now, _ := c.room.last("200/t1", "may not run bun"); !strings.Contains(now.upd, "Answered: started again with a stronger model") {
		t.Fatalf("the buttons stayed: %+v", now)
	}
	ev("outcome", "closed", "https://github.com/o/r/pull/1")
	c.see("t1", "The pull request of TK-1 was closed without merging.")
	n := len(sv.Pending())
	ev("stage", "ready", "https://github.com/o/r/pull/1")
	if len(sv.Pending()) != n {
		t.Fatalf("asked to merge what smithy merges: %+v", sv.Pending())
	}
}

package daemon

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
)

const shownPR = "https://github.com/acme/shop/pull/9"

// builtAndShown is an idea whose one pull request is open and was shown, with a gh that says so.
func builtAndShown(t *testing.T, mode string) (*Server, *chat, *[]PlanAsk, *PlanReply) {
	t.Helper()
	f := withLinear(t, map[string]string{"linear.team": "TK", "auto.enabled": "true", "auto.sources": "linear", "auto.statuses": "Approved", "auto.merge": mode})
	f.States = append(f.States, "Approved/unstarted")
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte("#!/bin/sh\necho '{\"state\":\"OPEN\",\"headRefName\":\"feat/tk-1\",\"headRefOid\":\"aaa\"}'\n"), 0o755); err != nil { //nolint:gosec // a command must be executable
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	reply := plans("a")
	sv, ch := ideaServer(t, reply)
	var asked []PlanAsk
	sv.Plan = func(_ context.Context, _ string, q PlanAsk) (PlanReply, error) {
		asked = append(asked, q)
		return reply, nil
	}
	ch.say("1", "", "#smithy a shop")
	ch.see("t1", "Build this?")
	ch.say("2", "t1", "Approve")
	ch.see("t1", "1 issue created")
	st, err := auto.Load()
	if err != nil || len(st.Ideas) != 1 {
		t.Fatalf("%+v %v", st, err)
	}
	for id := range st.Ideas {
		st.Shows = map[string]*auto.Show{shownPR: {Idea: id, PR: shownPR, Title: "a", Head: "aaa", Done: true, Text: "It opens on a phone.", At: time.Now()}}
		b, err := json.Marshal(st)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(auto.StateFile(), b, 0o600); err != nil {
			t.Fatal(err)
		}
		sv.Ingest(events.Event{Kind: "idea_show", ID: id, PR: shownPR, Detail: "aaa", T: time.Now()}, "tail:events")
	}
	return sv, ch, &asked, &reply
}

func TestAPersonMergesWhatTheySaw(t *testing.T) {
	_, ch, _, _ := builtAndShown(t, "manual")
	m := ch.see("t1", "It opens on a phone.")
	if m.n.Title != "Ready: a" || !strings.HasSuffix(m.n.Text, "Merge it? Reply to change it.") || len(m.btns) != 1 {
		t.Fatalf("%+v %+v", m.n, m.btns)
	}
	ch.say("3", "t1", "merge")
	ch.see("t1", "Merging it as soon as its checks pass.")
	if sh := auto.Shown(shownPR); !sh.Ship {
		t.Fatalf("%+v", sh)
	}
}

// A question gets an answer and leaves the button; a change is planned as the next idea of the thread,
// on the same pull request.
func TestAReplyToWhatWasShown(t *testing.T) {
	for _, mode := range []string{"manual", auto.MergeMain} {
		t.Run(mode, func(t *testing.T) {
			sv, ch, asked, reply := builtAndShown(t, mode)
			ch.see("t1", "It opens on a phone.")
			*reply = PlanReply{Answer: "Yes, on a tablet too."}
			ch.say("3", "t1", "does it work on a tablet?")
			ch.see("t1", "Yes, on a tablet too.")
			*reply = plans("Bigger buttons")
			ch.say("4", "t1", "make the buttons bigger")
			if mode == "manual" {
				ch.see("t1", "Plan: make the buttons bigger")
				ch.say("5", "t1", "Approve")
			} else {
				ch.see("t1", "On it:")
			}
			eventually(t, "the change", func() bool { st, _ := auto.Load(); return len(st.Ideas) == 2 })
			it := rest(t, sv)
			if it.Text != "make the buttons bigger" || it.Onto != shownPR || it.OntoBranch != "feat/tk-1" {
				t.Fatalf("%+v", it)
			}
			st, _ := auto.Load()
			if x := st.Ideas[it.ID]; !x.Ready || len(x.PRs) != 1 || x.PRs[0].Update != shownPR || x.PRs[0].From != "feat/tk-1" || x.Issues[0].PR != 0 || !strings.HasPrefix(x.PRs[0].Branch, auto.IdeaBranch) {
				t.Fatalf("%+v", x)
			}
			if q := (*asked)[len(*asked)-1]; !q.Built || q.Branch != "feat/tk-1" || q.Change != "make the buttons bigger" || !strings.Contains(PlanPrompt(q, "n"), "plan only that") {
				t.Fatalf("%+v", q)
			}
			// The thread now belongs to the change.
			*reply = PlanReply{Answer: "Soon."}
			sv.mu.Lock()
			open := 0
			for id, d := range sv.decisions {
				if _, _, ok := shipOf(id); ok && d.Outcome == nil {
					open++
				}
			}
			sv.mu.Unlock()
			if open != 0 {
				t.Fatal("the old Merge button still works")
			}
		})
	}
}

// Where smithy merges by itself a change that adds a package still waits for a yes.
func TestAChangeWithAPackageWaitsForAYes(t *testing.T) {
	_, ch, _, reply := builtAndShown(t, auto.MergeMain)
	if m := ch.see("t1", "It opens on a phone."); !strings.Contains(m.n.Text, "I merge it when its checks pass.") || len(m.btns) != 0 {
		t.Fatalf("%+v", m)
	}
	*reply = plans("Charts")
	reply.Packages = []string{"d3"}
	ch.say("3", "t1", "add a chart")
	if m := ch.see("t1", "Adds packages: d3"); len(m.btns) != 3 {
		t.Fatalf("%+v", m)
	}
}

func TestShipIDsNameOnePullRequestAtOneCommit(t *testing.T) {
	t.Parallel()
	id := shipID(connect.IdeaPrefix+"0123456789abcdef", shownPR, "aaa")
	if pr, head, ok := shipOf(id); !ok || pr != shownPR || head != "aaa" || ideaOf(id) != connect.IdeaPrefix+"0123456789abcdef" {
		t.Fatalf("%q %q %v", pr, head, ok)
	}
	for _, x := range []string{"intake:idea-1/plan-1-aa", "intake:idea-1/blocked-a/b/c/d/", "merge:x/ship-a/b", "intake:idea-1/ship-a"} {
		if _, _, ok := shipOf(x); ok {
			t.Errorf("%q", x)
		}
	}
}

// Where smithy merges by itself there is no button, but a person's word counts the same.
func TestWritingMergeMergesInAutoMode(t *testing.T) {
	for _, said := range []string{"merge", "Mergéalo."} {
		_, ch, asked, _ := builtAndShown(t, auto.MergeMain)
		ch.see("t1", "It opens on a phone.")
		n := len(*asked)
		ch.say("3", "t1", said)
		ch.see("t1", "Merging it as soon as its checks pass.")
		if sh := auto.Shown(shownPR); !sh.Ship || len(*asked) != n {
			t.Fatalf("%q: %+v, planner asked %d times", said, sh, len(*asked)-n)
		}
	}
}

// A yes in any words is the planner's to read: it merges where smithy merges by itself, and asks for
// the plain word where a person decides.
func TestAYesInOwnWords(t *testing.T) {
	for mode, says := range map[string]string{auto.MergeMain: "Merging it as soon as its checks pass.", "manual": `write only "merge"`} {
		_, ch, _, reply := builtAndShown(t, mode)
		ch.see("t1", "It opens on a phone.")
		*reply = PlanReply{Merge: true}
		ch.say("3", "t1", "Hazlo tú")
		ch.see("t1", says)
		if sh := auto.Shown(shownPR); sh.Ship != (mode == auto.MergeMain) {
			t.Fatalf("%s: %+v", mode, sh)
		}
	}
}

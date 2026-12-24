package daemon

import (
	"slices"
	"time"
)

import "testing"

func TestAChatSessionTellsHowItIs(t *testing.T) {
	withLinear(t, nil)
	sv, c := talkServer(t)
	answering(sv, "ok")
	c.say("1", "", "hola")
	c.see("t1", "ok")
	sid := sv.Sessions()[0].ID
	eventually(t, "the turn's end", func() bool { return sv.Sessions()[0].Status == StatusDone })
	c.notes()
	at := func(used int64) {
		_, _ = sv.Append(KindSessionContext, sid, ContextReport{Used: used, Window: 100})
		_, _ = sv.Append(KindSessionStatus, sid, map[string]string{"status": StatusDone})
	}
	for _, n := range []int64{10, 52, 60, 85, 20, 55, 90} {
		at(n)
	}
	_, _ = sv.Append(KindSessionMessage, sid, map[string]string{"role": "agent", "text": "all at once"})
	_, _ = sv.Append(KindSessionStatus, sid, map[string]string{"status": StatusDone})
	_, _ = sv.Append(KindSessionCompaction, sid, compactionRecord{State: "running"})
	_, _ = sv.Append(KindSessionCompaction, sid, compactionRecord{State: "done", Summary: "s"})
	for range 2 {
		_, _ = sv.Append(KindSessionLimits, sid, PlanLimits{FiveHour: &PlanWindow{Utilization: 1, ResetsAt: 1796670000, Status: "rejected"}})
	}
	_, _ = sv.Append(KindSessionNotice, sid, map[string]string{"text": "claude usage limit → using codex (role main)", "fallback": "true"})
	_, _ = sv.Append(KindSessionStatus, sid, map[string]string{"status": StatusFailed, "detail": "no network"})
	c.notes()
	var got []string
	for _, p := range c.room.posts {
		got = append(got, p.n.Text)
	}
	want := []string{"ok", "Context at 52%.", "Context at 85%.", "all at once", "Compacted: earlier messages are now a summary.",
		"Usage limit reached until " + time.Unix(1796670000, 0).Format("Mon 15:04 MST") + ". Write again after that to go on.",
		"claude usage limit → using codex (role main)", "That failed: no network\nWrite again to go on."}
	if !slices.Equal(got, want) {
		t.Fatalf("told\n%q\nwant\n%q", got, want)
	}
}

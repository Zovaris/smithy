package daemon

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

// watched makes lookPull answer what the result points at.
func watched(t *testing.T) (*pullNow, *error) {
	t.Helper()
	is, fail, old := &pullNow{State: "OPEN", Head: aHead, Checks: "pending"}, new(error), lookPull
	lookPull = func(string) (pullNow, error) { return *is, *fail }
	t.Cleanup(func() { lookPull = old })
	return is, fail
}

func (c *chat) idle(id string) {
	c.Helper()
	eventually(c.T, "the turn ends", func() bool { s, _ := c.sv.session(id); return s.Status == StatusDone })
	c.notes()
}

// A bot comes back to its conversation at the time it set, once, and says something only when there is something.
func TestABotComesBackToItsConversation(t *testing.T) {
	sv, c := talkServer(t)
	got := answering(sv, "I will look at it later.")
	c.say("1", "", "is the deploy fine?")
	c.see("t1", "I will look")
	id := c.session("t1")
	key := sv.BusKey(id)
	said, err := sv.Wake(t.Context(), key, api.WakeReq{Action: "set", Note: "See whether the deploy went well", Minutes: 30})
	if err != nil || !strings.Contains(said, "end your turn") {
		t.Fatalf("%q %v", said, err)
	}
	c.idle(id)
	sv.WakeDue(time.Now().Add(29 * time.Minute))
	if n := len(got()); n != 1 {
		t.Fatalf("came back early: %d messages", n)
	}
	answering(sv, "")
	sv.WakeDue(time.Now().Add(31 * time.Minute))
	eventually(t, "it comes back", func() bool { return len(got()) == 2 })
	if l := got()[1]; !strings.Contains(l, "See whether the deploy went well") || !strings.Contains(l, nothingToSay) {
		t.Fatalf("%q", l)
	}
	c.idle(id)
	if s, _ := sv.session(id); len(s.Wakes) != 0 {
		t.Fatalf("still set: %+v", s.Wakes)
	}
	sv.WakeDue(time.Now().Add(time.Hour))
	if n := len(got()); n != 2 {
		t.Fatalf("came back twice: %d", n)
	}
}

func TestComingBackToNothingPostsNothing(t *testing.T) {
	sv, c := talkServer(t)
	answering(sv, "All is well.\n"+nothingToSay)
	c.say("1", "", "hello")
	c.see("t1", "All is well.") // a person asked: it is posted whatever it ends with
	id := c.session("t1")
	if _, err := sv.Wake(t.Context(), sv.BusKey(id), api.WakeReq{Action: "set", Note: "look", Minutes: 15}); err != nil {
		t.Fatal(err)
	}
	c.idle(id)
	n := len(c.room.posts)
	sv.WakeDue(time.Now().Add(time.Hour))
	eventually(t, "it comes back", func() bool { s, _ := sv.session(id); return len(s.Wakes) == 0 })
	c.idle(id)
	if len(c.room.posts) != n {
		t.Fatalf("posted %+v", c.room.posts[n:])
	}
}

// A pull request it watches brings it back when something happens there, and not before.
func TestAPullRequestBringsTheBotBack(t *testing.T) {
	sv, c := talkServer(t)
	is, fail := watched(t)
	got := answering(sv, "It is open.")
	c.say("1", "", "open a pull request")
	c.see("t1", "It is open.")
	id := c.session("t1")
	if _, err := sv.Wake(t.Context(), sv.BusKey(id), api.WakeReq{Action: "set", Note: "Merge it", PR: aPull}); err != nil {
		t.Fatal(err)
	}
	c.idle(id)
	now := time.Now()
	step := func() { now = now.Add(prLook); sv.WakeDue(now) }
	step()
	is.Head = strings.Repeat("a", 40) // a push, its checks still run
	step()
	*fail = errors.New("no network")
	step()
	*fail = nil
	if len(got()) != 1 {
		t.Fatalf("came back for nothing: %q", got())
	}
	is.Checks, is.Comments = "green", 2
	sv.WakeDue(now.Add(time.Minute)) // looked at a moment ago
	if len(got()) != 1 {
		t.Fatal("GitHub was asked again too soon")
	}
	step()
	eventually(t, "it comes back", func() bool { return len(got()) == 2 })
	if l := got()[1]; !strings.Contains(l, "Merge it") || !strings.Contains(l, "its checks passed, 2 new comments.") {
		t.Fatalf("%q", l)
	}
	c.idle(id)
	is.State = "MERGED"
	if said, err := sv.Wake(t.Context(), sv.BusKey(id), api.WakeReq{Action: "set", Note: "x", PR: aPull}); err != nil || !strings.Contains(said, "merged already") {
		t.Fatalf("%q %v", said, err)
	}
}

func TestPullNews(t *testing.T) {
	was := pullNow{State: "OPEN", Head: "a", Checks: "green", Comments: 1}
	for want, is := range map[string]pullNow{
		"":                              was,
		"it was merged":                 {State: "MERGED", Head: "b", Checks: "red"},
		"it was closed without merging": {State: "CLOSED"},
		"its checks failed":             {State: "OPEN", Head: "a", Checks: "red", Comments: 1},
		"its checks passed":             {State: "OPEN", Head: "b", Checks: "green", Comments: 1},
		"it has conflicts now, a new review, a new comment": {State: "OPEN", Head: "a", Checks: "green", Conflict: true, Comments: 2, Reviews: 1},
	} {
		if got := strings.Join(pullNews(was, is), ", "); got != want {
			t.Errorf("%+v: %q, want %q", is, got, want)
		}
	}
}

// It cannot go on by itself without end, and what it set survives a restart until somebody drops it.
func TestComingBackHasLimits(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	path := filepath.Join(t.TempDir(), "s.db")
	sv, _ := newTest(t, path)
	got := answering(sv, "ok")
	s, err := sv.newSessionIn(seat{bot: "smithy", channel: webChannel}, "", "claude", "", "", t.TempDir(), "hi", "me", "You are a bot.")
	if err != nil {
		t.Fatal(err)
	}
	key := sv.BusKey(s.ID)
	set := func(q api.WakeReq) error {
		q.Action = "set"
		if q.Note == "" {
			q.Note = "look"
		}
		_, err := sv.Wake(t.Context(), key, q)
		return err
	}
	for name, q := range map[string]api.WakeReq{
		"too soon":     {Minutes: 5},
		"no time":      {},
		"too late":     {At: time.Now().AddDate(1, 0, 0).Format(time.RFC3339)},
		"two times":    {Minutes: 20, At: time.Now().Add(time.Hour).Format(time.RFC3339)},
		"not a time":   {At: "tomorrow"},
		"not a pull":   {PR: "https://example.com/x"},
		"in the past":  {At: time.Now().Add(-time.Hour).Format(time.RFC3339)},
		"another verb": {Minutes: 20, Note: " "},
	} {
		if err := set(q); err == nil {
			t.Errorf("%s: set", name)
		}
	}
	for range maxWakes {
		if err := set(api.WakeReq{At: time.Now().Add(time.Hour).Format(time.RFC3339)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := set(api.WakeReq{Minutes: 60}); !errors.Is(err, errBusy) {
		t.Fatalf("a sixth one: %v", err)
	}
	if ws := func() []api.Wake { x, _ := reopen(t, path).session(s.ID); return x.Wakes }(); len(ws) != maxWakes {
		t.Fatalf("after a restart: %+v", ws)
	}
	now, _ := sv.session(s.ID)
	if said, err := sv.Wake(t.Context(), key, api.WakeReq{Action: "cancel", ID: now.Wakes[0].ID}); err != nil || said != "Cancelled." {
		t.Fatalf("%q %v", said, err)
	}
	if n, err := sv.CancelWake(s.ID, ""); err != nil || n != maxWakes-1 {
		t.Fatalf("%d %v", n, err)
	}
	if said, _ := sv.Wake(t.Context(), key, api.WakeReq{Action: "list"}); said != "Nothing is set." {
		t.Fatal(said)
	}
	idle := func() { eventually(t, "idle", func() bool { x, _ := sv.session(s.ID); return x.Status == StatusDone }) }
	at := time.Now()
	for i := range maxWakeRow {
		idle()
		if err := set(api.WakeReq{Minutes: 15}); err != nil {
			t.Fatalf("%d: %v", i, err)
		}
		n := len(got())
		at = at.Add(time.Hour)
		sv.WakeDue(at)
		eventually(t, "it comes back", func() bool { return len(got()) > n })
	}
	idle()
	if err := set(api.WakeReq{Minutes: 15}); !errors.Is(err, errBusy) || !strings.Contains(err.Error(), "nobody has written") {
		t.Fatalf("without end: %v", err)
	}
	if err := sv.SendSession(s.ID, "go on", "me"); err != nil {
		t.Fatal(err)
	}
	idle()
	if err := set(api.WakeReq{Minutes: 15}); err != nil {
		t.Fatalf("after a person wrote: %v", err)
	}
	if _, err := sv.SetSessionArchived(s.ID, true); err != nil {
		t.Fatal(err)
	}
	if x, _ := sv.session(s.ID); len(x.Wakes) != 0 {
		t.Fatal("an archived conversation is still come back to")
	}
}

func TestOnlyAConversationWithAPersonIsComeBackTo(t *testing.T) {
	sv, _ := routineServer(t)
	answering(sv, "ok")
	for name, in := range map[string]seat{"a routine": {bot: "smithy", channel: webChannel, routine: "digest"}} {
		s, err := sv.newSessionIn(in, "", "claude", "", "", t.TempDir(), "hi", "routine:digest", "You are a bot.")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := sv.Wake(t.Context(), sv.BusKey(s.ID), api.WakeReq{Action: "set", Note: "x", Minutes: 20}); !errors.Is(err, errBusDenied) {
			t.Errorf("%s: %v", name, err)
		}
	}
	plain, err := sv.newSession("", "claude", "", "", t.TempDir(), "hi", "me", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sv.Wake(t.Context(), sv.BusKey(plain.ID), api.WakeReq{Action: "set", Note: "x", Minutes: 20}); !errors.Is(err, errBusDenied) {
		t.Errorf("a coding session: %v", err)
	}
}

// One that is cancelled while GitHub is asked is not come back for.
func TestACancelledWakeIsNotComeBackFor(t *testing.T) {
	is, _ := watched(t)
	sv, c := talkServer(t)
	got := answering(sv, "I will look at it later.")
	c.say("1", "", "tell me when it is merged")
	c.see("t1", "I will look")
	id := c.session("t1")
	if _, err := sv.Wake(t.Context(), sv.BusKey(id), api.WakeReq{Action: "set", Note: "Say it is merged", PR: "https://github.com/acme/app/pull/7"}); err != nil {
		t.Fatal(err)
	}
	c.idle(id)
	is.State = "MERGED"
	look := lookPull
	lookPull = func(pr string) (pullNow, error) {
		if _, err := sv.CancelWake(id, ""); err != nil {
			t.Error(err)
		}
		return look(pr)
	}
	sv.WakeDue(time.Now().Add(time.Hour))
	if s, _ := sv.session(id); s.Status != StatusDone || len(got()) != 1 {
		t.Fatalf("came back after it was cancelled: %s, %d messages", s.Status, len(got()))
	}
}

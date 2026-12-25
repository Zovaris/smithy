package daemon

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx"
	"github.com/Zovaris/smithy/apps/cli/internal/vcs/gitx"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// This file is how a bot comes back to a conversation by itself: at a time, or when something happens in a
// pull request. It goes on with the same conversation, so it knows what it was about.

// KindSessionWakes records when a session comes back by itself ({wakes, row}), all of it each time.
const KindSessionWakes = "session_wakes"

// wakeBy is who writes the message that wakes a session.
const wakeBy = "wake"

const (
	minWake    = 15 * time.Minute
	maxWake    = 60 * 24 * time.Hour
	prWake     = 3 * 24 * time.Hour // how long a pull request is watched when no time is given
	prLook     = 5 * time.Minute
	maxWakes   = 5 // waiting at once in one conversation
	maxWakeRow = 6 // in a row with nobody writing in between
)

type wakesEvent struct {
	Wakes []api.Wake `json:"wakes"`
	Row   int        `json:"row,omitempty"` // how many times it came back since a person wrote
}

func (sv *Server) setWakesLocked(l *live, ws []api.Wake, row int) error {
	if ws == nil {
		ws = []api.Wake{}
	}
	if _, err := sv.appendLocked(KindSessionWakes, l.s.ID, wakesEvent{ws, row}); err != nil {
		return err
	}
	l.s.Wakes, l.woke = ws, row
	return nil
}

func applyWakes(l *live, data []byte) {
	var e wakesEvent
	if json.Unmarshal(data, &e) == nil {
		l.s.Wakes, l.woke = e.Wakes, e.Row
	}
}

// byPerson reports whether a message's author is a person, not smithy or another session.
func byPerson(by string) bool {
	return by != goalBy && by != wakeBy && !strings.HasPrefix(by, "session:") && !strings.HasPrefix(by, "routine:")
}

// pullNow is how a pull request stands, as far as it is worth coming back for.
type pullNow struct {
	State    string `json:"state"` // OPEN, MERGED or CLOSED
	Head     string `json:"head"`
	Checks   string `json:"checks"` // as gitx.CI.State
	Conflict bool   `json:"conflict,omitempty"`
	Comments int    `json:"comments,omitempty"`
	Reviews  int    `json:"reviews,omitempty"`
	Unseen   string `json:"unseen,omitempty"` // what the GitHub token could not read of the checks
}

// lookPull reads a pull request on GitHub, replaced in tests.
var lookPull = func(pr string) (pullNow, error) {
	var v struct {
		State     string            `json:"state"`
		Head      string            `json:"headRefOid"`
		Mergeable string            `json:"mergeable"`
		Rollup    []gitx.Rollup     `json:"statusCheckRollup"`
		Comments  []json.RawMessage `json:"comments"`
		Reviews   []json.RawMessage `json:"reviews"`
		Unseen    string            `json:"checksUnseen"`
	}
	if err := ghx.PRView(pr, &v); err != nil {
		return pullNow{}, err
	}
	return pullNow{State: v.State, Head: v.Head, Checks: gitx.Evaluate(v.Rollup, nil).State, Conflict: v.Mergeable == "CONFLICTING", Comments: len(v.Comments), Reviews: len(v.Reviews), Unseen: v.Unseen}, nil
}

// pullNews says what happened between two looks at a pull request, nil when nothing worth coming back for.
// It never repeats what somebody wrote there.
func pullNews(was, is pullNow) []string {
	switch is.State {
	case "MERGED":
		return []string{"it was merged"}
	case "CLOSED":
		return []string{"it was closed without merging"}
	}
	var out []string
	if is.Checks != was.Checks || is.Head != was.Head {
		switch is.Checks {
		case "green":
			said := "its checks passed"
			if is.Unseen != "" {
				said += " (" + is.Unseen + ")"
			}
			out = append(out, said)
		case "red":
			out = append(out, "its checks failed")
		}
	}
	if is.Conflict && !was.Conflict {
		out = append(out, "it has conflicts now")
	}
	for _, c := range []struct {
		n    int
		what string
	}{{is.Reviews - was.Reviews, "review"}, {is.Comments - was.Comments, "comment"}} {
		if c.n == 1 {
			out = append(out, "a new "+c.what)
		} else if c.n > 1 {
			out = append(out, strconv.Itoa(c.n)+" new "+c.what+"s")
		}
	}
	return out
}

// Wake is the MCP tool wake: when the session that holds key comes back to its conversation by itself.
func (sv *Server) Wake(_ context.Context, key string, q api.WakeReq) (string, error) {
	s, err := sv.chatSession(key)
	if err != nil {
		return "", err
	}
	switch q.Action {
	case "list":
		return wakeList(s.Wakes), nil
	case "cancel":
		n, err := sv.CancelWake(s.ID, q.ID)
		if err != nil {
			return "", err
		}
		if n == 0 {
			return "", fmt.Errorf("%w: nothing with that id. %s", errBadRequest, wakeList(s.Wakes))
		}
		return "Cancelled.", nil
	case "set":
	default:
		return "", fmt.Errorf("%w: action must be set, cancel or list", errBadRequest)
	}
	if sv.alone(s) {
		return "", fmt.Errorf("%w: only a conversation with a person in it is come back to", errBusDenied)
	}
	w := api.Wake{ID: strings.TrimPrefix(newSessionID(), sessionIDPrefix)[:6], PR: q.PR, Note: line1(q.Note, 500)}
	if w.Note == "" {
		return "", fmt.Errorf("%w: note says what to do then", errBadRequest)
	}
	if w.At, err = wakeTime(q, time.Now()); err != nil {
		return "", err
	}
	if q.PR != "" {
		if !mergeRe.MatchString(q.PR) {
			return "", fmt.Errorf("%w: pr must be the full address of a pull request", errBadRequest)
		}
		now, err := lookPull(q.PR)
		if err != nil {
			return "", fmt.Errorf("%w: %s", errBadRequest, line1(text.Clean(err.Error()), 300))
		}
		if now.State != "OPEN" {
			return "Not set: that pull request is " + strings.ToLower(now.State) + " already.", nil
		}
		b, _ := json.Marshal(now)
		w.Seen = string(b)
	}
	sv.mu.Lock()
	defer sv.mu.Unlock()
	l := sv.sessions[s.ID]
	switch {
	case l == nil:
		return "", errNoSession
	case l.woke >= maxWakeRow:
		return "", fmt.Errorf("%w: you came back %d times and nobody has written since. Say where things stand and leave it there; you can come back again once somebody writes", errBusy, l.woke)
	case len(l.s.Wakes) >= maxWakes:
		return "", fmt.Errorf("%w: %d are waiting already; cancel one. %s", errBusy, maxWakes, wakeList(l.s.Wakes))
	}
	if err := sv.setWakesLocked(l, append(slices.Clone(l.s.Wakes), w), l.woke); err != nil {
		return "", err
	}
	return "Set: you come back here " + wakeWhen(w) + ". Say so in your answer and end your turn; do not wait in it.", nil
}

// wakeTime is when a wake is due at the latest.
func wakeTime(q api.WakeReq, now time.Time) (time.Time, error) {
	at := now.Add(time.Duration(q.Minutes) * time.Minute)
	switch {
	case q.At != "" && q.Minutes != 0:
		return at, fmt.Errorf("%w: give at or minutes, not both", errBadRequest)
	case q.At != "":
		t, err := time.Parse(time.RFC3339, q.At)
		if err != nil {
			return at, fmt.Errorf("%w: at is a time with its offset, such as 2026-12-24T09:00:00-05:00", errBadRequest)
		}
		at = t
	case q.Minutes == 0 && q.PR != "":
		at = now.Add(prWake)
	}
	if d := at.Sub(now); d < minWake-time.Second || d > maxWake {
		return at, fmt.Errorf("%w: come back in %d minutes at the earliest and %d days at the latest. It is %s now", errBadRequest, int(minWake.Minutes()), int(maxWake.Hours()/24), now.Format(time.RFC3339))
	}
	return at, nil
}

func wakeWhen(w api.Wake) string {
	at := w.At.Format("Mon 2 Jan 15:04 MST")
	if w.PR != "" {
		return "when something happens in " + w.PR + ", or on " + at
	}
	return "on " + at
}

func wakeList(ws []api.Wake) string {
	if len(ws) == 0 {
		return "Nothing is set."
	}
	var b strings.Builder
	for _, w := range ws {
		fmt.Fprintf(&b, "- %s: %s. %s\n", w.ID, wakeWhen(w), w.Note)
	}
	return strings.TrimSpace(b.String())
}

// CancelWake drops wake id of a session, or all of them for "", and returns how many went.
func (sv *Server) CancelWake(session, id string) (int, error) {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	l := sv.sessions[session]
	if l == nil {
		return 0, errNoSession
	}
	left := slices.DeleteFunc(slices.Clone(l.s.Wakes), func(w api.Wake) bool { return id == "" || w.ID == id })
	n := len(l.s.Wakes) - len(left)
	if n == 0 {
		return 0, nil
	}
	return n, sv.setWakesLocked(l, left, l.woke)
}

func (sv *Server) cancelWake(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	n, err := sv.CancelWake(r.PathValue("id"), r.PathValue("wake"))
	if err != nil {
		sessionErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]int{"cancelled": n})
}

// WakeDue sends every session back to its conversation that is due at now, with all that is due in one
// message. A session at work or waiting on an answer is left for later.
func (sv *Server) WakeDue(now time.Time) {
	var all []string
	looks := map[string]bool{}
	sv.mu.Lock()
	for id, l := range sv.sessions {
		if len(l.s.Wakes) == 0 || l.s.Archived || l.s.Status == StatusWorking || l.s.Status == StatusNeedsYou {
			continue
		}
		all = append(all, id)
		for _, w := range l.s.Wakes {
			if w.PR != "" && now.Sub(sv.pullLooked[w.PR]) >= prLook {
				looks[w.PR] = true
			}
		}
	}
	if sv.pullLooked == nil {
		sv.pullLooked = map[string]time.Time{}
	}
	for pr := range looks {
		sv.pullLooked[pr] = now
	}
	sv.mu.Unlock()
	pulls := map[string]pullNow{}
	for pr := range looks {
		if p, err := lookPull(pr); err == nil {
			pulls[pr] = p
		}
	}
	for _, id := range all {
		// GitHub can take long to answer, and somebody may have cancelled one meanwhile.
		s, _ := sv.session(id)
		var due []string
		seen := map[string]string{} // by wake: "" once it is due, else how its pull request stands now
		for _, w := range s.Wakes {
			var was pullNow
			_ = json.Unmarshal([]byte(w.Seen), &was)
			is, looked := pulls[w.PR]
			news := []string(nil)
			if looked {
				news = pullNews(was, is)
			}
			switch {
			case len(news) > 0:
				due = append(due, "- "+w.Note+"\n  In "+w.PR+": "+strings.Join(news, ", ")+".")
				seen[w.ID] = ""
			case !w.At.After(now):
				l := "- " + w.Note
				if w.PR != "" {
					l += "\n  Nothing happened in " + w.PR + " since you set this."
				}
				due = append(due, l)
				seen[w.ID] = ""
			case looked && is != was:
				b, _ := json.Marshal(is)
				seen[w.ID] = string(b)
			}
		}
		if len(seen) > 0 {
			sv.wakeUp(id, due, seen)
		}
	}
}

// wakeUp writes in session id what is due and keeps how the rest stands.
func (sv *Server) wakeUp(id string, due []string, seen map[string]string) {
	row := 0
	if len(due) > 0 {
		msg := "You set yourself to come back here now:\n" + strings.Join(due, "\n") +
			"\n\nNobody wrote this, so nobody is waiting. Look at how things are now and do what is left. What you answer is posted in this conversation. When there is nothing the people here need to know, end with a line that says only " + nothingToSay + ", and nothing is posted."
		if err := sv.SendSession(id, msg, wakeBy); err != nil {
			if sv.log != nil {
				sv.log("wake " + id + ": " + err.Error())
			}
			return // it stays due
		}
		row = 1
	}
	sv.mu.Lock()
	defer sv.mu.Unlock()
	l := sv.sessions[id]
	if l == nil {
		return
	}
	left := []api.Wake{}
	for _, w := range l.s.Wakes {
		now, ok := seen[w.ID]
		if ok && now == "" {
			continue
		}
		w.Seen = cmp.Or(now, w.Seen)
		left = append(left, w)
	}
	_ = sv.setWakesLocked(l, left, l.woke+row)
}

// RunWakes runs WakeDue every interval until ctx ends.
func (sv *Server) RunWakes(ctx context.Context, every time.Duration) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
			sv.WakeDue(time.Now())
		}
	}
}

package daemon

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/bots"
	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
	"github.com/Zovaris/smithy/apps/cli/internal/work/proof"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// This file is where a conversation and an idea meet in one chat thread: a conversation that becomes
// an idea, the session that answers in an idea's thread, the buttons of a blocked task, and what a
// chat session tells about itself.

const (
	// maxTalk is how much of a conversation the planner gets, in characters (its end).
	maxTalk = 12000
	// maxFacts is how much of an idea's plan a session in its thread gets.
	maxFacts = 8000
)

// over reports an idea that waits for nothing: #smithy in its thread starts another one.
func (it *idea) over() bool {
	return it.State == ideaDone || it.State == ideaDropped || it.State == ideaFailed
}

// follow gives it, written with #smithy in the thread of from (a session or an idea), what was said
// there. taken is true when there is nothing left to do: the message came before, or it is for the
// idea that is under way in that thread.
func (sv *Server) follow(it *idea, from string) (taken bool, err error) {
	sv.mu.Lock()
	var open, old *idea
	for _, x := range sv.ideas {
		switch {
		case x.ID == it.ID:
			sv.mu.Unlock()
			return true, nil
		case (x.ID == from || x.From == from) && !x.over():
			c := *x
			open = &c
		case x.ID == from:
			c := *x
			old = &c
		}
	}
	var l *live
	if old != nil {
		l = sv.talkLocked(from)
	} else {
		l = sv.sessions[from]
	}
	title := ""
	if l != nil {
		it.Talk, title = transcript(sv.effectiveHistoryLocked(l)), l.s.Title
		it.Project = cmp.Or(it.Project, l.s.Dir)
		it.Pick = l.builds
	}
	if old != nil && it.Pick == nil {
		it.Pick = old.Pick
	}
	sv.mu.Unlock()
	switch {
	case open != nil && open.State == ideaCreating:
		return false, errors.New("the issues of the plan above are being created; send it again in a moment")
	case open != nil && open.State == ideaStuck:
		return false, errors.New("answer the question above first: " + tryAgain + " or " + stopHere)
	case open != nil && it.Text == "":
		return false, errors.New("the idea above is still being planned")
	case open != nil:
		return true, sv.ideaInput(open.ID, it.Text, it.By)
	case old != nil:
		it.Earlier, it.Project, it.Prompt = sv.facts(*old), old.Project, old.Prompt
		if it.Text = cmp.Or(it.Text, title); it.Text == "" && old.State != ideaDone {
			it.Text = old.Text
		}
		if it.Text == "" {
			return false, errors.New("write after #smithy what to build next")
		}
	case l == nil:
		return false, errors.New("smithy no longer has this conversation; write the idea in the channel")
	}
	it.From, it.Text = from, cmp.Or(it.Text, title)
	if r := proof.Secret(it.Talk); r != "" {
		return false, errors.New("this conversation looks like it carries a secret (" + r + "); write the idea in the channel instead")
	}
	return false, nil
}

// transcript is a conversation as text for the planner: its end, without secrets.
func transcript(h []Exchange) string {
	var ls []string
	for _, x := range h {
		who := map[string]string{"user": "Person", "agent": "smithy", "summary": "Summary"}[x.Role]
		said, _, _ := strings.Cut(x.Text, "\n\n"+factsMark)
		ls = append(ls, cmp.Or(who, x.Role)+": "+strings.TrimSpace(said))
	}
	s := []rune(proof.Redact(strings.Join(ls, "\n\n")))
	if len(s) > maxTalk {
		return "…" + string(s[len(s)-maxTalk:])
	}
	return string(s)
}

// talkLocked is the newest session that answers in the chat thread of idea id, nil for none; sv.mu is held.
func (sv *Server) talkLocked(id string) *live {
	var hit *live
	for _, l := range sv.sessions {
		if l.s.Thread == id && !l.s.Archived && l.s.CutTo == "" && (hit == nil || l.s.Created.After(hit.s.Created)) {
			hit = l
		}
	}
	return hit
}

const factsMark = "<<<IDEA\n"

// builtInput is where a message arrives in the thread of an idea whose issues exist: while they are
// built, when a pull request is ready and after the merge. The words of a button of the one blocked
// task answer it; anything else is talk.
func (sv *Server) builtInput(id, said, by string) error {
	sv.mu.Lock()
	open, answer := sv.blockedLocked(id, ""), ""
	if len(open) == 1 {
		for _, o := range sv.decisions[open[0]].Options {
			if is(said, o) {
				answer = o
			}
		}
	}
	sv.mu.Unlock()
	if answer == "" {
		if len(open) == 0 {
			if taken, err := sv.shownInput(id, said, by); taken {
				return err
			}
		}
		return sv.talk(id, said, by)
	}
	_, err := sv.Answer(open[0], answer, by)
	return err
}

// talk answers a message in the thread of idea id with a session bound to that thread, in the idea's
// project and with what any chat session may do. The session gets how the idea stands with its first
// message, and again whenever that changed.
func (sv *Server) talk(id, said, by string) error {
	sv.talkMu.Lock()
	defer sv.talkMu.Unlock()
	if proof.Secret(said) != "" {
		return errors.New("it looks like it carries a secret; delete it, and write it without")
	}
	sv.mu.Lock()
	it, sid := *sv.ideas[id], ""
	p := sv.talkModelLocked(&it)
	if l := sv.talkLocked(id); l != nil {
		sid = l.s.ID
	}
	sv.mu.Unlock()
	facts, msg := sv.facts(it), said
	if sid == "" || sv.toldFacts[sid] != facts {
		msg += "\n\n" + fenced("IDEA", facts)
	}
	if sid != "" {
		if err := sv.SendSession(sid, msg, by); err != nil {
			return err
		}
	} else {
		if err := hasFolder(it.Project); err != nil {
			return err
		}
		b, err := bots.Load("")
		if err != nil {
			return err
		}
		s, err := sv.newSessionIn(b.Name, id, "", p.Agent, p.Model, p.Effort, it.Project, msg, by, chatInstructions(b, it.Prompt))
		if err != nil {
			return err
		}
		sid = s.ID
	}
	if sv.toldFacts == nil {
		sv.toldFacts = map[string]string{}
	}
	sv.toldFacts[sid] = facts
	return nil
}

// facts is how idea it stands now, for a session in its thread or the planner of the next one.
func (sv *Server) facts(it idea) string {
	ls := []string{"The idea: " + it.Text, ""}
	switch it.State {
	case ideaPlanned:
		ls = append(ls, "The plan below waits for a person's "+planApprove+", "+planManual+" or "+planCancel+", and can be changed no more.")
	case ideaCreating:
		ls = append(ls, "The plan was approved, and its issues are being created.")
	case ideaStuck:
		ls = append(ls, "The plan was approved, but creating its issues failed: "+it.Error+". The thread has the buttons "+tryAgain+" and "+stopHere+".")
	case ideaDone:
		ls = append(ls, "The plan was approved, and its issues exist. "+it.nextStep())
	case ideaDropped:
		ls = append(ls, "A person stopped it. Nothing of it is built.")
	case ideaFailed:
		ls = append(ls, "It was not planned: "+it.Error)
	default:
		ls = append(ls, "It is being planned.")
	}
	steps := auto.Steps(it.ID)
	if len(steps) > 0 {
		ls = append(ls, "", "Issues")
	}
	for _, s := range steps {
		ls = append(ls, strings.TrimSpace("- "+s.ID+" "+text.Clip(s.Title, 90)+" "+s.URL)+": "+sv.stepText(it.ID, s))
	}
	if len(steps) == 0 && it.State != ideaPlanned {
		if made, _ := it.made(); len(made) > 0 {
			ls = append(append(ls, "", "Issues"), made...)
		}
	}
	if len(it.Tasks) > 0 {
		ls = append(ls, "", text.Cut(it.planDoc(), maxFacts))
	}
	return strings.TrimSpace(strings.Join(ls, "\n"))
}

func (sv *Server) stepText(idea string, s auto.Step) string {
	out := ""
	switch batch, item, _ := strings.Cut(s.Card, "/"); {
	case s.Merged || s.State == "completed":
		out = "done"
	case s.State == "canceled":
		out = "canceled"
	case s.Queued && len(s.Waits) > 0:
		out = "waits for " + strings.Join(s.Waits, ", ")
	case s.Queued:
		out = "waits for its turn"
	case s.Launch == nil:
		out = "not started"
	case s.Stage == "blocked" || s.Stage == "failed":
		out = "blocked: " + whyBlocked(batch, item)
		if tree := str(readCard(batch, item), "worktree"); tree != "" {
			out += " (its worktree is " + line1(tree, 200) + ")"
		}
		sv.mu.Lock()
		if len(sv.blockedLocked(idea, s.ID)) > 0 {
			out += " The thread has its button " + againButton + "."
		}
		sv.mu.Unlock()
	case s.Stage == "ready":
		out = "its pull request is ready"
	default:
		out = "being built"
	}
	if s.Pull != "" {
		out += ". Pull request: " + line1(s.Pull, 200)
	}
	return out
}

// whyBlocked is the reason on the card of a blocked task.
func whyBlocked(batch, item string) string {
	why := line1(str(readCard(batch, item), "note"), 600)
	if proof.Secret(why) != "" {
		return "the reason looks like it carries a secret; it is in the task's card."
	}
	return strings.TrimRight(cmp.Or(why, "the worker gave no reason"), ". ") + "."
}

// The answers to a blocked task.
const (
	againButton = "Try again"
	allowButton = "Allow and try again"
	stopButton  = "Stop"
)

// blockedID is the decision about one blocked run of an idea's issue. It is an intake decision, which no
// agent can ask or answer (Server.ask takes neither). It holds the packages the message names, so an
// answer allows those and no others.
func blockedID(idea string, r blockedRun, at time.Time) string {
	return "intake:" + idea + "/blocked-" + strings.Join([]string{r.issue, r.batch, r.item, strconv.FormatInt(at.UnixNano(), 36), url.QueryEscape(strings.Join(r.packages, ","))}, "/")
}

// blockedRun is the run of an issue that ended blocked, with the packages it needs a yes for.
type blockedRun struct {
	issue, batch, item string
	packages           []string
}

// blockedOf reads a blockedID; ok is false for any other decision.
func blockedOf(id string) (r blockedRun, ok bool) {
	_, rest, ok := strings.Cut(id, "/blocked-")
	p := strings.Split(rest, "/")
	if !ok || !strings.HasPrefix(id, "intake:") || len(p) != 5 {
		return r, false
	}
	names, err := url.QueryUnescape(p[4])
	if err != nil {
		return r, false
	}
	if r = (blockedRun{issue: p[0], batch: p[1], item: p[2]}); names != "" {
		r.packages = strings.Split(names, ",")
	}
	return r, true
}

// blockedLocked are the open decisions about a blocked task of idea, of one issue or ("") of any;
// sv.mu is held.
func (sv *Server) blockedLocked(idea, issue string) (ids []string) {
	for id, d := range sv.decisions {
		if r, ok := blockedOf(id); ok && d.Outcome == nil && ideaOf(id) == idea && (issue == "" || r.issue == issue) {
			ids = append(ids, id)
		}
	}
	return ids
}

// askBlocked asks in the idea's thread what to do about a blocked issue, once until it is answered.
func (sv *Server) askBlocked(l auto.Launched, batch, item string, at time.Time) {
	sv.mu.Lock()
	open := sv.ideas[l.Idea] == nil || len(sv.blockedLocked(l.Idea, l.Issue.ID)) > 0
	sv.mu.Unlock()
	if open {
		return
	}
	run := blockedRun{issue: l.Issue.ID, batch: batch, item: item, packages: auto.WantedBy(l.Idea)}
	options, press := []string{againButton, stopButton}, againButton
	why := whyBlocked(batch, item)
	if n := len(run.packages); n > 0 {
		options, press = append([]string{allowButton}, options...), allowButton
		needs := run.issue + " needs the " + map[bool]string{true: "package ", false: "packages "}[n == 1] + strings.Join(run.packages, ", ") + "."
		if strings.HasPrefix(why, "needs the package") {
			why = needs
		} else {
			why = needs + " " + why
		}
	}
	said := run.issue + " is blocked\n" + why
	if l.Branch != "" {
		said += " The rest of that pull request waits for it."
	}
	hint := "Write here to sort it out with me. When it is fixed, press " + press + "."
	if press == allowButton {
		hint = "Write here to talk about it."
	}
	_ = sv.Ask(blockedID(l.Idea, run, at), said+"\n"+hint, options)
}

// closeBlocked ends the open question about an issue that goes on without its answer.
func (sv *Server) closeBlocked(idea, issue, why string) {
	sv.mu.Lock()
	ids := sv.blockedLocked(idea, issue)
	for _, id := range ids {
		if _, err := sv.recordLocked(sv.decisions[id], why, "smithy"); err == nil {
			sv.markRoutedLocked(id)
		}
	}
	sv.mu.Unlock()
}

// answerBlocked carries out a person's answer about a blocked task: Stop leaves it as it is.
func (sv *Server) answerBlocked(d Decision, o Outcome) {
	run, _ := blockedOf(d.ID)
	issue, batch, item, idea := run.issue, run.batch, run.item, ideaOf(d.ID)
	var err error
	switch o.Answer {
	case allowButton:
		if err = auto.AllowWanted(idea, run.packages); err == nil {
			_, err = auto.Again(batch, item)
		}
	case againButton:
		_, err = auto.Again(batch, item)
	default:
		return
	}
	said := issue + " starts again."
	sv.mu.Lock()
	it := sv.ideas[idea]
	if err == nil && it != nil {
		if off := it.autoOff(); off != "" {
			said = issue + " is queued. " + off
		}
	}
	sv.mu.Unlock()
	switch {
	case errors.Is(err, auto.ErrStarted):
		said = issue + " was started again already."
	case err != nil:
		said = issue + " was not started again: " + line1(err.Error(), 300)
	}
	sv.mu.Lock()
	sv.tellIdea(idea, "again|"+d.ID, said)
	sv.mu.Unlock()
	if err != nil && !errors.Is(err, auto.ErrStarted) {
		if l, ok := auto.IdeaItem(batch, item); ok {
			sv.askBlocked(l, batch, item, time.Now())
		}
	}
}

// replyLocked keeps a reply to the plan of idea it for the planner, which says whether it asks something
// or wants a change. The plan and its buttons stay until there is a new one. sv.mu is held.
func (sv *Server) replyLocked(it *idea, said string) error {
	if r := proof.Secret(said); r != "" {
		return errors.New("it looks like it carries a secret (" + r + "); delete it, and write it without")
	}
	c := *it
	if c.Change == "" {
		sv.tellIdea(it.ID, "reading-"+strconv.FormatInt(time.Now().UnixNano(), 36), "Reading it. The answer or the changed plan comes here.")
	}
	if c.Change = strings.TrimSpace(c.Change + "\n" + said); len([]rune(c.Change)) > 2000 {
		return errors.New("it is over 2000 characters; write it shorter")
	}
	if err := sv.saveIdea(&c); err != nil {
		return errors.New("it could not be stored; send it again")
	}
	sv.workIdeas()
	return nil
}

// planReply takes an answer to the plan id in the person's own words, from any client; ok is false
// when it is not one. The plan stays open, so nothing is recorded as its answer.
func (sv *Server) planReply(id, said, by string) (o Outcome, ok bool, err error) {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	d, it := sv.decisions[id], sv.ideas[ideaOf(id)]
	if d == nil || d.Outcome != nil || !d.Other || it == nil || it.planID() != id || it.State != ideaPlanned || planAnswer(said) != "" {
		return o, false, nil
	}
	if err := sv.replyLocked(it, said); err != nil {
		return o, true, fmt.Errorf("%w: %v", errBadRequest, err)
	}
	return Outcome{ID: id, Answer: said, By: by, At: time.Now().UTC(), Won: true}, true, nil
}

// replied ends the planner's run on a reply to was's plan: with an answer, or a failure, the same plan
// waits on; a new plan replaces it. A plan that was approved or cancelled meanwhile stays as it is.
func (sv *Server) replied(was, next idea, answer string, err error) {
	if answer = lines(answer, 1500); err == nil && proof.Secret(answer) != "" {
		answer, err = "", errors.New("the answer looks like it carries a secret")
	}
	said := answer
	if err != nil {
		why := line1(err.Error(), 400)
		if proof.Secret(why) != "" {
			why = "the planner failed"
		}
		said = "The plan was not changed: " + why
	}
	sv.mu.Lock()
	cur, old := sv.ideas[was.ID], was.planID()
	d := sv.decisions[old]
	waits := cur != nil && cur.State == ideaPlanned && cur.planID() == old && (d == nil || d.Outcome == nil)
	if waits {
		c := *cur
		c.Change = strings.TrimSpace(strings.TrimPrefix(c.Change, was.Change))
		if said == "" {
			rest := c.Change
			c = next
			c.Rev, c.Change = was.Rev+1, rest
			if d != nil {
				if _, err := sv.answerLocked(old, "changed, the new plan is below", "smithy"); err == nil {
					sv.markRoutedLocked(old)
				}
			}
		}
		if err := sv.saveIdea(&c); err != nil {
			cur.Change = "" // or the planner would run on it for ever
			if sv.log != nil {
				sv.log("idea " + was.ID + ": " + err.Error())
			}
		}
	} else if cur != nil && cur.Change != "" {
		c := *cur
		c.Change = ""
		_ = sv.saveIdea(&c)
	}
	if said != "" && (waits || answer != "") {
		sv.tellIdea(was.ID, "reply-"+strconv.FormatInt(time.Now().UnixNano(), 36), said)
	}
	var now idea
	if waits {
		now = *sv.ideas[was.ID]
	}
	sv.mu.Unlock()
	if err := sv.askIdea(now); err != nil && sv.log != nil {
		sv.log("idea " + was.ID + ": " + err.Error())
	}
}

// joinThread binds what an event starts to the chat thread it belongs to: the session that answers in
// an idea's thread, and an idea that was made in the thread of a conversation or of another idea.
func joinThread(h *connect.Hub, server string, e store.Event) {
	var s Session
	var it idea
	switch {
	case e.Kind == KindSessionStarted && json.Unmarshal(e.Data, &s) == nil && s.Thread != "":
		h.Join(connect.Qualify(server, s.ID), connect.Qualify(server, s.Thread), false)
	case e.Kind == KindIdea && json.Unmarshal(e.Data, &it) == nil && it.From != "":
		h.Join(connect.Qualify(server, it.ID), connect.Qualify(server, it.From), true)
	}
}

// chatStatus tells in a chat session's thread what the session went through: its context at half and
// at 80% (after the answer it came with), a compaction, a usage limit and the model that took over.
func chatStatus(ctx context.Context, h *connect.Hub, server string, buf map[string]string, e store.Event) {
	s := connect.Qualify(server, e.Session)
	if e.Session == "" || !h.IsChat(s) {
		return
	}
	seq := strconv.FormatInt(e.Seq, 10)
	switch e.Kind {
	case KindSessionContext:
		var c ContextReport
		if json.Unmarshal(e.Data, &c) != nil || c.Window <= 0 {
			return
		}
		pct, level := c.Used*100/c.Window, 0
		for _, l := range []int{50, 80} {
			if pct >= int64(l) {
				level = l
			}
		}
		was, _ := strconv.Atoi(buf["context|"+s])
		if buf["context|"+s] = strconv.Itoa(level); level > was {
			buf["after|"+s] = "context-" + strconv.Itoa(level) + "|Context at " + strconv.FormatInt(pct, 10) + "%."
		}
	case KindSessionCompaction:
		var c compactionRecord
		if json.Unmarshal(e.Data, &c) == nil && c.State == "done" {
			h.Reply(ctx, s, "compacted-"+seq, "Compacted: earlier messages are now a summary.")
		}
	case KindSessionNotice:
		var n struct{ Text, Fallback, Chat string }
		if json.Unmarshal(e.Data, &n) == nil && n.Fallback+n.Chat != "" {
			h.Reply(ctx, s, "notice-"+seq, line1(n.Text, 300))
		}
	case KindSessionLimits:
		var p PlanLimits
		if json.Unmarshal(e.Data, &p) != nil {
			return
		}
		for _, w := range []*PlanWindow{p.FiveHour, p.SevenDay} {
			if w == nil || w.Status != "rejected" {
				continue
			}
			said := "Usage limit reached. Write again later to go on."
			if w.ResetsAt > 0 {
				said = "Usage limit reached until " + time.Unix(w.ResetsAt, 0).Format("Mon 15:04 MST") + ". Write again after that to go on."
			}
			h.Reply(ctx, s, "limit-"+strconv.FormatInt(w.ResetsAt, 10), said)
		}
	}
}

// tellRun is what the event of a run says about a blocked question that is still open: the issue was
// started again or has a pull request, so its buttons go.
func (sv *Server) tellRun(l auto.Launched, e events.Event) {
	switch {
	case e.Kind == "retry_stronger":
		sv.closeBlocked(l.Idea, l.Issue.ID, "started again with a stronger model")
	case e.Kind == "stage" && e.Detail == "ready":
		sv.closeBlocked(l.Idea, l.Issue.ID, "went on without an answer")
	}
}

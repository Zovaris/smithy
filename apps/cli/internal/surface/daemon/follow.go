package daemon

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
	"github.com/Zovaris/smithy/apps/cli/internal/work/proof"
)

// This file is what happens in an idea's thread once something was built: the person sees what it does,
// says to merge it or what to change, and a change is planned and built the same way until they like it.

const (
	mergeButton  = "Merge"
	replyToShown = " Reply to change it."
)

func shipsItself() bool { return config.Get("auto.merge", "manual") == auto.MergeMain }

// shipID is the decision to merge pull request pr of idea as it was at commit head.
func shipID(idea, pr, head string) string {
	return "intake:" + idea + "/ship-" + head + "/" + url.QueryEscape(pr)
}

func shipOf(id string) (pr, head string, ok bool) {
	_, rest, ok := strings.Cut(id, "/ship-")
	head, pr, two := strings.Cut(rest, "/")
	pr, err := url.QueryUnescape(pr)
	return pr, head, ok && two && err == nil && strings.HasPrefix(id, "intake:")
}

// tellShow says in the thread what a pull request does now that an agent ran it, and asks whether to merge
// it, unless smithy does so by itself.
func (sv *Server) tellShow(e events.Event) {
	sh := auto.Shown(e.PR)
	if sh == nil || !sh.Done || sh.Head != e.Detail {
		return // it changed since: another one comes
	}
	link := line1(sh.PR, 200)
	if sh.Text != "" && shipsItself() {
		sv.mu.Lock()
		defer sv.mu.Unlock()
		if sv.ideas[sh.Idea] != nil {
			_, _ = sv.appendLocked(KindIdeaNote, "", ideaNote{ID: sh.Idea, Key: "show|" + sh.PR + "|" + sh.Head, Show: sh.PR,
				Text: sh.Text + "\n" + link + "\nI merge it when its checks pass." + replyToShown})
		}
		return
	}
	said := cmp.Or(sh.Text, "I could not try it out, so look at the pull request yourself.")
	sv.closeShips(sh.Idea, sh.PR)
	_ = sv.askDecision(Decision{ID: shipID(sh.Idea, sh.PR, sh.Head), Question: "Ready: " + line1(sh.Title, 120) + "\n" + said + "\n" + link + "\n\nMerge it?" + replyToShown,
		Options: []string{mergeButton}})
}

// closeShips ends the open questions about merging pr ("" is any of idea).
func (sv *Server) closeShips(idea, pr string) {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	for id, d := range sv.decisions {
		if p, _, ok := shipOf(id); ok && d.Outcome == nil && ideaOf(id) == idea && (pr == "" || p == pr) {
			if _, err := sv.recordLocked(d, "went on", "smithy"); err == nil {
				sv.markRoutedLocked(id)
			}
		}
	}
}

// answerShip carries out a person's Merge.
func (sv *Server) answerShip(d Decision, o Outcome) {
	pr, head, _ := shipOf(d.ID)
	if o.Answer != mergeButton {
		return
	}
	said := shipSaid(pr, head)
	sv.mu.Lock()
	defer sv.mu.Unlock()
	sv.tellIdea(ideaOf(d.ID), "ship|"+d.ID, said)
}

// shipSaid records a person's yes to merge pr and is what to tell them.
func shipSaid(pr, head string) string {
	if err := auto.Ship(pr, head); err != nil {
		return "Not merged: " + line1(err.Error(), 300)
	}
	return "Merging it as soon as its checks pass."
}

// errSaysMerge is the planner's word that a message about what was built says to merge it.
var errSaysMerge = errors.New("the author says to merge it")

// mergeSaid answers a message that the planner read as a yes to merge idea id. A person decides each
// merge where smithy does not merge by itself, so there it only asks for the plain word.
func mergeSaid(id string) string {
	sh := auto.Waiting(id)
	switch {
	case sh == nil:
		return "Nothing of this waits to be merged."
	case !shipsItself():
		return "Press Merge above, or write only \"merge\", and I merge it."
	}
	return shipSaid(sh.PR, sh.Head)
}

// saysMerge reports whether said is a plain yes to merge, with nothing else to read in it.
func saysMerge(said string) bool {
	return slices.ContainsFunc([]string{mergeButton, "merge it", "merge anyway", "haz merge", "haz el merge", "mergealo", "mergéalo", "fusiónalo", "fusionalo"},
		func(w string) bool { return is(said, w) })
}

// shownInput is a message in the thread of an idea after something of it was shown. The planner reads it:
// a question gets an answer, a change becomes the next idea of the thread.
func (sv *Server) shownInput(id, said, by string) (taken bool, err error) {
	if !auto.WasShown(id) {
		return false, nil
	}
	waiting := auto.Waiting(id)
	sv.mu.Lock()
	defer sv.mu.Unlock()
	it := sv.ideas[id]
	if it == nil || it.State != ideaDone || it.Rev == 0 {
		return false, nil
	}
	if saysMerge(said) {
		for d, x := range sv.decisions {
			if _, _, ok := shipOf(d); ok && x.Outcome == nil && ideaOf(d) == id {
				go func() { _, _ = sv.Answer(d, mergeButton, by) }()
				return true, nil
			}
		}
		if waiting != nil { // no button is open: smithy merges by itself, or could not
			sv.tellIdea(id, "ship|"+strconv.FormatInt(time.Now().UnixNano(), 36), shipSaid(waiting.PR, waiting.Head))
			return true, nil
		}
	}
	return true, sv.replyLocked(it, said)
}

// followed ends the planner's run on a message about what was built: with its answer, or with a new
// idea in the same thread. Asking for a change is the yes to build it where smithy merges by itself;
// a plan that adds packages or tools, or that asks something, still waits for one.
func (sv *Server) followed(was, next idea, answer string, err error) {
	if answer = lines(answer, 1500); err == nil && proof.Secret(answer) != "" {
		answer, err = "", errors.New("the answer looks like it carries a secret")
	}
	if errors.Is(err, errSaysMerge) {
		answer, err = mergeSaid(was.ID), nil
	}
	if err != nil {
		why := line1(err.Error(), 400)
		if proof.Secret(why) != "" {
			why = "the planner failed"
		}
		answer = "I could not plan that: " + why
	}
	var branch string
	var sh *auto.Show
	if answer == "" {
		sh, branch = auto.LastShown(was.ID)
	}
	sv.mu.Lock()
	cur := sv.ideas[was.ID]
	if cur == nil {
		sv.mu.Unlock()
		return
	}
	c := *cur
	c.Change = strings.TrimSpace(strings.TrimPrefix(c.Change, was.Change))
	if e := sv.saveIdea(&c); e != nil {
		cur.Change = "" // or the planner would run on it for ever
	}
	if answer != "" {
		sv.tellIdea(was.ID, "reply-"+strconv.FormatInt(time.Now().UnixNano(), 36), answer)
		sv.mu.Unlock()
		return
	}
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	n := next
	n.ID, n.From, n.Text, n.Change, n.Rev, n.Next, n.Error, n.Tries, n.Manual = connect.IdeaPrefix+hex.EncodeToString(b), was.ID, was.Change, "", 1, "", "", 0, false
	n.URL, n.Talk, n.Questions, n.Answers = "", "", nil, ""
	n.Onto, n.OntoBranch = "", ""
	if sh != nil {
		n.Onto, n.OntoBranch = sh.PR, branch
	}
	n.Earlier = "" // the planner of a change to this plan gets the facts of was again
	if samePick(next.Pick, was.Pick) {
		n.Pick = c.Pick // as it is now
	}
	goes := shipsItself() && len(n.Packages)+len(n.Installs) == 0 && samePick(n.Pick, c.Pick) && n.PickNote == c.PickNote
	if goes {
		n.State = ideaCreating
	}
	err = sv.saveIdea(&n)
	if err == nil && goes {
		sv.tellIdea(n.ID, "taken", "On it: "+line1(n.Summary, 400))
		sv.workIdeas()
	}
	sv.mu.Unlock()
	if err == nil && !goes {
		err = sv.askIdea(n)
	}
	if err != nil && sv.log != nil {
		sv.log("idea " + n.ID + ": " + err.Error())
	}
	sv.closeShips(was.ID, "")
}

// readShown is what the planner made of a message about what was built.
func (sv *Server) readShown(ctx context.Context, it idea) {
	ask := it
	ask.Earlier = sv.facts(it)
	next, answer, err := sv.plan(ctx, ask)
	if ctx.Err() != nil {
		return
	}
	sv.followed(it, next, answer, err)
}

// shownFiles are the files that go with what was shown of pull request pr.
func shownFiles(pr string) []string {
	if pr == "" {
		return nil
	}
	if sh := auto.Shown(pr); sh != nil {
		return sh.Files
	}
	return nil
}

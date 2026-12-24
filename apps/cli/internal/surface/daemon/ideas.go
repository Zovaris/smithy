package daemon

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
	"github.com/Zovaris/smithy/apps/cli/internal/work/board"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
	"github.com/Zovaris/smithy/apps/cli/internal/work/linear"
	"github.com/Zovaris/smithy/apps/cli/internal/work/names"
	"github.com/Zovaris/smithy/apps/cli/internal/work/proof"
	"github.com/Zovaris/smithy/apps/cli/internal/x/lazyre"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

const (
	// KindIdea is an idea as it stands after a step; the last one wins, so a restart goes on from it.
	KindIdea = "idea"
	// KindIdeaNote is a word for the idea's thread only (ideaNote).
	KindIdeaNote = "idea_note"
	// KindIntake is a plan as smithy recorded it before ideas had steps; its yes still counts.
	KindIntake = "intake_plan"
)

const (
	// MaxIdeas is how many ideas wait for the planner; past it an idea is refused, in its thread.
	MaxIdeas = 20
	// MaxChanges is how often a person can have one plan changed.
	MaxChanges = 5
)

// The answers to a plan. Any other text is a change to it.
const (
	planApprove = "Approve"
	planManual  = "Manual"
	planCancel  = "Cancel"
)

// What an idea waits for: the planner, answers, a yes, its tasks to be created, or a person after
// that failed. The last three states are ends. An idea in planned with a Change has a reply the planner
// still reads.
const (
	ideaQueued   = "queued"
	ideaAsking   = "asking"
	ideaPlanned  = "planned"
	ideaCreating = "creating"
	ideaStuck    = "stuck"
	ideaDone     = "done"
	ideaDropped  = "dropped"
	ideaFailed   = "failed"
)

// ideaTask is a planned task and, once created, its id in the tracker (TK-12, B-3). UUID is the id
// Linear gets, fixed with the plan so trying again never makes a second issue.
type ideaTask struct {
	PlanTask
	UUID string `json:"uuid,omitempty"`
	Key  string `json:"key,omitempty"`
	URL  string `json:"url,omitempty"`
}

// idea is one idea from its message to its issues.
type idea struct {
	ID      string `json:"id"`
	State   string `json:"state"`
	Source  string `json:"source,omitempty"`
	By      string `json:"by,omitempty"`
	Name    string `json:"name,omitempty"` // of By, as the app shows it
	Text    string `json:"text"`
	URL     string `json:"url,omitempty"`
	Project string `json:"project,omitempty"`
	Prompt  string `json:"prompt,omitempty"` // of the channel it came from
	// From is the session or idea in whose chat thread #smithy made it, Talk what was said there and
	// Earlier how that idea stood; "" for one from a message in the channel.
	From      string     `json:"from,omitempty"`
	Talk      string     `json:"talk,omitempty"`
	Earlier   string     `json:"earlier,omitempty"`
	Questions []string   `json:"questions,omitempty"`
	Answers   string     `json:"answers,omitempty"`
	Tasks     []ideaTask `json:"tasks,omitempty"`
	// Rev counts the plans shown, from 1; 0 is a plan from before v0.33, whose tasks have no spec.
	Rev       int      `json:"rev,omitempty"`
	Change    string   `json:"change,omitempty"` // a reply to the plan for the planner to answer or carry out
	Summary   string   `json:"summary,omitempty"`
	Stack     string   `json:"stack,omitempty"`
	Decisions []string `json:"decisions,omitempty"`
	Packages  []string `json:"packages,omitempty"` // new dependencies the build may add
	Installs  []string `json:"installs,omitempty"` // tools Approve installs on this machine
	Missing   []string `json:"missing,omitempty"`  // tools the plan needs and this machine lacks
	Manual    bool     `json:"manual,omitempty"`   // the issues wait for a person, one by one
	Next      string   `json:"next,omitempty"`     // once done, what a person has to do for the build
	// Team is the Linear team the plan named; "" is the board. It is fixed with the plan, so a yes
	// creates what was asked and a failing Linear never falls back to a second task on the board.
	Team string `json:"team,omitempty"`
	// Onto is the open pull request that this idea changes, OntoBranch its branch.
	Onto       string `json:"onto,omitempty"`
	OntoBranch string `json:"onto_branch,omitempty"`
	Tries      int    `json:"tries,omitempty"` // how often creating failed and a person was asked
	Error      string `json:"error,omitempty"`
	// Pick is the model a person named to build it, PickNote what to say about that: an effort that was
	// lowered, or why no model was set.
	Pick     *agents.Pick `json:"pick,omitempty"`
	PickNote string       `json:"pick_note,omitempty"`

	seq int64 // the event that brought it: ideas are planned in this order
}

// ideaNote is one KindIdeaNote event; Key keeps it from being said twice.
type ideaNote struct {
	ID   string `json:"id"`
	Key  string `json:"key"`
	Text string `json:"text"`
	Show string `json:"show,omitempty"` // the pull request whose files go with it
}

// Decision ids of an idea: its questions take a free answer (FreeAnswer), and each failed creation asks
// anew. The id of a plan holds its number and a hash of all of it, so an answer only ever counts for
// the plan that was shown with it.
func (it *idea) askID() string   { return "ask:" + it.ID }
func (it *idea) retryID() string { return "intake:" + it.ID + "/retry-" + strconv.Itoa(it.Tries) }
func (it *idea) planID() string {
	if it.Rev == 0 {
		return "intake:" + it.ID
	}
	var tasks []PlanTask
	for _, t := range it.Tasks {
		tasks = append(tasks, t.PlanTask)
	}
	all := []any{it.Team, it.Summary, it.Stack, it.Decisions, it.Packages, it.Installs, it.Missing, tasks}
	if w := it.buildsWith(); w != "" {
		all = append(all, it.Pick, w)
	}
	b, _ := json.Marshal(all)
	h := sha256.Sum256(b)
	return "intake:" + it.ID + "/plan-" + strconv.Itoa(it.Rev) + "-" + hex.EncodeToString(h[:6])
}

// The answers to a failed creation; plans from before v0.33 asked with them in lower case.
const (
	tryAgain = "Try again"
	stopHere = "Stop"
)

// is reports whether said is the answer word, however it is written.
func is(said, word string) bool {
	return strings.EqualFold(strings.TrimRight(strings.TrimSpace(said), ".! "), word)
}

// ideaOf is the idea a decision id belongs to, "" for any other decision.
func ideaOf(decision string) string {
	kind, rest, _ := strings.Cut(decision, ":")
	if kind == "intake" || kind == "ask" && strings.HasPrefix(rest, connect.IdeaPrefix) {
		id, _, _ := strings.Cut(rest, "/")
		return id
	}
	return ""
}

var ideaIDRe = lazyre.Lazy(`^` + connect.IdeaPrefix + `[0-9a-f]{16}$`)

// Intake takes an idea: it is stored, then planned in the background, one at a time in the order
// they came. An id that is known already is the same message again and does nothing. The error says
// why an idea was not taken, for its author.
func (sv *Server) Intake(q connect.Request) error {
	it := &idea{ID: q.ID, State: ideaQueued, Source: line1(q.Source, 40), By: line1(q.By, 120), Name: connect.ShownName(q.Name), Text: text.Cut(strings.TrimSpace(q.Text), 2000), Project: q.Project, Prompt: q.Prompt}
	if !ideaIDRe.MatchString(it.ID) {
		b := make([]byte, 8)
		_, _ = rand.Read(b)
		it.ID = connect.IdeaPrefix + hex.EncodeToString(b)
	}
	if u, err := url.Parse(q.URL); err == nil && u.Scheme == "https" && u.Host != "" && len(q.URL) <= 500 && !strings.ContainsAny(q.URL, " <>()") {
		it.URL = q.URL
	}
	if q.From != "" {
		if taken, err := sv.follow(it, q.From); taken || err != nil {
			return err
		}
	}
	if it.Text == "" {
		return errors.New("the idea is empty")
	}
	if r := proof.Secret(it.Text); r != "" {
		return fmt.Errorf("the message looks like it carries a secret (%s): delete it, and send the idea again without it", r)
	}
	sv.mu.Lock()
	defer sv.mu.Unlock()
	if sv.ideas[it.ID] != nil {
		return nil
	}
	waiting := 0
	for _, x := range sv.ideas {
		if x.State == ideaQueued {
			waiting++
		}
	}
	if waiting >= MaxIdeas {
		return fmt.Errorf("%d ideas are waiting already; send it again later", waiting)
	}
	if err := sv.saveIdea(it); err != nil {
		return errors.New("the idea could not be stored; send it again")
	}
	ack := "Reading the project first. The plan comes here for you to approve."
	if waiting > 0 {
		ack = text.Plural(waiting, "idea is", "ideas are") + " ahead of this one. Its plan comes here for you to approve."
	}
	sv.tellIdea(it.ID, "taken", ack)
	sv.workIdeas()
	return nil
}

// saveIdea stores it as it stands; sv.mu is held.
func (sv *Server) saveIdea(it *idea) error {
	seq, err := sv.appendLocked(KindIdea, "", it)
	if err != nil {
		return err
	}
	c := *it
	c.Tasks = slices.Clone(it.Tasks)
	if old := sv.ideas[it.ID]; old != nil {
		c.seq = old.seq
	} else {
		c.seq = seq
	}
	sv.ideas[it.ID] = &c
	return nil
}

// changeIdea applies f to idea id when it is in state from, and stores it. ok is false when the idea
// has moved on, so a step that runs twice counts once.
func (sv *Server) changeIdea(id, from string, f func(*idea)) (it idea, ok bool, err error) {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	cur := sv.ideas[id]
	if cur == nil || cur.State != from {
		return idea{}, false, nil
	}
	it = *cur
	it.Tasks = slices.Clone(cur.Tasks)
	f(&it)
	if err := sv.saveIdea(&it); err != nil {
		return idea{}, false, err
	}
	return it, true, nil
}

// tellIdea says s in the idea's thread, once per key; sv.mu is held.
func (sv *Server) tellIdea(id, key, s string) {
	_, _ = sv.appendLocked(KindIdeaNote, "", ideaNote{ID: id, Key: key, Text: s})
}

// tellSpec says in the idea's thread that the spec of one of its issues was written or given up.
func (sv *Server) tellSpec(e events.Event) {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	for _, it := range sv.ideas {
		for _, t := range it.Tasks {
			if !it.isTask(t, e) {
				continue
			}
			said := "The spec of " + t.Key + " was not written: " + line1(e.Detail, 300)
			if e.Kind == "spec_written" {
				said = "The spec of " + t.Key + " is written. Read it there and edit what you like."
				if s, _ := auto.LoadSettings(); len(s.Statuses) > 0 {
					said += " Move it to " + s.Statuses[0] + " to have it built."
				}
			}
			if t.URL != "" {
				said += "\n" + shortLink(t.URL, t.Key)
			}
			sv.tellIdea(it.ID, e.Kind+"|"+t.Key+"|"+e.T.Format(time.RFC3339), said)
			return
		}
	}
}

// isTask reports whether event e is about task t: by its id, or by the Linear issue in e's link when
// the board has it under an id of its own.
func (it *idea) isTask(t ideaTask, e events.Event) bool {
	switch {
	case t.Key == "":
		return false
	case it.Team == "":
		return e.Source == "board" && e.ID == t.Key
	case e.Source == "linear":
		return e.ID == t.Key
	}
	return e.Source == "board" && (e.PR == "linear:"+t.Key || strings.Contains(e.PR+"/", "/issue/"+t.Key+"/"))
}

// tellBuild says in an idea's thread what happened to the build of one of its issues, when a person needs
// to know: a pull request to merge, or what stopped and what to do. mine is true for a task whose pull
// request goes to the idea's own branch, which smithy merges.
func (sv *Server) tellBuild(e events.Event) (mine bool) {
	idea, key, said := e.ID, e.Kind+"|"+e.PR, ""
	const trying = "\nI am trying it out now, and post here what it does."
	switch e.Kind {
	case "idea_merged":
		sv.closeShips(e.ID, e.PR)
		return false
	case "idea_show":
		sv.tellShow(e)
		return false
	case "idea_shipped":
		key += "|" + e.T.Format(time.RFC3339)
		said = "Merged: " + line1(e.Detail, 120) + "\n" + line1(e.PR, 200) + "\nWrite here if you want something changed."
	case "idea_unshipped":
		key += "|" + e.T.Format(time.RFC3339)
		next := "I merge it when that is fixed. Write here to sort it out with me."
		if e.Detail == auto.Untested {
			next = "Write \"merge\" to merge it as it is, or tell me what to change."
		}
		said = "Not merged yet: " + line1(e.Detail, 300) + "\n" + line1(e.PR, 200) + "\n" + next
	case "idea_pr":
		key += "|" + e.T.Format(time.RFC3339)
		said = "Pull request ready: " + line1(e.Detail, 120) + "\n" + line1(e.PR, 200) + trying
	case "idea_closed":
		sv.closeShips(e.ID, e.PR)
		said = "The pull request of " + line1(e.Detail, 120) + " was closed without merging.\n" + line1(e.PR, 200)
	default:
		l, ok := auto.IdeaItem(e.Batch, e.Item)
		if !ok {
			return false
		}
		mine = l.Branch != ""
		sv.tellRun(l, e)
		idea, key = l.Idea, e.Kind+"|"+e.Detail+"|"+e.Batch+"/"+e.Item+"|"+e.PR
		id, waits := l.Issue.ID, ""
		if mine {
			waits = " The rest of that pull request waits for it."
		}
		switch e.Kind + " " + e.Detail {
		case "stage ready":
			if mine || e.PR == "" {
				return mine
			}
			said = "Pull request ready: " + id + " " + line1(l.Issue.Title, 90) + "\n" + line1(e.PR, 200) + trying
		case "stage blocked", "stage failed":
			sv.askBlocked(l, e.Batch, e.Item, e.T)
			return mine
		case "outcome merged":
			sv.closeShips(idea, e.PR)
			return mine
		case "outcome closed":
			sv.closeShips(idea, e.PR)
			said = "The pull request of " + id + " was closed without merging." + waits + "\n" + line1(e.PR, 200)
		default:
			switch e.Kind {
			case "retry_stronger":
				said = id + " is tried once more with a stronger model."
			case "idea_unmerged":
				said = id + " was not merged into " + line1(e.Detail, 100) + "." + waits + " Look at its pull request and merge it there."
				if e.PR != "" {
					said += "\n" + line1(e.PR, 200)
				}
			default:
				return mine
			}
		}
	}
	sv.mu.Lock()
	defer sv.mu.Unlock()
	if sv.ideas[idea] != nil {
		sv.tellIdea(idea, key, said)
	}
	return mine
}

func (sv *Server) applyIdea(e store.Event) {
	it := &idea{}
	switch e.Kind {
	case KindIdea:
		if json.Unmarshal(e.Data, it) != nil || it.ID == "" {
			return
		}
	case KindIntake:
		var p struct {
			ID, Idea, By string
			Tasks        []PlanTask
		}
		if json.Unmarshal(e.Data, &p) != nil || p.ID == "" {
			return
		}
		*it = idea{ID: strings.TrimPrefix(p.ID, "intake:"), State: ideaPlanned, Text: p.Idea, By: p.By}
		for _, t := range p.Tasks {
			it.Tasks = append(it.Tasks, ideaTask{PlanTask: t})
		}
	}
	it.seq = e.Seq
	if old := sv.ideas[it.ID]; old != nil {
		it.seq = old.seq
	}
	sv.ideas[it.ID] = it
}

// ResumeIdeas goes on with every idea a stop or crash left halfway: what was not asked yet is asked,
// what was queued is planned and what was being created is finished.
func (sv *Server) ResumeIdeas() {
	sv.mu.Lock()
	var its []idea
	for _, it := range sv.ideas {
		its = append(its, *it)
	}
	sv.workIdeas()
	sv.mu.Unlock()
	for _, it := range its {
		_ = sv.askIdea(it)
	}
}

// askIdea asks what it waits for a person to say; asking again does nothing.
func (sv *Server) askIdea(it idea) error {
	switch it.State {
	case ideaAsking:
		return sv.Ask(it.askID(), it.questionsText(), nil)
	case ideaPlanned:
		if it.Rev == 0 {
			return sv.Ask(it.planID(), it.planText(), []string{"yes", "no"})
		}
		return sv.askDecision(Decision{ID: it.planID(), Question: it.planText(), Detail: it.planDoc(),
			Options: []string{planApprove, planManual, planCancel}, Other: it.Rev <= MaxChanges})
	case ideaStuck:
		return sv.Ask(it.retryID(), it.stuckText(), []string{tryAgain, stopHere})
	}
	return nil
}

// workIdeas starts the planner and the creator when they have work and are not running; sv.mu is
// held. They are apart, so a yes does not wait for the ideas being planned.
func (sv *Server) workIdeas() {
	ctx := sv.Ctx
	if ctx == nil {
		ctx = context.Background()
	}
	sv.workOn(ctx, ideaQueued, sv.planIdea)
	sv.workOn(ctx, ideaCreating, sv.createIdea)
}

// workOn runs step on the ideas in state, oldest first, until none is left or ctx ends; what ctx
// cuts short stays in its state for the next start. sv.mu is held.
func (sv *Server) workOn(ctx context.Context, state string, step func(context.Context, idea)) {
	next := func() *idea {
		var first *idea
		for _, it := range sv.ideas {
			if (it.State == state || state == ideaQueued && (it.State == ideaPlanned || it.State == ideaDone) && it.Change != "") && (first == nil || it.seq < first.seq) {
				first = it
			}
		}
		return first
	}
	if sv.ideaWork[state] || next() == nil {
		return
	}
	sv.ideaWork[state] = true
	go func() {
		for {
			sv.mu.Lock()
			it := next()
			if it == nil || ctx.Err() != nil {
				delete(sv.ideaWork, state)
				if state == ideaQueued {
					sv.ideaNow = ""
				}
				sv.mu.Unlock()
				return
			}
			c := *it
			if state == ideaQueued {
				sv.ideaNow = c.ID
			}
			sv.mu.Unlock()
			step(ctx, c)
		}
	}()
}

// ideasWorking reports an idea being planned or created.
func (sv *Server) ideasWorking() bool {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	return len(sv.ideaWork) > 0
}

// moveIdea is changeIdea for the workers. A store that cannot be written would hand them the same
// idea for ever, so then it ends in memory only; the next start finds it where it was.
func (sv *Server) moveIdea(id, from string, f func(*idea)) (idea, bool) {
	it, ok, err := sv.changeIdea(id, from, f)
	if err != nil {
		sv.mu.Lock()
		if cur := sv.ideas[id]; cur != nil {
			cur.State = ideaFailed
		}
		sv.mu.Unlock()
		if sv.log != nil {
			sv.log("idea " + id + ": " + err.Error())
		}
	}
	return it, ok
}

// planIdea has it planned and asks its questions or for a yes. The model only proposes: an idea gets
// one round of questions, and a plan must pass check.
func (sv *Server) planIdea(ctx context.Context, it idea) {
	if it.State == ideaDone {
		sv.readShown(ctx, it)
		return
	}
	next, answer, err := sv.plan(ctx, it)
	if ctx.Err() != nil {
		return
	}
	if it.State == ideaPlanned {
		sv.replied(it, next, answer, err)
		return
	}
	got, ok := sv.moveIdea(it.ID, ideaQueued, func(x *idea) {
		if err != nil {
			why := line1(err.Error(), 400)
			if proof.Secret(why) != "" {
				why = "the planner failed"
			}
			x.State, x.Error = ideaFailed, why+"\nTo try again, write #smithy here."
			return
		}
		seq := x.seq
		*x = next
		x.seq = seq
	})
	if ok {
		if err := sv.askIdea(got); err != nil && sv.log != nil {
			sv.log("idea " + it.ID + ": " + err.Error())
		}
	}
}

// plan is it with what the planner made of it: questions, a plan, or for a reply to a plan also an
// answer that leaves the plan alone.
func (sv *Server) plan(ctx context.Context, it idea) (next idea, answer string, err error) {
	dir := it.Project
	if dir != "" {
		if dir, err = cleanDir(dir); err != nil {
			return it, "", fmt.Errorf("the channel's project: %w", err)
		}
	}
	team, err := linear.IntakeTeam(dir)
	if err != nil {
		return it, "", err
	}
	run := sv.Plan
	if run == nil {
		run = AgentPlan
	}
	q := PlanAsk{Idea: it.Text, Questions: it.Questions, Answers: it.Answers, Talk: it.Talk, Earlier: it.Earlier}
	if it.Rev > 0 {
		q.Plan, q.Change = it.planDoc(), it.Change
		q.Built = it.State == ideaDone
		if q.Built {
			_, q.Branch = auto.LastShown(it.ID)
		}
	}
	r, err := run(ctx, dir, q)
	if err != nil {
		return it, "", err
	}
	if q.Built && r.Merge {
		return it, "", errSaysMerge
	}
	if it.Rev > 0 && r.Answer != "" {
		return it, r.Answer, nil
	}
	if len(it.Questions) == 0 && it.Rev == 0 && len(r.Questions) > 0 {
		it.State, it.Questions = ideaAsking, r.Questions[:min(len(r.Questions), MaxQuestions)]
		if s := proof.Secret(strings.Join(it.Questions, "\n")); s != "" {
			return it, "", fmt.Errorf("the planner's questions look like they carry a secret (%s)", s)
		}
		return it, "", nil
	}
	if err := r.check(); err != nil {
		return it, "", err
	}
	sv.planPick(ctx, &it, r.Model)
	have := sv.toolInstalled
	if have == nil {
		have = installed
	}
	it.State, it.Team, it.Tasks, it.Change, it.Rev = ideaPlanned, team, nil, "", max(it.Rev, 1)
	can := sv.toolsInstallable
	if can == nil {
		can = miseWorks
	}
	it.Summary, it.Stack, it.Decisions, it.Packages = r.Summary, r.Stack, r.Decisions, r.Packages
	it.Installs, it.Missing = splitMissing(r.missingTools(have), can())
	for _, t := range r.Tasks {
		it.Tasks = append(it.Tasks, ideaTask{PlanTask: t, UUID: uuid4()})
	}
	return it, "", nil
}

// uuid4 is a random UUID v4, the form Linear takes for an id the client picks.
func uuid4() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	h := hex.EncodeToString(b)
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

// ideaWaits are the pauses between the tries to create an idea's tasks before a person is asked.
var ideaWaits = []time.Duration{2 * time.Second, 10 * time.Second}

// createIdea creates it's tasks, then says so in the thread; when it keeps failing it asks there
// whether to try again, with what exists and what does not.
func (sv *Server) createIdea(ctx context.Context, it idea) {
	waits := sv.ideaWaits
	if waits == nil {
		waits = ideaWaits
	}
	for i := 0; ; i++ {
		err := sv.createTasks(ctx, it.ID)
		if ctx.Err() != nil {
			return
		}
		if err == nil {
			next := it.nextStep()
			sv.moveIdea(it.ID, ideaCreating, func(x *idea) { x.State, x.Error, x.Next = ideaDone, "", next })
			return
		}
		if i >= len(waits) || errors.Is(err, auto.ErrNoAccess) {
			if got, ok := sv.moveIdea(it.ID, ideaCreating, func(x *idea) {
				x.State, x.Error, x.Tries = ideaStuck, line1(err.Error(), 300), x.Tries+1
			}); ok {
				_ = sv.askIdea(got)
			}
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(waits[i]):
		}
	}
}

// maker creates an idea's tasks in one tracker: task gives task i its key and link, and finish does
// what needs all of them.
type maker struct {
	task   func(i int) (key, url string, err error)
	finish func(it idea) error
}

// createTasks creates the tasks of idea id that have no key yet, in order, storing each one's key as
// it gets it. The first failure ends it. smithy auto knows the idea before its first issue exists and
// starts none of them until all are there.
func (sv *Server) createTasks(ctx context.Context, id string) error {
	now := func() idea {
		sv.mu.Lock()
		defer sv.mu.Unlock()
		it := *sv.ideas[id]
		it.Tasks = slices.Clone(it.Tasks)
		return it
	}
	it := now()
	install := sv.installTool
	if install == nil {
		install = installTool
	}
	for _, t := range it.Installs {
		if err := install(ctx, t); err != nil {
			return err
		}
	}
	open := sv.boardMaker
	if it.Team != "" {
		open = linearMaker
		if it.Rev > 0 {
			if err := auto.RecordIdea(it.record(false)); err != nil {
				return err
			}
		}
	}
	m, err := open(it)
	if err != nil {
		return err
	}
	for i := range it.Tasks {
		if it.Tasks[i].Key != "" {
			continue
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		key, link, err := m.task(i)
		if err != nil {
			return err
		}
		if _, ok, err := sv.changeIdea(id, ideaCreating, func(x *idea) { x.Tasks[i].Key, x.Tasks[i].URL = key, link }); err != nil || !ok {
			return errors.Join(err, ctx.Err())
		}
	}
	if it = now(); it.Rev == 0 {
		return nil
	}
	if err := m.finish(it); err != nil {
		return err
	}
	return auto.RecordIdea(it.record(true))
}

// record is the idea as smithy auto keeps it. Approved tasks that share a pull request share a branch;
// one that is alone in its pull request, or that a person approves by itself, opens its own.
func (it *idea) record(ready bool) auto.Idea {
	out := auto.Idea{ID: it.ID, Title: text.Clip(text.FirstLine(text.Clean(it.Text)), 80), Ready: ready, Packages: it.Packages, Pick: it.Pick}
	source := "board"
	if it.Team != "" {
		source = "linear"
	}
	in := map[int]int{} // tasks per pull request
	for _, t := range it.Tasks {
		in[t.PR]++
	}
	at := map[int]int{}
	stem := auto.IdeaBranch + cmp.Or(text.Cut(names.Slug(out.Title), 40), "plan") + "-" + it.ID[max(len(it.ID)-4, 0):]
	if it.Onto != "" && !it.Manual {
		in, stem = map[int]int{1: 2}, auto.IdeaBranch+"change-"+it.ID[max(len(it.ID)-8, 0):]
	}
	for _, t := range it.Tasks {
		if it.Onto != "" {
			t.PR = 1 // all of it goes into the pull request it changes
		}
		x := auto.IdeaIssue{Source: source, Key: it.trackerKey(t), ID: t.Key, Title: t.Title, URL: shortLink(t.URL, t.Key), PR: -1}
		if !it.Manual && in[t.PR] > 1 {
			if _, ok := at[t.PR]; !ok {
				at[t.PR] = len(out.PRs)
				branch := stem
				if len(in) > 1 {
					branch += "-" + strconv.Itoa(t.PR)
				}
				out.PRs = append(out.PRs, auto.IdeaPR{Branch: branch, From: it.OntoBranch, Update: it.Onto})
			}
			x.PR = at[t.PR]
		}
		for _, n := range t.After {
			x.After = append(x.After, auto.Blocker{Key: it.trackerKey(it.Tasks[n-1]), ID: it.Tasks[n-1].Key})
		}
		out.Issues = append(out.Issues, x)
	}
	return out
}

// trackerKey is the stable key smithy auto knows task t by.
func (it *idea) trackerKey(t ideaTask) string {
	if it.Team != "" {
		return t.UUID
	}
	return strings.TrimPrefix(t.Key, "B-")
}

func linearMaker(it idea) (maker, error) {
	p := linear.Place{Avoid: stepStatuses(it.Project), Projects: splitList(config.GetIn(it.Project, "linear.project", ""))}
	if it.Rev > 0 && !it.Manual {
		if s, _ := auto.LoadSettings(); len(s.Statuses) > 0 {
			p.Approved = s.Statuses[0]
		} else {
			p.Label = s.Label
		}
	}
	in, err := linear.OpenIntake(it.Team, p)
	if err != nil {
		return maker{}, err
	}
	return maker{task: func(i int) (string, string, error) {
		t := it.Tasks[i]
		return in.Create(linear.NewIssue{ID: t.UUID, Title: t.Title, Body: it.body(i)})
	}, finish: func(it idea) error {
		after := map[string][]string{}
		for _, t := range it.Tasks {
			for _, n := range t.After {
				after[t.UUID] = append(after[t.UUID], it.Tasks[n-1].UUID)
			}
		}
		if len(after) == 0 {
			return nil
		}
		return in.Block(after)
	}}, nil
}

// stepStatuses are the statuses that could build an issue of an idea planned in dir or belong to the
// spec step: the ones set for its project and the ones set for this daemon.
func stepStatuses(dir string) []string {
	var out []string
	for _, k := range []string{"auto.statuses", "auto.spec_statuses", "auto.spec_review_status"} {
		out = append(append(out, splitList(config.GetIn(dir, k, ""))...), splitList(config.Get(k, ""))...)
	}
	return out
}

// nextStep is what a person has to do for the created issues to be built, "" for nothing: what stops
// smithy auto or, for issues that wait, how to approve one.
func (it *idea) nextStep() string {
	if it.Rev == 0 || it.Manual {
		s, _ := auto.LoadSettings() // the names are read even when another setting is wrong
		switch {
		case it.Team == "":
			return "To build one, remove its label " + board.IntakeLabel + " and give it the label " + s.Label + "."
		case len(s.Statuses) > 0:
			return "To build one, move it to " + s.Statuses[0] + "."
		}
		return "To build one, add the label " + s.Label + "."
	}
	return it.autoOff()
}

// autoOff is what keeps smithy auto from building the idea's issues, "" when nothing does.
func (it *idea) autoOff() string {
	s, err := auto.LoadSettings()
	source := "board"
	if it.Team != "" && !(slices.Contains(s.Sources, "board") && board.LinearSync()) {
		source = "linear"
	}
	switch {
	case err != nil:
		return "Not building: " + line1(err.Error(), 200)
	case !auto.Enabled():
		return "Auto mode is off: smithy auto on"
	case s.Paused:
		return "Auto mode is paused: smithy config set auto.paused false"
	case !slices.Contains(s.Sources, source):
		return "Auto mode does not read " + source + ": smithy config set auto.sources " + strings.Join(append(s.Sources, source), ",")
	case it.Team == "":
		return ""
	case !slices.ContainsFunc(splitList(config.Get("linear.team", "")), func(t string) bool { return strings.EqualFold(t, it.Team) }):
		return "Auto mode does not read team " + it.Team + ": add it to linear.team"
	}
	for _, k := range []string{"linear.cycle", "linear.milestone", "linear.initiative"} {
		if config.Get(k, "") != "" {
			return "Auto mode reads only the issues " + k + " names: add these to it"
		}
	}
	return ""
}

// boardMaker adds to the board; a mark in the body finds a task added just before a crash. An approved
// task waits with IntakeLabel like any other until all of them exist.
func (sv *Server) boardMaker(it idea) (maker, error) {
	bd := board.New(sv.st)
	have, err := bd.List("")
	if err != nil {
		return maker{}, err
	}
	ids := make([]int64, len(it.Tasks))
	for i, t := range it.Tasks {
		ids[i], _ = board.ParseID(t.Key)
	}
	return maker{task: func(i int) (string, string, error) {
		mark := "[intake:" + it.ID + "#" + strconv.Itoa(i+1) + "]"
		if j := slices.IndexFunc(have, func(x board.Task) bool { return strings.Contains(x.Body, mark) }); j >= 0 {
			ids[i] = have[j].ID
			return "B-" + strconv.FormatInt(ids[i], 10), "", nil
		}
		t := board.Task{Title: it.Tasks[i].Title, Body: it.body(i) + "\n\n" + mark, Labels: []string{board.IntakeLabel}}
		for _, n := range it.Tasks[i].After {
			t.BlockedBy = append(t.BlockedBy, ids[n-1])
		}
		id, err := bd.Add(t)
		ids[i] = id
		return "B-" + strconv.FormatInt(id, 10), "", err
	}, finish: func(it idea) error {
		if it.Manual {
			return nil
		}
		if err := auto.RecordIdea(it.record(false)); err != nil {
			return err
		}
		s, _ := auto.LoadSettings()
		for _, id := range ids {
			if err := bd.Set(id, map[string]string{"labels": s.Label}); err != nil {
				return err
			}
		}
		return nil
	}}, nil
}

// author is who had the idea as people read it: their name, or the app it came from.
func (it *idea) author() string {
	if app := connect.AppName(it.Source); app != "" {
		return cmp.Or(it.Name, "someone") + " on " + app
	}
	return cmp.Or(it.Name, text.Clean(it.By), it.Source, "someone")
}

// body is task i's description: the plan's, then where the idea came from, quoted.
func (it *idea) body(i int) string {
	from := "From an idea by " + it.author()
	if it.URL != "" {
		from += ": [original message](" + it.URL + ")"
	}
	said := it.Text
	if it.Answers != "" {
		said += "\n\n" + it.Answers
	}
	var quote []string
	for _, l := range strings.Split(said, "\n") {
		quote = append(quote, strings.TrimRight("> "+text.Clean(l), " "))
	}
	return strings.TrimSpace(it.Tasks[i].Body + "\n\n" + from + "\n\n" + strings.Join(quote, "\n"))
}

// planAnswer is the option a person's words name, "" for a change to the plan. yes and no are also the
// options of a plan from before v0.33, where yes meant issues that wait.
func planAnswer(said string) string {
	switch strings.ToLower(strings.TrimRight(strings.TrimSpace(said), ".! ")) {
	case "approve", "yes":
		return planApprove
	case "manual":
		return planManual
	case "cancel", "no":
		return planCancel
	}
	return ""
}

// RouteIntake returns a Route that takes an idea's answers, what to do with its plan and whether to try
// again, and passes every other decision to next (nil: none).
func (sv *Server) RouteIntake(next func(Decision, Outcome) error) func(Decision, Outcome) error {
	return func(d Decision, o Outcome) error {
		id := ideaOf(d.ID)
		if strings.HasPrefix(d.ID, "model:") {
			sv.answerModel(d, o)
			return nil
		}
		if id == "" {
			if next == nil {
				return nil
			}
			return next(d, o)
		}
		if _, _, ok := shipOf(d.ID); ok {
			sv.answerShip(d, o)
			return nil
		}
		if _, ok := blockedOf(d.ID); ok {
			sv.answerBlocked(d, o)
			return nil
		}
		sv.mu.Lock()
		it := sv.ideas[id]
		var from string
		if it != nil {
			from = map[string]string{it.askID(): ideaAsking, it.planID(): ideaPlanned, it.retryID(): ideaStuck}[d.ID]
		}
		sv.mu.Unlock()
		if it == nil {
			return fmt.Errorf("idea %s not found", id)
		}
		stopped := false
		got, ok, err := sv.changeIdea(id, from, func(x *idea) {
			switch {
			case from == ideaAsking:
				x.State, x.Answers = ideaQueued, text.Cut(strings.TrimSpace(o.Answer), 4000)
				if r := proof.Secret(x.Answers); r != "" {
					x.State, x.Answers = ideaFailed, ""
					x.Error = "The answer looks like it carries a secret (" + r + "), so this idea was dropped. Delete it, and write the idea in the channel again without it."
				}
			case from == ideaStuck && is(o.Answer, tryAgain):
				x.State = ideaCreating
			case from == ideaStuck:
				x.State, stopped = ideaDropped, x.Rev > 0
			case planAnswer(o.Answer) == planCancel:
				x.State = ideaDropped
			case planAnswer(o.Answer) != "":
				x.State, x.Manual = ideaCreating, x.Rev == 0 || planAnswer(o.Answer) == planManual
			default:
				x.State = ideaDropped // no option of that plan: Answer takes no other text
			}
		})
		if err != nil || !ok {
			return err
		}
		if stopped {
			if err := auto.StopIdea(id); err != nil {
				return err
			}
			if made, _ := got.made(); len(made) > 0 {
				sv.mu.Lock()
				sv.tellIdea(id, "stopped-"+strconv.Itoa(got.Rev), "Stopped. These were created and will not be built:\n"+strings.Join(made, "\n"))
				sv.mu.Unlock()
			}
		}
		sv.mu.Lock()
		sv.workIdeas()
		sv.mu.Unlock()
		return nil
	}
}

// ideaInput is a message in an idea's thread: it answers the open questions, answers the plan, asks
// about it or changes it, or adds to an idea that still waits for the planner. Once there is nothing
// of that to answer, a session answers it (talk).
func (sv *Server) ideaInput(id, said, by string) error {
	if said = strings.TrimSpace(said); said == "" {
		return nil
	}
	sv.mu.Lock()
	it := sv.ideas[id]
	if it == nil {
		sv.mu.Unlock()
		return errors.New("smithy no longer knows this idea; write it in the channel again")
	}
	word := strings.ToLower(strings.TrimRight(said, ".! "))
	answer, hint, talk := "", "", false
	switch it.State {
	case ideaAsking:
		answer = it.askID()
	case ideaPlanned:
		switch opt := planAnswer(said); {
		case it.Rev == 0 && (word == "yes" || word == "no"):
			answer, said = it.planID(), word
		case it.Rev == 0:
			hint = "Answer yes or no to the plan above. To change it, say no and write the idea in the channel again."
		case opt != "":
			answer, said = it.planID(), opt
		case it.Rev > MaxChanges:
			talk = true
		default:
			err := sv.replyLocked(it, said)
			sv.mu.Unlock()
			return err
		}
	case ideaStuck:
		answer, talk = it.retryID(), !is(said, tryAgain) && !is(said, stopHere)
		if d := sv.decisions[answer]; d != nil && !talk { // as its options spell it
			for _, o := range d.Options {
				if is(said, o) {
					said = o
				}
			}
		}
	case ideaQueued:
		if more := it.Text + "\n" + said; sv.ideaNow != id && it.Answers == "" && len([]rune(more)) <= 2000 && proof.Secret(more) == "" {
			c := *it
			c.Text = more
			err := sv.saveIdea(&c)
			sv.mu.Unlock()
			return err
		}
		hint = "The plan is already being written, so this message is not in it. When the plan is here, reply to change it."
	case ideaDone:
		sv.mu.Unlock()
		return sv.builtInput(id, said, by)
	default:
		talk = true
	}
	if talk {
		sv.mu.Unlock()
		return sv.talk(id, said, by)
	}
	if answer == "" {
		sv.tellIdea(id, "hint-"+it.State+strconv.Itoa(it.Tries+it.Rev), hint)
		sv.mu.Unlock()
		return nil
	}
	sv.mu.Unlock()
	_, err := sv.Answer(answer, said, by)
	return err
}

// ideaSpace is about how long a plan's message gets. Discord cuts a message at 2000 with its escapes,
// and a yes must never cover a task the message does not show.
const ideaSpace = 1500

func (it *idea) questionsText() string {
	ls := []string{"Before I plan it:"}
	for i, q := range it.Questions {
		ls = append(ls, strconv.Itoa(i+1)+". "+q)
	}
	return strings.Join(ls, "\n")
}

// planText is the plan as a chat message: what decides a yes, short enough to read whole. planDoc has
// the rest. The first line is its title.
func (it *idea) planText() string {
	n := len(it.Tasks)
	wide, long := 90, 400 // of a task's title and of the summary
	if n > 6 {
		wide, long = 60, 250
	}
	head := []string{"Plan: " + text.Clip(text.Clean(it.Text), 120)}
	if it.Summary != "" {
		head = append(head, text.Clip(it.Summary, long))
	}
	tail := []string{"", "Tasks"}
	for i, t := range it.Tasks {
		tail = append(tail, strconv.Itoa(i+1)+". "+text.Clip(t.Title, wide))
	}
	if it.Rev == 0 {
		noun := "issues in Linear team " + it.Team
		if it.Team == "" {
			noun = "tasks on the board"
		}
		return strings.Join(append(append(head, tail...), "Create these "+noun+"?"), "\n")
	}
	tail = append(tail, it.pullRequests())
	if w := it.buildsWith(); w != "" {
		tail = append(tail, w)
	}
	if len(it.Packages) > 0 {
		tail = append(tail, "Adds packages: "+strings.Join(it.Packages, ", "))
	}
	if len(it.Installs) > 0 {
		tail = append(tail, "Installs on this machine: "+strings.Join(it.Installs, ", "))
	}
	if len(it.Missing) > 0 {
		tail = append(tail, "Missing on this machine: "+strings.Join(it.Missing, ", "))
	}
	if it.Rev > MaxChanges {
		tail = append(tail, "This plan was changed "+strconv.Itoa(MaxChanges)+" times, which is the limit.")
	}
	tail = append(tail, "", "Build this?")
	ds := it.decisions()
	if len(ds) == 0 {
		return strings.Join(append(head, tail...), "\n")
	}
	shown := ds[:min(len(ds), 5)]
	room := ideaSpace - len([]rune(strings.Join(append(slices.Clone(head), tail...), "\n"))) - 40
	each := max(min(room/len(shown)-3, 160), 40)
	head = append(head, "", "Decisions")
	for _, d := range shown {
		head = append(head, "- "+text.Clip(d, each))
	}
	if more := len(ds) - len(shown); more > 0 {
		head = append(head, "+"+strconv.Itoa(more)+" more in the plan")
	}
	return strings.Join(append(head, tail...), "\n")
}

// decisions are what the planner decided, the stack first.
func (it *idea) decisions() []string {
	if it.Stack == "" {
		return it.Decisions
	}
	return append([]string{"Stack: " + it.Stack}, it.Decisions...)
}

// pullRequests says how the tasks are split: "3 pull requests: 1-2, 3-5, 6".
func (it *idea) pullRequests() string {
	var parts []string
	for i := 0; i < len(it.Tasks); {
		j := i
		for j+1 < len(it.Tasks) && it.Tasks[j+1].PR == it.Tasks[i].PR {
			j++
		}
		part := strconv.Itoa(i + 1)
		if j > i {
			part += "-" + strconv.Itoa(j+1)
		}
		parts, i = append(parts, part), j+1
	}
	if len(parts) == 1 {
		return "1 pull request"
	}
	return strconv.Itoa(len(parts)) + " pull requests: " + strings.Join(parts, ", ")
}

// planDoc is the whole plan in Markdown, every spec included: what a yes covers.
func (it *idea) planDoc() string {
	ls := []string{"# Plan: " + text.Clip(text.Clean(it.Text), 200), "", it.Summary}
	if ds := it.decisions(); len(ds) > 0 {
		ls = append(ls, "", "## Decisions", "")
		for _, d := range ds {
			ls = append(ls, "- "+d)
		}
	}
	ls = append(ls, "", "## Tasks", "", it.pullRequests()+".")
	if w := it.buildsWith(); w != "" {
		ls = append(ls, "", w)
	}
	if len(it.Packages) > 0 {
		ls = append(ls, "", "Adds packages: "+strings.Join(it.Packages, ", ")+".")
	}
	if len(it.Installs) > 0 {
		ls = append(ls, "", "Installs on this machine: "+strings.Join(it.Installs, ", ")+".")
	}
	if len(it.Missing) > 0 {
		ls = append(ls, "", "Missing on this machine: "+strings.Join(it.Missing, ", ")+".")
	}
	for i, t := range it.Tasks {
		ls = append(ls, "", "## "+strconv.Itoa(i+1)+". "+t.Title, "")
		if len(t.After) > 0 {
			var after []string
			for _, n := range t.After {
				after = append(after, strconv.Itoa(n))
			}
			ls = append(ls, "Built after task "+strings.Join(after, ", ")+".", "")
		}
		ls = append(ls, strings.TrimSpace(t.Body))
	}
	return strings.Join(ls, "\n") + "\n"
}

func (it *idea) noun() string {
	if it.Team == "" {
		return "task"
	}
	return "issue"
}

// made lists the created tasks, each with its link, and the titles of the others.
func (it *idea) made() (made, left []string) {
	for _, t := range it.Tasks {
		if t.Key == "" {
			left = append(left, "- "+text.Clip(t.Title, 60))
			continue
		}
		l := t.Key + " · " + text.Clip(t.Title, 60)
		if t.URL != "" {
			l += " · " + shortLink(t.URL, t.Key)
		}
		made = append(made, l)
	}
	return made, left
}

// shortLink cuts the title Linear puts after an issue's identifier; the link works without it.
func shortLink(link, key string) string {
	if i := strings.Index(link, "/"+key+"/"); i >= 0 {
		return link[:i+1+len(key)]
	}
	return link
}

func (it *idea) stuckText() string {
	made, left := it.made()
	var ls []string
	if len(made) > 0 {
		ls = append(append(ls, "Created:"), made...)
	}
	ls = append(append(ls, "Not created:"), left...)
	return strings.Join(append(ls, "Reason: "+it.Error, "Try again? What was created stays as it is."), "\n")
}

// ideaNoteOf is an idea's end, or a word on the way, as a note for its thread.
func ideaNoteOf(e store.Event) (connect.Note, bool) {
	if e.Kind == KindIdeaNote {
		var n ideaNote
		if json.Unmarshal(e.Data, &n) != nil {
			return connect.Note{}, false
		}
		return connect.Note{Key: "idea|" + n.ID + "|" + n.Key, Kind: connect.KindIdeaNote, Session: n.ID, Text: n.Text, Media: shownFiles(n.Show)}, true
	}
	var it idea
	if json.Unmarshal(e.Data, &it) != nil {
		return connect.Note{}, false
	}
	n := connect.Note{Key: "idea|" + it.ID + "|" + it.State, Kind: connect.KindIdea, Session: it.ID}
	switch it.State {
	case ideaFailed:
		n.Title, n.Text = "Idea not planned", it.Error
	case ideaDone:
		made, _ := it.made()
		n.Title = text.Plural(len(it.Tasks), it.noun(), it.noun()+"s") + " created"
		if it.Next != "" {
			made = append(made, it.Next)
		}
		n.Text = strings.Join(made, "\n")
	default:
		return connect.Note{}, false
	}
	return n, true
}

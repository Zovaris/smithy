package daemon

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
	"github.com/Zovaris/smithy/apps/cli/internal/work/board"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
	"github.com/Zovaris/smithy/apps/cli/internal/work/linear"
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

// MaxIdeas is how many ideas wait for the planner; past it an idea is refused, in its thread.
const MaxIdeas = 20

// What an idea waits for: the planner, answers, a yes, its tasks to be created, or a person after
// that failed. The last three states are ends.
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
	ID        string     `json:"id"`
	State     string     `json:"state"`
	Source    string     `json:"source,omitempty"`
	By        string     `json:"by,omitempty"`
	Text      string     `json:"text"`
	URL       string     `json:"url,omitempty"`
	Project   string     `json:"project,omitempty"`
	Questions []string   `json:"questions,omitempty"`
	Answers   string     `json:"answers,omitempty"`
	Tasks     []ideaTask `json:"tasks,omitempty"`
	// Team is the Linear team the plan named; "" is the board. It is fixed with the plan, so a yes
	// creates what was asked and a failing Linear never falls back to a second task on the board.
	Team  string `json:"team,omitempty"`
	Tries int    `json:"tries,omitempty"` // how often creating failed and a person was asked
	Error string `json:"error,omitempty"`

	seq int64 // the event that brought it: ideas are planned in this order
}

// ideaNote is one KindIdeaNote event; Key keeps it from being said twice.
type ideaNote struct {
	ID   string `json:"id"`
	Key  string `json:"key"`
	Text string `json:"text"`
}

// Decision ids of an idea: its questions take a free answer (FreeAnswer), its plan a yes or no, and
// each failed creation asks anew.
func (it *idea) askID() string   { return "ask:" + it.ID }
func (it *idea) planID() string  { return "intake:" + it.ID }
func (it *idea) retryID() string { return it.planID() + "/retry-" + strconv.Itoa(it.Tries) }

const (
	tryAgain = "try again"
	stopHere = "stop"
)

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
	it := &idea{ID: q.ID, State: ideaQueued, Source: line1(q.Source, 40), By: line1(q.By, 120), Text: text.Cut(strings.TrimSpace(q.Text), 2000), Project: q.Project}
	if !ideaIDRe.MatchString(it.ID) {
		b := make([]byte, 8)
		_, _ = rand.Read(b)
		it.ID = connect.IdeaPrefix + hex.EncodeToString(b)
	}
	if u, err := url.Parse(q.URL); err == nil && u.Scheme == "https" && u.Host != "" && len(q.URL) <= 500 && !strings.ContainsAny(q.URL, " <>()") {
		it.URL = q.URL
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
	ack := "Planning this idea. The plan comes here, and nothing is created without your yes."
	if waiting > 0 {
		ack = text.Plural(waiting, "idea is", "ideas are") + " ahead of this one. Its plan comes here, and nothing is created without your yes."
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
		return sv.Ask(it.planID(), it.planText(), []string{"yes", "no"})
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
			if it.State == state && (first == nil || it.seq < first.seq) {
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
// one round of questions, and a plan needs a task and no secret.
func (sv *Server) planIdea(ctx context.Context, it idea) {
	next, err := sv.plan(ctx, it)
	if ctx.Err() != nil {
		return
	}
	got, ok := sv.moveIdea(it.ID, ideaQueued, func(x *idea) {
		if err != nil {
			why := line1(err.Error(), 400)
			if proof.Secret(why) != "" {
				why = "the planner failed"
			}
			x.State, x.Error = ideaFailed, why+"\nTo try again, write it in the channel as a new message."
			return
		}
		x.State, x.Questions, x.Tasks, x.Team = next.State, next.Questions, next.Tasks, next.Team
	})
	if ok {
		if err := sv.askIdea(got); err != nil && sv.log != nil {
			sv.log("idea " + it.ID + ": " + err.Error())
		}
	}
}

func (sv *Server) plan(ctx context.Context, it idea) (idea, error) {
	dir := it.Project
	if dir != "" {
		var err error
		if dir, err = cleanDir(dir); err != nil {
			return it, fmt.Errorf("the channel's project: %w", err)
		}
	}
	team, err := linear.IntakeTeam(dir)
	if err != nil {
		return it, err
	}
	run := sv.Plan
	if run == nil {
		run = AgentPlan
	}
	r, err := run(ctx, dir, PlanAsk{Idea: it.Text, Questions: it.Questions, Answers: it.Answers})
	if err != nil {
		return it, err
	}
	if len(it.Questions) == 0 && len(r.Questions) > 0 {
		it.State, it.Questions = ideaAsking, r.Questions[:min(len(r.Questions), MaxQuestions)]
		if s := proof.Secret(strings.Join(it.Questions, "\n")); s != "" {
			return it, fmt.Errorf("the planner's questions look like they carry a secret (%s)", s)
		}
		return it, nil
	}
	if len(r.Tasks) == 0 {
		return it, errors.New("the planner found no tasks in it; say what to build and how to tell it works")
	}
	it.State, it.Team, it.Tasks = ideaPlanned, team, nil
	for i, t := range r.Tasks[:min(len(r.Tasks), MaxPlanTasks)] {
		if s := proof.Secret(t.Title + "\n" + t.Body); s != "" {
			return it, fmt.Errorf("planned task %d looks like it carries a secret (%s), so the plan was dropped", i+1, s)
		}
		it.Tasks = append(it.Tasks, ideaTask{PlanTask: t, UUID: uuid4()})
	}
	return it, nil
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
			sv.moveIdea(it.ID, ideaCreating, func(x *idea) { x.State, x.Error = ideaDone, "" })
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

// createTasks creates the tasks of idea id that have no key yet, in order, storing each one's key as
// it gets it. The first failure ends it.
func (sv *Server) createTasks(ctx context.Context, id string) error {
	sv.mu.Lock()
	it := *sv.ideas[id]
	it.Tasks = slices.Clone(it.Tasks)
	sv.mu.Unlock()
	add := sv.boardAdder
	if it.Team != "" {
		add = linearAdder
	}
	var create func(i int) (key, url string, err error)
	for i := range it.Tasks {
		if it.Tasks[i].Key != "" {
			continue
		}
		var err error
		if create == nil {
			if create, err = add(it); err != nil {
				return err
			}
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		key, link, err := create(i)
		if err != nil {
			return err
		}
		if _, ok, err := sv.changeIdea(id, ideaCreating, func(x *idea) { x.Tasks[i].Key, x.Tasks[i].URL = key, link }); err != nil || !ok {
			return errors.Join(err, ctx.Err())
		}
	}
	return nil
}

func linearAdder(it idea) (func(int) (string, string, error), error) {
	in, err := linear.OpenIntake(it.Team, stepStatuses(it.Project), splitList(config.GetIn(it.Project, "linear.project", "")))
	if err != nil {
		return nil, err
	}
	return func(i int) (string, string, error) {
		t := it.Tasks[i]
		return in.Create(linear.NewIssue{ID: t.UUID, Title: t.Title, Body: it.body(i)})
	}, nil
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

// nextStep says how a person has smithy auto build a created issue, by the settings its loop runs with.
func (it *idea) nextStep() string {
	s, _ := auto.LoadSettings() // the names are read even when another setting is wrong
	local, build := it.Team == "", ""
	switch {
	case local && len(s.SpecStatuses) == 0: // a local task has no status then
		build = "remove its label " + board.IntakeLabel
		if s.Mode != "all" {
			build += " and give it the label " + s.Label
		}
	case len(s.Statuses) > 0:
		build = "move one to " + s.Statuses[0]
	}
	if len(s.SpecStatuses) > 0 {
		to := s.SpecStatuses[0]
		spec := "move one to " + to + " and smithy auto writes its spec"
		if local {
			spec = "give one the status " + to + " (smithy board set <id> --status) and smithy auto writes its spec"
		}
		if build != "" {
			spec += "; then to " + s.Statuses[0] + " to have it built"
		}
		return spec + "."
	}
	if !local {
		label := "add the label " + s.Label
		if build != "" {
			label = build + " or " + label
		}
		build = label
	}
	return "to have smithy auto build one, " + build + "."
}

// boardAdder adds to the board; a mark in the body finds a task added just before a crash.
func (sv *Server) boardAdder(it idea) (func(int) (string, string, error), error) {
	bd := board.New(sv.st)
	have, err := bd.List("")
	if err != nil {
		return nil, err
	}
	return func(i int) (string, string, error) {
		mark := "[" + it.planID() + "#" + strconv.Itoa(i+1) + "]"
		if j := slices.IndexFunc(have, func(x board.Task) bool { return strings.Contains(x.Body, mark) }); j >= 0 {
			return "B-" + strconv.FormatInt(have[j].ID, 10), "", nil
		}
		id, err := bd.Add(board.Task{Title: it.Tasks[i].Title, Body: it.body(i) + "\n\n" + mark, Labels: []string{board.IntakeLabel}})
		return "B-" + strconv.FormatInt(id, 10), "", err
	}, nil
}

// body is task i's description: the plan's, then where the idea came from, quoted.
func (it *idea) body(i int) string {
	from := "From an idea by " + cmp.Or(text.Clean(it.By), it.Source, "someone")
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

// RouteIntake returns a Route that takes an idea's answers, its yes or no and whether to try again,
// and passes every other decision to next (nil: none).
func (sv *Server) RouteIntake(next func(Decision, Outcome) error) func(Decision, Outcome) error {
	return func(d Decision, o Outcome) error {
		id := ideaOf(d.ID)
		if id == "" {
			if next == nil {
				return nil
			}
			return next(d, o)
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
		if _, _, err := sv.changeIdea(id, from, func(x *idea) {
			switch {
			case from == ideaAsking:
				x.State, x.Answers = ideaQueued, text.Cut(strings.TrimSpace(o.Answer), 4000)
				if r := proof.Secret(x.Answers); r != "" {
					x.State, x.Answers = ideaFailed, ""
					x.Error = "The answer looks like it carries a secret (" + r + "), so this idea was dropped. Delete it, and write the idea in the channel again without it."
				}
			case o.Answer == "yes" || o.Answer == tryAgain:
				x.State = ideaCreating
			default:
				x.State = ideaDropped
			}
		}); err != nil {
			return err
		}
		sv.mu.Lock()
		defer sv.mu.Unlock()
		sv.workIdeas()
		return nil
	}
}

// ideaInput is a reply in an idea's thread: it answers the open questions, says yes or no to the
// plan, or adds to an idea that still waits for the planner. Anything else gets one hint per step.
func (sv *Server) ideaInput(id, said, by string) error {
	if said = strings.TrimSpace(said); said == "" {
		return nil
	}
	sv.mu.Lock()
	it := sv.ideas[id]
	if it == nil {
		sv.mu.Unlock()
		return fmt.Errorf("idea %s not found", id)
	}
	word := strings.ToLower(strings.TrimRight(said, ".! "))
	answer, hint := "", ""
	switch it.State {
	case ideaAsking:
		answer = it.askID()
	case ideaPlanned:
		if word == "yes" || word == "no" {
			answer, said = it.planID(), word
		} else {
			hint = "Answer yes or no to the plan above. To change it, say no and write the idea in the channel again."
		}
	case ideaStuck:
		if word == tryAgain || word == stopHere {
			answer, said = it.retryID(), word
		} else {
			hint = "Answer try again or stop to the question above."
		}
	case ideaQueued:
		if more := it.Text + "\n" + said; sv.ideaNow != id && it.Answers == "" && len([]rune(more)) <= 2000 && proof.Secret(more) == "" {
			c := *it
			c.Text = more
			err := sv.saveIdea(&c)
			sv.mu.Unlock()
			return err
		}
		hint = "The planner has this idea already and does not read this message."
	case ideaCreating:
		hint = "The issues are being created and this message is not read."
	default:
		hint = "This idea is closed. For another one, write a new message in the channel."
	}
	if answer == "" {
		sv.tellIdea(id, "hint-"+it.State+strconv.Itoa(it.Tries), hint)
		sv.mu.Unlock()
		return nil
	}
	sv.mu.Unlock()
	_, err := sv.Answer(answer, said, by)
	return err
}

// ideaSpace is the most characters of a question about an idea. Discord cuts a message at 2000 with
// its escapes, and a yes must never cover a task the message does not show.
const ideaSpace = 1500

func (it *idea) questionsText() string {
	ls := []string{"Before I plan it:"}
	for i, q := range it.Questions {
		ls = append(ls, strconv.Itoa(i+1)+". "+q)
	}
	return strings.Join(ls, "\n")
}

func (it *idea) planText() string {
	n := len(it.Tasks)
	head := "Plan for: " + text.Clip(text.Clean(it.Text), 160)
	end := "Add " + these(n, "task") + " to the board?"
	if it.Team != "" {
		end = "Create " + these(n, "issue") + " in Linear team " + it.Team + "?"
	}
	end += " Nothing starts by itself: " + it.nextStep()
	used := len([]rune(head)) + len([]rune(end)) + 2
	titles := make([]string, n)
	for i, t := range it.Tasks {
		titles[i] = strconv.Itoa(i+1) + ". " + text.Clip(t.Title, 90)
		used += len([]rune(titles[i])) + 1
	}
	each := min((ideaSpace-used)/max(n, 1)-4, 300)
	ls := []string{head}
	for i, t := range it.Tasks {
		ls = append(ls, titles[i])
		if t.Body != "" && each >= 40 {
			ls = append(ls, "   "+text.Clip(t.Body, each))
		}
	}
	return strings.Join(append(ls, end), "\n")
}

func these(n int, noun string) string {
	if n == 1 {
		return "this " + noun
	}
	return "these " + strconv.Itoa(n) + " " + noun + "s"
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
		made = append(made, t.Key+" · "+text.Clip(t.Title, 60))
		if t.URL != "" {
			made = append(made, shortLink(t.URL, t.Key))
		}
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
	return strings.Join(append(ls, "Reason: "+it.Error, "Try again? What exists is not created twice."), "\n")
}

// ideaNoteOf is an idea's end, or a word on the way, as a note for its thread.
func ideaNoteOf(e store.Event) (connect.Note, bool) {
	if e.Kind == KindIdeaNote {
		var n ideaNote
		if json.Unmarshal(e.Data, &n) != nil {
			return connect.Note{}, false
		}
		return connect.Note{Key: "idea|" + n.ID + "|" + n.Key, Kind: connect.KindIdeaNote, Session: n.ID, Text: n.Text}, true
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
		if n.Text = strings.Join(made, "\n"); len(it.Tasks) == 1 && len(made) == 2 {
			n.Text, n.URL = made[0], made[1]
		}
	default:
		return connect.Note{}, false
	}
	return n, true
}

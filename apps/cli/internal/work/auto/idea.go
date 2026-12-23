package auto

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
)

// IdeaBranch starts the name of every branch that collects the tasks of one pull request of an idea.
const IdeaBranch = "idea/"

// Idea is a chat idea whose issues smithy made with a person's yes. It keeps what an issue alone does
// not say: which ones must be merged before another starts, and which of them share a pull request.
type Idea struct {
	ID     string      `json:"id"`
	Title  string      `json:"title"`
	Ready  bool        `json:"ready"` // every issue and relation exists; until then none of them starts
	PRs    []IdeaPR    `json:"prs,omitempty"`
	Issues []IdeaIssue `json:"issues"`
	// At is when it was approved, in a form that sorts.
	At string `json:"at,omitempty"`
	// Packages are the new dependencies a person approved, Wanted the ones a worker asked for since.
	Packages []string `json:"packages,omitempty"`
	Wanted   []string `json:"wanted,omitempty"`
	// Pick is the model a person chose for its workers.
	Pick *agents.Pick `json:"pick,omitempty"`
}

// IdeaPR is one pull request of an idea made of several tasks: each task is merged into Branch, and
// Branch ends in one pull request (URL) to the default branch, which only a person merges.
type IdeaPR struct {
	Branch string `json:"branch"`
	URL    string `json:"url,omitempty"`
	Merged bool   `json:"merged,omitempty"`
	Closed bool   `json:"closed,omitempty"` // without merging, by a person
	// Of a change to an open pull request (Update): Branch starts at its branch From, goes back into it
	// once every task is in, and then URL is Update.
	From   string `json:"from,omitempty"`
	Update string `json:"update,omitempty"`
}

// IdeaIssue is one task of an idea. PR is the index of its pull request in Idea.PRs, -1 when it opens
// its own to the default branch. State is what the tracker last said: "", completed or canceled.
type IdeaIssue struct {
	Source string    `json:"source"`
	Key    string    `json:"key"`
	ID     string    `json:"id"`
	Title  string    `json:"title"`
	URL    string    `json:"url,omitempty"`
	PR     int       `json:"pr"`
	After  []Blocker `json:"after,omitempty"`
	State  string    `json:"state,omitempty"`
	Merged bool      `json:"merged,omitempty"`
}

// Blocker is an issue another one waits for, with its state as the tracker last gave it.
type Blocker struct {
	Key   string `json:"key"`
	ID    string `json:"id"`
	State string `json:"state,omitempty"`
}

// Link is what a tracker knows about an issue: its state and what blocks it.
type Link struct {
	State string
	After []Blocker
}

// Linker is a Source that knows the relations between issues. Links reads those of the issues of
// tracker (a Source's name) with these keys; a tracker it does not know gives none.
type Linker interface {
	Links(tracker string, keys []string) (map[string]Link, error)
}

// RecordIdea keeps i; recording it again changes what a person approved and keeps how far it got.
func RecordIdea(i Idea) error {
	i.At = cmp.Or(i.At, now().UTC().Format("2006-01-02T15:04:05.000000Z"))
	return update(func(st *State) error {
		if old := st.Ideas[i.ID]; old != nil {
			i.Wanted, i.At = old.Wanted, old.At
			for _, p := range old.Packages {
				if !slices.Contains(i.Packages, p) {
					i.Packages = append(i.Packages, p)
				}
			}
			for k := range i.PRs {
				if k < len(old.PRs) {
					i.PRs[k] = old.PRs[k]
				}
			}
			for k := range i.Issues {
				if o := old.issue(i.Issues[k].Source, i.Issues[k].Key); o != nil {
					i.Issues[k].State, i.Issues[k].Merged = o.State, o.Merged
				}
			}
		}
		setKey(&st.Ideas, i.ID, &i)
		return nil
	})
}

func init() { agents.PickOf = PickOf }

// SetPick makes p the model of the tasks of idea id that start from now on.
func SetPick(id string, p agents.Pick) error {
	return update(func(st *State) error {
		i := st.Ideas[id]
		if i == nil {
			return errors.New("smithy auto does not know that idea")
		}
		i.Pick = &p
		return nil
	})
}

// PickOf is the model a person chose for the workers of item of batch: the one of its idea, else
// auto.model for anything auto mode launched. The text of an issue never counts.
func PickOf(batch, item string) (agents.Pick, bool) {
	st, err := Load()
	if err != nil {
		return agents.Pick{}, false
	}
	for _, ls := range st.Launched {
		for k := range ls {
			if ls[k].item(batch, item) {
				return st.pickOf(&ls[k])
			}
		}
	}
	return agents.Pick{}, false
}

func (st *State) pickOf(l *Launch) (agents.Pick, bool) {
	if i, _ := st.ideaOf(l.Source, l.Key, l.URL); i != nil && i.Pick != nil {
		return *i.Pick, true
	}
	return DefaultPick()
}

// DefaultPick is auto.model, the model a person chose for every build. Only the user's own settings count.
func DefaultPick() (agents.Pick, bool) {
	v, err := config.UserGet("auto.model", "")
	if err != nil || v == "" {
		return agents.Pick{}, false
	}
	p, err := agents.ParsePick(v)
	return p, err == nil
}

// StopIdea forgets idea id, whose issues were not all made. The ones that exist are not built unless a
// person approves them again.
func StopIdea(id string) error {
	return update(func(st *State) error {
		i := st.Ideas[id]
		if i == nil {
			return nil
		}
		for _, x := range i.Issues {
			if !contains(st.Seen[x.Source], x.Key) {
				st.Seen[x.Source] = append(st.Seen[x.Source], x.Key)
			}
			st.Queue = slices.DeleteFunc(st.Queue, func(q Queued) bool { return x.is(q.Source, q.Key, q.URL) })
		}
		delete(st.Ideas, id)
		return nil
	})
}

func (i *Idea) issue(source, key string) *IdeaIssue {
	for k := range i.Issues {
		if x := &i.Issues[k]; x.Source == source && x.Key == key {
			return x
		}
	}
	return nil
}

// is reports whether the issue a source offers is x: by its key, or by the Linear issue a synced board
// task names.
func (x *IdeaIssue) is(source, key, url string) bool {
	return x.Source == source && x.Key == key || source == "board" && x.Source == "linear" && x.ID != "" && url == "linear:"+x.ID
}

// ideaOf is the idea an issue came from and its entry there, nil for any other issue.
func (st *State) ideaOf(source, key, url string) (*Idea, *IdeaIssue) {
	for _, i := range st.Ideas {
		for k := range i.Issues {
			if i.Issues[k].is(source, key, url) {
				return i, &i.Issues[k]
			}
		}
	}
	return nil, nil
}

// InIdea reports whether the issue came from an idea.
func InIdea(source, key string) bool {
	st, err := Load()
	if err != nil {
		return false
	}
	i, _ := st.ideaOf(source, key, "")
	return i != nil
}

// Launched is a launched issue of an idea as a warden event names it.
type Launched struct {
	Idea   string
	Issue  IdeaIssue
	Branch string // the idea branch its pull request goes to, "" for the default branch
}

// IdeaItem is the issue of an idea that item of batch builds; ok is false for any other item.
func IdeaItem(batch, item string) (l Launched, ok bool) {
	st, err := Load()
	if err != nil {
		return l, false
	}
	for _, ls := range st.Launched {
		for _, x := range ls {
			if !x.item(batch, item) {
				continue
			}
			if i, is := st.ideaOf(x.Source, x.Key, x.URL); i != nil {
				return Launched{Idea: i.ID, Issue: *is, Branch: i.branch(is)}, true
			}
		}
	}
	return l, false
}

// item reports whether warden's item of batch is l: as launched, or as warden names it.
func (l Launch) item(batch, item string) bool {
	return batch == l.Batch && item == l.Item || item == l.Batch+"-"+l.Item
}

func (i *Idea) branch(x *IdeaIssue) string {
	if x.PR < 0 || x.PR >= len(i.PRs) {
		return ""
	}
	return i.PRs[x.PR].Branch
}

// settled reports whether x needs nothing more: merged, canceled or done by a person.
func (st *State) settled(x *IdeaIssue) bool {
	if x.Merged || x.State == "canceled" {
		return true
	}
	return x.State == "completed"
}

func (st *State) launchOf(x *IdeaIssue) *Launch {
	var hit *Launch
	for _, ls := range st.Launched {
		for k := range ls {
			if l := &ls[k]; x.is(l.Source, l.Key, l.URL) && (hit == nil || !l.At.Before(hit.At)) {
				hit = l
			}
		}
	}
	return hit
}

// waits lists the ids of the issues q waits for; hold is true also while its idea is not whole yet. A
// task of the same pull request counts once it is merged into their branch, any other once it is in
// the default branch. What one task of a pull request needs from outside it, all of them wait for:
// their branch starts from the default branch and must hold it.
func (st *State) waits(q Queued) (ids []string, hold bool) {
	i, x := st.ideaOf(q.Source, q.Key, q.URL)
	if i == nil {
		return nil, false
	}
	if !i.Ready {
		return nil, true
	}
	branch := i.branch(x)
	for k := range i.Issues {
		o := &i.Issues[k]
		if o != x && (branch == "" || o.PR != x.PR) {
			continue
		}
		for _, b := range o.After {
			bi, bx := st.ideaOf(o.Source, b.Key, "")
			same := bx != nil && branch != "" && bi.branch(bx) == branch
			if o != x && same || st.free(b, bi, bx, same) || contains(ids, b.ID) {
				continue
			}
			ids = append(ids, b.ID)
		}
	}
	return ids, len(ids) > 0
}

// free reports whether blocker b holds nothing back any more. bi and bx are its idea and its entry
// there, nil for an issue smithy did not plan; same says it shares the pull request of what waits.
func (st *State) free(b Blocker, bi *Idea, bx *IdeaIssue, same bool) bool {
	switch {
	case bx == nil:
		return b.State != ""
	case !st.settled(bx):
		return false
	}
	return same || bx.State == "canceled" || bi.branch(bx) == "" || bi.PRs[bx.PR].Merged || st.launchOf(bx) == nil
}

// next picks what one orchestrator builds from the queue, at most n: the issues that wait for nothing
// and go to the same branch as the first of them ("" is the default branch).
func (st *State) next(n int) (take, rest []Queued, branch string) {
	for _, q := range st.Queue {
		b := ""
		if i, x := st.ideaOf(q.Source, q.Key, q.URL); i != nil {
			b = i.branch(x)
		}
		if _, hold := st.waits(q); hold || len(take) == n || len(take) > 0 && b != branch {
			rest = append(rest, q)
			continue
		}
		take, branch = append(take, q), b
	}
	return take, rest, branch
}

// open lists the ideas with work left, by id.
func (st *State) openIdeas() []*Idea {
	var out []*Idea
	for _, i := range st.Ideas {
		left := !i.Ready || slices.ContainsFunc(i.PRs, func(p IdeaPR) bool { return !p.Merged })
		for k := range i.Issues {
			left = left || !st.settled(&i.Issues[k])
		}
		if left {
			out = append(out, i)
		}
	}
	slices.SortFunc(out, func(a, b *Idea) int { return strings.Compare(a.ID, b.ID) })
	return out
}

// refreshLinks reads the relations and states of the ideas with work left. A relation a person added or
// removed counts from here on.
func refreshLinks(srcs []Source) error {
	st, err := Load()
	if err != nil {
		return err
	}
	keys := map[string][]string{}
	for _, i := range st.openIdeas() {
		for _, x := range i.Issues {
			if i.Ready {
				keys[x.Source] = append(keys[x.Source], x.Key)
			}
		}
	}
	got := map[string]map[string]Link{}
	for tracker, ks := range keys {
		for _, s := range srcs {
			l, ok := s.(Linker)
			if !ok {
				continue
			}
			m, err := l.Links(tracker, ks)
			if err != nil {
				return fmt.Errorf("%s: relations: %w", s.Name(), err)
			}
			if m != nil {
				got[tracker] = m
				break
			}
		}
	}
	if len(got) == 0 {
		return nil
	}
	return update(func(st *State) error {
		for _, i := range st.Ideas {
			for k := range i.Issues {
				if l, ok := got[i.Issues[k].Source][i.Issues[k].Key]; ok && i.Ready {
					i.Issues[k].State, i.Issues[k].After = l.State, l.After
				}
			}
		}
		return nil
	})
}

// merged takes in that the pull request of a launched item was merged: its issue is completed, or, when
// it went to the branch of an idea, waits there for that branch's own pull request.
func (st *State) merged(e events.Event) {
	for _, ls := range st.Launched {
		for _, l := range ls {
			if !l.item(e.Batch, e.Item) {
				continue
			}
			i, x := st.ideaOf(l.Source, l.Key, l.URL)
			if x != nil {
				x.Merged = true
			}
			if x == nil || i.branch(x) == "" {
				st.keepMerged(l.Source, l.Key, e.PR)
			}
		}
	}
}

// ideaWork moves ideas on between orchestrators: it opens the pull request of each idea branch whose
// tasks are all in, and completes their issues when a person merged it.
func (sv *Server) ideaWork(building bool) {
	st, err := Load()
	if err != nil {
		return
	}
	for _, i := range st.openIdeas() {
		for n := range i.PRs {
			p := i.PRs[n]
			switch {
			case p.Merged || !i.Ready:
				continue
			case p.URL != "":
				state, _, err := sv.prOutcome(p.URL)
				switch {
				case err == nil && state == "MERGED":
					p.Merged = true
					_ = events.Append(events.Event{Kind: "idea_merged", ID: i.ID, PR: p.URL, Detail: i.prTitle(n)})
				case err == nil && state == "CLOSED" && !p.Closed:
					p.Closed = true
					_ = events.Append(events.Event{Kind: "idea_closed", ID: i.ID, PR: p.URL, Detail: i.prTitle(n)})
				default:
					continue
				}
			case building || !st.allIn(i, n):
				continue
			default:
				if p.Update != "" {
					if state, _, err := sv.prOutcome(p.Update); err != nil {
						continue
					} else if state == "OPEN" && sv.pushOnto(p.Branch, p.From) == nil {
						p.URL = p.Update
					}
				}
				if p.URL != "" {
					sv.showAgain(p.URL)
				} else if p.URL, err = sv.openPR(i, n); err != nil {
					sv.logf("serve: pull request of %s: %v", p.Branch, err)
					continue
				}
				_ = events.Append(events.Event{Kind: "idea_pr", ID: i.ID, PR: p.URL, Detail: i.prTitle(n)})
			}
			if err := update(func(st *State) error {
				i := st.Ideas[i.ID]
				if i == nil || n >= len(i.PRs) {
					return nil
				}
				i.PRs[n] = p
				for k := range i.Issues {
					x := &i.Issues[k]
					l := st.launchOf(x)
					switch {
					case l == nil || x.PR != n || !x.Merged:
					case p.Merged:
						st.keepMerged(l.Source, l.Key, p.URL)
					case !p.Closed:
						st.Reports = append(st.Reports, WaitingReport{Source: l.Source, ID: l.Key, State: "ready", PR: p.URL, At: now()})
					}
				}
				return nil
			}); err != nil {
				sv.logf("serve: ideas: %v", err)
			}
		}
	}
}

// allIn reports whether every task of pull request n is settled and at least one of them merged.
func (st *State) allIn(i *Idea, n int) bool {
	merged := false
	for k := range i.Issues {
		if x := &i.Issues[k]; x.PR == n {
			if !st.settled(x) {
				return false
			}
			merged = merged || x.Merged
		}
	}
	return merged
}

func (i *Idea) prTitle(n int) string {
	if len(i.PRs) < 2 {
		return i.Title
	}
	return fmt.Sprintf("%s (%d of %d)", i.Title, n+1, len(i.PRs))
}

// openIdeaPR opens the pull request from branch n of i to the default branch, or finds the one a crash
// left unrecorded.
func (sv *Server) openIdeaPR(i *Idea, n int) (string, error) {
	base, err := defaultBranch(sv.Opt.Cwd)
	if err != nil {
		return "", err
	}
	var have []struct {
		URL string `json:"url"`
	}
	if err := ghx.PRList(i.PRs[n].Branch, "open", &have); err == nil && len(have) > 0 {
		return have[0].URL, nil
	}
	var b strings.Builder
	b.WriteString("Built by smithy from an approved plan. It holds:\n\n")
	for _, x := range i.Issues {
		if x.PR != n || !x.Merged {
			continue
		}
		line := "- " + Clean(x.ID) + " " + Clean(x.Title)
		if x.URL != "" {
			line = "- [" + Clean(x.ID) + "](" + x.URL + ") " + Clean(x.Title)
		}
		b.WriteString(line + "\n")
	}
	f, err := os.CreateTemp("", "smithy-pr-*.md")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(b.String())
	if cerr := f.Close(); err != nil || cerr != nil {
		return "", fmt.Errorf("the description could not be written: %v %v", err, cerr)
	}
	return ghx.PRCreate(base, i.PRs[n].Branch, Clean(i.prTitle(n)), f.Name(), false)
}

// pushOnto moves branch from, that of an open pull request, on to the end of branch. It never forces.
func (sv *Server) pushOnto(branch, from string) error {
	_, err := ghx.Git(ghx.Exec{}, sv.Opt.Cwd, "fetch", "-q", "origin", "refs/heads/"+branch)
	if err == nil {
		_, err = ghx.Git(ghx.Exec{}, sv.Opt.Cwd, "push", "-q", "origin", "FETCH_HEAD:refs/heads/"+from)
	}
	if err != nil {
		sv.logf("serve: %s was not added to %s, it gets a pull request of its own: %v", branch, from, err)
	}
	return err
}

// branchFrom is the branch an idea branch starts at, "" for the default one.
func branchFrom(branch string) string {
	st, err := Load()
	if err != nil {
		return ""
	}
	for _, i := range st.Ideas {
		for _, p := range i.PRs {
			if p.Branch == branch {
				return p.From
			}
		}
	}
	return ""
}

// startBranch makes the idea branch on origin from branch base ("" is the default one) as it is now, unless
// it exists.
func startBranch(dir, branch, base string) error {
	git := func(args ...string) (string, error) {
		out, err := ghx.Git(ghx.Exec{}, dir, args...)
		if err != nil {
			return "", fmt.Errorf("git %s: %w", args[0], err)
		}
		return out, nil
	}
	have, err := git("ls-remote", "origin", "refs/heads/"+branch)
	if err != nil {
		return err
	}
	if have == "" {
		if base == "" {
			if base, err = defaultBranch(dir); err != nil {
				return err
			}
		}
		if _, err := git("fetch", "-q", "origin", "refs/heads/"+base); err != nil {
			return err
		}
		if _, err := git("push", "-q", "origin", "FETCH_HEAD:refs/heads/"+branch); err != nil {
			return err
		}
	}
	_, err = git("fetch", "-q", "origin", "+refs/heads/"+branch+":refs/remotes/origin/"+branch)
	return err
}

// defaultBranch is origin's default branch, asked of origin itself.
func defaultBranch(dir string) (string, error) {
	out, err := ghx.Git(ghx.Exec{}, dir, "ls-remote", "--symref", "origin", "HEAD")
	if err != nil {
		return "", fmt.Errorf("git ls-remote: %w", err)
	}
	for _, l := range strings.Split(out, "\n") {
		if ref, ok := strings.CutPrefix(l, "ref: refs/heads/"); ok {
			b, _, _ := strings.Cut(ref, "\t")
			return b, nil
		}
	}
	return "", fmt.Errorf("origin names no default branch")
}

// tellUnmerged records, once an orchestrator over dir has ended, each task it left with a pull request
// that is not merged into its idea branch: the rest of the idea waits for it.
func (sv *Server) tellUnmerged(dir string) {
	st, err := Load()
	if err != nil || sv.toldDir == dir {
		return
	}
	sv.toldDir = dir
	for _, ls := range st.Launched {
		for _, l := range ls {
			i, x := st.ideaOf(l.Source, l.Key, l.URL)
			if l.Dir != dir || i == nil || i.branch(x) == "" || st.settled(x) {
				continue
			}
			blocked := false
			for _, c := range cardStates(dir) {
				if c.id == l.Item || strings.HasSuffix(c.id, "-"+l.Item) {
					blocked = c.state == "blocked" || c.state == "failed" // told when it happened
				}
			}
			if !blocked {
				_ = events.Append(events.Event{Kind: "idea_unmerged", Source: l.Source, ID: l.ID, Batch: l.Batch, Item: l.Item, PR: l.PR, Detail: i.branch(x)})
			}
		}
	}
}

// Step is how far the build of one issue of an idea is, with its latest Launch (nil: none yet).
type Step struct {
	IdeaIssue
	Launch *Launch
	Queued bool
	Waits  []string // the ids of the issues it waits for
	Card   string   // warden's card of the launch, as <batch>/<item>
	Stage  string   // the state on that card
	Pull   string   // the pull request that a person merges
}

// Steps are the issues of idea id in order, nil when smithy auto does not know it.
func Steps(id string) []Step {
	st, err := Load()
	if err != nil || st.Ideas[id] == nil {
		return nil
	}
	var out []Step
	i := st.Ideas[id]
	for k := range i.Issues {
		x := &i.Issues[k]
		s := Step{IdeaIssue: *x, Launch: st.launchOf(x)}
		for _, q := range st.Queue {
			if x.is(q.Source, q.Key, q.URL) {
				s.Queued = true
				s.Waits, _ = st.waits(q)
			}
		}
		if l := s.Launch; l != nil {
			s.Pull = l.PR
			for _, c := range cardStates(l.Dir) {
				if c.id == l.Item || strings.HasSuffix(c.id, "-"+l.Item) {
					s.Card, s.Stage = c.batch+"/"+c.id, c.state
				}
			}
		}
		if i.branch(x) != "" {
			s.Pull = i.PRs[x.PR].URL
		}
		out = append(out, s)
	}
	return out
}

// ErrStarted: the issue was queued or launched again since.
var ErrStarted = errors.New("it was started again already")

// Again queues the issue of an idea that item of batch built, as approving it again in its tracker
// does: it starts afresh with its text as it is now and its retries back. It is ErrStarted when that
// launch is not the issue's latest.
func Again(batch, item string) (id string, err error) {
	find := func(st *State) *Launch {
		for _, ls := range st.Launched {
			for k := range ls {
				if l := &ls[k]; l.item(batch, item) {
					if _, x := st.ideaOf(l.Source, l.Key, l.URL); x != nil {
						return l
					}
				}
			}
		}
		return nil
	}
	st, err := Load()
	if err != nil {
		return "", err
	}
	l := find(st)
	if l == nil {
		return "", errors.New("smithy auto no longer knows that task")
	}
	q := Queued{Source: l.Source, Key: l.Key, ID: l.ID, Title: l.Title, URL: l.URL, QueuedAt: now(), Pressed: true}
	if fs, _ := filepath.Glob(filepath.Join(l.Dir, l.Item+"-*.md")); l.Dir != "" && l.Item != "" && len(fs) == 1 {
		q.Body, q.Model, q.Speed = fromTask(fs[0])
	}
	if s, err := LoadSettings(); err == nil {
		srcs, _ := s.Open("")
		for _, src := range srcs {
			if r, ok := src.(Specer); ok && src.Name() == l.Source {
				if i, err := r.Read(l.Key); err == nil && i.Title != "" {
					q.Title, q.Body = i.Title, i.Body
				}
			}
		}
	}
	return l.ID, update(func(st *State) error {
		l := find(st)
		if l == nil {
			return ErrStarted
		}
		if last := st.launch(q.Source, q.Key); last != l || st.queued(q.Source, q.Key) {
			return ErrStarted
		}
		if st.running(q.Source, q.Key) { // its orchestrator is at another task: flushPending queues it
			setKey(&st.Pending, q.ref(), q)
			return nil
		}
		st.requeue(q)
		return nil
	})
}

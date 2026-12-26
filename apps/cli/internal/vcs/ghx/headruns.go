package ghx

import (
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// HeadRun is one check of a commit: a check run, or a job of GitHub Actions (Status, Conclusion), or a
// commit status (State). The words are upper case, as `gh pr view` gives them.
type HeadRun struct {
	Name       string `json:"name,omitempty"`
	Context    string `json:"context,omitempty"`
	Status     string `json:"status,omitempty"`
	Conclusion string `json:"conclusion,omitempty"`
	State      string `json:"state,omitempty"`
	Details    string `json:"detailsUrl,omitempty"`
	Target     string `json:"targetUrl,omitempty"`
}

// What a token could not see of a commit's checks, for a person.
const (
	UnseenOthers = "this GitHub token may not read check runs, so only GitHub Actions and commit statuses were seen, not the checks of other apps"
	UnseenAll    = "this GitHub token may not read the checks: it needs read access to Actions and Commit statuses"
)

// otherChecks names what GitHub's own sum counts and the token does not get to see.
const otherChecks = "checks outside GitHub Actions"

var shaRe = regexp.MustCompile(`^[0-9a-f]{40,64}$`)

// Refused reports whether GitHub said that the token may not read this, and not that it is busy (also a
// 403), broken or away.
func Refused(err error) bool {
	const words = "Resource not accessible"
	if e := (*exec.ExitError)(nil); errors.As(err, &e) && strings.Contains(string(e.Stderr), words) {
		return true
	}
	return err != nil && strings.Contains(err.Error(), words)
}

// HeadRuns lists the checks of commit sha, the head of pull request pr, and fails when they cannot be read. Fine-grained tokens have no
// permission for check runs; with one of those it reads the jobs of GitHub Actions instead, and unseen says
// what may be missing: the checks of other apps, unless GitHub's own sum of all of them can be read.
func HeadRuns(repo string, pr int, sha string) (runs []HeadRun, unseen string, err error) {
	o, n, err := splitRepo(repo)
	if err != nil {
		return nil, "", err
	}
	if !shaRe.MatchString(sha) {
		return nil, "", fmt.Errorf("not a commit: %q", sha)
	}
	base := "repos/" + o + "/" + n
	var st struct {
		Total    int `json:"total_count"`
		Statuses []struct {
			Context string `json:"context"`
			State   string `json:"state"`
			Target  string `json:"target_url"`
		} `json:"statuses"`
	}
	if err := apiJSON(base+"/commits/"+sha+"/status?per_page=100", &st); err != nil {
		return nil, "", err
	}
	if st.Total > len(st.Statuses) {
		return nil, "", errors.New("more commit statuses than one page")
	}
	for _, s := range st.Statuses {
		runs = append(runs, HeadRun{Context: s.Context, State: strings.ToUpper(s.State), Target: s.Target})
	}
	var ch struct {
		Total  int         `json:"total_count"`
		Checks []actionJob `json:"check_runs"`
	}
	err = apiJSON(base+"/commits/"+sha+"/check-runs?per_page=100", &ch)
	switch {
	case Refused(err):
		jobs, err := actionJobs(base, sha)
		if err != nil {
			return nil, "", err
		}
		sum := rollupState(repo, sha)
		if sum == "" {
			sum = mergeState(base, pr, sha)
		}
		runs, unseen = withSum(append(runs, jobs...), sum)
		return runs, unseen, nil
	case err != nil:
		return nil, "", err
	case ch.Total > len(ch.Checks):
		return nil, "", errors.New("more checks than one page")
	}
	for _, c := range ch.Checks {
		runs = append(runs, c.run())
	}
	return runs, "", nil
}

// actionJob is a job or a whole run of GitHub Actions, or a check run: they share these fields.
type actionJob struct {
	ID         int64  `json:"id"`
	Workflow   int64  `json:"workflow_id"`
	Name       string `json:"name"`
	Event      string `json:"event"`
	Branch     string `json:"head_branch"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	URL        string `json:"html_url"`
}

func (j actionJob) run() HeadRun {
	return HeadRun{Name: j.Name, Status: strings.ToUpper(j.Status), Conclusion: strings.ToUpper(j.Conclusion), Details: j.URL}
}

// actionJobs lists the jobs of the GitHub Actions runs of sha: a job has the name of its check, which is
// what a branch rule asks for. A run counts by itself while it goes on, as jobs can still be added to it,
// and when it did not pass and no job of it says so.
func actionJobs(base, sha string) ([]HeadRun, error) {
	var r struct {
		Total int         `json:"total_count"`
		Runs  []actionJob `json:"workflow_runs"`
	}
	if err := apiJSON(base+"/actions/runs?per_page=100&head_sha="+sha, &r); err != nil {
		return nil, err
	}
	if r.Total > len(r.Runs) {
		return nil, errors.New("more workflow runs than one page")
	}
	var out []HeadRun
	seen := map[string]bool{} // a workflow that ran again on the commit counts once, as it went last
	for _, w := range r.Runs {
		k := fmt.Sprint(w.Workflow, w.Name, "\x00", w.Event, "\x00", w.Branch)
		if seen[k] {
			continue
		}
		seen[k] = true
		var j struct {
			Total int         `json:"total_count"`
			Jobs  []actionJob `json:"jobs"`
		}
		if err := apiJSON(base+"/actions/runs/"+strconv.FormatInt(w.ID, 10)+"/jobs?per_page=100", &j); err != nil {
			return nil, err
		}
		if j.Total > len(j.Jobs) {
			return nil, errors.New("more jobs than one page")
		}
		passed := true
		for _, x := range j.Jobs {
			out = append(out, x.run())
			passed = passed && x.run().passed()
		}
		if h := w.run(); h.Status != "COMPLETED" || len(j.Jobs) == 0 || passed && !h.passed() {
			out = append(out, h)
		}
	}
	return out, nil
}

func (r HeadRun) passed() bool {
	return slices.Contains([]string{"SUCCESS", "SKIPPED", "NEUTRAL"}, r.Conclusion+r.State)
}

func (r HeadRun) failed() bool {
	return r.State == "FAILURE" || r.State == "ERROR" || r.Conclusion != "" && !r.passed()
}

// withSum sets runs against sum, GitHub's one word for every check of the commit, also those the token
// may not list. "" is a sum that could not be read.
func withSum(runs []HeadRun, sum string) ([]HeadRun, string) {
	other := HeadRun{Context: otherChecks, State: sum}
	switch sum {
	case "SUCCESS":
		if len(runs) == 0 {
			runs = append(runs, other)
		}
		return runs, ""
	case "FAILURE", "ERROR":
		if !slices.ContainsFunc(runs, HeadRun.failed) {
			runs = append(runs, other)
		}
	case "PENDING", "EXPECTED":
		if !slices.ContainsFunc(runs, func(r HeadRun) bool { return !r.passed() }) {
			runs = append(runs, other)
		}
	}
	return runs, UnseenOthers
}

const sumQuery = `query($owner:String!,$name:String!,$sha:GitObjectID!){repository(owner:$owner,name:$name){object(oid:$sha){... on Commit{statusCheckRollup{state}}}}}`

// rollupState is GitHub's sum of all the checks of a commit, "" when it does not say.
func rollupState(repo, sha string) string {
	o, n, _ := strings.Cut(repo, "/")
	var b []byte
	err := via(func() error {
		s, err := Run("gh", "api", "graphql", "-f", "owner="+o, "-f", "name="+n, "-f", "sha="+sha, "-f", "query="+sumQuery)
		b = []byte(s)
		return err
	}, func() (err error) {
		b, err = graphql(sumQuery, map[string]any{"owner": o, "name": n, "sha": sha})
		return err
	})
	var r struct {
		Data struct {
			Repository struct {
				Object struct {
					Sum struct{ State string } `json:"statusCheckRollup"`
				}
			}
		}
	}
	if err != nil || json.Unmarshal(b, &r) != nil {
		return ""
	}
	return r.Data.Repository.Object.Sum.State
}

// mergeState is that sum as the pull request itself tells it: GitHub calls one clean when every check of
// its head passed and unstable when one did not, yet or at all. Its other words are about something else.
func mergeState(base string, pr int, sha string) string {
	var p struct {
		State string `json:"mergeable_state"`
		Head  struct{ Sha string }
	}
	if pr <= 0 || apiJSON(base+"/pulls/"+strconv.Itoa(pr), &p) != nil || p.Head.Sha != sha {
		return ""
	}
	return map[string]string{"clean": "SUCCESS", "has_hooks": "SUCCESS", "unstable": "PENDING"}[p.State]
}

// apiJSON is apiGet decoded into v.
func apiJSON(path string, v any) error {
	b, err := apiGet(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// readChecks fills the statusCheckRollup of a pull request that GitHub gave without one, either because it
// refused (lost) or because it is empty, which is also what some tokens get instead of a refusal.
// checksUnseen says what could not be read.
func readChecks(pr map[string]json.RawMessage, lost bool) {
	word := func(k string) (s string) { _ = json.Unmarshal(pr[k], &s); return s }
	var have []json.RawMessage
	_ = json.Unmarshal(pr["statusCheckRollup"], &have)
	if !lost && (len(have) > 0 || word("state") != "OPEN") {
		return
	}
	var runs []HeadRun
	unseen := ""
	err := errors.New("no such pull request address")
	if m := pullRe.FindStringSubmatch(word("url")); m != nil {
		n, _ := strconv.Atoi(m[2])
		runs, unseen, err = HeadRuns(m[1], n, word("headRefOid"))
	}
	switch {
	case Refused(err):
		unseen = UnseenAll
	case err != nil && !lost:
		return
	case err != nil:
		unseen = "the checks could not be read: " + err.Error()
	}
	if runs == nil {
		runs = []HeadRun{}
	}
	pr["statusCheckRollup"], _ = json.Marshal(runs)
	if unseen != "" {
		pr["checksUnseen"], _ = json.Marshal(unseen)
	}
}

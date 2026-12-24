package ghx

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
)

// HeadRun is one check of a commit: a check run or workflow run (Status, Conclusion) or a commit status
// (State).
type HeadRun struct {
	Name       string `json:"name"`
	Context    string `json:"context"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	State      string `json:"state"`
	Event      string `json:"event"`
}

var shaRe = regexp.MustCompile(`^[0-9a-f]{40,64}$`)

// HeadRuns lists the checks of commit sha, and fails when the token may not read them: a pull request's
// statusCheckRollup is just empty then. A token that may not read check runs (GitHub does not offer that to
// every fine-grained one) reads the workflow runs of GitHub Actions instead, which leaves out other apps.
func HeadRuns(repo, sha string) ([]HeadRun, error) {
	o, n, err := splitRepo(repo)
	if err != nil {
		return nil, err
	}
	if !shaRe.MatchString(sha) {
		return nil, fmt.Errorf("not a commit: %q", sha)
	}
	base := "repos/" + o + "/" + n
	var r struct {
		Total    int       `json:"total_count"`
		Statuses []HeadRun `json:"statuses"`
		Checks   []HeadRun `json:"check_runs"`
		Actions  []HeadRun `json:"workflow_runs"`
	}
	read := func(path string) error {
		b, err := apiGet(base + path)
		if err != nil {
			return err
		}
		return json.Unmarshal(b, &r)
	}
	if err := read("/commits/" + sha + "/status?per_page=100"); err != nil {
		return nil, err
	}
	if r.Total > len(r.Statuses) {
		return nil, errors.New("more commit statuses than one page")
	}
	if read("/commits/"+sha+"/check-runs?per_page=100") != nil {
		if err := read("/actions/runs?per_page=100&head_sha=" + sha); err != nil {
			return nil, err
		}
	}
	if r.Total > len(r.Checks)+len(r.Actions) {
		return nil, errors.New("more checks than one page")
	}
	out := r.Statuses
	out = append(out, r.Checks...)
	newest := map[string]bool{} // a workflow that ran again on the same commit counts once, as it went last
	for _, a := range r.Actions {
		if k := a.Name + "\x00" + a.Event; !newest[k] {
			newest[k] = true
			out = append(out, a)
		}
	}
	return out, nil
}

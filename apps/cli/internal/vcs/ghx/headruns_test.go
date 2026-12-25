package ghx

import (
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
)

const aSHA = "0123456789abcdef0123456789abcdef01234567"

// checksAPI is a GitHub that answers what is in answers, by path, and refuses the rest as it refuses a
// fine-grained token. "graphql sum" is the sum of the checks, "graphql view" a pull request; "500" breaks.
func checksAPI(t *testing.T, answers map[string]string) {
	t.Helper()
	apiMode(t, func(w http.ResponseWriter, r *http.Request) {
		at := r.URL.Path
		if at == "/graphql" {
			q, _ := body(t, r)["query"].(string)
			switch at = "graphql view"; {
			case strings.Contains(q, "object(oid"):
				at = "graphql sum"
			case strings.Contains(q, "statusCheckRollup"):
				at = "graphql view with checks"
			}
		}
		b, ok := answers[at]
		switch {
		case b == "500":
			w.WriteHeader(500)
		case !ok && strings.HasPrefix(at, "graphql"):
			b = `{"data":{},"errors":[{"type":"FORBIDDEN","message":"Resource not accessible by personal access token"}]}`
		case !ok:
			w.WriteHeader(403)
			b = `{"message":"Resource not accessible by personal access token"}`
		}
		_, _ = io.WriteString(w, b)
	})
}

func TestHeadRuns(t *testing.T) {
	const at, runs = "/repos/o/r/commits/" + aSHA, "/repos/o/r/actions/runs"
	const pull = "/repos/o/r/pulls/7"
	none := `{"total_count":0}`
	run := func(id, more string) string {
		return `{"id":` + id + `,"workflow_id":1,"name":"CI","event":"push","head_branch":"b",` + more + `}`
	}
	green := `"status":"completed","conclusion":"success"`
	job := func(name, more string) string { return `{"name":"` + name + `",` + more + `}` }
	jobs := func(l ...string) string { return `{"jobs":[` + strings.Join(l, ",") + `]}` }
	sum := func(s string) string {
		return `{"data":{"repository":{"object":{"statusCheckRollup":{"state":"` + s + `"}}}}}`
	}
	for name, c := range map[string]struct {
		answers map[string]string
		want    string
		unseen  string
		fails   bool
	}{
		"none": {map[string]string{at + "/status": none, at + "/check-runs": none}, "", "", false},
		"both kinds": {map[string]string{at + "/status": `{"total_count":1,"statuses":[{"context":"ci","state":"failure"}]}`,
			at + "/check-runs": `{"total_count":1,"check_runs":[` + job("go", green) + `]}`}, "ci=FAILURE go=SUCCESS", "", false},
		"statuses refused": {map[string]string{at + "/check-runs": none}, "", "", true},
		"too many":         {map[string]string{at + "/status": none, at + "/check-runs": `{"total_count":101}`}, "", "", true},
		"broken is not refused": {map[string]string{at + "/status": none, at + "/check-runs": "500",
			runs: `{"workflow_runs":[` + run("7", green) + `]}`, runs + "/7/jobs": jobs(job("go", green))}, "", "", true},

		"actions, sum refused": {map[string]string{at + "/status": none, runs: `{"workflow_runs":[` + run("7", green) + `]}`,
			runs + "/7/jobs": jobs(job("go", green), job("web", `"status":"completed","conclusion":"skipped"`))}, "go=SUCCESS web=SKIPPED", UnseenOthers, false},
		"actions, all passed": {map[string]string{at + "/status": none, runs: `{"workflow_runs":[` + run("7", green) + `]}`,
			runs + "/7/jobs": jobs(job("go", green)), "graphql sum": sum("SUCCESS")}, "go=SUCCESS", "", false},
		"actions passed, another app failed": {map[string]string{at + "/status": none, runs: `{"workflow_runs":[` + run("7", green) + `]}`,
			runs + "/7/jobs": jobs(job("go", green)), "graphql sum": sum("FAILURE")}, "go=SUCCESS checks outside GitHub Actions=FAILURE", UnseenOthers, false},
		"actions passed, another app runs": {map[string]string{at + "/status": none, runs: `{"workflow_runs":[` + run("7", green) + `]}`,
			runs + "/7/jobs": jobs(job("go", green)), "graphql sum": sum("PENDING")}, "go=SUCCESS checks outside GitHub Actions=PENDING", UnseenOthers, false},
		"the pull request is clean": {map[string]string{at + "/status": none, runs: `{"workflow_runs":[` + run("7", green) + `]}`,
			runs + "/7/jobs": jobs(job("go", green)), pull: `{"mergeable_state":"clean","head":{"sha":"` + aSHA + `"}}`}, "go=SUCCESS", "", false},
		"clean at another commit": {map[string]string{at + "/status": none, runs: `{"workflow_runs":[` + run("7", green) + `]}`,
			runs + "/7/jobs": jobs(job("go", green)), pull: `{"mergeable_state":"clean","head":{"sha":"other"}}`}, "go=SUCCESS", UnseenOthers, false},
		"the pull request is unstable": {map[string]string{at + "/status": none, runs: `{"workflow_runs":[` + run("7", green) + `]}`,
			runs + "/7/jobs": jobs(job("go", green)), pull: `{"mergeable_state":"unstable","head":{"sha":"` + aSHA + `"}}`}, "go=SUCCESS checks outside GitHub Actions=PENDING", UnseenOthers, false},
		"only the newest run counts": {map[string]string{at + "/status": none,
			runs:             `{"total_count":2,"workflow_runs":[` + run("8", green) + `,` + run("7", `"status":"completed","conclusion":"cancelled"`) + `]}`,
			runs + "/8/jobs": jobs(job("go", green))}, "go=SUCCESS", UnseenOthers, false},
		"a run goes on": {map[string]string{at + "/status": none, runs: `{"workflow_runs":[` + run("7", `"status":"in_progress"`) + `]}`,
			runs + "/7/jobs": jobs(job("go", green))}, "go=SUCCESS CI=IN_PROGRESS", UnseenOthers, false},
		"a run without jobs": {map[string]string{at + "/status": none, runs: `{"workflow_runs":[` + run("7", `"status":"completed","conclusion":"startup_failure"`) + `]}`,
			runs + "/7/jobs": jobs()}, "CI=STARTUP_FAILURE", UnseenOthers, false},
		"jobs refused":    {map[string]string{at + "/status": none, runs: `{"workflow_runs":[` + run("7", green) + `]}`}, "", "", true},
		"actions refused": {map[string]string{at + "/status": none}, "", "", true},
		"too many jobs":   {map[string]string{at + "/status": none, runs: `{"workflow_runs":[` + run("7", green) + `]}`, runs + "/7/jobs": `{"total_count":101}`}, "", "", true},
	} {
		t.Run(name, func(t *testing.T) {
			checksAPI(t, c.answers)
			got, unseen, err := HeadRuns("o/r", 7, aSHA)
			var said []string
			for _, r := range got {
				s := r.Conclusion + r.State
				if s == "" {
					s = r.Status
				}
				said = append(said, r.Name+r.Context+"="+s)
			}
			if (err != nil) != c.fails || strings.Join(said, " ") != c.want || unseen != c.unseen {
				t.Fatalf("%q unseen %q: %v", said, unseen, err)
			}
		})
	}
	if _, _, err := HeadRuns("o/r", 7, "main"); err == nil {
		t.Error("a branch taken for a commit")
	}
}

func TestPRViewReadsChecksAnotherWay(t *testing.T) {
	const at, runs = "/repos/o/r/commits/" + aSHA, "/repos/o/r/actions/runs"
	view := func(checks string) string {
		return `{"data":{"repository":{"pullRequest":{"url":"https://github.com/o/r/pull/7","number":7,"state":"OPEN","headRefOid":"` + aSHA + `"` + checks + `}}}}`
	}
	actions := map[string]string{at + "/status": `{"total_count":0}`, runs: `{"workflow_runs":[{"id":7,"name":"CI","status":"completed","conclusion":"success"}]}`,
		runs + "/7/jobs": `{"jobs":[{"name":"go","status":"completed","conclusion":"success"}]}`}
	for name, c := range map[string]struct {
		view, checks string
		rest         map[string]string
		runs         []string
		unseen       string
	}{
		"refused":           {view(""), "", actions, []string{"go"}, UnseenOthers},
		"empty for a token": {view(""), view(""), actions, []string{"go"}, UnseenOthers},
		"nothing readable":  {view(""), view(""), nil, nil, UnseenAll},
		"no checks at all":  {view(""), view(""), map[string]string{at + "/status": `{}`, at + "/check-runs": `{}`}, nil, ""},
		"readable": {"", view(`,"commits":{"nodes":[{"commit":{"statusCheckRollup":{"contexts":{"nodes":[{"name":"web"}]}}}}]}`),
			nil, []string{"web"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			answers := map[string]string{"graphql view": c.view}
			if c.checks != "" {
				answers["graphql view with checks"] = c.checks
			}
			for k, v := range c.rest {
				answers[k] = v
			}
			checksAPI(t, answers)
			var v struct {
				Number            int
				StatusCheckRollup []HeadRun
				ChecksUnseen      string
			}
			if err := PRView("https://github.com/o/r/pull/7", &v); err != nil {
				t.Fatal(err)
			}
			var names []string
			for _, r := range v.StatusCheckRollup {
				names = append(names, r.Name)
			}
			if v.Number != 7 || !slices.Equal(names, c.runs) || v.ChecksUnseen != c.unseen {
				t.Fatalf("%+v", v)
			}
		})
	}
}

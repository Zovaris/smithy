package ghx

import (
	"net/http"
	"strings"
	"testing"
)

func TestHeadRunsTellsNoChecksFromUnreadable(t *testing.T) {
	const sha = "0123456789abcdef0123456789abcdef01234567"
	at := "/repos/o/r/commits/" + sha
	for name, c := range map[string]struct {
		answers map[string]string
		want    string
		fails   bool
	}{
		"none": {map[string]string{at + "/status": `{"total_count":0}`, at + "/check-runs": `{"total_count":0}`}, "", false},
		"both kinds": {map[string]string{at + "/status": `{"total_count":1,"statuses":[{"context":"ci","state":"failure"}]}`,
			at + "/check-runs": `{"total_count":1,"check_runs":[{"name":"go","status":"completed","conclusion":"success"}]}`}, "ci=failure go=success", false},
		"check runs refused": {map[string]string{at + "/status": `{"total_count":0}`,
			"/repos/o/r/actions/runs": `{"total_count":3,"workflow_runs":[{"name":"CI","event":"push","conclusion":"success"},{"name":"CI","event":"push","conclusion":"cancelled"},{"name":"CI","event":"pull_request","conclusion":"failure"}]}`}, "CI=success CI=failure", false},
		"both refused":     {map[string]string{at + "/status": `{"total_count":0}`}, "", true},
		"statuses refused": {map[string]string{at + "/check-runs": `{"total_count":0}`}, "", true},
		"too many":         {map[string]string{at + "/status": `{"total_count":0}`, at + "/check-runs": `{"total_count":101}`}, "", true},
	} {
		t.Run(name, func(t *testing.T) {
			apiMode(t, func(w http.ResponseWriter, r *http.Request) {
				b, ok := c.answers[r.URL.Path]
				if !ok {
					w.WriteHeader(403)
				}
				_, _ = w.Write([]byte(b))
			})
			runs, err := HeadRuns("o/r", sha)
			var got []string
			for _, r := range runs {
				got = append(got, r.Name+r.Context+"="+r.Conclusion+r.State)
			}
			if (err != nil) != c.fails || strings.Join(got, " ") != c.want {
				t.Fatalf("%q %v", got, err)
			}
		})
	}
	if _, err := HeadRuns("o/r", "main"); err == nil {
		t.Error("a branch taken for a commit")
	}
}

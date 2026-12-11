package daemon

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

// An ask may carry a topic and a markdown preview per option; both survive the event log.
func TestAskPreviewsAndTopicRoundTrip(t *testing.T) {
	t.Parallel()
	sv, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	seq := sv.lastSeqNow()
	body := `{"id":"ask:p1","question":"Which page?","topic":"Landing page","options":["/dashboard","/home"],"previews":["# Dashboard\n` + "```go\\nx := 1\\n```" + `",""]}`
	if code, m := post(t, hs.URL+"/v1/asks", body); code != 200 {
		t.Fatalf("%d %v", code, m)
	}
	evs, _ := sv.st.Since(seq)
	var d Decision
	json.Unmarshal(evs[0].Data, &d)
	if d.Topic != "Landing page" || len(d.Previews) != 2 || !strings.Contains(d.Previews[0], "x := 1") || d.Previews[1] != "" {
		t.Fatalf("decision %+v", d)
	}
	if p := sv.Pending(); len(p) != 1 || p[0].Previews[0] != d.Previews[0] {
		t.Fatalf("pending %+v", p)
	}
}

func TestAskPreviewIsCapped(t *testing.T) {
	t.Parallel()
	_, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	big, _ := json.Marshal(strings.Repeat("a", api.PreviewMax+1))
	if code, _ := post(t, hs.URL+"/v1/asks", `{"id":"ask:p2","question":"Q?","options":["a"],"previews":[`+string(big)+`]}`); code != 400 {
		t.Fatalf("a preview over the cap got %d", code)
	}
	if code, _ := post(t, hs.URL+"/v1/asks", `{"id":"ask:p3","question":"Q?","options":["a"],"previews":["x","y"]}`); code != 400 {
		t.Fatalf("more previews than options got %d", code)
	}
}

// A stepped ask keeps its questions; the first one also fills the single-question fields.
func TestSteppedAskRoundTrip(t *testing.T) {
	t.Parallel()
	sv, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	body := `{"id":"ask:m1","questions":[{"question":"Which page?","topic":"Landing","options":["/a","/b"],"previews":["# A",""],"other":true},{"question":"Flag it?","options":["yes","no"]}]}`
	if code, m := post(t, hs.URL+"/v1/asks", body); code != 200 {
		t.Fatalf("%d %v", code, m)
	}
	p := sv.Pending()
	if len(p) != 1 || len(p[0].Questions) != 2 || p[0].Question != "Which page?" || p[0].Topic != "Landing" || p[0].Questions[0].Previews[0] != "# A" || !p[0].Questions[0].Other || p[0].Questions[1].Question != "Flag it?" {
		t.Fatalf("pending %+v", p)
	}
}

func TestSteppedAskLimits(t *testing.T) {
	t.Parallel()
	_, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	q := `{"question":"Q?","options":["a"]}`
	five := `{"id":"ask:m2","questions":[` + strings.Repeat(q+",", 4) + q + `]}`
	if code, _ := post(t, hs.URL+"/v1/asks", five); code != 400 {
		t.Fatalf("five questions got %d", code)
	}
	if code, _ := post(t, hs.URL+"/v1/asks", `{"id":"ask:m3","questions":[{"question":"","options":["a"]}]}`); code != 400 {
		t.Fatalf("an empty question got %d", code)
	}
}

func TestJoinAnswersMarksSkipped(t *testing.T) {
	t.Parallel()
	qs := []api.Question{{Question: "Which page?"}, {Question: "Flag it?"}, {Question: "Copy?"}}
	if got := api.JoinAnswers(qs, []string{"/home", "", "keep"}); got != "Which page? → /home\nFlag it? → skipped\nCopy? → keep" {
		t.Fatalf("%q", got)
	}
}

package daemon

import "testing"

type limitsEmit struct {
	streamEmit
	got []PlanLimits
}

func (r *limitsEmit) Limits(p PlanLimits) { r.got = append(r.got, p) }

func TestClaudeStreamReportsPlanLimits(t *testing.T) {
	t.Parallel()
	c := newClaudeStream()
	r := &limitsEmit{}
	ev := `{"type":"rate_limit_event","rate_limit_info":{"status":"allowed_warning","resetsAt":1796670000,"rateLimitType":"seven_day","utilization":0.94,` +
		`"unifiedWindows":{"five_hour":{"utilization":0.04,"resetsAt":1796605800,"status":"allowed"},"seven_day":{"utilization":0.94,"resetsAt":1796670000,"status":"allowed_warning"}}}}`
	if !c.line([]byte(ev), r) {
		t.Fatal("rate_limit_event not read as stream JSON")
	}
	if len(r.got) != 1 {
		t.Fatalf("got %d limit reports", len(r.got))
	}
	p := r.got[0]
	if p.FiveHour == nil || p.FiveHour.Utilization != 0.04 || p.FiveHour.ResetsAt != 1796605800 || p.SevenDay == nil || p.SevenDay.Status != "allowed_warning" {
		t.Fatalf("got %+v %+v", p.FiveHour, p.SevenDay)
	}
	c.line([]byte(`{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","rateLimitType":"five_hour","resetsAt":5,"utilization":0.5}}`), r)
	if len(r.got) != 2 || r.got[1].FiveHour == nil || r.got[1].FiveHour.Utilization != 0.5 || r.got[1].SevenDay != nil {
		t.Fatalf("single window: %+v", r.got)
	}
	c.line([]byte(`{"type":"rate_limit_event","rate_limit_info":{"status":"allowed"}}`), r)
	if len(r.got) != 2 {
		t.Fatal("an event with no window was reported")
	}
	c.line([]byte(ev), &streamEmit{})
}

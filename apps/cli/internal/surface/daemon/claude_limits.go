package daemon

import "encoding/json"

// KindSessionLimits is the plan's usage windows as claude last reported them (rate_limit_event),
// for the web's status bar above the composer.
const KindSessionLimits = "session_limits"

// PlanWindow is one plan window: the share used (0 to 1), when it resets (Unix seconds) and claude's status word.
type PlanWindow struct {
	Utilization float64 `json:"utilization"`
	ResetsAt    int64   `json:"resets_at,omitempty"`
	Status      string  `json:"status,omitempty"`
}

// PlanLimits is the 5-hour and weekly windows; a window claude did not report is nil.
type PlanLimits struct {
	FiveHour *PlanWindow `json:"five_hour,omitempty"`
	SevenDay *PlanWindow `json:"seven_day,omitempty"`
}

type rawWindow struct {
	Utilization *float64 `json:"utilization"`
	ResetsAt    int64    `json:"resetsAt"`
	Status      string   `json:"status"`
}

func (w rawWindow) window() *PlanWindow {
	if w.Utilization == nil {
		return nil
	}
	return &PlanWindow{*w.Utilization, w.ResetsAt, w.Status}
}

// planLimits reads a rate_limit_event line: its unifiedWindows when present, else the one window it names.
func planLimits(l []byte) (PlanLimits, bool) {
	var ev struct {
		Info struct {
			rawWindow
			Type    string               `json:"rateLimitType"`
			Windows map[string]rawWindow `json:"unifiedWindows"`
		} `json:"rate_limit_info"`
	}
	if json.Unmarshal(l, &ev) != nil {
		return PlanLimits{}, false
	}
	w := ev.Info.Windows
	if w == nil {
		w = map[string]rawWindow{ev.Info.Type: ev.Info.rawWindow}
	}
	p := PlanLimits{FiveHour: w["five_hour"].window(), SevenDay: w["seven_day"].window()}
	return p, p.FiveHour != nil || p.SevenDay != nil
}

package models

import (
	"context"
	"io"
)

// Window is one usage window an agent's own CLI reports for the signed-in account: how long it
// is, the share used (0 to 1) and when it resets (Unix seconds, 0 when the CLI does not say).
type Window struct {
	Minutes  int
	Used     float64
	ResetsAt int64
}

// CodexLimits asks `codex app-server` for the account's rate limits (account/rateLimits/read):
// the 5-hour and weekly windows of a ChatGPT plan. An account with no window gives none.
func CodexLimits(ctx context.Context) ([]Window, error) {
	return probeCommand(ctx, []string{"codex", "app-server"}, codexLimits)
}

func codexLimits(from io.Reader, to io.Writer) ([]Window, error) {
	call, err := codexRPC(from, to)
	if err != nil {
		return nil, err
	}
	type window struct {
		Used     *float64 `json:"usedPercent"`
		Minutes  int      `json:"windowDurationMins"`
		ResetsAt int64    `json:"resetsAt"`
	}
	var r struct {
		Limits struct {
			Primary, Secondary *window
		} `json:"rateLimits"`
	}
	if err := call(2, "account/rateLimits/read", map[string]any{}, &r); err != nil {
		return nil, err
	}
	var ws []Window
	for _, w := range []*window{r.Limits.Primary, r.Limits.Secondary} {
		if w != nil && w.Used != nil {
			ws = append(ws, Window{Minutes: w.Minutes, Used: *w.Used / 100, ResetsAt: w.ResetsAt})
		}
	}
	return ws, nil
}

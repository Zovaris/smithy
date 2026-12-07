package models

import (
	"strings"
	"testing"
)

func TestCodexLimitsReadsTheAccountWindows(t *testing.T) {
	t.Parallel()
	replies := strings.NewReader(`{"id":1,"result":{}}
{"method":"account/updated","params":{"planType":"plus"}}
{"id":2,"result":{"rateLimits":{"primary":{"usedPercent":31,"windowDurationMins":300,"resetsAt":1796680460},"secondary":{"usedPercent":1.5,"windowDurationMins":10080,"resetsAt":1797047581}}}}
`)
	var requests strings.Builder
	ws, err := codexLimits(replies, &requests)
	if err != nil || len(ws) != 2 {
		t.Fatalf("windows %+v, err %v", ws, err)
	}
	if ws[0] != (Window{Minutes: 300, Used: 0.31, ResetsAt: 1796680460}) || ws[1] != (Window{Minutes: 10080, Used: 0.015, ResetsAt: 1797047581}) {
		t.Fatalf("windows %+v", ws)
	}
	for _, want := range []string{"initialize", "initialized", "account/rateLimits/read"} {
		if !strings.Contains(requests.String(), want) {
			t.Errorf("missing %q in %s", want, requests.String())
		}
	}
}

func TestCodexLimitsWithoutWindowsIsEmptyNotZero(t *testing.T) {
	t.Parallel()
	ws, err := codexLimits(strings.NewReader(`{"id":1,"result":{}}
{"id":2,"result":{"rateLimits":{"primary":null,"secondary":null}}}
`), &strings.Builder{})
	if err != nil || len(ws) != 0 {
		t.Fatalf("an account with no window: %+v %v", ws, err)
	}
	if _, err := codexLimits(strings.NewReader(`{"id":1,"result":{}}
{"id":2,"error":{"message":"not signed in"}}
`), &strings.Builder{}); err == nil || !strings.Contains(err.Error(), "not signed in") {
		t.Fatalf("err %v", err)
	}
}

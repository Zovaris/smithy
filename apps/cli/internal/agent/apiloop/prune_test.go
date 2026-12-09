package apiloop

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
)

func echoCall(id, s string) ToolCall {
	return ToolCall{ID: id, Name: "echo", Args: json.RawMessage(`{"S":"` + s + `"}`)}
}

func forgetCall(id string, from, to int) ToolCall {
	b, _ := json.Marshal(map[string]int{"from": from, "to": to})
	return ToolCall{ID: id, Name: ForgetTool, Args: b}
}

func toolStep(cs ...ToolCall) step {
	var ps []Part
	for i := range cs {
		ps = append(ps, Part{ToolCall: &cs[i]})
	}
	return step{reply: Reply{Parts: ps, Stop: StopTool, Usage: usage.Usage{Input: 1}}}
}

func endStep() step {
	return step{reply: Reply{Parts: []Part{{Text: "ok"}}, Stop: StopEnd}}
}

func outputs(ms []Message) []string {
	var out []string
	for _, m := range ms {
		for _, p := range m.Parts {
			if p.ToolResult != nil {
				out = append(out, p.ToolResult.Output)
			}
		}
	}
	return out
}

func specNamed(ts []ToolSpec, n string) bool {
	for _, t := range ts {
		if t.Name == n {
			return true
		}
	}
	return false
}

func TestForgetResultsDropsARange(t *testing.T) {
	t.Parallel()
	p := &fakeProvider{steps: []step{
		toolStep(echoCall("1", "aaa")), toolStep(echoCall("2", "bbb")), toolStep(echoCall("3", "ccc")),
		toolStep(forgetCall("4", 1, 2)), endStep(),
	}}
	var r rec
	res, err := Run(context.Background(), p, Request{Messages: []Message{UserText("q")}}, echoTools{}, &r, Options{Sleep: noSleep})
	if err != nil {
		t.Fatal(err)
	}
	got := outputs(res.Messages)
	if len(got) != 4 || got[0] != ForgottenNote || got[1] != ForgottenNote || got[2] != "ccc" || !strings.Contains(got[3], "forgot 2") {
		t.Fatalf("outputs %q", got)
	}
	if !specNamed(p.seen[0].Tools, ForgetTool) {
		t.Fatalf("forget_results not offered: %+v", p.seen[0].Tools)
	}
}

func TestForgetResultsRevertsWhenProviderRejectsTheHistory(t *testing.T) {
	t.Parallel()
	p := &fakeProvider{steps: []step{
		toolStep(echoCall("1", "aaa")), toolStep(forgetCall("2", 1, 1)),
		{err: &StatusError{Code: 400}}, endStep(),
	}}
	var r rec
	res, err := Run(context.Background(), p, Request{Messages: []Message{UserText("q")}}, echoTools{}, &r, Options{Sleep: noSleep})
	if err != nil {
		t.Fatal(err)
	}
	got := outputs(res.Messages)
	if len(got) != 2 || got[0] != "aaa" || !strings.Contains(got[1], "reverted") {
		t.Fatalf("outputs %q", got)
	}
	retry := outputs(p.seen[3].Messages)
	if len(retry) != 2 || retry[0] != "aaa" {
		t.Fatalf("retry sent %q", retry)
	}
}

func TestForgetResultsBadRange(t *testing.T) {
	t.Parallel()
	p := &fakeProvider{steps: []step{toolStep(echoCall("1", "aaa")), toolStep(forgetCall("2", 2, 1)), endStep()}}
	var r rec
	res, _ := Run(context.Background(), p, Request{Messages: []Message{UserText("q")}}, echoTools{}, &r, Options{Sleep: noSleep})
	got := outputs(res.Messages)
	if got[0] != "aaa" || !res.Messages[len(res.Messages)-2].Parts[0].ToolResult.IsError {
		t.Fatalf("outputs %q", got)
	}
}

func TestTwoForgetsInOneReplyBothRevert(t *testing.T) {
	p := &fakeProvider{steps: []step{
		toolStep(echoCall("1", "aaa"), echoCall("2", "bbb")),
		toolStep(forgetCall("3", 1, 1), forgetCall("4", 2, 2)),
		{err: &StatusError{Code: 400}}, endStep(),
	}}
	var r rec
	res, err := Run(context.Background(), p, Request{Messages: []Message{UserText("q")}}, echoTools{}, &r, Options{Sleep: noSleep})
	if err != nil {
		t.Fatal(err)
	}
	retry := outputs(p.seen[3].Messages)
	if len(retry) < 2 || retry[0] != "aaa" || retry[1] != "bbb" {
		t.Fatalf("rejected history not fully restored, retry sent %q", retry)
	}
	_ = res
}

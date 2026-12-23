package connect

import (
	"context"
	"encoding/json"
	"testing"
)

func slackEnv(t *testing.T, s string) slackEnvelope {
	var e slackEnvelope
	if err := json.Unmarshal([]byte(s), &e); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestSlackChatChannelInbound(t *testing.T) {
	t.Parallel()
	s := &Slack{Channels: []Channel{{App: "slack", ID: "C111111", Mode: ModeNotify, Users: []string{"U1"}},
		{App: "slack", ID: "C222222", Mode: ModeChat, Users: []string{"U1"}}}}
	top := s.inbound(slackEnv(t, `{"type":"events_api","payload":{"event":{"type":"message","user":"U1","channel":"C222222","text":"build it","ts":"10.1"}}}`))
	if len(top) != 1 || top[0].Channel != "C222222" || top[0].Thread != "10.1" || top[0].Ref != "10.1" {
		t.Fatalf("top %+v", top)
	}
	rep := s.inbound(slackEnv(t, `{"type":"events_api","payload":{"event":{"type":"message","user":"U1","channel":"C222222","text":"more","ts":"11.1","thread_ts":"10.1"}}}`))
	if len(rep) != 1 || rep[0].Channel != "C222222" || rep[0].Thread != "10.1" {
		t.Fatalf("reply %+v", rep)
	}
	if x := s.inbound(slackEnv(t, `{"type":"events_api","payload":{"event":{"type":"message","user":"U9","channel":"C222222","text":"x","ts":"12.1"}}}`)); len(x) != 0 {
		t.Fatalf("stranger %+v", x)
	}
	btn := s.inbound(slackEnv(t, `{"type":"interactive","payload":{"type":"block_actions","user":{"id":"U1"},"channel":{"id":"C222222"},"message":{"ts":"13.1"},"actions":[{"value":"ab:0"}]}}`))
	if len(btn) != 1 || btn[0].Ref != "13.1" || btn[0].Channel != "C222222" {
		t.Fatalf("button %+v", btn)
	}
	if th, err := s.StartChat(context.Background(), "C222222", top[0], "x"); err != nil || th != "10.1" {
		t.Fatal(th, err)
	}
}

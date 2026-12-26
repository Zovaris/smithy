package connect

import (
	"context"
	"encoding/json"
	"testing"
)

func dEv(t string, d string) dEvent { return dEvent{T: t, D: json.RawMessage(d)} }

func TestDiscordChatChannel(t *testing.T) {
	t.Parallel()
	a := &restAPI{}
	d := dc(t, a)
	d.Channels = append(d.Channels, Channel{Name: "chat", App: "discord", ID: "600", Mode: ModeChat, Users: []string{"5"}})
	d.guilds = map[string]string{"500": "42", "600": "42"}
	in, ok := d.event(dEv("MESSAGE_CREATE", `{"id":"801","channel_id":"600","guild_id":"42","author":{"id":"5"},"content":"start this"}`), nil)
	if !ok || in.Channel != "600" || in.Thread != "" || in.Ref != "801" {
		t.Fatalf("top-level %+v", in)
	}
	if _, ok := d.event(dEv("MESSAGE_CREATE", `{"id":"802","channel_id":"600","guild_id":"42","author":{"id":"6"},"content":"stranger"}`), nil); ok {
		t.Fatal("stranger counted")
	}
	r, ok := d.event(dEv("MESSAGE_CREATE", `{"id":"803","channel_id":"500","guild_id":"42","author":{"id":"5"},"content":"mine","message_reference":{"message_id":"900","channel_id":"500"}}`), nil)
	if !ok || r.ReplyTo != "500/900" || r.Channel != "500" {
		t.Fatalf("reply %+v", r)
	}
	th, err := d.StartChat(context.Background(), "600", in, "start this")
	if err != nil || th != "700" || a.calls[len(a.calls)-1] != "POST /channels/600/messages/801/threads" {
		t.Fatalf("%q %v %v", th, err, a.calls)
	}
	if _, err := d.Send(context.Background(), "600", "", Note{Title: "t"}, nil); err != nil || a.calls[len(a.calls)-1] != "POST /channels/600/messages" {
		t.Fatalf("%v %v", err, a.calls)
	}
}

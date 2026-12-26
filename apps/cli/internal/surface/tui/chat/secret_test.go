package chat

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
)

func secretAsk(id string) api.Decision {
	return api.Decision{ID: "secret:" + id, Options: []string{"approve", "deny"}, Asked: time.Now(),
		Question: "Allow POST api.linear.app/graphql with the key linear and a body of 85 bytes, not shown?\nAsked by worker b1/i1 in /code/shop. Denied at 14:05:00 if nobody answers."}
}

func TestSecretCardStartsOnDenyAndTakesNoWords(t *testing.T) {
	t.Parallel()
	m, got := askScene()
	m.pending = []api.Decision{secretAsk("a1")}
	m = chatStep(m, ckey("enter"))
	out := screen(m)
	for _, s := range []string{"api.linear.app/graphql", "Asked by worker b1/i1", "approve", "deny"} {
		if !strings.Contains(out, s) {
			t.Fatalf("card missing %q:\n%s", s, out)
		}
	}
	if strings.Contains(out, "Type your own answer") {
		t.Fatal("a call with a stored key takes only its options")
	}
	m = chatStep(m, ckey("x"))
	chatStep(m, ckey("enter"))
	if len(*got) != 1 || (*got)[0] != "secret:a1=deny" {
		t.Fatalf("a stray enter must deny: %v", *got)
	}
}

func TestARefusedApprovalIsSeen(t *testing.T) {
	t.Parallel()
	m, _ := askScene()
	m.pending = []api.Decision{secretAsk("a1")}
	m = chatStep(m, ckey("enter"))
	m = chatStep(m, chatDecidedMsg{id: "secret:a1", err: errors.New("already closed")})
	if out := screen(m); m.overlay != overlayNone || len(m.pending) != 1 || !strings.Contains(out, "not approved: already closed") {
		t.Fatalf("the refusal is hidden:\n%s", out)
	}
}

func TestApproveSecretOnThisMachine(t *testing.T) {
	t.Setenv("SMITHY_HOME", filepath.Join(t.TempDir(), "h"))
	if err := approveSecret("secret:a1", ""); err == nil {
		t.Fatal("an ask nobody made")
	}
	events.AppendProxy(events.Event{Kind: "secret_ask", ID: "a1", Until: time.Now().Add(time.Minute)})
	if err := approveSecret("secret:a1", "CLAUDECODE"); err == nil {
		t.Fatal("approved inside an agent")
	}
	if e, _ := events.SecretAnswer("a1"); e != nil {
		t.Fatalf("answered: %+v", e)
	}
	if err := approveSecret("secret:a1", ""); err != nil {
		t.Fatal(err)
	}
	if e, _ := events.SecretAnswer("a1"); e == nil || !events.Approved(*e) || e.Source != "tui" {
		t.Fatalf("%+v", e)
	}
	if err := approveSecret("secret:a1", ""); err == nil || !strings.Contains(err.Error(), "already closed: approved") {
		t.Fatalf("a second answer: %v", err)
	}
}

func TestAttachShowsTheWholeSecretQuestion(t *testing.T) {
	t.Parallel()
	m := attachView{th: newChatScene().th, width: 44, pending: []api.Decision{secretAsk("a1")}}
	out := strings.Join(strings.Fields(m.View().Content), " ")
	if !strings.Contains(out, "85 bytes") || !strings.Contains(out, "worker b1/i1") {
		t.Fatal(out)
	}
}

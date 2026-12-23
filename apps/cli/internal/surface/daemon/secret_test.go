package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
)

// askKey logs a proxy ask and lets sv read it, as the proxy and the tail do.
func askKey(t *testing.T, sv *Server, id string, until time.Time) {
	t.Helper()
	e := events.Event{T: time.Now(), Kind: "secret_ask", ID: id, Detail: "POST api.linear.app/graphql with the key linear and a body of 85 bytes, not shown",
		From: "worker b1/i1 in /code/shop", Until: until}
	if err := events.AppendProxy(e); err != nil {
		t.Fatal(err)
	}
	sv.Ingest(e, ProxySource)
}

func soon() time.Time { return time.Now().Add(time.Minute) }

// said is the answer the proxy reads for id: approved, denied or "" while it waits.
func said(t *testing.T, id string) string {
	t.Helper()
	e, err := events.SecretAnswer(id)
	if err != nil {
		t.Fatal(err)
	}
	if e == nil {
		return ""
	}
	return strings.TrimPrefix(e.Kind, "secret_")
}

func TestSecretQuestionSaysWhatWhoAndUntilWhen(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	sv := wired(t, filepath.Join(t.TempDir(), "s.db"))
	askKey(t, sv, "q1", soon())
	p := sv.Pending()
	if len(p) != 1 || !strings.HasPrefix(p[0].Question, "Allow POST api.linear.app/graphql with the key linear and a body of 85 bytes, not shown?\nAsked by worker b1/i1 in /code/shop. Denied at ") {
		t.Fatalf("%+v", p)
	}
	askKey(t, sv, "q2", time.Now().Add(-time.Second))
	if len(sv.Pending()) != 1 {
		t.Fatal("an ask past its deadline is asked")
	}
}

// No caller of the API approves, whoever it says it is: an agent can hold any of these.
func TestTheAPINeverApprovesASecret(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	sv, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	dev, _ := pairDevice(t, sv, "phone", ScopeRW)
	askKey(t, sv, "a1", soon())
	post := func(answer string, h map[string]string) (int, string) {
		return status(t, do(t, "POST", hs.URL+"/v1/decisions", `{"id":"secret:a1","answer":"`+answer+`"}`, h))
	}
	for name, h := range map[string]map[string]string{"the daemon token": auth, "a paired device": bearer(dev), "a tailnet login": {LoginHeader: "me@example.com"}} {
		for _, a := range []string{"approve", "Approve", "yes"} {
			if code, b := post(a, h); code != 403 || !strings.Contains(b, "smithy proxy approve a1") {
				t.Errorf("%s says %s: %d %s", name, a, code, b)
			}
		}
	}
	if code, _ := post("approve", nil); code != 401 {
		t.Errorf("no token: %d", code)
	}
	// Nor does a new decision under that id, a message to a session or a session's shell.
	do(t, "POST", hs.URL+"/v1/ask", `{"id":"secret:a1","question":"ok?","options":["approve"]}`, auth).Body.Close()
	do(t, "POST", hs.URL+"/v1/chat/input", `{"session":"secret:a1","text":"approve"}`, auth).Body.Close()
	if got := said(t, "a1"); got != "" || len(sv.Pending()) != 1 {
		t.Fatalf("the API answered: %q", got)
	}
	if code, b := post("deny", bearer(dev)); code != 200 {
		t.Fatalf("a denial is always taken: %d %s", code, b)
	}
	if said(t, "a1") != "denied" {
		t.Fatal("the denial did not reach the proxy")
	}
}

func TestSecretAnswerHoldsAcrossPlaces(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	sv := wired(t, filepath.Join(t.TempDir(), "s.db"))
	tail := &Tail{Path: events.ProxyFile(), Source: ProxySource}

	// Answered in a terminal: the question closes here, with who answered.
	askKey(t, sv, "t1", soon())
	if _, won, err := events.AnswerSecret("t1", false, "smithy proxy"); !won || err != nil {
		t.Fatal(won, err)
	}
	// Before the daemon reads it, a tap on approve hears the answer that was first.
	if o, err := sv.Answer("secret:t1", "approve", "telegram:5"); err != nil || o.Won || o.Answer != "deny" || o.By != "smithy proxy" {
		t.Fatalf("%+v %v", o, err)
	}
	askKey(t, sv, "t2", soon())
	events.AnswerSecret("t2", true, "tui")
	if err := sv.TailOnce(tail); err != nil {
		t.Fatal(err)
	}
	if len(sv.Pending()) != 0 {
		t.Fatalf("still open: %+v", sv.Pending())
	}

	// Answered here: a terminal is too late, and a second answer changes nothing.
	askKey(t, sv, "t3", soon())
	if o, err := sv.Answer("secret:t3", "approve", "telegram:5"); err != nil || !o.Won || o.By != "telegram:5" {
		t.Fatalf("%+v %v", o, err)
	}
	if _, won, _ := events.AnswerSecret("t3", false, "smithy proxy"); won {
		t.Fatal("answered twice")
	}
	if o, _ := sv.Answer("secret:t3", "deny", "telegram:5"); o.Won || o.Answer != "approve" {
		t.Fatalf("%+v", o)
	}
	if said(t, "t3") != "approved" {
		t.Fatal(said(t, "t3"))
	}
	if _, err := sv.Answer("secret:none", "approve", "me"); err == nil {
		t.Fatal("an unknown ask was answered")
	}
	askKey(t, sv, "t4", soon())
	if _, err := sv.Answer("secret:t4", "yes", "me"); err == nil || said(t, "t4") != "" {
		t.Fatal("an answer that is no option was taken")
	}
}

func TestSecretTimeoutDeniesAlsoWithoutItsAsker(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	db := filepath.Join(t.TempDir(), "s.db")
	sv := wired(t, db)
	askKey(t, sv, "x1", time.Now().Add(200*time.Millisecond))
	time.Sleep(250 * time.Millisecond)
	if o, err := sv.Answer("secret:x1", "approve", "telegram:5"); err != nil || o.Won || o.Answer != "deny" || o.By != "timeout" {
		t.Fatalf("late: %+v %v", o, err)
	}
	askKey(t, sv, "x2", soon())
	sv.st.Close()
	sv = wired(t, db) // the daemon restarts, the proxy is gone
	sv.expireSecrets(time.Now())
	if len(sv.Pending()) != 1 {
		t.Fatal("closed before its time")
	}
	sv.Append(KindAsked, "", Decision{ID: "secret:old", Question: "Allow?", Options: []string{"approve", "deny"}, Asked: time.Now()})
	sv.expireSecrets(time.Now().Add(2 * time.Minute))
	if p := sv.Pending(); len(p) != 0 {
		t.Fatalf("still open: %+v", p)
	}
	if said(t, "x2") != "denied" {
		t.Fatal("an expired ask is not denied")
	}
}

// telegramAPI is the Bot API as this test needs it: it numbers what is sent and serves updates once.
type telegramAPI struct {
	mu      sync.Mutex
	sent    []map[string]string // sendMessage and editMessageText forms, with their method
	updates []string
	update  int
}

func (a *telegramAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	_ = r.ParseForm()
	switch m := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]; m {
	case "sendMessage", "editMessageText":
		a.sent = append(a.sent, map[string]string{"method": m, "text": r.PostForm.Get("text"), "markup": r.PostForm.Get("reply_markup")})
		fmt.Fprintf(w, `{"ok":true,"result":{"message_id":%d}}`, 100+len(a.sent))
	case "getUpdates":
		fmt.Fprintf(w, `{"ok":true,"result":[%s]}`, strings.Join(a.updates, ","))
		a.updates = nil
	default:
		_, _ = w.Write([]byte(`{"ok":true,"result":true}`))
	}
}

// tap queues a press of the button with data on message ref by user.
func (a *telegramAPI) tap(user, ref int, data string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.update++
	a.updates = append(a.updates, fmt.Sprintf(`{"update_id":%d,"callback_query":{"id":"c","from":{"id":%d},"data":%q,"message":{"message_id":%d,"chat":{"id":-100500}}}}`, a.update, user, data, ref))
}

func TestSecretApprovedFromTelegram(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	t.Setenv("SMITHY_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	t.Setenv("TELEGRAM_API_KEY", "123456:"+strings.Repeat("a", 35))
	if err := config.Set(config.UserFile(), config.ChannelsKey, `[{"name":"alerts","app":"telegram","channel":"-100500","mode":"notify","users":["5"]}]`); err != nil {
		t.Fatal(err)
	}
	sv := wired(t, filepath.Join(t.TempDir(), "s.db"))
	conns, err := connect.FromConfig()
	if err != nil || len(conns) != 1 {
		t.Fatalf("%d channels: %v", len(conns), err)
	}
	api := &telegramAPI{}
	srv := httptest.NewServer(api)
	t.Cleanup(srv.Close)
	room := conns[0].(*connect.Room)
	bot := room.Bot.(*connect.Telegram)
	bot.Base = srv.URL
	h := &connect.Hub{Conns: conns, File: connect.File(), Kinds: inboxKinds, Input: sv.Input, Free: FreeAnswer,
		Answer: func(id, a, by string) error { _, err := sv.Answer(id, a, by); return err }}
	ctx := context.Background()
	notes := func() {
		t.Helper()
		if err := sv.NotesOnce(ctx, h); err != nil {
			t.Fatal(err)
		}
	}
	receive := func() {
		t.Helper()
		ins, err := bot.Receive(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, in := range ins {
			h.Handle(ctx, room, in)
		}
	}
	// ask sends the question and returns its message id and its buttons' data.
	ask := func(id string) (int, []string) {
		t.Helper()
		askKey(t, sv, id, soon())
		notes()
		m := api.sent[len(api.sent)-1]
		if m["method"] != "sendMessage" || !strings.Contains(m["text"], "POST api.linear.app/graphql with the key linear") || !strings.Contains(m["text"], "Asked by worker b1/i1") {
			t.Fatalf("question: %+v", m)
		}
		var kb struct {
			Rows [][]struct {
				Text string `json:"text"`
				Data string `json:"callback_data"`
			} `json:"inline_keyboard"`
		}
		if json.Unmarshal([]byte(m["markup"]), &kb) != nil || len(kb.Rows) != 2 || kb.Rows[0][0].Text != "approve" || kb.Rows[1][0].Text != "deny" {
			t.Fatalf("buttons: %s", m["markup"])
		}
		return 100 + len(api.sent), []string{kb.Rows[0][0].Data, kb.Rows[1][0].Data}
	}
	notes()

	ref, b := ask("0123456789abcdef")
	api.tap(8, ref, b[0])               // not in users
	api.tap(5, ref+1, b[0])             // another message
	api.tap(5, ref, "0123456789abc:0")  // a made-up button
	api.tap(5, ref, "0123456789abcdef") // the ask's own id
	receive()
	if got := said(t, "0123456789abcdef"); got != "" {
		t.Fatalf("a forged press %s it", got)
	}
	api.tap(5, ref, b[0])
	api.tap(5, ref, b[1]) // and a second press
	receive()
	if got := said(t, "0123456789abcdef"); got != "approved" {
		t.Fatalf("a listed user's approve: %q", got)
	}
	notes()
	if m := api.sent[len(api.sent)-1]; m["method"] != "editMessageText" || m["markup"] != "" || !strings.Contains(m["text"], "Answered: approve (by someone on Telegram)") {
		t.Fatalf("the message is not closed: %+v", m)
	}

	// Denied in a terminal: the message closes, and its buttons do nothing any more.
	ref, b = ask("fedcba9876543210")
	events.AnswerSecret("fedcba9876543210", false, "smithy proxy")
	if err := sv.TailOnce(&Tail{Path: events.ProxyFile(), Source: ProxySource}); err != nil {
		t.Fatal(err)
	}
	notes()
	if m := api.sent[len(api.sent)-1]; m["method"] != "editMessageText" || !strings.Contains(m["text"], "Answered: deny (by smithy proxy)") {
		t.Fatalf("the message stays open: %+v", m)
	}
	api.tap(5, ref, b[0])
	receive()
	if got := said(t, "fedcba9876543210"); got != "denied" {
		t.Fatalf("a late press changed the answer to %q", got)
	}
}

func TestASavedServersSecretIsOnlyDeniedFromHere(t *testing.T) {
	t.Parallel()
	r := &rec{}
	var got connect.Note
	h := &connect.Hub{Conns: []connect.Connector{noteRec{r, &got}}, File: filepath.Join(t.TempDir(), "c.json")}
	noteEvent(context.Background(), h, "vps", map[string]string{}, ev(t, KindAsked, "", Decision{ID: "secret:a1", Question: "Allow POST x?", Options: []string{"approve", "deny"}}))
	if strings.Join(got.Options, ",") != "deny" || !strings.Contains(got.Text, "smithy proxy approve a1") {
		t.Fatalf("%+v", got)
	}
}

type noteRec struct {
	*rec
	n *connect.Note
}

func (r noteRec) Send(ctx context.Context, th string, n connect.Note, b []connect.Button) (string, error) {
	*r.n = n
	return r.rec.Send(ctx, th, n, b)
}

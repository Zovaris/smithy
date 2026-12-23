package proxy

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/guard"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/harness"
	"github.com/Zovaris/smithy/apps/cli/internal/data/auth"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// Usage is the text for `smithy proxy --help`.
const Usage = `usage: smithy proxy serve [--addr 127.0.0.1:8877] [--allow host,...] [--ask-timeout 5m] | approve <id> | deny <id>
serve runs the egress proxy natively on this machine (loopback by default; no container needed):
CONNECT only to --allow hosts on 443, and
/s/<secret>/<path> sends a key bound with smithy auth bind to its host. A write held by an ask
secret waits for you: answer it in the TUI, in a chat app or here by its id, once; else it is denied
after --ask-timeout. approve and deny refuse to run inside an agent.`

var askID = regexp.MustCompile(`^[0-9a-f]{16}$`)

// EventsApprover holds an ask until someone answers it (smithy proxy approve|deny, the TUI or a chat
// app: all through events.AnswerSecret), denying it after timeout. from says who asks and session is
// the daemon session it comes from ("" none).
func EventsApprover(timeout, poll time.Duration, from, session string) func(context.Context, Ask) bool {
	return func(ctx context.Context, a Ask) bool {
		b := make([]byte, 8)
		rand.Read(b)
		id := hex.EncodeToString(b)
		now := time.Now()
		if events.AppendProxy(events.Event{T: now, Kind: "secret_ask", ID: id, Detail: a.String(), From: from, Session: session, Until: now.Add(timeout).UTC()}) != nil {
			return false
		}
		end := time.NewTimer(timeout)
		defer end.Stop()
		t := time.NewTicker(poll)
		defer t.Stop()
		for {
			if e, _ := events.SecretAnswer(id); e != nil {
				return events.Approved(*e)
			}
			select {
			case <-ctx.Done(): // the caller is gone, so an approval has nothing to let through
				_, _, _ = events.AnswerSecret(id, false, "the asker, which stopped waiting")
				return false
			case <-end.C:
				// The answer that came first holds, also one given in the last poll.
				e, _, err := events.AnswerSecret(id, false, "timeout")
				return err == nil && events.Approved(e)
			case <-t.C:
			}
		}
	}
}

// maxPath is the most of a path and its query the question shows.
const maxPath = 300

// String is what the user is asked to approve: method, host, path with its query, key and the size
// of the body. The path is printable ASCII with the key taken out, and says so when it is cut.
func (a Ask) String() string {
	var b strings.Builder
	for _, c := range []byte(a.Path) {
		if c <= ' ' || c >= 0x7f {
			fmt.Fprintf(&b, "%%%02X", c)
		} else {
			b.WriteByte(c)
		}
	}
	p := b.String()
	if n := len(p) - maxPath; n > 0 {
		p = fmt.Sprintf("%s… (cut: %d more characters)", p[:maxPath], n)
	}
	s := a.Method + " " + a.Host + p + " with the key " + a.Name
	switch {
	case a.Body > 0:
		s += fmt.Sprintf(" and a body of %d bytes, not shown", a.Body)
	case a.Body < 0:
		s += " and a body of unknown size, not shown"
	}
	return s
}

// DefaultDomains are the hosts a proxied worker always reaches: GitHub, the harnesses' model APIs
// and the package registries; auto.sandbox_domains adds more.
var DefaultDomains = []string{"github.com", "api.github.com", "codeload.github.com", "uploads.github.com", "objects.githubusercontent.com", "raw.githubusercontent.com",
	"api.anthropic.com", "api.openai.com", "chatgpt.com", "opencode.ai", "*.opencode.ai", "models.dev",
	"registry.npmjs.org", "proxy.golang.org", "sum.golang.org", "pypi.org", "files.pythonhosted.org"}

// Main runs `smithy proxy`.
func Main(args []string, stdout, stderr io.Writer) int {
	fail := func(code int, err error) int {
		fmt.Fprintln(stderr, "smithy proxy:", err)
		return code
	}
	switch {
	case len(args) == 2 && (args[0] == "approve" || args[0] == "deny"):
		// Answers come from the user, never from an agent or what the daemon runs for one.
		if v := harness.UnderAgent(); v != "" {
			return fail(1, fmt.Errorf("%s refused: this shell belongs to an agent or to smithy daemon (%s is set); answer from the TUI, a chat app or a terminal of your own", args[0], v))
		}
		if !askID.MatchString(args[1]) {
			return fail(2, fmt.Errorf("bad id %q", args[1]))
		}
		e, won, err := events.AnswerSecret(args[1], args[0] == "approve", "smithy proxy")
		if err != nil {
			return fail(1, fmt.Errorf("%s: %w", args[1], err))
		}
		if !won {
			return fail(1, fmt.Errorf("%s was already closed: %s, %s", args[1], strings.TrimPrefix(e.Kind, "secret_"), cmp.Or(text.Clean(e.Detail), "answered")))
		}
		fmt.Fprintln(stdout, e.Kind, args[1])
		return 0
	case len(args) >= 1 && args[0] == "serve":
		addr, allow, timeout := DefaultAddr, DefaultDomains, 5*time.Minute
		for rest := args[1:]; len(rest) > 0; rest = rest[2:] {
			if len(rest) < 2 {
				return fail(2, fmt.Errorf("%s needs a value", rest[0]))
			}
			switch rest[0] {
			case "--addr":
				addr = rest[1]
			case "--allow":
				allow = nil
				for _, h := range strings.Split(rest[1], ",") {
					if h = strings.TrimSpace(h); h != "" {
						allow = append(allow, h)
					}
				}
			case "--ask-timeout":
				d, err := time.ParseDuration(rest[1])
				if err != nil || d <= 0 {
					return fail(2, fmt.Errorf("bad --ask-timeout %q", rest[1]))
				}
				timeout = d
			default:
				return fail(2, fmt.Errorf("unknown flag %s", rest[0]))
			}
		}
		p := &Proxy{Allow: allow, Secrets: auth.Secret, Approve: EventsApprover(timeout, time.Second, "a program using smithy proxy serve", ""),
			Guard: func(ctx context.Context, host string) (bool, string) { return guard.HookGuard().CheckFetch(ctx, host) },
			Log: func(e Entry) {
				line := fmt.Sprintf("%s %s %s %s %d", e.Kind, e.Name, e.Method, e.Host, e.Status)
				fmt.Fprintln(stderr, time.Now().UTC().Format(time.RFC3339), line)
				if e.Status >= 400 {
					_ = events.AppendProxy(events.Event{Kind: "proxy_denied", Detail: line})
				}
			}}
		fmt.Fprintf(stderr, "smithy proxy: listening on %s, %d allowed hosts\n", addr, len(allow))
		srv := &http.Server{Addr: addr, Handler: p, ReadHeaderTimeout: 30 * time.Second}
		return fail(1, srv.ListenAndServe())
	}
	fmt.Fprintln(stderr, Usage)
	return 2
}

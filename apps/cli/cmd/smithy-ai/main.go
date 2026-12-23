// Command smithy-ai runs one provider call for smithy: it reads an aiwire.Call from stdin and
// streams aiwire.Events to stdout. It is the only binary that links the provider clients.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/aihost"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/aiwire"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop"
)

func main() { os.Exit(run(os.Stdin, os.Stdout, os.Stderr)) }

func run(in io.Reader, out io.Writer, errw io.Writer) int {
	var c aiwire.Call
	if err := json.NewDecoder(in).Decode(&c); err != nil {
		fmt.Fprintln(errw, "smithy-ai: read the call:", err)
		return 2
	}
	bw := bufio.NewWriter(out)
	w := aiwire.NewWriter(bw)
	// each event is flushed at once, so streamed text reaches the user as it arrives
	send := func(e aiwire.Event) error {
		if err := w.Send(e); err != nil {
			return err
		}
		return bw.Flush()
	}
	p, err := aihost.Open(c.Provider, c.Key, c.BaseURL)
	if err != nil {
		return fail(send, err)
	}
	reply, err := p.Stream(context.Background(), c.Request, func(t string) {
		_ = send(aiwire.Event{Type: "text", Text: t})
	})
	if err != nil {
		return fail(send, err)
	}
	if err := send(aiwire.Event{Type: "done", Reply: &reply}); err != nil {
		return 1
	}
	return 0
}

// fail reports err as the call's one error event; a provider HTTP error keeps its code and
// Retry-After, so smithy retries it exactly as it would in-process.
func fail(send func(aiwire.Event) error, err error) int {
	e := &aiwire.Error{Message: err.Error()}
	var se *apiloop.StatusError
	if errors.As(err, &se) {
		e.Code = se.Code
		e.RetryAfterMS = se.RetryAfter.Milliseconds()
	}
	_ = send(aiwire.Event{Type: "error", Error: e})
	return 1
}

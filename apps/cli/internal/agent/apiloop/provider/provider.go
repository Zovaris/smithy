// Package provider reaches a model through the smithy-ai helper: the provider clients live in
// that binary, so smithy itself links none of them. Each call starts the helper, sends it the
// request on stdin and streams its events back (see aiwire).
package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/aiwire"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop"
)

// DefaultMaxTokens caps one reply when the request sets none. The helper applies it.
const DefaultMaxTokens = 16384

// New builds a provider for name (a preset or a custom provider, apiloop.Lookup) with key; baseURL
// overrides the endpoint ("" = the provider's own). It fails when the smithy-ai helper can't be
// found, so the error shows before a turn starts.
func New(name, key, baseURL string) (apiloop.Provider, error) {
	if _, ok := apiloop.Lookup(name); !ok {
		return nil, fmt.Errorf("unknown provider %q", name)
	}
	bin := Find()
	if bin == "" {
		return nil, fmt.Errorf("%s not found: reinstall smithy (it ships next to smithy), or set SMITHY_AI", aiwire.Name)
	}
	return remote{bin: bin, call: aiwire.Call{Provider: name, Key: key, BaseURL: baseURL}}, nil
}

// Find is the helper's path: SMITHY_AI when set, else the copy next to this executable, else PATH.
func Find() string {
	if env := os.Getenv("SMITHY_AI"); env != "" {
		// an override that doesn't exist is "not found", so New fails before a turn starts
		if fi, err := os.Stat(env); err == nil && fi.Mode().IsRegular() {
			return env
		}
		return ""
	}
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), aiwire.Name+exeSuffix())
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() {
			return p
		}
	}
	if p, err := exec.LookPath(aiwire.Name); err == nil {
		return p
	}
	return ""
}

func exeSuffix() string {
	if strings.HasSuffix(os.Args[0], ".exe") {
		return ".exe"
	}
	return ""
}

// remote runs one call through the helper per Stream.
type remote struct {
	bin  string
	call aiwire.Call
}

func (p remote) Stream(ctx context.Context, r apiloop.Request, onText func(string)) (apiloop.Reply, error) {
	c := p.call
	c.Request = r
	in, err := json.Marshal(c)
	if err != nil {
		return apiloop.Reply{}, err
	}
	cmd := exec.CommandContext(ctx, p.bin)
	cmd.Stdin = bytes.NewReader(in)
	var errb limited
	errb.max = 4096
	cmd.Stderr = &errb
	out, err := cmd.StdoutPipe()
	if err != nil {
		return apiloop.Reply{}, err
	}
	if err := cmd.Start(); err != nil {
		return apiloop.Reply{}, fmt.Errorf("%s: %w", aiwire.Name, err)
	}

	var reply *apiloop.Reply
	var fail error
	readErr := aiwire.ReadEvents(out, func(e aiwire.Event) error {
		switch e.Type {
		case "text":
			if onText != nil {
				onText(e.Text)
			}
		case "done":
			reply = e.Reply
			return io.EOF // the helper exits after done; nothing more to read
		case "error":
			fail = wireError(e.Error)
			return io.EOF
		}
		return nil
	})
	if readErr != nil && !errors.Is(readErr, io.EOF) {
		_ = cmd.Process.Kill()
	}
	waitErr := cmd.Wait()
	switch {
	case ctx.Err() != nil:
		return apiloop.Reply{}, ctx.Err()
	case fail != nil:
		return apiloop.Reply{}, fail
	case reply != nil:
		return *reply, nil
	case readErr != nil && !errors.Is(readErr, io.EOF):
		return apiloop.Reply{}, readErr
	}
	msg := strings.TrimSpace(errb.b.String())
	if waitErr != nil {
		return apiloop.Reply{}, fmt.Errorf("%s ended without a reply: %w: %s", aiwire.Name, waitErr, msg)
	}
	return apiloop.Reply{}, fmt.Errorf("%s ended without a reply: %s", aiwire.Name, msg)
}

// wireError turns the helper's error back into the error the loop expects: a provider HTTP error
// keeps its status and Retry-After, so 429 and 5xx retry as they do in-process.
func wireError(e *aiwire.Error) error {
	if e == nil {
		return errors.New("smithy-ai: unknown error")
	}
	if e.Code == 0 {
		return errors.New(e.Message)
	}
	return &apiloop.StatusError{Code: e.Code, RetryAfter: e.RetryAfter(), Err: errors.New(e.Message)}
}

// limited keeps the first max bytes of what is written to it, for the helper's stderr.
type limited struct {
	b   bytes.Buffer
	max int
}

func (l *limited) Write(p []byte) (int, error) {
	if room := l.max - l.b.Len(); room > 0 {
		l.b.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}

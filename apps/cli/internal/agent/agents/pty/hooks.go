// Package pty is the harness ladder's third rung: a terminal-only harness runs as a child in a
// pseudo-terminal, and its status (working, waiting for permission, done) is posted to the daemon
// with a token that belongs to that one task.
package pty

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// The states a hook reports.
const (
	Working = "working"
	Waiting = "waiting"
	Done    = "done"
)

// The variables a PTY child gets: where to post and the token that is valid only for its task.
const (
	URLEnv   = "SMITHY_HOOK_URL"
	TokenEnv = "SMITHY_HOOK_TOKEN"
)

// Hook posts status to the daemon's POST /v1/hooks/<task>.
type Hook struct {
	URL, Token string
}

// Post reports state; any answer but 2xx is an error (a terminal task's token is refused).
func (h Hook) Post(state string) error {
	body, _ := json.Marshal(map[string]string{"state": state})
	req, err := http.NewRequest(http.MethodPost, h.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+h.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("hook: %s", resp.Status)
	}
	return nil
}

// HookFromEnv is the hook the environment names; ok is false unless it names both URL and token.
func HookFromEnv(getenv func(string) string) (Hook, bool) {
	h := Hook{URL: getenv(URLEnv), Token: getenv(TokenEnv)}
	return h, h.URL != "" && h.Token != ""
}

// Env is the environment that points a child at the daemon's hook for task.
func Env(daemonURL, task, token string) []string {
	return []string{URLEnv + "=" + strings.TrimRight(daemonURL, "/") + "/v1/hooks/" + task, TokenEnv + "=" + token}
}

// Settings is the hook settings JSON for an installer kind ("claude": the --settings file of Claude
// Code). Every hook reads the URL and token from the environment, so no secret reaches the file.
func Settings(kind string) (string, error) {
	if kind != "claude" {
		return "", errors.New("pty: no hook installer " + kind)
	}
	cmd := func(state string) []map[string]any {
		c := `curl -fsS -m 5 -X POST -H "Authorization: Bearer $` + TokenEnv + `" -H "Content-Type: application/json" -d '{"state":"` + state + `"}' "$` + URLEnv + `" >/dev/null 2>&1 || true`
		return []map[string]any{{"hooks": []map[string]any{{"type": "command", "command": c}}}}
	}
	b, err := json.Marshal(map[string]any{"hooks": map[string]any{
		"UserPromptSubmit": cmd(Working),
		"Notification":     cmd(Waiting),
		"Stop":             cmd(Done),
	}})
	return string(b), err
}

var permissionPrompt = regexp.MustCompile(`(?i)(\(y/n\)|\[y/n\]|\[y/N\]|allow[^\n]{0,60}\?|approve[^\n]{0,60}(\?|\[)|do you want to (proceed|allow)|1\.\s*yes)`)

// asksPermission reports whether the end of the terminal output is a permission prompt.
func asksPermission(tail string) bool { return permissionPrompt.MatchString(tail) }

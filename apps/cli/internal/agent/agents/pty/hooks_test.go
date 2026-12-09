package pty

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHookPostsTheStateWithTheTaskToken(t *testing.T) {
	t.Parallel()
	var gotAuth, gotPath string
	var gotBody map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth, gotPath = r.Header.Get("Authorization"), r.URL.Path
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &gotBody)
	}))
	defer srv.Close()
	h := Hook{URL: srv.URL + "/v1/hooks/t1", Token: "tok"}
	if err := h.Post(Waiting); err != nil {
		t.Fatal(err)
	}
	if gotAuth != "Bearer tok" || gotPath != "/v1/hooks/t1" || gotBody["state"] != "waiting" {
		t.Errorf("auth=%q path=%q body=%v", gotAuth, gotPath, gotBody)
	}
}

func TestHookPostFailsOnARefusal(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(404) }))
	defer srv.Close()
	if err := (Hook{URL: srv.URL, Token: "x"}).Post(Working); err == nil {
		t.Error("a 404 is an error")
	}
}

func TestHookFromEnvNeedsBoth(t *testing.T) {
	t.Parallel()
	env := map[string]string{URLEnv: "http://x/v1/hooks/t", TokenEnv: "tok"}
	get := func(k string) string { return env[k] }
	if h, ok := HookFromEnv(get); !ok || h.URL != "http://x/v1/hooks/t" || h.Token != "tok" {
		t.Errorf("HookFromEnv = %+v %v", h, ok)
	}
	delete(env, TokenEnv)
	if _, ok := HookFromEnv(get); ok {
		t.Error("no token, no hook")
	}
}

func TestSettingsMapsEachEventToAState(t *testing.T) {
	t.Parallel()
	s, err := Settings("claude")
	if err != nil {
		t.Fatal(err)
	}
	for event, state := range map[string]string{"UserPromptSubmit": "working", "Notification": "waiting", "Stop": "done"} {
		if !strings.Contains(s, event) || !strings.Contains(s, `\"state\":\"`+state+`\"`) {
			t.Errorf("settings lack %s -> %s: %s", event, state, s)
		}
	}
	if strings.Contains(s, "tok") || !strings.Contains(s, "$"+TokenEnv) {
		t.Errorf("the token comes from the environment, never the file: %s", s)
	}
	if _, err := Settings("nope"); err == nil {
		t.Error("an unknown installer is an error")
	}
}

func TestEnvScopesTheTokenToTheTask(t *testing.T) {
	t.Parallel()
	got := strings.Join(Env("http://127.0.0.1:7777", "task-9", "tok"), " ")
	if !strings.Contains(got, URLEnv+"=http://127.0.0.1:7777/v1/hooks/task-9") || !strings.Contains(got, TokenEnv+"=tok") {
		t.Errorf("Env = %s", got)
	}
}

func TestPermissionPromptsAreRecognised(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]bool{
		"Allow this tool to run? (y/n)":          true,
		"Do you want to proceed?\n1. Yes\n2. No": true,
		"Approve command [y/N]":                  true,
		"compiling main.go":                      false,
	} {
		if got := asksPermission(in); got != want {
			t.Errorf("asksPermission(%q) = %v", in, got)
		}
	}
}

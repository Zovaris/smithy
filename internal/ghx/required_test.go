package ghx

import (
	"net/http"
	"reflect"
	"testing"
)

func TestRequiredChecksJoinsProtectionAndRulesets(t *testing.T) {
	apiMode(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/branches/release/v1":
			w.Write([]byte(`{"name":"release/v1","protection":{"required_status_checks":{"contexts":["go","web"],"checks":[{"context":"go"}]}}}`))
		case "/repos/o/r/rules/branches/release/v1":
			w.Write([]byte(`[{"type":"pull_request"},{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"lint"},{"context":"web"}]}}]`))
		default:
			t.Errorf("unexpected %s", r.URL.Path)
			w.WriteHeader(404)
		}
	})
	got, err := RequiredChecks("o/r", "release/v1")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"go", "web", "lint"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestRequiredChecksNoneWhenUnprotected(t *testing.T) {
	apiMode(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/o/r/branches/main" {
			w.Write([]byte(`{"name":"main","protected":false}`))
			return
		}
		w.WriteHeader(404)
	})
	got, err := RequiredChecks("o/r", "main")
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v", got, err)
	}
	if _, err := RequiredChecks("o/r", "-x"); err == nil {
		t.Fatal("an option as a branch must be refused")
	}
}

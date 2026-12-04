package warden

import "testing"

func TestDoctorVerdictNeedsAtLeastOneCheck(t *testing.T) {
	r := &report{quiet: true}
	if line, code := r.verdict(); code != 1 || line != "not ready: no checks ran" {
		t.Fatalf("no checks: %q %d", line, code)
	}
	r.ok("gh found")
	if line, code := r.verdict(); code != 0 || line != "ready" {
		t.Fatalf("one ok: %q %d", line, code)
	}
	r.bad("x", "y")
	if line, code := r.verdict(); code != 1 || line != "not ready" {
		t.Fatalf("a failure: %q %d", line, code)
	}
}

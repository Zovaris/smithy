package store

import (
	"path/filepath"
	"testing"
)

func TestUsesCountOnlySuccessAndSkipAnsweredPairs(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "smithy.db"))
	for i := 0; i < 3; i++ {
		s.RecordUse("opencode:deepseek/chat", "build", true)
	}
	s.RecordUse("opencode:deepseek/chat", "review", true)
	s.RecordUse("opencode:deepseek/chat", "review", false)
	s.RecordUse("opencode:deepseek/chat", "review", false)
	got, err := s.Uses(3)
	if err != nil || len(got) != 1 || got[0].Role != "build" || got[0].OK != 3 {
		t.Fatalf("uses = %+v %v", got, err)
	}
	s.SetSuggestion("opencode:deepseek/chat", "build", Suggested)
	if got, _ := s.Uses(3); len(got) != 0 {
		t.Fatalf("suggested pair listed again: %+v", got)
	}
	if got, _ := s.Suggestions(Suggested); len(got) != 1 || got[0].OK != 3 {
		t.Fatalf("suggested = %+v", got)
	}
	s.SetSuggestion("opencode:deepseek/chat", "build", Declined)
	if got, _ := s.Suggestions(Suggested); len(got) != 0 {
		t.Fatalf("declined still suggested: %+v", got)
	}
	if got, _ := s.Uses(3); len(got) != 0 {
		t.Fatalf("declined pair listed: %+v", got)
	}
}

package agents

import (
	"errors"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx/ghxtest"
)

func TestUntouchedReadsGitThroughTheRunner(t *testing.T) {
	t.Parallel()
	fail := errors.New("exit 1")
	base := map[string]ghxtest.Reply{
		"git rev-parse HEAD":                                        {Out: "abc\n"},
		"git status --porcelain":                                    {},
		"git rev-parse --verify --quiet @{u}":                       {Err: fail},
		"git symbolic-ref --quiet --short HEAD":                     {Out: "feat/x\n"},
		"git rev-parse --verify --quiet refs/remotes/origin/feat/x": {Err: fail},
	}
	cases := []struct {
		name  string
		start string
		edit  map[string]ghxtest.Reply
		want  bool
	}{
		{"clean local branch", "abc", nil, true},
		{"outside git", "", nil, false},
		{"new commit", "old", nil, false},
		{"dirty tree", "abc", map[string]ghxtest.Reply{"git status --porcelain": {Out: " M a.go"}}, false},
		{"tracks a remote", "abc", map[string]ghxtest.Reply{"git rev-parse --verify --quiet @{u}": {}}, false},
		{"pushed to origin", "abc", map[string]ghxtest.Reply{"git rev-parse --verify --quiet refs/remotes/origin/feat/x": {}}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := map[string]ghxtest.Reply{}
			for k, v := range base {
				r[k] = v
			}
			for k, v := range c.edit {
				r[k] = v
			}
			if got := untouched(&ghxtest.Fake{Replies: r}, "/repo", c.start); got != c.want {
				t.Fatalf("untouched = %v, want %v", got, c.want)
			}
		})
	}
}

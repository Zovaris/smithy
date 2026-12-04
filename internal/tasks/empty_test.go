package tasks

import "testing"

func TestMarkEmpty(t *testing.T) {
	src := "## Goal\n\nShip it.\n\n## Acceptance\n\n- [ ] \n- [ ]\n\n## Files\n\n- create:  · modify: \n\n## Notes\n\n## Parent\n\n### Child\n\ntext\n\n```\n## not a heading\n```\n\n## Last\n"
	want := "## Goal\n\nShip it.\n\n## Acceptance\n\n> (empty)\n\n## Files\n\n> (empty)\n\n## Notes\n\n> (empty)\n\n## Parent\n\n### Child\n\ntext\n\n```\n## not a heading\n```\n\n## Last\n\n> (empty)\n"
	if got := MarkEmpty(src); got != want {
		t.Fatalf("got\n%q\nwant\n%q", got, want)
	}
	for _, keep := range []string{"", "plain text\n", "## A\n\n- [ ] do it\n", "## A\n\n- create: x.go\n"} {
		if got := MarkEmpty(keep); got != keep {
			t.Fatalf("%q changed to %q", keep, got)
		}
	}
}

package text

import "testing"

func TestClipCutFirstLine(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ got, want string }{
		{Clip("héllo", 3), "hé…"},
		{Clip("hé", 3), "hé"},
		{Cut("héllo", 2), "hé"},
		{Cut("hé", 5), "hé"},
		{FirstLine("  one\ntwo"), "one"},
		{FirstLine("one  \r\n"), "one"},
		{FirstLine(""), ""},
	} {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}

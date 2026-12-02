package p

import "testing"

func TestSlugify(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{"Hello, World!": "hello-world", "  Go 1.22 rocks ": "go-1-22-rocks", "a": "a"} {
		if got := Slugify(in); got != want {
			t.Errorf("Slugify(%q) = %q, want %q", in, got, want)
		}
	}
}

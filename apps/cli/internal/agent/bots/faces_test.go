package bots

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestTheFacesTheWebDraws(t *testing.T) {
	raw, err := os.ReadFile("../../../../web/src/kit/faces.ts")
	if err != nil {
		t.Fatal(err)
	}
	keys := func(name string) (out []string) {
		_, s, ok := strings.Cut(string(raw), "const "+name+":")
		s, _, end := strings.Cut(s, "\n};")
		if !ok || !end {
			t.Fatalf("faces.ts has no list %s", name)
		}
		for _, m := range regexp.MustCompile(`(?m)^  (\w+):`).FindAllStringSubmatch(s, -1) {
			out = append(out, m[1])
		}
		return out
	}
	for i, name := range []string{"SHAPES", "COLORS", "HAIR", "EYES", "MOUTH", "EXTRA"} {
		if got := keys(name); !slices.Equal(got, FaceParts[i].Of) {
			t.Errorf("%s: the web draws %v, a bot file takes %v", FaceParts[i].Name, got, FaceParts[i].Of)
		}
	}
	if got := keys("OLD"); !slices.Equal(got, Faces) {
		t.Errorf("the old names: the web knows %v, a bot file takes %v", got, Faces)
	}
}

func TestFace(t *testing.T) {
	for _, s := range append([]string{"round-iris-none-dots-smile-none", "bean-dusk-sprout-monocle-zip-patch"}, Faces...) {
		if b, err := Check("x", "---\nface: "+s+"\n---\nx"); err != nil || b.Face != s {
			t.Errorf("%s: %+v %v", s, b, err)
		}
	}
	for s, want := range map[string]string{
		"round-iris-none-dots-smile":           "shape-color-hair-eyes-mouth-extra",
		"round-iris-none-dots-smile-none-none": "shape-color-hair-eyes-mouth-extra",
		"round-iris-none-dots-frown-none":      `"frown" is no mouth; it must be one of teeth`,
		"Round-iris-none-dots-smile-none":      `"Round" is no shape`,
	} {
		if _, err := Check("x", "---\nface: "+s+"\n---\nx"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", s, err, want)
		}
	}
}

package bots

import (
	"fmt"
	"slices"
	"strings"
)

// Faces are the names a face had before it was made of parts. They stay valid.
var Faces = strings.Fields("chuckle drowsy giddy oops peeking pout smirk wink")

// FaceParts are the parts of a face in the order a bot file gives them, joined with "-". The web app
// draws them (apps/web/src/kit/faces.ts), and faces_test.go keeps the two lists the same.
var FaceParts = []struct {
	Name string
	Of   []string
}{
	{"shape", strings.Fields("cloud diamond star cookie tri egg arch shield octagon leaf capsule burst round pebble square tall wide flower clover ghost drop hex pentagon gem plus dome barrel petals puff bean")},
	{"color", strings.Fields("mango berry jade cobalt sand silver aqua melon peach lilac meadow sky noon orchid mint candy ember iris lemon brick lagoon moss cherry grape copper lime fjord slate rose dusk")},
	{"hair", strings.Fields("none crown swirl band mohawk sweep twist wave bowl tuft fringe spikes part dots sprout")},
	{"eyes", strings.Fields("dots wide wink happy sleepy flat side up glasses visor brow shine big lashes monocle")},
	{"mouth", strings.Fields("teeth blep kiss smile grin tongue oh small pout smirk curl wobble line fangs zip")},
	{"extra", strings.Fields("none blush freckles stripes patch")},
}

// checkFace is why s is no face, naming what the wrong part can be.
func checkFace(s string) error {
	if slices.Contains(Faces, s) {
		return nil
	}
	parts := strings.Split(s, "-")
	if len(parts) != len(FaceParts) {
		return fmt.Errorf("face must be shape-color-hair-eyes-mouth-extra, as round-iris-none-dots-smile-none, or one of %s", strings.Join(Faces, ", "))
	}
	for i, p := range FaceParts {
		if !slices.Contains(p.Of, parts[i]) {
			return fmt.Errorf("face: %q is no %s; it must be one of %s", parts[i], p.Name, strings.Join(p.Of, ", "))
		}
	}
	return nil
}

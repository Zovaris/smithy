package config

import "testing"

func TestEveryKnownSettingHasALabel(t *testing.T) {
	for _, k := range Known {
		if !HasLabel(k.Key) || Label(k.Key) == "" {
			t.Errorf("%s has no label", k.Key)
		}
	}
}

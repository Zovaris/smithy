package config

import (
	"slices"
	"testing"
)

func TestEveryKnownKeyHasAListedGroup(t *testing.T) {
	seen := map[string]int{}
	for _, k := range Known {
		g := GroupOf(k.Key)
		if !slices.Contains(Groups, g) {
			t.Errorf("%s: group %q not in Groups", k.Key, g)
		}
		seen[g]++
	}
	for _, g := range Groups {
		if seen[g] == 0 {
			t.Errorf("group %s holds no setting", g)
		}
	}
	for key, want := range map[string]string{"ui.theme": "Appearance", "roles.btw": "Models", "session.model": "Models",
		"tend.watch": "Tend", "auto.mode": "Serve", "notify.style": "Notify", "daemon.port": "Advanced", "kit.mcp": "Agent", "guard.block": "Safety", "auto.sandbox_domains": "Safety",
		"agent.permissions": "Safety", "remote.tailnet": "Access", "daemon.allow": "Access", "provider.x.url": "Models"} {
		if got := GroupOf(key); got != want {
			t.Errorf("%s in %q, want %q", key, got, want)
		}
	}
}

package agents

import "testing"

func TestAutoToolsRunTheRepoChecks(t *testing.T) {
	allowed := func(cmd string) bool {
		return matchAny(AutoTools(nil), "Bash", cmd) && !matchAny(AutoDenied(nil), "Bash", cmd)
	}
	for _, c := range []string{"node --test", "node --test counter.test.js", "npm ci", "npm test", "npm run lint", "pnpm install --frozen-lockfile",
		"cargo test --all", "pytest -q", "uv run pytest", "make test", "go test ./...", "go mod download",
		"node .smelt/check.mjs", "node /work/worktrees/x/.smelt/check.mjs index.html"} {
		if !allowed(c) {
			t.Errorf("%q is refused; an unattended worker can't check its work", c)
		}
	}
	for _, c := range []string{"node", "node -e 1", "node script.js", "node -e 1 .smelt/x", "node .smelt/x.mjs > /h/f", "node .smelt/x.mjs ~/.ssh", "npm ci --registry http://x", "npm install left-pad", "npm publish", "npx cowsay",
		"uv run python x.py", "uv sync --index-url http://x", "make deploy", "cargo publish", "npm run test > ~/.zshrc", "pytest ~/.ssh"} {
		if allowed(c) {
			t.Errorf("%q is allowed", c)
		}
	}
}

func TestAutoToolsRunTheScriptsOfInstalledSkills(t *testing.T) {
	bins := []string{"/h/.claude/skills/tend/scripts/smithy", "/h/.local/bin/smithy"}
	for c, want := range map[string]bool{
		"node /h/.claude/skills/design-atlas-ui/scripts/shot.mjs http://localhost:3000 --local": true,
		"node /h/.claude/skills/design-atlas-ui/evals/x.mjs":                                    false,
		"node /h/project/scripts/x.mjs":                                                         false,
		"node /h/.local/x/scripts/x.mjs":                                                        false,
		"node /h/.claude/skills/design-atlas-ui/scripts/shot.mjs x > /h/f":                      false,
	} {
		if got := matchAny(AutoTools(bins), "Bash", c) && !matchAny(AutoDenied(bins), "Bash", c); got != want {
			t.Errorf("%q allowed: %v, want %v", c, got, want)
		}
	}
}

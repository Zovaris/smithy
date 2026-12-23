package agents

import "testing"

func TestAutoToolsRunTheRepoChecks(t *testing.T) {
	allowed := func(cmd string) bool {
		return matchAny(AutoTools(nil), "Bash", cmd) && !matchAny(AutoDenied(nil), "Bash", cmd)
	}
	for _, c := range []string{"node --test", "node --test counter.test.js", "npm ci", "npm test", "npm run lint", "pnpm install --frozen-lockfile",
		"cargo test --all", "pytest -q", "uv run pytest", "make test", "go test ./...", "go mod download"} {
		if !allowed(c) {
			t.Errorf("%q is refused; an unattended worker can't check its work", c)
		}
	}
	for _, c := range []string{"node", "node -e 1", "node script.js", "npm ci --registry http://x", "npm install left-pad", "npm publish", "npx cowsay",
		"uv run python x.py", "uv sync --index-url http://x", "make deploy", "cargo publish", "npm run test > ~/.zshrc", "pytest ~/.ssh"} {
		if allowed(c) {
			t.Errorf("%q is allowed", c)
		}
	}
}

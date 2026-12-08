# Contributing

- The binary's source is in `cmd/smithy` and `internal/` (Go, standard library only, except
  `internal/tui`, which uses Charm's Bubble Tea, Lip Gloss and Bubbles v2 under `charm.land/...` plus harmonica,
  always at their latest release; keep `go.sum` committed). Glamour is linked only by the
  `cmd/smithy-md` helper (ADR 0009), never by `cmd/smithy`. smithy may also use
  `modernc.org/sqlite`, the provider SDKs for the API backend (ADR 0012) and `fastschema/qjs` with
  `wazero` for code mode (ADR 0013). There is one build, `go build ./cmd/smithy` (ADR 0020). Inside a
  checkout the launcher builds it from source when a `.go` file changed, so symlinked skills
  always run your working copy.
- `web/` is the one Node toolchain (ADR 0010): the web UI (Preact, Vite). Run
  `npm ci && npm run build` in `web/` to embed it in the binary; the output
  (`internal/web/dist/app`) is not committed (ADR 0011), and without it the binary serves a
  placeholder page. The CI `web` job runs tests, typecheck, `bun check` (type check), Oxlint
  (`npm run lint`, warnings fail) and the size budget; run `bun check` and `npm run lint` in `web/`
  to check locally.
- `apps/shell` is the desktop app (ADR 0024), the one place Rust is allowed: Tauri 2 and its
  official plugins, `serde`, `tokio` and, on macOS, the `objc2` notification crates, always at
  their latest release. `src-tauri/` is the thin shell (the window, tray, deep links, the inbox
  watcher, notifications, updater); `bridge.js` gives the web app the plugins' fetch and
  WebSocket; the window runs `web/`'s `npm run build:app`. Run `npm ci && npm test` there,
  `cargo test` in `src-tauri/`, and `npx tauri build` for a local app. The `apps` workflow checks
  pull requests that touch `apps/` (tests, type check, rustfmt) and builds the three OSes only on
  a `v*` tag; the `go` job skips an `apps/`-only change.
- Pull requests run `check`, the one gate, on GitHub-hosted 4 vCPU runners: `lint` (gofmt, vet,
  golangci-lint), `test` (`go test`), `integration` (every offline test through the binary), `fuzz`,
  `web` (`bun check`, Oxlint, tests and the size budget) and `web-sizes` side by side. Pushes to
  `main` and `release/*` save the Go caches that pull requests restore. Web sizes walk chromium at
  every width and webkit at the phone width on a pull request, the full matrix on a push. A Markdown- or `docs/`-only change skips the
  Go tests. For PRs that change only `web/`, Go runs the harness tests for `internal/web` and
  `internal/daemon`. The web checks run when `web/`, the TUI command list, or the check workflow
  changes. Drafts run nothing, and a new push cancels the PR's running checks. The race detector
  and the 10s fuzz runs only for pull requests into `main` and pushes to `main`; PRs into
  `release/*` run the same tests without `-race`. The build per release
  target, the demo and the Windows launcher run only for pull requests into `main` and pushes to
  `main`. A `v*` tag runs `release`: it checks the tag matches
  `shared/VERSION`, packs one archive per platform (darwin, linux arm64 and amd64, windows: smithy, smithy-md and rg;
  `scripts/release-build.sh`), writes `checksums.txt`, attests the build and publishes the GitHub release with the
  CHANGELOG section's plain notes (everything above `### Details`) as notes.
- `shared/` holds the launcher (`smithy`, `smithy.cmd`) and `VERSION`; edit them there and run
  `go run ./tools/sync-shared`, which copies them into each skill (each skill installs on its own).
- `tests/run.sh` runs every offline test (`go test`, skill lint via `tests/skills.sh`, and the
  `tests/shared`, ledger, warden, scout and tend scripts); CI runs it. After editing any skill
  text, run `bash tests/skills.sh` before pushing: it checks cross-skill references CI would reject.
- `scripts/drill.sh` pressure-tests skills against a real agent CLI (`tests/drill/*.md`); it
  costs tokens, so run it by hand per harness.
- `scripts/eval.sh [-k N] [-a none,fast,normal] [task...]` measures outcomes: for each
  `tests/eval/<task>/` it copies `fixture/` (a tiny Go package with a bug) to a temp dir, runs the
  agent in write mode on `prompt.md`, copies the hidden regression test in and runs `check`. It
  prints pass@1 and pass^k per arm and the folder holding the transcripts. Every trial is a real
  agent run, so it costs tokens: run it by hand, never in CI. The `none` arm only tells the agent
  not to use skills; use a profile without the skills installed for a clean baseline.
  `tests/eval/run.sh` is its offline dry run with fake agents.

- `main` is protected: changes land through a pull request with green `check` and
  `windows-launcher`; no direct pushes, force-pushes or deletion. A release is a PR that bumps
  `shared/VERSION` and the CHANGELOG, then a `v*` tag on the merged commit. It also moves the
  cloudflared pin in `internal/tunnel/cloudflared.go` to the latest release: each asset's sha256
  from `gh api repos/cloudflare/cloudflared/releases/latest`, checked by downloading it, and for
  a `.tgz` the sha256 of the `cloudflared` inside.
- Pull requests follow `.github/pull_request_template.md`.
- Dependabot (`.github/dependabot.yml`) opens one weekly PR per ecosystem (Go modules, `web/`
  packages, GitHub Actions) for minor and patch updates, and a separate PR for each major. They
  pass the same `check`; keep `charm.land` on its latest release.

Commits are atomic and conventional (`smithy commit style` shows the rules). Every change adds one
fragment, `changes/<id>.md` (ticket or branch slug), with the sections `### Highlights`, `### New`,
`### Fixed` and `### Details` the CHANGELOG uses (format in [changes/README.md](changes/README.md));
a pull request never edits the Unreleased block of [CHANGELOG.md](CHANGELOG.md), so parallel PRs do
not conflict on it, and `go run ./tools/changes check` (in `tests/run.sh` and CI) fails if it does.
A release runs `go run ./tools/changes release vX.Y.Z [--topic "Name"]`, which merges the fragments
into Unreleased, opens the version section, deletes them and moves versions beyond the newest two
to `changelogs/archive.md` (older versions live only there); the release workflow refuses a tag
while fragments remain. A PR opened before this change moves its CHANGELOG lines into a fragment.

# Contributing

Where things live:

```
apps/            what ships to users, each app self-contained:
  cli/           the smithy binary (CLI, daemon, TUI): cmd/ and internal/, grouped by domain:
                   surface/ (daemon, tui, web, mcp, api, live…)  agent/ (running agents)
                   work/ (warden, tasks, auto…)  net/ (remote, tunnel)  vcs/ (git, gh)
                   data/ (store, config)  install/ (layout, updates)  x/ (small helpers)
  web/           the web UI, embedded in the binary and bundled by desktop
  desktop/       the Tauri app; later mobile/
go.mod           one Go module, at the root
packages/        TypeScript shared by several apps (create it when a second app needs the code)
skills/          the skills; install.sh and uninstall.sh stay at the root (their URLs are public)
tools/           repo tooling: changes, gen-ts, rules, sync-shared, scripts/, launcher/, demo/
tests/           offline tests across components; an app's own tests live in that app
docs/            docs, ADRs, design notes, changelogs/ (older releases)
```

- The binary's source is in `apps/cli/cmd/smithy` and `apps/cli/internal/` (Go, standard library only, except
  `apps/cli/internal/surface/tui`, which uses Charm's Bubble Tea, Lip Gloss and Bubbles v2 under `charm.land/...` plus harmonica,
  always at their latest release; keep `go.sum` committed). Glamour is linked only by the
  `apps/cli/cmd/smithy-md` helper (ADR 0009), never by `apps/cli/cmd/smithy`. smithy may also use
  `modernc.org/sqlite`, the Anthropic SDK in the `smithy-ai` helper (ADR 0012) and `fastschema/qjs` with
  `wazero` for code mode (ADR 0013). There is one build, `go build ./apps/cli/cmd/smithy` (ADR 0020). Inside a
  checkout the launcher builds it from source when a `.go` file changed, so symlinked skills
  always run your working copy.
- `apps/web/` is the one Node toolchain (ADR 0010): the web UI (Preact, Vite). Run
  `npm ci && npm run build` in `apps/web/` to embed it in the binary; the output
  (`apps/cli/internal/surface/web/dist/app`) is not committed (ADR 0011), and without it the binary serves a
  placeholder page. The CI `web` job runs tests, typecheck, `bun check` (type check), Oxlint
  (`npm run lint`, warnings fail) and the size budget; run `bun check` and `npm run lint` in `apps/web/`
  to check locally.
- `tools/rules` checks these rules in CI: `deps` (go.mod's direct requires must be in
  `tools/rules/allow.txt`, scoped ones such as Charm imported only where that file says), `changelog`
  (a pull request never edits `CHANGELOG.md`; only a release does), `sync` (`tools/sync-shared` leaves
  no diff) and `coverage cover.out` (no package more than 0.5 points below `tools/rules/cover-baseline.txt`;
  `coverage -update cover.out` raises the baseline when coverage rises).
- `apps/desktop` is the desktop app (ADR 0024), the one place Rust is allowed: Tauri 2 and its
  official plugins, `serde`, `tokio` and, on macOS, the `objc2` notification crates, always at
  their latest release. `src-tauri/` is the thin shell (the window, tray, deep links, the inbox
  watcher, notifications, updater); `bridge.js` gives the web app the plugins' fetch and
  WebSocket; the window runs `apps/web/`'s `npm run build:app`. Run `npm ci && npm test` there,
  `cargo test` in `src-tauri/`, and `npx tauri build` for a local app. The `apps` workflow checks
  pull requests that touch `apps/desktop` (tests, type check, rustfmt, `cargo test`). A `v*` tag builds
  desktop installers for macOS arm64, Linux x64 and Windows x64 after the CLI release publishes; the
  tag build runs no tests and saves its Rust caches in main's scope, so the next release starts warm;
  nothing else builds installers. If a
  desktop build fails, fix it and push `desktop-vX.Y.Z` (same version as `tauri.conf.json`): it
  rebuilds the desktop alone and uploads to the existing `vX.Y.Z` release, failing if it is missing.
- Pull requests run the `check` gate. `.github/ci-paths.yml` maps changed paths to buckets
  (`go`: Go tests, lint and CLI integration tests; `web`: the web build and 32px control walk;
  `skills`: the `skills` job, `SKILL_TESTS=1 tests/skills.sh`, also run on Go changes; `launcher`:
  the Windows launcher smoke test). Docs and `apps/desktop/` run none; a path no bucket names runs
  all. Edit routing only there; `tests/ci/run.sh` checks it. The `changelog` job checks changelog
  fragments on every ready pull request. Go changes into `main` also run race detection, fuzzing and Windows/macOS cross-builds.
  A push that merges a pull request runs no tests (the pull request passed them): merging a
  `release/*` branch into `main` runs nothing, other merges only warm the Go cache. A direct push runs the full checks.
  Drafts skip component jobs. The demo is recorded by hand.
  A `v*` tag runs `release`: it checks the tag matches
  `tools/launcher/VERSION`, packs one archive per platform (darwin, linux arm64 and amd64, windows: smithy, smithy-md and rg;
  `tools/scripts/release-build.sh`), writes `checksums.txt`, attests the build and publishes the GitHub release with the
  CHANGELOG section's plain notes (everything above `### Details`) as notes.
- `tools/launcher/` holds the launcher (`smithy`, `smithy.cmd`) and `VERSION`; edit them there and run
  `go run ./tools/sync-shared`, which copies them into each skill (each skill installs on its own).
- `tests/run.sh` runs every offline test (`go test`, skill lint and per-skill tests via
  `tests/skills.sh`, `tests/shared` and the CI routing test); CI splits it across jobs. After editing any skill
  text, run `bash tests/skills.sh` before pushing: it checks cross-skill references CI would reject.
- `tools/scripts/drill.sh` pressure-tests skills against a real agent CLI (`tests/drill/*.md`); it
  costs tokens, so run it by hand per harness.
- `tools/scripts/eval.sh [-k N] [-a none,fast,normal] [task...]` measures outcomes: for each
  `tests/eval/<task>/` it copies `fixture/` (a tiny Go package with a bug) to a temp dir, runs the
  agent in write mode on `prompt.md`, copies the hidden regression test in and runs `check`. It
  prints pass@1 and pass^k per arm and the folder holding the transcripts. Every trial is a real
  agent run, so it costs tokens: run it by hand, never in CI. The `none` arm only tells the agent
  not to use skills; use a profile without the skills installed for a clean baseline.
  `tests/eval/run.sh` is its offline dry run with fake agents.

- `main` is protected: changes land through a pull request with green `check` and
  `windows-launcher`; no direct pushes, force-pushes or deletion. A release is a PR that bumps
  `tools/launcher/VERSION` and the CHANGELOG, then a `v*` tag on the merged commit. It also moves the
  cloudflared pin in `apps/cli/internal/net/tunnel/cloudflared.go` to the latest release: each asset's sha256
  from `gh api repos/cloudflare/cloudflared/releases/latest`, checked by downloading it, and for
  a `.tgz` the sha256 of the `cloudflared` inside.
- Pull requests follow `.github/pull_request_template.md`.
- Dependabot (`.github/dependabot.yml`) opens one weekly PR per ecosystem (Go modules, `apps/web/`
  packages, GitHub Actions) for minor and patch updates, and a separate PR for each major. They
  pass the same `check`; keep `charm.land` on its latest release.

Commits are atomic and conventional (`smithy commit style` shows the rules). Every change adds one
fragment, `changes/<id>.md` (ticket or branch slug), with the sections `### Highlights`, `### New`,
`### Fixed` and `### Details` the CHANGELOG uses (format in [changes/README.md](changes/README.md));
a pull request never edits the Unreleased block of [CHANGELOG.md](CHANGELOG.md), so parallel PRs do
not conflict on it, and `go run ./tools/changes check` (in `tests/run.sh` and CI) fails if it does.
A release runs `go run ./tools/changes release vX.Y.Z [--topic "Name"]`, which merges the fragments
into Unreleased, opens the version section, deletes them and moves versions beyond the newest two
to `docs/changelogs/archive.md` (older versions live only there); the release workflow refuses a tag
while fragments remain. A PR opened before this change moves its CHANGELOG lines into a fragment.

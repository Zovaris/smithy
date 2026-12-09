# Changelog

One version for the whole repo, tagged `vX.Y.Z` (semver). Every change is a fragment in `changes/`
(see `changes/README.md`) that the release compiles into the version section; nobody edits
**Unreleased** by hand. Each version opens with short,
plain notes for people (`### Highlights`, `### New`, `### Fixed`): what changed for them, in a
sentence each. The technical bullets go under `### Details`. The GitHub release shows only the
part above `### Details`. A version heading may end in a topic (`## vX.Y.Z — YYYY-MM-DD — Optimization
update`); the release is then titled `vX.Y.Z: <topic>`.

Older versions: [docs/changelogs/archive.md](docs/changelogs/archive.md).

## Unreleased

## v0.30.2 — 2026-12-08 — Faster CI and desktop releases

### Highlights

- smithy is now licensed under Apache-2.0 (was MIT), and the smithy name and logo are covered by a
  trademark policy.

### Fixed

- File previews avoid running secret-detection patterns on text that cannot
  match them, keeping scans of ordinary source files responsive.
- Desktop installers are published for macOS Apple Silicon, Linux x64 and Windows x64.
  The macOS Intel CLI remains available.

### Details

- `LICENSE` is Apache-2.0; release archives and the desktop app ship it. New `TRADEMARKS.md` and
  `SECURITY.md`; README links both. Releases up to v0.30.1 stay MIT (TK-187).
- `TestFileOpensAWindow`: its 500ms limit is ten times wider under `-race`, which slows the handler about 9x against a plain read (failed at 542ms on CI).
- CI selects Go, web, skill integration and launcher checks by changed path.
  Pushes to main warm the Go cache with race coverage and the embedded web build;
  pull requests and releases reuse the compiled dependencies.
- Desktop builds start after the CLI release and share the Rust cache across tags.
  Cold packaging can run for up to 30 minutes.

## v0.30.1 — 2026-12-08 — desktop

### Fixed

- Desktop app builds on Windows again: the web build scripts turned their own path into `D:\D:\...` there.

### Details

- Tests: a failing `go test` in `tests/run.sh` prints its first run instead of rerunning; the `internal/auto` test home names any file left behind when it cannot be removed.

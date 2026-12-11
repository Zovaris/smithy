# 0020 · One build

- Status: accepted
- Date: 2026-12-03
- Supersedes: [0014](0014-one-shipped-binary.md); the `harness` build tag of [0009](0009-harness-build-dependencies.md); the live `-tags harness` build described in [0010](0010-node-toolchain-for-the-web-ui.md), [0011](0011-build-the-web-ui-instead-of-committing-it.md), [0012](0012-provider-sdks-for-the-api-backend.md), [0013](0013-quickjs-wasm-for-code-mode.md) and [0017](0017-memory-mode-for-facts-and-preferences.md)

## Context and Problem Statement

ADR 0014 made the harness build the only binary we ship, but kept the untagged skills build for
development. Every package still carried `//go:build harness`, CI vetted, linted and tested both
builds, help printed "(harness build)" marks, and the launcher built the skills build in a
checkout, so contributors ran a binary no user has.

## Decision Outcome

There is one build: `go build ./apps/cli/cmd/smithy`. The `harness` tag, the `!harness` stubs and the
"needs the harness build" messages are gone. The dependency rules of ADRs 0009, 0012 and 0013
stay, now for the module as a whole: the standard library, plus Charm in `apps/cli/internal/surface/tui`, SQLite in
the store, the provider SDKs in the API backend and QuickJS on wazero in code mode. Release builds
add only the tags in `tools/scripts/release-tags.txt`: `grpcnotrace`, and (amended 2026-12-10)
`ts_omit_*` tags for tailscale features the tailnet node does not use (ssh, serve, taildrop,
logtail, metrics, routing…), about 2 MB. The node keeps netstack, acme (for `ListenTLS`), DNS,
NAT traversal and tailnet lock.

## Consequences

- Good: one binary to build, test and reason about; the checkout runs what users run; CI runs
  vet, lint and tests once.
- Bad: a development build always compiles SQLite, the SDKs and code mode (slower first build).

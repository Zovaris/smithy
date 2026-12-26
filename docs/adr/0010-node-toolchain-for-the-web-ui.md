# 0010 · A Node toolchain for the web UI, in apps/web/ only

- Status: accepted; committing `apps/cli/internal/surface/web/dist` superseded by ADR 0011; superseded in part by [0020](0020-one-build.md) (one build): there is no `-tags harness` build any more
- Date: 2026-11-24

## Context and Problem Statement

v0.20 adds a web UI the daemon serves at `/` (harness build). It uses Sephiro, a React component
toolkit, so it needs a JavaScript build. The repo is Go standard library only (ADR 0009 lists the
harness build's exceptions), and `go build` must keep working on a machine without Node.

## Decision Outcome

- `apps/web/` is the only place with a Node toolchain: Preact with `preact/compat` aliased as React,
  `@zovaris/sephiro` (exact version) with smithy's own Steel theme, Vite, TypeScript and Vitest.
  `package-lock.json` is committed; CI installs with `npm ci`.
- `npm run build` writes into `apps/cli/internal/surface/web/dist`, which is committed and embedded with `go:embed`
  by `apps/cli/internal/surface/web` (`//go:build harness`). `go build` needs no Node; the skills build embeds nothing.
- CI rebuilds `apps/web/` and fails when `apps/cli/internal/surface/web/dist` differs from the commit (stale dist), and
  when the gzipped JS+CSS of the first load is above its budget (`apps/web/scripts/budget.mjs`; 120 KB when
  this was decided, 36 KB now).
- The page is static and holds no secret: the daemon serves it to loopback Hosts, and to `*.ts.net`
  Hosts only for a login in `daemon.allow`. API calls carry the token from the URL fragment
  (`smithy web`), or rely on the Tailscale login header, exactly as the API already does.

## Consequences

- Good: Go users and release builds stay Node-free; the UI gets a real component toolkit and a
  bundle budget CI enforces.
- Bad: a web change needs Node locally and a committed rebuild of `dist`; generated files show in
  diffs; npm dependencies need their own updates.

## Amendment (2026-12-04): per-build first-load budget

The embedded build keeps 36 KB (36864 bytes gzip). The app build (`npm run build:app`,
`apps/web/dist-app`) gets 40 KB (40960 bytes): it carries the transport seam and server picker the
embedded page does not need. `budget.mjs` picks the budget from the build it checks. Lazy-loading
stays the rule: a screen that is not on the first load is a lazy chunk in both builds.

## Amendment (2026-12-23): faces for the bots

The Bots page draws each bot's face with `@winkfold/avatars` (MIT, exact version, no dependency of its
own), in its bloom style. The face is made in the browser with the package's string renderer; its hosted API
is not used, so no name leaves the machine. It loads after the first paint, with the sidebar's list of bots, in a chunk of its own, and the first
load does not grow by it.

## Amendment (2026-12-24): one kit, and faces of our own

The web app draws every control itself, from `apps/web/src/kit`, and no longer depends on `@zovaris/sephiro`.
The faces are drawn there too: some parts come from Bloom of `@winkfold/avatars` (MIT, credited in the README),
the rest are smithy's, so the package is not a dependency either. Icons come from Lucide and Simple Icons, copied
at build time by a script. The design is in [web.md](../design/web.md).

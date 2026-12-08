# 0015 · One release asset per platform

- Status: accepted
- Date: 2026-11-25
- Supersedes: "Release assets are unchanged for now" in [0014](0014-one-shipped-binary.md)

## Context and Problem Statement

After 0014 every install used the harness build, but releases still shipped two binaries per
platform (`smithy-<os>-<arch>`, the skills build, and `smithy-harness-<os>-<arch>`). Updates also
kept every downloaded version and printed the pre-0.21 migration note on every run, because the
`~/.smithy/bin` compat links it left behind made each run look like a migration.

## Decision Outcome

- `release.yml` builds only the harness build, published as `smithy-<os>-<arch>`.
- `install.sh` (and `smithy update`, which runs it) downloads `smithy-<os>-<arch>`, keeps the new
  version and the one it replaces, and deletes older version folders (only names that look like a
  version, so a folder of the user's stays).
- The `~/.smithy/bin` migration runs once, after the new binary is in place: versions move to
  `~/.local/share/smithy/versions` (a version already there wins), then the links smithy wrote and
  `~/.smithy/kind` are removed, and `~/.smithy/bin` itself only when empty; later runs say nothing.
- The skill launcher never downloads: it runs the matching version, else `~/.local/bin/smithy` or
  `smithy` on PATH with a `smithy update <version>` notice, else prints the install line and exits 3.
  `warden doctor` names the same `smithy update <version>`.

## Consequences

- Good: half the release assets; updates are quiet and bounded in disk use.
- Bad: pinning a release before v0.24 (`install.sh 0.23.1`) installs that release's skills build,
  since its `smithy-<os>-<arch>` was the skills build. Skills older than v0.21 that look in
  `~/.smithy/bin` stop finding the binary and print the install line.

## Amendment (2026-12-03): one archive per platform

Ripgrep and smithy-md had grown each release to about 20 assets, with three downloads, checksums
and attestations per install, and a raw 97 MB `.exe` on Windows.

- Each platform ships one archive, `smithy-<os>-<arch>.tar.gz` (`smithy-windows-amd64.zip`,
  deflated, on Windows), holding `smithy`, `smithy-md`, `rg`, `LICENSE` and `ripgrep-LICENSE.txt`,
  plus `smithy-skills.tar.gz` and `checksums.txt`. `tools/scripts/release-build.sh` builds the set; it
  runs the same locally.
- `install.sh` downloads `checksums.txt` and that one archive, checks its checksum and attestation,
  and unpacks it into the version folder; an archive without smithy is refused, a missing helper is
  skipped with one line. A release whose `checksums.txt` lists no archive (before v0.28) installs
  from its loose `smithy-<os>-<arch>.gz` and `smithy-rg-*`, so pinning an old version keeps working.
- Transition: `smithy update` in v0.27 runs `install.sh` from `main`, but an install.sh from v0.27
  fetches `smithy-<os>-<arch>.gz` (`.exe` on Windows) and `smithy-rg-<os>-<arch>.gz`. v0.28 also
  publishes those loose files and `ripgrep-LICENSE.txt` (no `smithy-md-*`: no released install.sh
  fetches it). The block that writes them is marked in `release-build.sh`; v0.29 deletes it.
- v0.29: done. A release is the five archives, `smithy-skills.tar.gz` and `checksums.txt`.
  `install.sh` and `smithy update` refuse a version before v0.28 with a message to stop at v0.28
  first; the loose-asset install path is gone.

# Changes

Each pull request adds one fragment, `changes/<id>.md`, instead of editing `CHANGELOG.md` (two PRs
editing its Unreleased block conflict; two new files never do). `<id>` is the ticket (`TK-190`) or
the branch slug; letters, digits, `.`, `_` and `-`.

A fragment has the sections the CHANGELOG uses, in this order, each at most once and holding
bullets (`- ` per entry, an indented line continues one). Use only the ones you need:

```
### Highlights

- Plain sentence for people, shown in the GitHub release.

### New

- A new thing, one sentence.

### Fixed

- A fixed thing, one sentence.

### Details

- The technical bullet (TK-190, files, flags, decisions).
```

`go run ./tools/changes check` validates them and fails if the PR edits the Unreleased block of
`CHANGELOG.md` (CI sets `CHANGES_BASE`; locally pass `--base origin/<target>`). Only a release commit
may touch that block.

Release: `go run ./tools/changes release vX.Y.Z [--topic "Name"]` merges every fragment into
Unreleased (sections in order, fragments by file name), opens `## vX.Y.Z — date — Name` above it,
and deletes the fragments, then moves every version beyond the newest two into the top of
`docs/changelogs/archive.md` (`go run ./tools/changes archive` does just that step and can be rerun;
`check` treats it as part of a release, not an Unreleased edit). The release PR commits that with the `tools/launcher/VERSION` bump and the same version in
`apps/desktop/src-tauri` and `deploy/docker` (`tests/shared/run.sh` checks both).

Converting an in-flight PR: move the lines you added under Unreleased in `CHANGELOG.md` into
`changes/<id>.md` under the same `###` headings, and revert your edit of `CHANGELOG.md`
(`git checkout origin/<target> -- CHANGELOG.md`).

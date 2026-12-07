### Details

- Changelog fragments: a pull request adds `changes/<id>.md` instead of editing the Unreleased block of `CHANGELOG.md`, so parallel PRs no longer conflict on it. `tools/changes` (standard library only) has `check` (validates fragments; fails when a PR edits the Unreleased block directly, judged on the diff against the merge base, run by `tests/run.sh` and the `go` CI job) and `release vX.Y.Z [--topic T]` (merges the fragments into Unreleased, opens the version section and deletes them). The release workflow refuses a tag while fragments remain.

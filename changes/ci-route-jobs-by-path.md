### Details

- CI routing moves from `tools/scripts/ci-scope.sh` to `.github/ci-paths.yml`, read by a pinned `dorny/paths-filter` in the `scope` job (tested by `tests/ci/run.sh`); a new `skills` job runs the skill lint and per-skill tests, so a skills-only pull request skips the Go job, and the changelog check moves to `scope`.

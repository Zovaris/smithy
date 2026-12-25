### Fixed

- A fine-grained GitHub token no longer hides whether the checks of a pull request passed. smithy goes by GitHub Actions and the commit statuses, and tells you when the checks of other apps could not be seen. A bot in auto mode then asks before it merges.

### Details

- GitHub gives fine-grained tokens no permission for check runs. When it refuses them, `smithy verify`, `wait`, `pr-state`, `pr merge`, the pull request viewer and the bots' `merge` read the workflow runs and jobs and the commit statuses of the head commit, set against GitHub's own sum of all checks (`statusCheckRollup.state`, else `mergeable_state`). Anything that cannot be read, is on more than one page or still runs is never green. `pr-state` says what is missing in `why`; `verify` and `wait` on stderr. `pr merge` does not merge then: look at the pull request on GitHub and merge it there.
- A check result that smithy does not know counts as unfinished, not as nothing.
- The workflow trigger "a pull request went red" still needs a token that may read check runs, or the login of `gh`.

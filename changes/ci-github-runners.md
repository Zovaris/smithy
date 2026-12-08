### Details

- CI runs on GitHub-hosted runners (free for this public repository) instead of Blacksmith, and
  every job has a timeout, so a job no runner picks up fails instead of hanging.
- CI is faster: a `changes` job decides once what a pull request touches; the Go checks run as
  parallel lint, test, integration and fuzz jobs; pushes to `main` and `release/*` save the Go
  caches that pull requests restore; pull requests walk web sizes in chromium (the runner's Chrome)
  at every width and in webkit at one, while pushes walk the full matrix; the gate runs on a light
  runner and the demo job caches vhs.

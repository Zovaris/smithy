### Fixed

- Unattended workers may run `node --test`, `npm ci`, `npm run`, `cargo test`, `pytest`, `make test` and the other usual test, lint and lockfile install commands; before, only Go's and `npm test` were allowed and the issue ended up blocked.
- An issue's progress reaches Linear when its key is only in the daemon's environment (`LINEAR_API_KEY`): agents never get that key, so the daemon now sends their reports.

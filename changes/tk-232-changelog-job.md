### Details

- CI: the changelog fragment check runs in its own `changelog` job. The `scope` job only routes, so the Go toolchain install no longer delays the go, web, skills and lint jobs.

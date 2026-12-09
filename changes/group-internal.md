### Details

- The Go binary moved to `apps/cli` (`cmd/`, `internal/`); `internal/` is grouped by domain: `surface`, `agent`,
  `work`, `net`, `vcs`, `data`, `install`, `x`. `go.mod` stays at the root; package names are unchanged.

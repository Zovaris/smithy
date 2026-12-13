### Details

- Daemon event path (streamed replies and tool events): `BenchmarkLoad*` in `daemon/scale_test.go`, 64 sessions on an M-series Mac. A streamed text chunk drops from 6.9 us and 43 allocs to 2.2 us and 0 allocs (the reply's /btw tail is kept in a reused buffer and set under a per-session lock, not `sv.mu`, so chunks no longer wait behind store writes); a tool event drops from 103 to 19 allocs. Redact skips the secret rules a text cannot match (`work/proof`), with output unchanged. API and stored events are unchanged.

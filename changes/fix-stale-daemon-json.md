### Details

- TK-241. A `daemon.json` left in a container volume after `docker rm -f` no longer makes the next container refuse to start with "already running". The daemon counts a recorded process as running only when it is alive and a smithy daemon answers `/v1/hello` at the recorded address; otherwise the file is stale and is removed before the start. A real running daemon still refuses a second start, and `smithy stop` only signals a process it can verify.

### Details

- CI warms the Go race and coverage build with the embedded web UI. The browser
  check and release restore the shared Go cache, and release reuses the embedded
  UI build when its inputs match.

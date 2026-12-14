### Details

- TK-242. Removed the old-version paths: the deprecated `daemon.idle_exit` setting and the `smithy daemon --idle-exit` flag (use `daemon.mode` and `daemon.linger`, or `--mode` and `--linger`). The TUI and web app no longer fall back for a daemon without `/v1/services`, and the web storage page no longer says a server is older. `smithy uninstall` no longer looks for the removed container sandbox networks; it still removes `smithy-*` images. A stale `auto.sandbox container` setting now gets the generic "not off or native" error.

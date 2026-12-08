### Details

- The `apps` workflow caches Rust builds per target (warmed on `main`), runs the shell tests
  only in the pull request check, allows 45 minutes per build and accepts `desktop-vX.Y.Z` tags that
  rebuild the desktop alone and upload to the existing `vX.Y.Z` release.

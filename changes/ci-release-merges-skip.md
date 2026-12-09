### Fixed

- The desktop release build ran the web build from the old `web/` folder; it now uses `apps/web`.

### Details

- Desktop installers build only for a release (`v*` after the CLI release, or `desktop-v*`); no warm builds on
  `main`. Pushes that merge a pull request run no tests; merging a `release/*` branch into `main` runs nothing.

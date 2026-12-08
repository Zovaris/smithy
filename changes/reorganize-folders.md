### Details

- Repo layout: `web/` moved to `apps/web`, `apps/shell` to `apps/desktop`, `scripts/` to `tools/scripts`,
  `shared/` to `tools/launcher`, `demo/` to `tools/demo`, `changelogs/` to `docs/changelogs`. `skills/`, `install.sh`
  and `uninstall.sh` stay at the root (public URLs). CI path routing now runs the web job for `apps/web` changes.

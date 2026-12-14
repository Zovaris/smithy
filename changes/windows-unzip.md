### Fixed

- `install.sh` on Windows without `unzip` unpacks with Windows' own `tar.exe`; Git Bash's GNU tar read the `C:` path as a remote host and failed.

### New

- `install.sh` asks what to install: the CLI, the skills (they need the CLI) and the desktop app (`--desktop`, `--no-desktop`, `--no-cli` for the app only); it checks the installer against the release's new `desktop-checksums.txt` and its build attestation, and clears the macOS quarantine flag.
- `smt` is installed as a short name for `smithy`; `smithy uninstall` removes it and the desktop AppImage link.
- Download buttons for the desktop app in the README, and the Homebrew formula `smithy-cli` and cask `smithy-desktop` in `sthbryan/tap`.

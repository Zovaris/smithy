### New

- `install.sh` asks whether to install the desktop app too (`--desktop`, `--no-desktop`); it checks the installer against the release's new `desktop-checksums.txt` and its build attestation, and clears the macOS quarantine flag.
- `smt` is installed as a short name for `smithy`; `smithy uninstall` removes it and the desktop AppImage link.
- Download buttons for the desktop app in the README, and the Homebrew formula `smithy-cli` and cask `smithy-desktop` in `sthbryan/tap`.

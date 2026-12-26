# Install and update

## Install

```bash
curl -fsSL https://raw.githubusercontent.com/Zovaris/smithy/main/install.sh | sh                  # latest
curl -fsSL https://raw.githubusercontent.com/Zovaris/smithy/main/install.sh | sh -s 0.29.0        # pinned
curl -fsSL https://raw.githubusercontent.com/Zovaris/smithy/main/install.sh | sh -s -- --no-skills  # binary only
```

One install gets everything: the `smithy` binary (daemon, TUI, web and the CLI the skills call)
and the skills, which it copies into every agent it finds with `smithy skills install` (no Node
needed). `--no-skills` skips that step. `npx skills add Zovaris/smithy -g` still works if you prefer the skills CLI.

On a terminal it asks what to install: the CLI, the skills (they need the CLI) and the desktop app.
`--yes` asks nothing and installs the CLI and the skills (the desktop app only with `--desktop`),
and the PATH line is printed, not added; `--dry-run` prints the plan and downloads nothing. There
is no role question: `--server`, `--client` and `--both` are accepted and ignored. The daemon
starts when bare `smithy` needs it. To keep it always on, `smithy daemon install` runs it as a
service of this user; `install.sh` only suggests that.

```bash
curl -fsSL https://raw.githubusercontent.com/Zovaris/smithy/main/install.sh | sh -s -- --yes
```

## The daemon service

```bash
smithy daemon install            # run the daemon as a service of this user, mode persistent
smithy daemon install --system   # Linux: a system unit run as this user (needs root)
smithy daemon status             # installed or not, the running daemon's mode, when it exits
smithy daemon uninstall
```

macOS gets a launchd user agent (`~/Library/LaunchAgents/dev.smithy.daemon.plist`), Linux a
systemd user unit (`~/.config/systemd/user/smithy.service`; run `loginctl enable-linger $USER` so it
outlives your login), Windows a Task Scheduler task that starts at logon. The service records the
PATH of the shell you install it from, so the daemon finds the same agent CLIs (run install again
after changing PATH), restarts the daemon if it crashes, leaves workers running when it restarts,
and logs to `~/.smithy/daemon.log`. `smithy update` restarts an installed service on the new
binary; when `api:` sessions work inside the daemon it asks first, since they stop.

## Desktop app

Each release from v0.30 attaches the desktop app: `smithy-desktop-darwin-aarch64.dmg` (Apple
Silicon), `smithy-desktop-darwin-x86_64.dmg`, `smithy-desktop-linux-x86_64.AppImage` or `.deb`,
and `smithy-desktop-windows-x86_64.setup.exe`. It is one window on smithy: with smithy installed
it opens this machine's daemon (starting it if needed) and lists every saved server in the
menu at the top left; without it, open a `smithy://pair/...` link (`smithy remote on` prints one) and it pairs
and opens that server. Clicking such a link later asks first, then adds the server and switches to it. While it
runs (closing the window keeps it in the tray) it shows a native notification when a session ends or
fails or a decision waits, while its window is not in front. It updates itself from the tray (Check for updates).

Easiest: pick 3 when `install.sh` asks what to install (or pass `--desktop`; `--no-cli` installs the app alone). It downloads the installer for
your platform, checks it against the release's `desktop-checksums.txt` and its build attestation,
and installs it: `smithy.app` in `/Applications` (`~/Applications` if that is not writable) on
macOS, `~/.local/bin/smithy-desktop` (an AppImage) on Linux x64, the setup on Windows. There is no
build for Intel macOS or Linux arm64 yet. With Homebrew: `brew install --cask sthbryan/tap/smithy-desktop`.

The app is not notarized or code signed, so a manual download warns once:

- **macOS**: move it to Applications, then run `xattr -dr com.apple.quarantine /Applications/smithy.app`
  (or open it, then System Settings > Privacy & Security > Open Anyway). The installer and the
  cask do this for you.
- **Windows**: SmartScreen says it protected your PC: More info > Run anyway.
- **Linux**: `chmod +x` the AppImage, or install the `.deb`.

Tokens for servers the app paired itself are in `servers.json` (mode 0600) in its data folder
(`com.justcallmebryan.smithy`), never in the OS keychain.

## Update

```bash
smithy update            # binary + skills to the latest release
smithy update 0.29.0     # pin a version
smithy update --check    # print the current and latest version, change nothing
```

`smithy update` downloads `install.sh` from `main` and runs it with `--update`, so the same
checksum and attestation checks apply (`curl ... | sh -s -- --update` does the same). It refuses a
binary that is not `~/.local/bin/smithy` (a dev build) unless you pass `--force`.

Versions before v0.28 can't be installed or pinned: their releases have no archive, and both
`install.sh` and `smithy update` refuse them with a message. To upgrade from before v0.28, stop at
v0.28 first (`smithy update 0.28.0`), then update to the latest. From v0.31 or older, stop at v0.32 and
run `smithy roster` once to keep your model settings, or set them again afterwards
([why](roster.md#settings-from-before-the-roster)).

[`install.sh`](../install.sh) downloads one archive for your platform from the GitHub release
(`smithy-<os>-<arch>.tar.gz`, `smithy-windows-amd64.zip` on Windows) and unpacks smithy, its
helpers and their licenses into `~/.local/share/smithy/versions/<version>/` (`$XDG_DATA_HOME`), then links `~/.local/bin/smithy`
(`$XDG_BIN_HOME`) to it; on Windows `%LOCALAPPDATA%\smithy\versions\<version>\` and
`%LOCALAPPDATA%\Programs\smithy\smithy.exe`. Keys, the db, config and plans stay in `~/.smithy`.
It keeps the new version and the one it replaced, nothing older (a folder there not named like a
version stays). The skills never download: with no binary they print the install line, with
another version they name `smithy update <version>`. It verifies two things before installing:

- **Checksum:** a mismatch always refuses.
- **GitHub build attestation:** this needs `gh`. Without `gh`, nothing is installed unless you set
  `SMITHY_ALLOW_UNATTESTED=1`, which accepts the checksum alone.

The archive also holds two optional helpers that land next to the binary: ripgrep (`rg`, for
`smithy search --code`) and `smithy-md` (renders markdown in the TUI Plans view). A missing
helper is skipped with one line; smithy falls back (git ls-files, plain markdown). `SMITHY_RG` and `SMITHY_MD` point at another copy, or `off`.

Each skill ships a small launcher that runs the binary and never downloads anything. If the
installed version doesn't match the skills, the agent asks whether to run `install.sh` for you.

If `~/.local/bin` is not on your PATH, `install.sh` prints the exact line for your shell (zsh, bash
or fish) and, on a terminal, offers to add it (default no); use-smithy setup offers the same. On
Windows, add `%LOCALAPPDATA%\Programs\smithy` to your user PATH. `smithy doctor` shows the binary
version and whether `~/.local/bin` is on PATH.

## Uninstall

```bash
curl -fsSL https://raw.githubusercontent.com/Zovaris/smithy/main/uninstall.sh | sh   # or: smithy uninstall
```

It lists everything it would remove, with sizes, then asks (without a terminal it needs `--yes`):
the installed versions and the `smithy` command, the skill folders
`smithy skills install` wrote (only those), a running daemon, `smithy-*` container images left by older versions, the
`smithy-internal`/`smithy-egress` networks, and the PATH line install.sh or setup added.
`~/.smithy` stays unless you pass `--purge`, and then only after you type `purge` (without a
terminal: `--purge --confirm-purge`). Skills installed with `npx skills` are removed with
`npx skills remove`.

## Building from source

`go build ./apps/cli/cmd/smithy` builds smithy; the release adds the tags in `tools/scripts/release-tags.txt`: `grpcnotrace` and the `ts_omit_*` tags for tailscale features smithy does not use (ADR 0020).

## GitHub access

| You have | smithy uses |
|---|---|
| `gh` signed in | the GitHub CLI (recommended) |
| `GH_TOKEN` or `GITHUB_TOKEN` | the GitHub API |
| neither | pushes the branch and prints a compare URL |

## Keys

API keys live in `~/.smithy/auth.json` (mode 0600, AES-GCM encrypted with `~/.smithy/auth.key`, kept next to it), never in a config file. A plaintext `auth.json` from before v0.22 is refused: update through v0.27 first. Back up `auth.key` with `auth.json`: without it the keys cannot be read (delete both and set the keys again). Set them with
`smithy auth set <name>`, for example `smithy auth set linear < keyfile`.

Under `--profile auto` the allow-lists for claude and opencode deny reading both files, but any
process running as you can read `auth.json` and `auth.key`, agents included, unless the optional
OS sandbox (`auto.sandbox`, off by default) is on. Use test or least-privilege keys.

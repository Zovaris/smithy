# 0024 · Desktop app with Tauri 2, unsigned

- Status: accepted
- Date: 2026-12-04

## Context and Problem Statement

v0.30 adds a desktop app that controls many daemons. It keeps watching them when its windows are
closed and raises native notifications. It should reuse `web/` instead of adding a second UI.
There is no budget for paid code signing (the Apple Developer Program or an Authenticode
certificate). The repo is Go, with a Node toolchain for `web/` (ADR 0010). The research is in
TK-163 (apps, tauri3).

## Decision Outcome

- **Stack.** Rust and Tauri 2 (2.13), in `apps/shell`. Rust is allowed only under `apps/`.
  - The app bundles the `web/` build, made with a second Vite mode.
  - It talks to daemons through Tauri's native HTTP and WebSocket plugins, so no browser Origin
    or CORS rules apply.
  - Each server gets its own window.
  - Device tokens (ADR 0022) live in the OS keychain.
  - The Rust code stays thin: windows, tray, keychain, the watcher and notifications.
- **Tauri 3.** Stay on 2.x until two things are true: Tauri 3 is stable, and the http,
  websocket, notification and updater plugins have non-alpha 3.x releases. Then migrate with the
  official guide. Tauri 3 is in alpha today, and its guide says to keep production apps on 2.x.
- **No paid signing.**
  - macOS builds are ad-hoc signed (`signingIdentity: "-"`), which Apple Silicon needs to run
    them, and they are not notarized. The install docs give the
    `xattr -dr com.apple.quarantine` command and the Open Anyway steps.
  - Windows builds are unsigned. The docs explain the SmartScreen "Run anyway" step.
  - Linux ships an AppImage and a deb package.
- **Updater.** `tauri-plugin-updater`, signed with smithy's own minisign key from
  `tauri signer generate`. The public key ships in the app. The private key lives in a CI secret
  with an offline backup. If the key is lost, every installed app stops getting updates.
- **Platforms.** Desktop ships in v0.30. Android comes after v0.30, from the same Tauri project.
  iOS is out because it needs a paid Apple account.

### Considered and rejected

- **Wails v3.** It is Go only and could run the daemon inside the app, but:
  - it has no ready fetch and WebSocket replacement for a bundled UI;
  - it has no release action like `tauri-action`;
  - its mobile support is experimental;
  - it would bring CGO and new Go dependencies into the module.
- **Electron.** Every install would ship Chromium.
- **Tauri 3 alpha now.** Its APIs may change, and its plugins lag behind the 2.x ones.
- **A shell that only loads each daemon's own UI from its URL.** It would not work offline and
  could not watch many servers from one place. It stays as the fallback when a daemon is newer
  than the app.

## Consequences

- Good: one UI codebase for the daemon-served web UI, the PWA and the desktop app. No signing
  cost. A stable path to Android later.
- Bad: the app needs a Rust toolchain and CI on three operating systems. Every new macOS user
  meets Gatekeeper, and every new Windows user meets SmartScreen. The bundled UI talks to daemons
  of other versions, so it needs a supported version range and a contract test. The updater key
  is a single point of failure.

## Sources

- Tauri updater (the signature cannot be disabled; `signer generate`): https://v2.tauri.app/plugin/updater/
- Tauri macOS ad-hoc signing: https://v2.tauri.app/distribute/sign/macos/
- Tauri 3 migration guide (alpha; keep production apps on 2.x): https://v3.tauri.app/start/migrate/from-tauri-2/

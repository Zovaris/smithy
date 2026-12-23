### Highlights

- The libraries, the desktop shell and the Docker image smithy is built on are updated to current stable releases.

### Details

- Go: bubbletea 2.4.1, x/ansi 0.12.2, genai 1.85.0, tailscale.com 1.106.8, x/crypto 0.62.0 and the indirect modules. Held: wazero 1.11.0 (qjs 0.0.6 does not run on 1.12), `gvisor.dev/gvisor` (the commit tailscale.com requires), `gaissmai/bart` 0.30.0 (0.31 is a breaking release tailscale.com is not written for) and `modernc.org/libc` 1.83.2 (sqlite wants the version it pins).
- Web and desktop: virtual-core 3.22.2, TypeScript 7.1.2, Vite 8.4.5, Playwright 1.66.1, Tauri 2.13.1, tokio 1.55.0, window-vibrancy 0.9.0, and both lock files.
- Tools: cloudflared 2026.12.2; the Docker image uses Node 26 LTS on Debian 13; CI runs Node 26, golangci-lint 2.16.0, bun 1.5.0 and tidy 2.2.3. The demo workflow keeps vhs 0.9.0.
- Dependabot watches `apps/web` and `apps/desktop` for npm updates; it pointed at a folder that no longer exists.

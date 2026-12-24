<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/brand/banner-dark.png">
  <img alt="smithy: Coding agents from any provider, forged into reviewed, merged PRs." src="docs/brand/banner-light.png" width="100%">
</picture>

**Agent skills for planned, test-first, parallel software work.**

[![check](https://github.com/Zovaris/smithy/actions/workflows/check.yml/badge.svg)](https://github.com/Zovaris/smithy/actions/workflows/check.yml)
[![release](https://img.shields.io/github/v/release/Zovaris/smithy?sort=semver&label=release)](https://github.com/Zovaris/smithy/releases)
[![Go](https://img.shields.io/github/go-mod/go-version/Zovaris/smithy?logo=go&logoColor=white&label=Go)](go.mod)
[![license](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)

[![Agent Skills](https://img.shields.io/badge/format-SKILL.md-8b7fe0)](#skills)
[![Claude Code](https://img.shields.io/badge/Claude_Code-supported-d97757?logo=claude&logoColor=white)](#harnesses)
[![Codex](https://img.shields.io/badge/Codex-supported-412991?logo=openai&logoColor=white)](#harnesses)
[![OpenCode](https://img.shields.io/badge/OpenCode-supported-24292f)](#harnesses)
[![Cursor](https://img.shields.io/badge/Cursor-supported-000000)](#harnesses)
[![Antigravity CLI](https://img.shields.io/badge/Antigravity_CLI-supported-4285f4?logo=google&logoColor=white)](#harnesses)
[![Copilot CLI](https://img.shields.io/badge/Copilot_CLI-supported-24292f?logo=githubcopilot&logoColor=white)](#harnesses)
[![Grok Build](https://img.shields.io/badge/Grok_Build-supported-000000)](#harnesses)

[Usage](#usage) · [How it works](#how-it-works) · [Skills](#skills) ·
[Autonomous mode](#autonomous-mode) · [Chat and TUI](#chat-and-tui) · [Docs](#docs)

</div>

smithy turns your coding agent into a small engineering team: it plans before it builds, writes
the failing test first, runs tasks in parallel and keeps every pull request green until it merges.

> **If you are an AI agent:** read [docs/agents.md](docs/agents.md). In short:
> 1. install the skills with `npx skills add Zovaris/smithy -g -y --skill '*' -a <harness>`;
> 2. ask the user before running `install.sh`, and run it only on their yes;
> 3. run use-smithy setup with the user.

## Highlights

- **Plans first.** Brainstorm, spec and a task list before any code.
- **Test-first.** Every change starts from a failing test.
- **Proof, not claims.** "Tests pass" is a recorded receipt in the PR, and secrets are scanned before every push.
- **Parallel.** Many tasks at once, one worktree and one PR each.
- **PRs stay green.** CI fixes, rebases and review threads are handled for you.
- **You decide.** Nothing reaches production without your yes.
- **Learns with your yes.** Lessons backed by evidence go into your repo's standards.
- **Runs unattended.** Label an issue `auto`, or move it to a status you choose, and it gets built.
- **Any harness.** Claude Code, Codex, OpenCode, Cursor, Antigravity CLI, Copilot CLI, Grok Build, Pi, DeepSeek Harness, Qwen Code and FreeHand.
- **One roster.** Your models with a tier and the roles each may do; agents spawn children by role on any harness, up to a depth you set (1-5).
- **Desktop app.** One window for every session, on macOS, Linux and Windows.

## Usage

### Install

```bash
curl -fsSL https://raw.githubusercontent.com/Zovaris/smithy/main/install.sh | sh
```

This downloads the `smithy` binary, checks its checksum and build attestation, and copies the
skills into every agent it finds. No Node needed.

- Binary only: `curl ... | sh -s -- --no-skills` (add the skills later with `smithy skills install`).
- Pin a version: `curl ... | sh -s 0.29.0` (v0.28 or later).
- The binary lands in `~/.local/bin/smithy`, with `smt` as a short name. If that folder is not on PATH, the script prints the line to add.
- Homebrew: `brew install sthbryan/tap/smithy-cli` (same `smithy` and `smt` commands).
- Requires git. The attestation check needs [`gh`](https://cli.github.com); without `gh`, PRs fall
  back to `GH_TOKEN` or a compare URL.

Then, in your agent:

1. **"run use-smithy setup"** to choose models and settings (`smithy onboard` detects your harnesses and proposes the roster).
2. **Describe a task** (or `/smelt <task>`): it gets planned, built test-first and opened as a PR.
3. **Hand over several tasks** (or `/warden <tasks>`): you get one worker and one PR for each.

### Desktop app

[![macOS (Apple Silicon)](https://img.shields.io/badge/macOS-Apple%20Silicon-000000?logo=apple)](https://github.com/Zovaris/smithy/releases/latest/download/smithy-desktop-darwin-aarch64.dmg)
[![Windows](https://img.shields.io/badge/Windows-x64-0078D4)](https://github.com/Zovaris/smithy/releases/latest/download/smithy-desktop-windows-x86_64.setup.exe)
[![Linux AppImage](https://img.shields.io/badge/Linux-AppImage-FCC624?logo=linux&logoColor=black)](https://github.com/Zovaris/smithy/releases/latest/download/smithy-desktop-linux-x86_64.AppImage)
[![Linux deb](https://img.shields.io/badge/Linux-.deb-A81D33?logo=debian)](https://github.com/Zovaris/smithy/releases/latest/download/smithy-desktop-linux-x86_64.deb)

The installer asks what to install (CLI, skills, desktop app; `--desktop`, `--no-desktop`), or
`brew install --cask sthbryan/tap/smithy-desktop`. It opens on this machine's daemon, or connects
to a saved server, and updates itself. The app is not notarized: the installer and the cask clear
the macOS quarantine flag; a manual `.dmg` download needs the first-run step in
[docs/install.md](docs/install.md#desktop-app).

### Update

```bash
smithy update            # binary and skills to the latest release
smithy update --check    # compare versions, change nothing
smithy update 0.29.0     # a specific version
```

Rerunning the installer with `sh -s -- --update` does the same.

### Uninstall

```bash
smithy uninstall
```

It lists what it removes, then asks: the binary, the skills it installed, a running daemon and the
PATH line it added. Your keys and settings in `~/.smithy` stay unless you pass `--purge`.

More options: [docs/install.md](docs/install.md).

## How it works

![How the smithy skills work together](docs/flow.svg)

| Step | What happens |
|---|---|
| **Route** | use-smithy picks the right skill for each request |
| **Plan** | smelt writes a task list (`NN-<slug>.md`) shared with warden |
| **Build** | one task with smelt, or many in parallel with warden |
| **Prove** | `smithy receipt` records test runs; `smithy scan` blocks secrets |
| **Keep green** | tend fixes CI, rebases and answers reviews |
| **Learn** | up to 3 lessons per PR, each with evidence, kept only on your yes |

## Skills

| Skill | What it does |
|---|---|
| [use-smithy](skills/use-smithy/README.md) | Routes work to the other skills. **Install it.** |
| [smelt](skills/smelt/README.md) | One task end to end: spec, TDD, review, PR |
| [warden](skills/warden/README.md) | Many tasks in parallel, one worker and PR each |
| [tend](skills/tend/README.md) | Keeps PRs mergeable and watches the repo |
| [ledger](skills/ledger/README.md) | ADRs, glossary, standards and doc drift |
| [scout](skills/scout/README.md) | Read-only answers with sources |
| [hush](skills/hush/README.md) | Does the task with no talk |
| [simple](skills/simple/README.md) | Short, plain replies |
| [refine](skills/refine/README.md) | Turns a rough prompt into a structured one (you run it: `/refine`) |

## Autonomous mode

Label an issue `auto` on GitHub or Linear, or move it to a Linear status you choose, and smithy builds it
unattended and reports back. It can also [talk and build in a chat](docs/autonomous.md#a-bot-in-a-chat) and
[write a spec first](docs/autonomous.md#a-spec-first).

![How autonomous mode works](docs/auto.svg)

Autonomous mode and the repo watcher are off by default; you turn each on.

```bash
smithy config set auto.sources github,linear
smithy auto on         # builds approved issues in the daemon; smithy auto off stops it
smithy auto serve      # the same without the harness; Esc/q stops it
smithy tend fix        # the daemon fixes batch PRs; smithy tend watch only shows them, smithy tend off stops it
smithy status          # the daemon's services, one line each
smithy stats           # the harness on /stats: agents, decisions, activity
```

The spend is bounded by a daily cap and an hours window. Workers can run in a sandbox, and an
opt-in pool spreads the work across your own accounts. Read
[docs/autonomous.md](docs/autonomous.md) before running it: issue text can carry injected
instructions.

## Harnesses

| Harness | Start a skill | Warden workers |
|---|---|---|
| Claude Code (desktop, CLI) | `/smelt` | app sessions, `claude --bg` |
| Codex CLI | `$smelt` | `codex exec` |
| OpenCode | `@smelt` | `opencode run` |
| Cursor CLI | `/smelt` | `cursor-agent -p` |
| Antigravity CLI (`agy`) | "use smelt" | `agy -p` |
| GitHub Copilot CLI | "use smelt" | `copilot -p` |
| Grok Build | "use smelt" | `grok -p` |
| Pi | `/skill:smelt` | `pi -p` |
| DeepSeek Harness | `/smelt` | `dsh headless` |
| Qwen Code | driven by smithy | `qwen -p`, ACP |
| FreeHand | driven by smithy | `freehand -p`, ACP |

Each harness joins on the first rung it supports (ACP, headless, or a terminal with status hooks). Skills folders, the ladder, background behavior and custom agents: [docs/harnesses.md](docs/harnesses.md).

## The smithy binary

![How a skill runs the smithy binary](docs/binary.svg)

One small Go binary does the mechanical work: settings, branch names, task lists, commits, PRs and
waiting on CI without spending tokens.

```bash
smithy wait pr:42                    # until checks finish, merge, conflict or review
smithy status                        # every task list and batch on this machine
smithy receipt run -- go test ./...  # record a test run for the PR
smithy scan                          # secrets in what the change adds
smithy rules                         # which AGENTS.md rules a CI check or hook can enforce
```

`smithy help` lists the commands by task; `smithy help <command>` shows usage, flags and
examples for one (`smithy help --all` adds the commands the skills call).

## Chat and TUI

![How the smithy harness works](docs/harness.svg)

Run `smithy` to open a chat with any agent CLI above. A local daemon runs the sessions, and the
TUI and the web are two views of it, so you can leave and come back, or open the same sessions
from your phone.

- Optional session tabs (`ui.agent_tabs`, off by default; an `agents N` chip in the header opens the agents panel), a sidebar with context, spend and the session's PRs and issues, live.
- Agents can spawn child agents (`spawn`, `await`, `get`, `cancel`); the agents panel and the web draw the whole tree under its parent, at any depth.
- Modals for agent, model, skills and settings; `ctrl+k` opens the palette.
- `/name` runs any installed skill; `!cmd` runs a shell command; `/goal` keeps a session going until it is done. `/btw` asks a side question without interrupting it. `/chill` turns the screen into a calm forge while turns run. Agents can ask up to four related questions in one card, and show a preview (a sketch, a diff, an image) for each option.
- Workflows (a flow of steps or a plain prompt) you run with `/run` or a click, and `/cron` that
  runs them on time, a webhook, a GitHub event or a file change ([docs/workflows.md](docs/workflows.md)).
- Seven themes and a first-run welcome.
- `/detach` quits and keeps the daemon running.

| First run | Working session |
|---|---|
| ![Welcome screen](docs/demo/welcome-flame-steel.png) | ![Chat with a pending decision](docs/demo/header-steel-1280-running.png) |
| **Palette (`ctrl+k`)** | **Same session on the web** |
| ![Command palette](docs/demo/modal-steel-palette.png) | ![Web view](docs/demo/web-session-1440.png) |
| **Home (light)** | **Home (dark)** |
| ![Web home in light, An Iron Forge](docs/demo/web-home-light-1440.png) | ![Web home in dark, An Iron Forge](docs/demo/web-home-dark-1440.png) |

The web and the desktop app have the same pages as the TUI. Settings → Roster edits your models, roles and limits (spawn depth 1-5, default 3). Your bots
and the sessions that move stand in a row at the top; every page opens from the grid at its right or
from the search (⌘K or Ctrl+K). Behind the home stands the light of the bot you write to, a
public-domain painting, flowing lines or nothing (Settings → Appearance).
`smithy web open` opens the web; install it as an app from Chrome, or with Add to Home Screen on
iOS.

| Board | Stats | New session |
|---|---|---|
| ![Web board](docs/demo/web-board-1440.png) | ![Web stats](docs/demo/web-stats-1440.png) | ![Web new session with folder picker](docs/demo/web-picker-1440.png) |

Every key and command: [docs/harness-guide.md](docs/harness-guide.md).

## Docs

- [Install and update](docs/install.md)
- [Settings](docs/settings.md)
- [Roster, roles and spawn](docs/roster.md)
- [Autonomous mode](docs/autonomous.md)
- [Always-on in Docker, with Discord and Linear](docs/docker.md)
- [Harnesses](docs/harnesses.md)
- [Skills, tools and apps](docs/apps.md)
- [Chat and TUI guide](docs/harness-guide.md)
- [Workflows and cron](docs/workflows.md)
- [For AI agents](docs/agents.md)
- [API backend and benchmark](docs/api-backend.md)
- [Changelog](CHANGELOG.md) ([older](docs/changelogs/archive.md)) · [Contributing](CONTRIBUTING.md) · [Security](SECURITY.md)

GitHub is the only forge today; GitLab and Bitbucket come later.

## Credits

Ideas borrowed from [firstmate](https://github.com/kunchenguid/firstmate),
[dsh-superagent-prototype](https://github.com/deepseek-ai/dsh-superagent-prototype),
[mattpocock/skills](https://github.com/mattpocock/skills),
[superpowers](https://github.com/obra/superpowers) and
[scriptify](https://github.com/pfcoperez/scriptify).

## License

[Apache-2.0](LICENSE). The web app's icons are [Lucide](https://lucide.dev) (ISC) and, for the logos of agents
and apps, [Simple Icons](https://simpleicons.org) (CC0); the bots' faces started from
[Winkfold](https://winkfold.akoder.xyz/) (MIT). The smithy name, logo and app icon are not licensed: see
[TRADEMARKS.md](TRADEMARKS.md).

# Glossary

One set of words for the web app and the TUI. When a label changes, it changes here, in
`apps/web/src/lib/router.ts` (`GROUPS`) and in `apps/cli/internal/surface/tui/chat/nav.go` (`navGroups`); a test on each
side keeps them equal.

## Navigation

The same items, in the same order and groups, on both surfaces.

| Group | Item | Web | TUI chat | Holds |
|---|---|---|---|---|
| Work | Sessions | Sessions page (`#/sessions`: every session, filters, pages); the list from "code" in the bar, New session; a session at `#/s/<id>` | `/sessions` (tab) | every session, running first |
| Work | Decisions | Decisions page | `/decisions` | questions and approvals that wait on you |
| Work | Projects | Projects page (`#/projects`; `#/projects/@current` is the one in use) | `/projects` | the folders smithy knows, their branches and what was spent in them |
| Work | Board | Board page | `/board` | the task files by status |
| Work | Plans | Plans page (`#/plans`, a plan at `#/plans/<repo>/<plan>`, a file after it) | `/plans` | each plan's spec and tasks, read-only |
| Watch | Stats | Stats page | `/stats` (`smithy stats`) | the forge at a glance: Overview, Agents, Incoming, Decisions, Done, Activity, Worktrees, Plans, System, History |
| Watch | Usage | Usage page | `/usage` | usage only: today's spend and cap, tokens, usage charts, lifetime |
| Watch | Bench | Bench page | `/bench` (opens the web page) | the agent bench and its runs |
| Automate | Bots | row at the top and Bots page (`#/bots`); `#/bots/<name>` opens your conversation with one, `#/bots/<name>/new` starts another topic | `/bots` | who you can talk to here and in your chat channels: what waits on you, its conversations, its routines and its file |
| Automate | Automations | Automations page (`#/automations/cron` and `#/automations/workflows` go to their part) | `/automations` (Automations panel: workflows and cron tabs) | workflows and cron |
| Automate | Memory | Memory page | `/memory` | what agents remember about you and the project |
| Configure | Agents | Agents page (`#/agents`) | | each agent smithy can run: ready or missing, its version and what it did lately |
| Configure | Skills | Skills page (`#/skills`) | `/skills` | the skills of every agent, on or off |
| Configure | Tools | Tools page (`#/tools`) | `/tools` (on and off) | the tools a session has and how much each was used |
| Configure | Apps | Apps page (`#/apps`) | | your accounts in other apps, through Composio ([apps](apps.md)) |
| Configure | Settings | Settings page | `/settings` (`/config`) | every setting; the build version (About) |

`smithy stats` names its views the same way where they overlap: its **Decisions** view (key 4)
was "Needs you".

## Keys

| Action | Web | TUI chat |
|---|---|---|
| Jump to the Nth navigation item | ⌥⇧1 … ⌥⇧9, ⌥⇧0 for Settings and ⌥⇧- for Bots (Alt+Shift+1 … 9, 0, -) | palette (ctrl+k), Go to group, or the `/` command |
| New session | ⌥N | `/new` |
| Command palette | ⌘K / ctrl+k | ctrl+k |
| Focus split pane 1 or 2 | ⌥1, ⌥2 | alt+1, alt+2 |
| Keep the list of sessions open at the left (web); show or hide the side panel | ⌥[, ⌥] | `/sidebar` (the panel) |
| Search every file of the folder (in `/files`) | Ctrl+Shift+F | Ctrl+F |

The web reads `KeyboardEvent.code`, so ⌥⇧digit works on macOS whatever character Option types.
The TUI has no page-jump keys: terminals send Alt+Shift+digit as layout-specific symbols, and
alt+1 and alt+2 already focus the split panes. `smithy stats` keeps 1–9 and 0 for its own views.

## Terms

- **Session**: one conversation with one agent in one folder.
- **Project**: the folder smithy is open in, resolved to its git root. The daemon owns the list
  (`/projects`, the Projects page): pinned projects, folders a local TUI opened (recent, kept in
  memory) and the folders of sessions. A folder holding repos is a **parent project**; its repos
  nest under it.
- **Decision**: a question or approval an agent or smithy waits on you for. The web's Decisions
  page and the TUI's `/decisions` and `smithy stats` Decisions view list the same ones.
- **Agent**: a CLI (Claude Code, Codex, …) or an API model smithy can start a session with.
  "Agents" in the TUI's tab panel and the web's side panel is the list of running ones; usage
  usage charts live on Usage.
- **Roster**: your models, each with one tier (cheap, mid, strong, top) and the roles it may do,
  plus the roles' `spawn` lists and the limits (spawn depth 1-5, default 3; running agents). One
  list for every harness: Settings → Models on the web, `smithy roster` and `smithy onboard` in a
  terminal ([roster.md](roster.md)).
- **Role**: what a model may do (orchestrate, plan, build, test, review, explore, docs, decide,
  watch, or your own). Not a model selector: `roles.main` is the model chain of new sessions.
- **Task tree**: the children an agent starts with `spawn`, and theirs, kept across restarts; the
  agents panel and the web draw it under the parent at any depth.
- **Tend**: smithy watching your PRs. Off leaves them alone, Watch tells you when one goes red or
  conflicts, Fix also starts a session to make it green.
- **Automation**: a workflow or a prompt that runs on its own, on time or on an event (cron).
- **Session tools**: read-only views of the open session's folder, the same command in the web and
  the TUI: `/files` (the folder), `/pr` (the branch and its PR) and `/commits` (the git history:
  graph, refs, a ref picker, path and text filters; a commit opens in the `/pr` diff view).

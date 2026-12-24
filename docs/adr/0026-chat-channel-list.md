# 0026 · A list of chat channels, apart from the bot connection

- Status: accepted
- Date: 2026-12-23

## Context and Problem Statement

Each chat app had two fixed places, `connect.<app>.notify` and `connect.<app>.chat`, and what a
message did depended on which one it was written in. One bot could not serve an ideas channel, three
projects and two Discord servers at once, and nothing said which messages were meant for smithy.
Saved state (threads, pending decisions) was keyed by app, so two channels of one app would have
shared it.

## Decision Outcome

**A channel is data; a bot is a connection.** `connect.channels` in the user's `config.json` is a
JSON list of `{name, app, bot?, channel, mode, trigger?, project?, users[], kinds[], prompt?}`. All
channels of a bot share its one connection, because a bot token has a single receiver.

- **One key with a structured value**, as `roster` and `mcp.servers` have. Flat keys per channel
  would need a naming scheme and could be half set. The list is checked as a whole when it is set. When
  it is read, a bad entry turns off only itself and says why in `/channels` and Settings.
- **User settings only.** The list decides who drives agents and where, so a repo's config cannot
  set it, nor any `connect.telegram|slack|discord.*` key. Only the owner's device may write the list.
- **Modes** are `notify` (sends, starts nothing), `chat` (a message starts a session in `project`)
  and `ideas` (a message goes to the same intake as `idea:`, planned in `project`). **Triggers** are
  `all` and `tag` (`#smithy`, a leading `smithy:`, or a mention of the bot). Ideas defaults to `tag`,
  chat to `all`. The tag is checked in code before anything else runs, so an untagged message costs
  nothing. It decides what may *start* work: a reply in a thread smithy opened needs no tag.
- **`users` is enforced per channel**, and an empty list hears nobody. `kinds` picks a channel's
  alerts: a notify channel without it takes `notify.kinds`, a chat or ideas channel takes none but
  those of its own sessions.
- **`prompt` is text for the model**, added to the system prompt of the channel's sessions and kept
  with the session. It reaches no flag, environment setting or permission rule.
- **State in `connect.json` is keyed by channel**, `<app>/<id>`. The first start after the update
  moves the old app-keyed threads, decisions and queue to the channel each belongs to.
- **Old keys stay.** They are read as channels ("discord notifications", "discord chat") and are not
  rewritten, so nothing changes for whoever sets nothing new. A list entry for the same place
  replaces the old one.
- **`bot` names the connection**, `default` unless set. A named bot adds its name to the state key
  (`<app>:<bot>/<id>`), so state from before stays valid. See the amendment.
- **A channel with a project or a prompt stays on the daemon that has the bot**: both belong to that
  machine, so `/server` does not move them.

## Consequences

- Going back to an older version keeps the settings, but it does not read the new state keys: threads
  opened before are forgotten there.
- The channels page of [bot channels](../design/bot-channels.md) is about agents talking to each
  other. A chat channel here is one of the adapters it names: `(app, bot, id)` maps to its channel and
  `users` to its sender allowlist.

## Amendment: several bots, and channels edited in the UI (TK-297)

- **A bot is only a name and a token**, `<app>:<bot>` in the key store. It has no config of its own:
  what a bot remembers or is like belongs to an agent, which can later attach to a channel.
- **One bot answers in a shared channel**, picked in code before a model runs: a mention, then the
  thread's owner, then the first channel in the list that takes the message. List order was chosen
  over a "main bot" setting because it needs no new concept and always gives one answer. If that bot
  is off, the next one takes over. Messages from any bot are dropped, which is what prevents loops.
- **A refused token is that bot's state, not an error of the daemon**: its channels show the reason,
  nothing is queued for them, and it is tried again every minute.
- **Changes count while the daemon runs.** It reads the settings every few seconds and after each
  save, and replaces only the connections whose token or channels changed. The old receiver ends
  before the new one starts, so a token never has two. Threads and sessions are state, not part of a
  connection. A channel moved to another bot in the same place keeps its threads.
- **An edit is refused rather than merged** when the settings changed since the list was read (409).
  Other entries are written back as they were read, also those smithy cannot read; one of those can
  be removed but not edited.
- **Older settings are never changed silently.** Editing such a channel adds an entry over it; only
  moving or removing the channel drops the setting, after a question that names it.
- **Two endpoints instead of the generic setting one**, whose 4 KB body is too small for a prompt.
  Both take the owner's token only, as the setting does.

## Amendment: ideas become issues (TK-294)

- **The model proposes, code decides.** The planner prints questions or tasks. The daemon allows one
  round of at most three questions, and creates nothing without a yes from a user of the channel.
- **An idea's notes go only to the thread of its message**, whatever the channel's `kinds`, and to no
  other channel, so a `users` list elsewhere never approves it. The inbox and push get them too.
- **One tracker, fixed with the plan**: Linear when it has a key and a team, else the board. There is
  no fallback after the yes; a failing Linear asks to try again.
- **An id per issue before it is sent.** Linear takes a UUID from the client, stored with the plan. After
  any error the issue is looked up by it, so a lost answer is found and not repeated.
- **The `intake` label holds an issue in every source** until a person acts on it. A status of
  `auto.statuses` or `auto.spec_statuses`, or the opt-in label, outranks it, so a person approves or asks
  for a spec with one move and never has to remove a label. The spec step outranks the opt-in label. A
  board task with no Linear issue has a status only with the spec step on; else the label is removed.

## Amendment: a bot is a file (TK-209, TK-208)

- **What answers in a channel is data too**: `~/.smithy/bots/<name>.md`, named by the channel's `as`. The
  field `bot` stays what it was, the connection and its token: one token can carry several bots in several
  channels.
- **A Markdown file with a short header**, as skills are, instead of a setting: instructions are prose
  that people edit and share. An unknown key is an error, so a typo never passes for a setting.
- **The main bot is one of them**, built in and replaceable by a file of the same name. Nothing in the code
  asks which bot it is; a bot that needed code of its own would mean the design is wrong.
- **Code keeps the limits**: who is heard (`users`), secrets, and the merge. The bot says a pull request is
  ready, and the daemon checks it and decides by `autonomy` whether to merge or to ask. It works the same
  on every harness, because it is an MCP tool and not a permission rule of one of them.
- **The merge guard is not a wall**: the session has a GitHub token, so only a branch rule on GitHub stops
  an agent that means to get around it.

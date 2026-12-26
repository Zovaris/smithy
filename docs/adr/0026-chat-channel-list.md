# 0026 · A list of chat channels, apart from the bot connection

- Status: accepted
- Date: 2026-12-23

## Context and Problem Statement

Each chat app had two fixed places, `connect.<app>.notify` and `connect.<app>.chat`, and what a
message did depended on which one it was written in. One bot could not serve three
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
- **Modes** are `notify` (sends, starts nothing) and `chat` (a message starts a session in `project`).
  **Triggers** are `all`, the default, and `tag` (`#smithy`, a leading `smithy:`, or a mention of the bot). The tag is checked in code before anything else runs, so an untagged message costs
  nothing. It decides what may *start* work: a reply in a thread smithy opened needs no tag.
- **`users` is enforced per channel**, and an empty list hears nobody. `kinds` picks a channel's
  alerts: a notify channel without it takes `notify.kinds`, a chat channel takes none but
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

## Amendment: a bot files issues (TK-294, TK-300)

- **There is no idea flow.** `idea:` in a chat and a planner behind it (questions, a plan, Approve, a branch
  per idea) were built and removed before a release: fixed steps and phrases in code, for one use, that no
  other bot could share. A bot that turns ideas into issues is a file with instructions and the tool `issue`.
- **The tool holds the key, not the bot.** The daemon creates the issue in the project's tracker: Linear when
  it has a key and a team, else the board, with no fallback from one to the other.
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

## Amendment: a bot's routines (TK-209)

- **A routine is a cron entry with a channel and a bot**, not a second scheduler. It is pinned, listed,
  run by hand and kept in history like any other.
- **A bot proposes it and a person turns it on.** The question holds the whole entry, so what is turned on
  is what was shown. The button also names the time zone: a time said in a chat is the person's, not the
  server's.
- **It says nothing with one fixed token**, `NO_REPLY` on its last line, and not by guessing from the text.
  A failure is always told.
- **The limits are in code**: 15 minutes between runs, off after three failures in a row, and a routine's
  session cannot create or change routines.
- **The run answers in a thread it opens at the end**, or when it has to ask something. Before that, nothing
  shows it is working: most runs that have nothing to tell should leave no trace.

## Amendment: a bot can propose a bot

- **A person creates it, with a button**, as with a routine: the question holds the whole file and the
  channel, and both are checked again when it is pressed.
- **A new channel is an entry like any other**, saved the way Settings does. A channel has one bot, so one that
  has its own is refused; the ones where the main bot answers are free.
- **A Telegram topic can be a channel**, `<group>/<topic>`. Telegram has no threads inside a topic, so it is
  one conversation. Opening a topic per conversation, as a group does, would scatter the bot over the group.
- **A missing permission costs the channel and not the bot**, and is named.

## Amendment: bots that act by themselves

- **A wake is one time, in the same conversation.** The bot goes on with what it knows, where a routine starts
  anew each run. A wake on a pull request is looked up by the daemon, so waiting costs no tokens.
- **Auto mode covers routines.** Who lets a bot merge by itself lets it plan its own work; it says what it turned
  on. From the sixth in a channel on it asks again.
- **Bots talk inside smithy and not in the channels.** Hearing bots in a channel would let any bot there start
  work, and two of them could go on without end. A question is a session with a parent, as subagents are, and what
  comes back is marked as another agent's words.
- **What ends it is in code**: 15 minutes at least, six wakes in a row without a person, three bots in one line of
  questions, five messages each way about one, eight questions an hour. No instruction has to hold for that.
- **The strictest bot in a line of questions decides.** Else a bot in manual mode gets its merge by asking one in auto
  mode. What another agent writes never counts as a person being there.
- **No room for several bots.** A person names them with `@` in a conversation with one, which asks the others. A
  shared room needs a rule for who speaks next, and each bot would read, and pay for, all that the others say.
- **An event gives addresses and no titles.** Anybody can open a pull request, and its title would be the first
  thing the run reads.

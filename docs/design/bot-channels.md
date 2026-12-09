# Bot channels (design only)

Status: design only. Nothing here is built; v0.40 ships the classic tree (parent and child) from
[ADR 0025](../adr/0025-roster-roles-and-spawn.md). This page fixes the schema so the tree does not
need rework when a bot arrives.

## Why

Today an agent talks to its parent and its children, and a question goes up the tree until the user.
A bot (Telegram, Slack, Discord, the TUI, web or desktop as thin adapters) needs agents that talk to
peers, and a way for a worker to ask the user directly. Channels give both with one shape.

## Schema

```
channel { id, name, members[agent|user], kind: dm|group|topic }
message { id, channel, from, to?, reply_to?, body, artifacts[], at }
policy  { sender allowlist, who may post where, approvals by action class }
peers   members of a channel; replace parent and child in bot mode
```

- `members` holds agent task ids or user ids. A user is a member like any other; each chat service is
  an adapter that maps its chat to a channel.
- `message.to` is optional: empty means the whole channel. `artifacts` reuse the result shape of
  ADR 0025 (PR url, branch, files, report path).
- `policy` is checked on every post: a sender not on the allowlist is dropped, a member may post only
  where the policy lets it, and an action class (config or credential change, merge, spend) needs an
  approval from a user member before it runs.

## How the tree maps

```
tree today                 channels later
parent <-> child           an implicit dm channel per edge
siblings, via the parent   a topic channel per run (#run-<id>)
child asks the parent      the child posts to its dm; the orchestrator, else decide, else the user
user                       a member of the run's channels
```

The tree stays the source of who spawned whom (depth, cancel of a subtree). Channels only carry
talk; they never create or cancel tasks.

## Storage and limits

SQLite, next to the events and tasks tables, with an index on `(channel, at)`. Mail limits (size,
rate, unread count) move from the whole bus to each channel. Message bodies follow the same rule as
results: short, with evidence linked, not pasted.

## Not in scope

Heartbeats and silent no-op replies, a per-day spend budget, auto-installed third-party skills and
the adapters themselves. They sit on top of this schema when bot mode is decided.

# 0027 · Other apps through Composio, behind the daemon

- Status: accepted
- Date: 2026-12-24

## Context and Problem Statement

Bots are asked about mail, calendars and documents. Each of those services needs its own sign-in, API
and upkeep, and smithy has none of them. Composio offers over a thousand with one key and hosts the
sign-in. Its usual setup hands each agent an MCP address and the key in a header, and that key opens
every connected app to whoever holds it.

## Decision Outcome

**The daemon holds the key and is the only one that talks to Composio.** An agent gets one more server
of smithy's own, `smithy mcp --apps`, with two tools: `apps_search` finds actions and `apps_run` runs
one. Both go to the daemon, which knows the session, checks what it may use and calls Composio's REST
API (v3.1).

- **The key never leaves the daemon.** It is in smithy's key store as `composio`, like the others. It is in no
  command line, agent environment, config file, event, log or API answer.
- **Nobody may use an app until you choose who**: some bots, all bots, coding sessions. This is checked
  at each call, and the Composio session behind it is made only with the allowed apps, so
  a wrong check in one place is not enough. Choices are in `~/.smithy/apps.json`, which no repo can set.
- **It asks before it writes**, on by default for each app. Composio marks the actions that only read;
  any other, also one without a mark, becomes a decision that shows the action and what it sends. No
  answer in 10 minutes is a no.
- **Composio's own helpers are off**: its remote shell, its raw API proxy, and connecting accounts from a chat.
  Each would go around the two rules above.
- **Two tools and not hundreds**, so a session with ten apps costs the context of two tools.
- **GitHub, Linear, Discord, Slack and Telegram stay native** and are not offered through Composio. The
  rules on merges, issues and who a bot hears are in smithy's own code and would not hold there.
- **Composio is told one user name, `smithy`**, for everyone. The project behind the key belongs to one person, so
  a name would tell nobody apart.
- **A client in the standard library.** It is ten short calls, less than an SDK would bring.

## Considered and rejected

- **Composio's MCP address in each agent's config**: simplest, but it writes the key where the agent can
  read it, and smithy could neither ask nor limit a bot.
- **One integration per app**: the sign-ins alone are more work than the rest of smithy's connectors.

## Consequences

- What an app sends and returns goes through Composio's servers. The Apps page says so before asking for the key.
- Apps need the daemon running, and stop when Composio is down.
- "Only reads" is Composio's word. A tool it marks wrongly would run without a question.
- Removing the key leaves the accounts connected at Composio; disconnecting an app removes its account there.

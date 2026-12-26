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

### Two kinds of key

A person on Composio's plan "For You" gets a personal key (`ck_`) and no project. The REST API refuses it;
Composio's MCP server at `connect.composio.dev` takes it. smithy picks the way from the key, and the page, the
two tools and the rules are the same. What differs there, and what smithy does about it:

- **The server is called by the daemon and is not given to agents.** Of its tools smithy uses four: search,
  read schemas, run, and manage sign-ins. Its remote shell, workbench, raw requests, saved skills and feedback are not
  reachable, and no app called `composio` can be opened, by hand in `apps.json` either.
- **Its instructions stay out of every prompt.** They tell an assistant to prefer Composio over its other tools and
  to spend from the person's wallet. Agents get slugs, descriptions and schemas, labelled as data.
- **It has no sessions limited to some apps**, so the client checks the app of each action itself, a second time after the
  daemon.
- **It gives no read or write mark**, so every action counts as one that writes and asks. The public docs pages do
  carry the marks, in the internal format of a web page; that is no ground to run something unasked. The person can
  answer "always allow" for one action instead, which is offered only when Composio gives no mark.
- **An action always names the person's own account.** Without one Composio may run it on an account of its own and
  charge the wallet.
- **The list of apps is the table in Composio's public docs** (`docs.composio.dev/toolkits.md`), read without the key and
  kept for 12 hours, because the server has no such list.

## Considered and rejected

- **Composio's MCP address in each agent's config**: simplest, but it writes the key where the agent can
  read it, and smithy could neither ask nor limit a bot.
- **One integration per app**: the sign-ins alone are more work than the rest of smithy's connectors.

## Consequences

- What an app sends and returns goes through Composio's servers. The Apps page says so before asking for the key.
- Apps need the daemon running, and stop when Composio is down.
- With a personal key smithy depends on the replies of that server, which are described less closely than the REST API.
- "Only reads" is Composio's word. A tool it marks wrongly would run without a question.
- Removing the key leaves the accounts connected at Composio; disconnecting an app removes its account there.

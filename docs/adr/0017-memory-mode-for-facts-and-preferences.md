# 0017 · Memory mode for facts and preferences

- Status: accepted
- Date: 2026-12-01
- Narrows: [0005](0005-learning-lives-in-repo-docs-not-a-memory-service.md)

## Context and Problem Statement

ADR 0005 kept all learning in reviewed repo docs and rejected a memory service, because stores
that only grow spread errors and cost tokens. But many useful facts are not repo rules: what the
user prefers in every repo, or what one agent found out about a project that the next agent, in
another harness, should know. Today each harness keeps its own memory (Claude Code auto memory,
Codex memories) and smithy, which launches all of them, shares nothing between them (TK-115).

## Considered Options

- Keep 0005 as is: facts stay in each harness's own memory, not shared.
- A vector memory service (mem0, Letta, Zep): a new dependency, memory text sent to an embedding
  provider, and vendor-run results.
- Memory mode in smithy's own store: SQLite FTS5 in the harness build's `smithy.db`, the way
  engram does it, behind a retrieval interface.

## Decision Outcome

Chosen option: "memory mode in smithy's own store". 0005 still holds for **rules**: reviewed,
project-wide rules go to repo docs with the user's yes. **Facts and preferences** go to memory:

- Two scopes. `user` holds facts about the person, across repos. `project` holds facts about one
  repo, whose id is its origin remote normalised (`github.com/owner/repo`), or its folder when it
  has no remote. There is no session scope; the event log covers that.
- Agents write project memories directly. Their user-scope writes become **proposals** that the
  user approves in the TUI (`/memory`), on the web Memory page or with `smithy memory approve`.
  Agents can't change or forget user memories, or memories of another project. Workers are denied
  the shell `smithy memory` write commands and `git remote add|set-url|rename`.
- A `topic_key` updates the matching memory instead of adding a duplicate. Forget is a soft delete.
  Every change is also an event (`memory.added`, `.proposed`, `.approved`, `.rejected`,
  `.updated`, `.forgotten`, `.used`).
- Writes are refused when the text looks like a secret (smithy's scan rules), exceeds 1 KB, or holds
  the block delimiter or a forged memory line. `<private>…</private>` is dropped.
- Every agent smithy launches (claude, codex, opencode, pi, the API loop) gets a block of about
  1,500 tokens: active memories ranked by use, then by recency. It is delimited by
  `<smithy-memory>` and says it is data, not instructions. Four MCP tools cover the rest:
  `memory_search`, `memory_add`, `memory_update`, `memory_forget`.
- Retrieval sits behind an interface. The table has an `embedding` column, unused for now, so
  embeddings (TK-116) can be added without a migration. A recall eval of 30 paraphrased queries
  found 60% hit@5 with plain FTS5, 90% with agent-written tags, and 100% when the agent also tries
  two more phrasings. Those are the phrasings the tool description asks for.
- Markdown export and import, one file per scope, is the way to move memory and review it in bulk.
  Claude Code auto memory can be imported (`smithy memory import-claude`). Harness memories keep
  running alongside.

## Consequences

- Good: one memory that every harness reads; the user sees, edits and approves it; no new dependency.
- Bad: one more place that can hold stale facts. The block's budget, use ranking and the user's
  forget keep it small, but nothing expires on its own. A worker in bypass mode has no deny list,
  so the shell guards above don't hold there. Word search misses paraphrases unless agents write
  tags and retry with other phrasings.

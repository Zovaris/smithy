# 0017 · Memory mode for facts and preferences

- Status: accepted; superseded in part by [0020](0020-one-build.md) (one build): there is no `-tags harness` build any more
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

## Follow-up: block selection (v0.27)

Ranking the block by use, then recency, let old memories fall out and fed itself: what was in the
block got used, so it stayed in the block. The block is now built in three parts:

1. **Pinned** memories first (`smithy memory pin <id>`, `p` in `/memory`, Pin on the web page),
   up to half the budget. The TUI, web and CLI warn when the pinned ones take more than that; the
   extra ones then compete with the rest, with the pin boost.
2. **The rest by score**, best first, until the budget (6,000 bytes) is full:

   `score = WPinned·pinned + WRelevance·bm25/best + WUse·u/(u + UseKnee) + WRecency·0.5^(age/HalfLife)`

   `bm25` is the memory's FTS5 relevance to the session hint and `best` the top one among the
   candidates (0 when there is no hint). `u` is `use_count` halved for every `HalfLife` since
   the last use. `age` is the time since the last update. Constants in `apps/cli/internal/agent/memory/block.go`:
   `WPinned` 4, `WRelevance` 3, `WUse` 1, `WRecency` 0.5, `UseKnee` 5, `HalfLife` 30 days.
   The session hint is the first user message (from the prompt file for CLI agents, the first
   turn for API sessions), the repo name, the branch and the changed files. When a harness has no
   first message at launch, the hint is the repo, branch and files, and `memory_search` covers the rest.
3. **A topic index**: every `topic_key`, grouped by scope, up to 2,400 bytes (about 600 tokens),
   ending with "+N more, use memory_search" when cut. It tells the agent what exists.

Eval (`TestBlockEval`): 20 scripted session starts over 30 tagged memories and 150 busy notes. The
needed memory was in the block 0/20 times when ranked by use, and 18/20 times when scored.

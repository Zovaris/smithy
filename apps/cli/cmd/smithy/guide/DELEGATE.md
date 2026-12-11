# Delegate: spawn, await, answer

`smithy guide delegate` prints this text as the installed binary knows it; when the two differ,
the binary's copy wins. `smithy <verb> --help` has every flag.

## MCP or CLI

One contract, two doors. If your harness lists smithy's MCP tools (`spawn`, `await`, ...), call
them; else run the CLI. Names and arguments are the same; the MCP name uses `_` where the CLI
uses `-` (`ask_parent`). Nothing is MCP-only. Your harness's own subagent tool still works for
read-only lookups inside your session; use spawn when the child needs another model, its own
role, a result the tree records, or survives your session.

| Verb | CLI | Does |
|---|---|---|
| spawn | `smithy spawn --role <r> \| --model <id> <prompt-file>` | starts a child; prints its task id at once |
| await | `smithy await <id> [--timeout <s>]` | waits for its end or its question; prints state and result |
| get | `smithy get <id>` | state, model, question and result, without waiting |
| answer | `smithy answer <id> "<text>"` | answers a child in `input_required` |
| cancel | `smithy cancel <id>` | cancels it and every task it spawned |
| ask-parent | `smithy ask-parent "<question>"` | inside a child: ask your parent, never the user |
| time | `smithy time` | current time and time zone |

The model comes from the roster (`smithy roster resolve <role> [--min <tier>]`), never from a
name you remember. `decide` resolves at tier top (else strong); no other role gets a top model. `--model` only when the user or your brief named one.

## Who may spawn whom

Your role's `spawn` list (`smithy roster`) says which roles you may start; depth stops at
`roster.limits.max_depth` (default 3). A refused spawn comes back `rejected` with the reason: do
the work yourself, or report that you could not. Orchestrate is never forced to delegate: small
work stays with you. Spawns over `session.max` queue as `submitted`; they start in order.

## Wait

Never poll and never sleep-then-check. Spawn every independent child first, then `await` each.
`await` exits 0 on a terminal state and 124 on timeout (default 600 s), printing the state
either way; on 124 await again, or `get` once to decide whether to cancel. `input_required`:
answer it yourself if your brief or the code settles it; else the `decide` role
(`smithy consult`); else the user, by use-smithy's **Decisions**. Then await again.

## Brief template

A child gets only its prompt file, never your conversation. Write it to a scratch file
(`.smelt/` or the system temp dir):

```
You are a <role> agent. Use hush.
## Goal
<one sentence: what done looks like>
## You get
<paths, the diff range, the criteria, the commands to run; nothing else>
## Limits
<what not to touch; read-only or may edit; the time it should take>
## Result
Write the standard result to $SMITHY_RESULT_FILE (below). Questions: smithy ask-parent.
```

## Result shape

Plain text, one `key: value` per line, `done:` first:

```
done: completed | failed | blocked: <why>
summary: <one line>          (at most 5 summary lines)
artifacts: <PR url, branch, files or commits>
verdict: <pass | fail | n findings, when the role judges>
```

A missing or malformed file is not retried: smithy builds one from the exit code, git state and
the child's last message, so read `done:` before trusting the summary.

## Ownership

- You own what you spawn: read every result, answer every question, cancel what you no longer
  need, and name in your own report each child that failed or that you could not end.
- A child reports to its parent, never to the user. It asks with `ask-parent`; it has no
  ask-the-user tool.
- A child's changes are reviewed before they ship: the parent reads its diff, or a `review`
  child does (same provider is fine).
- Cancelling a task cancels its whole subtree; a terminal state never changes.
- Token, context and cost meters stay in smithy's logs; never pass them to a child.

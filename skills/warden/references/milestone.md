# Milestone review

A milestone is a batch (or release branch) whose items all merged. smelt reviews each task;
this review checks the whole milestone for drift between parts that no single task saw.

## Offer
With step 5's final message (Finish, in SKILL.md's Loop), when the batch was a milestone (a `release/*` base, or the user
called it one), add one line: "Run a cheap-model coherence review? How many rounds (1..N)?"
No answer, or under hush: skip it and list it under **Followups**. Never run it unasked.

## Topics
The user names a topic: that one only. Otherwise warden picks one per round, in this order,
skipping topics the milestone didn't touch:
1. contradictions: two rules, docs or behaviours that can't both hold;
2. duplicates: the same rule or logic in two places (keep the owner, point from the other);
3. size: files against the repo's own limits;
4. docs vs code: commands, flags and paths the docs name that the code lacks, and the reverse;
5. gaps between surfaces that should offer the same actions (CLI, web, API).

## Round
1. Launch one read-only worker on the `cheap` tier (`references/models.md`), kind scout, on the
   milestone's merged base, with the round's topic and the diff since `base_sha[<base>]`.
2. Its report lists findings with file:line, answer first; no edits.
3. Real findings go to one fix item (`smithy batch add`, kind ship, branch from `smithy names
   branch`), built and merged like any item; dropped findings get one line each.
4. Next round starts after the fix merges, so it reviews the fixed text.

Done when every round's fix item merged or the user stopped; the final message names each round's
topic and its fix PR.

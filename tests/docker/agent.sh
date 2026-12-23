#!/bin/bash
# Stands in for the agent CLI in e2e.sh, behind the real `smithy agent`: it plans one task, writes a
# spec, or plays tend and warden for a build with the real smithy, git and gh. Each run is noted.
set -euo pipefail
case " $* " in *" -p "*|*" exec "*) ;; *) echo "stand-in agent"; exit 0 ;; esac
prompt=$(cat)
note() { echo "$(date -u +%H:%M:%S) $*" >> "$HOME/.smithy/agent-runs"; }
# Claude Code prints one JSON result, codex text.
say() {
  if [ "${0##*/}" = claude ]; then
    t=${1//\\/\\\\}; t=${t//\"/\\\"}; t=${t//$'\n'/\\n}
    printf '{"type":"result","subtype":"success","is_error":false,"result":"%s","total_cost_usd":0.01,"usage":{"input_tokens":1,"output_tokens":1}}\n' "$t"
  else
    printf '%s\n' "$1"
  fi
}
if [[ $prompt =~ SPEC-BEGIN-([0-9a-f]+) ]]; then
  n=${BASH_REMATCH[1]}
  note "spec"
  say "SPEC-BEGIN-$n
### Problem
the shop is too bright
### Scope
a toggle
### Out of scope
other themes
### Acceptance criteria
it is kept after a reload
### Technical approach
a class on the root element
SPEC-END-$n"
elif [[ $prompt == *"<<<IDEA"* ]]; then
  note "plan"
  say "TASK: Dark mode | Add a toggle; it is kept after a reload"
elif [[ $prompt =~ tend\ auto\ once\ ([^\`]+) ]]; then
  dir=${BASH_REMATCH[1]}
  note "build"
  task=$(ls "$dir"/*.md | head -n 1)
  ref=$(sed -n 's/^Ref: //p' "$task")
  batch=$(basename "$(smithy batch init "$dir" --repo "$PWD" --mode plain)")
  item=$(basename "$dir")-01
  sleep 3 # long enough for the test to see it build
  smithy auto report "$ref" started
  smithy cards set "$batch" "$item" state=working
  branch=$(sed -n 's/.*"branch": "\(.*\)".*/\1/p' "$HOME/.smithy/warden/$batch/batch.json")
  tree=$(smithy names worktree "$branch")
  git worktree add -q -b "$branch" "$tree" origin/main
  cp "$task" "$tree/built-from.md"
  git -C "$tree" add built-from.md
  git -C "$tree" commit -qm "feat: dark mode"
  git -C "$tree" push -q origin "$branch"
  printf 'Dark mode.\n' > /tmp/body.md
  pr=$(cd "$tree" && smithy pr create --base main --title "feat: dark mode" --body-file /tmp/body.md | grep -o 'https://[^ ]*/pull/[0-9]*')
  smithy cards set "$batch" "$item" pr="$pr" state=ready
  smithy auto report "$ref" completed --pr "$pr"
  say "auto $ref completed $pr
done: 1 issue"
else
  note "other: ${prompt:0:80}"
  say "ok"
fi

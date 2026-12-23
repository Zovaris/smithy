#!/bin/bash
# Stands in for the agent CLI in e2e.sh, behind the real `smithy agent`: it plans an idea
# (one task, or two in one pull request), answers a question about it, talks in a chat thread, or plays tend and warden for a build with the real smithy, git and gh. Each run is noted.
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
spec() {
  printf '### Problem\nthe shop is too bright %s\n### Scope\na toggle\n### Out of scope\nother themes\n### Acceptance criteria\nit is kept after a reload\n### Technical approach\na class on the root element\n' "$1"
}
if [[ $prompt =~ SHOW-BEGIN-([0-9a-f]+) ]]; then
  n=${BASH_REMATCH[1]}
  smithy receipt run -- true >&2
  printf 'PNG' > "$SMITHY_SHOW_DIR/files/phone.png"
  say "SHOW-BEGIN-$n
It stays dark after a reload.
SHOW-END-$n"
elif [[ $prompt =~ PLAN-BEGIN-([0-9a-f]+) ]]; then
  n=${BASH_REMATCH[1]} stack="plain Node, as nothing says otherwise"
  if [[ $prompt == *"<<<REPLY"*"why Node"* ]]; then
    note "question"
    say "ANSWER: The shop has no framework yet."
    exit 0
  elif [[ $prompt == *"<<<REPLY"*"thanks, all good"* ]]; then
    note "question"
    say "ANSWER: Glad it works."
    exit 0
  elif [[ $prompt == *"<<<REPLY"*"make it darker"* ]]; then note "change"
  elif [[ $prompt == *"<<<REPLY"*"use Bun"* ]]; then note "change"; stack="Bun, as you asked"; else note "plan"; fi
  plan="PLAN-BEGIN-$n
SUMMARY: A dark mode that is kept.
STACK: $stack
TOOLS: git, flutter
TASK-$n 1: Dark mode
AFTER: none
PR: 1
$(spec one)"
  [[ $prompt == *"a small fix"* || $prompt == *"make it darker"* ]] || plan="$plan
TASK-$n 2: Remember the choice
AFTER: 1
PR: 1
$(spec two)"
  say "$plan
PLAN-END-$n"
elif [[ $prompt =~ tend\ auto\ once\ ([^\`]+) ]]; then
  dir=${BASH_REMATCH[1]}
  note "build"
  task=$(ls "$dir"/*.md | head -n 1)
  ref=$(sed -n 's/^Ref: //p' "$task")
  batch=$(basename "$(smithy batch init "$dir" --repo "$PWD" --mode plain)")
  item=$(basename "$dir")-01
  base=$(sed -n 's/^Base: //p' "$task")
  base=${base:-main}
  sleep 3 # long enough for the test to see it build
  smithy auto report "$ref" started
  smithy cards set "$batch" "$item" state=working
  if grep -q 'counter' "$task" && [ ! -e "$HOME/.smithy/bun-is-there" ]; then
    smithy cards set "$batch" "$item" note="bun is not installed" state=blocked
    smithy auto report "$ref" blocked --needs-person
    say "auto $ref blocked"
    exit 0
  fi
  branch=$(sed -n 's/.*"branch": "\(.*\)".*/\1/p' "$HOME/.smithy/warden/$batch/batch.json")
  tree=$(smithy names worktree "$branch")
  git fetch -q origin # as a worker does
  git worktree add -q -b "$branch" "$tree" "origin/$base"
  cp "$task" "$tree/$ref.md"
  git -C "$tree" add .
  git -C "$tree" commit -qm "feat: dark mode"
  git -C "$tree" push -q origin "$branch"
  printf 'Dark mode.\n' > /tmp/body.md
  pr=$(cd "$tree" && smithy pr create --base "$base" --title "feat: dark mode" --body-file /tmp/body.md | grep -o 'https://[^ ]*/pull/[0-9]*')
  smithy cards set "$batch" "$item" pr="$pr" state=ready
  smithy auto report "$ref" ready --pr "$pr"
  if [ "$base" != main ]; then # as warden does where batch.json says merge auto
    grep -q '"merge": "auto"' "$HOME/.smithy/warden/$batch/batch.json"
    (cd "$tree" && gh pr merge "$pr" --merge)
    smithy cards set "$batch" "$item" state=merged
  fi
  say "auto $ref ready $pr
done: 1 issue"
elif [[ $prompt == *"como lo arreglamos"*"bun is not installed"* ]]; then
  note "talk"
  say "Install bun in the image, then press Try again."
elif [[ $prompt == *"thanks, all good"*"its pull request is"*  || $prompt == *"thanks, all good"*": done"* ]]; then
  note "talk"
  say "Glad it works."
elif [[ $prompt == *"a visit counter"* ]]; then
  note "talk"
  say "A counter in the footer is enough."
else
  note "other: ${prompt:0:80}"
  say "ok"
fi

#!/bin/bash
# Stands in for the agent CLI in e2e.sh, behind the real `smithy agent`: it talks in a chat thread, builds
# and files an issue with the tools smithy gives a bot, or plays tend and warden for an issue's build with
# the real smithy, git and gh. Each run is noted.
set -euo pipefail
case " $* " in *" -p "*|*" exec "*) ;; *) echo "stand-in agent"; exit 0 ;; esac
prompt=$(cat)
last=${prompt:(${#prompt} > 40 ? -40 : 0)} # the newest message; the conversation comes before it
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
# tool <name> <json arguments>: a call to smithy's own MCP server, as an agent CLI makes it; prints what it says.
tool() {
  SMITHY_CHAT=1 node -e '
    const p = require("child_process").spawn("smithy", ["mcp"], { stdio: ["pipe", "pipe", "inherit"] });
    const send = (m) => p.stdin.write(JSON.stringify({ jsonrpc: "2.0", ...m }) + "\n");
    require("readline").createInterface({ input: p.stdout }).on("line", (l) => {
      const m = JSON.parse(l);
      if (m.id === 1) send({ id: 2, method: "tools/call", params: { name: process.argv[1], arguments: JSON.parse(process.argv[2]) } });
      if (m.id !== 2) return;
      console.log(m.error ? "error: " + m.error.message : m.result.content.map((c) => c.text).join(""));
      p.stdin.end();
    });
    send({ id: 1, method: "initialize", params: { protocolVersion: "2025-06-18", capabilities: {}, clientInfo: { name: "e2e", version: "1" } } });
  ' "$1" "$2"
}
# pull <branch> <title>: a change on a branch of its own, pushed, with its pull request; prints the address.
pull() {
  local tree="/work/worktrees/$1"
  git fetch -q origin
  git worktree add -q -b "$1" "$tree" origin/main
  echo "$2" > "$tree/$1.md"
  git -C "$tree" add .
  git -C "$tree" commit -qm "feat: $2"
  git -C "$tree" push -q origin "$1"
  printf '%s.\n' "$2" > /tmp/body.md
  (cd "$tree" && smithy pr create --base main --title "feat: $2" --body-file /tmp/body.md) | grep -o 'https://[^ ]*/pull/[0-9]*'
}
if [[ $prompt =~ tend\ auto\ once\ ([^\`]+) ]]; then
  dir=${BASH_REMATCH[1]}
  note "build"
  task=$(ls "$dir"/*.md | head -n 1)
  ref=$(sed -n 's/^Ref: //p' "$task")
  batch=$(basename "$(smithy batch init "$dir" --repo "$PWD" --mode plain)")
  item=$(basename "$dir")-01
  smithy auto report "$ref" started
  smithy cards set "$batch" "$item" state=working
  grep -q "too bright at night" "$task" # the text as the person left it
  pr=$(pull "issue-build" "from an issue")
  smithy cards set "$batch" "$item" pr="$pr" state=ready
  smithy auto report "$ref" ready --pr "$pr"
  say "auto $ref ready $pr
done: 1 issue"
elif [[ $last == *"make it darker"* ]]; then
  note "change"
  pr=$(pull darker "darker")
  say "$pr $(tool merge '{"pr":"'"$pr"'","checked":"ran it"}')"
elif [[ $last == *"add a dark mode"* ]]; then
  note "make"
  pr=$(pull dark "dark mode")
  say "$pr $(tool merge '{"pr":"'"$pr"'","checked":"ran it"}')"
elif [[ $last == *"write that down"* ]]; then
  note "issue"
  say "$(tool issue '{"title":"Softer colors","body":"the shop is too bright"}')"
elif [[ $prompt == *"This is your routine"* ]]; then
  note "routine"
  if [[ $prompt == *"Tell what merged"* ]]; then say "Two pull requests merged."; else say "Nothing new.
NO_REPLY"; fi
elif [[ $last == *"every morning"* ]]; then
  note "ask-routine"
  say "$(tool routine '{"action":"add","name":"digest","prompt":"Tell what merged","cron":"0 9 * * *","tz":"America/Bogota"}')"
elif [[ $last == *"and after that"* ]]; then
  note "talk"
  say "Then a counter in the footer."
elif [[ $last == *"hola"* ]]; then
  note "talk"
  say "A footer first."
else
  note "other: ${prompt:0:80}"
  say "ok"
fi

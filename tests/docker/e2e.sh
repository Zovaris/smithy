#!/usr/bin/env bash
# The real image from an idea in Discord to its merged pull request with one yes, re-created twice on
# the way, a second idea whose issue a person approves in Linear, and a conversation that
# becomes an idea, blocks, is talked about and tried again. Real: the
# image, deploy/docker/compose.yaml, the daemon, `smithy agent`, git and gh. Simulated: Discord, Linear
# and GitHub (apps/cli/internal/x/testkit/fakes) and the agent CLI (agent.sh). It needs Docker and Go,
# no account and no token; the containers have no way out to the internet.
# Not in tests/run.sh: about 50 s, plus 2 minutes for the first build. It removes its containers and
# volumes and keeps the image, smithy-e2e. Usage: tests/docker/e2e.sh
#   E2E_AGENT=codex  the CLI the stand-in plays (default claude)
#   E2E_KEEP=1       leave the containers up to look at
#   E2E_NO_BUILD=1   use the image of the last run
#   E2E_NAME=<name>  its project and image (default smithy-e2e); two runs at once need two names
set -euo pipefail
root="$(cd "$(dirname "$0")/../.." && pwd -P)"
E2E_DIR="$(mktemp -d "${TMPDIR:-/tmp}/smithy-e2e.XXXXXX")"
export E2E_DIR E2E_AGENT="${E2E_AGENT:-claude}" E2E_NAME="${E2E_NAME:-smithy-e2e}" SMITHY_SOURCE=checkout
export SMITHY_IMAGE="$E2E_NAME" SMITHY_HOME="$E2E_DIR/home" # nothing on this machine reads or writes the real one
unset GH_TOKEN SMITHY_WORK SMITHY_REPO
dc() { docker compose -p "$E2E_NAME" --env-file /dev/null -f "$root/deploy/docker/compose.yaml" -f "$root/tests/docker/e2e.compose.yaml" "$@"; }
finish() {
  rc=$?
  if [ "$rc" != 0 ]; then echo "--- journal"; ctl journal || true; echo "--- agent runs"; runs || true; echo "--- daemon"; dc logs --no-log-prefix --tail 40 smithy || true; fi
  if [ -z "${E2E_KEEP:-}" ]; then docker rm -fv "$E2E_NAME-port" >/dev/null 2>&1 || true; dc down -v --remove-orphans >/dev/null 2>&1 || true; rm -rf "$E2E_DIR"; fi
  exit "$rc"
}
[ -z "$(dc ps -aq)" ] || { echo "FAIL: $E2E_NAME has containers already: another run, or one kept with E2E_KEEP. Set E2E_NAME, or remove them." >&2; rm -rf "$E2E_DIR"; exit 1; }
trap finish EXIT

in_smithy() { dc exec -T smithy "$@"; }
# ctl <path> [name=value...]: the fakes' control port; with values it posts them.
ctl() {
  local path=$1 args=(); shift
  for kv in "$@"; do args+=(--data-urlencode "$kv"); done
  dc exec -T fakes curl -fsS "${args[@]+"${args[@]}"}" "http://127.0.0.1:8080/$path"
}
runs() { in_smithy sh -c 'cat ~/.smithy/agent-runs 2>/dev/null' | cut -d ' ' -f 2- | paste -sd, -; }
die() { echo "FAIL: $*" >&2; exit 1; }
step() { printf '%s  %s\n' "$(date -u +%H:%M:%S)" "$*"; }
# until_ok <what> <command...>: waits up to 90 s for the command to succeed.
until_ok() {
  local what=$1; shift
  for _ in $(seq 180); do if "$@" >/dev/null 2>&1; then return; fi; sleep 0.5; done
  die "timed out: $what"
}
posted() { ctl posts | grep -F "$1" | grep -qF -- "$2"; }    # <channel> <text>
issue() { ctl issues | grep -qF -- "$1"; }
count() { ctl posts | grep -cF -- "$1" || true; }
want_runs() { [ "$(runs)" = "$1" ] || die "agent runs: $(runs), want $1"; }
recreate() {
  local was; was=$(dc ps -q smithy)
  dc up -d --force-recreate --no-deps smithy >/dev/null 2>&1
  [ "$(dc ps -q smithy)" != "$was" ] || die "the container was not re-created"
  until_ok "the bot is back" ctl connected
}
# polled counts the polls of Linear so far; polls <n> waits for n more.
polled() { in_smithy sh -c 'grep -c "\"kind\":\"poll\"" ~/.smithy/events.jsonl' 2>/dev/null || true; }
polls() { local to=$(( $(polled) + $1 )); until_ok "$1 polls" eval '[ "$(polled)" -ge '"$to"' ]'; }

ideas=1310000000000000123 alerts=1310000000000000456 me=1310000000000000789
discord_key=AAAAAAAAAAAAAAAAAAAAAAAA.AbCdEf.bbbbbbbbbbbbbbbbbbbbbbbbbbb

[ -n "${E2E_NO_BUILD:-}" ] || { step "build the image from this checkout"; dc build -q smithy; }
arch=$(docker version --format '{{.Server.Arch}}')
(cd "$root" && go build -o "$E2E_DIR/certs" ./apps/cli/internal/x/testkit/fakes &&
  GOOS=linux GOARCH=$arch CGO_ENABLED=0 go build -o "$E2E_DIR/fakes" ./apps/cli/internal/x/testkit/fakes)
"$E2E_DIR/certs" certs "$E2E_DIR"
cp "$root/tests/docker/agent.sh" "$E2E_DIR/agent.sh"
chmod 755 "$E2E_DIR" # mktemp made it private; the container's user reads the CA through it
git init -q --bare -b main "$E2E_DIR/git/acme/shop.git"
git init -q -b main "$E2E_DIR/seed"
echo '# shop' > "$E2E_DIR/seed/README.md"
git -C "$E2E_DIR/seed" add README.md
git -C "$E2E_DIR/seed" -c user.name=t -c user.email=t@example.invalid -c commit.gpgsign=false commit -qm 'chore: start'
git -C "$E2E_DIR/seed" push -q "$E2E_DIR/git/acme/shop.git" main

step "set it up as docs/docker.md says"
dc down -v --remove-orphans >/dev/null 2>&1 || true
dc up -d >/dev/null 2>&1
until_ok "the daemon" in_smithy curl -fsS http://127.0.0.1:7477/v1/hello
in_smithy smithy config set auto.agent "$E2E_AGENT"
in_smithy git clone -q https://github.com/acme/shop.git /work/shop
export SMITHY_REPO=/work/shop
dc up -d >/dev/null 2>&1
until_ok "the daemon" in_smithy curl -fsS http://127.0.0.1:7477/v1/hello
printf %s "$discord_key" | in_smithy smithy auth set discord
printf %s lin_api_e2e | in_smithy smithy auth set linear
in_smithy smithy config set connect.channels '[
  {"name": "smithy", "app": "discord", "channel": "'$ideas'", "mode": "chat", "project": "/work/shop", "users": ["'$me'"]},
  {"name": "alerts", "app": "discord", "channel": "'$alerts'", "mode": "notify", "users": ["'$me'"]}
]'
in_smithy smithy config set auto.sources linear
in_smithy smithy config set linear.team TK
in_smithy smithy config set auto.statuses Approved
in_smithy smithy config set auto.every 2 # the guide keeps 60
in_smithy smithy config set ci.none true # these pull requests have no checks
in_smithy smithy auto on
until_ok "the bot" ctl connected
in_smithy sh -c 'curl -fsS http://127.0.0.1:7477/ | grep -q "/assets/"' || die "the web app is the placeholder"
doctor=$(in_smithy smithy doctor || true)
grep -q "auto.statuses: Approved" <<<"$doctor" || die "doctor: $doctor"
in_smithy sh -c 'test -f ~/.claude/skills/tend/SKILL.md && test -f ~/.agents/skills/tend/SKILL.md' || die "no skills"
in_smithy sh -c 'echo "<h1>hi</h1>" > /tmp/hi.html && node ~/.claude/skills/design-atlas-studio/scripts/shot.mjs file:///tmp/hi.html --local --widths 390 --out /tmp/shot >/dev/null && ls /tmp/shot/*.png' || die "Design Atlas cannot take a capture"

step "a published port serves this machine and nothing over a network"
docker rm -fv "$E2E_NAME-port" >/dev/null 2>&1 || true
docker run -d --name "$E2E_NAME-port" -p 127.0.0.1:0:7477 "$SMITHY_IMAGE" >/dev/null
port=$(docker port "$E2E_NAME-port" 7477/tcp | sed 's/.*://')
until_ok "the published port" curl -fsS "http://127.0.0.1:$port/v1/hello"
token=$(docker exec "$E2E_NAME-port" cat /home/smithy/.smithy/daemon.token)
code() { "$@" -s -m 5 -o /dev/null -w '%{http_code}' -H "Authorization: Bearer $token" || true; }
[ "$(code curl "http://127.0.0.1:$port/v1/servers")" = 200 ] || die "this machine is refused"
[ "$(code curl -H "Host: nas.local" "http://127.0.0.1:$port/v1/hello")" = 403 ] || die "a network name is served"
ip=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$E2E_NAME-port")
other=(docker run --rm --entrypoint curl "$SMITHY_IMAGE" -H "Host: 127.0.0.1")
[ "$(code "${other[@]}" "http://$ip:7477/v1/servers")" = 403 ] || die "another address is served"
docker rm -fv "$E2E_NAME-port" >/dev/null

step "an idea, its thread and its plan"
ctl say place=$ideas user=666 text="#smithy from a stranger"
ctl say place=$ideas user=$me text="#smithy dark mode in the shop"
until_ok "the plan" posted $ideas "plain Node"
want_runs plan
ctl say place="$(ctl posts | grep -F "plain Node" | cut -f 2)" user=$me text="why Node?"
until_ok "the answer" posted $ideas "no framework yet"
want_runs plan,question
ctl posts | awk -F'\t' '$1 == $2' | grep . && die "a message outside the idea's thread"

step "re-create the container while the plan waits for its yes"
recreate
polls 3
[ "$(count 'plain Node')" = 1 ] || die "the plan was posted again"
[ -z "$(ctl issues)" ] || die "an issue before the yes"
want_runs plan,question

step "a reply changes the plan"
thread=$(ctl posts | grep -F "plain Node" | cut -f 2)
ctl say place="$thread" user=666 text="use Perl"
ctl say place="$thread" user=$me text="use Bun"
until_ok "the new plan" posted $ideas "Bun, as you asked"
posted $ideas "Missing on this machine: flutter" || die "the missing tool is not named"
want_runs plan,question,change
[ "$(ctl files | grep -c 'too bright')" = 4 ] || die "plan.md is not with both plans: $(ctl files)"

step "Approve: two issues, built one after the other on the idea's branch"
ctl press label=Approve user=666
ctl press label=Approve user=$me
until_ok "the issues" posted $ideas "2 issues created"
until_ok "the idea's pull request" posted $ideas "https://github.com/acme/shop/pull/3"
want_runs plan,question,change,build,build
git -C "$E2E_DIR/git/acme/shop.git" rev-parse -q --verify main:README.md >/dev/null || die "main is gone"
[ "$(git -C "$E2E_DIR/git/acme/shop.git" ls-tree --name-only main | paste -sd, -)" = README.md ] || die "something reached main without a person"
branch=$(ctl pulls | awk -F'\t' '$1 == 3 { print $3 }')
case $branch in idea/*) ;; *) die "pull requests: $(ctl pulls)" ;; esac
[ "$(ctl pulls | cut -f 2,4 | paste -sd, -)" = "$(printf 'MERGED\t%s,MERGED\t%s,OPEN\tmain' "$branch" "$branch")" ] || die "pull requests: $(ctl pulls)"
[ "$(git -C "$E2E_DIR/git/acme/shop.git" grep -l "too bright" "$branch" | wc -l | tr -d ' ')" = 2 ] || die "the branch lacks a task"

step "re-create the container while the pull request waits"
recreate
polls 3
until_ok "both issues in review" eval '[ "$(ctl issues | cut -f 2 | paste -sd, -)" = "In Review,In Review" ]'
want_runs plan,question,change,build,build

step "it is shown, and a person merges it in the thread: both issues are done"
until_ok "what it does" posted "$ideas" "It stays dark after a reload."
ctl files | grep -q PNG || die "no screenshot: $(ctl files)"
ctl press label=Merge user=666
ctl press label=Merge user=$me
until_ok "both issues done" eval '[ "$(ctl issues | cut -f 2 | paste -sd, -)" = "Done,Done" ]'
until_ok "it is told" posted "$ideas" "Merged:"
[ "$(count 'pull/3')" = 4 ] || die "the pull request was told again" # ready, shown and merged in the thread, ready in the alerts

step "Manual: the issue waits for a person in Linear"
ctl say place=$ideas user=$me text="#smithy a small fix"
until_ok "the plan" posted $ideas "Plan: a small fix"
ctl press label=Manual user=$me
until_ok "the issue" posted $ideas "To build one, move it to Approved."
polls 3
[ "$(ctl issues | tail -n 1 | cut -f 1-3)" = "$(printf 'TK-3\tTriage\tintake')" ] || die "issues: $(ctl issues)"
want_runs plan,question,change,build,build,plan
ctl edit id=TK-3 old="too bright one" new="too bright at night"
ctl move id=TK-3 state=Approved
until_ok "its pull request" posted $ideas "https://github.com/acme/shop/pull/4"
until_ok "its alert" posted $alerts "https://github.com/acme/shop/pull/4"
[ "$(ctl pulls | tail -n 1 | cut -f 4)" = main ] || die "pull requests: $(ctl pulls)"
git -C "$E2E_DIR/git/acme/shop.git" grep -q "too bright at night" "$(ctl pulls | tail -n 1 | cut -f 3)" || die "the build did not get the edited text"

step "a message talks, and #smithy in its thread plans it"
ctl say place=$ideas user=$me text="hola, a visit counter?"
until_ok "an answer" posted $ideas "in the footer is enough"
talk=$(ctl posts | grep -F "in the footer" | cut -f 2)
[ "$talk" != $ideas ] || die "the answer is not in a thread"
ctl say place="$talk" user=$me text="#smithy a counter, a small fix"
until_ok "its plan" posted $ideas "Plan: a counter"
[ "$(ctl posts | grep -F "Plan: a counter" | cut -f 2)" = "$talk" ] || die "the plan left the thread"
ctl press label=Approve user=$me
until_ok "the block" posted $ideas "bun is not installed"
[ "$(ctl posts | grep -F "bun is not installed" | cut -f 2 | head -n 1)" = "$talk" ] || die "the block left the thread"

step "blocked: it is talked about, fixed and tried again"
ctl say place="$talk" user=$me text="como lo arreglamos?"
until_ok "the session answers" posted $ideas "Install bun in the image"
ctl press label="Try again" user=666
in_smithy sh -c 'touch ~/.smithy/bun-is-there'
ctl press label="Try again" user=$me
until_ok "it starts again" posted $ideas "TK-4 starts again."
until_ok "its pull request" posted $ideas "https://github.com/acme/shop/pull/5"

step "after the merge the thread still answers"
until_ok "it is shown" eval '[ "$(count "It stays dark after a reload.")" = 3 ]'
ctl merge n=5
until_ok "the issue is done" eval '[ "$(ctl issues | tail -n 1 | cut -f 2)" = Done ]'
ctl say place="$talk" user=$me text="thanks, all good"
until_ok "the session answers" posted $ideas "Glad it works."
want_runs plan,question,change,build,build,plan,build,talk,plan,build,talk,build,question

step "auto mode: a change is built, shown and merged with no other yes"
in_smithy smithy config set auto.merge main
ctl say place="$talk" user=$me text="make it darker"
until_ok "it starts" posted $ideas "On it:"
until_ok "it is merged" posted $ideas "Merged: Dark mode"
until_ok "its issue is done" eval '[ "$(ctl issues | tail -n 1 | cut -f 2)" = Done ]'
[ "$(ctl pulls | tail -n 1 | cut -f 2,4)" = "$(printf 'MERGED\tmain')" ] || die "pull requests: $(ctl pulls)"
want_runs plan,question,change,build,build,plan,build,talk,plan,build,talk,build,question,change,build
[ -z "$(ctl unknown)" ] || die "requests the fakes do not know: $(ctl unknown)"

echo; echo "what the fakes saw:"; ctl journal
echo; echo "what the bot wrote (channel, place, text):"; ctl posts
echo; echo "docker e2e: passed in ${SECONDS}s"

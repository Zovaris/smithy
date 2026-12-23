#!/bin/sh
# Container entry point, run under tini. Before `smithy daemon` it installs the skills of this
# release into the agent CLIs' folders, once per container: the stamp is outside the volumes, so a
# re-created container (a new release, new volumes) installs them again and a restart does not.
# An image built from a checkout has no release to download, so it copies the skills it was built with.
# Then it becomes the command, so signals and exit codes are the command's own.
checkout=$HOME/.local/share/smithy/checkout-skills
install_skills() {
  [ -d "$checkout" ] || { timeout 60 smithy skills install; return; }
  for d in "$HOME/.claude/skills" "$HOME/.agents/skills"; do
    for s in "$checkout"/*/; do
      s=${s%/}
      mkdir -p "$d" && rm -rf "$d/${s##*/}" && cp -R "$s" "$d/" || return
    done
  done
}
if [ "${1:-} ${2:-}" = "smithy daemon" ]; then
  stamp=$HOME/.local/share/smithy/skills-installed
  if [ ! -e "$stamp" ]; then
    # A failure (no network) never stops the daemon; the next start tries again.
    if install_skills; then
      : > "$stamp"
    else
      echo "smithy-entrypoint: skills not installed; the next start tries again" >&2
    fi
  fi
fi
exec "$@"

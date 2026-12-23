#!/bin/sh
# Container entry point, run under tini. Before `smithy daemon` it installs the skills of this
# release into the agent CLIs' folders, once per container: the stamp is outside the volumes, so a
# re-created container (a new release, new volumes) installs them again and a restart does not.
# An image built from a checkout has no release to download, so it copies the skills it was built with.
# Then it becomes the command, so signals and exit codes are the command's own.
# The skills the image adds (Design Atlas) are copied the same way.
checkout=$HOME/.local/share/smithy/checkout-skills
extra=${SMITHY_EXTRA_SKILLS:-/usr/local/share/smithy/skills}
install_skills() {
  if [ -d "$checkout" ]; then copy_skills "$checkout"; else timeout 60 smithy skills install; fi &&
    copy_skills "$extra"
}
copy_skills() {
  for d in "$HOME/.claude/skills" "$HOME/.agents/skills"; do
    for s in "$1"/*/; do
      s=${s%/}
      [ -d "$s" ] || continue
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

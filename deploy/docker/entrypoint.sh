#!/bin/sh
# Container entry point, run under tini. Before `smithy daemon` it installs the skills of this
# release into the agent CLIs' folders, once per container: the stamp is outside the volumes, so a
# re-created container (a new release, new volumes) installs them again and a restart does not.
# Then it becomes the command, so signals and exit codes are the command's own.
if [ "${1:-} ${2:-}" = "smithy daemon" ]; then
  stamp=$HOME/.local/share/smithy/skills-installed
  if [ ! -e "$stamp" ]; then
    # A failure (no network) never stops the daemon; the next start tries again.
    if timeout 60 smithy skills install; then
      : > "$stamp"
    else
      echo "smithy-entrypoint: skills not installed; the next start tries again" >&2
    fi
  fi
fi
exec "$@"

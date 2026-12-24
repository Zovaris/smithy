# smithy with the agent CLIs preinstalled (Linux). See deploy/docker/README.md.
#
# Build (install.sh checks the release's build attestation with gh, which needs a GitHub token;
# the token is a build secret and is not kept in any layer):
#   GH_TOKEN=$(gh auth token) docker build -t smithy-local -f deploy/docker/Dockerfile \
#     --secret id=gh_token,env=GH_TOKEN .
# This checkout instead of a release (testing, or a branch): --build-arg SMITHY_SOURCE=checkout, no
# token. BuildKit builds only the stages the chosen source needs.
ARG SMITHY_SOURCE=release

FROM node:26-trixie-slim AS base

# Agent CLIs by catalog name (apps/cli/internal/agent/agents/catalog/catalog.go). Only entries whose
# catalog install is "npm install -g <package>" are accepted.
ARG AGENT_CLIS="claude codex"

ENV DEBIAN_FRONTEND=noninteractive \
    NPM_CONFIG_UPDATE_NOTIFIER=false

# gh comes from GitHub's official apt repository, its signing key checked against the published
# fingerprint. tini is PID 1, so agent processes are reaped and signals reach the daemon. smithy reads
# process start times with ps (procps), so a pid kept in a volume is not taken for a live process.
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates curl git gnupg procps tini \
 && install -d -m 0755 /etc/apt/keyrings \
 && curl -fsSL https://cli.github.com/packages/githubcli-archive-keyring.gpg -o /etc/apt/keyrings/githubcli-archive-keyring.gpg \
 && gpg --show-keys --with-colons /etc/apt/keyrings/githubcli-archive-keyring.gpg | grep -q '^fpr:.*:2C6106201985B60E6C7AC87323F3D4EA75716059:' \
 && chmod go+r /etc/apt/keyrings/githubcli-archive-keyring.gpg \
 && echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/githubcli-archive-keyring.gpg] https://cli.github.com/packages stable main" > /etc/apt/sources.list.d/github-cli.list \
 && apt-get update \
 && apt-get install -y --no-install-recommends gh \
 && rm -rf /var/lib/apt/lists/*

# The agent CLIs, installed the way catalog.go says. The install line is read from the catalog, so
# the image and smithy cannot disagree; anything but "npm install -g <package>" fails the build.
COPY apps/cli/internal/agent/agents/catalog/catalog.go /tmp/catalog.go
RUN set -eu; \
    for name in $AGENT_CLIS; do \
      cmd=$(sed -n "s/.*Name: \"$name\",.*Install: \"\([^\"]*\)\".*/\1/p" /tmp/catalog.go | head -n 1); \
      set -- $cmd; \
      if [ "$#" -ne 4 ] || [ "$1 $2 $3" != "npm install -g" ]; then \
        echo "agent $name: catalog install is not an npm install: '$cmd'" >&2; exit 1; \
      fi; \
      npm install -g "$4"; \
    done; \
    rm -f /tmp/catalog.go; npm cache clean --force

# What the projects need to build and test: agents cannot install it. Node and npm are in the base
# image. NPM_TOOLS are npm packages with a command, APT_TOOLS are Debian packages.
ARG NPM_TOOLS="bun"
ARG APT_TOOLS=""
RUN set -eu; \
    if [ -n "$APT_TOOLS" ]; then \
      apt-get update; apt-get install -y --no-install-recommends $APT_TOOLS; rm -rf /var/lib/apt/lists/*; \
    fi; \
    if [ -n "$NPM_TOOLS" ]; then npm install -g $NPM_TOOLS; npm cache clean --force; fi; \
    case " $NPM_TOOLS " in *" bun "*) bun --version ;; esac

# mise (https://mise.jdx.dev): the tools a plan needs and the image lacks, such as Go or Python, installed
# for the smithy user when a person approves the plan. Empty leaves it out.
ARG MISE=2026.12.16
RUN set -eu; [ -n "$MISE" ] || exit 0; npm install -g "@jdxcode/mise@$MISE"; npm cache clean --force; mise --version

# Design Atlas (https://atlas.justcallmebryan.com): skills to design, build and check interfaces, and
# the browser their captures need. A commit or tag of its repo; empty leaves both out. The skills are
# GPL-3.0 and keep their licence files. The entry point copies them to the agents.
# v4.4.0
ARG DESIGN_ATLAS=cde952d7eba8c9b34d9238000a6e7a63647421e4
RUN set -eu; mkdir -p /usr/local/share/smithy/skills; [ -n "$DESIGN_ATLAS" ] || exit 0; \
    git init -q /tmp/atlas; cd /tmp/atlas; \
    git fetch -q --depth 1 https://github.com/sthbryan/design-atlas.git "$DESIGN_ATLAS"; \
    git checkout -q FETCH_HEAD -- skills; \
    for s in research slop studio ui voice; do \
      test -f "skills/design-atlas-$s/SKILL.md"; rm -rf "skills/design-atlas-$s/evals"; \
      mv "skills/design-atlas-$s" /usr/local/share/smithy/skills/; \
    done; \
    cd /; rm -rf /tmp/atlas; \
    apt-get update; apt-get install -y --no-install-recommends chromium-headless-shell fonts-liberation fonts-noto-color-emoji; \
    rm -rf /var/lib/apt/lists/*
# Chromium's own sandbox needs rights a container does not have; the container is the boundary.
RUN printf '#!/bin/sh\nexec chromium-headless-shell --no-sandbox --disable-dev-shm-usage "$@"\n' > /usr/local/bin/smithy-chrome \
 && chmod 0755 /usr/local/bin/smithy-chrome
ENV CHROME_PATH=/usr/local/bin/smithy-chrome

# git reaches GitHub over HTTPS with gh's credentials: GH_TOKEN, or a `gh auth login`.
RUN git config --system credential.https://github.com.helper '!gh auth git-credential'

# A non-root user with a home directory. ~/.smithy is the state dir (data and config). The folders
# that get a volume exist here, so a new volume takes their owner.
RUN useradd --create-home --uid 10001 --shell /bin/bash smithy \
 && cd /home/smithy \
 && install -d -o smithy -g smithy .smithy .claude .codex .config .config/gh .local .local/share .local/share/mise .local/share/opencode /work

COPY --chmod=0755 deploy/docker/entrypoint.sh /usr/local/bin/smithy-entrypoint

USER smithy
# CLAUDE_CONFIG_DIR: Claude Code then keeps .claude.json in the folder too, so one volume holds its login.
# mise keeps its settings next to its tools for the same reason.
ENV PATH=/home/smithy/.local/bin:/home/smithy/.local/share/mise/shims:$PATH \
    MISE_GLOBAL_CONFIG_FILE=/home/smithy/.local/share/mise/config.toml \
    CLAUDE_CONFIG_DIR=/home/smithy/.claude

# The default: a published GitHub release of Zovaris/smithy, v0.28 or later.
FROM base AS release
ARG SMITHY_VERSION=0.32.0
# install.sh (bind-mounted, so nothing is left behind): the release's checksum, then its build
# attestation through gh (GH_TOKEN from the build secret). No SMITHY_ALLOW_UNATTESTED: without a
# token the build stops here.
RUN --mount=type=bind,source=install.sh,target=/tmp/install.sh \
    --mount=type=secret,id=gh_token,required=true,uid=10001 \
    GH_TOKEN="$(cat /run/secrets/gh_token)" sh /tmp/install.sh --yes --no-skills "$SMITHY_VERSION" \
 && smithy version

# SMITHY_SOURCE=checkout: the web UI, then the archive a release would ship, from the build context.
FROM node:26-trixie-slim AS web
WORKDIR /src/apps/web
COPY apps/web/package.json apps/web/package-lock.json ./
RUN npm ci
COPY tools/launcher/VERSION /src/tools/launcher/VERSION
# The paintings behind the home are the desktop app's.
COPY apps/desktop/src-tauri/resources/art /src/apps/desktop/src-tauri/resources/art
COPY apps/web ./
RUN npm run build

FROM golang:1.27-trixie AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/apps/cli/internal/surface/web/dist/app apps/cli/internal/surface/web/dist/app
RUN SMITHY_REQUIRE_WEB_BUILD=1 go test -run TestReleaseEmbedsBuild ./apps/cli/internal/surface/web/ \
 && SMITHY_TARGETS=linux/$(go env GOARCH) sh tools/scripts/release-build.sh dev /out \
 && mkdir /smithy /smithy/skills \
 && tar -xzf /out/smithy-linux-*.tar.gz -C /smithy \
 && tar -xzf /out/smithy-skills.tar.gz -C /smithy/skills

# Laid out as install.sh does, under the version its skills look for. The entry point copies the
# skills: there is no release to download them from.
FROM base AS checkout
COPY --from=build --chown=smithy:smithy /smithy /tmp/smithy
RUN set -eu; share=$HOME/.local/share/smithy; \
    dir=$share/versions/$(cat /tmp/smithy/skills/tend/scripts/VERSION); \
    mkdir -p "$dir" "$HOME/.local/bin"; \
    mv /tmp/smithy/skills "$share/checkout-skills"; mv /tmp/smithy/* "$dir/"; rmdir /tmp/smithy; \
    ln -s "$dir/smithy" "$HOME/.local/bin/smithy"; ln -s "$dir/smithy" "$HOME/.local/bin/smt"; \
    smithy version

FROM ${SMITHY_SOURCE}
# State survives restarts: mount a named volume here (see README).
VOLUME ["/home/smithy/.smithy"]
WORKDIR /work

# The opt-in for the container listener: the API on every interface, so a published port reaches it.
# Every route but /v1/hello still needs the daemon token, which is never in the image (see README).
ENV SMITHY_DAEMON_LISTEN_ALL=1
# The container is the boundary, so agents run without permission checks (setting agent.permissions).
ENV SMITHY_AGENT_PERMISSIONS=bypass
EXPOSE 7477

# The entry point installs the skills on the first daemon start, then becomes the command.
ENTRYPOINT ["/usr/bin/tini", "--", "smithy-entrypoint"]
CMD ["smithy", "daemon"]

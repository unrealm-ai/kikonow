ARG KIKO_CLAUDE_CODE_VERSION=2.1.341

FROM --platform=$BUILDPLATFORM golang:1.27.2-bookworm AS go-base
ARG TARGETOS
ARG TARGETARCH
ENV CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH

FROM go-base AS cli-build
WORKDIR /cli
COPY sandbox-runner/install-cli.sh sandbox-runner/cli-artifacts.txt ./
RUN sh install-cli.sh "$TARGETARCH"

FROM go-base AS go-build
WORKDIR /src/agent-engine
COPY agent-engine/go.mod agent-engine/go.sum ./
COPY contracts /src/contracts
COPY shared/localcodex /src/shared/localcodex
RUN go mod download
COPY agent-engine/cmd ./cmd
COPY agent-engine/internal ./internal
RUN go build -trimpath -o /out/agent-engine ./cmd/agent-engine

FROM go-base AS runner-build
WORKDIR /src/sandbox-runner
COPY contracts/environment /src/contracts/environment
COPY sandbox-runner/go.mod ./
COPY sandbox-runner/cmd ./cmd
COPY sandbox-runner/internal ./internal
RUN go build -trimpath -o /out/sandbox-runner ./cmd/sandbox-runner

FROM go-base AS kiko-cli-build
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
COPY contracts /src/contracts
COPY shared/localcodex /src/shared/localcodex
COPY shared/trigger /src/shared/trigger
COPY backend/cli/cmd ./cli/cmd
COPY backend/cli/client ./cli/client
RUN go build -trimpath -o /out/kiko ./cli/cmd/kiko

FROM go-base AS feishu-cli-build
RUN go mod download -json github.com/larksuite/cli@v1.0.101 >/tmp/cli-module.json \
    && grep -Fq 'h1:+XFXRDojKPWvUZYdHsNSmQc2v3iTwmauBgSSLMUMSTI=' /tmp/cli-module.json \
    && cd "$(go env GOMODCACHE)/github.com/larksuite/cli@v1.0.101" \
    && go build -mod=readonly -trimpath -ldflags='-s -w -X github.com/larksuite/cli/internal/build.Version=v1.0.101' -tags authsidecar -o /out/cli .

FROM node:24.18.1-trixie-slim AS node-build
RUN apt-get update && apt-get install -y --no-install-recommends build-essential python3 \
    && rm -rf /var/lib/apt/lists/*
ENV npm_config_nodedir=/usr/local
WORKDIR /src/agent-engine
COPY agent-engine/package*.json ./
RUN npm ci --omit=dev --no-audit --no-fund
WORKDIR /src/sandbox-runner/builtin-mcp
COPY sandbox-runner/builtin-mcp/package*.json ./
RUN npm ci --no-audit --no-fund && npm rebuild node-pty
COPY sandbox-runner/builtin-mcp/ ./
COPY backend/internal/platform/service/catalog/plugins/manifest.json /src/backend/internal/platform/service/catalog/plugins/manifest.json
COPY contracts/mcp/bash_*.json contracts/mcp/apply_patch.json contracts/mcp/view_image.json contracts/mcp/claude_*.json /src/contracts/mcp/
COPY agent-engine/internal/builtin/catalog.json /tmp/expected-builtin-catalog.json
RUN npm run build && node dist/catalog.js --all >/tmp/generated-builtin-catalog.json && \
    node -e "const f=require('node:fs'); if(!f.readFileSync('/tmp/generated-builtin-catalog.json').equals(f.readFileSync('/tmp/expected-builtin-catalog.json'))) process.exit(1)" && \
    npm prune --omit=dev --no-audit --no-fund

# Pinned official WeCom CLI source; custom-endpoint keeps provider tokens in Backend.
FROM rust:1.95-trixie AS wecom-cli-build
WORKDIR /src/wecom
COPY agent-engine/patches/wecom-cli-pinned-relay.patch /tmp/wecom-relay.patch
RUN curl -fsSL https://codeload.github.com/WecomTeam/wecom-cli/tar.gz/a4f7071cc0195624c3ce41ffb847f2ddc90a2b5c -o /tmp/wecom.tar.gz \
    && echo "19ee1a6d8fdbcd03a0f61c30cd6f1ff04338194af91b58951dcc8ab6f4f4c674  /tmp/wecom.tar.gz" | sha256sum -c - \
    && tar -xzf /tmp/wecom.tar.gz --strip-components=1 \
    && patch -p1 < /tmp/wecom-relay.patch \
    && cargo build --locked --release -p wecom-cli --features custom-endpoint \
    && mkdir -p /out \
    && install -m 755 target/release/wecom-cli /out/wecom-cli \
    && install -m 644 LICENSE /out/wecom-cli.LICENSE

# Keep the unmodified native Claude Code binary and its upstream notices in
# a separate, pinned Engine-only layer. No package lifecycle scripts run.
FROM --platform=$BUILDPLATFORM node:24.18.1-trixie-slim AS claude-code-build
ARG TARGETARCH
ARG KIKO_CLAUDE_CODE_VERSION
WORKDIR /tmp/claude-code
RUN --mount=type=cache,target=/root/.npm case "$TARGETARCH" in \
      amd64) arch=x64; checksum=fd1172ecca607e3f91343afcbbc14021832f0bfbad0009891c9e5fbcc222ea590eafb59157b8be0276ea0a14afa968517c2da4be8edefe73c8297c7568307acd ;; \
      arm64) arch=arm64; checksum=34f4c0f456b5fb3feecf773ce7dc6fcf0a3e7cf2b208d8e5faf7a3c46d78134d7204b5c0b11852eb33d35d21f5b580c3fabd5df2e9a9f760340ffd0ec8c87020 ;; \
      *) echo "Unsupported Claude Code target: $TARGETARCH" >&2; exit 1 ;; \
    esac \
    && archive="$(npm pack --registry=https://registry.npmjs.org --ignore-scripts --silent "@anthropic-ai/claude-code-linux-$arch@$KIKO_CLAUDE_CODE_VERSION")" \
    && printf '%s  %s\n' "$checksum" "$archive" | sha512sum -c - \
    && tar -xzf "$archive" package/claude package/LICENSE.md package/README.md \
    && install -D -m 0755 package/claude /out/bin/claude \
    && install -D -m 0644 package/LICENSE.md /out/claude-code/LICENSE.md \
    && install -D -m 0644 package/README.md /out/claude-code/README.md \
    && rm -rf package "$archive"

FROM node:24.18.1-trixie-slim AS sandbox
RUN apt-get -o Acquire::Retries=4 update && apt-get -o Acquire::Retries=4 install -y --no-install-recommends \
    bash ca-certificates fd-find ffmpeg git procps python3 ripgrep \
    python3-openpyxl python3-pandas python3-lxml python3-pil python3-venv \
    libreoffice-calc libreoffice-impress poppler-utils fonts-noto-cjk \
    && ln -s /usr/bin/fdfind /usr/local/bin/fd \
    && rm -rf /var/lib/apt/lists/*
RUN python3 -m venv --system-site-packages /opt/office && \
    /opt/office/bin/pip install --no-cache-dir 'markitdown[pptx]==0.1.4'
# Updating the CX version should not rebuild the common OS and office layers.
ENV PATH=/opt/office/bin:$PATH \
    NODE_PATH=/opt/kikonow/agent-engine/node_modules \
    KIKO_REPO_ROOT=/opt/kikonow \
    KIKO_STORAGE_LOCAL_ROOT=/mnt/kikonow \
    KIKO_CONTEXT_ROOT=/mnt/context \
    KIKO_RUNTIME_TEMP_ROOT=/var/tmp/kikonow/temp
RUN install -d -o node -g node /mnt/kikonow \
    && install -d -m 1777 /mnt/context /var/tmp/kikonow/temp /var/tmp/kikoteam/temp
WORKDIR /opt/kikonow
COPY --from=cli-build /out/ /usr/local/bin/
# Native Git and gh share the authorized GH_TOKEN; no token is written to configuration.
RUN git config --system credential.https://github.com.helper '!gh auth git-credential'
RUN mv /usr/local/bin/lark-cli /opt/kikonow/lark-cli-direct
COPY --from=runner-build /out/sandbox-runner ./sandbox-runner/bin/sandbox-runner
COPY --from=feishu-cli-build /out/cli /opt/kikonow/bin/lark-cli-authsidecar
COPY --chmod=755 sandbox-runner/bin-lark-cli.sh /usr/local/bin/lark-cli
COPY --from=wecom-cli-build /out/wecom-cli /opt/kikonow/bin/wecom-cli-native
COPY --from=wecom-cli-build /out/wecom-cli.LICENSE /opt/kikonow/bin/wecom-cli.LICENSE
COPY sandbox-runner/wecom-cli-wrapper.mjs /opt/kikonow/bin/wecom-cli-wrapper.mjs
COPY --chmod=755 sandbox-runner/bin-wecom-cli.sh /usr/local/bin/wecom-cli
COPY --from=kiko-cli-build /out/kiko /opt/kikonow/backend/bin/kiko
RUN ln -s /opt/kikonow/backend/bin/kiko /usr/local/bin/kiko && wecom-cli --version && kiko --version
LABEL io.kikonow.feishu-cli=authsidecar-v1 io.kikonow.wecom-cli=proxy-v1 io.kikonow.kiko-cli=v1
COPY --from=node-build /src/agent-engine/node_modules ./agent-engine/node_modules
WORKDIR /opt/kikonow/sandbox-runner/builtin-mcp
COPY --from=node-build /src/sandbox-runner/builtin-mcp/package.json ./
COPY --from=node-build /src/sandbox-runner/builtin-mcp/dist ./dist
COPY --from=node-build /src/sandbox-runner/builtin-mcp/vendor/pi-tools/lib ./vendor/pi-tools/lib
COPY --from=node-build /src/sandbox-runner/builtin-mcp/vendor/pi-tools/LICENSE ./vendor/pi-tools/LICENSE
COPY --from=node-build /src/sandbox-runner/builtin-mcp/node_modules ./node_modules
WORKDIR /opt/kikonow
USER node
ENTRYPOINT ["/opt/kikonow/sandbox-runner/bin/sandbox-runner"]

FROM sandbox AS process-engine
USER root
ARG KIKO_CODEX_CLI_VERSION=0.175.0
RUN npm install --global --no-audit --no-fund "@openai/codex@$KIKO_CODEX_CLI_VERSION" \
    && test "$(codex --version)" = "codex-cli $KIKO_CODEX_CLI_VERSION" \
    && npm cache clean --force
COPY --link --from=claude-code-build /out/bin/claude /usr/local/bin/claude
COPY --link --from=claude-code-build /out/claude-code/ /usr/local/share/doc/claude-code/
ARG KIKO_CLAUDE_CODE_VERSION
LABEL io.kikonow.claude-code.version="$KIKO_CLAUDE_CODE_VERSION"
RUN test "$(claude --version)" = "$KIKO_CLAUDE_CODE_VERSION (Claude Code)"
COPY --from=go-build /out/agent-engine ./agent-engine/bin/agent-engine
COPY agent-engine/scripts/pi.sh agent-engine/scripts/with-codex.sh agent-engine/scripts/codex-app-server.toml ./agent-engine/scripts/
COPY agent-engine/extensions/capability-policy.mjs agent-engine/extensions/human-tools.mjs agent-engine/extensions/turn-mcp-transport.mjs agent-engine/extensions/chat-context.mjs agent-engine/extensions/chat-compaction.mjs ./agent-engine/extensions/
COPY agent-engine/internal/harness/tool-boundary.json ./agent-engine/internal/harness/
COPY contracts/mcp/*.json ./contracts/mcp/
# Fail the build if a required chat extension or prompt asset cannot load.
RUN node --input-type=module -e "await import('file:///opt/kikonow/agent-engine/extensions/human-tools.mjs')"
USER node
ENTRYPOINT ["/bin/bash", "/opt/kikonow/agent-engine/scripts/with-codex.sh"]

# Default published Engine image supports both KIKO_SANDBOX_MODE=process
# (default) and KIKO_SANDBOX_MODE=podman (nested rootless Podman inside the
# Engine container with overlay storage on a persistent volume).
FROM process-engine AS agent-engine
USER root
ARG ENGINE_UID=1000
ARG ENGINE_GID=1000
RUN apt-get update && apt-get install -y --no-install-recommends \
    podman catatonit uidmap libcap2-bin slirp4netns passt fuse-overlayfs crun iptables \
    && rm -rf /var/lib/apt/lists/* \
    && chmod u-s /usr/bin/newuidmap /usr/bin/newgidmap \
    && setcap cap_setuid=ep /usr/bin/newuidmap \
    && setcap cap_setgid=ep /usr/bin/newgidmap
RUN if [ "$ENGINE_GID" != 1000 ]; then groupmod -o -g "$ENGINE_GID" node; fi \
    && if [ "$ENGINE_UID" != 1000 ] || [ "$ENGINE_GID" != 1000 ]; then usermod -o -u "$ENGINE_UID" -g "$ENGINE_GID" node; fi \
    && echo 'node:100000:65536' > /etc/subuid \
    && echo 'node:100000:65536' > /etc/subgid \
    && install -d -o node -g node -m 0755 /home/node \
    && install -d -o node -g node -m 0700 /mnt/kikonow \
    && install -d -o node -g node -m 0711 /var/lib/kiko-podman /var/lib/kiko-podman/containers /var/lib/kiko-podman/containers/storage
COPY deploy/local/podman-containers.conf /etc/containers/containers.conf.d/90-kiko.conf
COPY agent-engine/scripts/start-in-cgroup.py /opt/kikonow/agent-engine/scripts/start-in-cgroup.py
ENV HOME=/home/node \
    XDG_RUNTIME_DIR=/tmp/kiko-podman \
    XDG_DATA_HOME=/var/lib/kiko-podman
USER node
ENTRYPOINT ["/bin/bash", "/opt/kikonow/agent-engine/scripts/with-codex.sh"]

FROM --platform=$BUILDPLATFORM golang:1.27.2-bookworm AS cli-build
ARG TARGETARCH
WORKDIR /cli
COPY sandbox-runner/install-cli.sh sandbox-runner/cli-artifacts.txt ./
RUN sh install-cli.sh "$TARGETARCH"

FROM node:24.18.1-trixie-slim
RUN apt-get -o Acquire::Retries=4 update && apt-get -o Acquire::Retries=4 install -y --no-install-recommends \
    bash build-essential python3 procps ripgrep fd-find ca-certificates ffmpeg git \
    && ln -s /usr/bin/fdfind /usr/local/bin/fd \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd -g 10001 sandbox && useradd -u 10001 -g 10001 -m sandbox
COPY --from=cli-build /out/ /usr/local/bin/
RUN git config --system credential.https://github.com.helper '!gh auth git-credential'
WORKDIR /app/sandbox-runner/builtin-mcp
COPY sandbox-runner/builtin-mcp/package.json sandbox-runner/builtin-mcp/package-lock.json ./
RUN npm ci --no-audit --no-fund && npm_config_nodedir=/usr/local npm rebuild node-pty
COPY sandbox-runner/builtin-mcp/ ./
COPY backend/internal/platform/service/catalog/plugins/manifest.json /app/backend/internal/platform/service/catalog/plugins/manifest.json
COPY contracts/mcp/bash_*.json contracts/mcp/apply_patch.json contracts/mcp/view_image.json contracts/mcp/claude_*.json /app/contracts/mcp/
COPY agent-engine/internal/builtin/catalog.json /app/agent-engine/internal/builtin/catalog.json
RUN npm run build && node dist/catalog.js --all >/tmp/generated-builtin-catalog.json \
    && cmp /tmp/generated-builtin-catalog.json /app/agent-engine/internal/builtin/catalog.json \
    && rm /tmp/generated-builtin-catalog.json && chown -R 10001:10001 /app
USER 10001:10001
CMD ["node", "--disable-warning=ExperimentalWarning", "dist/http-main.js", "--config", "/run/builtin-mcp.json"]

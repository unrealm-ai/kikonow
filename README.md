<h1 align="center">
  <a href="https://www.kikoteam.com/?lang=en"><img src="web/public/brand/mark.svg" alt="KIKO" height="40" valign="middle" /></a>&nbsp; KIKONOW
</h1>

<p align="center">
  Open-source, self-hostable enterprise AI employee platform: cloud sandbox harnesses, proactive long-running task tracking, and one-click integration with ERP, CRM, and workplace IM systems.
</p>

<p align="center">
  <a href="https://github.com/unrealm-ai/kikonow/stargazers"><img src="https://img.shields.io/github/stars/unrealm-ai/kikonow?style=flat&amp;label=%E2%98%85&amp;color=159F73" alt="GitHub Stars" /></a>
  <a href="https://github.com/unrealm-ai/kikonow/actions/workflows/images.yml"><img src="https://img.shields.io/github/actions/workflow/status/unrealm-ai/kikonow/images.yml?style=flat&amp;label=images&amp;logo=githubactions&amp;logoColor=white" alt="Container Images CI" /></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache_2.0_with_Conditions-159F73?style=flat" alt="License: Apache 2.0 with Conditions" /></a>
  <a href="backend/go.mod"><img src="https://img.shields.io/badge/Go-1.27+-00ADD8?style=flat&amp;logo=go&amp;logoColor=white" alt="Go 1.27+" /></a>
  <a href="web/package.json"><img src="https://img.shields.io/badge/Vue-3.5-4FC08D?style=flat&amp;logo=vuedotjs&amp;logoColor=white" alt="Vue 3.5" /></a>
  <img src="https://img.shields.io/badge/macOS%20%7C%20Linux%20%7C%20Docker-24292F?style=flat" alt="Supported platforms: macOS, Linux, Docker" />
</p>

<p align="center">
  <b>English</b> ·
  <a href="docs/zh-CN/README.md">简体中文</a> ·
  <a href="docs/zh-TW/README.md">繁體中文</a> ·
  <a href="docs/ja-JP/README.md">日本語</a> ·
  <a href="docs/ko-KR/README.md">한국어</a> ·
  <a href="docs/ar-SA/README.md">العربية</a> ·
  <a href="docs/vi-VN/README.md">Tiếng Việt</a>
</p>

<p align="center">
  <a href="https://www.kikoteam.com/?lang=en">Try Cloud</a> ·
  <a href="#quick-start">Quick Start</a> ·
  <a href="https://www.kikoteam.com/en/templates/">Templates</a> ·
  <a href="https://www.kikoteam.com/en/docs/">Docs</a> ·
  <a href="docs/deployment.md">Deployment</a> ·
  <a href="https://github.com/unrealm-ai/kikonow/issues">Issues</a>
</p>

<p align="center">
  <img src="docs/assets/readme/preview-carousel-en.webp" alt="KIKONOW preview: unified delegation homepage, cloud sandbox workbench, long-running task approvals, AI Employee Plaza, enterprise MCP plugins, per-surface permissions, and multi-IM channels" width="100%" />
</p>


## Key Capabilities

| Capability | Overview | Docs |
| --- | --- | --- |
| **Cloud Harness Sandbox** | Enterprise-grade harness isolation, secure and trusted, running 24/7 in the cloud with no personal workstation required | [Core Concepts](https://www.kikoteam.com/en/docs/core-concepts/) · [Execution Modes](sandbox-runner/docs/execution-modes.md) |
| **Multiple Built-in Harnesses** | Native support for mainstream harness engines including Pi, Codex, Claude Code, AGY, and WorkBuddy | [Built-in Harnesses](agent-engine/docs/builtin-claude-code.md) · [Skills &amp; MCP](https://www.kikoteam.com/en/docs/skills-and-mcp/) |
| **Proactive Long-Running Tasks** | Uses Task Card handoffs and follow-ups to drive multi-day, multi-person, cross-system work to completion | [Human-in-the-Loop](https://www.kikoteam.com/en/docs/human-in-the-loop/) · [Collaboration Guide](docs/guides/channels-and-collaboration.md) |
| **Multi-IM Enterprise Integration** | Integrates Feishu (Lark), DingTalk, WeCom, and other enterprise IMs via long-lived connections for DM, group, and cross-group collaboration | [IM Channels](https://www.kikoteam.com/en/docs/im-channels/) · [Channel Guide](docs/guides/channels-and-collaboration.md) |
| **Ready-to-Use Industry Solutions** | Role templates across business operations, content, sales follow-up, engineering delivery, and e-commerce | [Templates](https://www.kikoteam.com/en/templates/) · [Capabilities Guide](docs/guides/employees-and-capabilities.md) |
| **Per-Surface Permissions &amp; Tool Boundaries** | Scope employee capability packages separately across DM, group chat, and trigger surfaces, with full trace replay | [Security &amp; Governance](https://www.kikoteam.com/en/docs/security-governance/) · [SECURITY.md](SECURITY.md) |



## Quick Start

### Option 1: Local Startup (macOS / Linux)

```bash
git clone https://github.com/unrealm-ai/kikonow.git
cd kikonow
./start.sh
```

### Option 2: Server Deployment

```bash
./start.sh --host
```

<details>
<summary>Common <code>./start.sh</code> commands, deployment details, and GHCR images</summary>

| Command | Description |
| --- | --- |
| `./start.sh` / `./start.sh up` | Pull and start the latest verified release |
| `./start.sh --version v1.2.3` | Pin a specific release tag or full Git SHA |
| `./start.sh --host` | Start in server mode (manual admin signup, Podman sandbox) |
| `./start.sh up --build` | Build images locally from source for development |
| `./start.sh status` | Show container status and health checks |
| `./start.sh logs` | Show exit codes, OOM state, restart counts, error categories, and service logs |
| `./start.sh down` | Stop containers (keeps database volume and `~/.kiko` data directory) |

**Multi-arch GHCR images (`linux/amd64` + `linux/arm64`):**

| Image | Contents |
| --- | --- |
| `ghcr.io/unrealm-ai/kikonow/backend` | Backend service and bundled Web frontend static assets |
| `ghcr.io/unrealm-ai/kikonow/event-hub` | Event Hub service and embedded PostgreSQL migrations |
| `ghcr.io/unrealm-ai/kikonow/agent-engine` | Agent Engine, Pi / Codex / Claude Code runtimes, managed `kiko` CLI, rootless Podman, and Sandbox Runner |
| `ghcr.io/unrealm-ai/kikonow/sandbox` | Standalone Sandbox Runner and builtin-mcp image for Podman mode |
| `ghcr.io/unrealm-ai/kikonow/xhs-runtime` | Optional Xiaohongshu runtime image (started on demand) |

Release tagging details: [docs/spec/tagged-multiarch-release.md](docs/spec/tagged-multiarch-release.md).

</details>

---

## Architecture
![KIKONOW system architecture diagram](docs/architecture/assets/architecture-en.png)

> More design docs: [Architecture Overview](docs/architecture/README.md) · [Domain Model](docs/architecture/domain-model.md) · [Conversation Lifecycle](docs/architecture/conversation-lifecycle.md) · [Feature Status &amp; Roadmap](docs/README.md#功能状态)

---

## Community &amp; Support

- **Links**: [kikoteam.com](https://www.kikoteam.com/?lang=en) · [Online Docs](https://www.kikoteam.com/en/docs/) · [Blog](https://www.kikoteam.com/en/blog/) · [Repo Docs Index](docs/README.md) · [Angel Enterprise Program](https://www.kikoteam.com/en/angel/)
- **Feedback**: Open bugs or feature requests in **[GitHub Issues](https://github.com/unrealm-ai/kikonow/issues)**.
- **User Group**: Scan below with WeChat or WeCom to join **KIKONOW Official User Group 1** (self-hosted instances can customize the group QR code and contact info under **Platform Admin → Site Settings**).

<details>
<summary>View KIKONOW Official User Group QR Code</summary>

<p align="center">
  <img src="web/public/brand/community-group-qr.jpg" alt="KIKONOW Official User Group 1 (Scan with WeChat or WeCom)" width="260" />
</p>

</details>

<a href="https://github.com/unrealm-ai/kikonow/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=unrealm-ai/kikonow" alt="KIKONOW Contributors" />
</a>

<p align="center">
  <a href="https://star-history.com/#unrealm-ai/kikonow&Date">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=unrealm-ai/kikonow&type=Date&theme=dark" />
      <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=unrealm-ai/kikonow&type=Date" />
      <img alt="Star History Chart" src="https://api.star-history.com/svg?repos=unrealm-ai/kikonow&type=Date" width="840" />
    </picture>
  </a>
</p>

## License

Released under the **[KIKO Open Source License (Apache License 2.0 with Additional Commercial Conditions)](LICENSE)**. Personal learning and research, internal enterprise self-hosting, and private deployment for a single customer's internal use are permitted. Operating this project or its derivative works as a multi-tenant SaaS / managed cloud service, or removing/altering `KIKO` (`KIKONOW`) branding and copyright notices, requires written authorization. See [NOTICE](NOTICE) for third-party attributions.

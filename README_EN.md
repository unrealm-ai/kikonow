<h1 align="center">
  <a href="https://www.kikoteam.com/?lang=en"><img src="web/public/brand/mark.svg" alt="KIKO" height="40" valign="middle" /></a>&nbsp; KIKO · KikoTeam
</h1>

<p align="center">
  Open-source, self-hostable enterprise AI employee platform: cloud sandbox harnesses, proactive long-running task tracking, and direct integration with ERP, CRM, and workplace IM systems.
</p>

<p align="center">
  <a href="https://github.com/unrealm-ai/kikoteam/stargazers"><img src="https://img.shields.io/github/stars/unrealm-ai/kikoteam?style=flat&amp;label=%E2%98%85&amp;color=159F73" alt="GitHub Stars" /></a>
  <a href="https://github.com/unrealm-ai/kikoteam/actions/workflows/images.yml"><img src="https://img.shields.io/github/actions/workflow/status/unrealm-ai/kikoteam/images.yml?style=flat&amp;label=images&amp;logo=githubactions&amp;logoColor=white" alt="Container Images CI" /></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache_2.0_with_Conditions-159F73?style=flat" alt="License: Apache 2.0 with Conditions" /></a>
  <a href="backend/go.mod"><img src="https://img.shields.io/badge/Go-1.26+-00ADD8?style=flat&amp;logo=go&amp;logoColor=white" alt="Go 1.26+" /></a>
  <a href="web/package.json"><img src="https://img.shields.io/badge/Vue-3.5-4FC08D?style=flat&amp;logo=vuedotjs&amp;logoColor=white" alt="Vue 3.5" /></a>
  <img src="https://img.shields.io/badge/macOS%20%7C%20Linux%20%7C%20Docker-24292F?style=flat" alt="Supported platforms: macOS, Linux, Docker" />
</p>

<p align="center">
  <a href="README.md">简体中文</a> · <b>English</b>
</p>

<p align="center">
  <a href="https://www.kikoteam.com/?lang=en">Try Cloud</a> ·
  <a href="#quick-start">Quick Start</a> ·
  <a href="https://www.kikoteam.com/en/templates/">Templates</a> ·
  <a href="https://www.kikoteam.com/en/docs/">Docs</a> ·
  <a href="docs/deployment.md">Deployment</a> ·
  <a href="https://github.com/unrealm-ai/kikoteam/issues">Issues</a>
</p>

<p align="center">
  <img src="docs/assets/readme/preview-carousel.gif" alt="KikoTeam preview: delegation homepage, full-screen workbench, template marketplace, and office MCP plugins" width="960" />
</p>

## Why KikoTeam

Teams deploying AI agents into real workflows usually run into three walls:

1. Local agents tied to a personal laptop stop the moment the lid closes, leaving no 24/7 uptime and no enterprise-grade environment isolation.
2. Long-running work spanning multiple days, people, and business systems drains human attention when someone still has to babysit single-threaded chat windows.
3. Connecting real ERP, CRM, and workplace IM tools feels too risky without fine-grained, scenario-specific tool boundaries.

KikoTeam puts role instructions, versioned Skills, and MCP tools inside cloud-sandboxed AI employees. It works across mainstream harnesses including Pi, Codex, Claude Code, Antigravity, and WorkBuddy, running 24/7 inside Web, Feishu (Lark), DingTalk, and WeCom.

## Key Capabilities

<table>
<tr>
<td width="48%" valign="middle">

### Cloud Sandbox Harness: Isolated &amp; Online 24/7

AI employees run inside isolated cloud or self-hosted sandboxes with no personal workstation required. Work keeps moving even when your laptop is closed, and local files stay untouched. Server mode (`./start.sh --host`) defaults to per-environment rootless Podman containers, paired with Cron schedules, Webhooks, and outbound IM links for true 24/7 operation. Every session includes a persistent project directory with online preview, download, and read-only sharing.

[Core Concepts](https://www.kikoteam.com/en/docs/core-concepts/) · [Execution Modes](sandbox-runner/docs/execution-modes.md)

</td>
<td width="52%">
  <a href="https://www.kikoteam.com/en/docs/core-concepts/"><img src="docs/assets/readme/chat-workbench-fullscreen.png" alt="Cloud sandbox workbench with foreground chat, parallel background tasks, and persistent project files" width="100%" /></a>
</td>
</tr>
<tr>
<td width="48%" valign="middle">

### Supports Mainstream Harnesses

No lock-in to a single runtime. Ships with built-in **Pi, Codex (including local subscription reuse), and Claude Code**, while Workspace Connect MCP and open harness integration also work alongside **Antigravity, WorkBuddy**, and other mainstream harnesses. Compatible with OpenAI Responses, OpenAI Chat Completions, Anthropic Messages (Claude), DeepSeek, and any compatible gateway under one shared permission and sandbox layer.

[Built-in Harnesses](agent-engine/docs/builtin-claude-code.md) · [Skills &amp; MCP Guide](https://www.kikoteam.com/en/docs/skills-and-mcp/)

</td>
<td width="52%">
  <a href="https://www.kikoteam.com/en/docs/skills-and-mcp/"><img src="docs/assets/readme/plugins.png" alt="Open MCP and multi-harness ecosystem spanning office suites, GitHub, CRM, ERP, and search" width="100%" /></a>
</td>
</tr>
<tr>
<td width="48%" valign="middle">

### Proactive Long-Running Task Execution

Using **Task Cards** for handoffs and follow-ups, KikoTeam breaks multi-day, multi-person, cross-system work into trackable parallel background tasks so humans do not have to chase every step. Keep chatting or steer instructions mid-run while tasks progress. Before sensitive actions (editing records, sending external replies, running changes), the employee pauses for human approval, staying strictly read-only until signed off and resuming in the exact same context. Try three live scenarios on the homepage with zero signup.

[Human-in-the-Loop](https://www.kikoteam.com/en/docs/human-in-the-loop/) · [Collaboration Guide](docs/guides/channels-and-collaboration.md)

</td>
<td width="52%">
  <a href="https://www.kikoteam.com/en/docs/human-in-the-loop/"><img src="docs/assets/readme/mission-theater.png" alt="Long-running parallel tasks with human approval cards before sensitive actions" width="100%" /></a>
</td>
</tr>
<tr>
<td width="48%" valign="middle">

### Ready-to-Use Industry Solutions

Includes role templates across business analytics, content operations, sales follow-up, engineering delivery, and e-commerce, plus 12 versioned SOP Skills (weekly rollups, Excel merge and formula checks, ledger reconciliation, slide decks, PR review, and more). Clone a role in one click, create custom ones conversationally, or import your own Skills. Also bundles 30+ built-in office and business MCP plugins for Feishu, DingTalk, WeCom, ERP, CRM, GitHub, Tencent Meeting Notes, and web search, plus any remote HTTP MCP server.

[Browse Templates](https://www.kikoteam.com/en/templates/) · [Capabilities Guide](docs/guides/employees-and-capabilities.md)

</td>
<td width="52%">
  <a href="https://www.kikoteam.com/en/templates/"><img src="docs/assets/readme/market.png" alt="Industry solutions and AI Employee Marketplace filterable by industry, capabilities, and tools" width="100%" /></a>
</td>
</tr>
<tr>
<td width="48%" valign="middle">

### Per-Surface Permissions &amp; Tool Boundaries

Group Skills and MCP plugins into versioned capability packages and scope each package independently across **DM, group chat, and trigger** surfaces. Permissions and account state are checked before every turn, and manual package upgrades never interrupt running tasks. Model keys and plugin credentials are encrypted at rest and never echoed by APIs, backed by full execution trace replay.

[Security &amp; Governance](https://www.kikoteam.com/en/docs/security-governance/) · [SECURITY.md](SECURITY.md)

</td>
<td width="52%">
  <a href="https://www.kikoteam.com/en/docs/security-governance/"><img src="docs/assets/readme/case-capability-packages.png" alt="Per-surface capability package authorization for DM, group chat, and trigger contexts" width="100%" /></a>
</td>
</tr>
</table>

**Also included:**

- **Outbound IM long connections ([IM Channels](https://www.kikoteam.com/en/docs/im-channels/))**: Connect Feishu (Lark) WebSocket, DingTalk Stream, and WeCom bots with no public inbound ports needed; supports DMs, group `@` mentions, directory sync, and controlled cross-group history sharing.
- **Lean context via managed [`kiko` CLI](backend/cli/README.md)**: Low-frequency platform actions (schedules, to-dos, trigger runs, employee management, cross-group history) are routed through a Turn-scoped CLI instead of bloating every model prompt with dozens of tool schemas.
- **Cron schedules &amp; Webhooks ([Automation Triggers](https://www.kikoteam.com/en/docs/automation-triggers/))**: Built-in recurring checks, fixed reminders, and GitHub / GitLab / signed generic Webhooks with strict idempotency.
- **Bilingual UI &amp; docs**: Live Chinese / English switching across the workbench, homepage, marketplace, docs, and blog, with `.md` mirrors and `llms.txt`.

<details>
<summary>More screenshots and end-to-end demo</summary>

<p align="center">
  <img src="docs/assets/demo-overview.gif" alt="End-to-end walkthrough: pick a template, delegate work, chat while tasks run, download report" width="960" />
  <br /><sub>End-to-end walkthrough (Pick template → Delegate → Run in background → Download deliverables)</sub>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/readme/home-orbit-dark.png" />
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/readme/home-orbit-light.png" />
    <img src="docs/assets/readme/home-orbit-light.png" alt="KikoTeam homepage with light/dark theme and bilingual switcher" width="960" />
  </picture>
  <br /><sub>Homepage delegation view (Light / Dark mode and Chinese / English toggle)</sub>
</p>

<table>
  <tr>
    <td align="center"><img src="docs/assets/readme/im-channels.png" alt="Feishu, WeCom, and DingTalk outbound long-lived connections and group policies" /><br /><sub>Workplace IM Outbound Connections &amp; Group Policies</sub></td>
    <td align="center"><img src="docs/assets/readme/skills.png" alt="Versioned Skill library" /><br /><sub>Built-in Skill Library (12 SOP packages)</sub></td>
  </tr>
  <tr>
    <td align="center"><img src="docs/assets/readme/task-artifacts.png" alt="Preview and download deliverables in the task panel" /><br /><sub>Artifact preview and original file download</sub></td>
    <td align="center"><img src="docs/assets/readme/admin-console.png" alt="Platform Admin console for users, models, and global settings" /><br /><sub>Platform Admin Console (users, model pool, integrations)</sub></td>
  </tr>
</table>

<p align="center">
  <img src="docs/assets/readme/chat-tasks.png" alt="Multiple background tasks running concurrently in a single thread" width="960" />
  <br /><sub>Running multiple background tasks concurrently in one session</sub>
</p>

</details>

---

## Quick Start

### Option 1: Try Hosted Cloud (No Setup)

Open **[kikoteam.com](https://www.kikoteam.com/?lang=en)** in your browser. You can click through three live interactive approval scenarios right on the homepage without creating an account.

### Option 2: Self-Host Locally (macOS / Linux)

Requires **Docker Engine + Docker Compose v2** and a free port `18080` (no local Go, Node.js, or PostgreSQL install needed; if Docker is missing, `./start.sh` prints official installation steps):

```bash
git clone https://github.com/unrealm-ai/kikoteam.git
cd kikoteam
./start.sh
```

`./start.sh` pulls the newest verified multi-arch (`amd64` / `arm64`) release image set from GHCR without building locally, and runs database migrations automatically. On a fresh local database, it creates the initial admin account (`kiko@localhost`, loopback-only initial password `kiko`) and first workspace, then opens a one-time login link.

### Reuse Your Local Codex Subscription (No API Key Needed)

When running locally, you can reuse a signed-in Codex (ChatGPT) subscription on the host machine without setting up an API key:

1. **Install or update Codex CLI on the host and sign in** (on macOS, the CLI bundled with a recent `ChatGPT.app` also works; on Linux, `iproute2` and `lsof` are required):
   ```bash
   npm install -g @openai/codex@latest
   codex login
   ```
   > KIKO reuses the host's `~/.codex/auth.json` (mode `600`) on demand without copying credentials into containers or the database.
2. **Confirm Developer Mode is on**: enabled by default for fresh local installs (`./start.sh`); disabled by default in server mode (toggle under **Platform Admin → Developer Mode**).
3. **Add a Local Codex model**: go to **Resources → Models → + Add Model Configuration**, open the **Local Codex** tab, pick a model, and save.
4. **Assign it to an employee**: choose that model when creating or editing an employee (the harness automatically locks to `Codex`).

> Using an API key instead (OpenAI, Anthropic, DeepSeek, or a compatible gateway)? Add it under the **Model API Key** tab. If local Codex detection reports an issue, follow the shown command and click **Check again** (no Docker restart required), or inspect `./start.sh codex start` and `~/.kiko-codex/checkouts/<hash>/last-auto-start.log`.

### Server Deployment &amp; Common Commands

For a shared or remote server, use server mode:

```bash
./start.sh --host
```

Server mode does not auto-create an admin account (the first visitor registers with a password), listens on `18080`, disables Developer Mode by default, and defaults to **rootless Podman container sandboxes** on Linux Docker hosts that support nested rootless Podman (no separate host Podman install needed).

<details>
<summary>Common <code>./start.sh</code> commands, deployment notes, and GHCR images</summary>

| Command | Description |
| --- | --- |
| `./start.sh` / `./start.sh up` | Pull and start the latest verified release |
| `./start.sh --version v1.2.3` | Pin a specific release tag or full Git SHA |
| `./start.sh --host` | Start in server mode (manual admin signup, Podman sandbox) |
| `./start.sh up --build` | Build images locally from source for development |
| `./start.sh status` | Show container status and health checks |
| `./start.sh logs` | Show exit codes, OOM state, restart counts, error categories, and service logs |
| `./start.sh down` | Stop containers (keeps database volume and `~/.kiko` data directory) |

**Notes:**
- For private images, run `docker login ghcr.io` first. If no complete verified release is reachable, startup fails fast rather than mixing mismatched `latest` tags.
- If an existing assets directory is owned by `root`, keep `KIKO_SANDBOX_MODE=process` in `.env` until ownership is migrated before switching to Podman.
- For multi-replica `backend`, active-standby `event-hub`, Nginx internal route blocking, and all environment variables, see **[docs/deployment.md](docs/deployment.md)** and **[docs/getting-started.md](docs/getting-started.md)**.

**Multi-arch GHCR images (`linux/amd64` + `linux/arm64`):**

| Image | Contents |
| --- | --- |
| `ghcr.io/unrealm-ai/kikoteam/backend` | Backend service and bundled Web frontend static assets |
| `ghcr.io/unrealm-ai/kikoteam/event-hub` | Event Hub service and embedded PostgreSQL migrations |
| `ghcr.io/unrealm-ai/kikoteam/agent-engine` | Agent Engine, Pi / Codex / Claude Code runtimes, managed `kiko` CLI, rootless Podman, and Sandbox Runner |
| `ghcr.io/unrealm-ai/kikoteam/sandbox` | Standalone Sandbox Runner and builtin-mcp image for Podman mode |
| `ghcr.io/unrealm-ai/kikoteam/xhs-runtime` | Optional Xiaohongshu runtime image (started on demand) |

Release tagging details: [docs/spec/tagged-multiarch-release.md](docs/spec/tagged-multiarch-release.md).

</details>

> [!IMPORTANT]
> **Sandbox Notice**: Local default `process` mode runs tools under the Engine OS user. For team or server deployments, use `./start.sh --host` or set `KIKO_SANDBOX_MODE=podman` to isolate sessions in rootless containers, and review **[Execution Modes](sandbox-runner/docs/execution-modes.md)** and **[SECURITY.md](SECURITY.md)**.

---

## Architecture &amp; Local Development

- **Stack**: Go 1.26+ · Vue 3.5 + TypeScript + Naive UI · Pi (`pi --mode rpc`) / Codex / Claude Code + Node.js 24+ · PostgreSQL 16+ (Goose migrations &amp; Advisory Lock leader election) · Local / S3-compatible storage.

| Component | Stack &amp; Form | Responsibility |
| --- | --- | --- |
| [web](web/README.md) | Vue 3 + TypeScript, bundled with `backend` | Workbench, homepage, template marketplace, task &amp; approval center, resource library, admin console |
| [backend](backend/README.md) | Go, sole public entry point (multi-replica) | Accounts &amp; RBAC, resources &amp; capability packs, Workspace MCP, engine scheduling, session routing, [`kiko` CLI](backend/cli/README.md) |
| [event-hub](event-hub/README.md) | Go, single-active via PostgreSQL Advisory Lock | DB migrations, Feishu/DingTalk/WeCom long connections, scheduled triggers, result delivery |
| [agent-engine](agent-engine/README.md) | Go, multi-instance | Supervises per-session Pi / Codex / Claude Code processes, assembles Skills/MCP, manages native history |
| [sandbox-runner](sandbox-runner/README.md) | Go + TypeScript [builtin-mcp](sandbox-runner/builtin-mcp/README.md) | Manages session work directories and tool subprocesses (`process` / rootless `podman`), exposing file, Bash, and CLI proxy tools |

<details>
<summary>View system architecture diagram</summary>

![KikoTeam architecture diagram](docs/architecture/assets/architecture-sketch-v5.png)

More design docs: [Architecture Overview](docs/architecture/README.md) · [Domain Model](docs/architecture/domain-model.md) · [Conversation Lifecycle](docs/architecture/conversation-lifecycle.md) · [Feature Status &amp; Roadmap](docs/README.md#功能状态)

</details>

For running natively from source (`tools/runtime.py`) and `make lint` / `make check`, see **[CONTRIBUTING.md](CONTRIBUTING.md)** and **[Minimal Agent Runtime Guide](docs/operations/minimal-agent-runtime.md)**. If you use AI coding agents in this repo, point them to [AGENTS.md](AGENTS.md) and [AI_RULES.md](AI_RULES.md).

---

## Community &amp; Support

- **Links**: [kikoteam.com](https://www.kikoteam.com/?lang=en) · [Online Docs](https://www.kikoteam.com/en/docs/) · [Blog](https://www.kikoteam.com/en/blog/) · [Repo Docs Index](docs/README.md) · [Angel Enterprise Program](https://www.kikoteam.com/en/angel/)
- **Feedback**: Open bugs or feature requests in **[GitHub Issues](https://github.com/unrealm-ai/kikoteam/issues)**.
- **User Group**: Scan below with WeChat or WeCom to join **KikoTeam Official User Group 1** (self-hosted instances can customize group QR and contact info in **Platform Admin → Site Settings**).

<details>
<summary>View KikoTeam Official User Group QR Code</summary>

<p align="center">
  <img src="web/public/brand/community-group-qr.jpg" alt="KikoTeam Official User Group 1 (Scan with WeChat or WeCom)" width="260" />
</p>

</details>

<a href="https://github.com/unrealm-ai/kikoteam/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=unrealm-ai/kikoteam" alt="KikoTeam Contributors" />
</a>

<p align="center">
  <a href="https://star-history.com/#unrealm-ai/kikoteam&Date">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=unrealm-ai/kikoteam&type=Date&theme=dark" />
      <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=unrealm-ai/kikoteam&type=Date" />
      <img alt="Star History Chart" src="https://api.star-history.com/svg?repos=unrealm-ai/kikoteam&type=Date" width="840" />
    </picture>
  </a>
</p>

## License

Released under the **[KIKO Open Source License (Apache License 2.0 with Additional Commercial Conditions)](LICENSE)**. Personal learning and research, internal enterprise self-hosting, and private deployment for a single customer's internal use are permitted. Operating this project or its derivative works as a multi-tenant SaaS / managed cloud service, or removing/altering `KIKO` (`KikoTeam`) branding and copyright notices, requires written authorization. See [NOTICE](NOTICE) for third-party attributions.

<h1 align="center">
  <a href="https://www.kikoteam.com/?lang=en"><img src="web/public/brand/mark.svg" alt="KIKO" height="44" valign="middle" /></a>&nbsp; KIKO · KikoTeam
</h1>

<p align="center">
  <a href="https://github.com/unrealm-ai/kikoteam/stargazers"><img src="https://img.shields.io/github/stars/unrealm-ai/kikoteam?style=flat&amp;label=%E2%98%85&amp;color=159F73" alt="GitHub Stars" /></a>
  <a href="https://github.com/unrealm-ai/kikoteam/actions/workflows/images.yml"><img src="https://img.shields.io/github/actions/workflow/status/unrealm-ai/kikoteam/images.yml?style=flat&amp;label=images&amp;logo=githubactions&amp;logoColor=white" alt="Container Images CI" /></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache_2.0_with_Conditions-159F73?style=flat" alt="License: Apache 2.0 with Conditions" /></a>
  <a href="backend/go.mod"><img src="https://img.shields.io/badge/Go-1.26+-00ADD8?style=flat&amp;logo=go&amp;logoColor=white" alt="Go 1.26+" /></a>
  <a href="web/package.json"><img src="https://img.shields.io/badge/Vue-3.5-4FC08D?style=flat&amp;logo=vuedotjs&amp;logoColor=white" alt="Vue 3.5" /></a>
  <img src="https://img.shields.io/badge/macOS%20%7C%20Linux%20%7C%20Docker-24292F?style=flat" alt="Supported platforms: macOS, Linux, Docker" />
</p>

<p align="center">
  <sub><a href="README.md">简体中文</a> · <b>English</b></sub>
</p>

<h2 align="center">Turn team roles into AI employees.</h2>

<p align="center">
  Open source and self-hostable. Ships with three built-in execution harnesses—<b>Pi, Codex (including local subscriptions), and Claude Code</b>—plus any OpenAI/Anthropic-compatible API, versioned Skills, and 35 official office &amp; business plugins. Delegate right inside Web, Feishu (Lark), DingTalk, or WeCom—tasks run in parallel in the background, report back when done, and pause for your approval before high-risk actions.
</p>

<h3 align="center">
  <a href="https://www.kikoteam.com/?lang=en"><ins>Try KIKO Cloud</ins></a> &nbsp;·&nbsp;
  <a href="#quick-start"><ins>Self-Host Locally</ins></a> &nbsp;·&nbsp;
  <a href="https://www.kikoteam.com/en/templates/"><ins>Explore Templates →</ins></a> &nbsp;·&nbsp;
  <a href="https://www.kikoteam.com/en/"><ins>About KIKO</ins></a>
</h3>

<p align="center">
  <img src="docs/assets/readme/preview-carousel.gif" alt="KIKO UI preview: unified 3D floating AI employee homepage, full-screen pop-out workbench, multi-dimensional template marketplace, and 33+ official office MCP plugins" width="960" />
</p>

## Features

<table>
<tr>
<td width="50%" valign="middle">

### Unified 3D Homepage: Hire &amp; Delegate in One Click

The root `/` experience is now an immersive, unified homepage shared by guests and signed-in members: 12 animated 3D AI employees orbit the delegation box with three-layer depth parallax—click **Hire me** to spin up a role or describe a task to match the right teammate. Includes instant **Light / Dark theme** and **Chinese / English** toggles, plus an **in-page floating auth modal** that preserves your guest intent and picks up right where you left off after sign-in.

[Open Homepage](https://www.kikoteam.com/?lang=en) · [About KIKO →](https://www.kikoteam.com/en/)

</td>
<td width="50%">
  <a href="https://www.kikoteam.com/?lang=en">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="docs/assets/readme/home-orbit-dark.png" />
      <source media="(prefers-color-scheme: light)" srcset="docs/assets/readme/home-orbit-light.png" />
      <img src="docs/assets/readme/home-orbit-light.png" alt="KIKO unified 3D homepage with 12 orbiting AI employees, central delegation box, light/dark toggle, and bilingual switcher" width="100%" />
    </picture>
  </a>
</td>
</tr>
<tr>
<td width="50%" valign="middle">

### Chat While Tasks Run, with Full-Screen Workbench

Keep talking in the foreground while file analysis, research, and multi-step tool calls spin off into parallel background tasks. Pop out the **full-screen workbench** (`Esc` to exit) for a distraction-free, high-contrast workspace with side-by-side **Project Files** and **Session Tasks** (Task Overview / Live Activity / Execution Plan). Steer or queue extra instructions mid-run, stop anytime, or replay full execution traces.

[Core Concepts](https://www.kikoteam.com/en/docs/core-concepts/) · [Quickstart →](https://www.kikoteam.com/en/docs/quickstart/)

</td>
<td width="50%">
  <a href="https://www.kikoteam.com/en/docs/core-concepts/"><img src="docs/assets/readme/chat-workbench-fullscreen.png" alt="Full-screen pop-out workbench with collaborative chats, workspace MCP threads, foreground chat, and right-side task overview & project files" width="100%" /></a>
</td>
</tr>
<tr>
<td width="50%" valign="middle">

### Approve Before Acting — Interactive Live Demo on Homepage

At critical checkpoints, AI employees pause and ask designated owners for confirmation under **Pending Review / Awaiting you**. Try the built-in interactive **Live Demo Theater** right on the homepage—without even signing up—across three scenarios (urgent parallel complaints, meeting follow-up, and 2 a.m. incident response): **read-only before sign-off, zero mutations or unapproved messages**, resuming in the exact same context once approved.

[Approvals &amp; Handoffs](https://www.kikoteam.com/en/docs/human-in-the-loop/) · [Collaboration Guide →](docs/guides/channels-and-collaboration.md)

</td>
<td width="50%">
  <a href="https://www.kikoteam.com/en/docs/human-in-the-loop/"><img src="docs/assets/readme/mission-theater.png" alt="Interactive homepage Live Demo Theater showing parallel ORD-1042 and ORD-1087 tasks awaiting human approval before mutating orders" width="100%" /></a>
</td>
</tr>
<tr>
<td width="50%" valign="middle">

### Native Feishu, DingTalk &amp; WeCom Channels + Office Suites

Connect through outbound long-lived links—Feishu WebSocket, DingTalk Stream, and WeCom bots—with **no public inbound ports required**. QR onboarding requests complete office scopes with one-click **permission supplements**, reusing bound bot CLIs and hosted MCPs alongside DMs, group `@` mentions, directory sync, and controlled cross-group context sharing.

[IM Channels](https://www.kikoteam.com/en/docs/im-channels/) · [Automation Triggers →](https://www.kikoteam.com/en/docs/automation-triggers/)

</td>
<td width="50%">
  <a href="https://www.kikoteam.com/en/docs/im-channels/"><img src="docs/assets/readme/im-channels.png" alt="Feishu, WeCom, and DingTalk outbound long-lived channel setup, directory sync, and group policies" width="100%" /></a>
</td>
</tr>
<tr>
<td width="50%" valign="middle">

### AI Employee Marketplace: 72 3D Avatars &amp; Multi-Axis Filters

Start with 7 open-source foundational role templates (plus continuously expanding industry roles on KIKO Cloud), filterable by **industry** and **three orthogonal tag dimensions** (Core Capabilities, Collaboration Mode, Tool Ecosystem)—or pick directly by deliverables and sample outputs on the homepage. Includes **72 animated 3D employee avatars**, one-click cloning into independent copies, conversational role building with *KIKO Assistant*, and reusable workspace templates.

[Browse Templates](https://www.kikoteam.com/en/templates/) · [Docs →](https://www.kikoteam.com/en/docs/employee-market/)

</td>
<td width="50%">
  <a href="https://www.kikoteam.com/en/templates/"><img src="docs/assets/readme/market.png" alt="Redesigned AI Employee Marketplace with industry and 3-axis tag filters plus animated 3D employee avatars" width="100%" /></a>
</td>
</tr>
<tr>
<td width="50%" valign="middle">

### Shared Project Workspace &amp; Real Deliverables

Every conversation ships with a persistent project directory. Drag in spreadsheets, docs, or media assets and let AI employees run scripts, generate posters, build decks, or render promo videos—all archived in place for instant preview, original file download, and controlled read-only task share links.

[Platform Overview](https://www.kikoteam.com/en/docs/overview/) · [5-Minute Quickstart →](docs/getting-started.md)

</td>
<td width="50%">
  <a href="https://www.kikoteam.com/en/docs/overview/"><img src="docs/assets/readme/task-artifacts.png" alt="Brand poster and design spec deliverables previewed and ready to download in the task artifact panel" width="100%" /></a>
</td>
</tr>
<tr>
<td width="50%" valign="middle">

### Versioned Skill Library

Package team SOPs into immutable, versioned Skills so AI employees deliver consistently. Includes **12 ready-to-use official SOP Skills** (weekly rollups, Excel merge &amp; formula audit, ledger reconciliation, slide decks, GitHub PR review, video editing, and more), plus custom imports via ZIP, GitHub, or Markdown.

[Skills &amp; MCP Guide](https://www.kikoteam.com/en/docs/skills-and-mcp/) · [Full Guide →](docs/guides/employees-and-capabilities.md)

</td>
<td width="50%">
  <a href="https://www.kikoteam.com/en/docs/skills-and-mcp/"><img src="docs/assets/readme/skills.png" alt="Official Skill library with 12 ready-to-use enterprise SOP workflow packages" width="100%" /></a>
</td>
</tr>
<tr>
<td width="50%" valign="middle">

### 35 Official MCP Plugins &amp; Workspace Connect MCP

Connect directly to live business systems instead of copying and pasting. Ships with **33 official MCP business plugins**—covering full **Feishu, WeCom, and DingTalk office suites** (Docs, Spreadsheets/Bitable/SmartSheets/AI Tables, Wiki, Calendar, Meetings &amp; Minutes, To-Dos, and Approvals), GitHub read/write, Tencent Meeting Notes, Fxiaoke CRM, WeChat Official Drafts, Amap, A-share market data, and web search—plus **2 platform-managed multimodal plugins** (Image Gen/Edit, Video Gen), any remote HTTP MCP, and top-bar **Connect MCP** so external agents/harnesses can connect directly to your workspace.

[Plugin Docs](https://www.kikoteam.com/en/docs/skills-and-mcp/) · [Full Guide →](docs/guides/employees-and-capabilities.md)

</td>
<td width="50%">
  <a href="https://www.kikoteam.com/en/docs/skills-and-mcp/"><img src="docs/assets/readme/plugins.png" alt="Official MCP plugin catalog with 33 business plugins spanning Feishu, WeCom, DingTalk, GitHub, CRM, market data, and search" width="100%" /></a>
</td>
</tr>
<tr>
<td width="50%" valign="middle">

### Per-Surface Capability Authorization

Bundle Skills and MCP tools into versioned capability packages and scope each one independently across **DM / Group Chat / Trigger** surfaces. Permissions and account state are re-verified before every turn, and manual package upgrades never disrupt in-flight tasks.

[Security &amp; Governance](https://www.kikoteam.com/en/docs/security-governance/) · [Security Policy →](SECURITY.md)

</td>
<td width="50%">
  <a href="https://www.kikoteam.com/en/docs/security-governance/"><img src="docs/assets/readme/case-capability-packages.png" alt="Per-surface capability package authorization scoped across DM, group chat, and trigger surfaces" width="100%" /></a>
</td>
</tr>
<tr>
<td width="50%" valign="middle">

### Standalone Platform Admin Console, 3 Harnesses &amp; Multi-Model Governance

A dedicated top-level **Platform Admin** console organizes **11 governance modules** (Users, Registration &amp; Invitations, Official Models, Task Sharing &amp; Attachments, Plugin Integrations, Default Plugins, Scheduled Settings, Landing Page, Site Settings, Onboarding Guide, and Developer Mode) to govern multi-protocol model pools, managed model proxies, and credit billing. Choose **Pi, Codex, or Claude Code** per employee based on model protocol; all credentials are encrypted at rest and never echoed by APIs.

[Deployment Guide](docs/deployment.md) · [Online Docs →](https://www.kikoteam.com/en/docs/self-hosted-deployment/)

</td>
<td width="50%">
  <a href="https://www.kikoteam.com/en/docs/self-hosted-deployment/"><img src="docs/assets/readme/admin-console.png" alt="Standalone Platform Admin console with 11 governance modules, official models, credit billing, and global policies" width="100%" /></a>
</td>
</tr>
</table>

**Also in the box:**

- **[Three Built-in Execution Harnesses (Pi / Codex / Claude Code)](agent-engine/docs/builtin-claude-code.md)**: Pick the harness at employee creation while sharing the same KIKO capability authorization and sandbox isolation. With Developer Mode enabled, bind a signed-in local Codex CLI under **Resources → Models → Add model → Local Codex**, or connect OpenAI, Anthropic, DeepSeek, or any compatible API.
- **[Managed `kiko` Platform CLI](backend/cli/README.md)**: Consolidates 29 low-frequency platform actions (schedules, to-dos, trigger results, employee management, cross-group &amp; TaskSpace history, image/video gen, Xiaohongshu draft proposals) behind a Turn-scoped `kiko` CLI so they never bloat model context on every turn.
- **[Cron Schedules &amp; Webhook Triggers](https://www.kikoteam.com/en/docs/automation-triggers/)**: Built-in Cron checks, fixed reminders, and GitHub / GitLab / signed generic Webhooks with strict idempotency so employees react 24/7.
- **[Multi-Employee Task-Card Handoffs](https://www.kikoteam.com/en/docs/human-in-the-loop/)**: Hand off complex work across AI employees through unified **Task Cards**, tracked end-to-end across the Tasks hub (Task Cards / Pending Review) and TaskSpace.
- **[Built-in File &amp; Managed Bash Sandbox](sandbox-runner/builtin-mcp/README.md)**: 11 built-in file and managed Bash tools (`read` / `write` / `edit` / `grep` / `find` / `ls` and `bash_*` with PTY; Codex adds sandbox image viewing &amp; `apply_patch`, Claude Code maps native-style file tools), supporting both local `process` mode and rootless `podman` container isolation ([Execution Modes](sandbox-runner/docs/execution-modes.md)).
- **[Bilingual UI &amp; Public Knowledge Site](docs/rules/i18n.md)**: Full Simplified Chinese / English live switching across the workbench, unified homepage, template marketplace, docs, and blog—every public page ships with a `.md` plain-text mirror and `llms.txt`.
- **[Full Trace Replay &amp; Cloud/Self-Hosted Parity](https://www.kikoteam.com/en/docs/overview/)**: Inspect every tool call, task transition, authorization snapshot, and foreground report; launch instantly on [kikoteam.com](https://www.kikoteam.com/?lang=en) or self-host the complete open-source repository inside your private network.
- **[On the Roadmap](docs/README.md#功能状态)**: Local stdio plugin process hosting and group-chat image &amp; voice understanding.

<details>
<summary>🎬 Expand more live screenshots &amp; end-to-end interactive walkthrough</summary>

<p align="center">
  <img src="docs/assets/demo-overview.gif" alt="KIKO end-to-end workflow preview: pick a template, delegate tasks, run parallel background work while chatting, and download deliverable reports" width="960" />
  <br /><sub><b>End-to-End Interactive Demo</b> (Pick template → Delegate task → Chat while running → Download report)</sub>
</p>

<p align="center">
  <img src="docs/assets/readme/home-auth-modal.png" alt="In-page floating auth modal on the unified homepage preserving guest hire and delegation intent" width="960" />
  <br /><sub><b>In-Page Floating Auth with Intent Preservation</b> (Guests sign in or register inline without leaving the homepage, resuming their Hire/Task action automatically)</sub>
</p>

<p align="center">
  <img src="docs/assets/readme/chat-tasks.png" alt="Foreground chat running alongside 11 parallel background tasks" width="960" />
  <br /><sub><b>Parallel Background Task Orchestration</b> (Run 11 background tasks concurrently in one conversation, steer mid-run, or replay Traces)</sub>
</p>

<p align="center">
  <img src="docs/assets/readme/case-parallel-orders.png" alt="Parallel investigation report and draft reply for urgent ticket ORD-1087 awaiting human approval" width="960" />
  <br /><sub><b>Task-Card Verification &amp; Approval Guardrails</b> (Generates ready-to-send replies and case reports while staying strictly read-only before approval)</sub>
</p>

<p align="center">
  <img src="docs/assets/readme/chat-workbench.png" alt="Chat-while-working workbench invoking video generation alongside the shared project file tree" width="960" />
  <br /><sub><b>Chat-While-Working &amp; Shared Project Directory</b> (Iterate in foreground chat while rendering video assets directly into the shared project folder)</sub>
</p>

</details>

---

## Supported Models, Channels & Ecosystem

Works with major LLM protocols, three built-in execution harnesses, full Feishu/WeCom/DingTalk office suites, and remote MCP tools—**if it speaks OpenAI, Anthropic, or HTTP MCP, it runs in KIKO**.

**Models & Execution Harnesses**

<p>
  <kbd>Pi Runtime</kbd> &nbsp;
  <kbd>Codex (Local Subscription &amp; Built-in API)</kbd> &nbsp;
  <kbd>Claude Code (Built-in Harness)</kbd> &nbsp;
  <kbd>OpenAI Responses</kbd> &nbsp;
  <kbd>OpenAI Chat Completions</kbd> &nbsp;
  <kbd>Anthropic Messages (Claude)</kbd> &nbsp;
  <kbd>DeepSeek</kbd> &nbsp;
  <kbd>+ any compatible gateway</kbd>
</p>

**Workplace IM, External Access & Triggers**

<p>
  <kbd>Unified 3D Homepage &amp; Full-Screen Workbench</kbd> &nbsp;
  <kbd>Workspace Connect MCP</kbd> &nbsp;
  <kbd>Feishu / Lark (WebSocket + Bot CLI)</kbd> &nbsp;
  <kbd>DingTalk (Stream + Hosted MCP)</kbd> &nbsp;
  <kbd>WeCom Bot (+ Official CLI)</kbd> &nbsp;
  <kbd>Cron Schedules</kbd> &nbsp;
  <kbd>GitHub / GitLab / Signed Generic Webhook</kbd>
</p>

**Built-in Official MCP Plugins & Skills (35 Plugins + 12 Skills)**

<p>
  <kbd>Feishu (Docs / Workbooks / Wiki / Minutes / Meetings / Tasks / Approvals / Calendar)</kbd> &nbsp;
  <kbd>WeCom (Docs / Workbooks / SmartPages / Meetings / Tasks / Calendar)</kbd> &nbsp;
  <kbd>DingTalk (Docs / Sheets / AI Tables / Calendar / Wiki / Minutes / To-Dos / Approvals / Meetings)</kbd> &nbsp;
  <kbd>GitHub (Read/Write &amp; Guarded Push)</kbd> &nbsp;
  <kbd>Tencent Meeting Notes</kbd> &nbsp;
  <kbd>Fxiaoke CRM</kbd> &nbsp;
  <kbd>WeChat Official Drafts</kbd> &nbsp;
  <kbd>Tavily / Exa / Zhipu Search</kbd> &nbsp;
  <kbd>Amap</kbd> &nbsp;
  <kbd>A-Share Market Data</kbd> &nbsp;
  <kbd>Image Gen/Edit &amp; Video Gen</kbd> &nbsp;
  <kbd>12 Official SOP Skills</kbd> &nbsp;
  <kbd>+ any remote HTTP MCP</kbd>
</p>

---

## Quick Start

### Hosted Cloud — Zero Setup

- **[Open kikoteam.com](https://www.kikoteam.com/?lang=en)** — Explore the 12 orbiting 3D AI employees, 3 interactive Live Demo Theater scenarios, and curated role templates directly in your browser with isolated workspace data.
- **[Angel Enterprise Co-Creation Program](https://www.kikoteam.com/en/angel/)** — Hands-on 3–6 month onboarding for 5–30 person teams deploying AI employees into Feishu, DingTalk, or WeCom.

### Self-Hosted — macOS & Linux

Ensure **Docker Engine + Docker Compose v2** is installed and port `18080` is free (no need to install Go, Node.js, Python, or PostgreSQL on the host; if Docker is missing, `./start.sh` guides you through official installation):

```bash
git clone https://github.com/unrealm-ai/kikoteam.git
cd kikoteam
./start.sh
```

By default, `./start.sh` pulls the newest complete, verified multi-arch (`amd64` / `arm64`) image set from GHCR without building locally. A failed build does not advance the pointer. For private images, run `docker login ghcr.io` first. With no accessible complete release, a fresh install stops rather than mixing independent `latest` tags.

On an empty database, `./start.sh` creates the first workspace and the `kiko@localhost` administrator, then opens a one-time login link. On a default loopback installation the initial password is `kiko` for local use only. A configured external origin instead gets a randomly generated password saved in an installer-only file. Existing accounts are preserved.

Use `./start.sh --host` for a server: it does not create an account or sign anyone in. Register the first administrator manually (passwords are required across all registration flows). Developer Mode is off by default on a fresh host database. Server mode listens on all IPv4 interfaces at port `18080` and defaults to Podman. Local mode listens on loopback and defaults to the process sandbox. Direct IP access does not require an origin setting. Platform Admin provides one public address for task links and plugin OAuth.

The default server sandbox requires a Linux Docker host that can run nested rootless Podman. No separate host Podman install is required. Existing installations keep their sandbox setting in `.env`. If the existing assets directory belongs to root, keep `KIKO_SANDBOX_MODE=process` until the assets directory is migrated. The launcher does not change ownership of an existing directory.

Existing accounts are untouched. There is no first-run Codex popup. Each workspace has a KIKO Assistant. An unbound assistant uses the available platform default first, otherwise the first available workspace model; an existing binding is preserved.

#### Connect Local Codex Subscription (macOS & Linux)

A local installation can reuse the host machine’s signed-in Codex (ChatGPT) subscription without an API key or platform model credits (available for workspace models only; if you are on a remote server or using an API key, add an `OpenAI Responses` model under the **Model API Key** tab and select the `Codex` engine when creating an employee):

1. **Prepare the host Codex CLI and sign-in**:
   - Install a Codex CLI version that supports the managed App Server protocol:
     ```bash
     npm install -g @openai/codex@latest
     ```
     On macOS, KIKO can also discover the CLI bundled with a recent `ChatGPT.app`. When multiple copies exist, the launcher automatically skips outdated binaries that lack `--strict-config` / `--ws-auth`. On Linux hosts, `iproute2` and `lsof` are also required.
   - Sign in once in your host terminal if not already signed in (KIKO safely reuses the host file-based login at `~/.codex/auth.json`, mode `600`, without copying credentials into containers or the database):
     ```bash
     codex login
     ```
2. **Confirm Developer Mode is enabled**: enabled by default on a fresh local install (`./start.sh`), and disabled by default on server mode (`./start.sh --host`). You can toggle it under **Platform Admin → Developer Mode**.
3. **Discover and save a Local Codex model**: open **Resources → Models → + Add Model Configuration** and switch to the **Local Codex** tab. KIKO starts the managed host App Server on demand and loads your signed-in account’s model catalog. Pick a model (and optional default reasoning effort) and save.
4. **Assign to an AI employee**: select the saved local Codex model when creating or editing an employee (the execution engine is locked to `Codex`).

> **Troubleshooting**: if the dialog reports a missing CLI, outdated/incompatible CLI, missing sign-in, or non-shareable credential storage, run the shown command on the host and click **Check again** (no Docker restart needed). For detailed host diagnostics, run `./start.sh codex start` or inspect `~/.kiko-codex/checkouts/<hash>/last-auto-start.log`.

<details>
<summary>Common management commands (<code>./start.sh</code>)</summary>

| Command | Description |
| --- | --- |
| `./start.sh` / `./start.sh up` | Pull and start the latest complete release |
| `./start.sh --version v1.2.3` | Select an exact published version or full Git SHA |
| `./start.sh --host` | Start in server mode without creating an account |
| `./start.sh up --build` | Explicitly build the local checkout for development |
| `./start.sh status` | Show container status and health checks |
| `./start.sh logs` | Show this project’s container exit codes, OOM state, restart counts, current error categories, recent stop events, and service logs |
| `./start.sh down` | Stop containers (preserves database volume and `~/.kiko` workspace directory) |

</details>

> See the full walkthrough and troubleshooting notes in the **[5-Minute Quickstart](docs/getting-started.md)**. For production multi-replica `backend`, active-standby `event-hub`, Nginx internal route protection, and the full environment variable reference, see the **[Deployment &amp; Environment Guide](docs/deployment.md)**.

### Container Images

On every push to `main` or `vX.Y.Z` release tag, [GitHub Actions](.github/workflows/images.yml) builds, verifies, and publishes the following multi-arch (`linux/amd64` + `linux/arm64`) images to GHCR:

| GHCR Image | Contents |
| --- | --- |
| `ghcr.io/unrealm-ai/kikoteam/backend` | Backend service and bundled Web frontend static assets (including unified homepage &amp; bilingual SSG public site) |
| `ghcr.io/unrealm-ai/kikoteam/event-hub` | Event Hub service and embedded PostgreSQL migrations |
| `ghcr.io/unrealm-ai/kikoteam/agent-engine` | Agent Engine, Pi / Codex / Claude Code runtimes, managed `kiko` CLI, built-in rootless Podman, Sandbox Runner, and builtin-mcp |
| `ghcr.io/unrealm-ai/kikoteam/sandbox` | Standalone Sandbox Runner and builtin-mcp image for Podman mode |
| `ghcr.io/unrealm-ai/kikoteam/xhs-runtime` | Optional Xiaohongshu runtime image (started on demand when binding or using an account) |

```bash
docker pull ghcr.io/unrealm-ai/kikoteam/backend:latest
```

<details>
<summary>Image tagging &amp; release policy</summary>

- After verification passes, images are published under both the full SHA and 7-character short SHA; `main` HEAD also updates `latest` and `backend:verified-deploy`.
- For pinned releases, push a Git tag (e.g. `v1.2.3`) on a commit merged into `main` to publish immutable versioned images.
- `./start.sh` prefers published images for the Docker host architecture; see the [Tagged Multi-Arch Release Spec](docs/spec/tagged-multiarch-release.md).

</details>

> [!IMPORTANT]
> **Sandbox &amp; Security Notice**: Local default `process` mode runs tools under the Engine OS account. Use `./start.sh --host` or set `KIKO_SANDBOX_MODE=podman` and restart the Engine to run tools for new and existing sessions inside per-Environment rootless containers. See **[Execution Modes](sandbox-runner/docs/execution-modes.md)** and **[SECURITY.md](SECURITY.md)** for setup and isolation boundaries.

---

## Architecture & Developing

- **Tech Stack**: Vue 3.5 + TypeScript + Naive UI (bilingual i18n &amp; static SSG site) · Go 1.26+ · Pi (`pi --mode rpc`), Codex &amp; Claude Code runtimes + Node.js 24+ · managed `kiko` CLI · PostgreSQL 16+ (automatic Goose migrations &amp; Advisory Lock leader election) · Local / S3-compatible storage.

### Component Map

| Component | Stack &amp; Form | Responsibility |
| --- | --- | --- |
| [web](web/README.md) | Vue 3 + TypeScript, bundled with `backend` | Unified 3D homepage, full-screen workbench, template marketplace, task-card &amp; approval hub, resource library, and standalone Platform Admin console |
| [backend](backend/README.md) | Go, sole public entry point (multi-replica) | Accounts &amp; RBAC, resources &amp; capability packs, Workspace MCP, engine scheduling, session routing, internal MCP, and [managed `kiko` CLI](backend/cli/README.md) |
| [event-hub](event-hub/README.md) | Go, global single-active via PostgreSQL Advisory Lock | Automatic DB migrations, Feishu/DingTalk/WeCom long connections, scheduled triggers, and result delivery |
| [agent-engine](agent-engine/README.md) | Go, multi-instance | Supervises per-session Pi / Codex / Claude Code runtime processes, assembles Skills/MCP, and manages native history |
| [sandbox-runner](sandbox-runner/README.md) | Go + TypeScript [builtin-mcp](sandbox-runner/builtin-mcp/README.md) | Manages session workspace directories and tool subprocesses (`process` / rootless `podman`), exposing file, managed Bash, and `kiko` CLI loopback proxy tools |

<details>
<summary>View system architecture diagram</summary>

![KIKO platform architecture diagram](docs/architecture/assets/architecture-sketch-v5.png)

More architecture references: [Architecture Overview](docs/architecture/README.md) · [Domain Model](docs/architecture/domain-model.md) · [Conversation Lifecycle](docs/architecture/conversation-lifecycle.md).

</details>

Want to contribute or run natively from source? See **[CONTRIBUTING.md](CONTRIBUTING.md)** and the **[Minimal Agent Runtime Guide](docs/operations/minimal-agent-runtime.md)** (supports native multi-process debugging via `tools/runtime.py` and `make lint` / `make check` verification). When collaborating with AI coding agents, point them to [AGENTS.md](AGENTS.md) and [AI_RULES.md](AI_RULES.md).

---

## Community & Support

- **Website &amp; Templates**: Launch KIKO Cloud at **[kikoteam.com](https://www.kikoteam.com/?lang=en)** ([About KIKO](https://www.kikoteam.com/en/)), browse the **[AI Employee Templates](https://www.kikoteam.com/en/templates/)**, or explore the **[Angel Enterprise Co-Creation Program](https://www.kikoteam.com/en/angel/)**.
- **Docs &amp; Blog**: Read the **[Online Docs](https://www.kikoteam.com/en/docs/)**, **[Official Blog](https://www.kikoteam.com/en/blog/)**, or repository **[Docs Index](docs/README.md)** ([Design &amp; Development Index](docs/design-index.md)).
- **User Group &amp; Contact**: Scan the QR code below with WeChat or WeCom to join **KikoTeam Official User Group 1** (self-hosted deployments can customize the WeChat group QR code, contact emails, phone, ICP/public security filings, and company details under **Platform Admin → Site Settings**).
- **Feedback &amp; Ideas**: Found a bug or missing something? Open a thread on **[GitHub Issues](https://github.com/unrealm-ai/kikoteam/issues)**.
- **Conduct &amp; Security**: Please read our **[Code of Conduct](CODE_OF_CONDUCT.md)** before contributing and **[SECURITY.md](SECURITY.md)** for the security model and disclosure process.
- **Show Support**: **[Star](https://github.com/unrealm-ai/kikoteam)** this repository to follow along with new releases.

<details>
<summary>📱 View KikoTeam Official User Group QR Code</summary>

<p align="center">
  <img src="web/public/brand/community-group-qr.jpg" alt="KikoTeam Official User Group 1 (Scan with WeChat or WeCom)" width="280" />
</p>

</details>

<a href="https://github.com/unrealm-ai/kikoteam/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=unrealm-ai/kikoteam" alt="KIKO Contributors" />
</a>

<p align="center">
  <a href="https://star-history.com/#unrealm-ai/kikoteam&Date">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=unrealm-ai/kikoteam&type=Date&theme=dark" />
      <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=unrealm-ai/kikoteam&type=Date" />
      <img alt="Star History Chart" src="https://api.star-history.com/svg?repos=unrealm-ai/kikoteam&type=Date" width="880" />
    </picture>
  </a>
</p>

## License

This project is released under the **[KIKO Open Source License (Apache License 2.0 with Additional Commercial Conditions)](LICENSE)**. Personal learning and research, internal enterprise self-hosting, and private deployment for a single customer’s internal use are permitted. Operating this project or its derivative works as a multi-tenant SaaS / managed cloud offering, or removing/altering `KIKO` (`KikoTeam`) branding and copyright notices, is prohibited without written authorization. See [NOTICE](NOTICE) for third-party attributions.

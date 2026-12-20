<h1 align="center">
  <a href="https://www.kikoteam.com/"><img src="web/public/brand/mark.svg" alt="KIKO" height="40" valign="middle" /></a>&nbsp; KIKO · KikoTeam
</h1>

<p align="center">
  开源自托管的企业级 AI 员工平台，云端沙箱harness执行，主动推进长周期任务，一键接入企业ERP, CRM,IM等系统。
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
  <b>简体中文</b> · <a href="README_EN.md">English</a>
</p>

<p align="center">
  <a href="https://www.kikoteam.com/">在线体验</a> ·
  <a href="#快速开始">快速开始</a> ·
  <a href="https://www.kikoteam.com/templates/">员工模板</a> ·
  <a href="https://www.kikoteam.com/docs/">在线文档</a> ·
  <a href="docs/deployment.md">部署指南</a> ·
  <a href="https://github.com/unrealm-ai/kikoteam/issues">Issues</a>
</p>

<p align="center">
  <img src="docs/assets/readme/preview-carousel.gif" alt="KikoTeam 界面预览：首页派活、全屏工作台、员工模板市场与办公插件" width="960" />
</p>

## 为什么做这个项目

团队把 AI 真正用到日常业务里，通常会撞上三堵墙：

1. 本地 Agent 绑在个人办公电脑上，合盖就断，既没法 7×24 小时在岗，也做不到企业级环境隔离。
2. 跨天、多人参与、多系统交互的长周期工作，靠单线程对话人工盯着催，人的注意力很快被扯碎。
3. 真要把 ERP、CRM、IM 这些业务系统接进去，工具权限一刀切风险太大，团队不敢放手用。

KikoTeam 把岗位职责、工作方法（版本化 Skill）和业务接口（MCP）装进运行在云端沙箱里的 AI 员工，支持 Pi、Codex、Claude Code、Antigravity、WorkBuddy 等多种主流 Harness，直接放进 Web 与飞书、钉钉、企业微信里持续推进任务。

## 核心能力

<table>
<tr>
<td width="48%" valign="middle">

### 云端沙箱 Harness：环境隔离、7×24 小时在岗

AI 员工运行在独立的云端或自托管沙箱环境中，无须接入个人办公电脑，不占用本机资源，也不会因合盖断网而中断。服务器模式（`./start.sh --host`）默认按环境启用 rootless Podman 容器隔离，配合 Cron 定时巡检、Webhook 触发与 IM 长连接实现 7×24 小时在岗。每个会话自带持久项目目录，交付产物随时在线预览、下载或只读分享。

[核心概念](https://www.kikoteam.com/docs/core-concepts/) · [执行模式与隔离](sandbox-runner/docs/execution-modes.md)

</td>
<td width="52%">
  <a href="https://www.kikoteam.com/docs/core-concepts/"><img src="docs/assets/readme/chat-workbench-fullscreen.png" alt="云端沙箱工作台：前台对话、后台并行任务与持久项目目录" width="100%" /></a>
</td>
</tr>
<tr>
<td width="48%" valign="middle">

### 支持多种主流 Harness

不绑死单一执行引擎。平台原生内置 **Pi、Codex（支持本地复用已有订阅）与 Claude Code**，同时通过工作区接入 MCP 与开放架构支持 **Antigravity、WorkBuddy** 等主流 Harness 协同工作。底层兼容 OpenAI Responses、OpenAI Chat Completions、Anthropic Messages（Claude）、DeepSeek 及任意兼容模型网关，统一共用同一套能力包授权与沙箱机制。

[内置引擎说明](agent-engine/docs/builtin-claude-code.md) · [Skill 与 MCP 指南](https://www.kikoteam.com/docs/skills-and-mcp/)

</td>
<td width="52%">
  <a href="https://www.kikoteam.com/docs/skills-and-mcp/"><img src="docs/assets/readme/plugins.png" alt="开放 MCP 与多 Harness 生态：覆盖办公套件、GitHub、CRM、ERP 与搜索" width="100%" /></a>
</td>
</tr>
<tr>
<td width="48%" valign="middle">

### 主动推进长周期工作任务

通过**任务卡交接与推进**能力，把跨天、多人参与、多系统交互的长周期工作拆成可追踪的后台并行任务，前台照常沟通、随时插话纠偏，为人的注意力减负。遇到改单据、发外部消息、执行变更等关键节点时主动暂停并发起人工确认，批准前只查数据不动业务系统，批完沿原上下文接着跑。首页内置 3 个交互样例，不用注册就能直接点着试。

[人机协同与交接](https://www.kikoteam.com/docs/human-in-the-loop/) · [渠道与协同指南](docs/guides/channels-and-collaboration.md)

</td>
<td width="52%">
  <a href="https://www.kikoteam.com/docs/human-in-the-loop/"><img src="docs/assets/readme/mission-theater.png" alt="长周期任务并行推进与关键节点人工确认卡片" width="100%" /></a>
</td>
</tr>
<tr>
<td width="48%" valign="middle">

### 内置丰富的行业解决方案，开箱即用

沉淀覆盖经营分析、内容运营、客户跟进、研发交付、电商运营等高频场景的岗位模板与 12 个版本化 SOP Skill（周报汇总、Excel 合并与校验、账表对账、PPT 制作、PR 评审等），选好即复制上岗，也可对话式建岗或导入自定义 Skill。同时预置 30+ 办公与业务 MCP 插件，一键接入飞书 / 钉钉 / 企业微信全套接口以及 ERP、CRM、GitHub、腾讯会议、联网搜索等企业系统，并支持接入任意远程 HTTP MCP。

[浏览员工模板](https://www.kikoteam.com/templates/) · [能力配置文档](docs/guides/employees-and-capabilities.md)

</td>
<td width="52%">
  <a href="https://www.kikoteam.com/templates/"><img src="docs/assets/readme/market.png" alt="行业解决方案与 AI 员工市场：按行业、能力、协作方式与工具筛选" width="100%" /></a>
</td>
</tr>
<tr>
<td width="48%" valign="middle">

### 按场景拆权限，管住工具边界

把 Skill 和业务 MCP 组成版本化能力包后，可按「私聊 / 群聊 / 触发器」三个场景分别限定可用范围，每轮执行前实时复核权限与账号状态，手动升级版本也不会打断正在运行的任务。模型 Key 与插件凭据加密落库、接口永不回显，配合全流程 Trace 回放，让企业敢把真实系统权限交给 AI 员工。

[安全与治理](https://www.kikoteam.com/docs/security-governance/) · [安全说明](SECURITY.md)

</td>
<td width="52%">
  <a href="https://www.kikoteam.com/docs/security-governance/"><img src="docs/assets/readme/case-capability-packages.png" alt="能力包按私聊、群聊、触发器分场景授权配置" width="100%" /></a>
</td>
</tr>
</table>

**其他实用能力：**

- **飞书 / 钉钉 / 企业微信主动长连接（[IM 渠道文档](https://www.kikoteam.com/docs/im-channels/)）**：走 WebSocket / Stream 主动出站，内网部署无需暴露公网入站端口，支持私聊、工作群 `@` 派活、通讯录同步与可控跨群历史共享。
- **不撑爆上下文的受管 [`kiko` CLI](backend/cli/README.md)**：将定时、待办、触发器结果、员工配置、跨群历史等低频平台操作收口到按轮鉴权的 CLI 中，不占用每轮模型工具上下文。
- **Cron 定时与 Webhook 自动触发（[自动触发](https://www.kikoteam.com/docs/automation-triggers/)）**：内置定时巡检、固定提醒与 GitHub / GitLab / 通用签名 Webhook 事件触发，严格幂等去重。
- **全站中英双语**：工作台、首页、模板市场、文档与博客均支持中英文实时切换，并同步提供 `.md` 镜像与 `llms.txt`。

<details>
<summary>展开查看更多界面截图与端到端交互动图</summary>

<p align="center">
  <img src="docs/assets/demo-overview.gif" alt="端到端使用流程：选模板、派任务、边聊边做、下载交付报告" width="960" />
  <br /><sub>端到端流程（选模板 → 派活 → 后台并行执行 → 下载交付报告）</sub>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/readme/home-orbit-dark.png" />
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/readme/home-orbit-light.png" />
    <img src="docs/assets/readme/home-orbit-light.png" alt="KikoTeam 首页与中心派活框（支持亮暗主题与中英切换）" width="960" />
  </picture>
  <br /><sub>首页派活与员工阵列（支持亮色 / 暗色主题与中英切换）</sub>
</p>

<table>
  <tr>
    <td align="center"><img src="docs/assets/readme/im-channels.png" alt="飞书、企业微信、钉钉主动长连接配置与群策略" /><br /><sub>企业 IM 主动长连接接入与群策略</sub></td>
    <td align="center"><img src="docs/assets/readme/skills.png" alt="版本化 Skill 技能库" /><br /><sub>官方 Skill 技能库（12 个现成 SOP）</sub></td>
  </tr>
  <tr>
    <td align="center"><img src="docs/assets/readme/task-artifacts.png" alt="后台任务产物在线预览与下载" /><br /><sub>项目文件与产物在线预览 / 下载</sub></td>
    <td align="center"><img src="docs/assets/readme/admin-console.png" alt="平台管理后台：模型池、积分与全局配置" /><br /><sub>平台管理后台（用户、模型池、集成与全局策略）</sub></td>
  </tr>
</table>

<p align="center">
  <img src="docs/assets/readme/chat-tasks.png" alt="单会话同时推进多条后台任务" width="960" />
  <br /><sub>单会话并行推进多条后台任务与 Trace 回放</sub>
</p>

</details>

---

## 快速开始

### 方式一：直接在线体验（零部署）

打开 **[kikoteam.com](https://www.kikoteam.com/)** 即可使用。首页提供 3 个交互样例，不用注册也能直接体验并行核查与人工确认流程。

### 方式二：本地启动（macOS / Linux）

准备好 **Docker Engine + Docker Compose v2** 和空闲的 `18080` 端口（宿主机无需安装 Go、Node.js 或 PostgreSQL；没装 Docker 时 `./start.sh` 会给出官方安装引导）：

```bash
git clone https://github.com/unrealm-ai/kikoteam.git
cd kikoteam
./start.sh
```

脚本会直接从 GHCR 拉取最新一套验收通过的 `amd64` / `arm64` 镜像（不在本机编译）、自动迁移数据库。如果是全新本地空库，会自动创建管理员账号（`kiko@localhost`，本地回环初始密码 `kiko`）和第一个工作区，并打开一次性登录链接。

### 复用本机 Codex 订阅（免配 API Key）

本地跑起来之后，如果你本机已经登录了 Codex（ChatGPT）订阅，可以直接复用，不用额外配 API Key：

1. **安装或升级宿主机的 Codex CLI 并登录**（macOS 也可直接复用最新版 `ChatGPT.app` 内置 CLI；Linux 还需安装 `iproute2` 和 `lsof`）：
   ```bash
   npm install -g @openai/codex@latest
   codex login
   ```
   > KIKO 只会在宿主机按需复用 `~/.codex/auth.json`（权限须为 `600`），不会把凭据复制进容器或写入数据库。
2. **确认开发者模式已开**：全新本地安装（`./start.sh`）默认开启；服务器模式默认关闭，可在「平台管理 → 开发者模式」里打开。
3. **添加本地 Codex 模型**：在工作台进入「资源库 → 模型 → + 添加模型配置」，切到「本地 Codex」页签，勾选可用模型保存即可。
4. **绑定到 AI 员工**：新建或编辑员工时选中该模型（执行引擎会自动锁定为 `Codex`）。

> 需要用 API Key 跑 Codex、Claude 或 DeepSeek？在「模型 API Key」页签直接配置即可。遇到检测报错时，按页面提示安装或登录后点「重新检测」（无需重启容器），也可在宿主机跑 `./start.sh codex start` 或看 `~/.kiko-codex/checkouts/<hash>/last-auto-start.log` 排查。

### 服务器部署与常用命令

对外服务器请使用服务器模式启动：

```bash
./start.sh --host
```

服务器模式不自动创建管理员账号（由首个访问者自行注册并设密码），默认监听 `18080`、关闭开发者模式，并在支持嵌套 rootless Podman 的 Linux Docker 宿主机上自动启用 **Podman 容器沙箱隔离**（宿主机无需另装 Podman）。

<details>
<summary>常用 <code>./start.sh</code> 命令、部署细节与 GHCR 镜像清单</summary>

| 命令 | 说明 |
| --- | --- |
| `./start.sh` / `./start.sh up` | 拉取最新验收通过的完整镜像批次并启动 |
| `./start.sh --version v1.2.3` | 启动指定标签版本（也支持完整 Git SHA） |
| `./start.sh --host` | 服务器模式启动（不自动建号，默认 Podman 沙箱） |
| `./start.sh up --build` | 开发时从当前本地源码构建镜像 |
| `./start.sh status` | 查看各容器运行与健康检查状态 |
| `./start.sh logs` | 查看容器退出码、OOM、重启次数、错误分类与服务日志 |
| `./start.sh down` | 停止容器（保留数据库卷与 `~/.kiko` 数据目录） |

**部署说明：**
- 私有镜像需先执行 `docker login ghcr.io`；若无法拉取完整发布批次，脚本会直接报错，不会混用不同步的 `latest` 标签。
- 若旧安装资产目录归 `root` 所有，先保留 `.env` 中的 `KIKO_SANDBOX_MODE=process`，迁移目录归属后再切回 Podman。
- 多副本 `backend`、主备 `event-hub`、Nginx 内部路由屏蔽规则与全量环境变量见 **[部署指南](docs/deployment.md)**；详细上手与排错见 **[5 分钟快速上手](docs/getting-started.md)**。

**GHCR 双架构镜像（`linux/amd64` + `linux/arm64`）：**

| 镜像 | 内容 |
| --- | --- |
| `ghcr.io/unrealm-ai/kikoteam/backend` | Backend 服务与 Web 前端静态资源 |
| `ghcr.io/unrealm-ai/kikoteam/event-hub` | Event Hub 服务与内嵌 PostgreSQL 迁移 |
| `ghcr.io/unrealm-ai/kikoteam/agent-engine` | Agent Engine、Pi / Codex / Claude Code 运行时、`kiko` CLI、rootless Podman 与 Sandbox Runner |
| `ghcr.io/unrealm-ai/kikoteam/sandbox` | Podman 模式专用的独立 Sandbox Runner 与 builtin-mcp 镜像 |
| `ghcr.io/unrealm-ai/kikoteam/xhs-runtime` | 可选小红书运行时镜像（按需拉起） |

版本标签与发布规范见 [docs/spec/tagged-multiarch-release.md](docs/spec/tagged-multiarch-release.md)。

</details>

> [!IMPORTANT]
> **安全边界提示**：本地默认的 `process` 模式会以 Engine 进程账号执行工具；面向多人或公网部署请使用 `./start.sh --host` 或配置 `KIKO_SANDBOX_MODE=podman` 启用容器隔离，并先阅读 **[执行模式](sandbox-runner/docs/execution-modes.md)** 与 **[SECURITY.md](SECURITY.md)**。

---

## 架构与本地开发

- **技术栈**：Go 1.26+ · Vue 3.5 + TypeScript + Naive UI · Pi (`pi --mode rpc`) / Codex / Claude Code + Node.js 24+ · PostgreSQL 16+（Goose 迁移 & Advisory Lock 选主）· 本地存储 / S3 兼容对象存储。

| 组件 | 技术与形态 | 职责 |
| --- | --- | --- |
| [web](web/README.md) | Vue 3 + TypeScript，随 `backend` 发布 | 工作台、首页、模板市场、任务卡与审批中心、资源库与管理后台 |
| [backend](backend/README.md) | Go，公网唯一入口（可多副本） | 账号与权限、资源与能力包、工作区 MCP、Engine 调度、Session 路由与 [`kiko` CLI](backend/cli/README.md) |
| [event-hub](event-hub/README.md) | Go，PostgreSQL Advisory Lock 单活 | 数据库迁移、飞书/钉钉/企微长连接、定时触发与结果投递 |
| [agent-engine](agent-engine/README.md) | Go，可多实例 | 托管活跃会话的 Pi / Codex / Claude Code 进程、装配 Skill/MCP 与历史 |
| [sandbox-runner](sandbox-runner/README.md) | Go + TypeScript [builtin-mcp](sandbox-runner/builtin-mcp/README.md) | 管理会话工作目录与工具进程（`process` / rootless `podman`），提供文件、受管 Bash 与 CLI 代理 |

<details>
<summary>查看系统架构图</summary>

![KikoTeam 架构图](docs/architecture/assets/architecture-sketch-v5.png)

更多设计文档：[整体架构速览](docs/architecture/README.md) · [领域模型](docs/architecture/domain-model.md) · [会话生命周期](docs/architecture/conversation-lifecycle.md) · [功能状态与路线图](docs/README.md#功能状态)

</details>

源码联调（`tools/runtime.py`）与 `make lint` / `make check` 说明见 **[CONTRIBUTING.md](CONTRIBUTING.md)** 和 **[最小会话底座运行说明](docs/operations/minimal-agent-runtime.md)**。如果使用 AI 编程助手参与开发，可以直接把上下文指向 [AGENTS.md](AGENTS.md) 与 [AI_RULES.md](AI_RULES.md)。

---

## 社区与支持

- **文档与站点**：[kikoteam.com](https://www.kikoteam.com/) · [在线文档](https://www.kikoteam.com/docs/) · [官方博客](https://www.kikoteam.com/blog/) · [仓库文档索引](docs/README.md) · [天使企业共创计划](https://www.kikoteam.com/angel/)
- **问题反馈**：Bug 报告和功能建议欢迎直接提 **[GitHub Issues](https://github.com/unrealm-ai/kikoteam/issues)**。
- **用户交流群**：微信或企业微信扫码加入「KikoTeam 官方用户群1」交流部署与使用经验（自托管版本可在后台「站点配置」替换成自己的群码与联系方式）。

<details>
<summary>展开查看官方用户群二维码</summary>

<p align="center">
  <img src="web/public/brand/community-group-qr.jpg" alt="KikoTeam 官方用户群1（微信/企业微信扫码加入）" width="260" />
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

## 开源协议

本项目基于 **[KIKO Open Source License（Apache License 2.0 附加商业限制条款）](LICENSE)** 发布：个人学习研究、企业内部自托管、以及为单一客户内部自用提供私有化部署均免费许可；未经书面授权，禁止将本项目或其衍生版本作为多租户 SaaS / 托管云对外商业运营，且禁止移除或篡改 `KIKO`（`KikoTeam`）品牌标识与版权声明。第三方许可见 [NOTICE](NOTICE)。

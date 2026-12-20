<h1 align="center">
  <a href="https://www.kikoteam.com/"><img src="web/public/brand/mark.svg" alt="KIKO" height="44" valign="middle" /></a>&nbsp; KIKO · KikoTeam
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
  <sub><b>简体中文</b> · <a href="README_EN.md">English</a></sub>
</p>

<h2 align="center">把岗位职责，配成团队的 AI 员工。</h2>

<p align="center">
  开源、可自托管。内置 <b>Pi、Codex（含本机订阅）与 Claude Code</b> 三大执行引擎，自由接入任意大模型 API，把岗位规范、版本化 Skill 与 35 个官方办公/业务插件装进专属 AI 员工。在 Web、飞书、钉钉或企业微信里直接派活——后台并行推进，做完主动回报，关键操作先问你拍板。
</p>

<h3 align="center">
  <a href="https://www.kikoteam.com/"><ins>在线体验 kikoteam.com</ins></a> &nbsp;·&nbsp;
  <a href="#快速开始"><ins>本地一键启动</ins></a> &nbsp;·&nbsp;
  <a href="https://www.kikoteam.com/templates/"><ins>浏览员工模板 →</ins></a> &nbsp;·&nbsp;
  <a href="https://www.kikoteam.com/about/"><ins>产品介绍</ins></a>
</h3>

<p align="center">
  <img src="docs/assets/readme/preview-carousel.gif" alt="KIKO 全新界面预览：统一 3D 悬浮 AI 员工首页、全屏弹出工作台、三维筛选员工市场、33+ 官方办公 MCP 插件生态" width="960" />
</p>

## 核心特性

<table>
<tr>
<td width="50%" valign="middle">

### 统一 3D 首页：一键招聘、直接派活

主域名 `/` 升级为访客与成员共用的沉浸式首页：12 位 3D 动效 AI 员工三层景深环绕核心派活区，点「**招聘我**」即刻上岗，或在中心对话框输入需求自动匹配岗位。支持**亮色 / 暗色主题**与**中英双语**实时切换；访客发起派活或招聘时在**页内悬浮弹窗**完成登录/注册并保留当前意图无缝续接。

[打开统一首页](https://www.kikoteam.com/) · [产品介绍 →](https://www.kikoteam.com/about/)

</td>
<td width="50%">
  <a href="https://www.kikoteam.com/">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="docs/assets/readme/home-orbit-dark.png" />
      <source media="(prefers-color-scheme: light)" srcset="docs/assets/readme/home-orbit-light.png" />
      <img src="docs/assets/readme/home-orbit-light.png" alt="KIKO 统一 3D 首页：12 位悬浮 AI 员工阵列、中心派活框、亮暗主题与双语切换" width="100%" />
    </picture>
  </a>
</td>
</tr>
<tr>
<td width="50%" valign="middle">

### 边聊边做，全屏工作台与多任务并行

前台主对话随时澄清需求，文件分析、资料检索与多步执行自动转入后台并行推进。支持一键**弹出全屏工作台**（`Esc` 退出）获得无干扰的高对比度协作视图，右侧同屏切换「**项目文件**」与「**会话任务**」（任务概览 / 执行实况 / 执行计划）；运行期间照常聊天，可随时追加要求（`steer` 即时引导或排队）、中止或回放完整 Trace。

[核心概念](https://www.kikoteam.com/docs/core-concepts/) · [快速上手 →](https://www.kikoteam.com/docs/quickstart/)

</td>
<td width="50%">
  <a href="https://www.kikoteam.com/docs/core-concepts/"><img src="docs/assets/readme/chat-workbench-fullscreen.png" alt="全屏弹出工作台：左侧协作会话与工作区 MCP 对话、中间前台沟通、右侧实时任务概览与项目文件" width="100%" /></a>
</td>
</tr>
<tr>
<td width="50%" valign="middle">

### 先拍板再动作，首页剧场零门槛体验

关键节点主动暂停，在「**待我拍板 / 待我确认**」向指定成员发起人工确认。首页内置**交互式「拍板剧场」**（急件客诉双单并行、会后追责主动找人、凌晨告警自主排障），无需注册即可亲手拍板体验：在你授权前**只查数据、不动单据、不代发消息**，批准后沿原上下文续跑。

[待人工确认](https://www.kikoteam.com/docs/human-in-the-loop/) · [渠道与协同指南 →](docs/guides/channels-and-collaboration.md)

</td>
<td width="50%">
  <a href="https://www.kikoteam.com/docs/human-in-the-loop/"><img src="docs/assets/readme/mission-theater.png" alt="首页交互式拍板剧场：ORD-1042 与 ORD-1087 并行核查，授权前只查不动单、拍板后沿原上下文续跑" width="100%" /></a>
</td>
</tr>
<tr>
<td width="50%" valign="middle">

### 驻扎飞书、钉钉、企业微信，打通原生办公

通过飞书 WebSocket、钉钉 Stream 与企业微信智能机器人主动长连接接入，**无需暴露公网入站端口**。扫码建应用默认申请完整办公权限并支持「**补授权**」无感升级，复用绑定机器人的官方 CLI 与托管 MCP，支持私聊、工作群 `@` 触发、通讯录同步与可控跨群历史共享，执行结果直达目标项目群。

[IM 渠道文档](https://www.kikoteam.com/docs/im-channels/) · [自动化触发 →](https://www.kikoteam.com/docs/automation-triggers/)

</td>
<td width="50%">
  <a href="https://www.kikoteam.com/docs/im-channels/"><img src="docs/assets/readme/im-channels.png" alt="飞书、企业微信、钉钉主动长连接配置、通讯录同步与群策略界面" width="100%" /></a>
</td>
</tr>
<tr>
<td width="50%" valign="middle">

### AI 员工市场：72 款 3D 形象与三维选岗

开源内置 7 个基础岗位模板（云端持续扩充电商等更多行业专岗），支持按**行业分类**与**核心能力 / 协作方式 / 工具生态**三维标签叠加筛选，首页还可直接按交付物与真实样例挑选。全站配备 **72 款 3D 动效国风人像**，点击即复制为独立员工副本，也可通过「KIKO 助手」对话式建岗或发布为工作区模板复用。

[模板市场](https://www.kikoteam.com/templates/) · [文档 →](https://www.kikoteam.com/docs/employee-market/)

</td>
<td width="50%">
  <a href="https://www.kikoteam.com/templates/"><img src="docs/assets/readme/market.png" alt="全新 AI 员工市场：行业分类与核心能力、协作方式、工具生态三维标签筛选及 3D 员工形象" width="100%" /></a>
</td>
</tr>
<tr>
<td width="50%" valign="middle">

### 共享项目目录与真实产物交付

每个业务会话配备持久项目目录，直接拖入文档、表格或素材，交给 AI 员工写脚本、做图表、出海报或剪辑短视频。交付文件自动沉淀归档，在右侧或任务详情中在线预览与下载原文件，并支持受控只读任务分享链接。

[平台概览](https://www.kikoteam.com/docs/overview/) · [5 分钟快速上手 →](docs/getting-started.md)

</td>
<td width="50%">
  <a href="https://www.kikoteam.com/docs/overview/"><img src="docs/assets/readme/task-artifacts.png" alt="内容运营编辑交付的品牌宣传海报与设计规范在线预览和下载界面" width="100%" /></a>
</td>
</tr>
<tr>
<td width="50%" valign="middle">

### 版本化 Skill 技能库

把团队 SOP 打包成不可变版本的 Skill，让 AI 员工按固定方法论稳定交付。内置 **12 个官方 SOP Skill**（项目周报汇总、Excel 合并与公式校验、账表对账、汇报 PPT 制作、GitHub PR 评审、视频剪辑等），支持通过 ZIP / GitHub / Markdown 导入自定义 Skill 并按版本追溯。

[Skill 与 MCP 指南](https://www.kikoteam.com/docs/skills-and-mcp/) · [详细文档 →](docs/guides/employees-and-capabilities.md)

</td>
<td width="50%">
  <a href="https://www.kikoteam.com/docs/skills-and-mcp/"><img src="docs/assets/readme/skills.png" alt="官方 Skill 技能库：12 个开箱即用的企业 SOP 工作方法包" width="100%" /></a>
</td>
</tr>
<tr>
<td width="50%" valign="middle">

### 35 个官方 MCP 生态与工作区接入 MCP

直连真实业务系统而非复制粘贴。内置 **33 个官方 MCP 业务插件**（覆盖**飞书 / 企微 / 钉钉全套文档、表格、知识库、日程、会议纪要、待办与审批**，以及 GitHub 读写、腾讯会议、纷享销客 CRM、微信公众号草稿箱、高德地图、A 股行情与联网搜索）及 **2 个平台默认多模态插件**（官方文生图/图生图、文生视频）；支持任意远程 HTTP MCP，并在顶部栏提供一键「**接入 MCP**」，让外部 Agent / Harness 直接连接当前工作区。

[插件配置文档](https://www.kikoteam.com/docs/skills-and-mcp/) · [详细文档 →](docs/guides/employees-and-capabilities.md)

</td>
<td width="50%">
  <a href="https://www.kikoteam.com/docs/skills-and-mcp/"><img src="docs/assets/readme/plugins.png" alt="官方 MCP 插件生态：33 个覆盖飞书、企微、钉钉办公协作、GitHub、CRM、行情与搜索的业务插件" width="100%" /></a>
</td>
</tr>
<tr>
<td width="50%" valign="middle">

### 能力包分场景精细授权

把 Skill 与 MCP 组装为版本化能力包，按**私聊 / 群聊 / 触发器**三类场景分别限定可用范围，并在每轮执行前实时复核权限与账号状态；手动升级能力包版本不会中断正在运行的任务轮次。

[安全与治理](https://www.kikoteam.com/docs/security-governance/) · [安全说明 →](SECURITY.md)

</td>
<td width="50%">
  <a href="https://www.kikoteam.com/docs/security-governance/"><img src="docs/assets/readme/case-capability-packages.png" alt="AI 员工能力包按私聊、群聊、触发器分场景授权配置界面" width="100%" /></a>
</td>
</tr>
<tr>
<td width="50%" valign="middle">

### 独立平台管理后台、三引擎与多模型治理

独立一级「**平台管理**」控制台涵盖 **11 大治理模块**（用户管理、注册与邀请、官方模型、任务分享与附件、插件集成、默认插件、定时设置、落地页、站点配置、体验引导、开发者模式），统一管控多协议模型池、官方模型代理与积分计费。建岗时可按协议选用 **Pi / Codex / Claude Code** 执行引擎；所有密钥加密落库、接口永不回显。

[部署与配置](docs/deployment.md) · [在线文档 →](https://www.kikoteam.com/docs/self-hosted-deployment/)

</td>
<td width="50%">
  <a href="https://www.kikoteam.com/docs/self-hosted-deployment/"><img src="docs/assets/readme/admin-console.png" alt="独立平台管理后台：11 大治理模块、官方模型池、积分计费与全局策略" width="100%" /></a>
</td>
</tr>
</table>

**同样开箱即用：**

- **[三大内置执行引擎（Pi / Codex / Claude Code）](agent-engine/docs/builtin-claude-code.md)**：建岗时按模型协议自由选择，统一共享 KIKO 能力包授权与沙箱隔离；开启开发者模式后可在「资源库 → 模型 → 新建模型」复用部署机器已登录的 Codex 订阅，也可接入 OpenAI、Anthropic、DeepSeek 等 API。
- **[受管 `kiko` 平台 CLI](backend/cli/README.md)**：将 29 项低频平台能力（定时、待办、触发器结果、员工配置、跨群/TaskSpace 历史、文生图/图生图/文生视频、小红书提案发布）收口至 Turn 级鉴权的 `kiko` CLI，不强占每轮模型工具上下文。
- **[定时任务与 Webhook 触发](https://www.kikoteam.com/docs/automation-triggers/)**：内置 Cron 定时巡检、固定提醒与 GitHub / GitLab / 通用签名 Webhook 事件触发，严格幂等去重，7×24h 自动跟进业务变化。
- **[跨员工任务卡交接与协同](https://www.kikoteam.com/docs/human-in-the-loop/)**：复杂工作可在多位 AI 员工之间通过统一**任务卡**交接与流转，在任务中心（任务卡列表 / 待我确认）与任务空间（TaskSpace）统一追踪状态。
- **[沙箱文件与受管 Bash 工具](sandbox-runner/builtin-mcp/README.md)**：内置 11 个文件与受管 Bash 工具（`read` / `write` / `edit` / `grep` / `find` / `ls` 与 `bash_*`，支持 PTY；Codex 支持沙箱看图与 `apply_patch`，Claude Code 映射原生风格文件工具），支持默认本机 `process` 模式与 rootless `podman` 容器隔离模式（[执行模式](sandbox-runner/docs/execution-modes.md)）。
- **[全站中英双语与公开知识站](docs/rules/i18n.md)**：工作台、统一首页、模板市场、官方文档与博客全面支持简体中文 / English 实时切换，每篇公开页均同步提供 `.md` 纯文本镜像与 `llms.txt`。
- **[完整 Trace 回放与云端/自托管同源](https://www.kikoteam.com/docs/overview/)**：记录每轮工具调用、任务状态、授权快照与主会话回报；可在 [kikoteam.com](https://www.kikoteam.com/) 即刻体验，也可用本仓库完整源码容器化自托管，凭据与业务数据留在自有环境。
- **[路线图与功能状态](docs/README.md#功能状态)**：本地 stdio 插件进程托管、群聊图片与语音理解正在持续推进中。

<details>
<summary>🎬 展开查看更多实景截图与端到端交互动图</summary>

<p align="center">
  <img src="docs/assets/demo-overview.gif" alt="KIKO 端到端使用流程预览：从市场选模板、委派任务、边聊边做并行执行到下载交付报告" width="960" />
  <br /><sub><b>端到端交互动图</b>（选模板 → 委派任务 → 边聊边做 → 下载交付报告）</sub>
</p>

<p align="center">
  <img src="docs/assets/readme/home-auth-modal.png" alt="统一首页页内悬浮登录/注册弹窗，保留访客招聘与派活意图并在认证后原地续接" width="960" />
  <br /><sub><b>页内悬浮认证与意图保留</b>（访客点击「招聘我」或派活时原地弹窗登录/注册，完成后直接继续当前操作）</sub>
</p>

<p align="center">
  <img src="docs/assets/readme/chat-tasks.png" alt="前台主对话与右侧 11 条后台任务同屏并行推进" width="960" />
  <br /><sub><b>多任务并行调度</b>（单会话同时推进 11 条后台任务，随时追加引导或回放 Trace）</sub>
</p>

<p align="center">
  <img src="docs/assets/readme/case-parallel-orders.png" alt="急件客诉 ORD-1087 并行核查结果、可发话术与产物报告，等待人工授权决定" width="960" />
  <br /><sub><b>任务卡核查与人工授权边界</b>（输出可发话术与完整报告，授权前只查数据、不动单据）</sub>
</p>

<p align="center">
  <img src="docs/assets/readme/chat-workbench.png" alt="边聊边做工作台：对话中调用视频生成并与右侧共享项目目录树协同" width="960" />
  <br /><sub><b>边聊边做与共享项目目录</b>（前台沟通调版式、后台生成短视频并自动沉淀到项目文件树）</sub>
</p>

</details>

---

## 支持的模型、渠道与生态

兼容主流大模型协议与三大内置执行引擎，并覆盖飞书、企业微信、钉钉三大办公生态与远程 MCP 工具——**任何兼容 OpenAI / Anthropic 协议的模型网关或远程 HTTP MCP 都能直接接入**。

**模型与执行引擎**

<p>
  <kbd>Pi Runtime</kbd> &nbsp;
  <kbd>Codex（本机订阅 &amp; 内置 API）</kbd> &nbsp;
  <kbd>Claude Code（内置引擎）</kbd> &nbsp;
  <kbd>OpenAI Responses</kbd> &nbsp;
  <kbd>OpenAI Chat Completions</kbd> &nbsp;
  <kbd>Anthropic Messages (Claude)</kbd> &nbsp;
  <kbd>DeepSeek</kbd> &nbsp;
  <kbd>+ 任意兼容模型网关</kbd>
</p>

**办公渠道、外部接入与自动触发**

<p>
  <kbd>Web 统一首页 &amp; 全屏工作台</kbd> &nbsp;
  <kbd>工作区接入 MCP</kbd> &nbsp;
  <kbd>飞书 (WebSocket + Bot CLI)</kbd> &nbsp;
  <kbd>钉钉 (Stream + 托管 MCP)</kbd> &nbsp;
  <kbd>企业微信智能机器人 (+ 官方 CLI)</kbd> &nbsp;
  <kbd>Cron 定时巡检</kbd> &nbsp;
  <kbd>GitHub / GitLab / 通用签名 Webhook</kbd>
</p>

**内置官方 MCP 插件与 Skill（35 插件 + 12 Skill）**

<p>
  <kbd>飞书（文档 / 表格 / 知识库 / 妙记 / 会议 / 待办 / 审批 / 日程）</kbd> &nbsp;
  <kbd>企微（文档 / 表格 / 智能文档 / 会议 / 待办 / 日程）</kbd> &nbsp;
  <kbd>钉钉（文档 / 表格 / AI 表格 / 日程 / 知识库 / 闪记 / 待办 / 审批 / 会议）</kbd> &nbsp;
  <kbd>GitHub（读写 &amp; 受控 Push）</kbd> &nbsp;
  <kbd>腾讯会议纪要</kbd> &nbsp;
  <kbd>纷享销客 CRM</kbd> &nbsp;
  <kbd>微信公众号草稿箱</kbd> &nbsp;
  <kbd>Tavily / Exa / 智谱联网搜索</kbd> &nbsp;
  <kbd>高德地图</kbd> &nbsp;
  <kbd>A 股行情 / 同花顺</kbd> &nbsp;
  <kbd>官方文生图 / 图生图 / 文生视频</kbd> &nbsp;
  <kbd>12 个官方 SOP Skill</kbd> &nbsp;
  <kbd>+ 任意远程 HTTP MCP</kbd>
</p>

---

## 快速开始

### 在线体验 — 零部署

- **[打开 kikoteam.com](https://www.kikoteam.com/)** — 直接在浏览器中体验 12 位 3D 悬浮 AI 员工阵列、3 个交互式「拍板剧场」场景与官方精选岗位模板，工作区数据独立隔离。
- **[天使企业 0 号共创计划](https://www.kikoteam.com/angel/)** — 面向 5–30 人成长型团队，提供 3–6 个月深度陪跑与 1 对 1 IM 落地接入。

### 开源自托管 — macOS、Linux

准备 **Docker Engine + Docker Compose v2** 与空闲的 `18080` 端口（无需在宿主机安装 Go、Node.js、Python 或 PostgreSQL；未装 Docker 时 `./start.sh` 会提供官方源安装引导）：

```bash
git clone https://github.com/unrealm-ai/kikoteam.git
cd kikoteam
./start.sh
```

`./start.sh` 从 GHCR 拉取最近一个整套验收通过的镜像批次（支持 `amd64` / `arm64`），不在本机编译。新版构建失败时，发布指针仍指向上一个完整批次。私有镜像需要先运行 `docker login ghcr.io`。首次部署如果没有任何可读的完整批次，启动会报错而不是混用单个镜像的 `latest`。

启动会自动迁移数据库。运行 `./start.sh` 时，空库默认创建管理员 `kiko@localhost` 和第一个工作区，并打开一次性登录链接。默认回环安装的初始密码为 `kiko`，仅供本机使用；若配置对外地址，初始密码改为随机并保存在私有文件。已有账号不变。

服务器用 `./start.sh --host`：不自动建号或登录，首个管理员自行注册（所有注册流程均要求设置密码），新库开发者模式默认关闭。默认在 `18080` 接收内网或公网 IP 访问，使用 Podman 沙箱；本地模式默认是回环监听和进程沙箱。普通 IP 访问无需填 Origin。对外任务链接与插件 OAuth 回调共用「平台管理 → 对外访问地址」。

服务器默认 Podman 需要 Linux Docker 宿主机能运行嵌套的 rootless Podman；不需要在宿主机另装 Podman。已有安装会保留 `.env` 里的沙箱设置。如果旧资产目录由 root 所有，先沿用 `KIKO_SANDBOX_MODE=process`，迁移资产目录后再切 Podman。脚本不会自动改旧目录的所有者。

已有账号时不自动登录，也没有 Codex 弹窗。每个工作区默认有一个 KIKO 助手；未绑定时优先用平台指定的可用默认模型，其次用工作区第一个可用模型，已绑定的不自动换模型。

#### 接入本机 Codex 订阅（macOS、Linux）

本地部署可直接复用宿主机已登录的 Codex（ChatGPT）订阅，无需配置 API Key，也不消耗平台模型积分（仅工作区模型可用；如需在云端服务器或使用 API Key 跑 Codex 引擎，可在「模型 API Key」页签配置 `OpenAI Responses` 模型并在建岗时选择 `Codex` 引擎）：

1. **准备宿主机 Codex CLI 与登录态**：
   - 安装兼容新版 App Server 协议的 Codex CLI：
     ```bash
     npm install -g @openai/codex@latest
     ```
     macOS 上也可直接使用已安装的最新版 `ChatGPT.app` 内置 CLI；若本机同时存在旧版与新版，启动器会自动跳过不支持 `--strict-config` / `--ws-auth` 的旧版。Linux 宿主机还需已安装 `iproute2` 与 `lsof`。
   - 若尚未登录或登录失效，在宿主机终端完成一次登录（KIKO 仅安全复用宿主机文件型登录 `~/.codex/auth.json`，权限须为 `600`、不复制凭据进容器或数据库）：
     ```bash
     codex login
     ```
2. **确认开启开发者模式**：全新本地模式（`./start.sh`）默认开启；服务器模式（`./start.sh --host`）默认关闭，可在「**平台管理 → 开发者模式**」中开启。
3. **检测并添加本地 Codex 模型**：在工作台进入「**资源库 → 模型 → + 添加模型配置**」，切换到「**本地 Codex**」页签。KIKO 会在宿主机按需自动拉起受控 App Server 并读取当前账号可用模型目录；选择模型与默认推理强度后保存即可。
4. **绑定给 AI 员工**：在「**AI 员工市场**」或「**AI 员工**」新建/编辑员工时选择该模型（执行引擎自动固定为 `Codex`）。

> **排查提示**：若页面提示 CLI 缺失、版本过旧或不兼容、未登录或凭据存储不可复用，按弹窗给出的命令安装/升级或登录，完成后直接点击「**重新检测**」（无需重启 Docker 容器）。如需查看宿主机详细报错，可在宿主机终端执行 `./start.sh codex start` 或查看 `~/.kiko-codex/checkouts/<hash>/last-auto-start.log`。

<details>
<summary>常用管理命令（<code>./start.sh</code>）</summary>

| 命令 | 说明 |
| --- | --- |
| `./start.sh` / `./start.sh up` | 拉取最新完整发布批次并启动 |
| `./start.sh --version v1.2.3` | 指定完整发布版本（也可填完整 Git SHA） |
| `./start.sh --host` | 启动服务器模式，不自动创建账号 |
| `./start.sh up --build` | 开发时显式从当前源码构建 |
| `./start.sh status` | 查看各容器运行与健康检查状态 |
| `./start.sh logs` | 查看本项目各容器的退出码、OOM、重启次数、当前错误分类、近期停止事件和服务日志 |
| `./start.sh down` | 停止容器（保留数据库卷与 `~/.kiko` 工作目录） |

</details>

> 完整上手教程与故障排查见 **[5 分钟快速上手](docs/getting-started.md)**；生产环境多副本 `backend`、主备热切 `event-hub`、Nginx 内部路由屏蔽规则与全量环境变量见 **[部署与环境变量配置指南](docs/deployment.md)**。

### 容器镜像

每次推送到 `main` 或发布 `vX.Y.Z` 标签，[GitHub Actions](.github/workflows/images.yml) 都会构建并验收以下 `linux/amd64` + `linux/arm64` 双架构镜像并发布至 GHCR：

| GHCR 镜像 | 内容 |
| --- | --- |
| `ghcr.io/unrealm-ai/kikoteam/backend` | Backend 服务与 Web 前端静态资源（含统一首页与双语 SSG 公开站点） |
| `ghcr.io/unrealm-ai/kikoteam/event-hub` | Event Hub 服务与内嵌 PostgreSQL 迁移 |
| `ghcr.io/unrealm-ai/kikoteam/agent-engine` | Agent Engine、Pi / Codex / Claude Code 运行时、`kiko` 受管 CLI、内置 rootless Podman、Sandbox Runner 与 builtin-mcp |
| `ghcr.io/unrealm-ai/kikoteam/sandbox` | Podman 模式专用的独立 Sandbox Runner 与 builtin-mcp 工具镜像 |
| `ghcr.io/unrealm-ai/kikoteam/xhs-runtime` | 可选小红书运行时镜像（产品内首次绑定或使用时按需拉起） |

```bash
docker pull ghcr.io/unrealm-ai/kikoteam/backend:latest
```

<details>
<summary>镜像标签与发布规范</summary>

- 每次验收通过后按完整 SHA 与 7 位短 SHA 发布，`main` 顶端同步更新 `latest` 与 `backend:verified-deploy`。
- 需要固定版本时，对已合入 `main` 的提交推送 Git 标签（如 `v1.2.3`）即可发布不可变版本镜像。
- `./start.sh` 优先使用 Docker 本机架构的发布镜像；详见 [镜像发布规范](docs/spec/tagged-multiarch-release.md)。

</details>

> [!IMPORTANT]
> **沙箱与安全提示**：本地默认的 `process` 模式使用 Engine 账号运行工具；`./start.sh --host` 或设置 `KIKO_SANDBOX_MODE=podman` 并重启 Engine 后，新旧会话都在各自 Environment 的 rootless 容器中执行工具。部署配置与隔离范围见 **[执行模式](sandbox-runner/docs/execution-modes.md)** 和 **[安全说明（SECURITY.md）](SECURITY.md)**。

---

## 架构与开发

- **技术栈**：Vue 3.5 + TypeScript + Naive UI（中英双语 i18n & 静态 SSG 站点）· Go 1.26+ · Pi（`pi --mode rpc`）、Codex & Claude Code 运行时 + Node.js 24+ · 受管 `kiko` CLI · PostgreSQL 16+（Goose 自动迁移 & Advisory Lock 选主）· 本地存储 / S3 兼容对象存储。

### 组件地图

| 组件 | 技术与形态 | 职责 |
| --- | --- | --- |
| [web](web/README.md) | Vue 3 + TypeScript，随 `backend` 发布 | 统一 3D 首页、全屏工作台、模板市场、任务卡与待确认中心、资源库与独立平台管理后台 |
| [backend](backend/README.md) | Go，公网唯一入口（可多副本） | 账号与权限、资源与能力包、工作区 MCP、Engine 调度、Session 分配、内部 MCP 与 [受管 `kiko` CLI](backend/cli/README.md) |
| [event-hub](event-hub/README.md) | Go，PostgreSQL Advisory Lock 全局单活 | 自动执行数据库迁移、维护飞书/钉钉/企微长连接、定时触发与结果投递 |
| [agent-engine](agent-engine/README.md) | Go，可多实例 | 托管每个活跃会话的 Pi / Codex / Claude Code 运行时进程、装配 Skill/MCP 与原生历史 |
| [sandbox-runner](sandbox-runner/README.md) | Go + TypeScript [builtin-mcp](sandbox-runner/builtin-mcp/README.md) | 管理会话工作目录与工具进程（`process` / rootless `podman`），暴露文件、受管 Bash 与 `kiko` CLI 回环代理 |

<details>
<summary>查看整体架构图</summary>

![KIKO 平台架构图](docs/architecture/assets/architecture-sketch-v5.png)

更多架构细节见 [整体架构速览](docs/architecture/README.md) · [领域模型](docs/architecture/domain-model.md) · [会话生命周期](docs/architecture/conversation-lifecycle.md)。

</details>

想要参与贡献或在本地原生联调？请参阅 **[CONTRIBUTING.md](CONTRIBUTING.md)** 与 **[最小会话底座运行说明](docs/operations/minimal-agent-runtime.md)**（支持 `tools/runtime.py` 原生多进程联调与 `make lint` / `make check` 验收）。使用 AI 编码助手协作开发时，可直接将其入口指向 [AGENTS.md](AGENTS.md) 与 [AI_RULES.md](AI_RULES.md)。

---

## 社区与支持

- **官方站点与模板**：访问 **[kikoteam.com](https://www.kikoteam.com/)** 在线体验（[产品介绍](https://www.kikoteam.com/about/)），浏览 **[AI 员工模板市场](https://www.kikoteam.com/templates/)**，或了解 **[天使企业 0 号共创计划](https://www.kikoteam.com/angel/)**。
- **文档与博客**：查阅 **[在线文档](https://www.kikoteam.com/docs/)**、**[官方博客](https://www.kikoteam.com/blog/)** 或仓库 **[文档中心](docs/README.md)**（[设计与开发索引](docs/design-index.md)）。
- **官方用户群与联系**：欢迎使用微信或企业微信扫码加入「**KikoTeam 官方用户群1**」交流使用经验与获取更新（自托管实例可在「平台管理 → 站点配置」中自定义微信群二维码、联系邮箱、电话、ICP/公安备案及公司信息）。
- **反馈与建议**：遇到问题或需要新能力？欢迎在 **[GitHub Issues](https://github.com/unrealm-ai/kikoteam/issues)** 提交反馈与讨论。
- **行为准则与安全**：提交贡献前请阅读 **[行为准则](CODE_OF_CONDUCT.md)**，安全边界与披露流程见 **[SECURITY.md](SECURITY.md)**。
- **支持我们**：如果 KIKO 对你的团队有帮助，欢迎给仓库点个 **[Star](https://github.com/unrealm-ai/kikoteam)** 持续关注更新。

<details>
<summary>📱 展开查看 KikoTeam 官方用户群二维码</summary>

<p align="center">
  <img src="web/public/brand/community-group-qr.jpg" alt="KikoTeam 官方用户群1（微信/企业微信扫码加入）" width="280" />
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

## 开源协议

本项目基于 **[KIKO Open Source License（Apache License 2.0 附加商业限制条款）](LICENSE)** 开源：允许个人学习研究、企业内部自托管以及为单一客户内部自用提供私有化部署；未经书面授权，禁止作为多租户 SaaS / 托管云对外商业运营，且禁止移除或篡改 `KIKO`（`KikoTeam`）品牌标识与版权声明。第三方许可声明见 [NOTICE](NOTICE)。

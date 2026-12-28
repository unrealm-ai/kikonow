# Super Agent 与 Project 架构设计

本文描述 KikoNow **Super Agent（统一 AI 助手）与 Project（项目）** 的五实体分层模型、数据归属、能力交集裁决与跨渠道委派闭环。关联基础概念见[领域模型](domain-model.md)、[系统模块边界](system-modules.md)与[模型上下文契约](model-context-contracts.md)。

## 五大核心实体与统一 Super Agent

```mermaid
flowchart LR
    subgraph IM["IM 渠道"]
        direction TB
        C1["飞书"]
        C2["钉钉 / 企业微信"]
        C3["Web（内置）"]
    end

    SA(("AI 助手<br/>Super Agent<br/>assistant_agent_id"))

    C1 <--> SA
    C2 <--> SA
    C3 <--> SA

    subgraph PJ["Project 项目（platform_projects）"]
        direction TB
        CFG["项目配置"]
        PERM["一组权限<br/>成员 / 工具 / 授权白名单 / 执行策略"]
        PLUG["一组插件<br/>platform_project_plugins"]
        EMP["一组 AI 员工<br/>platform_project_agents"]
        CFG --- PERM
        CFG --- PLUG
        CFG --- EMP
        T1["任务卡（manager_tasks.project_id）"]
    end

    SA -- "理解意图<br/>发现项目 / 建卡 / 委派员工" --> T1
    EMP -- "领取执行<br/>项目插件 ∩ 项目权限" --> T1

    subgraph PA["插件与授权"]
        direction TB
        P1["全局 / 工作区插件目录<br/>platform_plugins"]
        P2["工作区共享授权<br/>platform_plugin_authorizations"]
    end

    PLUG -. "引用子集与固定版本" .-> P1
    PERM -. "约束可用工具与凭证范围" .-> P2
    T1 -. "manager_task_reports<br/>结果回告原渠道" .-> SA
```

```mermaid
erDiagram
    IM_CHANNEL }o--|| SUPER_AGENT : "绑定接入"
    SUPER_AGENT ||--o{ PROJECT : "路由到"
    PROJECT ||--o{ TASK_CARD : "拥有任务卡"
    PROJECT }o--o{ AI_EMPLOYEE : "配置员工"
    PROJECT }o--o{ PLUGIN : "配置插件"
    PROJECT ||--o{ PERMISSION : "配置权限"
    PLUGIN ||--o{ AUTHORIZATION : "共享授权"
    AI_EMPLOYEE ||--o{ TASK_CARD : "领取执行"
```

| 实体 | 权威归属与数据表 | 核心职责与边界 |
| --- | --- | --- |
| **插件与授权** | `platform`：`platform_plugins`、`platform_plugin_versions`、`platform_plugin_authorizations`、`platform_plugin_connections`、`platform_skills` | 管理全局/工作区插件目录及工作区共享加密凭证（`agent_id IS NULL`）。凭据始终留在 Backend，不透传给 Engine 或模型。 |
| **AI 员工** | `platform`：`platform_agents`、`platform_agent_versions`、`platform_capability_packages` | 带角色设定、岗位规范、模型与技能的可复用执行者，通过 `platform_project_agents` 与多个 Project 多对多关联。 |
| **Project 项目** | `platform`：`platform_projects`、`platform_project_agents`、`platform_project_plugins` | 任务卡的归属容器与资源隔离边界，集中配置**权限 / 插件 / AI 员工**三组资源。 |
| **任务卡（Task）** | `manager`：`manager_tasks`（`project_id`）、`manager_task_card_editions`、`manager_task_card_handoffs`、`manager_sessions` | 具备状态、进展与产出的具体工作单元；通过 `project_id` 归属 Project，同时保留 `conversation_id` 与 `source_chat_session_id` 以自动回告原渠道。 |
| **IM 渠道** | `platform`：`platform_channel_bindings`（`feishu`、`dingtalk`、`wecom`）+ 内置 `Web` | 纯消息收发通道，绑定到工作区 Super Agent；`event-hub` 不含业务路由或任务状态逻辑。（Slack 作为后续传输协议扩展，复用同一绑定模型。） |
| **AI 助手（Super Agent）** | `platform`：`platform_workspaces.assistant_agent_id`；`manager`：主对话 Session + MCP + `manager_task_reports` | 跨渠道统一对话入口。负责理解意图、定位 Project、创建/查询/推进任务卡、将任务委派给项目内 AI 员工，并把结果回告原渠道；不直接执行项目任务卡。 |

## 数据归属与 `TaskSpace` 的边界

遵循[数据库开发规则](../rules/database.md#建模与查询)，Project 配置作为一等 Platform 资源独立建模（`platform_*` 前缀），**不复用或覆盖 `manager_task_spaces`**：

- `manager_tasks` 存在强约束 `manager_task_space_owner`（`conversation_id` 与 `task_space_id` 互斥）和 `manager_task_space_source`（TaskSpace 任务不允许携带 `source_chat_session_id`）。Super Agent 在 IM/Web 聊天中创建的项目任务卡必须同时归属 Project 并保留来源主会话，以便通过 `manager_task_reports` 自动回告原渠道。
- 迁移 `000187_super_agent_projects.sql` 新增：
  - `platform_projects`（工作区归属、名称、描述、`status IN ('active','archived')`、`permissions jsonb`、CAS `version`）。
  - `platform_project_agents`（`(project_id, agent_id)` 多对多映射与 `enabled`）。
  - `platform_project_plugins`（`(project_id, plugin_id)` 固定 `version_id`、复合外键约束的 `authorization_id` 与可选 `tool_grants`）。
  - `manager_tasks.project_id`（可空外键，存量非项目任务完全兼容）。
  - `manager_task_spaces.project_id`（可空外键且与 `debug_package_ids` 互斥，供 Web 端 `POST /api/v1/workspaces/{workspace_id}/projects/{project_id}/tasks` 直接创建的项目任务使用独立执行沙箱）。
  - SQL 权限函数 `platform_project_member_allowed(ws, project, actor)`（严格限 `status = 'active'`，用于写操作与执行准入）、`platform_project_member_readable(ws, project, actor)`（覆盖 `status IN ('active', 'archived')`，用于项目详情与历史任务卡只读可见性），以及扩展后的 `manager_task_space_actor_allowed`（当 `project_id IS NOT NULL` 时按项目成员权限与项目员工配置授权，不被员工独立 `web_access` 误拦）。

## 能力裁决：`项目插件 ∩ 项目权限`

当任务卡归属某个 Project（`project_id IS NOT NULL`）时，AI 员工执行该任务卡的全部外部插件与工具调用完全由 Backend 服务端裁决，`agent-engine` 仅挂载 Backend 下发的已过滤目录和短时签名中继端点：

1. **严格隔离边界**：
   - 执行员工保留自身的岗位规范与已启用 Skill（作为角色与技能专长），但**不加载员工个人能力包中的插件，也不自动注入平台默认插件（`DefaultPlugins`）**。
   - 项目仅支持远程 MCP / 平台非 CLI 插件；需要员工独占凭据的 CLI 插件在项目配置阶段即拒绝（`422 project_plugin_invalid`）。
2. **准入快照（`SnapshotCapabilities`）**：
   - 通过与 `WorkExecution` / `ChannelExecution` / `TaskSpaceExecution` 正交的 `platform.ProjectExecution` 传入 `project_id`。
   - 核验 Project 为 `active`、目标员工在 `platform_project_agents` 中启用、调用方满足 `permissions.member_access`（或渠道 `allow_channel_principals`）。
   - 将 `ProjectScope`（`project_id`、`project_version`、`permissions`、`plugins`）与工作区共享连接（`RuntimeAccountPin{Source: "project", AuthorizationID}`）固化进执行快照。
3. **实时重验与立即撤权（`RuntimeService`）**：
   - 每次 `ResolveCatalog`、`ResolveInvocation` 和 `/mcp/plugin-connections/{id}` 中继调用都通过 `RuntimeService.Projects` 重新核验当前 `platform_projects`、`platform_project_agents` 与 `platform_project_plugins`（`ForPlugin` 保留 `ProjectScope`，`pinnedConnection` 对 `Source="project"` 直接解析工作区共享连接）。
   - 仅当插件在快照与实时配置中均启用且版本/授权匹配时放行；对 `tool_grants` 与双侧 `permissions`（快照 ∩ 实时）取单调收窄交集：
     - `denied_tools` 始终拒绝优先；
     - `read_only` 模式采用 fail-closed 策略，仅放行明确声明只读的工具（未标注只读的第三方 MCP 工具默认拒绝，需使用 `allowlist` 显式放行）；
     - `enforce_authorization_whitelist` 启用时，仅允许使用在 `allowed_authorization_ids` 白名单中的工作区共享授权。
   - 项目归档、移出员工、禁用插件或收紧权限后，在途任务的后续工具调用立即生效阻断，不存在陈旧授权绕过。

## 跨渠道 Super Agent 路由与任务委派闭环

1. **IM 渠道接入**：工作区 IM 渠道入口（`/api/v1/workspaces/{workspace_id}/channels` 及 `/{provider}`）将飞书、钉钉、企业微信绑定到工作区 Super Agent（`platform_workspaces.assistant_agent_id`，存量工作区可通过 `POST /super-agent/ensure` 幂等初始化）。`event-hub` 维持纯连接传输职责不变，入站事件经 `channel_inbox` 自动路由至 Super Agent 会话。
2. **模型上下文契约（`contracts/`）**：
   - `contracts/mcp/` 在主对话（`/mcp/work-items/task-cards`，仅 chat 模式）新增只读工具 `project_list`、`project_get`，并在 `task_card_create`、`task_card_list` 增加可选 `project_id`。
   - `contracts/prompts/` 保持既有 `chat-policy.gotmpl` 与 `task-policy.gotmpl` 基线不变，通过独立的 `session/super-agent-policy.md`（仅在 `KikoAssistant` 主对话挂载）与 `session/project-write-confirmation.md`（仅在项目开启写前人工确认的任务轮次挂载）装配提示词。
3. **防绕过与自动回告**：
   - 对项目任务卡调用 `task_card_list_eligible_employees` 仅返回该项目内已启用且就绪的 AI 员工；`task_card_handoff` 在 `prepare` 与 `dispatch` 两阶段均校验项目活跃与员工归属，并将 `ProjectScope` 写入交接能力快照。
   - Super Agent（或非项目成员）试图对项目任务卡调用 `task_card_start_sub_session` 自执行时，服务端拒绝并返回 `409 project_task_requires_handoff`；带 `project_id` 的建卡拒绝 `defer_start=true`（`400 project_task_defer_unsupported`）。
   - 项目员工完成执行轮次后，`manager_task_reports`（含 `event-hub` 定时补偿）自动将结果投递回 Super Agent 的来源主会话，由 Super Agent 汇总回复到原 IM 渠道或 Web 对话。

## 生命周期与可见性约定

- Project 支持 `active` 与 `archived` 两种状态（不硬删除，保留历史任务卡与审计记录）。
- 写操作、新建任务卡与运行执行严格要求 `status = 'active'`（遵循 `platform_project_member_allowed`）。
- 历史任务卡查询（`GET /api/v1/workspaces/{workspace_id}/tasks`、`GET .../tasks/{task_id}`、`GET .../tasks/{task_id}/reports`）及项目只读查询统一由 `platform_project_member_readable` 裁决，对 `status IN ('active', 'archived')` 且满足 `member_access` 的项目成员保持一致的只读卡片事实可见性，不泄露他人私聊上下文，且停止/决策等写控制仍受原创建人或管理员权限约束。

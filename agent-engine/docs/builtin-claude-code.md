# Built-in Claude Code / 内置 Claude Code

## Product and authorization

Claude Code is an employee harness, not a model type. A validated Anthropic
Messages model can be used with Pi or Claude Code, whether it is provided by
the platform or configured in the workspace. The employee's harness remains
fixed after creation. Platform models use the existing employee proxy key and
charge the workspace owner's bound credits; workspace models use their own
credentials and do not spend KIKO credits. Claude Code's headless process
requires authentication: a workspace model needs an API key, whereas the
platform supplies the proxy key for a platform model. No local Claude login
is imported.

KIKO still selects system tools by scene and business MCP/Skills from the
authorized input. The two native HTTP adapters share Manager-backed routes;
the bridge filters the model-visible catalogue and checks the same grant on
invocation. Vendor credentials stay behind the Backend relay. The native
Claude Code process does not supply its own shell, file, or ambient MCP tools.
The older work-item compatibility tools do not become available in CC. Codex may deliver authorised MCP schemas through its own deferred search or model-specific tool transport: compare the actual granted and callable tools, not just the first Responses payload.

Claude Code 是员工引擎，不是模型类型。平台和工作区的 Messages 模型只要已
验证且启用，都可供 Pi 或 CC 使用；员工创建后引擎不变。平台模型复用员工模型
代理与原有积分结算，扣已绑定的工作区所有者账户；工作区模型用自己的凭据，不扣
KIKO 积分。CC 无交互模式要求鉴权：工作区模型使用自己的 API Key，平台模型由
KIKO 注入员工代理 Key。首版不接宿主机 Claude 登录。

系统按场景和本轮授权选择系统工具、能力包 MCP 和 Skill。两种原生 HTTP 适配
共用 Manager 路由；桥接器同时过滤模型看到的工具目录并校验实际调用。第三方凭据
仍在 Backend，CC 不开放自己的 Bash、文件工具或环境自动发现的 MCP。旧事项兼容
工具不接入 CC。 Codex 可能通过原生工具搜索或模型指定的工具传输再提供已授权 MCP；比较应以实际授权和调用结果为准，不能只看第一条 Responses 请求的工具字段。

## Sessions and behavior

The Engine allocates a node-local Session cwd and scratch area. CC's native
config/history uses the persistent Session's `cc/` subtree and, where needed,
the current group-admission shard. Restricted or non-resumable turns do not
load ordinary history. Pi and Codex state are unchanged. Project assets remain
in the Runner's project directory rather than the harness cwd.

CC starts a fresh headless process and renews tool routes at each turn;
subsequent turns resume the recorded native Session. In-flight follow-up is
queued, not reported as immediate steering. The KIKO stop and task-card
confirmation/settlement paths are still used. Pinned CLI tests found that a
streamed follow-up can reach the active query at an MCP tool-result boundary,
but text-only generation queues it until after the first result. Native
streaming does not give KIKO a way to guarantee that boundary at acceptance,
so the branch keeps explicit next-turn queueing instead of cancelling or
replaying work to imitate Pi.

Engine 继续按 Session 分配节点临时 cwd。CC 原生配置和历史位于持久 Session
目录的 `cc/` 下，群聊按授权分片；受限轮次和不可恢复轮次不加载普通历史。Pi、
CX 目录不变。业务项目文件仍在 Runner，由现有的项目范围决定共享。

CC 每轮启动无交互模式并重新挂载本轮的授权工具，后续轮次恢复原生 Session。
执行中追加消息按队列处理。固定版本实测：等待 MCP 工具回执时，追加输入可以随
回执进入同一轮；纯文本生成中则要等第一轮结束。KIKO 无法在接收消息时保证
落在工具边界，本分支不为模仿 Pi 而中断或重跑工作。停止和任务卡确认沿用原链路。

## Release review / 发布检查

The branch builds the unmodified, pinned Claude Code artifact for Engine.
Synthetic local validation does not imply provider support or distribution
authorization. Before publicly promoting an Engine image with this binary,
review the deployment's authentication, direct billing and distribution
against [Anthropic's current conditions](https://code.claude.com/docs/en/legal-and-compliance).
Use only supported Claude provider configurations for release acceptance.

分支以未经修改的固定版本构建 Engine。隔离环境的协议测试不等于模型兼容承诺
或发布授权。正式公开含 CC 的镜像前，按 Anthropic 的最新条件核对鉴权、直接计费
与分发方式；正式验收只对受支持的 Claude 提供方作承诺。

In particular, the synthetic platform-credit test validates KIKO accounting,
not permission to resell or intermediate real Claude usage. Confirm separate
commercial authorization before offering that billing arrangement publicly.

其中，使用模拟上游验证平台积分，仅证明 KIKO 账务链路有效，不代表可以对外
转售或代结算真实 Claude 用量。公开提供这种计费方式前须核对相应商业授权。

## Branch change summary / 本分支改动

| Area | Change |
| --- | --- |
| Employee and models / 员工和模型 | The engine is selected on employee creation (including templates), not in the model resource. Pi supports Chat Completions, Responses and Messages; built-in CX supports Responses; CC supports Messages. Platform/workspace source does not change that matrix. Host-local CX keeps its existing login-based model path. / 引擎在建员工时选定，模型库不绑引擎；平台和工作区共用相同的协议兼容矩阵。本地 CX 登录模型仍走宿主机。 |
| Billing / 计费 | Platform models keep the existing owner wallet, employee proxy key, usage accounting and settlement; direct workspace models do not spend platform credits. / 平台模型沿用工作区所有者的钱包、员工代理 Key 和用量结算；工作区自备模型不扣平台积分。 |
| Runtime / 执行 | Engine runs pinned CC directly as a child process; it does not need a CC sidecar or Codex App Server. Both CX variants and CC use the same Manager-backed MCP bridge. Tool and skill grants come from KIKO; no extra per-engine system tool name list, and no legacy work-item tools in CC. Pi's native run loop and history format are unchanged. / CC 是 Engine 子进程，无新增 sidecar；两种 CX 与 CC 共用 MCP 桥接，使用 KIKO 的能力包授权。Pi 原生运行循环和历史格式不变。 |
| State and handoff / 状态和交接 | CC adds its own persistent Session subtree and restores its native session ID across an Engine restart. The two CXs continue to use their respective App Servers and state directories. New task-card handoffs evaluate the receiver's configured model and engine. / CC 增加自己的持久目录，重启后按原生会话 ID 恢复；两种 CX 不合并各自状态。新任务卡交接按接收员工的引擎和模型判断。 |
| Packaging / 打包 | The unmodified pinned CC binary is built for amd64 and arm64 in the Engine image, not the standalone Runner sandbox. / 未修改的固定版本随 Engine 打包，不放进独立 Runner 沙箱镜像。 |

## Verification / 验收记录

- **Actual Engine and harness processes / 真实 Engine 与引擎进程**：隔离栈使用 Pi、内置 CX（0.175.0）和 CC（2.1.341），分别从真实对话入口回复、通过 MCP 写入 Runner 项目文件；重启 Engine 后三个引擎均继续原会话。模型端为本地协议测试服务，不是线上模型。 / All three replied, wrote a Runner artifact through MCP, and resumed after restart; upstream models were fixtures.
- **Messages and credits / Messages 协议与积分**：`TestClaudeMessagesMatchesPiAndResumesAfterEngineRestart` 使用真实 PostgreSQL、Backend HTTP、原生 Pi 和 CC。CC 用平台 Messages 模型完成回复，核对流水实际扣工作区所有者而非建员工的管理员；工作区 Messages 模型完成回复但不走积分代理，且能重启续聊。平台 Chat Completions 模型不能选 CC。 / Verified the owner ledger charge, no proxy usage for the workspace model, restart continuity and rejection of an incompatible protocol.
- **Tool grants and handoff / 工具授权与交接**：桥接测试覆盖 JSON / SSE 发现及未授权调用拒绝，CC 原生测试覆盖显式 MCP 以及排除环境中的额外 MCP。真实 PG 回归覆盖接收员工的模型可用性和目标引擎配置；不是人工端到端交接。 / Covers scoped tool discovery and invocation, ambient MCP exclusion, and database-backed receiver readiness.
- **In-flight input / 插话**：`TestPinnedClaudeStreamingInputBoundaries` 用 macOS 和 Linux amd64 的真实固定版本 CC 与本地 Messages、MCP 测试服务，以输入 UUID 关联原生事件。等待工具回执时追加内容随回执进入原轮；纯生成时第一轮先完成，新输入才开始。KIKO 仍用稳定的队列行为，不停止工具或重跑原轮。 / Native same-turn input was observed at a tool boundary only; production retains queue semantics.
- **Build and contract checks / 构建与契约**：Engine amd64 打包、arm64 构建阶段，以及原生包版本检查已运行；模型选择前端回归和 OpenAPI/MCP 生成一致性单独验证。 / Engine packaging and contract checks are separate from released-image acceptance.
- **Not covered / 未覆盖**：本地登录 CX 的真实订阅账号、线上飞书/企微、人工确认端到端、真实第三方模型计费、公开 GHCR 镜像发布。 / Live logged-in local CX, live channels and human confirmation, live provider billing, and public image promotion were not tested.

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
in the Runner's project directory rather than the harness cwd. The child
process inherits only allowlisted locale, CA certificate, and proxy environment
variables (`LANG`, `TZ`, `SSL_CERT_FILE`, `SSL_CERT_DIR`, `NODE_EXTRA_CA_CERTS`,
and `HTTP_PROXY`/`HTTPS_PROXY`/`NO_PROXY` case variants); whenever a proxy is
configured, `NO_PROXY`/`no_proxy` merges `127.0.0.1`, `localhost`, `::1`, and
the turn's MCP bridge hosts so local MCP calls bypass outbound proxies.

CC starts a fresh headless process and renews tool routes at each turn;
subsequent turns resume the recorded native Session. It appends KIKO's static
instructions via `--append-system-prompt-file` with `--exclude-dynamic-system-prompt-sections`
(preserving Claude Code's native system prompt and cross-turn prompt cache while
retaining `--tools ""`, `--setting-sources ""`, `--disable-slash-commands`, and
`--strict-mcp-config` isolation), and sends per-turn reminders/provenance on the
turn's user input instead of mutating `system.md`. During ordinary MCP tool
execution, it can incorporate compatible follow-up input into the current
turn at the tool-result boundary. During text-only generation, or after that
window closes, input waits in the normal KIKO queue. The existing input
authorization applies, and the adapter records steering only when native
events prove the model started processing it. It does not cancel or replay
tools. Stop and task-card confirmation still follow the KIKO paths.

Engine 继续按 Session 分配节点临时 cwd。CC 原生配置和历史位于持久 Session
目录的 `cc/` 下，群聊按授权分片；受限轮次和不可恢复轮次不加载普通历史。Pi、
CX 目录不变。业务项目文件仍在 Runner，由现有的项目范围决定共享。子进程仅按白名
单透传区域、CA 证书与代理环境变量（`LANG`、`TZ`、`SSL_CERT_FILE`、
`SSL_CERT_DIR`、`NODE_EXTRA_CA_CERTS` 及大小写 `HTTP_PROXY`/`HTTPS_PROXY`/
`NO_PROXY`）；只要配置了代理，就在 `NO_PROXY`/`no_proxy` 中合并 `127.0.0.1`、
`localhost`、`::1` 与本轮 MCP 桥接主机，确保本地 MCP 不走外部代理。

CC 每轮启动无交互模式并重新挂载本轮的授权工具，后续轮次恢复原生 Session。
进程通过 `--append-system-prompt-file` 与 `--exclude-dynamic-system-prompt-sections`
追加静态的 KIKO 指令（保留 Claude Code 原生系统提示词与跨轮 Prompt Cache，同时维持
`--tools ""`、`--setting-sources ""`、`--disable-slash-commands` 与 `--strict-mcp-config`
隔离），每轮时钟与来源提醒随本轮输入前置块发送而非改写 `system.md`。
等普通 MCP 工具结果时，同一授权范围的插话可以随回执进入当前轮；纯文本生成或
错过工具边界时，走 KIKO 原有队列。以原生活动和后续模型调用确认是否进入当前
轮，不中断、重跑工具。停止和任务卡确认继续沿用 KIKO 链路。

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
| Runtime / 执行 | Engine runs pinned CC directly as a child process; it does not need a CC sidecar or Codex App Server. Both CX variants and CC use the same Manager-backed MCP bridge. Before the first model request, CC verifies mounted required MCP servers/tools (including handoff `task_card_get`/`task_card_submit_result` and catalog-only `builtin` discovery without starting Runner); optional plugin failures do not block chat. Tool steering distinguishes a closed tool window from a settled turn so missed inputs return to the queue and retry on a later tool window or the next turn without resending unacked stdin writes. KIKO records CC tool events with unprefixed names, `mcp` source, normalized `{content, structuredContent?, isError?, details}` receipts, and unchanged redaction for private confirmation/handoff tools; Web adds recognition for current task tool names such as `task_card_start_sub_session`. Pi's native run loop and history format are unchanged. / CC 是 Engine 子进程，无新增 sidecar；两种 CX 与 CC 共用 MCP 桥接，使用 KIKO 的能力包授权。CC 在首个模型请求前按本轮 `RequiredTool` / `RequiredTools` 核验必需 MCP 挂载与目录（交接必检 `task_card_get`/`task_card_submit_result`，`builtin` 仅查目录不提前启动 Runner），可选插件失败不挡对话。插话将「错过当前工具窗口」与「整轮已结束」分开，放回队列后可在同轮下一窗口重试或顺延下一轮，已写入 stdin 未回执的不重发。KIKO 对 CC 工具事件从开始即记录去前缀名称与 `mcp` 来源，完成事件统一为 `{content, structuredContent?, isError?, details}` 并保留真实结构化字段和错误标记，私有确认/交接回执继续脱敏；前端补齐 `task_card_start_sub_session` 等当前任务工具名识别。Pi 原生运行循环和历史格式不变。 |
| State and handoff / 状态和交接 | CC adds its own persistent Session subtree and restores its native session ID across an Engine restart. The two CXs continue to use their respective App Servers and state directories. New task-card handoffs evaluate the receiver's configured model and engine. / CC 增加自己的持久目录，重启后按原生会话 ID 恢复；两种 CX 不合并各自状态。新任务卡交接按接收员工的引擎和模型判断。 |
| Packaging / 打包 | The unmodified pinned CC binary is built for amd64 and arm64 in the Engine image, not the standalone Runner sandbox. / 未修改的固定版本随 Engine 打包，不放进独立 Runner 沙箱镜像。 |

## Runner tool contract / Runner 工具契约

- CC sees `mcp__builtin__Read`, `Write`, `Edit`, `Glob`, and `Grep` with the same
  prefix and native-style schemas. The Runner, not Claude Code's own tools,
  performs the operation. `Edit` makes literal replacements and requires a
  unique match unless `replace_all` is set. / CC 使用上述五个带前缀的文件与搜索工具；
  由 Runner 执行，不开启原生文件工具。编辑默认精确替换唯一匹配，可显式替换全部。
- CC does not mount `apply_patch`; the two CX modes retain it and Pi retains
  its existing tools. All share the five existing Runner Bash tools unchanged.
  / CC 不挂载 `apply_patch`；两种 CX 仍使用 Patch，Pi 保留原工具。五个 Bash
  工具的名称、参数、回执和任务句柄不区分引擎。
- Read retains Runner's existing supported image formats, input limits and PDF
  limitation. The Skill catalogue points CC at `Read` with `file_path`, using
  the same scoped Skill path grants. / 沿用 Runner 的图像格式、大小限制和 PDF
  限制。Skill 指引使用 `Read.file_path`，沿用同一套路径授权。

## Verification / 验收记录

- **CC file projection / CC 文件工具**：固定版 CC 2.1.341 对真实 Runner 调用
  Read、Write、Edit、Glob、Grep，核验模型侧名称和结果，并确认没有 Patch 或原生
  文件工具。Runner HTTP 回归比较 Pi/CX/CC 的 Bash 定义，检查偏移读、单次与全量
  替换、重名匹配拒绝、并发编辑及搜索输出；Go 回归核对 Skill 路径授权。
  / Native CC and Runner HTTP exercised the new tools with a synthetic Messages
  endpoint. Shared Bash schema and existing Pi/CX profiles were compared.

- **Actual Engine and harness processes / 真实 Engine 与引擎进程**：隔离栈使用 Pi、内置 CX（0.175.0）和 CC（2.1.341），分别从真实对话入口回复、通过 MCP 写入 Runner 项目文件；重启 Engine 后三个引擎均继续原会话。模型端为本地协议测试服务，不是线上模型。 / All three replied, wrote a Runner artifact through MCP, and resumed after restart; upstream models were fixtures.
- **Messages and credits / Messages 协议与积分**：`TestClaudeMessagesMatchesPiAndResumesAfterEngineRestart` 使用真实 PostgreSQL、Backend HTTP、原生 Pi 和 CC。CC 用平台 Messages 模型完成回复，核对流水实际扣工作区所有者而非建员工的管理员；工作区 Messages 模型完成回复但不走积分代理，且能重启续聊。平台 Chat Completions 模型不能选 CC。 / Verified the owner ledger charge, no proxy usage for the workspace model, restart continuity and rejection of an incompatible protocol.
- **Tool grants, readiness, and handoff / 工具授权、必需 MCP 就绪与交接**：桥接测试覆盖 JSON / SSE 发现及未授权调用拒绝，CC 原生测试覆盖显式 MCP 以及排除环境中的额外 MCP。新增 `VerifyRequiredServers` 与原生 `system/init` 核验，单测与固定版 CC 2.1.341 实测覆盖 MCP 不可达、缺少必需工具（含交接 `task_card_get`/`task_card_submit_result`）、`builtin` 发现失败（模型端 0 次请求）、`builtin` 仅查目录不提前拉起 Runner、可选插件故障不挡对话以及探活通过后 CC 实际挂载清单核对。真实 PG 回归覆盖接收员工的模型可用性和目标引擎配置；不是人工端到端交接。 / Covers scoped tool discovery and invocation, ambient MCP exclusion, required MCP pre-flight & native init checks (0 model requests on pre-flight failure, lazy Runner discovery, non-blocking optional plugins), and database-backed receiver readiness.
- **Tool events, intermediate replies, and truncation / 工具事件、中间回复与截断**：固定版 CC 2.1.341 实测与 `agent-engine` / `web` / 全链路 E2E 回归覆盖 `Read` 正文展示、`bash_start` 后台运行与非零退出及 MCP `isError` 区分、`task_card_start_sub_session` 委派跳转、`send_task_detail_link` 真实投递状态、`task_card_confirmation_request` / `task_card_handoff` 私有回执脱敏（无私有字段出现在公开事件中）；同时覆盖单条多 block 响应（`text` + `tool_use`）按 `message.id` 聚合后以 `chat_intermediate` 落库、`max_tokens` 耗尽返回 `ErrOutputTruncated`（`model_output_truncated`）且过滤 CC 合成 `API Error` 气泡，以及 `max_tokens` 自动续写恢复成功的场景；不迁移历史数据。 / Verified normalized CC tool events (`Read`, `bash_start` running/non-zero/MCP error, `task_card_start_sub_session` handoff navigation, `send_task_detail_link` delivery status), private confirmation/handoff redaction, multi-block `text + tool_use` `chat_intermediate` attribution, `max_tokens` truncation (`ErrOutputTruncated`) without leaking synthetic `API Error` bubbles, and recovered `max_tokens` continuations across unit, pinned CC, Web, and E2E tests without migrating historical data.
- **In-flight input / 插话**：macOS 和 Linux amd64 的固定版本 CC 原生回归覆盖两种边界，并新增短工具竞态窗口关闭后回队重放回归：错过短工具窗口后同轮进入长工具被准确消费一次，无后续窗口时由下一轮正常消费，已写入 stdin 未回执的不重发。另用真实 KIKO HTTP、PostgreSQL、Engine 和 Runner Bash 实测：插话和 Bash 回执同传给模型，两条输入落在同一个 KIKO Turn；纯生成中追加的输入在另一 Turn 被处理。 / Verified native timing, missed-short-tool retry (same-turn later window and next-turn fallback without resending unacked stdin writes), and actual KIKO turn attribution.
- **Build and contract checks / 构建与契约**：Engine amd64 打包、arm64 构建阶段，以及原生包版本检查已运行；模型选择前端回归、Vue 类型检查和 OpenAPI/MCP 生成一致性单独验证。 / Engine packaging and contract checks are separate from released-image acceptance.
### Workflow matrix / 工作流回归

Test accounts, the database, model endpoints and Runner state were isolated.
The tool calls, employee handoff, Human Request API and harness processes
were real. / 测试账号、数据库、模型接口和 Runner 状态均隔离；工具调用、
员工交接、确认接口和引擎进程走真实 KIKO 链路。

| 引擎 / Engine | 主对话 / Chat | 委派 / Delegation | 交接 / Handoff | 人工确认 / Approval |
| --- | --- | --- | --- | --- |
| Pi | 原生回复、重启续聊 / Native reply and resume | 建卡、启动后台、执行并回告 / Card, background task and report | 原卡转到另一 Pi 员工，读取要求并提交结果 / Same card received and delivered | 指定确认人收到请求，提交决定后继续 / Recipient decides and task resumes |
| 内置 CX / Built-in CX | 原生 App Server 回复 / Native App Server reply | 建卡、启动后台、子会话回复 / Card and background run | 同一卡交给另一内置 CX 员工并实际续跑 / Same card received and run | 任务等待、Web API 批准、原任务继续 / Pending, approved and resumed |
| CC | 原生 CLI 回复；Engine 重启续聊 / Native CLI reply and resume | 建卡、启动后台、子会话完成 / Card and background run | 原卡转给另一 CC 员工并实际续跑 / Same card received and run | 任务等待、Web API 批准、原任务继续 / Pending, approved and resumed |

回归入口 / Test entry points: Pi `TestManagerRuntimeChatEndToEnd`
（主对话与委派阶段 / chat and delegation stages）、
`TestPiTaskCardHandoffEndToEnd`、`TestManagerRuntimeHumanRequestsEndToEnd`、`TestManagerRuntimeTaskCardConfirmationEndToEnd`；
built-in CX `TestCXUserFacingWorkflowMatrix`、`TestCodexResponsesWorkspaceAndPlatformEndToEnd`（同引擎换模型及平台扣分 / model switch and credits）；CC
`TestClaudeMessagesMatchesPiAndResumesAfterEngineRestart`。

本轮 Pi 的长套件在已验证核心委派、回告后，后续扩展阶段触及测试原有 4 分钟总时限；
旧事项接手／验收执行链已移除，剩余旧数据仅供历史读取；新任务卡交接与人工确认不受影响。 / Legacy work-item execution is retired; historical reads and current task-card workflows remain available.
The extended Pi suite exceeded its budget after the required delegation/report
assertions. The old image fixtures still expect a hidden legacy tool and are
separate from the passing task-card handoff.

- **Not covered / 未覆盖**：本地登录 CX 的真实订阅账号、线上飞书/企微、真实人员在浏览器或 IM 中点选确认、真实第三方模型计费、公开 GHCR 镜像发布。 / Live logged-in local CX, live channels, a human clicking approval in a browser or IM, live provider billing, and public image promotion were not tested.

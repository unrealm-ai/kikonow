# Built-in Claude Code / 内置 Claude Code

## Product and authorization

Claude Code is an employee harness, not a model type. An eligible workspace
Anthropic Messages model can be used with Pi or Claude Code; the employee's
harness remains fixed after creation. The adapter uses the workspace's own
model credentials. It does not import a locally signed-in Claude account or
use KIKO platform-model credits. Local and API Codex keep their existing
provider selection.

KIKO still selects system tools by scene and business MCP/Skills from the
authorized input. The two native HTTP adapters share Manager-backed routes;
the bridge filters the model-visible catalogue and checks the same grant on
invocation. Vendor credentials stay behind the Backend relay. The native
Claude Code process does not supply its own shell, file, or ambient MCP tools.
The older work-item compatibility tools do not become available in CC. Codex may deliver authorised MCP schemas through its own deferred search or model-specific tool transport: compare the actual granted and callable tools, not just the first Responses payload.

Claude Code 是员工引擎，不是模型类型。工作区 Messages 模型可以供 Pi 或 CC
使用，员工创建后引擎不变。CC 使用工作区自己的模型凭据，不导入宿主机登录，
也不走 KIKO 平台模型积分。两种 Codex 的模型路由保持不变。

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
confirmation/settlement paths are still used.

Engine 继续按 Session 分配节点临时 cwd。CC 原生配置和历史位于持久 Session
目录的 `cc/` 下，群聊按授权分片；受限轮次和不可恢复轮次不加载普通历史。Pi、
CX 目录不变。业务项目文件仍在 Runner，由现有的项目范围决定共享。

CC 每轮启动无交互模式并重新挂载本轮的授权工具，后续轮次恢复原生 Session。
执行中追加消息按队列处理，不冒充即时插话。停止和任务卡确认沿用 KIKO 链路。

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

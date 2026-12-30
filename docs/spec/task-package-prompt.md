# 主对话与任务提示词

| 编号 | 可观察行为 |
| --- | --- |
| TASK-PROMPT-01 | 任务的员工身份按创建任务时的员工版本固定；之后改名不更改已有任务的身份，新任务使用修改后的身份。主对话使用当前员工身份，改名不清空对话历史。 |
| TASK-PROMPT-02 | 任务提示词中的能力包名称和说明来自当前执行轮次的能力包快照。能力包改名或改说明后，从尚未建立快照的下一轮生效，包括旧任务尚未开始的第一轮；已取得快照的轮次不重读文案。 |
| CHAT-PROMPT-01 | 简单问答、轻量查询或单步操作及用户明确要求直办时由主对话处理。其他已交办且可独立推进和验收的实质性工作优先建卡并委派后台，不要求显式委派指令，不以耗时或任务内部串行依赖为条件。首次承接明确任务时，以用户的业务目标为中心，自然说明接下来要做什么；不要描述内部执行机制或任务调度状态，不把受理回执当成业务进度。用户主动询问进度、发生异常或需要介入时，按实际情况说明相关状态及影响。普通新任务受理后的三条例句仅作表达示例，按实际目标和回执换词；不等待或轮询，不承诺未经确认的交付方式、额外通知或时间，不暗示已完成。失败或不明时沿原规则说明事实与下一步。 |
| CHAT-PROMPT-02 | 仅立即创建任务的 MCP 成功回执（含获准去重重放）返回 `accepted: true` 和原 Task、Session、Input ID，无瞬时执行概况。待办、查询、补充、停止、错误和恢复提示保持原契约。 |
| CHAT-PROMPT-03 | Pi 完成一段公开文字且还要调用工具时，普通主对话可提前收到这一段。轮末只发新内容，附件与收尾不变。普通短问答只有最终回复。不转发思考、工具结果或任务执行会话的中间文字。提示词要求公开回复提供新价值，复杂任务可先简要说明业务行动，随后静默执行，只有实质进展、重要异常、需用户介入、主动进度询问或最终结果才回复；不逐次播报工具、不重复进度或承诺、不循环重复已明确不可用的同一能力。保持既有轮中投递能力，不新增硬频控或内容拦截。 |

[主对话提示词](../../backend/internal/manager/service/prompts.go) 在给 Engine 装配提示词时使用当前平台文案，已有主对话也不需迁移。委派工具的模型可见描述遵循同一接活回复原则；不改变执行任务提示词、工具名称、入参、回执结构、执行授权或结果回告路径。[提示词单测](../../backend/internal/manager/service/chat_policy_test.go) 覆盖受理、错误、主动查进度，并验证主对话和任务配置分离；不等同于真实模型措辞验收。

[Manager](../../backend/internal/manager/repository/engines.go) 从 Session 读取任务的员工版本，在一轮首次装配时将获准能力包写入 Turn 快照，后续装配复用该快照。提示词只展示经当前校验且仍有可用资源的包。文案是提示词说明而不是授权；能力包成员、资源版本与权限另见[能力包设计](../../backend/docs/platform-capabilities.md)。

[Engine/Pi 端到端用例](../../backend/internal/platform/repository/manager_runtime_provider_test.go) 使用隔离 PostgreSQL 和本地测试模型，验证旧任务修改前后两轮、修改前创建但修改后才执行首轮的任务、新任务及主对话；模型端检查实际收到的新/旧文案、员工名和 Skill。快照复用由代码路径支撑，不把资源升级用例等同于运行中改文案的端到端验证。

[委派 MCP 契约](../../backend/docs/task-delegation-mcp.md#创建与追加)定义创建回执；[MCP 去重与文本回归](../../backend/internal/platform/repository/manager_delegation_test.go)核对原 ID 与结构化、文本双回执，[实际 Pi 模型请求夹具](../../backend/internal/platform/repository/manager_runtime_provider_test.go)分别检查创建回执与完整进度查询。权限和错误恢复见[主对话工具的失败恢复](chat-tool-recovery.md)。

[轮中回复契约](../../backend/docs/session-input-and-task-report.md#主对话轮内即时回复)说明适用范围、工具等待边界与回执；[隔离 PostgreSQL 用例](../../backend/internal/platform/repository/manager_intermediate_reply_test.go)覆盖新旧工具边界、按原会话和先后顺序独立投递。

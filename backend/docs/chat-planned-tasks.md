# 主对话待办与执行任务

待办就是一张尚未启动的[任务卡](../../docs/proposal/task-cards.md)。用户说「先记下，等我说开始」时保存待办。用户指定到点自动执行或提醒时，使用[定时计划](chat-schedules.md)的 `kiko schedule`。

## 工具

| 用户意图 | 任务卡 MCP | 处理方式 |
| --- | --- | --- |
| 先记下 | `task_card_create` | 传 `title`、`goal`、`request_key` 和 `defer_start=true`，可附获准的 `files`。返回 `task_id` 和 `planning_version`。省略延迟标记时沿用普通建卡流程。 |
| 还有哪些待办 | `task_card_list` | 用 `business_state=planned` 只列可见、未启动且未归档的待办。先过滤再分页，默认 20 项，最多 50 项，续页用 `next_before_task_id`。省略筛选时只列未完成卡（排除已归档待办）；历史用 `business_state=all` 或 `completed`、`canceled`。 |
| 查这一项 | `task_card_get` | 传 `task_id`。创建人私聊可看保存的 `instruction`、附件引用和版本。群及个人关注者仅看共享摘要。 |
| 改一下，先别做 | `task_card_supplement` | `changes` 只写变化。可以单独补充 `files`，已存附件去重保留。仍为 `planned`，返回新版本。 |
| 现在开始 | `task_card_start_sub_session` | 仅传 `task_id` 和 `expected_version`。沿用保存的要求、附件和预留 Session。普通任务转后台仍传 `instructions`。 |
| 取消待办 | `task_card_stop` | 对未启动卡传 `task_id` 和 `expected_version`，直接变为 `canceled`，不产生执行或完成回告。 |

待办操作的 `expected_version` 使用最近读到的 `planning_version` 字符串。它与执行步骤的 `plan_version`、输入序号、卡片版本各自独立。启动必传版本。补充和取消传入版本时，若卡已变更或已开工，拒绝本次操作。普通已启动卡的补充和停止不传待办版本。

例如，用户说「按货区分组，现在开始」。先查原卡，若仍为 `planned` 且版本为 `"1"`，补充 `changes="按货区分组"` 和 `expected_version="1"`。确认保存回执是同一卡的新版本 `"2"` 后，用该版本启动。若遇到重放、冲突或结果不明，先重新查询并核对当前要求。不要猜版本、另建卡或重新提交整段正文。

## 权限与状态

- 沿用[任务卡查询和操作权限](../../docs/proposal/task-cards.md)。创建人可在能查到卡的普通主对话补充或取消。群内只查询本群关注的卡，关注对象默认只读。附件只允许从原对话转入。
- 启动复用原对话的子会话授权。创建人须在原主对话明确要求启动。服务端重新检查当前输入、会话、员工、渠道主体及绑定代次。系统回告和确认专用轮不授予启动权限。
- 建卡事务保存要求、创建人、默认关注对象和预留 Session。未启动时没有执行 Input、Turn、模型快照或沙箱，不占执行容量。通用输入在服务和数据库两层受限。归档后不能启动。
- 启动锁定原卡并核对版本，用当时可用的模型配置生成唯一首条执行输入。配置不可用则回滚。相同输入的相同请求重放只返回原任务。同一待办不能启动两次，已取消的待办不能启动。
- 执行提示词根据实际启动记录说明等待启动的条件已经满足。独立审批、指定人确认、期限及其他约束仍然有效。启动受理只说明已入队，后续按普通任务回告。

## 查询与追加回执

`list_sessions` 的 `planning_state`、`execution_state`、`latest_turn_status` 三项独立筛选按 AND 组合，游标绑定完整筛选及访问范围。轮次 completed 不代表业务事项完成。

`get_session` 保留执行状态、最新/指定 Turn 和可靠结果分页；另返回当前 `input_revision`，默认最新或 `input_id` 指定的输入回执。Manager 为已启动任务的追加确定来源 Input、去重键和输入版本，在事务内检查后写入；相同来源、目标和正文及有序路径重试返回原回执。

回执 `recorded=true` 只说明平台保存，`delivery=pending` 表示仍等待或尚无明确投递证据；`received` 只对应原生上下文已 committed；`unknown` 表示投递结果不明；`not_received/not_delivered` 表示明确缺席或未送出的取消/拒绝。`application=unconfirmed` 始终不声称模型语义上应用了指令。输入 seq 是输入版本，待办 planning_version 是规划 CAS 版本，二者不混用。查询、重放均重新核验权限。

对选中的 Turn，`get_session` 额外返回有序的 `supplement_receipts`，按输入序号排列，最多 100 条，更多时 `supplement_receipts_truncated=true`。它是按本轮实时查询的输入回执，不包含后来排队的输入、同批历史或系统上下文；已进入原生上下文仍不等于模型按要求修改了结果。

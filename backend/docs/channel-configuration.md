# 员工渠道配置与 Hub 同步

首批仅飞书，人员身份使用本应用 open_id，不要求或自动绑定 Web 账号。配置管理仅工作区 owner/admin；渠道凭据按员工独立持久化，使用统一根密钥派生用途密钥 AES-GCM，加密关联工作区/员工/连接。普通管理查询只返回 has_secret，不返回密钥。

## 管理与版本

飞书与钉钉的扫码绑定和手填绑定使用同一员工使用策略投影。迁移 57 将已有渠道的实际使用范围与员工页配置对齐。飞书及钉钉登记取得凭据后的检查和提交在后台推进。飞书已绑定应用的当前权限使用持久租约周期检查，结果按凭据代次发布。目录首次同步在可信来源可用后自动开始，成功后每 15 分钟刷新，未通过时按一分钟复查。目录范围变化后的完整快照替换旧版本，明确拒绝时撤下旧权限证据。

`GET/PUT /api/v1/workspaces/{workspace_id}/agents/{agent_id}/channels/feishu`。首次 GET 返回 404 channel_not_configured。PUT 完整提交 trigger/history/access，version 首次为 0，此后为 config_revision；省略 app_secret 保留密钥，切换 app_id 必须提供新密钥。

- config_revision：任一配置写入的乐观锁版本。
- connection_generation：凭据替换、应用身份变化或连接启停时提升；仅应用变化清空已确认租户及机器人身份；同应用 Secret 轮换保留身份 pin，新凭据观察到不同租户或机器人时拒绝应用；旧事件与旧身份不得继续使用。
- identity_epoch：仅 App ID 换绑时提升，换回原 App ID 也不会复用此前 epoch。Manager 会话/主体以 epoch 与已确认租户联合隔离；普通 Secret 轮换及启停不切断同租户身份历史。
- rules_version：trigger/history 改变时提升，不为单纯关键词修改重连或轮换凭据。
- trigger：mention、keywords、regexes 为 OR 条件，正则按 Go RE2 语法检查；飞书群本地过滤，私聊不使用此过滤。
- access：mode 为 all/allowlist/denylist，allow_ids/deny_ids 为该应用 open_id，拒绝名单始终优先；可加 allow_chat_ids/deny_chat_ids，空群白名单不额外收窄。默认人员 allowlist 为空，拒绝私聊业务使用。group_members_enabled 默认 false；显式开启后群成员不受私聊白名单限制，但人员黑名单与群范围仍优先。
- history：limit 为 1–100；启用时按上次有效触发之后、本次之前补读，最多 limit 条，首次取近期；Reader/Manager 联调与失败降级须单独验收，保存开关不等于真实飞书历史已验证。

保存配置不表示凭据已验证或长连接在线。身份由 Hub 官方 API 和已认证事件确认，applied 报告只能精确匹配当前三版本，身份首次 pin 后不可被不同值覆盖。员工停用由 Manager 返回固定业务提示，不混同渠道连接禁用。

## 三渠道权限状态展示规范

本节是飞书、钉钉、企业微信共用的 UI 设计规则。各渠道使用各自的权限码、授权方式和诊断证据；本节不声明三家当前界面均已实现。

- **权限详情列表**：逐项展示权限名称、权限码（提供方有定义时）、必需或可选、当前检查状态。必需和可选权限的「未授权」「未检测到授权」「状态未知」都要明确标出，不隐藏。明确拒绝或明确返回未授权时显示「未授权」；成功取得完整清单，但目标权限不在返回范围内时显示「未检测到授权」；查询失败、清单不完整或证据无法判定时显示「状态未知」，不把未知说成已拒绝。
- **渠道页权限标签**：仅必需权限未授权、未检测到授权或状态未知时提示；列出实际影响的权限名称和准确权限码，提供申请指引，有明确授权入口时提供链接。状态未知时说明尚未确认，引导核对，确认未开通再申请，不能声称平台已拒绝。无需提示已满足的等效权限；多个权限任选其一即可时，指引优先申请满足能力的最小权限码。
- **可选权限**：问题只在详情列表展示，不让渠道页权限标签告警，也不改变连接或正常聊天状态。比如飞书「原消息接收反应」缺权限时只跳过添加表情，基础收发照常。
- **验收**：三渠道分别覆盖必需权限缺失、必需权限未知、仅可选权限异常、必需权限全部满足四种情况。核对详情逐项状态、权限标签是否出现、所提示的权限码与实际渠道是否对应，以及可选权限异常不会触发顶部提醒。

飞书的「确认卡按钮回调」和「原消息接收反应」都是可选项。扫码默认仍请求 `card.action.trigger` 与 `im:message.reactions:write_only`；请求不代表已生效。KIKO 不自动验证回调是否已发布，权限详情显示状态未知和飞书配置入口，不当作缺少必需权限，也不拦截发卡。人工确认默认用卡片；卡片不支持该题型或被飞书明确拒绝时，发完整文字。如果卡片已发出但按钮不可用，可用聊天文字答复，不影响普通聊天和仅跳转的任务详情卡。表情仍只在检测到任一等效写权限时添加。

## 内部协议

专用 `KIKO_HUB_TOKEN` 至少 32 字节，独立于 Engine token；内部端点拒绝 Cookie/Origin，不对浏览器开放。GET `/api/internal/v1/channel-bindings` 返回一致全量快照 snapshot_revision 和 items（含凭据，必须禁止缓存/日志）。POST `/{id}/applied` 回报三版本及 applied/connected/disconnected/failed 状态、固定 error_code，可携带 observed_tenant_id/observed_bot_open_id 首次绑定身份。

Platform 配置与全局通知钟在同一事务保存。后台向 `KIKO_HUB_CONTROL_URL` 的 `/api/internal/v1/channel-bindings/refresh` POST `{revision}`；202 只表示通知被接收，不代表配置已应用。通知失败保留待发版本，一秒周期尝试；Hub 启动及周期全量拉取兜底。Hub 仍依赖 PostgreSQL 选主和迁移，不直接查询 Platform 渠道配置表。

Hub 状态为观察值，不作为准入授权依据；三版本 CAS 不能严格排序同一配置的旧 leader 在途状态报告。失锁取消在途请求，晚到在线状态不证明当前可用。精确的跨 leader 状态序列协议尚未实现。

## 验证边界

已新增合成密钥、独立 PostgreSQL 测试覆盖：加密/不回显、独立版本、保留或替换密钥、乐观冲突、跨工作区密文不可解、权限拒绝、一致快照、持久通知、状态旧版本拒绝、身份首次 pin、内部 Cookie/Origin 拒绝。真实飞书应用权限、审批与消息收发需独立真实租户验收，不能由配置保存成功推断。

当前 Hub 为每个员工绑定启动独立飞书连接，尚无同应用共享连接和多员工路由规则。因此暂时在串行配置事务内拒绝同一 app_id 的第二条 enabled 绑定，返回 channel_app_binding_ambiguous；可以先保存禁用配置。此限制用于防止消息错路由，不是飞书平台固有限制，也不是长期业务唯一约束。未来定义共享连接路由后可替换该检查。

飞书权限诊断只读取授权范围首页，与通讯录同步使用相同的 ID 类型和每页 50 条参数。飞书曾对每页 1 条返回 HTTP 500（业务码 `2200`），同一凭据改用每页 50 条即可正常读取。明确拒绝标记通讯录访问失败；服务端异常、限流和不可解析的响应只标记「尚未确认」与 `feishu_directory_check_unavailable`，不会冒充权限缺失，也不会判定就绪。诊断通过不等于全量同步完成，成员和部门数据仍由同步任务独立验证。


## 渠道能力与默认业务能力包

消息、附件收发和已授权群历史属于基础渠道能力，不进能力包。文档、表格、知识库、妙记、会议、待办、审批、日程等各自复用可独立安装的业务插件，不在 Event Hub 另写一套专用工具。

- 新保存且启用的绑定自动生成一个员工/渠道包；已有绑定在渠道页可手动创建。重复操作打开此绑定的能力包，补充已接入的兼容插件，不改变已有的启停、范围或版本。独立安装的包不被接管。
- 新包私聊、群聊、触发器默认开启，继承员工使用范围和空黑名单；不自动授权交接。业务插件由渠道目录维护，可以调整包的名称、描述、启停和使用范围，不在渠道包内另填应用密钥或任意添加第三方插件。
- 授权快照只固定插件版本、绑定引用、身份代次和凭证代次。后端在专用中继读取同员工、同工作区的绑定，凭证不写入插件账号、模型配置或日志。停用、换绑、轮换后拒绝旧引用；新请求可重新取当前有效绑定。不回退到其他账号，不代表已经开始的远端调用可撤回。换绑新应用时，同一事务停用旧身份的能力包、为新身份创建默认包；不复制旧权限，旧包不可再次启用。同应用轮换密钥、开关绑定不创建新包。只在外部平台停机器人不改变 KIKO 包配置。
- **飞书**：机器人用应用凭证。云文档使用 `fetch-doc` 读取、`list-docs` 列知识空间节点的文档，不包含仅用户授权的全文搜索 `search-doc`。其余使用独立的表格、知识库、妙记、会议、待办、审批、日程只读插件。不存在公开权限等同于品牌全员授权的假设；具体资源仍需飞书应用已获准查看。审批只返回状态元数据，不读取表单和附件。
- **企微**：文档、表格、智能文档、会议与纪要、待办、日程可作为官方独立插件配置。企微 CLI 绑定可能承载授权人的业务权限，服务发现不证明当前凭证是独立机器人身份，因此不将这些工具默认共享给群或触发器。不把智能文档当作知识库；本协议未验证知识库和审批工具。
- **钉钉**：钉钉文档、表格、AI 表格、知识库、日程、闪记和已有待办使用各产品独立授权的专属 MCP URL，不复用机器人 secret。应用审批状态、会议元数据可用企业应用凭证，进入默认包；依赖未验证操作人身份的文档、表格、知识库、闪记、待办和日程不为机器人自动开通。

### Business plugins and credentials

Messaging, attachment transfer and authorized group history stay in the channel transport. Documents, sheets, minutes, calendars and other business functions are standalone plugins. The bot-backed package contains only plugins that accept the linked bot's authorization. New enabled bindings create the package automatically; an existing binding can create or reopen it manually. Rebinding a different bot retires the old package and creates a new one with the current defaults; toggling the same binding or rotating its secret does not create a new package. The package references the current binding, without copying secrets or requesting a second sign-in. Workspace and employee scope, the pinned binding version and upstream resource permissions still apply. Feishu document reads, workbooks, Wiki, Minutes, meetings, tasks, approval status and calendars use the app identity and honor vendor resource permissions. WeCom CLI APIs may use a human grantor’s privileges and are standalone rather than enabled by default. DingTalk approval status and meeting metadata can run with app credentials. Documents, sheets, AI tables, Wiki, calendar, minutes and to-dos use their own delegated MCP URLs as standalone connectors.

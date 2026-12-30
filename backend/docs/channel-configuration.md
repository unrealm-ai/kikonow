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


## 渠道默认业务能力

消息、附件收发和已授权群历史继续走现有系统链路，不进能力包。支持绑定授权的飞书和企微可直接提供相应业务能力，不再自动或手动创建渠道包，不要求再填机器人凭证。已自定义、停用的旧包保留原范围；独立安装的插件不迁移、不删除。

- **飞书**：支持 authsidecar 的进程和 Podman Runner 镜像均预装官方 `lark-cli`，可在准入的普通聊天或任务中通过现有 Bash 调用。后端仅用本员工绑定的机器人访问凭证，通过当前执行窗口校验，实际密钥和飞书访问令牌不下发到沙箱。代理不按 CLI 子命令分流：允许机器人查询已加入的群、搜索可见群和通讯录员工、向指定成员或群主动发送飞书支持的消息，以及为主动发送上传图片和文件。查询聊天消息、下载聊天附件、认证和应用管理接口仍不开放。主动发送与平台的正常回复是独立链路。个人账号专属命令（如 `docs +search`）不会因绑定而获得授权。机器人可用 `drive +search` 查询已授权的云文档和知识库，仍需开通 `search:docs:read` 和相应资源权限；不能查聊天消息。
- **飞书兼容**：渠道绑定不再自动下发飞书办公 MCP；旧镜像未安装托管 CLI 时不回退。独立安装的插件保留，消息和附件收发不变。
- **企微**：受支持的进程和 Podman 镜像默认安装官方 CLI 与 KIKO 的 `wecom-cli` 入口。只在已准入的普通聊天或任务里，按当前企微机器人绑定取得短时 token，仅传给官方 CLI 子进程，不下发 Bot ID 或 Secret，不写入凭证文件。没有准入绑定时仍能找到命令，但不注入使用说明，也拿不到 token。命令入口拦已知的聊天消息查询子命令；这是命令过滤，并不隔离持有 token 的进程对企微的网络访问。普通消息收发、消息查询和聊天附件沿用系统链路。文档、表格、智能主页、会议、待办、日历默认走 CLI，不随绑定挂载办公 MCP，也不自动回退。独立平台插件仍可单独授权后加入能力包。
- **钉钉**：绑定只提供原有渠道能力，不自动挂载审批状态或会议查询。文档、普通表格、AI 表格、知识库、日程、闪记和待办使用钉钉官方托管 MCP，按产品单独配置授权地址，使用其授权用户和组织的身份，不复用机器人或企业应用凭证。不维护工具名白名单，模型工具及参数定义使用当前授权连接返回的全部 MCP 工具。

换绑、轮换或停用后，旧代次不可用于新调用；外部服务已经执行的调用无法撤回。扫码新建或补权限仍使用统一清单，权限是可选授权而非工具已获准的证明。找人、找群和主动发消息所需的通讯录、群查询、机器人发送和消息资源权限已在清单中，实际可见范围和发送资格仍由飞书判定。

### Default channel capabilities

Messaging, attachments, and authorized group history use the original channel transport. Compatible Feishu and WeCom bindings expose approved business integrations directly; no channel capability package or second credential entry is needed. Existing customized or disabled packages and separately installed integrations keep their controls.

- **Feishu:** Compatible process and Podman Runner images include the official `lark-cli`; admitted chat and ordinary-task windows can use it from the existing shell. Backend adds the bound bot's tenant token to approved upstream requests only. The shell receives temporary execution authorization, not the Feishu app secret or Feishu token. The bot can list its chats, search visible chats and directory employees, proactively send Feishu-supported message types, and upload images or files for those sends. The relay still blocks reading chat messages, downloading chat attachments, credential exchange, and app administration. Proactive sends do not use the platform's normal reply transport. The user-only `docs +search` command remains unavailable. The bot-capable `drive +search` is limited to cloud documents and Wiki, needs `search:docs:read`, and cannot search chat messages. Feishu still applies resource permissions. There is no automatic MCP fallback. Independent plugins are unchanged.
- **WeCom:** Supported process and Podman images include the official CLI behind KIKO’s `wecom-cli` entry point. Only admitted chat or ordinary task inputs with a linked bot can obtain a short-lived token for the CLI child process. The Bot ID and Secret stay in Backend, and the token is not written to a credential file. Without an admitted binding the command is installed, but it receives no instructions or token. The entry point blocks known chat-message query subcommands; this is command filtering, not network isolation for a process holding the token. Normal chat messages, lookups and attachments keep the system transport. Documents, spreadsheets, smart pages, meetings, to-dos, and calendars use the CLI by default, without mounting or falling back to bot-bound business MCP. Standalone platform plugins can still be authorized separately and added to a capability package.
- **DingTalk:** Binding provides the existing channel features without auto-mounting approval or meeting lookup. Documents, Sheets, AI Tables, Wiki, Calendar, Minutes, and To-dos use DingTalk-hosted MCP. Each product needs its own authorized URL and uses the authorizing user and organization, not the bot or application credentials. KIKO uses every tool and its schema as advertised by the authorized connection, without maintaining a tool-name allowlist.

A new credential generation invalidates old requests. The existing new-binding and permission-supplement list includes the directory, chat discovery, bot send, and messaging resource scopes. Feishu still decides which recipients are visible and reachable.

### 企微业务权限巡检 / WeCom business permission health

业务授权与机器人长连接状态独立。Event Hub 每 15 秒领取最多一条到期检查，Backend 按绑定、连接代次、配置版本及身份代次持久化各只读操作的检测状态。首次身份验证或换绑后立即满足领取条件，正常完成后间隔 6 小时；未执行完的办公探测 10 分钟后补查。页面管理员可以立即复检。群历史只对当前仍获准且七天内已成功受理过消息的群做最小时间范围的只读请求，并在请求前复验租约和群权限；没有合格群时不推断消息权限。通讯录与文档用固定测试关键词，会议、待办、日程查询受限页/时间范围；不写入、不发送消息，不保存上游业务正文。

明确的 850003（授权过期）、850002（未授权）、853006（企业不支持）分别标示，网络或协议不符不伪装成授权错误。临时检查失败不会覆盖已确认的授权异常；最近失败时间单独展示。实际 Hub 群历史/列表请求和 Backend 联系人搜索中的明确权限拒绝补充状态，不阻塞消息或查询原有回执。办公 CLI 授权以周期检测为准，读取成功不等于写入权限或任意资源授权。仅员工管理权限可查看和触发复检。

Permission health is independent of bot connectivity. The elected Hub claims revision-fenced read-only checks; Backend persists only per-operation status, error codes and timestamps. Checks run after verified binding/rebinding, every six hours, or on a manager-requested refresh. Group history requires a currently authorized recent accepted group and a fresh authorization check before requesting data. No results, message bodies, or credentials are retained. Explicit permission denial, expiration and organization restrictions are distinguished from transient failures; a transient failure preserves previously confirmed authorization problems. A successful read does not establish write access or access to every resource.

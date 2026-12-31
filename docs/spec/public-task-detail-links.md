# 任务详情链接与共享 Web 详情

本功能打开既有执行 Task Session，不新建会话。飞书、钉钉、企微可发外部详情链接；登录态 Web 对话使用自身任务详情，消息中不发 bearer。任务导航／任务中心、对话内任务和 token 页面共用详情与执行过程组件，分别使用登录态接口和限定到该任务的 token 接口。三入口共享[任务状态摘要](../../backend/docs/task-records.md#详情页状态摘要只读)：登录态显示获准的交接和送达摘要，不跳转接手任务；token 页未登录时仅展示标题、状态、进度阶段与已确认送达的回告摘要，通过状态 SSE 实时更新；登录具备该任务访问权的账号后，再通过执行事件 SSE 与产物接口展示完整执行过程与产物。

| 编号 | 行为 |
| --- | --- |
| TDL-01 配置 | 严格按已保存的任务链接地址与发送开关生效，两者同时有效才签发。设置由平台管理员读写，保存检查版本；默认地址为空、勾选开启。地址为空时界面置灰但保留勾选值；不回退到部署 Origin。接受显式 HTTP/HTTPS DNS 或 IP Origin，可附端口和根斜杠，归一化、不探测网络。关开关或清空只阻止新签发和未送出投递，不自动撤销已发链接。 |
| TDL-02 签发 | `/tasks/<token>` 是可转发的持有凭证，默认 72 小时，不以 token 换发 Cookie、不续期，不暴露内部任务路径。数据库存随机凭证摘要，同一任务允许多个独立 grant。仅持 token 未登录只可查看任务摘要（`detail_access=login_required`）；完整执行过程、产物列表/下载与写操作须同时携带有效登录 Cookie 并通过工作区/任务访问权校验。外部群只读；同一个有权限的原渠道发起人从私聊发卡才可获得可写范围，否则不提权。操作记为某 grant 提交，发送目标与原执行授权主体分别记录；无法单由 bearer 判断实际点击者。 |
| TDL-03 分级可见与执行过程 | 仅持有效 token 未登录（`detail_access=login_required`）或已登录但无该任务访问权（`detail_access=forbidden`）时，快照与状态 SSE 仅返回标题、状态、进度阶段及已确认送达该目标会话的回告正文（`activities` 不含工具步骤、轮次进展、私有结果摘要或用户输入），`artifacts` 为空且隐藏写控件；请求 `/execution`、`/execution/stream`、`/artifacts/{artifact_id}` 与写接口返回 `401 login_required`（未登录）或 `403 task_detail_access_denied`（无权限），与 `404 task_detail_link_unavailable`（链接无效/过期/已撤销）严格区分。已登录且具备该任务访问权（`detail_access=full`，校验有效工作区成员及 Web/群或员工访问策略）时，普通私聊、群聊以及定时与 Hook 结果通知的链接均读取其唯一 Task Session 的 Web 同口径执行历史、工具参数／进度／结果及失败事件。定时与 Hook 链接需确认送达才激活，始终只读；详情显示当前 Session 状态，通知仍保留原回告正文。后端只从 grant 解析 Session；来源轮次不限制详情读取范围，链接不授权其他执行 Session、关联任务、工作区 API 或任务列表。登录 Web 和已授权 token 页均从最新位置查看整个 Session，向上加载较早事件；从历史回报打开也不按来源轮次筛选执行流。窄屏在完整详情态一次显示执行流或产物与状态，查看产物后可回到原位置，详情组件不因切换而重新订阅。迁移 101 撤销旧链接；仅新版签发的完整执行授权可读。 |
| TDL-04 产物与实时 | 该 Session 内已完成且结果明确的执行轮次，其任务产物仅在已登录且通过任务访问权校验后可列出和下载（未登录返回 401，无权限返回 403）；不属于授权 Session 的产物拒绝。文件下载后再次核验 grant 与登录访问权。状态快照 SSE 与执行事件 SSE 分开；执行历史和流复用登录态的可靠事件与分页，从绑定 grant 与当前登录主体的游标断点续读。过期、撤销、退出登录或失权时停止执行推流并拒绝新读写。 |
| TDL-05 两种写入主体 | 登录态补充和停止以当前登录账号及既有会话、工作区和 Web 使用权限裁定；保持既有 TaskSpace 授权规则，不为停止增加能力包检查。可写 token 的补充、停止和继续同样要求当前浏览器携带有效登录 Cookie、具备该任务访问权并通过 CSRF 校验，随后以原任务发起人的原渠道身份执行，不使用访问者身份或投递目标；每次核验 grant、登录访问权、来源及当前授权。未登录、无权限或只读 token 隐藏写控件，直接调用亦拒绝。 |
| TDL-06 挂起、停止、继续 | 人工确认或事项交接挂起时，两类详情均按各自权限接收排队补充，不代答、不撤回或解除挂起；在同一 Session 锁内拒绝从两类页面停止（`task_waiting_for_action`），登录态 Web 的直接任务归档同样受该保护，避免借其内部停止取消挂起工作；token 不提供归档入口。不改变普通 IM MCP 停止和上层会话生命周期编排。普通 token 补充默认 steer。停止后须有停稳证据、匹配停止版本并显式继续，才可在原任务新开轮次；迟到普通补充、陈旧双标签及未知停止或工具副作用不自动继续。幂等重试不重复追加或二次停止。 |
| TDL-07 上下文与回告 | 成功接受网页追加或继续后，以真实 Input 关联原来源主对话的非触发系统记录；未受理不记为成功。原任务真正回告按原来源路由，并按源 Input 幂等，不因网页提交者或卡片收件目标改路由。记录只标明统一业务 `task_id`，附 JSON 引用的原文；显式继续注明已提交新一轮。新主动回告同样只以 `task_id` 定位业务任务。无 bearer，不独立开轮，也不把此系统 Input 当作用户授权。 |
| TDL-08 发卡与降级 | 普通外部渠道用户轮与主动回告轮在有效配置下可用 `send_task_detail_link(task_id, text?)`；登录态 Web 不用此工具。用户轮限本对话已启动且有权限的普通任务，不按历史投递去重。主动回告轮限可信根关联的本回告普通任务，拒绝任务不匹配、未过期的已送达或待核对投递；回执分别说明原因。平台生成授权链接，不允许模型拼 URL 或指定目标、权限。渠道优先卡片，有兼容限制或明确拒绝时降级原说明加同一链接，未知不重发。工具回执不返 URL；确认送达后记录「已发送任务…的详情链接」为非触发系统 Input，实际投递形态仅用于内部核验。 |
| TDL-09 混版与触发 | 新 Hub 在领取普通投递、授权触发通知时声明支持任务详情；旧 Hub 不领取新卡片类型，也不会收到触发通知链接。普通卡片的待发链接加密短期保存、在已授权的发送阶段交付，终态清理。较新的 Hub 在授权触发通知时另声明结果卡片能力；只支持附链接的版本保留原文加链接。 |
| TDL-10 主对话任务编号 | 从创建回执、列表、查询、发卡、补充/停止到静默记录及回告，统一使用业务 `task_id`。Manager 在原授权范围映射到执行 Session；不要求模型选择执行 Session ID。Engine、Runner、内部路由与登录态 Web API 继续使用原有执行 Session，轮次和输入标识仍各自独立。 |
| TDL-11 Hook／定时结果卡片 | 具备只读详情资格的已完成执行结果，在飞书、钉钉、企微以原生卡片承载原回告正文，另提供「查看任务详情」。卡片不适用或明确未发送且允许降级时，改发原文和同一链接；已受理或未知不补发。若不能签发或附加链接，保留原通知。正文来自对应群主对话的回告轮，事件来源信息只注入回告 input，发送时不追加系统标题；Web 仅发送员工文本。详情链接不进入模型上下文。已确认回执不再生成第二份结果输入。固定提醒维持原样。详见[群主对话生成回告](../../backend/docs/trigger-notifications.md#群主对话生成回告)。 |
| TDL-12 普通任务回告承载 | 主动回告工具带非空说明时，由该投递承担本轮文字回告，不追加系统标题，不再额外提交同一正文；附件投递不变。无说明或工具拒绝时，保留普通文字回告。带正文投递明确失败，或旧 Hub 不认领且超过 1 分钟时，保留原说明作为普通文字回告；已受理或未知不发送重复正文。支持正文的 Hub 通过内部能力头认领。 |

任务分享页顶部与未登录摘要区提供独立的「登录 KIKO」入口，在新标签页打开同源登录页 `/login`，仅通过 `lang` 参数传递当前界面语言，原任务详情保持打开。该入口不携带任务标识、token 或来路地址；完成有权限账号的登录后返回或刷新当前页，同源请求会自动携带 `kiko_session` Cookie 解锁该任务的完整执行过程与产物，但仍不开放任务分享页的任务列表或跨任务跳转。

工具成功返回 `accepted` 表示 Manager 已持久接收投递请求。渠道照旧异步尝试原生卡片，确认卡片格式不可用才降级同一链接。调用结果不返回投递状态或可访问 URL；主对话不重复发送或复述渠道回执。无法确认的渠道结果仍保留在投递回执中，不将其标为已送达。

## 部署与验证

- 迁移 101 随 Event Hub 先执行，再更新 Backend 和 Web；既有有效链接无需重签即可生效新的分级权限收紧。仅持链接未登录只能查看任务状态与已确认发出的回告摘要；工具输入输出、执行细节与产物须登录具备任务访问权的账号后方可查看。公网用 HTTPS。内网单机允许 HTTP/IP:端口；HTTP 不加密，客户端要能实际访问该地址。首次打开路径含持有凭证：应用设置禁缓存、禁索引、无 referrer；浏览器同源 API 请求使用 `credentials: 'same-origin'`、拒绝重定向，写操作携带 CSRF 保护头。启用前必须依照[反向代理说明](../deployment.md#nginx-反向代理配置示例)确认所有入口不记录 `/tasks/` 原始路径或 bearer，且不缓冲 SSE；应用头不能替代代理、CDN 或 APM 配置。
- [外部详情 OpenAPI](../../backend/contracts/modules/manager/public-task-detail.yaml) · [管理员设置 OpenAPI](../../backend/contracts/modules/platform/task-link-settings.yaml) · [发送详情链接工具契约](../../contracts/mcp/send_task_detail_link.json)。
- 隔离 PostgreSQL 与 HTTP/SSE 夹具：[设置权限和并发](../../backend/internal/platform/repository/task_link_settings_test.go)、[实例、有效期、来源与触发目标](../../backend/internal/platform/repository/task_detail_grants_test.go)、[详情、挂起禁停、原渠道补充和撤销续接](../../backend/internal/platform/repository/task_detail_page_test.go)、[外部投递和非触发同步](../../backend/internal/platform/repository/task_detail_delivery_test.go) 已通过针对性验证。
- [渠道协议及混版](../../event-hub/internal/channel/task_detail_delivery_test.go) 的供应商夹具覆盖三家卡片编码、确认拒绝后的降级、结果未知不重发及旧 Hub 兼容；Event Hub 隔离全量竞态、lint、构建通过。Web [共享入口、只读控件、快照恢复](../../web/test/public-task-detail.test.mjs)、[模型工具清单隔离](../../backend/internal/manager/mcp/taskdelegation/catalog_test.go) 的针对性测试及 Web 构建通过。[应用首屏安全头](../../backend/internal/app/task_detail_landing_test.go) 有专门用例。已用 Chrome 在纯 HTTP 的本地浏览器夹具验证只读隐藏、Bearer 与文件下载、SSE 更新、普通补充、挂起时可补充但不可停止，以及停稳后的显式继续按钮。该夹具不连接真实 Manager 或 IM；真实渠道客户端打开详情 URL、目标部署的外部代理日志配置尚未验收。
- 统一任务 ID 验证：[MCP 参数、结果和旧选择器兼容](../../backend/internal/manager/mcp/taskdelegation/task_identity_test.go)、[真实 PostgreSQL 委派](../../backend/internal/platform/repository/manager_delegation_test.go)、[回告任务标识](../../backend/internal/manager/repository/task_report_identity_test.go)及[登录态历史与现行编号导航](../../web/test/manager-conversations.test.mjs)。旧存量历史不改写，历史事件仍可打开原任务。
- TDL-11：[三渠道卡片正文、同链接降级与未知回执](../../event-hub/internal/channel/trigger_result_card_test.go)、[飞书锚点](../../event-hub/internal/channelhistory/anchor_test.go)夹具及新版 Event Hub 全量 race 通过。Manager [隔离 PostgreSQL 专项](../../backend/internal/platform/repository/task_detail_delivery_test.go)通过，覆盖 Hook／定时结果卡片和链接回执、旧 Hub、未启用、飞书不触发且无 bearer 的结果记录；[既有 Web、unknown 回归](../../backend/internal/platform/repository/trigger_notifications_test.go)通过。真实渠道客户端显示、链接跳转尚未验收。

- TDL-08／12：[真实 MCP 与隔离 PostgreSQL](../../backend/internal/platform/repository/task_detail_report_delivery_test.go)覆盖用户轮不去重、同会话错任务拒绝、回告并发占位、有效链接去重和过期重发、异常用户追加不改变回告根、未知不重发、失败或旧 Hub 不认领保留正文；[三渠道测试](../../event-hub/internal/channel/task_detail_delivery_test.go)覆盖正文、同链接降级和未知回执；[Web 对话历史组件测试](../../web/test/manager-conversations.test.mjs)确认显示新工具名且入队不等于送达。

### 免登录执行过程回归

- [PostgreSQL／真实 HTTP 流](../../backend/internal/platform/repository/task_detail_page_test.go)：群聊只读 grant 在工具结果写入之前收到工具开始事件；用事件游标续读结果与下一步；另一个 grant 不能使用原游标；撤销后关闭流。旧授权不可读取；同任务产物可下载，其他会话的产物不可下载。
- [定时与 Hook 通知](../../backend/internal/platform/repository/task_detail_delivery_test.go)：只有确认送达后可用，覆盖来源轮前后的工具事件和 Session 事件、同 Session 产物；其他 Session、过期或撤销后均不可访问。
- [Web 回归](../../web/test/public-task-detail.test.mjs)：工具卡片在免登录页逐步渲染，结果更新同一张卡片；重连使用执行游标，撤销时清空页面。另用隔离 Chrome 和模拟 SSE 验证实际构建的页面、只读下载及可写补充；未连接真实渠道。

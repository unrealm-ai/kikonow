# 飞书扫码接入

接入登记属于 Platform；不调用 Engine。已有渠道配置、身份代际及 Hub 同步仍见 [渠道配置](channel-configuration.md)。登记 `connected` 只表示已验证并保存配置，不等于 Hub 长连接在线或真实消息已收发。

## 等待与检查

`/api/v1/workspaces/{workspace_id}/agents/{agent_id}/channels/feishu/registration` 的 GET 查询状态；POST 使用 `Idempotency-Key` 创建登记。登记下 `poll`、`retry`、`cancel` 均为 POST。工作区 owner/admin 授权及发起管理员归属在状态写入前重新校验。

后台每秒从数据库读取到期登记，最多 4 个并发；页面 GET 只查询原登记。同一授权受飞书返回时间和平台 10 分钟上限约束，刷新、退出或换 Backend 都不创建新登记。后台在外部调用前用数据库登记版本、30 秒租约认领；请求本身最多 15 秒，过租约后其他实例可用同一个加密 device code 继续。登记仍有效时禁止另建或取消，同一发起人重复请求会读回待授权登记。实际过期后可立即手动发起新的扫码登记，不另设冷却；结果未知时先提示核对飞书是否已创建应用，核对后可手动重试，不自动发起；如果已有查询在途，先等待本次查询结果，防止丢失刚返回的凭据。

- `awaiting_confirmation` 按提供方间隔兑换；pending/slow_down 仍是同一次授权。
- `credentials_saved` 密钥加密保存在登记中；基础检查成功才原子创建渠道绑定并清除登记密钥。
- 基础接入仍待完成或全员通讯录设置仍待处理时，后台按持久化的 5、10、20、30、60 秒退避时间推进，浏览器只读进度。持久租约与登记版本防止多副本重复检查，进程退出后可接续。认证失败、绑定变化、应用已占用或发起管理员撤权会阻断登记复查。已绑定应用的常规权限状态由独立任务只读观测；只有扫码或补权限实际申请了可用范围权限时，获批后才执行可用范围写入。
- `auto_check`、`next_check_at`、`check_attempts`、`auto_retry_blocked` 为可选字段。GET 不调用外部接口。
- 关闭页面只退出查看，不取消后台等待。有效期内取消请求会被拒绝；到期仍保留历史登记，仅清理无用的临时授权。绑定及已保存的凭据不受扫码授权过期影响。
- 诊断失败时，页面展示失败步骤和飞书返回的错误码、消息。旧登记只有本地错误码时，点击“重新检查”可更新诊断。自动检查已停止时页面停止轮询。
- 原登记过期后，已保存凭据、尚未绑定且检查失败的登记支持显式“重新授权”。创建请求携带旧登记的 `replace_registration_id`，在同一事务中结束原登记、清除其本地密钥并创建新登记。省略 `all_contacts` 时沿用旧登记的选择。重复发送同一幂等键只返回同一登记。再次扫码创建新的飞书应用，旧应用保留在飞书。
- 兑换响应丢失时，后台仅在有效期内用同一个 device code 续查，不重复发起应用创建。如果它随后过期而结果仍不明确，保留原登记为 interrupted；应先核对飞书是否已创建应用或绑定已有机器人，不自动生成新二维码。开始授权的响应未持久化时也不能自动重新创建。

## 权限与通讯录范围

飞书个人版可以只返回非空的 `user_ids`。接入检查和通讯录同步都接受仅有用户或仅有部门的授权范围。未披露范围、无法解析或仅包含不支持的用户组时，检查仍会报告错误。

新登记快照保存 `conversation-business-v9` profile。基础聊天/通讯录决定能否完成接入；消息群、[接收反应](../../docs/spec/channel-receipt-reactions.md)、组织、文档、云空间、电子表格、多维表格、知识库、日程与会议室、待办、会议妙记、审批等扩展权限默认与基础权限一起提交给飞书。扩展未获批不阻断基础接入。全部使用应用身份（tenant），不包含个人 OAuth，不代表已有对应工具或任意资源访问权。

v6 在原清单上增加细粒度权限：云空间列目录、读取文件元信息、建文件夹、上传和下载文件；文档图片及附件上传下载、指定文档导入导出；会议室信息只读。未扩大飞书审批操作、共享权限或文件删除范围。不会为在途登记、既有绑定或手动接入应用重新申请权限。

v7 继续扩充飞书支持应用身份的常用范围：消息与群组（建群、群资料、群成员、公告），云文档与云空间（复制、移动、快捷方式、删除已授权文件、查询协作者权限、知识库节点复制），多维表格（v3 表单和仪表盘读写、工作流读写），任务（附件、分组和自定义字段），日历（共享日历创建、更新、订阅和查看访问列表），视频会议（预约及相关查询、同会议号的会议记录），妙记（音视频导出、申请访问已知妙记）。仅扩充申请清单，不增加业务工具或订阅事件；不新增组织级管理或修改文档公网分享设置的权限；需个人身份的录制控制、上传生成妙记不加到应用清单。


v8 仅增加应用身份的云空间搜索权限 `search:docs:read`。它是可选业务权限，由首次扫码和已绑定应用的「补权限」共用；不会添加搜索工具，也不会改变对具体文件或知识空间的访问范围。

New QR registrations request the full application-scope profile in one confirmation. The v6 additions cover Drive metadata, folder creation and file transfers; document media, import and export; and read-only meeting-room information. The v7 additions cover groups, Drive organization, Base dashboards, task extras, shared calendars, meeting reservations and Minutes media. The v8 profile adds only the optional application scope `search:docs:read` for Drive search, shared by new registrations and supplements. No business tools are enabled by these declarations. Extra scopes do not gate basic chat. Existing registrations stay pinned to the original profile; user OAuth and resource sharing remain separate.

`permission_groups` 返回每组和每项 granted / missing / unknown，不将缺失或不完整清单伪装已授权。扩展检查只刷新权限清单，保留原完整验证时间，另用 `permission_checked_at` 记录清单时间。

员工页扫码新建默认申请 `application:application.contacts_range:write`，由管理员在飞书授权流程中确认。员工页创建请求省略 `all_contacts`，使用后端默认值 `true`。该权限获批后，后台只为该次登记新建的应用设置一次全员范围，并触发通讯录同步。扫码登记沿用发起时的权限清单。认证取 token 后、PATCH 发出前再次检查管理员、登记版本和绑定。连接后复查锁定同一绑定及凭据代次。

范围状态为 waiting_permission、applying、applied、failed 或 uncertain。发送前持久化 applying。发送结果未知或进程崩溃遗留 applying 视为 uncertain，需要在飞书后台核对。基础接入可先完成，后台继续检查待审批的范围权限。员工使用名单由统一使用策略管理。

绑定的 GET 返回独立的权限诊断及目录状态。保存或更新凭据后，当选的 Event Hub 每五秒调用 Backend 内部接口领取并执行到期的只读诊断，无需等待长连接验证。按连接代次和租约发布结果，扫码和手填共用。权限就绪时每五分钟重新观测，基础权限未就绪或应用可用范围待审批时每三十秒重试。已刷新范围由独立目录快照提供，外部读取确认为拒绝时淘汰旧证据。

## 已绑定应用补权限

已连接的飞书渠道可从员工页点击「补权限」。Backend 从当前绑定读取飞书实时的应用身份权限，在当前统一清单中排除已开通、已配置未生效和无法判断的权限，只把确实缺少的项附加到飞书官方确认链接。全员通讯录范围配置是新应用接入选项，不纳入此补权。个人 OAuth 和具体文档、知识库的资源共享仍是独立授权。

页面列出差异后前往飞书，不代点确认或审批。短期链接只指向当前 App ID，不存储新的凭据，不修改渠道和能力包。飞书页面显示「配置成功」不等于权限生效；以「复查授权结果」读取的实际状态为准。若复查仍有待补项，可直接打开当前应用的权限管理。停用或换绑不会继续返回针对旧应用的链接。

For existing bindings, request only scopes absent from the verified application inventory. Feishu confirmation and any required approval remain mandatory. The flow never replaces the app or credentials, changes resource sharing, or applies the onboarding-only organization-wide directory setting.

## 验证边界

合成 provider、隔离 PostgreSQL 状态机和 HTTP transport 测试覆盖并发、权限撤销、换绑、重启、范围未知不重放等；它们不替代真实租户扫码授权、权限审批和消息收发验收。


## 飞书应用全员可用 / Organization-wide Feishu availability

「全员通讯录」和「应用全员可用」是两项独立设置。新发出的扫码登记默认申请 `admin:app.visibility`。已有绑定点「补权限」时，只有授权单包含这项权限才安排后续设置；已授予、已申请待审批或未列入本次申请时，不再发起设置。不增加 KIKO 侧勾选或二次确认；飞书自己的授权及审批流程保持不变。已发出的二维码保留原权限清单，不批量更新已有绑定。

飞书授权生效后，Backend 使用绑定的应用凭证调用飞书 `PATCH /open-apis/application/v6/applications/{app_id}/visibility`，只设置 `is_visible_to_all=true`，不重绑、不更改禁用名单，也不更改 KIKO 的员工使用范围。申请、应用中、已设置和未能确认结果通过「补权限」展示。待授权请求绑定到当时的应用和凭据代次；停用、换绑或更新凭证不继承旧请求。若外部写入结果无法确认，不自动重复写入。

The app's availability and its directory scope are independent. New QR registrations request `admin:app.visibility` by default. A supplement schedules the availability update only if the current request actually includes that scope, not if it is already granted, already pending, or absent from this request. KIKO adds no checkbox or extra confirmation; Feishu’s authorization and approval still apply. Previously issued QR codes keep their original scopes, and existing bindings are not changed in bulk.

Backend waits for Feishu to grant the permission and then sets only `is_visible_to_all=true` on the linked app. Existing Feishu exclusions and KIKO employee access rules are preserved. The permissions dialog distinguishes waiting, applying, applied, and unconfirmed outcomes. Changing credentials, disabling, or replacing a binding invalidates any old request. KIKO does not automatically replay an update when its outcome is unknown.

Backend 单独推进排队的应用可用范围审批和配置写入。待审批请求每三十秒复查，遇到回执未知的写入继续按原状态机处理。两类作业共用绑定租约，分别记录到期时间。

部署时先升级 Event Hub，由它应用迁移 188，再升级 Backend。已保存的诊断、审批请求、状态和在途租约继续有效。只读诊断由新版 Event Hub 发起。

The elected Event Hub polls Backend for read-only checks every five seconds. Each binding remains on its five-minute interval when ready and thirty-second interval when required permissions or app-availability approval are pending. Backend advances queued approvals and configuration writes on a separate schedule. Both jobs share a binding lease.

Upgrade Event Hub first to apply migration 188, then upgrade Backend. Existing diagnoses, approvals, and in-flight leases are preserved.

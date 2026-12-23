# 远程 MCP 插件与业务账号

官方插件和空间自建插件都可以直接绑定到数字人的能力包。新绑定默认使用空间共享连接，管理员可以给单个数字人选择独享连接。外部服务按连接所用的业务账号判断项目与数据访问权，Kiko 按任务主体、能力包和工具限制调用。

## 配置与存储

- 插件版本固定 HTTPS endpoint。GitHub CLI 使用员工专属 PAT（Bearer），不使用 MCP 或网页 OAuth。其余插件沿用定义中的认证方式。插件 API 的 `supported_auth_methods` 和 `default_auth_method` 用于渲染连接表单，`auth_type` 保留历史定义值。
- `platform_plugin_authorizations` 保存业务账号、认证目标及加密凭据，独立于插件发布版本。`platform_plugin_connections` 保留每版连接 ID 和工具目录。兼容版本可引用同一授权，OAuth 续期在该授权行上串行处理，不复制凭据。空间自建 OAuth 应用凭据仍单独保存在 `platform_plugin_oauth_clients`。
- 空间 owner/admin 可以创建命名共享连接，并给指定数字人选择具体账号。普通员工维护人可以维护独享连接，不能分配共享授权。历史默认连接继续按原选择解析。撤下单个员工的绑定只影响该员工；撤销业务授权会让所有引用它的版本与员工失去调用权限。
- 手动升级独立插件时，原授权仍有效且认证方式、完整 endpoint、认证头、OAuth issuer、resource、应用身份和 scopes 兼容，后端重新发现工具并复用授权。失败时保留原配置。管理员也可以在升级时选择目标版本已验证的另一份共享授权，换绑与升级一起提交。
- 同一外部身份和授权范围的 OAuth 重连可以恢复原授权及各版已验证目录。新身份、新认证目标或无法证明身份一致的凭据替换需要独立授权。已分配的命名连接拒绝就地换号。能力包可以按工具名和输入 Schema 摘要保存授权，显式升级保留旧工具范围，新增或 Schema 已变更的工具须重新选择。
- 迁移 `000174` 收口早期分支数据库与 main 的 CLI 迁移历史；`000175` 将旧根连接的凭据移动到独立授权，保留加密关联 ID、历史连接 ID、版本快照及共享/独享选择。先停旧 Backend，再由 Event Hub 执行迁移，然后启动新版 Backend。已上线库的回退需要保留业务授权的向前修复或从部署前数据库备份恢复。

### Shared authorizations and plugin upgrades

Workspace owners and admins create named connections and assign them to individual employees. Compatible plugin versions share the authorization and keep separate tool inventories. Removing an employee's binding affects that employee. Revoking the authorization affects every binding. Compatible manual upgrades retain the original grant. An admin can also select a validated target-version grant as part of the upgrade transaction. The capability package retains its existing tool scope, and admins can approve added tools or changed schemas in the package editor.

Migration `000174` reconciles the pre-release alias schema with main’s CLI migrations; `000175` preserves existing connection IDs, selections and task snapshots. Stop the previous Backend, apply the migration through Event Hub and start the new Backend. Rollback requires a data-preserving forward fix or restoration of the pre-deployment database backup.

## 管理入口

路径均以 `/api/v1` 开头。

| 操作 | 接口 |
| --- | --- |
| 列出空间共享连接 | `GET /workspaces/{w}/plugin-accounts` |
| 配置、读取或撤销共享连接 | `PUT/GET/DELETE /workspaces/{w}/plugin-accounts/{p}` |
| 管理数字人专属连接 | `PUT/GET/DELETE /workspaces/{w}/agents/{a}/plugin-accounts/{p}` |
| 查询有效连接、切换账号来源 | `GET/PUT /workspaces/{w}/agents/{a}/plugins/{p}/connection-source` |
| 请求第三方授权 | 两种账号路径下的 `POST oauth/authorize` |
| 登录服务商后返回 Kiko | `GET /auth/callbacks/plugin-oauth` |

共享连接的 GET 和 DELETE 使用查询参数 `plugin_version_id` 指定版本，可加 `authorization_id` 选择命名授权。PUT 和 OAuth 接口接受 `authorization_id`，也可用 `create_authorization` 新建独立授权。数字人的专属接口兼容仅有一个版本的旧请求。

注册 OAuth 客户端时，回调 URI 使用 Backend 配置的公网 Origin 加上 `/api/v1/auth/callbacks/plugin-oauth`。Backend 校验受保护资源元数据、issuer、PKCE S256、一次性 state 和原浏览器登录会话。使用严格 SameSite Cookie 的浏览器可以从回调页点击「完成插件授权」继续。授权事务十分钟有效，发起人权限、连接版本和数字人来源都在写入前重验。用新 token 实际列出工具后才保存连接。

## 裸 sbx 执行

用户从主聊天发起委派，任务创建时固定插件定义版本、连接 ID、来源及授权修订号。首次成功列举的工具及其 schema 存入会话目录，后续在该目录内核对远端变化。Pi 直接使用原生 MCP 协议。免认证插件访问远端；带凭据的插件使用 Backend 的 `/mcp/plugin-connections/{connection_id}`，Pi 只获得与当前 Input、分配和连接绑定的短期凭证。Backend 复查当前工具目录、任务与权限后发起实际调用。未确认的执行结果保留待核对的审计事实。

静态凭据需由管理员更换。OAuth access token 临近到期时，Backend 在单份连接的数据库行锁下使用 refresh token 续期。正常续期只增加凭据修订号。换账号、权限变化、撤销或切换账号来源会阻止旧快照继续使用。明确失效的 refresh token 需要重新连接。撤销先在平台生效，再按服务商支持情况撤销上游 token。

生产探测仅允许 HTTPS，禁止 URL 用户信息、query 与 fragment；拒绝重定向，不使用环境代理。DNS 结果全部通过地址检查，再绑定解析后的地址连接，避免 DNS rebinding。回环、链路本地、云 metadata/CGNAT 等特殊地址拒绝访问。私网地址默认拒绝；平台管理员可在「插件集成」的 MCP 私网访问设置显式放行必要的私网网段，无需重启，这不会解除 metadata/回环禁令。

保存账号时执行初始化和工具列举。内置同花顺与智谱连接还会分别执行单股行情快照和一次限量搜索来验证实际业务权限。单次探测整体超时 18 秒，每个响应最多 2 MiB，最多 20 页、500 个工具。工具 schema 保存内容摘要，后续包授权与运行时须同时验证工具名和 schema 漂移。

升级到迁移 `000078` 时，先停稳旧 Backend 和 Engine，再由 event-hub 执行迁移，随后启动同一提交构建的新进程。旧 Backend 查询的员工账号表已更名。降级前需处理已经创建的共享连接和 OAuth 版本。

### 随仓库发布的连接

| 服务 | 空间或数字人提供 | Backend 出站行为 |
|---|---|---|
| A 股行情快查、Exa | 免认证 | 模板绑定时从随版本发布的工具定义建立共享连接，任务开始时重新核对服务端 schema。 |
| GitHub CLI | 员工专属个人访问令牌（PAT） | 通过 GitHub REST 验证身份，执行时向 Bash 注入 GH_TOKEN。 |
| Tavily | Tavily API Key | 保存连接时通过用量接口校验 Key；执行工具时通过 Bearer 请求头访问 Tavily 官方 MCP。 |
| 同花顺、智谱 | 同花顺 API Key、带联网搜索权益的智谱 Key | 同花顺用 `X-api-key`，智谱用 Bearer。 |
| 飞书 | 自建应用 App ID 和 App Secret | 每次建立 MCP 会话时换取有效租户令牌，并随请求发送文档工具白名单。 |
| 腾讯会议 | 个人 Token | 发送 `X-Tencent-Meeting-Token` 和协议包固定版本 `X-Skill-Version`。 |
| 钉钉办公插件 | 各产品独立授权的官方托管 MCP URL | 服务端以授权用户及组织连接钉钉；读写能力取决于钉钉返回的工具与当前授权。 |
| 高德地图 | 高德 Web 服务 Key | 仅向内置服务商目标发送 Key。 |
| 纷享销客 | 企业 MCP 地址、发行方、OAuth 客户端、租户授权的只读工具名 | 首次授权请求可携带 `tenant_oauth`。租户应用保存在本空间，共享及独享连接分别执行 PKCE。更换应用前需撤销其已授权连接。 |

能力包内展示账号可见的全部工具。运行时核对会话工具快照、当前连接和业务来源。修改插件定义后，所选连接须对新定义版本有效。

钉钉的文档、普通表格、AI 表格、知识库、日程、闪记和待办，都是可独立安装的平台官方插件。先在钉钉开通相应服务，然后在 KIKO 配置该产品的授权地址，再将插件加入员工的能力包。KIKO 不维护工具名白名单，直接使用钉钉为当前连接返回的工具描述和参数 Schema；钉钉仍决定授权范围。正在运行的会话不会补入新发现的工具。钉钉渠道回复、附件及审批会议的默认挂载规则不变。

DingTalk Documents, Sheets, AI Tables, Wiki, Calendar, Minutes, and To-dos are separately installed first-party plugins. Enable each chosen service in DingTalk, configure its authorized URL in KIKO, and add the plugin to an employee’s capability package. KIKO uses the descriptions and schemas DingTalk returns without filtering by tool name. DingTalk still controls permissions, and tool snapshots for work already in progress remain unchanged. Channel messages and attachments, and default mounting of approvals and meetings, are unaffected.

### 配置 GitHub CLI

在员工能力包添加 GitHub CLI，使用限定目标仓库的 fine-grained PAT。Metadata 默认只读；Contents 只读用于 clone/fetch，读写用于 push；Pull requests 只读用于查询，读写用于创建 PR；Issues 只读用于查询，读写用于创建、评论。自动修复一般需要 Contents、Pull requests 读写及 Issues 只读。Webhook 自动订阅另需 Webhooks 读写权限。申请入口：[GitHub PAT](https://github.com/settings/personal-access-tokens/new)。

已授权 Bash 执行环境通过通用 CLI 机制注入 GH_TOKEN，gh 读取该变量；git 使用原生 HTTPS 和 gh credential helper（见捆绑 github-files Skill），不引入中转代理，不将 PAT 拼入仓库 URL。未绑定 CLI 仍可使用本地 git；不注入平台 PAT。沙箱内进程可以读取所注入的 PAT，因此使用仓库限定的最小权限凭证。GitHub 端保留分支保护、权限和 PR 审核规则。

旧 GitHub MCP 不再发布或执行。迁移 000176 保留历史账号、版本、员工绑定和任务快照，但停用旧插件。因 MCP OAuth/共享账号/逐工具授权与 CLI 员工专属 PAT 的授权目标不同，不自动将旧授权转换成能在 Bash 使用的令牌。原员工需在能力包中替换旧插件为 GitHub CLI 并连接 PAT；已连接 GitHub CLI 的员工仍可按正常升级规则复用凭证。升级前先停止旧 Backend、Engine，由 Event Hub 迁移，再启动新版。

### 配置 Tavily API Key

1. 在 Tavily 控制台创建或复制 API Key。[Tavily 控制台](https://app.tavily.com/)
2. 同步官方目录后，空间管理员打开「Tavily 联网搜索」的共享或数字人独享连接，填写原始 API Key，点击「测试并保存」。Backend 验证成功后加密保存密钥。
3. 在同一能力包中添加插件「Tavily 联网搜索」和技能「Tavily 资讯检索与核实」。如果曾绑定旧的网页授权版本，升级插件和技能后为新版配置 API Key。

技能固定到 Tavily 上游的 MIT 版本，包内保留原始说明和许可证。技能通过能力包调用工具，密钥由 Backend 随请求发送。[上游技能](https://github.com/tavily-ai/skills/tree/90de383ad775f769692656ee8da4f935c2fb630b/skills/core/tavily-search) · [官方 MCP 认证](https://github.com/tavily-ai/tavily-mcp#remote-mcp-server)

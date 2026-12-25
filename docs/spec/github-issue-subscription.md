# GitHub Issue 自动订阅

## 行为

管理员在员工已有的「自动化任务 / GitHub Issue」触发器中输入 GitHub 仓库（owner/repo 或 HTTPS 仓库地址）和 GitHub 访问令牌。后端应使用部署配置的公开 HTTPS Origin，解析仓库的稳定数字 ID，再通过 GitHub REST API 配置仅订阅 Issues 的 Webhook。表单提供 [GitHub 创建 Fine-grained PAT](https://github.com/settings/personal-access-tokens/new) 入口，说明选择目标仓库并将 Repository permissions 中的 Webhooks 设置为 Read and write。凭证需要该仓库的 Webhooks 写权限，仅在本次配置请求中使用，不保存到触发器或下发给 Agent。GitHub 插件的代码读写授权仍应由员工能力包独立绑定。

沿用已有 Trigger、签名凭据、事件去重及任务生命周期，不新增调度器或任务表。创建先保存暂停的触发器和签名密钥，再配置外部 Hook；确认 GitHub 接受后才按用户选择启用。配置失败或结果不明时保留暂停状态，编辑同一个触发器并重新输入凭证以重试；匹配的是该触发器自身的回调 URL，不修改其他 Webhook。保留原签名密钥；若全部已撤销则生成新的。后台不自动重放外部写请求。停止触发器只停止 KIKO 接单，不等于删除 GitHub Webhook；需要移除外部订阅时由仓库管理员在 GitHub 删除。

回调验证 HMAC、稳定仓库 ID，以及已配置的 Installation ID。仓库名不作为身份条件；签名合法、仓库 ID 匹配且格式有效的 full_name 用于任务描述及 Issue 链接。自动订阅在首次受理新的 issues.opened 时，同一事务同步仓库展示名称并更新编辑版本，不变更签名凭据、回调地址、执行最低版本或已受理任务。重复事件、ping、拒绝的事件不更新名称；仅 issues.opened 创建任务。Issue ID 去重，正文按外部数据处理。事件到达不代表代码修复成功。

## 验收

- 新建时无需手工填写 repository ID、签名 secret 或去 GitHub 粘贴回调地址。
- 拒绝错误或无权限仓库、非 HTTPS 地址；配置失败保留暂停触发器，重试不新建触发器且不改变回调与签名凭据。
- 同一 Issue 重复投递只受理一次；错误签名或仓库 ID 不创建任务、不修改名称；同一仓库改名后首次新 Issue 正常受理，名称及链接更新，旧事件重投不覆盖新名称；暂停阶段的合法 ping 不创建任务。
- 配置凭证不写入数据库、配置响应或运行时上下文。代码修复 Skill 按项目规范验证后才提交 PR 到 main，不自动合并；使用具备 Contents 写权限的 GitHub 插件创建任意合法名称的独立工作分支（给定准确的基准提交 SHA，不覆盖既有分支），然后通过受保护规则约束的 push 和 PR 工具提交。分支准备及私有仓库拉取能力独立于 Hook 配置。本次不新增 Git 仓库凭据代理。

验证入口：`backend/internal/manager/service/github_subscription_test.go`、`backend/internal/platform/repository/github_subscription_test.go`、`TestGithubSubscriptionPausedSetupAndSigning`。外部 GitHub 使用可控 HTTP 测试依赖；数据库和管理路由使用实际实现。正式 GitHub 仓库联调需有明确授权及公开可达的回调域名。

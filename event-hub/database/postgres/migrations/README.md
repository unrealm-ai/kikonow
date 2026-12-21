# PostgreSQL 迁移

首个正式迁移为 `000001_platform_identity.sql`，定义 Backend Platform 的账号、验证码、会话与工作区成员邀请；业务写入归 Backend，Event Hub 只执行迁移。文件按 `000001_description.sql` 递增编号，使用 Goose SQL 标记；执行入口与故障恢复见组件 README。测试迁移保存在测试代码中，不混入本目录。

`000002_unverified_account_default.sql` 仅将新账号邮箱验证的默认值改为 false，已有记录不变；密码注册与验证码注册均显式写验证状态。

000003_reusable_invitations.sql 增加通用邀请类型及兑换唯一记录、成员移除时间标记、个人工作区唯一账号归属；旧邮箱邀请保持 email 类型，已有账号不回填个人空间。

000004_invitation_email_outbox.sql 增加加密邀请邮件outbox、投递状态与租约领取元数据；旧邀请不生成新投递，不自动补发历史邮件。

`000104_workspace_owner_model_payer.sql` 将现有员工代理 Key 的付款人更新为所在工作区有效所有者，补齐必要的钱包，不修改 Key 内容、历史流水或已准入请求的付款快照。迁移前停止旧 Backend 接收新请求或写入员工配置，迁移后启用新版。

`000109_password_login_verification.sql` 为现有验证码表增加独立的登录补验证用途，不修改账号或既有验证码。回滚只删除这类临时挑战。

`000166_builtin_claude_code_harness.sql` 将 `claude_code` 加入员工引擎约束，不修改已有员工或模型。若已经创建 CC 员工，不可直接回退该约束；回退不会擅自转换或删除员工。

`000171_harness_reasoning_effort.sql` 将 `platform_agents.reasoning_effort` 约束扩展至 `pi`（`off`/`minimal`/`low`/`medium`/`high`/`xhigh`/`max`）、`claude_code`（`low`/`medium`/`high`/`xhigh`/`max`）以及使用官方模型的 API `codex`（`low`/`medium`/`high`/`xhigh`），并保留本地 Codex 原有目录约束；不修改已有员工记录。若已有非本地 Codex 员工保存了非空档位，回退前须先重置为空串。

`000172_model_context_window.sql` 为 `platform_model_profiles`、`platform_model_profile_versions` 和 `platform_proxy_models` 新增可空列 `context_window`（`1..10000000`），用于保存模型验证时从上游 `/models` 自动获取的上下文窗口长度；不修改已有模型记录，历史数据默认为 `NULL` 并沿用运行时默认兜底。回滚会直接删除这三个列。

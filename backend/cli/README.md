# `backend/cli` · KIKO 平台受管业务 CLI

本目录统一存放 KIKO 平台侧由原 29 个直挂 MCP 彻底迁移为按需受管 CLI（`kiko`）的完整实现，避免低频平台工具在每轮会话中强占模型上下文。原 29 个平台 MCP 已全部下线；Runner 沙箱自带的 11 个文件与受管 Bash 内置工具，以及核心 `task_cards` / `task_progress` / `task_delegation` / `human_confirmation` / `assistant_demo` MCP 仍保持不变。

## 目录结构

```text
backend/cli/
├── cmd/kiko/          # `kiko` CLI 二进制入口（纯 Go 标准库，零外部依赖）
├── client/            # CLI 客户端实现与全量单测
│   ├── app.go         # 命令注册、全局参数路由与退出码规范（0/1/2）
│   ├── flags.go       # 通用 FlagSet 解析、--json / --input-file 与重复/布尔参数校验
│   ├── help.go        # 面向 CLI 优化的分层 --help 渲染（按本轮授权动态收敛）
│   ├── http.go        # 127.0.0.1 Runner 本地回环代理客户端
│   ├── cmd_*.go       # 8 个命令组（29 个子命令）参数绑定与前置校验
│   ├── docs/          # 统一内嵌维护的 8 组命令帮助文案（//go:embed *.json）与角色/模式视图投影
│   └── docs_test.go   # 契约单测门禁：校验 flag 对齐、零旧 MCP 名残留、示例可执行解析与视图过滤
└── server/            # Backend 侧 Turn 级 Grant 签名/验权、/api/internal/v1/kiko-cli/{group}/{action} 统一分发与单测
```

## 覆盖的命令组与范围

所有子命令支持具名参数与通用 `--json '<JSON>'` / `--input-file <path|->`（推荐复杂/多行内容使用 `--input-file - <<'EOF'`），输出结构化 JSON。文案由 `client/docs/*.json` 统一维护，完整保留原 29 份平台工具契约中的业务规则、前置条件、边界约束、幂等/乐观锁语义及嵌套结构，并按本轮授权与运行模式（如 `employee_self` vs `employee_full`、`media video` 的 `task` vs `chat` 模式）动态投影 `--help` 输出：

| 权限 Scope | 命令组 | 子命令 | 说明 |
| --- | --- | --- | --- |
| `schedule` | `kiko schedule` | `list`, `create`, `update`, `cancel` | 当前会话定时执行与到点提醒 |
| `todo` | `kiko todo` | `list`, `create`, `start`, `update`, `cancel` | 当前会话未启动待办管理 |
| `trigger_result` | `kiko trigger` | `result` | 群聊触发器最近运行结果查询 |
| `employee_self` / `employee_full` | `kiko employee` | `get`, `resources`, `update`（KIKO 助手另含 `list`, `create`） | AI 员工配置与能力包资源管理 |
| `group_history` | `kiko group-history` | `contexts`, `messages`, `query` | 已授权跨群历史只读检索 |
| `space_history` | `kiko space-history` | `list`, `get`, `save` | TaskSpace 同空间任务历史与摘要 |
| `image` / `image_edit` / `video` | `kiko media` | `image`, `edit-image`, `video` | 官方文生图、图生图、文生视频（按 `request_key` 幂等） |
| `xhs_comment` / `xhs_note` | `kiko xhs` | `accounts`, `propose-comment`, `submit-comment`（会话内另含 `propose-note`, `submit-note`） | 小红书账号查询与两阶段提案发布 |

`kiko media video` 最多等待 30 分钟，后台 worker 保存成片并结算后返回项目内 MP4 路径。通过 `bash_start` 执行时使用 `max_runtime_ms: 1860000`，由 Bash 退出回告继续原会话。超时后已受理的供应商任务仍可继续。Event Hub 迁移 168 区分新旧请求，升级前已经受理的任务沿原平台回告链路完成。

## 鉴权与隔离链路

1. **Turn 级授权下发**：Backend 在 `harness-config` 中统一计算本轮可用的 `kiko_cli_scopes`，签发短期 `kiko_cli_grant`（HMAC-SHA256 绑定本轮 `DelegationIdentity + InputID + Scopes`），并注入精简的 `turn/kiko-cli` 提示词块；不再为上述 29 项能力下发独立 MCP 凭据或挂载旧 MCP 端点。
2. **沙箱代理转发**：Engine 打开 Runner 执行窗口时传入 `kiko_cli_grant`（以及模式标识）；Runner 仅在活跃窗口内向受管 Bash 子进程注入 `KIKO_CLI_RUNNER_PORT`、`KIKO_CLI_GRANT` 等环境变量，`kiko` 二进制通过 `127.0.0.1` 回环代理将请求转交 Runner，再由 Runner 转发至 Backend `POST /api/internal/v1/kiko-cli/{group}/{action}`。窗口关闭后拒绝新请求，已经准入的视频等待可在同一运行实例和执行分配下继续。沙箱内不接触 Backend 地址与长期密钥。
3. **Backend 实时复验**：每次 CLI 请求到达 Backend 都会重新调用 `Engines.HarnessConfig` 核验当前 Session、Turn、员工与能力包权限，并注入所需的上下文身份。视频等待期间持续核验原输入权限、停止与执行分配边界。

## 构建与测试

```sh
# 在 backend/ 目录构建 backend 与 kiko 两个二进制
make build

# 运行 CLI 客户端（含 docs 契约门禁）与服务端单元测试
go test -race -count=1 ./cli/...
```

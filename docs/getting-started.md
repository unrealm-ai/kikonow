# 5 分钟快速上手

本指南带你使用 Docker Compose 在本地一键启动 KIKO 企业级AI员工云平台，完成管理员注册、模型配置、AI 员工创建，并跑通第一条后台任务。

## 1. 环境要求

- **操作系统**：macOS（13.3+，支持 Apple Silicon 与 Intel）或 Linux（推荐 Ubuntu 22.04+ / Debian 11+）
- **必需工具**：
  - Git（使用 `git clone` 下载代码时需要）；Docker Compose 部署不需要宿主机 Python
  - **Docker Engine** 与 **Docker Compose v2**（支持 `docker compose up --wait`）
- **硬件建议**：至少 2 核 CPU、4 GB 可用内存、10 GB 磁盘空间
- **网络要求**：首次启动需要拉取基础镜像和构建依赖，通常要等待数分钟。验证第一个 AI 任务时，还需要能访问所配置的模型 API。

> [!TIP]
> 如果本机尚未安装 Docker，直接运行 `./start.sh` 会检测系统版本并提供从 Docker 官方源下载安装的交互式确认引导，不会静默提权或修改系统配置。

## 2. 启动本地服务

已有旧版数据库时，先按[升级指南](deployment.md#postgresql-18)迁移到 PostgreSQL 18，并保留原数据卷。

克隆仓库并运行启动脚本：

```sh
git clone https://github.com/unrealm-ai/kikonow.git
cd kikonow
./start.sh
```

首次运行 `./start.sh` 时，启动器会依次完成以下工作：

1. **生成本地配置**：在根目录生成权限为 `0600` 的 `.env`（包含随机生成的数据库密码与 `KIKO_AUTH_SECRET`）和 `.kiko-local/runtime.env`（内部 `KIKO_HUB_TOKEN` 与 `KIKO_ENGINE_TOKEN`），并在 `~/.kiko` 初始化持久资产与沙箱工作目录。
2. **下载应用镜像**：从 GHCR 拉取最新完整批次，不在本机编译。开发时可用 `./start.sh up --build`。
3. **启动与自动迁移**：
   - 启动 `postgres:18.7` 并等待健康检查通过；
   - 由 `event-hub migrate` 在 PostgreSQL Advisory Lock 保护下执行数据库 schema 迁移，再启动 `backend` 和 `event-hub`；
   - 运行 `template-catalog` 同步内置的 7 个官方 AI 员工模板、12 个官方 Skill 与 11 个官方 MCP 插件；
   - 启动 `agent-engine` 并向 `backend` 完成注册与心跳确认。

同一个 Docker 引擎默认只管理一套本地实例；已有实例从原目录运行。启动器不会替另一个克隆创建或接管同名数据卷。

### 可选服务按需启动 / Optional local services

首次启动会准备小红书令牌和本地 Codex 连接，但不启动这两个服务。产品内首次使用时按需启动，不重启 KIKO：

- 小红书：点「扫码添加账号」或使用已绑定的小红书账号时，启动器会自动准备服务。只浏览插件列表不启动。
- 本地 Codex（macOS 或 Linux 原生 Docker）：在「资源库 → 模型 → 新建模型」选「本地 Codex」，或使用已绑定本地 Codex 的员工时，启动器会自动拉起 App Server。默认复用宿主机 Codex CLI 已保存的文件登录，不重复登录。只有宿主机 Codex 未登录或登录失效，才在终端运行 `codex login`。Linux 宿主机还需 `iproute2` 和 `lsof`；内置 API Codex 不受影响。

KIKO 启动后也可以安装或升级 Codex。重新打开「本地 Codex」页签或点击「重新检测」时，启动器会按 `PATH`、`~/.local/bin`、`/usr/local/bin` 的顺序扫描候选可执行文件（macOS 上还会检查 `/opt/homebrew/bin` 和「应用程序」中的 `ChatGPT.app` 内置 CLI），自动跳过不支持 `--strict-config` / `--ws-auth` 的旧版 CLI。若本机仅存在不兼容旧版，页面会提示升级命令 `npm install -g @openai/codex@latest`。

`./start.sh xhs` 和 `./start.sh codex start` 只留作排障（失败详情同时写入宿主机 `~/.kiko-codex/checkouts/<hash>/last-auto-start.log`）。

已有安装若还没接入可选服务，在下次计划升级时补齐配置，之后再按需启动。

The first startup prepares credentials but leaves both optional services stopped.
Start Xiaohongshu by requesting a QR code or using an already bound account.
On macOS and Linux with native Docker, opening the Local Codex tab or using an employee with a verified local
Codex model starts the App Server. KIKO reuses the host Codex CLI’s existing file-based login. Run `codex login` in the host terminal only if the CLI is signed out or the login has expired. Linux host Codex requires `iproute2` and `lsof`; hosted/API Codex does not.

You can install or upgrade Codex after starting KIKO. When you reopen the Local Codex tab or click **Check again**, the launcher scans `PATH`, `~/.local/bin`, and `/usr/local/bin` (plus `/opt/homebrew/bin` and the CLI bundled with `ChatGPT.app` on macOS) and automatically skips outdated binaries lacking `--strict-config` / `--ws-auth`. If only an incompatible CLI is installed, the UI prompts you to run `npm install -g @openai/codex@latest`.
`./start.sh xhs` and `./start.sh codex start` are troubleshooting commands, not setup steps (host startup diagnostics are also written to `~/.kiko-codex/checkouts/<hash>/last-auto-start.log`).
These actions do not restart KIKO or affect hosted/API Codex. An existing local installation
that was not configured for an optional service needs its initial wiring on a
planned upgrade before that service can be started on demand.

当终端输出访问地址与镜像批次版本后，在浏览器打开：

```text
http://localhost:18080
```

<!-- TODO(开源素材): 在此处补充首次启动成功后的登录/工作台首页截图 docs/assets/quickstart-workbench.png -->

## 3. 注册首个管理员并初始化工作区

1. 打开 `http://localhost:18080`，点击**注册**。
2. 全新本地部署默认无需配置 SMTP 邮件服务器，输入名字、邮箱与密码即可注册并自动登录；系统同时自动创建个人工作区。

> [!IMPORTANT]
> **平台管理员初始化规则**：整个实例中**第一个成功注册并登录的账号**会自动获得平台管理员（`is_platform_admin`）权限，可管理官方精选模板并为其他账号授予平台管理员权限。

## 4. 配置第一个大模型

AI 员工需要绑定模型配置才能对话和执行任务，可任选「模型 API Key」或「本地 Codex」：

### 方式 A：接入模型 API Key

1. 在左侧导航栏进入「**资源库 → 模型**」，点击「**+ 添加模型配置**」。
2. 在「**模型 API Key**」页签填写模型信息：
   - **名称**：例如 `DeepSeek V3`、`GPT-4o` 或 `Claude Sonnet`
   - **协议类型**：按服务商选择 `Chat Completions`、`Responses` 或 `Anthropic Messages`（选择 `Responses` 时，建岗可选用内置 `Codex` 引擎）
   - **服务地址（Base URL）**：例如 `https://api.deepseek.com` 或 `https://api.openai.com/v1`
   - **模型标识（Model ID）**：例如 `deepseek-chat`
   - **API Key**：填入你在对应平台申请的密钥（加密存储于数据库中，保存后不回显）
3. 点击「**测试连接**」，确认返回连通回执后保存。

### 方式 B：接入本机 Codex 订阅（免 API Key）

适用于本地 Docker 部署（macOS 或原生 Linux Docker）：

1. **在宿主机安装/升级并登录 Codex CLI**（macOS 也可复用已安装的最新版 `ChatGPT.app` 内置 CLI）：
   ```sh
   npm install -g @openai/codex@latest
   codex login
   ```
   确认 `~/.codex/auth.json` 为当前用户独占的文件型凭据（权限 `600`，未使用系统钥匙串存储）。
2. **确认开发者模式已开启**：本地默认模式（`./start.sh`）首次初始化默认开启；若曾关闭或使用 `--host` 模式，先在「**平台管理 → 开发者模式**」中开启。
3. **检测并保存模型**：进入「**资源库 → 模型 → + 添加模型配置**」，切到「**本地 Codex**」页签，等待自动拉起宿主机 App Server 并读取账号模型目录后，选择模型及默认推理强度并保存。
4. **排障**：若检测失败，按弹窗提示安装/升级或登录后点「**重新检测**」（无需重启容器），或在宿主机运行 `./start.sh codex start` 查看详细报错。

<!-- TODO(开源素材): 在此处补充「资源库 → 模型」新建与测试连接截图 docs/assets/quickstart-model-setup.png -->

## 5. 从模板创建你的第一位 AI 员工

最快的方式是从内置的「AI 员工市场」一键创建：

1. 在左侧导航栏点击「**AI 员工市场**」。
2. 浏览官方精选模板（如「**经营数据分析师**」「**行情简报员**」「**研发交付助理**」「**会议跟进专员**」），点击任一模板卡片查看其岗位职责、预设的 Skill / MCP 插件以及交付样例。
3. 点击「**用此模板创建**」：
   - **第一步（岗位设定）**：可修改员工名称（如「财务组数据分析师」）和具体项目/团队参数；
   - **第二步（模型与接入）**：选择刚刚配置好的模型；模板预设的能力包、Skill 和插件操作会自动整体带入，无需手动逐个勾选；
   - **第三步（确认创建）**：完成创建。

> 如果模板中包含需要 API Key 的远程 MCP 插件（例如「Tavily 联网搜索」或「GitHub」），可以在员工详情页的「**能力包与授权**」页签下为其绑定账号凭据；免认证插件（如「A 股行情快查」「Exa 公开资料检索」）和内置沙箱工具无需额外配置即可直接使用。

<!-- TODO(开源素材): 在此处补充「从模板创建 AI 员工」三步向导截图 docs/assets/quickstart-create-employee.png -->

## 6. 发起对话与委派后台任务

1. 进入「**AI 员工**」名录，点击刚创建的员工进入**对话工作台**。
2. **即时对话 vs 后台任务**：
   - 发送简单问题时，主对话（`chat`）会直接回复；
   - 发送需要多步执行、读写文件、运行脚本或检索外部数据的工作（例如：「*帮我查询今日上证指数和贵州茅台行情，并在工作目录生成一份 Markdown 收盘简报*」），主对话会为你创建或委派一条**后台任务（Task）**。
3. **上传项目文件（可选）**：
   - 在 Web 私聊右侧可以打开**项目目录树**，将本地 Excel、CSV、代码或文档拖拽上传到当前会话的共享项目目录（`project/`）；
   - 在聊天框中引用已上传的文件，AI 员工的后台任务即可直接在沙箱内通过内置文件工具或 Python/Bash 脚本读取并处理这些文件。
4. **追踪进度与补充要求**：
   - 后台任务运行期间，你仍可以在主对话中继续和员工聊天；
   - 点击任务卡片或前往左侧「**任务**」中心，可以实时查看工具调用过程、在任务运行中**追加补充要求**（默认 `steer` 即时引导当前轮次，也可排队）、**停止**任务或下载生成的产物文件。

## 7. 日常启停与数据备份

```sh
# 查看服务健康状态
./start.sh status

# 查看每个服务最近 100 行日志
./start.sh logs

# 使用当前本地代码构建并启动，不拉取 Git 更新
./start.sh

# 快进拉取当前分支的上游，再构建并启动
./start.sh --update

# 停止容器（保留所有数据库数据与本地文件）
./start.sh down
```

> [!WARNING]
> **切勿轻易删除 `.env` 和 `.kiko-local/`**：`.env` 中的 `KIKO_AUTH_SECRET` 用于加密数据库中保存的所有模型 API Key 与插件凭据。一旦丢失且已有数据库卷存在，启动器会拒绝生成新密钥以防损坏既有加密数据。备份数据库（`kikonow-local-postgres-data` 卷）时，请务必同时备份 `.env`、`.kiko-local/` 以及 `~/.kiko` 目录。

## 下一步

- 想自定义员工岗位指令、导入自有 Skill 或接入内部 MCP 服务？阅读 **[AI 员工、能力包、Skill 与 MCP 插件指南](guides/employees-and-capabilities.md)**。
- 想把 AI 员工拉进飞书、钉钉、企业微信群，或设置每天定时跑周报？阅读 **[渠道接入、自动化触发与人机协同指南](guides/channels-and-collaboration.md)**。
- 准备部署到团队服务器？阅读 **[部署与配置指南](deployment.md)** 与 **[安全说明](../SECURITY.md)**。

**服务器 / Server:** `./start.sh --host` 使用同一批镜像，默认监听 `IP:18080`，使用 Podman 沙箱。不自动建号或登录，新库关闭开发者模式；直接访问 IP 后注册首个管理员，不需要设置 Origin。 Server mode uses the same release, listens on port 18080, and defaults to Podman. Register the first administrator yourself. Direct IP access works without an origin setting.

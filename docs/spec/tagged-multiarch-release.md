# 主分支与版本标签的多架构镜像发布

## 行为基线

- **R1 触发与版本。** 每次推送到 `main` 都构建并发布五个组件的提交镜像，以完整 SHA 和 7 位短 SHA 标记。正式产品版本来自指向 `main` 历史的 Git 标签 `vX.Y.Z`（三段非负整数，无前导零，最长 128 个字符），单独发布对应版本标签。PR 与其他分支运行各自的 CI。
- **R2 构建与验收。** Backend、Event Hub、Agent Engine、小红书运行服务和沙箱构建 AMD64 与 ARM64 两个架构。每个服务的 OCI 索引包含 `linux/amd64`、`linux/arm64` 两个可运行镜像，并携带构建证明和 SBOM。两个原生架构的验收分别按五个候选摘要启动服务，验证 Backend/Web、Event Hub 迁移和就绪，以及打包的 Engine/Pi/Runner/内置 MCP，以及小红书运行服务的健康检查与 API 认证（不连接小红书外部服务）。手动复验可指定已发布的完整 SHA，留空读取部署指针。
- **R3 晋级与重跑。** 两种架构均通过后才发布提交标签或版本标签。晋级串行执行，重跑使用该次发布首次记录的五份索引摘要。仅属于当前主分支历史、且比当前完整发布更新的提交能推进指针；较新构建失败不妨碍最近通过的完整批次。补发产品版本只写该版本的引用。部分服务的别名更新中断时，可重跑恢复同一批次。
- **R4 开发环境自动部署。** 五个 `latest` 都更新并验证后，`main` 流程才写入 `backend:verified-deploy`。指针记录单调部署序号、完整源码 SHA 和五个索引摘要。未启用小红书的开发机只消费主应用的三个镜像。开发机发现更高序号就拉取镜像、进入维护并停止应用，进行中的对话、任务或上传可能中断。部署器校验数据库和共享目录备份，启动新版本，并在服务及公网入口验证通过后记录新序号。相同或更低序号直接跳过。
- **R5 安装范围。** Mac 和 Linux 的 `./start.sh` 默认从 GHCR 的 `backend:verified-deploy` 读取同一完整批次，按摘要预拉取镜像。单个镜像拉取失败时，重试同一摘要一次，两次尝试共用 20 分钟的时限。显式版本使用对应的不可变批次。默认批次无法读取或拉取时，只回退到本机已启动成功且仍齐全的批次。没有可用批次时，在停服前报告遇到的读取或拉取错误。开发构建用 `./start.sh up --build`。旧版仅有 AMD64 时，ARM64 主机需要 Docker 仿真。

## 实现与验证

[构建与晋级](../../.github/workflows/images.yml) · [镜像验收](../../.github/workflows/image-acceptance.yml) · [部署器](../../deploy/auto/deploy.py)

| 需求 | 验收方法与预期 |
| --- | --- |
| R1 | 检查 `main` 推送与正式标签均进入构建，普通 PR、其他分支及删除引用不发布，标签须通过格式与主分支历史校验。 |
| R2 | 核对五个发布索引均有 AMD64 和 ARM64，在原生 runner 验证实际镜像及源码版本、空库迁移、HTTP、Engine 工具运行与小红书运行服务的授权边界。 |
| R3 | 验证旧提交晚完成、正式标签补发、同一提交重跑和别名冲突。只有主分支历史中比当前已发布批次更新的可更新部署指针，重跑沿用首次验收摘要。 |
| R4 | [部署器用例](../../deploy/auto/test_deploy.py)覆盖相同或更低序号跳过、更高序号触发停服备份和重启、相同 SHA 改变摘要时保留回退镜像，以及迁移或入口验证失败时保留原部署序号。 |
| R5 | 覆盖默认批次、指定版本、拉取失败后重试同一镜像摘要、重试失败时保留旧栈并报告拉取错误、已缓存完整批次回退和显式源码构建。 |

### 从旧发布工作流切换

GitHub 重跑会使用原提交的工作流。切换期间应等旧发布作业结束，后续从新工作流重试发布。可用首次 `main` 发布的完整 SHA 核对五个 `latest` 索引，以及 `verified-deploy` 的提交和摘要。

启用小红书的服务器从同一指针读取 `io.kikoteam.xhs-runtime`，按摘要预拉取 `ghcr.io/<owner>/<repo>/xhs-runtime@sha256:…`，核对平台与源码 SHA，再和主应用一起升级。保留现有的网络、服务间令牌和账号实例配置。上游账号实例的第三方镜像不属于本发布批次。三镜像时代的发布应使用当时的工作流和镜像，不能拿新小红书镜像拼成旧版本。

## English summary

Both native platforms must pass image acceptance before promotion. The launcher consumes one immutable set of digests from the verified pointer, never independent latest tags. A failed new build does not replace the previous set. Use `./start.sh --version vX.Y.Z` for an exact release or `./start.sh up --build` to build the checkout.

The launcher retries a failed pull once with the same digest. Both attempts share a 20-minute limit per image. If the batch is still incomplete and there is no eligible cached batch, the launcher reports the pull failure before stopping any services.

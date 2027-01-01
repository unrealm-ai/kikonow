# KikoNow 设备共享 / Device sharing

[TypeScript 设备进程](ts/)支持独立 CLI 与[桌面宿主管道](docs/host-protocol.md)。客户端管理进程、登录与用户交互。[原 Swift 包](swift/README.md)可独立构建，两版共用 [Backend 协议](../backend/contracts/device-demo/openapi.yaml)、模型工具和[验收脚本](e2e/verify.sh)。设备主动连接单个 Backend，无需开放端口、访问数据库或持有模型密钥。普通构建关闭设备功能。

The [TypeScript process](ts/) runs as a standalone CLI or a [desktop child process](docs/host-protocol.md). The client owns lifecycle, sign-in and consent UI. The [Swift implementation](swift/README.md) builds independently. Both use the same [Backend API](../backend/contracts/device-demo/openapi.yaml), model tools and [acceptance suite](e2e/verify.sh). The device connects outbound to one Backend instance and needs no listener, database access or model keys. Default builds omit device sharing.

| 运行环境 / Target | 文件和固定命令 / Files and fixed actions | 窗口 / Windows |
| --- | --- | --- |
| macOS | CLI、host | CLI AppKit 回显表单，单窗口辅助功能选择器 / Echo form, single-window Accessibility picker |
| Linux | CLI、host | 不提供 / Unavailable |
| Windows 原生 / Native Windows | 未实现 / Unsupported | 未实现 / Unsupported |

TS 管理配对、权限、轮询、重连、执行与回执。[POSIX 模块](ts/native/posix/open-at.c)通过 Node-API 提供相对目录描述符打开文件的能力。[macOS 辅助进程](ts/native/darwin/)使用 AppKit 和 Accessibility。TS 运行和构建均不需要 Swift。Windows 还需要原生文件句柄、用户权限与固定动作适配，以及后端环境类型支持。

TS handles pairing, policy, polling, reconnects, dispatch and receipts. A small [Node-API module](ts/native/posix/open-at.c) exposes descriptor-relative POSIX file opens. The [macOS helper](ts/native/darwin/) uses AppKit and Accessibility. Neither building nor running TS requires Swift. Native Windows needs file handle, user permission and fixed action adapters plus a supported Backend environment type.

## 构建与分发 / Build and distribute

从仓库根目录执行。需要 Node.js 22.19 或更高版本、npm、C 编译器和 Node 开发头文件。可用 `NODE_INCLUDE_DIR` 指定含 node_api.h 的目录。macOS 需要 Xcode 命令行工具。运行行数命令还需 `/usr/bin/wc`。

Run from the repository root with Node.js 22.19 or later, npm, a C compiler and Node headers. Set `NODE_INCLUDE_DIR` to the folder containing node_api.h if needed. Use Xcode Command Line Tools on macOS. The line counter needs `/usr/bin/wc`.

```sh
npm --prefix device-bridge/ts ci
npm --prefix device-bridge/ts run typecheck
npm --prefix device-bridge/ts test
device-bridge/ts/dist/main.js --help --lang en
```

按目标操作系统和架构分别打包。提供可信、已验证且解压的同平台 Node 发行目录，包含 `bin/node` 和 `LICENSE`。Linux 需要 readelf。将整个 `ts/release/<platform>-<arch>/` 随客户端分发，按绝对路径执行其中的 `kiko-device`，保留目录结构。打包脚本不执行应用签名、公证或发布。

Package on each target OS and architecture. Supply a verified, unpacked Node distribution for that target with `bin/node` and `LICENSE`. Linux needs readelf. Ship the entire `ts/release/<platform>-<arch>/` directory with the client and launch its `kiko-device` by absolute path. Retain the folder structure. Signing, notarization and publishing are separate steps.

```sh
KIKO_NODE_RUNTIME=/path/to/node-distribution npm --prefix device-bridge/ts run package
```

## 独立运行 / Standalone CLI

仅将合成测试内容放入专用目录。文件和窗口分开共享。服务地址使用 HTTPS，回环测试可使用 HTTP。仅在隔离的演示实例上启用功能，见[部署说明](../docs/proposal/swift-device-bridge.md)。

Use a dedicated folder with synthetic data. Share files and windows separately. Use HTTPS or loopback HTTP for local tests. Enable the feature only in an isolated demo deployment. See the [deployment design](../docs/proposal/swift-device-bridge.md).

```sh
DEVICE="$PWD/device-bridge/ts/dist/main.js"
SERVER=http://127.0.0.1:64326
DEMO_DIR="$(mktemp -d)"
mkdir -m 700 "$DEMO_DIR/share"
printf '%s\n' "$(date +%s)-$$" second third > "$DEMO_DIR/share/challenge.txt"
"$DEVICE" serve --server "$SERVER" --root "$DEMO_DIR/share" \
  --state-dir "$DEMO_DIR/receipts" --allow read,create,count-lines
```

1. 不传 `--allow` 时默认只读。可用 `--agent "$AGENT_ID"` 指定一位员工。省略时允许本人在该工作区有权私聊的员工。
2. 在“设置 / 我的设备”输入 `user_code`，核对范围后批准。回到终端确认所有者、工作区、员工和能力，输入 `yes`，等待 `status=online`。
3. 在员工 Web 私聊中要求读取 challenge.txt、统计行数、将第一行和行数分两行写到新文件并读回。核对本机文件与后台操作次数。按 Ctrl+C 或在设备页撤销，授权最多 15 分钟。Web 绑定的共享随批准它的登录会话失效。
4. 也可在另一可信终端用下列命令批准或撤销。按提示输入登录信息和短码，不要将其放入命令参数或日志。终端批准后会退出临时登录。

1. Omit `--allow` for read-only access. Pass `--agent "$AGENT_ID"` for a single employee. Otherwise the scope covers employees the owner can chat with in this workspace.
2. Enter the user code under Settings / My devices. Review and approve. Back at the device, verify owner, workspace, employees and capabilities, type `yes` and wait for `status=online`.
3. In a direct Web chat, ask the employee to read challenge.txt, count its lines, save the first line and count on separate lines in a new file, then read it back. Compare the local file and operation count. Stop with Ctrl+C or revoke in the UI. Grants last up to 15 minutes. Web-bound grants also end with the approving login session.
4. Alternatively, approve or revoke from another trusted terminal. Enter credentials and codes interactively. Keep them out of command arguments and logs. Terminal approval signs out its temporary login.

```sh
"$DEVICE" authorize --server "$SERVER" --workspace "$WORKSPACE_ID"
"$DEVICE" revoke --server "$SERVER" --workspace "$WORKSPACE_ID" --grant "$GRANT_ID"
"$DEVICE" demo-window --server "$SERVER"
"$DEVICE" serve --server "$SERVER" --window-picker
```

最后两条命令仅适用于 macOS。优先用独立回显表单测试快照、写入、刷新、点击和读回。表单不接受键盘输入。跨应用测试仅在用户已授权辅助功能、手动选择一个可信离线窗口并将它置于前台时进行。窗口内容可能进入模型和会话记录。单独验证前台变化、失效快照和停止，勿选择包含敏感内容的应用。

The last two commands are macOS only. Start with the private echo form to test observation, setting text, refreshing, pressing and reading back. It ignores keyboard input. For a separate cross-application test, the user must grant Accessibility access, choose a trusted offline window and bring it to the foreground. Window contents can enter the model and chat history. Test focus changes, stale snapshots and stopping separately. Avoid sensitive applications.

## 约束与验收 / Limits and acceptance

- 固定共享根目录，拒绝链接、越界路径和覆盖。只读普通文件，最大 16 MiB，UTF-8 返回前 32 KiB，创建上限 32 KiB。唯一固定动作 `count-lines` 用已验证的描述符调用 `/usr/bin/wc -l`，统计换行符。没有任意 Shell 接口。
- 回执目录必须属于当前用户、限制为本人访问，并与共享树互不包含。默认 `~/.kikonow/device-bridge/receipts`。账本只含时间、操作 ID、工具名和状态。相同授权内重复投递复用内存结果。中断写入或点击的结果未知时先人工核对。进程重启必须重新配对。
- The pinned root rejects links, traversal and overwrites. Read regular files up to 16 MiB, returning up to 32 KiB of UTF-8. New text is limited to 32 KiB. The only action, `count-lines`, counts newline characters via `/usr/bin/wc -l` on a validated descriptor. There is no general shell interface.
- Use a private, user-owned ledger directory disjoint from the share. The default is `~/.kikonow/device-bridge/receipts`. Records contain only time, operation ID, tool and status. Duplicate deliveries within a grant reuse in-memory results. Inspect unknown writes or clicks before proceeding. Pair again after a restart.

从仓库根目录准备 [Engine](../agent-engine/README.md)、[Runner](../sandbox-runner/README.md)、Go 和 PostgreSQL 工具，普通用户运行。脚本使用临时数据库、回环脚本模型和真实工具，包含嵌入宿主测试。可用 `KIKO_TEST_DEVICE_BINARY` 指定本次验收的可执行文件。可选浏览器测试需要 Chrome、Playwright 和开启演示开关的 Web 产物。

Prepare [Engine](../agent-engine/README.md), [Runner](../sandbox-runner/README.md), Go and PostgreSQL tools. Run as a non-root user from the repository root. The suite uses a disposable database, scripted loopback model and real tools, including an embedded host. Override the executable with `KIKO_TEST_DEVICE_BINARY`. Optional browser coverage needs Chrome, Playwright and a demo-enabled Web build.

```sh
make -C sandbox-runner build
npm --prefix sandbox-runner/builtin-mcp run build
sh device-bridge/e2e/verify.sh ts
sh device-bridge/e2e/verify.sh swift
KIKO_TEST_DEVICE_WEB="$DEMO_DIR/web" KIKO_TEST_DEVICE_WINDOW=1 sh device-bridge/e2e/verify.sh ts
```

## 真实模型联调 / Live model test

另建单实例环境，使用私有数据库、独立端口、存储和合成账号。将 Backend 的 `KIKO_WEB_DIR` 指向以下产物。按 Engine 说明启动本机 Codex 服务，为专用员工选择已登录的本机模型，按上文操作。真实请求会消耗模型额度。仅告诉模型文件名，核对随机原文、磁盘输出和授权撤销后的行为。

Use a separate single-instance deployment, private database, ports, storage and disposable accounts. Point Backend’s `KIKO_WEB_DIR` at the build below. Start the local Codex service per the Engine guide, select a signed-in local model for a test employee and follow the CLI walkthrough. Live requests consume model quota. Give the model only the filename and verify the random value, disk output and behavior after revocation.

```sh
DEMO_DIR="$(mktemp -d)"
go -C backend build -tags device_demo -o "$DEMO_DIR/backend" ./cmd/backend
go -C agent-engine build -tags device_demo -o "$DEMO_DIR/agent-engine" ./cmd/agent-engine
(cd web && VITE_DEVICE_DEMO=true ./node_modules/.bin/vite build --outDir "$DEMO_DIR/web")
```

# KikoNow Swift 设备共享 / Swift device sharing

独立 CLI 与可嵌入 Swift 库共用同一套配对、权限、执行和回执逻辑。只从设备向一个 Backend 实例发起 HTTPS 请求，允许在回环地址上用 HTTP 联调。设备端无需数据库、模型凭据、本地监听端口或客户端工程。默认构建的 Backend 不挂载设备接口，默认 Engine 不为 Codex 启用设备路由。参考[内部方案](../../docs/proposal/swift-device-bridge.md)、[接口契约](../../backend/contracts/device-demo/openapi.yaml)及 [TypeScript 版](../README.md)。

The CLI and Swift libraries share pairing, local permissions, execution and receipt handling. They make outbound HTTPS requests to one Backend instance. Local loopback tests can use HTTP. The device needs no database, model credentials, listening port or host app. Default builds omit the Backend device endpoints and the Engine's Codex device route. See the [design](../../docs/proposal/swift-device-bridge.md), [API contract](../../backend/contracts/device-demo/openapi.yaml) and [TypeScript version](../README.md).

## 构建和测试 / Build and test

在 `device-bridge/swift/` 中使用 Swift 6，分别在目标平台上构建。macOS 13 以上支持文件与窗口，Linux 支持文件与固定命令。统计行数依赖 `/usr/bin/wc`。保持系统时间准确。测试脚本会自动处理部分 macOS 命令行工具中 `TestingMacros` 的路径差异。

Use Swift 6 from `device-bridge/swift/`. Build on each target platform. macOS 13 or newer supports files and windows. Linux supports files and fixed commands. Line counting requires `/usr/bin/wc`. Keep the system clock synchronized. The test script handles the alternate `TestingMacros` location in some macOS Command Line Tools installations.

```sh
swift build -c release
sh Scripts/test.sh
.build/release/kiko-device --help --lang en
```

## 隔离联调 / Isolated acceptance

在单独的开发工作区准备 [Engine](../../agent-engine/README.md) 和 [Runner](../../sandbox-runner/README.md) 的依赖，确保 Runner 和 `builtin-mcp` 按相同源码版本构建。将 PostgreSQL 的 `initdb`、`pg_ctl`、Go、Node.js 和 Swift 加入 PATH。用普通用户从仓库根目录执行下列命令。

Use a separate development checkout with the [Engine](../../agent-engine/README.md) and [Runner](../../sandbox-runner/README.md) dependencies installed. Build Runner and its `builtin-mcp` from the same revision. Put PostgreSQL's `initdb`, `pg_ctl`, Go, Node.js and Swift on PATH. Run as an unprivileged user from the repository root.

```sh
make -C sandbox-runner build
npm --prefix sandbox-runner/builtin-mcp run build
sh device-bridge/e2e/verify.sh swift
```

共享验证脚本通过 `swift` 参数选择 Swift 版，默认使用 TypeScript 版。两版共用 `TestDeviceBridgeEndToEnd`，只使用临时数据库、测试账号和本地模型响应。Swift 用例运行真实 Backend、Engine、Pi、Swift CLI 和导入库的测试宿主。网络测试会中断一次任务下发和一次写入后的响应，并检查本机文件与操作次数。脚本退出时关闭测试服务并清理临时数据库。

Pass `swift` to the shared script to select Swift. The default is TypeScript. Both run `TestDeviceBridgeEndToEnd` with a private database, disposable accounts and a scripted loopback model. The Swift run uses the real Backend, Engine, Pi, Swift CLI and a test host importing the libraries. It disconnects once during delivery and once after a write, then checks the file and operation count. Test services stop and the database is removed on exit.

可选的完整联调需要 macOS 图形会话、Chrome、Playwright 以及已安装 Web 依赖。可通过 `KIKO_PLAYWRIGHT_MODULE` 指定 Playwright 模块绝对路径。只验收浏览器时可省略 `KIKO_TEST_DEVICE_WINDOW`。

The optional full test needs a macOS graphical session, Chrome, Playwright and installed Web dependencies. Set `KIKO_PLAYWRIGHT_MODULE` to the absolute module path if necessary. Omit `KIKO_TEST_DEVICE_WINDOW` to test the browser without opening the macOS form.

```sh
DEMO_DIR="$(mktemp -d)"
(cd web && VITE_DEVICE_DEMO=true ./node_modules/.bin/vite build --outDir "$DEMO_DIR/web")
KIKO_TEST_DEVICE_WINDOW=1 KIKO_TEST_DEVICE_WEB="$DEMO_DIR/web" sh device-bridge/e2e/verify.sh swift
```

## 真实模型联调 / Live model test

从仓库根目录构建隔离实例。使用本机 Codex 时，Backend 与 Engine 都要启用 `device_demo`。按 [Engine 说明](../../agent-engine/README.md) 启动匹配版本的依赖，配置独立数据库、存储、账号和回环端口，将 Backend 的 `KIKO_WEB_DIR` 设为下面的 Web 目录。用专用测试账号配置本机 Codex 模型并分配给测试员工。测试内容会发送给模型，仅使用合成数据。

Build an isolated instance from the repository root. Local Codex requires both Backend and Engine built with `device_demo`. Follow the [Engine guide](../../agent-engine/README.md) to start matching dependencies. Use a separate database, storage, accounts and loopback ports. Set the Backend's `KIKO_WEB_DIR` to the Web directory below. Configure local Codex for a test employee in a dedicated account. Only use synthetic data since the model receives the test content.

```sh
DEMO_DIR="$(mktemp -d)"
go -C backend build -tags device_demo -o "$DEMO_DIR/backend" ./cmd/backend
go -C agent-engine build -tags device_demo -o "$DEMO_DIR/agent-engine" ./cmd/agent-engine
(cd web && VITE_DEVICE_DEMO=true ./node_modules/.bin/vite build --outDir "$DEMO_DIR/web")
```

在共享目录创建含随机首行的文件。通过“设置 / 我的设备”配对后，在员工私聊里只提供文件名，要求读出首行、统计行数、新建文件并读回。对照原文、本机文件、CLI 回执和“平台管理 / 设备管理”的操作数。撤销后放入新文件，同一对话应无法读取。新授权只读时，核实写入和命令均不可用。

Create a file with a random first line in the shared directory. Pair it in Settings / My devices. Give the employee only the filename in a direct chat. Ask it to read the first line, count lines, create a new file and read it back. Compare the original, the local file, CLI receipts and operation count in Platform administration / Device management. Revoke the share and verify that the same chat cannot read a fresh file. Pair again in read-only mode and verify that writes and commands are unavailable.

## Linux 与 Windows / Linux and Windows

Linux ARM64 已在 Ubuntu 24.04 容器中用 Swift 6.2.4 验证。独立 CLI 可配对、读取和新建文本、调用 `/usr/bin/wc -l`，撤销后退出。Linux 不提供桌面工具。以下命令从 `device-bridge/swift/` 运行离线测试和 Release 构建，首次运行前需取得 Swift 镜像。真实后端联调另需网络和设备配对。

Tested on Linux ARM64 in an Ubuntu 24.04 container with Swift 6.2.4. The standalone CLI pairs, reads and creates text, runs `/usr/bin/wc -l` and exits on revocation. Desktop tools are unavailable on Linux. Run this offline test and release build from `device-bridge/swift/` after pulling the Swift image. Live tests also need network access and device pairing.

```sh
docker run --rm --network none -v "$PWD:/src:ro" -w /src swift:6.2-noble \
  sh -ec 'sh Scripts/test.sh --scratch-path /tmp/build -j 2
          swift build -c release --scratch-path /tmp/build -j 2
          /tmp/build/release/kiko-device --help --lang en'
```

Windows 可尝试在 [WSL 2](https://learn.microsoft.com/windows/wsl/about) 的 Ubuntu 内按 Linux 步骤构建和运行，尚未实测。将共享目录和回执目录分别放在该发行版的 Linux 文件系统内。设备上报为 Linux。使用该环境可访问的 HTTPS 后端地址。该方案不控制 Windows 桌面。当前版本无法直接构建原生 Windows CLI，移植范围见[平台说明](../../docs/proposal/swift-device-bridge.md#平台兼容性)。

On Windows, the Linux steps may work inside Ubuntu on [WSL 2](https://learn.microsoft.com/windows/wsl/about). This configuration is untested. Keep the share and receipts in separate directories on the distribution's Linux filesystem. The device reports Linux. Use an HTTPS Backend address reachable from the distribution. This does not control the Windows desktop. The current package cannot build a native Windows CLI. See the [porting notes](../../docs/proposal/swift-device-bridge.md#平台兼容性).

## 文件与命令 / Files and commands

在两个终端中进入 `device-bridge/swift/`，分别设置 `SERVER` 为服务器根地址（不带 `/api/v1`）。HTTP 仅限 `localhost`、`127.0.0.1` 或 `[::1]` 本机测试。终端 B 另设 `WORKSPACE_ID`。默认中文，可追加 `--lang en`。终端 A 新建一个仅包含测试数据的目录，避免共享主目录、系统目录、代码仓库、配置目录或可自动执行文件的目录。

In both terminals, open `device-bridge/swift/` and set `SERVER` to the server origin without `/api/v1`. Plain HTTP is restricted to loopback tests on `localhost`, `127.0.0.1` or `[::1]`. Set `WORKSPACE_ID` in terminal B. Append `--lang en` for English prompts. In terminal A create a dedicated test directory. Keep home folders, system paths, code repositories, configuration and auto-run directories out of scope.

**A · 目标设备 / Target device**

```sh
DEMO_DIR="$(mktemp -d)"
printf '%s\n' "$(date +%s)-$$" second third > "$DEMO_DIR/challenge.txt"
.build/release/kiko-device serve --server "$SERVER" --root "$DEMO_DIR" \
  --allow read,create,count-lines --name "Test device"
```

- 不传 `--allow` 时只读。设备指定单个员工时在 `serve` 追加 `--agent "$AGENT_ID"`。授权端不能换人或扩大范围。
- 默认未指定员工。若授权时也未指定，设备主人可在该工作区本人有权访问的任一员工的 Web 私聊中使用设备。权限会随时复核。设备、能力和生效时间仍受本次共享约束。

- Omitting `--allow` enables read-only access. To bind one employee on the device, append `--agent "$AGENT_ID"` to `serve`. Approval cannot replace the employee or broaden access.
- With no employee selected at either end, the owner can use the device from their Web direct chat with any employee they can access in this workspace. The server rechecks access and enforces this share's device, capabilities and lifetime.

**B · 可信终端 / Trusted terminal**

```sh
.build/release/kiko-device authorize --server "$SERVER" --workspace "$WORKSPACE_ID"
```

1. 在 B 交互登录，按提示输入 A 显示的短码。可在 `authorize` 追加 `--agent "$AGENT_ID"` 缩小范围。核对设备、员工和权限，输入 `yes`。CLI 在授权后注销临时登录。请勿把密码、Cookie 或配对码放入命令参数、脚本或日志。
2. 在 A 核对账号、工作区、员工范围与过期时间，再输入 `yes`。仅在看到 `status=online` 后发送新的私聊消息。示例「读取这台设备的 challenge.txt，用 count-lines 统计行数，将第一行和统计结果新建到 report.txt 并读回核对。」本机文件与窗口内容可能进入云模型和会话记录。
3. 在 A 按 Ctrl+C 停止，或在 B 使用下方命令提前撤销。将 `GRANT_ID` 设置为授权输出的 `grant_id`。

1. Sign in interactively on B and enter the short code from A. Optionally append `--agent "$AGENT_ID"` to `authorize` to narrow access. Verify the device, employees and capabilities, then enter `yes`. The CLI signs out the temporary login. Keep passwords, cookies and pairing codes out of commands, scripts and logs.
2. Check the account, workspace, employees and expiration on A, then type `yes`. After `status=online`, send a new Web direct message such as “Read challenge.txt from this device, use count-lines, create report.txt with the first line and the line count, then read it back.” File and window content may enter model inputs and chat history.
3. Press Ctrl+C on A to stop or revoke from B using the `grant_id` printed at approval.

```sh
.build/release/kiko-device revoke --server "$SERVER" \
  --workspace "$WORKSPACE_ID" --grant "$GRANT_ID"
```

只处理共享目录中的相对路径，拒绝目录穿越、符号链接、硬链接与非常规文件。最多读取 16 MiB 文件的前 32 KiB UTF-8 内容。只可独占新建至多 32 KiB 文本，不能覆盖或删除。唯一命令 `count-lines` 用传入文件句柄执行固定的 `/usr/bin/wc -l`，统计换行符个数，不接受 Shell、参数或环境变量。

Paths are relative to the selected directory. Traversal, symlinks, hard links and non-regular files are rejected. Reads return up to 32 KiB of UTF-8 from files up to 16 MiB. Creation is exclusive, with a 32 KiB text limit. There is no overwrite or delete. The sole action, `count-lines`, runs the fixed executable `/usr/bin/wc -l` on an open file handle. It counts newline characters and accepts no shell, arguments or environment settings.

## macOS 窗口 / macOS windows

先停止文件共享。使用同样的双向授权流程。窗口共享与文件共享分开。
Stop the file share first. Repeat the approval steps for a separate window share.

**同进程联调 / In-process test**

```sh
swift build
.build/debug/kiko-device demo-window --server "$SERVER" --lang en
```

仅 Debug 构建提供此命令。它打开本进程的 AppKit 测试表单，只共享输入框、回显按钮和结果，不读取其他应用或请求系统权限。输入框仅接受程序写入，无法手动键入或粘贴。请员工通过 `device_set_text` 填写测试短句，刷新快照后点击回显，再次刷新快照并读回结果。关闭窗口即停止共享。

This debug-only command opens an AppKit test form in the current process. It exposes only an input, an Echo button and a result. It requests no system permission and never inspects another app. The input accepts programmatic writes only. Typing and pasting are disabled. Ask the employee to enter a phrase with `device_set_text`, refresh the snapshot, press Echo, then refresh again and read back the result. Closing the window stops sharing.

**单独应用的窗口 / A window in another app**

在不同终端分别启动离线表单与窗口选择器。终端或宿主需已有 macOS 辅助功能权限。权限不足时直接拒绝，程序不修改系统设置。选择测试表单，确认后将表单置于前台，从另一台设备发起聊天，保持 Mac 解锁。

Start the offline form and picker in separate terminals. The terminal or host must already have macOS Accessibility permission. The picker refuses access when unavailable and never changes system settings. Select the test form, confirm, keep it in front on the unlocked Mac and use another device to chat.

```sh
swift Scripts/DesktopFixture.swift
```

```sh
.build/release/kiko-device serve --server "$SERVER" --window-picker
```

仅选择可信、无敏感数据的普通窗口。支持最多 32 个普通文本框、按钮和静态文本控件。快照只用一次，30 秒过期，每次填写或按下前需重新获取。切换窗口、窗口变化、弹出系统授权框或目标不明确时拒绝。不会截图、发送全局键鼠、选择其他窗口或控制安全输入框。不同应用暴露的辅助功能控件可能不同。

Choose a trusted standard window without sensitive data. The picker supports up to 32 plain text fields, buttons and static text controls. A snapshot expires after 30 seconds and is single-use. Refresh it before every fill or press. Focus changes, changed windows, permission dialogs and ambiguous targets block actions. There are no screenshots, global input events, automatic window switches or secure fields. Accessibility coverage varies by app.

## 宿主集成 / Embedding

通过本地 Swift Package 引入 `KikoDeviceCore` 和 `KikoDeviceFiles`。macOS 宿主可用 `SharedWindow.choices()` 从 `KikoDeviceMac` 获取备选窗口，将用户选中的一个作为策略执行器。宿主传入当前登录的 `kiko_session` 值（仅值），无需用户再输入配对码。登录会话与共享绑定。以下示例的 `ask` 由宿主展示共享范围并获取本机确认。省略 `agentId` 即默认员工范围。

Add `KikoDeviceCore` and `KikoDeviceFiles` as local Swift package products. On macOS, `SharedWindow.choices()` from `KikoDeviceMac` provides selectable window executors. Inject the signed-in user's `kiko_session` cookie value only. This binds the share to that login and removes manual code entry. The host supplies `ask` to show the scope and request local confirmation. Omit `agentId` for the default employee scope.

```swift
import Foundation
import KikoDeviceCore
import KikoDeviceFiles

func share(
    bridge: DeviceBridge, owner: DeviceOwner, root: URL, agentId: String? = nil,
    ask: @Sendable (DeviceGrant) async -> Bool,
    display: @Sendable (DeviceEvent) async -> Void
) async throws {
    let files = try SharedDirectory(root: root, capabilities: [.read, .create, .countLines])
    let policy = try DevicePolicy(name: "Demo", agentId: agentId, executor: files)
    for await event in try await bridge.start(policy: policy, owner: owner) {
        await display(event)
        if case .confirm(let grant) = event {
            try await bridge.respond(to: grant.grantId, allow: await ask(grant))
        }
    }
}

let bridge = try DeviceBridge(server: server)
let owner = try DeviceOwner(server: server, workspaceId: workspaceID, sessionCookie: sessionValue)
```

宿主应在注销、切换账号、停止按钮及页面生命周期结束时调用 `await bridge.stop()`，并始终展示当前共享范围和停止入口。若不传 `owner`，订阅 `.pairing` 并在可信终端完成配对。不要记录设备凭据、配对码或业务正文。

Call `await bridge.stop()` on sign-out, account changes, explicit stop and teardown. Keep the active scope and stop control visible. Without an injected `owner`, show the `.pairing` code for approval in a trusted terminal. Do not log credentials, codes or business content.

## 断线与回执 / Disconnects and receipts

短码 5 分钟过期，本地确认等待最多 90 秒，授权从批准开始至多 15 分钟。每次共享最多 256 个操作，串行执行。长轮询短暂断线后最多重连 8 次，结果投递最多尝试 4 次。相同操作 ID 和请求只重发回执。结果不确定时停止后续写入，请人工核对。进程退出、凭据失效或服务重启后需重新配对。不会将操作转移至其他设备或云端沙箱。

Codes expire after five minutes. Local confirmation waits up to 90 seconds. Grants last up to 15 minutes from approval and allow 256 serial operations. Long polling retries transient failures up to eight times. Receipt delivery has four attempts. An identical operation with the same ID reuses its receipt. An uncertain outcome blocks further writes pending manual inspection. Re-pair after process exit, credential loss or server restart. Operations never move to another device or the cloud sandbox.

默认私有账本目录为用户应用支持目录下的 `kiko-device`，可用 `--state-dir DIR` 指定单独的私有目录（权限 0700），不能与共享目录重叠。每次共享在本机记录操作编号、工具名、时间与状态，不存正文、路径或令牌。授权终止后可按需清理已结束的 `.receipts` 文件。遇到 `device_conflict` 时先停止相同员工范围内仍有效的共享。

The private ledger defaults to `kiko-device` under the user's application support directory. Override with a separate owner-only directory (mode 0700) via `--state-dir DIR`. It must not overlap the share. Receipts store operation ID, tool, timestamp and outcome, with no content, paths or tokens. Old `.receipts` files can be removed after grants expire. For `device_conflict`, stop the overlapping share first.

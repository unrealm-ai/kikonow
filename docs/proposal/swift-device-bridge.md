# TypeScript 与 Swift 设备共享及云端员工接入

**状态**　单实例 Demo 已实现，默认构建关闭。[TypeScript 版](../../device-bridge/README.md)和 [Swift 版](../../device-bridge/swift/README.md)均可作为独立 CLI 运行，共用[设备 HTTP 协议](../../backend/contracts/device-demo/openapi.yaml)、云端员工工具、个人设备页与平台管理页。现有客户端工程、普通插件、沙箱工具和正式数据库结构均保持原样。

## 1. 用户如何使用

用户先选择本机允许共享的目录、命令或窗口，再在设备上确认工作区、员工范围和有效期。**登录决定可以使用设备的员工范围，本机确认决定何时开始共享**。配对只需一次，15 分钟内可供多轮用户私聊使用。首版支持下列方式。

| 场景 | 如何启动 | 谁能使用 |
| --- | --- | --- |
| 设备固定员工 | 独立 CLI 使用 `--agent UUID`，stdio 宿主传入 `agent_id`，Swift 宿主在 `DevicePolicy` 中指定 `agentId` | 只有工作区内该员工可以响应设备主人的请求，配对页无法扩大范围 |
| 登录后默认使用 | TypeScript 版由宿主启动 [`host --stdio`](../../device-bridge/docs/host-protocol.md)，宿主自行用已有登录批准短码并绑定会话。Swift 版通过 `DeviceOwner` 自动配对。两者都由宿主展示范围、确认和停止 | 未指定员工时，当前用户在所选工作区有权私聊的任一员工均可使用。每轮、每次调用均按当前权限复核。退出登录、切换账号或工作区时，宿主应主动停止。服务端还会核对原登录会话是否有效 |
| 无宿主的独立 CLI | 设备显示短码。在“设置 / 我的设备”或另一台可信机器的 `kiko-device authorize` 核对并授权。未固定时可选任一员工或指定一人 | Web 配对绑定浏览器登录。独立授权命令使用短时登录并在确认后登出，签发的共享独立生效至撤销、退出设备进程或到期 |

“任一员工”限定为设备主人主动发起的普通 Web 固定私聊，不包含同事的消息、群聊、IM、定时触发、任务、子任务、转交、工作区 MCP 和后台回报。一次授权只覆盖一个工作区。同一用户在同一工作区不能建立员工范围相交的两份共享。两名员工同时请求同一设备时只有一项会执行，另一项返回忙。不会把操作转到其他设备或云端文件系统。

## 2. 组件和连接

```mermaid
flowchart LR
    U["用户的 Web 私聊"] --> B["KikoNow Backend"]
    B -->|"现有会话分配"| E["云 Agent / Engine"]
    E -->|"现有文件与 Bash 工具"| R["云端 Sandbox Runner"]
    E -->|"获准的 device_* 工具"| P["Backend 设备 MCP"]
    P -->|"受信调用上下文"| D["Manager 设备模块"]
    S["设备核心（TypeScript 或 Swift）"] -->|"主动 HTTPS 长轮询"| D
    D -.->|"在轮询响应中返回操作"| S
    S -->|"执行回执"| D
    S --> F["本机指定目录与预设命令"]
    S --> M["macOS 指定窗口"]
    C["独立 CLI"] --> S
    A["客户端宿主"] -.->|"stdio 子进程或 Swift 库"| S
```

| 组件 | 职责与边界 |
| --- | --- |
| [TypeScript 版](../../device-bridge/ts/package.json) | CLI 与 [stdio 宿主协议](../../device-bridge/docs/host-protocol.md)共用配对、确认、轮询和回执逻辑。宿主保留登录凭据，子进程只开放目录和预设命令。macOS 单窗口操作通过独立 CLI 启动 |
| [Swift 包](../../device-bridge/swift/Package.swift) | `KikoDeviceCore` 管理短码、确认、长轮询、重连、去重和回执。`KikoDeviceFiles` 固定根目录和本机命令。`KikoDeviceMac` 管理单窗口。CLI 与嵌入宿主用相同的公开接口，宿主无需解析 CLI 输出 |
| [Backend 接入](../../backend/internal/app/devices.go)和[设备模块](../../backend/internal/manager/device) | 用户接口验证现有 Cookie、来源与 CSRF，设备接口只认本次共享的独立凭据。设备主动连接 Backend 的 HTTPS 域名，回环测试允许 HTTP。设备不监听入站端口 |
| [员工工具装配与调用](../../backend/internal/manager/controller/device_mcp.go) | 在现有私聊配置完成签名之后，为符合条件的本轮追加一个临时 `device` 连接。沿用 Engine 的插件装配通道，内网端点为 `/mcp/plugin-connections/device-bridge/{grant_id}`。连接凭据绑定授权、输入、执行轮次和分配代次。无需创建全局插件账号或修改员工的能力包 |
| [当前权限和执行窗口](../../backend/internal/manager/repository/device_scope.go) | 从运行中的 Session、Turn、原始输入和固定私聊反查主人和员工。核对当前访问权、停止进度和执行代次。授权激活时间与输入时间同取数据库时间，先于激活的输入不能使用新授权。数据库检查在等待设备之前结束 |
| [Engine](../../agent-engine/README.md) 和 [Runner](../../sandbox-runner/README.md) | Pi 沿用插件装配流程。本机 Codex 使用[专用设备路由](../../agent-engine/internal/runtime/codex_device.go)，仅演示构建启用。校验 Web 私聊、签名、输入、轮次、分配代次和工具白名单后，按轮挂载 `plugin_device`。普通插件的 UUID 与路径校验保持不变，原文件和 Bash 工具仍操作云端 Sandbox |

## 3. 从配对到执行

```mermaid
sequenceDiagram
    actor U as 设备主人
    participant S as 设备端 CLI 或嵌入组件
    participant B as Backend
    participant E as 云 Agent
    U->>S: 选择本机范围并开始共享
    S->>B: 申请配对，声明协议版本和可用能力
    B-->>S: 展示用短码和仅设备持有的兑换凭据
    U->>B: 使用已有登录或可信终端确认员工和范围
    S->>B: 兑换短期设备凭据
    B-->>S: 返回授权人、员工、范围及到期时间
    U->>S: 核对并允许
    S->>B: 激活，开始等待操作
    U->>B: 通过现有固定私聊发送请求
    B->>E: 按现有流程执行本轮
    loop 一个工具调用对应一次设备操作
        E->>B: 通过已签发的 MCP 连接调用设备工具
        B->>B: 验证当前输入、连接、授权并登记调用
        B-->>S: 返回操作、操作编号、参数和期限
        S->>B: 核对本地策略后申请开始
        B-->>S: 复验停止边界，核对授权后发放执行许可
        S->>S: 记录操作并在本机执行
        S->>B: 提交操作结果，继续等待
        B-->>E: 记录终态并返回有界结果
    end
    E-->>B: 按原链路提交本轮结果
    B-->>U: 在原私聊显示结果
```

- 配对码和设备兑换凭据分离。短码有效 5 分钟，兑换凭据只能用一次，丢失兑换结果须重新配对。服务器在批准后保留待激活状态 2 分钟，设备端本地确认最多等待 90 秒。未核对身份或显式拒绝时不得执行。
- 设备凭据仅存内存，服务器保存摘要。登录态、用户短码、设备兑换凭据、授权令牌都不写入 URL、工具参数、诊断日志或本机账本。Web 和嵌入模式的共享还绑定原登录令牌摘要。
- [HTTP 契约](../../backend/contracts/device-demo/openapi.yaml)覆盖配对、预览、授权、激活、轮询、执行许可、回执、列表和撤销。空闲长轮询最多 10 秒，操作会立即唤醒对应设备。执行中约每秒使用操作 ID 复验。复核失败时拒绝或通知取消。诊断可关联 `X-Request-ID`、`grant_id` 和 `operation_id`。
- 员工工具参数来自 [MCP 契约](../../contracts/mcp)，不接受主人、员工、设备、工作区、连接和执行代次作为模型输入。返回值按动作检查结构和长度，错误码限定为已知值。文件内容、填写内容和控件信息可能进入云模型与会话历史，只共享可信的非敏感演示数据。

## 4. 操作范围

| 工具 | 模型提供 | 本机约束和结果 |
| --- | --- | --- |
| `device_status` | 无 | 仅返回当前绑定设备的别名、系统、有效能力和期限。禁止枚举其他设备。 |
| `device_read_text` | 相对路径 | 读取共享目录内的普通 UTF-8 文件，最多 32 KiB，返回内容和是否截断。 |
| `device_create_text` | 相对路径、正文、`request_key` | 仅在已存在的目录中排他新建文本文件，最多 32 KiB。存在即拒绝，不覆盖、不删除，返回相对路径及字节数。 |
| `device_run_action` | 已登记的动作名、相对路径、`request_key` | 首版 `count-lines` 实际启动本机 `wc -l`，标准输入来自已安全打开的文件句柄。返回退出码和换行符数量。 |
| `device_window_snapshot` | 无 | 返回选中窗口的可操作控件、短期 `snapshot_id` 和局部 `element_id`。默认仅返回结构化信息。 |
| `device_set_text`、`device_press` | 快照、控件引用、`request_key`，填写时另传文本 | 限指定窗口内允许的普通文本框和按钮。操作后原快照失效，重新观察验证结果。 |
| `device_operation_status` | 原 `request_key` | 只查询同一轮次、同一授权内的操作，返回编号、状态和错误码，不再次执行。 |

例如，Agent 调用 `device_run_action` 时只提交 `{"action":"count-lines","path":"challenge.txt","request_key":"count-1"}`。Backend 绑定目标设备，把操作编号、期限及受限参数放入轮询响应。以下是同一调用的派发与完成报文示例，实际分两次传输，省略 HTTP 认证头。设备端只在 `start` 成功后执行。

```json
{
  "poll_response": {
    "kind": "operation",
    "operation_id": "ef5f74b2-c163-41ea-8ed6-90259030df8c",
    "tool": "device_run_action",
    "arguments": {"action": "count-lines", "path": "challenge.txt"},
    "expires_at": "2027-01-01T12:00:08Z"
  },
  "complete_body": {
    "status": "succeeded",
    "result": {"exit_code": 0, "line_count": 3}
  }
}
```

**文件与命令。** 指定根目录后沿目录句柄逐段打开，拒绝父路径、符号链接、硬链接、特殊文件和跨卷文件。读取和统计只接受最大 16 MiB 的普通文件。创建使用排他新建，已有文件保持不变。命令只允许固定的 `/usr/bin/wc -l`，通过标准输入传入已打开的文件，清空环境变量，最长执行 3 秒。当前没有通用 Shell、脚本上传、远程删除或覆盖文件能力。

**窗口。** macOS 的 `--window-picker` 需要所用宿主具备[辅助功能权限](https://support.apple.com/guide/mac-help/allow-accessibility-apps-to-access-your-mac-mh43185/mac)。逐次核对应用、前台窗口、标题、锁屏和控件，拒绝敏感输入框。只读最多 32 个控件的结构化信息。快照有效 30 秒，操作后失效。没有屏幕录制、全局键盘和坐标点击。

`demo-window` 只操作自有的 AppKit 回显表单，输入框仅接受程序写入。TypeScript 版由原生辅助进程打开表单，Swift 版由 Debug CLI 在进程内打开。两者均可在没有跨应用权限时联调，跨应用能力需单独验收。

### 平台兼容性

| 执行环境 | 验证范围 | 限制 |
| --- | --- | --- |
| macOS ARM64 | 文件、固定命令、独立 CLI、嵌入宿主和自有 AppKit 表单 | 第三方应用仍需辅助功能授权及单窗口验收 |
| Linux ARM64 | TypeScript 版使用 Node 24.18.1，在非特权 Debian 容器中通过两名员工的真实模型验收。读随机首行、统计 7 行、排他创建、读回和交叉复核共 6 条回执。Swift 版在 Ubuntu 24.04 容器中用 Swift 6.2.4 Release CLI 完成 4 条读写及计数操作。两版撤销后均退出 | TS 版需要匹配架构的 Node 和 POSIX 模块，Swift 版需要 Swift 运行库。两版计数均需 `/usr/bin/wc`，均不提供 Linux 桌面操作 |
| Windows 上的 [WSL 2](https://learn.microsoft.com/windows/wsl/about) | 可按 Linux 路径试验，尚未实测 | 仅面向发行版自身的目录和命令，不能据此推断 Windows 桌面可控 |
| 原生 Windows | TypeScript 版仍需 Windows 文件句柄、私有账本和行数统计适配。[Swift 工具链](https://www.swift.org/install/windows/)可用，当前 Swift 包不能直接构建 | v1 配对契约和后端只接受 macOS、Linux。暂不声明 Windows 能力 |

原生 Windows 可复用配对、授权、轮询和回执协议。移植前需要分离 `ReceiptLedger` 的用户与权限检查、`SharedDirectory` 的 POSIX 文件描述符和固定命令、终端输入和信号处理。Windows 文件实现需保持目录边界、排他创建和回执私有性，并测试[保留名与路径语义](https://learn.microsoft.com/windows/win32/fileio/naming-a-file)、重解析点、备用数据流及硬链接。桌面控制另需实现窗口选择、权限和快照失效检查。完成这些验证后再同步环境上报、后端校验、OpenAPI 和设备页。

## 5. 设备管理与故障处理

- **平台管理 / 设备管理** 显示所有工作区的当前设备数、空闲、执行中、离线、待确认和异常数。当前数排除已到期、已撤销记录。设备 ID 对应一次设备注册，没有采集硬件序列号。再次配对会建立新记录，同一台物理电脑的多次共享可在历史中分别看到。
- **设置 / 我的设备** 只显示本人在当前工作区的共享。管理员可在平台页撤销，设备主人可在个人页撤销。管理员身份不授予操作设备的权限。
- 页面可检索、筛选、分页、刷新并查看环境详情。操作系统、版本、CPU 架构、核心数、内存及 CLI 版本由设备上报，仅辅助排障。最近联系时间、活动次数、最后工具、错误码和到期时间由服务端维护。页面不提供设备令牌、共享路径、文件内容和桌面数据。

| 情况 | 处理 |
| --- | --- |
| 多人竞争或重复投递 | 同一共享只允许一个普通长轮询和一个在途操作。操作总预算 8 秒。在本轮以 `grant_id + turn_id + request_key` 登记写入、命令和窗口动作，绑定工具和参数摘要。同键同参数只返回回执，同键不同参数拒绝。CLI 对同一操作 ID 只补发回执 |
| 撤销与执行竞争 | 在收到执行许可前关闭共享可阻止开始。许可已发时按可能已执行处理。取消会停止后续动作，已创建的文件或已经点击的按钮无法自动撤销。停止单轮对话后，旧轮次的工具票据随之失效 |
| 断线或休眠 | 最近联系超过 25 秒标记离线，停止向新对话提供工具。空闲轮询最多退避重连 8 次，回执最多投递 4 次。断线期间没有离线任务积压。收到过期操作时拒绝执行 |
| 结果不明 | 发放许可后未收到有效回执则标记 `unknown`，该共享暂停新的有副作用操作。迟到回执只留摘要，不唤醒原轮次、不回写成功。先核对本机文件、窗口和私有回执账本，避免重新执行。账本在共享目录以外，只记录时间、操作 ID、工具和状态 |
| 容量或进程退出 | 每个进程最多 256 个待配对、512 份共享记录，每份最多 256 次派发。共享关闭后记录保留 1 小时。重启清空全部授权和记录，主人需重新配对。当前适合单实例 Demo，多副本、跨重启审计和长期托管需要独立持久化方案 |

## 6. 构建、联调与回退

在隔离的 KikoNow 测试环境使用独立数据库、存储和账号。从仓库根目录构建，输出到专用目录，避免覆盖现有服务。

```sh
DEMO_DIR="$(mktemp -d)"
go -C backend build -tags device_demo -o "$DEMO_DIR/backend" ./cmd/backend
go -C agent-engine build -tags device_demo -o "$DEMO_DIR/agent-engine" ./cmd/agent-engine
(cd web && VITE_DEVICE_DEMO=true ./node_modules/.bin/vite build --outDir "$DEMO_DIR/web")
# 设备端按需选择一版
npm --prefix device-bridge/ts ci && npm --prefix device-bridge/ts run build
swift build --package-path device-bridge/swift -c release
```

用现有 [Backend 配置](../../backend/README.md)启动独立测试实例，`KIKO_WEB_DIR` 指向上面的 Web 产物，Engine 指向同一实例。只将公开 API 和 Web 部署到测试入口，内部 MCP 路径仅供运行时使用。部署、配对、文件和桌面演示命令见 [TypeScript 使用说明](../../device-bridge/README.md)及 [Swift 使用说明](../../device-bridge/swift/README.md)。回退时撤销共享并停掉 Demo，普通构建无需回滚数据库或还原插件配置。

**可重复验收。** 从仓库根目录运行[共享验证脚本](../../device-bridge/e2e/verify.sh)，用 `sh device-bridge/e2e/verify.sh ts` 验收 TypeScript 版，或用 `sh device-bridge/e2e/verify.sh swift` 验收 Swift 版。脚本建立仅监听临时 Unix 套接字的 PostgreSQL，启动测试 Backend、Engine、Pi、所选设备端及回环模型。模型按脚本调用真实工具以便断言每一步，测试不发送数据到外部模型。可选的浏览器与桌面用例见下表。

| 验证入口 | 覆盖内容 |
| --- | --- |
| [本机 Codex 联调](../../device-bridge/swift/README.md#真实模型联调--live-model-test)及[设备路由测试](../../agent-engine/internal/runtime/codex_device_enabled_test.go) | 在独立部署中通过真实模型核对随机内容与设备回执。自动化测试独立覆盖未授权轮次、签名、工具范围、转发头及清理，不消耗真实模型额度 |
| [`TestDeviceBridgeEndToEnd`](../../backend/internal/platform/repository/device_bridge_e2e_test.go) | 两名员工、单员工与默认授权、随机文件读写、真实行数命令、同键重试、退出与撤销。按所选实现验收已登录的 [stdio 宿主](../../device-bridge/e2e/host.mjs)或 [Swift 宿主](../../device-bridge/swift/Tests/KikoDeviceTests/EmbeddedTests.swift) |
| [`TestDeviceScopeRequiresRunningDirectWebInputAndCurrentAccess`](../../backend/internal/platform/repository/device_scope_test.go) | 核对运行中的 Web 私聊输入和当前员工访问权限 |
| [管理页面](../../web/test/browser-device-bridge.mjs) | 设置 `KIKO_TEST_DEVICE_WEB` 为开启设备功能的静态目录绝对路径。真实 Chrome 完成配对、环境详情和平台管理员撤销 |
| AppKit 表单（[TypeScript](../../device-bridge/ts/native/darwin/main.m)、[Swift](../../device-bridge/swift/Sources/KikoDeviceMac/DemoWindow.swift)） | 设置 `KIKO_TEST_DEVICE_WINDOW=1`，在有图形会话的 Mac 上打开回显表单，验证填写、刷新快照、点击和读回随机值 |
| [跨应用手动验收](../../device-bridge/swift/Scripts/DesktopFixture.swift) | 使用已获授权的宿主，选定单独的离线表单并保持前台。核对回显、切窗拒绝及停止行为，不能用自有表单代替此验收 |
| [稳定性测试](../../backend/internal/manager/device/hub_test.go)与[接口测试](../../backend/internal/manager/device/http_test.go) | 并发调用、断线、迟到与重复回执、撤销、过期、关停、跨账号、分页、报文边界和凭据隔离 |
| [普通构建隔离](../../backend/internal/app/devices_disabled_test.go) | 默认不挂载设备路由、后台清理或员工工具。Web 未开启构建参数时没有设备入口或设备请求 |

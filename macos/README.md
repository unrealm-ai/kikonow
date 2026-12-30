# macos · KIKO 原生 macOS 客户端

面向 `macOS 15.0 (Sequoia)+` 的原生桌面工作台客户端，采用 **SwiftUI 6 为主（三栏工作台、零数组抖动流式对话、块级 Markdown 渲染、右侧任务检查器、多语种/RTL 与品牌设计系统）+ AppKit 兜底（窗口生命周期外壳、`NSTextView` 富交互聊天输入框）** 的混合架构。

工程通过 `XcodeGen`（`project.yml`）声明式生成 `KikoMac.xcodeproj`，核心业务逻辑、协议抽象与界面组件统一收敛在本地 Swift Package `Packages/KikoKit` 中，避免多人协作产生 `.pbxproj` 冲突，并支持独立运行 SwiftUI Canvas Preview 与 `swift test` 单测。

## 职责与模块边界

| 模块 / 目录 | 依赖方向 | 职责说明 |
| --- | --- | --- |
| `App/`（`KikoMac` Target） | 依赖 `KikoDomain`、`KikoMock`、`KikoUI` | 应用启动入口、`NSApplicationDelegate` 窗口策略、`Info.plist`、Sandbox Entitlements 与资源目录 |
| `KikoDomain` | 仅依赖 `Foundation`（零 UI 框架依赖） | 纯领域值类型（工作区、AI 员工、会话、消息、任务卡、步骤、产物、子会话事件）与跨层副作用协议 `WorkbenchRepository` |
| `KikoMock` | 依赖 `KikoDomain` | 基于 Swift `actor` 的内置本地流式 Mock 数据源，模拟分块流式回复、思考过程更新、工具步骤推进、产物发布与人工确认状态流转 |
| `KikoUI` | 依赖 `KikoDomain` + `SwiftUI` / `AppKit` | 三栏主工作台视图、`@MainActor @Observable` 状态容器 `WorkbenchStore`（含 `StreamingTurnBuffer` 帧合并与错误一键重试）、块级 Markdown 渲染器、`RichChatTextView`（`NSTextView` 封装）、统一设计系统 `Theme/` 与 `Localizable.xcstrings` 多语种词库 |
| `KikoKitTests` | 测试 Target | 6 套自动化单测：多语种 String Catalog / 复数 / RTL / 禁用符号守卫、设计系统与外观持久化、块级与流式未闭合 Markdown 解析、AppKit `NSTextView` 中文候选词防误发、流式缓冲隔离与错误恢复重试 |

### 团队协作替换边界

UI 与交互层仅通过 `KikoDomain` 中的 `WorkbenchRepository` 协议消费数据与事件流，不直接耦合底层传输细节。后续对接真实 `backend`（`webgw` HTTP + SSE 协议，契约见 [../backend/docs/http-api.md](../backend/docs/http-api.md) 与 [../backend/docs/session-events.md](../backend/docs/session-events.md)）或本地守护进程时，只需新增遵循 `WorkbenchRepository` 的实现模块并在 `KikoMacApp` 注入即可，无需改写 `KikoUI` 视图层代码。

### SwiftUI 与 AppKit 边界约定

- **主体工作台（SwiftUI 6）**：使用 `NavigationSplitView` + `.inspector` 构建左栏（工作区切换、主导航、会话列表与 `Cmd + K` 搜索）、中栏（基于 `ScrollPosition` 与 `onScrollGeometryChange` 的智能贴底流式消息区）、右栏（当前任务步骤、子会话执行实况、已发布产物预览/引用与「待我确认」交互卡）。
- **富交互输入框（AppKit `NSTextView`）**：`RichChatTextView` 通过 `NSViewRepresentable` 桥接自定义 `ComposerNSTextView`，处理中文输入法候选词态判定（`hasMarkedText()` 为真时按回车仅上屏选词、不误触发送）、`Enter` 发送与 `Shift + Enter` 换行、Finder 文件拖入以及剪贴板截图直接粘贴为附件。
- **统一设计系统（`KikoUI/Theme/`）**：
  - `KikoColors`：对齐 Web 端设计 Token 的亮/暗自适应语义色板（品牌薄荷绿、温润瓷白/深灰卡片层级、悬停/按压态、状态语义色及 `NSColor` 桥接 Token）。
  - `KikoTypography`：桌面端统一字阶（同时向 SwiftUI 视图与 AppKit `NSTextView` 提供字号定义）。
  - `KikoMetrics`：4pt 基准间距网格、圆角尺度、细边框线宽与三栏分栏宽度约束。
  - `KikoStyles`：通用容器修饰符（`.kikoCard()`、`.kikoHeaderBar()`）、配置驱动的桌面悬停/按压按钮样式（`KikoRowButtonStyle`、`KikoSelectableCardButtonStyle`）与无障碍语义标签组件（`KikoStatusPill`、`KikoTagCapsule`）。
  - `KikoAppearance`：`KikoThemeManager` 支持工具栏免重启实时切换「跟随系统 / 浅色外观 / 深色外观」并同步 SwiftUI 与 AppKit 外观。
- **多语种与 RTL 双向本地化体系（`KikoUI/Localization/` + `Resources/Localizable.xcstrings`）**：
  - 采用 Apple 标准 **String Catalog（`Localizable.xcstrings`）** 存储词库与 CLDR 复数变体（`%lld`），支持 Xcode 可视化翻译编辑器与 XLIFF 导入导出，不在 Swift 源码中硬编码分语言字典或语言分支。
  - 开箱内置 **5 种语言**：`简体中文 (zh-Hans)`、`繁體中文 (zh-Hant)`、`English (en)`、`日本語 (ja)`、`العربية (ar)`，支持「跟随系统语言（BCP-47 自动协商）」与工具栏免重启实时切换。
  - 自动根据 `Locale.Language.characterDirection` 驱动全局 SwiftUI `\.layoutDirection` 与 AppKit `NSTextView` 书写方向（例如切换阿拉伯语时整体三栏自动镜像为 RTL 从右向左排版，同时保持品牌 Logo 与代码块 LTR 隔离）。
  - **新增一门语言的方式**：只需在 `Localizable.xcstrings` 补齐目标语种译文，并在 `KikoLocaleCatalog.supportedLocales` 与 `project.yml` 的 `knownRegions` 中登记该语言标识即可，`LocalizationParityTests` 会自动将其纳入全键、占位符、复数及禁用装饰箭头（`U+2197` / `U+2192`）与独立竖杠门禁校验。

## 本地开发、构建与测试

### 环境要求

- **macOS**：`15.0+`
- **Xcode**：支持 Swift 6 工具链的 Xcode
- **XcodeGen**：`brew install xcodegen`（用于从 `project.yml` 生成 `.xcodeproj`）

### 常用命令

```sh
cd macos

# 1. 根据 project.yml 生成 KikoMac.xcodeproj 并用 Xcode 打开
make open

# 2. 编译并直接启动本地签名的 KIKO.app
make run

# 3. 运行 Swift Package 全部单元测试
make test

# 4. 从官方品牌矢量源重生成全尺寸 macOS AppIcon 切图
make icons

# 5. 命令行完整验收（生成工程 + 跑全部单测 + xcodebuild 编译 App）
make check
```

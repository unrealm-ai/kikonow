# KIKO 前端 UI/UX 设计与工程规范

> **定位**：面向企业级 AI 员工协同与 AI Agent 控制面的高密度工程界面规范。
> **技术底座**：**Vue 3 + Naive UI (`NConfigProvider` `theme` / `themeOverrides`) + CSS Design Tokens (`--id-*`) + Scoped CSS**。
> **设计原则**：借鉴 Linear / Vercel / Raycast 的克制、精准与信息密度，同时针对**中文企业后台阅读习惯**、**多 IM 渠道品牌共存（飞书 / 企微 / 钉钉）**、**亮暗双主题无缝衔接**与**AI 员工拟人识别**做本土化校准。

---

## 1. 色彩系统、双主题与表面层级（90 / 8 / 2 克制法则）

### 1.1 比例分配
- **90% 中性画布与表面**：亮色模式采用暖瓷白画布 `#F6F6F3` + 纯白表面 `#FFFFFF`（与统一首页及 AI 员工广场同源色温）；暗色模式采用黑曜石画布 `#111113` + 暖石墨表面 `#1A1A1E`，减少视觉疲劳，把识别空间留给业务数据、IM 官方图标与 AI 员工头像。
- **8% 结构边界与次级信息**：亮色模式以 `1px solid` 暖石细边（`#E5E3DC` / `#EFECE6`）与微弱明度落差划分区域；暗色模式以半透明极细边框（`rgba(255, 255, 255, 0.10)` / `0.065`）建立层次。
- **2% 品牌主色与语义微高亮**：工作台控制面亮色主交互色统一收敛为 **KIKO 品牌祖母绿 `#0A835C`**（白字对比度满足 WCAG AA `4.6:1`，悬停 `#086E4D`、按压 `#065A3F`），暗色主交互高亮为 **亮祖母绿 `#3FD9A6`**（在 `#1A1A1E` 表面对比度 `9.66:1`，Naive UI 实心主按钮使用 `#2BCF99` 配深墨字 `#06120E`）；红 / 琥珀 / 绿 / 蓝严格保留给风险拦截、告警、健康与运行状态。

### 1.2 营销入口面 vs 工作台控制面的色彩分工
KIKO 全站采用统一的绿色品牌基因，但按页面场景区分高辨识度营销色与高耐久度控制面交互色：

| 界面区域 | 代表页面与样式真源 | 品牌主色与配字 | 使用边界 |
| --- | --- | --- | --- |
| **营销 / 公开入口面** | 统一首页（`/`）、AI 员工广场（`/employees`）、首页模板抽屉；真源 [`src/direction2/views/home/home-theme.css`](../src/direction2/views/home/home-theme.css)（`--home-*`） | **KIKO 薄荷绿 `#2BCF99`**（`--home-mint` / `--id-brand-mint`，悬停 `#4FE0B0` / `--id-brand-mint-hover`）+ **深墨字 `#06120E`**（`--home-on-mint` / `--id-brand-on-mint`） | 首屏 CTA、聘用/派活主按钮、品牌光晕与视觉焦点；小字号高亮文本使用 `--home-accent-text`（亮色 `#0B8F66` / 暗色 `#2BCF99`）确保满足 WCAG AA 对比度 |
| **工作台控制面** | 登录后工作台、AI 员工、对话、任务卡、资源库、设置、平台管理；真源 [`src/direction2/styles/design-tokens.css`](../src/direction2/styles/design-tokens.css)（`--id-*`）与 [`src/direction2/styles/theme-overrides.ts`](../src/direction2/styles/theme-overrides.ts) | 亮色模式采用 **KIKO 品牌祖母绿 `#0A835C`**（配白字 `#FFFFFF`，对比度 `4.6:1` 达 WCAG AA；悬停 `#086E4D`、按压 `#065A3F`、Naive UI `primaryColorSuppl: #109A6D`）；暗色模式文本/聚焦/边框高亮采用 **`#3FD9A6`**（`9.66:1`），实心主按钮采用 **`#2BCF99`** 配深墨字 **`#06120E`** | 表单主提交按钮、输入框聚焦、选中态边界与趋势主线；禁止在亮色白底上直接用 `#2BCF99` 渲染纯白文字或小号正文 |

### 1.3 Token 唯一真源（Light / Dark 双主题对照）
所有页面和组件禁止分散硬编码灰阶或语义 Hex，统一引用 [`src/direction2/styles/design-tokens.css`](../src/direction2/styles/design-tokens.css)。亮色基准定义于 `:root`（`color-scheme: light`），暗色系统定义于 `:root[data-theme='dark'], .d2-app[data-theme='dark']`（`color-scheme: dark`）。

#### 中性画布、表面与终端
| 语义角色 | CSS Token | Light Mode (`:root`) | Dark Mode (`[data-theme='dark']`) | 适用场景 |
| --- | --- | --- | --- | --- |
| 主画布背景 | `--id-bg-canvas` | `#F6F6F3` | `#111113` | 应用外壳底色（亮色暖瓷白对齐首页，暗色深曜石） |
| 主内容表面 | `--id-bg-surface` | `#FFFFFF` | `#1A1A1E` | 卡片、抽屉、表格容器 |
| 轻量次级表面 | `--id-bg-subtle` | `#FAF9F7` | `#151518` | 表头、内嵌分组区、次级输入/折叠面板底色 |
| 弱化底色 | `--id-bg-muted` | `#F2F1EC` | `#222227` | 分段控制器底槽、轻量胶囊底色、按压底色 |
| 悬停底色 | `--id-bg-hover` | `#ECEBE5` | `#2A2A30` | 导航项与列表行 Hover 反馈 |
| 终端背景 | `--id-bg-terminal` | `#111312` | `#0C0D0E` | 执行日志终端、命令拦截预览与代码输出块 |
| 终端顶栏 | `--id-bg-terminal-header` | `#1A1D1B` | `#151719` | 终端头部操作条与复制栏 |

#### 结构边框与分割线
| 语义角色 | CSS Token | Light Mode (`:root`) | Dark Mode (`[data-theme='dark']`) | 适用场景 |
| --- | --- | --- | --- | --- |
| 极细行分割线 | `--id-border-hairline` | `#EFECE6` | `rgba(255, 255, 255, 0.065)` | 表格行分割线、列表项内部分隔 |
| 标准结构边框 | `--id-border-subtle` | `#E5E3DC` | `rgba(255, 255, 255, 0.10)` | 卡片外框、抽屉/面板边界、默认输入框描边 |
| 强调 / 悬停边框 | `--id-border-strong` | `#D3D0C8` | `rgba(255, 255, 255, 0.17)` | 卡片 Hover 深化边框、次要按钮悬停边界 |
| 终端边框 | `--id-border-terminal` | `#272B29` | `rgba(255, 255, 255, 0.09)` | 日志终端与代码块外框 |

#### 文本墨阶（满足 WCAG AA / AAA 对比度）
| 语义角色 | CSS Token | Light Mode (`:root`) | Dark Mode (`[data-theme='dark']`) | 适用场景 |
| --- | --- | --- | --- | --- |
| 主文本 | `--id-text-primary` | `#181715` | `#F3F2EE` | 页面标题、核心正文、KPI 主数值、激活 Tab |
| 次级文本 | `--id-text-secondary` | `#54514C` | `#A7A6A0` | 描述说明、副标题、表单标签、分段 Tab 未激活项 |
| 弱化文本 | `--id-text-muted` | `#76716B` | `#8E8D86` | 时间戳、元数据、表头辅助项、线形 Tab 未激活项 |
| 占位文本 | `--id-text-placeholder` | `#A49E98` | `#73726C` | 输入框 Placeholder、空字段占位 |
| 终端文本 | `--id-text-terminal` | `#E6EAE8` | `#E6EAE8` | 深底日志终端与命令输出正文 |
| 反色文本 | `--id-text-inverse` | `#FFFFFF` | `#111113` | 实心强调块及反色标签上的前景文字 |

#### 品牌与主交互色
| 语义角色 | CSS Token | Light Mode (`:root`) | Dark Mode (`[data-theme='dark']`) | 适用场景 |
| --- | --- | --- | --- | --- |
| 主交互色 | `--id-accent-primary` | `#0A835C` | `#3FD9A6` | 交互主色、聚焦描边、光标色、趋势主线 |
| 主交互悬停 | `--id-accent-primary-hover` | `#086E4D` | `#5BE4B7` | 主交互与文本主按钮 Hover 态 |
| 主交互按压 | `--id-accent-primary-pressed` | `#065A3F` | `#2BCF99` | 主交互 Active / Pressed 态 |
| 主交互柔底 | `--id-accent-primary-soft` | `rgba(10, 131, 92, 0.085)` | `rgba(63, 217, 166, 0.14)` | 选中项淡底、高亮微徽标与轻提示框 |
| 主交互描边 | `--id-accent-primary-border` | `rgba(10, 131, 92, 0.24)` | `rgba(63, 217, 166, 0.34)` | 选中态边框与高亮徽标描边 |
| 品牌薄荷绿 | `--id-brand-mint` | `#2BCF99` | `#2BCF99` | 营销/入口主按钮底色、暗色主按钮填充底色 |
| 薄荷绿悬停 | `--id-brand-mint-hover` | `#3FE0AC` | `#4FE0B0` | 品牌薄荷绿按钮悬停态 |
| 薄荷绿前景墨字 | `--id-brand-on-mint` | `#06120E` | `#06120E` | 专用于 `#2BCF99` 填充按钮上的高对比深墨文字 |

#### 语义状态色
| 语义角色 | CSS Token | Light Mode (`:root`) | Dark Mode (`[data-theme='dark']`) | 适用场景 |
| --- | --- | --- | --- | --- |
| 成功文本 / 圆点 | `--id-status-success` / `--id-status-success-dot` | `#059669` / `#10B981` | `#34D399` / `#34D399` | 连接在线、验证通过、执行完成 |
| 成功柔底 / 描边 | `--id-status-success-soft` / `--id-status-success-border` | `rgba(16, 185, 129, 0.09)` / `rgba(16, 185, 129, 0.24)` | `rgba(52, 211, 153, 0.14)` / `rgba(52, 211, 153, 0.32)` | 健康状态微徽标与内联成功条 |
| 警告文本 / 圆点 | `--id-status-warning` / `--id-status-warning-dot` | `#B45309` / `#F59E0B` | `#FBBF24` / `#FBBF24` | 待人工确认、延迟波动、配置告警 |
| 警告柔底 / 描边 | `--id-status-warning-soft` / `--id-status-warning-border` | `rgba(245, 158, 11, 0.10)` / `rgba(245, 158, 11, 0.26)` | `rgba(251, 191, 36, 0.14)` / `rgba(251, 191, 36, 0.32)` | 警告微徽标与待办横幅 |
| 危险文本 / 圆点 | `--id-status-danger` / `--id-status-danger-dot` | `#DC2626` / `#EF4444` | `#F87171` / `#F87171` | 规则拦截、执行失败、破坏性操作 |
| 危险柔底 / 描边 | `--id-status-danger-soft` / `--id-status-danger-border` | `rgba(239, 68, 68, 0.08)` / `rgba(239, 68, 68, 0.24)` | `rgba(248, 113, 113, 0.14)` / `rgba(248, 113, 113, 0.32)` | 错误横幅与高危状态徽标 |
| 信息文本 / 圆点 | `--id-status-info` / `--id-status-info-dot` | `#1D4ED8` / `#3B82F6` | `#60A5FA` / `#60A5FA` | 后台运行态、说明提示、信息徽标 |
| 信息柔底 / 描边 | `--id-status-info-soft` / `--id-status-info-border` | `rgba(59, 130, 246, 0.08)` / `rgba(59, 130, 246, 0.22)` | `rgba(96, 165, 250, 0.14)` / `rgba(96, 165, 250, 0.32)` | 信息横幅与运行态微徽标 |

#### 焦点环、投影与布局变量
| CSS Token | Light Mode (`:root`) | Dark Mode (`[data-theme='dark']`) |
| --- | --- | --- |
| `--id-focus-ring` | `0 0 0 2.5px rgba(10, 131, 92, 0.24)` | `0 0 0 2.5px rgba(63, 217, 166, 0.32)` |
| `--id-shadow-xs` | `0 1px 2px rgba(24, 23, 21, 0.04)` | `0 1px 2px rgba(0, 0, 0, 0.32)` |
| `--id-shadow-sm` | `0 1px 3px rgba(24, 23, 21, 0.06), 0 1px 2px rgba(24, 23, 21, 0.04)` | `0 2px 6px rgba(0, 0, 0, 0.40), 0 1px 2px rgba(0, 0, 0, 0.28)` |
| `--id-shadow-md` | `0 4px 14px -4px rgba(24, 23, 21, 0.08), 0 1px 3px rgba(24, 23, 21, 0.04)` | `0 8px 24px -4px rgba(0, 0, 0, 0.52), 0 2px 6px rgba(0, 0, 0, 0.32)` |
| `--id-shadow-lg` | `0 12px 32px -8px rgba(24, 23, 21, 0.12), 0 2px 6px rgba(24, 23, 21, 0.05)` | `0 18px 42px -8px rgba(0, 0, 0, 0.68), 0 4px 12px rgba(0, 0, 0, 0.42)` |
| `--id-shadow-drawer` | `8px 0 32px rgba(24, 23, 21, 0.14)` | `8px 0 36px rgba(0, 0, 0, 0.62)` |
| `--id-transition-fast` | `160ms cubic-bezier(0.22, 1, 0.36, 1)` | 继承 `:root` |
| `--id-sidebar-width` | `228px` | 继承 `:root` |

### 1.4 Naive UI 主题覆盖与双主题同步机制
[`src/direction2/styles/theme-overrides.ts`](../src/direction2/styles/theme-overrides.ts) 同时导出亮色 `d2ThemeOverrides` 与暗色 `d2DarkThemeOverrides`，在 [`src/direction2/Direction2App.vue`](../src/direction2/Direction2App.vue) 的 `<NConfigProvider>` 中按当前主题动态绑定 `:theme="isDark ? darkTheme : null"` 与 `:theme-overrides="isDark ? d2DarkThemeOverrides : d2ThemeOverrides"`：

- **亮色覆盖（`d2ThemeOverrides`）**：
  - `common`：`primaryColor: '#0A835C'`、`primaryColorHover: '#086E4D'`、`primaryColorPressed: '#065A3F'`、`primaryColorSuppl: '#109A6D'`；文本 `#181715` / `#54514C` / `#76716B` / 占位 `#A49E98`；`bodyColor: '#F6F6F3'`、`cardColor` / `modalColor` / `popoverColor: '#FFFFFF'`、`borderColor: '#E5E3DC'`、`dividerColor: '#EFECE6'`、`borderRadius: '10px'`。
  - `Button`：圆角 `7px / 8px / 10px / 11px`；默认次要按钮底色 `#FFFFFF` / 悬停 `#FAF9F7` / 按压 `#F2F1EC`，文字 `#181715`，描边 `rgba(24, 23, 21, 0.13)` ~ `0.30`（聚焦 `rgba(10, 131, 92, 0.42)`）。
  - `Input` / `Card` / `Drawer` / `Modal` / `Popover` / `Tabs`：`Input` 圆角 `9px`（描边 `#E5E3DC` / `#C8C4BA` / 聚焦 `#0A835C`，聚焦环 `0 0 0 2.5px rgba(10, 131, 92, 0.18)`）；`Card` 圆角 `12px` 与 `Drawer` 均采用 `#E5E3DC` 边框；`Modal` 圆角 `16px`、`Popover` 圆角 `12px`；`Tabs` `barColor: '#181715'`、`colorSegment: '#F2F1EC'`。
- **暗色覆盖（`d2DarkThemeOverrides`，配合 Naive UI `darkTheme`）**：
  - `common`：`baseColor: '#06120E'`、`primaryColor: '#2BCF99'`、`primaryColorHover: '#4FE0B0'`、`primaryColorPressed: '#22B988'`、`primaryColorSuppl: '#1BA87B'`；语义主色 `successColor: '#34D399'`、`warningColor: '#FBBF24'`、`errorColor: '#F87171'`、`infoColor: '#60A5FA'`；文本 `#F3F2EE` / `#A7A6A0` / `#8E8D86` / 占位 `#73726C`；表面 `bodyColor: '#111113'`、`cardColor` / `tableColor: '#1A1A1E'`、`tableHeaderColor` / `inputColor: '#151518'`、`modalColor: '#1F1F24'`、`popoverColor: '#24242A'`；交互态 `inputColorDisabled: 'rgba(255, 255, 255, 0.04)'`、`actionColor: 'rgba(255, 255, 255, 0.045)'`、`hoverColor: 'rgba(255, 255, 255, 0.07)'`、`pressedColor: 'rgba(255, 255, 255, 0.05)'`、`borderColor: 'rgba(255, 255, 255, 0.11)'`、`dividerColor: 'rgba(255, 255, 255, 0.07)'`。
  - `Button`：次要按钮底色 `#212126` / 悬停 `#2A2A30` / 按压 `#19191D`，文字 `#F3F2EE` / 悬停 `#FFFFFF`，描边 `rgba(255, 255, 255, 0.12)` ~ `0.28`（聚焦 `rgba(63, 217, 166, 0.55)`）；实心主按钮文字 `textColorPrimary: '#06120E'`（禁用 `rgba(6, 18, 14, 0.56)`），文本与幽灵主按钮 `textColorTextPrimary` / `textColorGhostPrimary: '#3FD9A6'`（悬停 `#5BE4B7`、按压 `#2BCF99`）。
  - `Input` / `Card` / `Drawer` / `Modal` / `Popover` / `Tooltip` / `Tabs`：`Input` 底色 `#151518` / 聚焦 `#19191D`，描边 `rgba(255, 255, 255, 0.11)` / 悬停 `0.22` / 聚焦 `#3FD9A6`（聚焦环 `0 0 0 2.5px rgba(63, 217, 166, 0.22)`，光标 `#3FD9A6`）；`Card` 与 `Drawer` 底色 `#1A1A1E` + 描边 `rgba(255, 255, 255, 0.10)`；`Modal` `#1F1F24`、`Popover` `#24242A`、`Tooltip` `#26262D`（文字 `#F3F2EE`）；`Tabs` `barColor: '#F3F2EE'`、`tabTextColorLine: '#8E8D86'`、`tabTextColorSegment: '#A7A6A0'`、`colorSegment: '#222227'`。
- **跨入口主题持久化与默认态**：
  - 统一首页（`/`）、AI 员工广场（`/employees`）与工作台共用 `localStorage` 键 `kiko:home-theme`（通过 [`src/direction2/api/home.ts`](../src/direction2/api/home.ts) 的 `readHomeTheme()` / `saveHomeTheme()` 读写），同步写入 `document.documentElement.dataset.theme` 与 `color-scheme`。
  - 本地未记录偏好时**默认始终为 `'light'`**；当用户从暗色首页或广场进入工作台时自动继承暗色主题，无白屏闪烁。

### 1.5 品牌标志（Light / Dark 表面使用约定）
KIKO 品牌图形标志由两个相连的抽象人物组成，内置透明中缝遮罩（`<mask>`），按承载表面明暗切换对应静态资源：

| 表面主题 | 资源路径 | 视觉配色构成 | 适用场景 |
| --- | --- | --- | --- |
| **亮色表面（默认）** | [`public/brand/mark.svg`](../public/brand/mark.svg)（`/brand/mark.svg`） | 薄荷绿前景人物（`#3BD8A5` / `#2BCF99` / `#20BD89`）+ 深炭黑背景人物（`#242827` 至 `#101312`） | 默认亮色工作台顶栏/侧栏、亮色首页与广场、独立认证页、公开只读任务页 |
| **暗色表面** | [`public/brand/mark-dark.svg`](../public/brand/mark-dark.svg)（`/brand/mark-dark.svg`） | 高明度薄荷绿前景人物（`#48E5B3` / `#2BCF99` / `#1EBD89`）+ 银白高亮背景人物（`#FFFFFF` / `#F5F7F6` 至 `#C8D1CE`） | 暗色工作台、暗色首页与广场、暗色悬浮登录框（`HomeAuthModal`）及任何深色容器 |

- **默认态与切换约束**：`kiko:home-theme` 为空时默认亮色并渲染 `/brand/mark.svg`；进入暗色模式后同步切换为 `/brand/mark-dark.svg`，严禁在暗色背景上直接复用 `mark.svg` 导致深炭黑人物轮廓沉没。

### 1.6 边框优先（Border-First Elevation）
- **常驻面板与卡片禁止使用大面积 `box-shadow` 营造层级**，一律优先采用 `1px solid var(--id-border-subtle)` + 轻微底色差（暗色卡片如需极微弱边界分离，仅允许 `--id-shadow-xs`）。
- Hover 交互通过 `border-color` 深化（`--id-border-strong`）或底色切换（`--id-bg-subtle` / `--id-bg-hover`）反馈。
- 浮层元素（`NPopover` 下拉、移动端抽屉导航、对话框悬浮输入岛）使用对应的轻量投影 Token（`--id-shadow-sm` ~ `--id-shadow-drawer`）。

### 1.7 语义微高亮与按钮节制
- **KPI 大数字禁止“红绿灯式染色”**：监控指标、成功率等主数值统一使用 `--id-text-primary`（主文本墨色），状态仅通过 **`6px` 语义圆点 + 简短状态词 / 微标签**表达（例如 `99.4%` 与 `42ms` 保持中性主墨色，仅在旁侧标出语义圆点或微徽标）。
- **每区块最多 1 个 Primary 实心主按钮**：同一工具栏、卡片或表单区域内只允许出现 1 个 `type="primary"` 按钮；其余次要入口使用默认描边按钮或 `secondary` / `quaternary` 轻量按钮。
- **状态徽标（Micro-Badge）**：优先使用小圆角（`border-radius: 4px–6px`）微透明底 + `1px` 同色系半透明描边（如 `--id-status-danger-soft` + `--id-status-danger-border`）或 `6px` 实心圆点，避免大面积高饱和 `round` 胶囊抢夺正文视线。

---

## 2. 排版层级、图标与界面视觉约定

### 2.1 字体栈
- **UI 字体**：`--id-font-sans`（`Inter, -apple-system, BlinkMacSystemFont, "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", "Segoe UI", sans-serif`），优先保证英文/数字几何精度与中文清晰度。
- **等宽字体**：`--id-font-mono`（`"JetBrains Mono", ui-monospace, SFMono-Regular, Menlo, Consolas, monospace`），严格用于 AI 员工编号（`#EMP-001`）、事项/任务 ID（`#WI-1042`）、API Endpoint、Cron 表达式、时间戳、指标数字和终端预览。

### 2.2 中英文混合字号梯度（针对中文可读性校准）
> 英文 UI 常用的 `11px` / `10px` 与负字距 `-0.02em` 在汉字下会出现笔画糊团与拥挤感，本规范明确禁用 `12px` 以下的正文/标签字号。

| 层级 | 字号 / 行高 / 字重 | 字距 | 适用元素 |
| --- | --- | --- | --- |
| **Page Title** | `18px–20px` / `28px` / `600` | 中文 `0`，纯英文可 `-0.015em` | 各一级页面顶部标题（禁止 `28px+` 营销大字） |
| **Section / Card Title** | `14px` / `20px` / `600` | `0` | 卡片标题、分区标题、抽屉标题 |
| **Body & Table Cell** | `13px–14px` / `20px–22px` / `400–500` | `0` | 列表行、表单项、表格单元格、对话消息 |
| **Meta / Label / Badge** | **`12px`（下限）** / `16px–18px` / `400–500` | `0` | 表头、辅助说明、时间、微徽标、坐标轴刻度 |
| **KPI Metric Value** | `20px–22px` / `28px` / `600` | `-0.02em` | 仅限纯数字/百分比/延迟指标 |

### 2.3 数字对齐与溢出防破版
- **强制等宽对齐**：所有数字指标、百分比、日期时间、金额/配额、列表数值列**必须**声明 `font-variant-numeric: tabular-nums;`。
- **单行截断**：动态标题、群聊名、长路径、表格单元格必须具备截断保护（`overflow: hidden; text-overflow: ellipsis; white-space: nowrap;`）并配合原生 `title` 属性悬浮展示全文。

### 2.4 线性 SVG 图标、克制分隔与文案箭头约定
- **单色线性 SVG 图标（禁止彩色 Emoji 充当功能图标）**：顶栏快捷入口（语言切换、主题切换、邀请得积分等）、侧栏导航与操作按钮统一使用单色线性 SVG（推荐 `14px`–`16px`、`viewBox="0 0 24 24"`、`fill="none"`、`stroke="currentColor"`、`stroke-width="1.6"`–`"1.8"`、`stroke-linecap="round"`、`stroke-linejoin="round"`、`aria-hidden="true"`），通过继承 `currentColor` 自动适配亮/暗双主题。禁止在按钮、导航或状态徽标中使用彩色 Emoji。
- **尽量少用独立竖线作为视觉分隔**：在品牌标识区、页面头部元信息、顶栏操作组合、工具栏与卡片信息条中，禁止使用独立竖线（`1px` 装饰竖线、伪元素竖线或文案中的 `|` 竖杠）切分相邻元素；优先通过 `4px` 栅格留白间距、字号/字重双层排版、容器形态或色彩对比建立清晰分区。
- **禁止装饰性跳转箭头**：严格遵守 [`docs/rules/frontend.md#界面文案与视觉约定`](../../docs/rules/frontend.md#界面文案与视觉约定)——全站页面、组件、多语言词典与公开站点模板一律禁止出现右上斜向箭头（`U+2197` 及其 HTML 实体/转义）；按钮、链接、卡片行动入口与操作提示文案禁止拼接向右箭头（`U+2192` 及其 HTML 实体/转义）。可点击态由既有文字颜色、按钮形态、下划线或悬停态表达（受 [`test/i18n.test.mjs`](../test/i18n.test.mjs) 自动化守卫检查）。

---

## 3. 空间结构、对象差异化与交互模式

### 3.1 4px 栅格节奏与圆角梯度
- **间距变量**：严格对齐 `4px` 倍数——`--id-space-1: 4px`、`--id-space-2: 8px`、`--id-space-3: 12px`、`--id-space-4: 16px`、`--id-space-5: 20px`、`--id-space-6: 24px`（消除零散像素值）。
- **圆角梯度**：`--id-radius-sm: 6px`（徽标/微按钮）、`--id-radius-md: 8px`（常规控件/小卡片）、`--id-radius-lg: 12px`（主卡片/面板/浮层）、`--id-radius-pill: 999px`（顶栏胶囊控件与圆形状态点）；`NModal` 圆角为 `16px`。

### 3.2 「扁平分割列表」vs「对象化轻卡片」的边界
为兼顾高密度配置与“AI 员工/协同事项”对象心智，按场景区分容器形态：
- **配置表单、规则列表、审计活动流、任务流水表**：采用统一 `--id-bg-surface` 底色画布 + `1px solid var(--id-border-hairline)` 行分割线（`divide-y`），不套多层嵌套小卡片。
- **AI 员工名录（`D2EmployeeAvatar`）、协同事项看板（Work Items）、高优待裁决卡片**：保留 `1px solid var(--id-border-subtle)` 细边框与 `8px–12px` 圆角（`--id-radius-md` / `--id-radius-lg`），禁止重度投影与 `3px` 粗彩条边框。

### 3.3 导航与弹层原则
- **页面主 Tabs**：优先使用无外框的极简下划线标签（`NTabs type="line"`）；卡片内部小型筛选（如事件分类）使用无投影的轻量胶囊或下划线 Tab，去掉厚重外框和阴影。
- **Overlay Drawer 优先于 Modal**：
  - 详情查看、日志排障、触发器/能力包/模型/渠道多字段配置，一律使用右侧 **`NDrawer`**（桌面宽度 `560px–680px`，移动端 `min(..., 95vw)`），保留主列表上下文。
  - **`NModal` 严格收敛**：仅用于破坏性拦截确认（拒绝审批、停用/删除、未保存草稿离开确认）或极简新建入口（<= 4 个字段）。

---

## 4. 四态闭环与反馈纪律（必检项）

任何数据驱动视图或异步面板必须完整实现以下四态，严禁留空或仅靠 Toast 报错导致白屏：

1. **Loading State（结构化骨架屏）**：
   - **首次加载**必须渲染匹配目标几何布局的 `<NSkeleton />`（防止 CLS 布局抖动），禁止仅展示 `"加载中..."` 居中文字或显示假 `0` 值。
   - **后台静默轮询刷新**不得触发骨架屏闪烁（通过 `hasLoadedOnce` 状态门控）。
2. **Empty State（可行动空状态）**：
   - 筛选无结果或无数据时展示 `<NEmpty />`：1 句清晰原因 + 1 个直接恢复动作（如 `[重置筛选]` 或 `[＋ 新建]`），禁止使用大型卡通插画。
3. **Error State（可恢复错误态）**：
   - 首次加载失败必须展示页面内联错误卡片/横幅，给出明确错误原因与 `[重试]` 按钮；已有缓存数据时刷新失败则展示轻量级非阻断提示条，保留旧数据可读。
4. **Interactive & Keyboard Feedback**：
   - 所有可交互行、按钮、指标卡必须有 `160ms` 颜色/边框过渡（`--id-transition-fast`）、清晰 `:focus-visible` 焦点环（`--id-focus-ring`）和禁用态。
   - 异步提交按钮使用 Naive UI `:loading` 并保持防连点；支持 `Esc` 关闭浮层/抽屉，顶栏全域搜索支持 `Cmd/Ctrl + K` 快捷聚焦。

---

## 5. Agent 控制面专属规范（业务扩展）

1. **高复杂配置页的渐进式披露（Progressive Disclosure）**：
   - 像 AI 员工详情这类多 Tab 重配置页，主面板只暴露核心开关、摘要胶囊（如 `已绑 3 群 · 12 成员`）与状态指示；正则模板、Cron 预览、沙箱细粒度权限、分源目录树等低频高级项默认折叠或下沉到二级 `NDrawer`。
2. **控制面异常与异步长状态统一表达**：
   - 乐观锁 `409` 版本冲突、未保存草稿提醒、幂等操作恢复提示，统一采用顶部固定高度 Inline Status Strip；执行流运行态统一显示 `6px` 脉冲状态点 + `tabular-nums` 耗时。
3. **1:1 对话流与终端日志排版**：
   - Web 1:1 对话区统一通过 [`src/direction2/styles/grokbot-chat.css`](../src/direction2/styles/grokbot-chat.css) 的 `--gb-*` 变量控制气泡、悬浮顶栏胶囊与底部输入岛：亮色下对齐暖瓷白与祖母绿（`--gb-bg-pane: #FFFFFF`、`--gb-bg-sidebar: #F7F6F3`、`--gb-accent: #0A835C`、`--gb-bubble-user-fill: #1C1C1C`），暗色下（`:root[data-theme='dark']` / `.d2-app[data-theme='dark']`）自动切换深石墨镜面层级（`--gb-bg-pane: #18181C`、`--gb-bg-sidebar: #141417`、`--gb-accent: #3FD9A6`、`--gb-bubble-user-fill: #2B2B33`、`--gb-text-primary: #F3F2EE`）。
   - 对话正文区域限制舒适阅读宽度（建议 `max-width: 780px`），Thinking 思考过程默认可折叠且使用 `--id-bg-subtle` 弱对比容器。
   - 指令拦截预览与执行日志终端（`.term-box`）统一采用 `--id-bg-terminal`（亮色 `#111312` / 暗色 `#0C0D0E`）、`--id-bg-terminal-header`（亮色 `#1A1D1B` / 暗色 `#151719`）、`--id-border-terminal`（亮色 `#272B29` / 暗色 `rgba(255, 255, 255, 0.09)`）、`--id-text-terminal`（`#E6EAE8`）+ `--id-font-mono` + 自动折行 + 右上角一键复制。

---

## 6. 工程与设计反模式清单（Negative List）

- **禁止**引入 Tailwind/shadcn 等非本仓库技术栈语法或手写第二套 UI 基础组件；一切优先基于 **Naive UI + [`theme-overrides.ts`](../src/direction2/styles/theme-overrides.ts)（`d2ThemeOverrides` / `d2DarkThemeOverrides`）+ [`design-tokens.css`](../src/direction2/styles/design-tokens.css)（`--id-*` Tokens）** 组合实现。
- **禁止**使用紫蓝霓虹渐变、毛玻璃卡片、`3px` 粗顶边彩条或大面积常驻 `box-shadow`。
- **禁止**在工作区内部放置无操作价值的营销型 Hero 横幅（如大块“欢迎使用某某智能中台”宣传框）或用彩色 Emoji 替代线性 SVG 功能图标。
- **禁止**在品牌区、页面头部或工具栏中使用独立竖线（`1px` 装饰竖线或 `|`）切分相邻元素，禁止使用右上斜向箭头（`U+2197`）或在按钮、链接、CTA 文案中使用向右箭头（`U+2192`）。
- **禁止**给 KPI 大数值做红/绿色染色，禁止使用 `10px`/`11px` 小字号展示业务信息，禁止在表格/KPI 中遗漏 `tabular-nums`。
- **禁止**在暗色表面继续复用亮色 `mark.svg` 或破坏默认 `'light'` 主题与 `kiko:home-theme` 同步契约，亦禁止回退历史旧版冷灰/蓝色默认规范或 [`wave-regression.test.mjs`](../test/wave-regression.test.mjs) 守卫禁用的旧版翡翠绿硬编码色值。
- **禁止**使用原生 `alert()` / `confirm()`，禁止写死会破坏 `< 1280px` 及移动端响应式的固定宽度。

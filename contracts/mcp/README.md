# KIKO 自有 MCP 工具契约

本目录存放 KIKO 自有 MCP 工具面向模型的唯一契约定义（每个工具一个 `<tool_name>.json`），由 `spec.go` / `wire.go` 编译期嵌入并提供固定投影。已迁至平台受管 CLI（`kiko`）的 29 个低频业务操作不再作为 MCP 暴露，其模型侧帮助契约统一维护在 [`backend/cli/client/docs/`](../../backend/cli/client/docs/)（`generate_image.json` / `edit_image.json` / `generate_video.json` 仅保留用于官方插件目录元数据与版本哈希）。整体边界见 [模型上下文契约](../../docs/architecture/model-context-contracts.md)。

## 文件结构

- `description`：面向模型的精炼工具说明（说明用途与副作用、适用/不适用边界、前置依赖、返回语义和失败重试规则；不重复平台系统提示词通则）。
- `inputSchema`：面向模型的输入 JSON Schema（顶层 `type: "object"` 且 `additionalProperties: false`）。
- `taskBinding`（可选，不发给模型）：设为 `"current_task"` 时，任务侧通过 `Load(name, true)` 固定移除 `task_id`。
- `source`（可选，不发给模型）：记录仓库内的注册与实现位置，方便追踪维护。

## 契约规范与静态检查

`go -C contracts/mcp test ./...` 会对目录内全部工具 JSON 执行以下强制校验：

1. **完整可加载与投影一致**：每个工具均可通过 `Load` 加载；带 `taskBinding` 的工具同步校验投影结果且不泄漏非模型元数据。
2. **字段描述全覆盖**：所有 `properties`（含嵌套对象属性）必须包含非空 `description`；`required` 中的每个字段都必须存在于 `properties`。
3. **跨模型 Schema 安全**：
   - 任何 `enum` 必须显式声明 `type`；
   - 顶层 `inputSchema` 不得重复工具 `description`；
   - 禁止在面向模型的 Schema 中使用 `$schema`、`$defs`、`$ref`、`allOf`、`if`/`then`/`else` 及自定义 `x-*` 关键字；
   - `minLength <= maxLength`、`minimum <= maximum`、正则合法。
4. **示例自洽**：若定义了 `examples`，每条示例必须能通过自身 `inputSchema` 的完整校验（类型、必填项、`additionalProperties`、`enum`、长度/数值边界与正则）。

修改 `bash_*.json` 或 `apply_patch.json` 后，须在仓库根目录重新生成内置工具目录：

```sh
npm run build --prefix sandbox-runner/builtin-mcp && node sandbox-runner/builtin-mcp/dist/catalog.js --all > agent-engine/internal/builtin/catalog.json
```

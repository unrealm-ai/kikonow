# 客户端进程协议 v1 / Desktop process protocol v1

桌面客户端启动 `kiko-device host --stdio`，每个子进程只管理一次共享。客户端负责签名、分发、启动、用户交互、退出与异常重启。子进程主动连接 [Backend](../../backend/contracts/device-demo/openapi.yaml)，不监听端口。当前宿主模式提供 macOS 和 Linux 文件能力，窗口演示通过独立 CLI 启动。

Launch `kiko-device host --stdio` once per share. The desktop client owns signing, distribution, process lifecycle and consent UI. The child connects outbound to the [Backend](../../backend/contracts/device-demo/openapi.yaml) and opens no listener. Host mode supports file operations on macOS and Linux. Use the standalone CLI for window sharing.

## 传输 / Framing

- 使用独立双向管道，UTF-8 编码，每行一个 JSON 对象，末尾 LF。输入每行最多 16 KiB。持续读取 stdout，stderr 单独处理。不要将管道内容转存日志。
- 每条请求使用本次进程内唯一的 `id`，匹配 `[A-Za-z0-9_.:-]{1,80}`。响应回显 `id` 和 `ok`。失败时返回 `error` 代码，无法识别时 `id` 为 null。异步事件带 `event`，启动共享后带 `session_id`，等于 start 请求的 id。
- Use dedicated pipes and LF-terminated UTF-8 JSON objects. Input lines are limited to 16 KiB. Drain stdout continuously, keep stderr separate and do not log the streams.
- Give each request a unique `id` matching `[A-Za-z0-9_.:-]{1,80}`. Responses echo `id` and `ok`, with an `error` code on failure. An unreadable ID becomes null. Events carry `event` and, once started, the start request ID as `session_id`.

## 示例 / Example

按时间顺序展示双向消息。带 method 的行由客户端发送。示例短码和标识仅为占位值。

Messages below are interleaved in time order. Only lines with a method come from the client. Codes and IDs are illustrative.

```jsonl
{"event":"ready","version":1,"platform":"darwin","capabilities":["read","create","count-lines"]}
{"id":"s1","method":"start","params":{"version":1,"server":"https://demo.example.test","root":"/tmp/kiko-share","state_dir":"/tmp/kiko-private/ledger","capabilities":["read"],"name":"Desktop"}}
{"id":"s1","ok":true}
{"session_id":"s1","event":"pairing","user_code":"DEMO-1234","expires_at":"2027-01-01T09:05:00Z"}
{"session_id":"s1","event":"confirmation_required","grant":{"grant_id":"00000000-0000-4000-8000-000000000001","workspace_id":"00000000-0000-4000-8000-000000000002","device_id":"00000000-0000-4000-8000-000000000003","owner_name":"Owner","workspace_name":"Demo","mode":"any","capabilities":["read"],"expires_at":"2027-01-01T09:15:00Z"}}
{"id":"c1","method":"confirm","params":{"grant_id":"00000000-0000-4000-8000-000000000001"}}
{"id":"c1","ok":true}
```

1. 收到 `ready` 后检查版本和能力。仅传入用户指定的服务源、已存在的绝对目录和同意的能力，默认只读。可选 `agent_id` 将共享限定到该员工。可选 `state_dir` 是与共享目录互不包含的私有绝对路径。start 成功只表示请求已受理。
2. 收到 `pairing` 后，由已登录的客户端向同一服务的 `/api/v1/workspaces/{workspace_id}/device-pairings/inspect` POST `{"user_code":"…"}`。展示设备与能力，用户批准后向同一工作区的 `device-grants` POST `{"user_code":"…","bind_session":true}`，也可由用户在 Web 完成。沿用现有客户端的登录与 CSRF 保护。给子进程最小环境，不传密码、Cookie、模型密钥或登录文件路径。
3. 收到 `confirmation_required` 后核对工作区与授权 ID、所有者、员工范围、目录、能力和到期时间。单员工授权的 mode 为 single，包含 agent_id 和可选 agent_name。any 限于当前账号可用的员工。向用户明确说明共享内容会进入模型和会话记录。仅在用户同意后发送 confirm，拒绝时改发 deny，均携带本次 grant_id。确认最长等待 90 秒，不能跨进程复用。
4. 等待带 grant 的 `online`，重连时可重复收到。收到 `reconnecting` 时可显示 attempt。`executing` 包含 operation_id 和 tool，`operation_finished` 返回 operation_id、status 与可选 error_code。status 为 succeeded、failed、cancelled 或 unknown。结果未知时先核对实际状态，切勿重发写入。管道不传操作正文，不能通过管道直接执行命令。
5. 停止、登出或切换工作区时发送 `{"id":"x1","method":"stop"}` 并等待 `stopped` 和进程退出。stdin EOF 也会停止并尝试关闭授权。遇到 `error` 事件读取 code，拒绝或过期会结束进程。进程意外消失时，在后台撤销旧授权并重新配对，禁止自动续权。

1. Check version and capabilities on `ready`. Start with the chosen origin, an existing absolute root and approved capabilities, defaulting to read only. Optional `agent_id` restricts sharing to one employee. Optional `state_dir` is a private absolute directory disjoint from the root. A successful start response only acknowledges the request.
2. On `pairing`, the authenticated host posts `{"user_code":"…"}` to `/api/v1/workspaces/{workspace_id}/device-pairings/inspect` at the same origin. Show the offer and ask for approval. Post `{"user_code":"…","bind_session":true}` to that workspace’s `device-grants` or let the user approve in the Web UI. Use the existing session and CSRF protections. Pass a minimal environment to the child. Keep passwords, cookies, model keys and login file paths out of the child.
3. On `confirmation_required`, verify the workspace and grant IDs, owner, scope, root, capabilities and expiry. Single grants include agent_id and optionally agent_name. Any covers employees available to the current owner. Explain that shared content can enter the model and conversation history. Send confirm only with explicit consent or deny on rejection. Both require the current grant_id. Consent expires within 90 seconds and cannot be reused.
4. Wait for `online` with grant. It may recur after `reconnecting` with attempt. The `executing` event provides operation_id and tool. The `operation_finished` event includes operation_id, status and an optional error_code. Status is succeeded, failed, cancelled or unknown. Reconcile unknown outcomes before taking further action. The pipe carries no operation bodies and offers no execution method.
5. On stop, logout or workspace switch, send `{"id":"x1","method":"stop"}` and wait for `stopped` and child exit. Stdin EOF also stops the session and attempts revocation. An `error` event carries code. Denial or expiry terminates the session. After unexpected exit, revoke the previous grant on the server and pair again. Never auto-renew consent.

[自动化测试宿主 / Test host](../e2e/host.mjs) 仅用于隔离测试，会自动批准合成账号。The fixture auto-approves disposable test accounts only. Production clients must present consent UI.

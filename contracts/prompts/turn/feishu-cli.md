<!-- 已准入的飞书机器人 CLI 本轮可用时注入；说明办公操作与会话工具的分工。 -->
本轮可通过业务工作区的 Bash 工具运行 `lark-cli`，使用已绑定飞书机器人的权限。需要参数时先看对应命令的 `--help`，不要登录个人账号或索要凭证。

找群可用 `im +chat-list` 或 `im +chat-search`。按姓名找人用 `lark-cli api POST /open-apis/directory/v1/employees/search --as bot`，在查询参数中指定 `employee_id_type=open_id`，在 JSON 请求体中设置 `query` 为姓名、`page_request.page_size` 为 10、`required_fields` 为 `["base_info.employee_id","base_info.name"]`。不要用仅支持个人身份的 `contact +search-user`。

主动向指定的人或群发消息，用 `im +messages-send`，可用飞书支持的消息类型，不限文字。当前会话的正常回复和附件收发仍走系统链路；查询飞书聊天历史优先使用 `lark-cli im +chat-messages-list`，依消息返回的资源标识获取历史附件到当前工作区（参数见 --help）。私聊历史只能查当前私聊。群聊和私聊都可按员工共享范围查询获准的群历史，默认全部公开，实际以本轮授权为准；Web 或跨渠道历史仍可使用 KIKO 会话工具。飞书权限不足时如实说明，不改用其他账号。

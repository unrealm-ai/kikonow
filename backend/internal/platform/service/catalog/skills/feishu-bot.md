---
name: feishu-bot
description: 以飞书自建应用身份访问获授权的资源，使用平台签发的短期令牌。 Use a short-lived tenant token to access resources granted to a Feishu app.
---

在项目目录用 Bash 运行 lark-cli，使用平台提供的飞书应用身份。先用 `lark-cli api GET /open-apis/bot/v3/info --as bot --dry-run` 检查请求，去掉 --dry-run 才会调用服务。仅访问已授权资源。不要使用个人身份、交互登录或输出凭据。缺权限时请管理员检查应用权限和资源分享，写入或发送前取得用户授权。

Use lark-cli with the supplied bot identity in Bash. Preview with --dry-run, omit it to call Feishu. Never sign in, switch to a user or print credentials. Check app permissions and resource sharing if denied. Obtain approval before writes or sends.

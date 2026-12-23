---
name: github-files
description: 使用员工的个人访问令牌，通过原生 git 和 gh 操作 GitHub。 Use native git and gh with the employee’s GitHub personal access token.
---

在项目目录通过 Bash 使用系统提供的 git 和 gh。由能力包提供 GH_TOKEN；未提供时请在员工插件设置中连接 GitHub CLI 账号。不要打印、保存、主动登录或替换凭证。只操作用户授权的 github.com 仓库。

- 查询 Issue、PR、提交：`gh issue view <number> --repo <owner>/<repo>`、`gh pr list --repo <owner>/<repo>`、`gh api repos/<owner>/<repo>/commits`。
- 沙箱镜像已为 github.com 配置 gh 凭证助手，可直接 git clone/fetch/push；在本地开发环境未配置助手时，让原生 Git 调用 gh 凭证助手，例如 `git -c credential.helper= -c 'credential.helper=!gh auth git-credential' clone https://github.com/<owner>/<repo>.git`。fetch/push 同样加这两个 -c 参数。不要把 PAT 拼进 URL。
- 远端写入仅在用户或自动化明确授权时执行；提交工作分支，不 force-push，不直接推 main。用 `gh pr create --repo <owner>/<repo> --base main --head <branch>` 发起 PR。结果不明先查询远端分支或 PR，避免重复写入。

Use Bash with native git and gh and the supplied GH_TOKEN. If missing, request a GitHub CLI employee connection. Never print or persist credentials. The sandbox image configures the gh credential helper for github.com, so ordinary HTTPS git clone/fetch/push use the same token. In a local development environment without the helper, use the command-local options shown above. Confirm the authorized repository; obtain authorization for remote writes, never force-push or push directly to main, and check remote state before retrying an uncertain write.

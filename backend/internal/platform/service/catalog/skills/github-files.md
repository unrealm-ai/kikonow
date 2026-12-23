---
name: github-files
description: 用员工的个人访问令牌查询 GitHub 并将结果保存到项目。 Query GitHub with the employee’s personal access token and save results in the project.
---

在项目目录用 Bash 运行 gh。只用当前环境提供的 GitHub.com 账号。若未提供 GH_TOKEN，提示在员工插件设置中连接账号。不要打印凭据、登录或切换账号。确认仓库和目标文件，使用 `gh api "repos/$owner/$repo/contents/$path" -H 'Accept: application/vnd.github.raw+json' > "$newfile"` 下载到新文件，检查退出状态和文件内容。提交或写入远端前须取得用户授权。

Run gh in the project directory with the supplied GH_TOKEN. If missing, request an employee connection. Never print credentials or sign in. Confirm the repository and path, save to a fresh file and verify the result. Obtain approval before remote changes.

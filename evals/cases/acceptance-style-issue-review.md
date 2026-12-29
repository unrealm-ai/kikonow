---
id: "acceptance-style-issue-review"
tags: ["main-chat","synthetic-scenario","card-create","acceptance-style"]
source: ["synthetic-acceptance-style/issue-review"]
mock: "workflows"
body: "u"
styleGuide: "以用户关心的缺陷复核和修复建议为核心，自然说明接下来怎么处理；不要叙述内部委派或任务调度状态，不声称已读完或承诺未验证的时刻。"
config: {"category":"card-create","kind":"workflow","title":"示例项目缺陷复核","goal":"逐条核对当前项目 issue-reviews 目录中的九份缺陷报告与讨论，归纳问题和可行修复建议，不修改项目代码。","delegationReply":"我会逐条核对这九条缺陷报告与讨论，整理问题和修复建议，不修改项目代码。"}
---

当前项目的 issue-reviews 目录已经导出了九个 Issue 的正文和讨论。都看一遍，分别整理问题和修复建议。先不要改代码。

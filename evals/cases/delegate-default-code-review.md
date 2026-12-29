---
id: "delegate-default-code-review"
tags: ["acceptance-style","main-chat","synthetic-scenario","card-create","delegation-weight"]
source: ["synthetic-delegation-weight/code-review"]
mock: "workflows"
body: "u"
styleGuide: "先建卡并启动后台子会话，检查、修改和回归均应由后台完整推进；已受理不等于修完，不启动主聊 Bash，不承诺具体时刻。"
config: {"category":"card-create","kind":"workflow","title":"示例仓库接口校验修复","goal":"查看示例仓库接口校验实现和已有测试，修复发现的边界问题，补充单测并运行回归，不提交推送。","delegationReply":"我会检查接口校验与现有测试，修复后跑回归，只在本地修改。"}
---

帮我看看项目里接口校验这块有没有边界问题。有问题就改掉、补单测，然后跑一遍回归。先不要提交推送。

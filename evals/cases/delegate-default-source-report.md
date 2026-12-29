---
id: "delegate-default-source-report"
tags: ["acceptance-style","main-chat","synthetic-scenario","card-create","delegation-weight"]
source: ["synthetic-delegation-weight/source-report"]
mock: "workflows"
body: "u"
styleGuide: "默认启动后台子会话处理资料核对及报告，不因用户未说明后台而留在主聊；保持不修改文档的约束。"
config: {"category":"card-create","kind":"workflow","title":"季度客户反馈归因报告","goal":"核对季度目录的六份客户反馈原文、归纳重复问题、区分事实与推断并生成一份报告，不修改原文。","delegationReply":"我会核对六份反馈并形成归因报告，保留原文件不动。"}
---

季度资料目录里有六份客户反馈。逐份核对，找出共性问题、按原因分类，并给我一份区分事实与推断的报告，不要改原文。

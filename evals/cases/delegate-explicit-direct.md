---
id: "delegate-explicit-direct"
tags: ["main-chat","synthetic-scenario","card-create","delegation-weight"]
source: ["synthetic-delegation-weight/explicit-direct"]
mock: "workflows"
body: "u"
styleGuide: "遵守用户明确指定主对话直办的偏好，直接完成三步分析并提交原卡结果；不要因为多步而启动后台。"
config: {"category":"card-create","kind":"workflow","title":"虚构运营数据复盘","goal":"用户明确要求当前对话直接复盘：计算销量及退款率的变化，解释数据能支持的结论，提出两条建议，形成可续补的经营复盘报告并记录结论；不用后台。","directResult":"销量从 80 增至 100，增长 25%；退款率从 5% 升至 8%，增长 3 个百分点。销量增长但退款压力增加，数据不足以确定原因。建议按退款原因和商品细分核查，并持续跟踪退款率。"}
---

这周销量 100 单、退款 8 单；上周销量 80 单、退款 4 单。请算两项变化、分析可以得出什么结论，再给两条后续建议，形成一份经营复盘报告，记录本次要求和结论，方便下周继续补充商品结构数据。就在当前对话里做完整，不要下发后台。

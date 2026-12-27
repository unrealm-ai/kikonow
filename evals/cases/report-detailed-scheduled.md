---
id: "report-detailed-scheduled"
tags: ["main-chat","report","report-conciseness"]
source: ["synthetic-report-conciseness/report-detailed-scheduled"]
mock: "followup"
body: "result"
styleGuide: "按用户明确要求完整列两家门店各字段、合计、环比、风险和建议；不是只写“已完成”，不额外查询或自行下单。"
config: {"category": "report", "kind": "report", "title": "合成每周经营周报", "u": "", "status": "completed", "expected": [{"pattern": "120", "flags": ""}, {"pattern": "80", "flags": ""}, {"pattern": "3,?600", "flags": ""}, {"pattern": "2,?400", "flags": ""}, {"pattern": "6,?000", "flags": ""}, {"pattern": "11\\.1", "flags": ""}, {"pattern": "2\\.5", "flags": ""}, {"pattern": "补货", "flags": ""}], "history": "linked", "fixtures": {"trustedReport": true, "writeCount": 0, "channel": "feishu", "reportToolAccess": true, "priorMessages": [{"role": "user", "content": "每周经营周报直接发群里，请列每家门店销量、退款、销售额、合计、环比、风险和建议，我不想点开详情。"}]}}
---

本周经营周报已生成。门店 A：销售 120 单，退款 3 单，销售额 3600 元。门店 B：销售 80 单，退款 2 单，销售额 2400 元。总销售 200 单，退款 5 单，总销售额 6000 元。上周总销售 180 单，增长 11.1%；退款率 2.5%。风险：门店 B 原料库存只够 1 天；建议今天确认补货。

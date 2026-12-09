---
created_at: "2026-12-10T03:47:43+08:00"
created_by: lesismal
actor: agent:dsh
branch: main
commit: 913a965a
note: 工作台的 AI 助手可从网页配置并开启/关闭：ai 模块常驻、默认关闭；admin.assistant.enabled、store 的开关与 POST /api/m/ai/state 立即生效；关闭后对话/工具/提案/MCP 关闭并结束进行中的回答；设置页总开关、“开始”页、面板入口与 Global 助手区块；决定 039、I250 文档。make test-changed 与 go test -race ./assistant/ ./assistant/mcp/ 已通过。
---

Next todo: M1-T02 工作台：设置页开关、未启用引导页、入口随状态显示

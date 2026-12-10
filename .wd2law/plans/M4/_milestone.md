---
id: M4
title: 隧道多协议传输：KCP 与 HTTP/2（h2/h2c），每个角色可配多种协议
status: done
owner: lesismal
started_at: "2026-12-10T21:53:41+08:00"
finished_at: "2026-12-10T22:14:30+08:00"
created_at: "2026-12-10T21:53:33+08:00"
created_by: lesismal
updated_at: "2026-12-10T22:14:30+08:00"
updated_by: lesismal
order: 4
---

把 fib 支持的、可做隧道载体的协议补进 fit 的隧道：新增 kcp、h2、h2c；hub 监听与 node/proxy 端点都可列多个协议

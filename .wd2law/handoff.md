---
created_at: "2026-12-10T22:14:20+08:00"
created_by: lesismal
actor: agent:dsh
branch: main
commit: 2b36823a
note: 隧道新增 kcp/h2/h2c 传输；config 与 hub/node/proxy 多协议；控制台、助手、决定 041 与中英文文档；e2e 与 make test-changed 通过
sessions:
    - S20261210-215341
---

## S20261210-215341 [open] 把 fib 支持的 kcp、http/2 纳入隧道传输：新增 kcp、h2、h2c 协议，各角色可配多个协议
- by lesismal (agent:dsh) [main], since 12-10 21:53, tasks M4-T01
- last: M4-T01 完成：config kcp/h2/h2c；transport/kcp 与 transport/h2；hub/uplink 接入；e2e kcp/h2/h2c + 多协议通过；test-changed 通过

---
created_at: "2026-12-11T15:49:38+08:00"
created_by: lesismal
actor: agent:dsh
branch: main
commit: 06cd4fe8
note: M14-T03 完成：tls-acme 技能补 CA 预设（LE/LE staging/ZeroSSL/自定义 URL）与 ZeroSSL 的 EAB（kid/hmac_key 来源、密钥处理、注册被拒的 externalAccountRequired、如何用 certs_list/status_get 验证），新增 ca 输入与两条示例；prompt 一句说明 ZeroSSL 需要 EAB（为守住对话窗口只留简短一句）；Functions 的 certs_list 说明 ACME 设置；console 指南中英补 ACME 页 CA 卡与 EAB；决策 045 中英；assistant/workbench/docs 测试（含 -race）通过。
---

Next todo: M14-T04 迭代收尾：dev-plan 与 progress 中英、全量 CI、清理与提交

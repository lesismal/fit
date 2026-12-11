---
created_at: "2026-12-11T15:41:29+08:00"
created_by: lesismal
actor: agent:dsh
branch: main
commit: ca9c5f63
note: M14-T01 完成：acme.external_account_binding（kid/hmac_key，base64url 解码，两者必须同时给出），tlsmgr 注册带 EAB；CA 目录常量（LE/LE staging/ZeroSSL）；schema、参考文档、模板与 schema-zh 同步；fakeCA 断言 EAB JWS 的 kid/alg/url 与 HMAC 签名，Pebble 要求 EAB 时签发成功、未配置时被拒（已装 pebble 实测）；config/tlsmgr/schema/workbench/docs 测试与 make test-changed 通过。
sessions:
    - S20261211-153149
---

## S20261211-153149 [open] 后端：acme.external_account_binding（kid/hmac_key）与注册时 EAB，CA 预设常量与 schema/参考文档
- by lesismal (agent:dsh) [main], since 12-11 15:31, tasks M14-T01

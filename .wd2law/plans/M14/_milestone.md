---
id: M14
title: ACME 配置：CA 预设下拉（Let's Encrypt / ZeroSSL）与 EAB，支持自定义目录
status: done
owner: lesismal
started_at: "2026-12-11T15:31:49+08:00"
finished_at: "2026-12-11T15:59:23+08:00"
created_at: "2026-12-11T15:31:35+08:00"
created_by: lesismal
updated_at: "2026-12-11T15:59:23+08:00"
updated_by: lesismal
order: 14
---

用户要求（2026-12-11）：ACME 配置支持从下拉框选择 Let's Encrypt 或 ZeroSSL，选择后填充对应默认参数，也支持用户自己输入。已确认完整支持 ZeroSSL 的 EAB（external_account_binding：kid + hmac_key），注册时带上；预设 Let's Encrypt（默认）、Let's Encrypt staging、ZeroSSL，自定义可输入任意 directory。助手内容与中英文档按规则 29 同批交付。

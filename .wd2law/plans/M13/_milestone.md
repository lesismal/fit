---
id: M13
title: AI 助手执行能力：经 Admin API 在本地与集群成员上执行操作（默认面板确认，受保护路径除外）
status: done
owner: lesismal
started_at: "2026-12-11T12:57:18+08:00"
finished_at: "2026-12-11T15:16:56+08:00"
created_at: "2026-12-11T12:56:44+08:00"
created_by: lesismal
updated_at: "2026-12-11T15:16:56+08:00"
updated_by: lesismal
order: 13
---

用户要求（2026-12-11）：AI 助手增加在管理页面执行的能力——通过请求 fit 管理 API 执行；管理端的助手要执行其他节点的配置时，再经管理端调用该节点的管理 API。已确认：允许任意 Admin API（除令牌、用户/密码、助手设置、管理端监听/隧道、store 导入导出等受保护路径）；默认面板确认，可按用户关闭；集群成员执行需要成员上的管理员角色、管理端非只读、成员 schema 兼容。

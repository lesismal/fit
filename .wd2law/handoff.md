---
created_at: "2026-12-11T22:14:22+08:00"
created_by: lesismal
actor: agent:dsh
branch: main
commit: 99043dc4
note: M14-T05 完成：CA 下拉改为 Let's Encrypt / ZeroSSL / 自定义三项（staging 作为自定义 directory，说明在 ca.custom.note 与 schema 描述里）；选自定义清掉预设 directory（保留已是自定义的 URL）、acmePick 让其停在自定义，手输 directory 时选择器实时跟随，fit:config 后清除临时选择；中英文案、console 指南、决策 045、dev-plan 中英同步；TestACMEPageCA 更新（三项、无 staging 项、自定义清除与实时同步、fit:config 重置），go test -race ./app/workbench ./docs ./schema 通过，JS 语法检查通过。
---

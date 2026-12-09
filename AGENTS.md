<!-- wd2law:begin -->
## wd2law 项目管理
- 项目状态在 `.wd2law/`，只通过 `wd2law` CLI 修改，不要整体读取；开始或继续工作先运行 `wd2law`。
- 开始任务 `wd2law start [任务]`；暂停或上下文很长时 `wd2law note "进展"`。
- 任务完成用 `wd2law done` 并按其输出清理；交接用 `wd2law save`。命令详见 `wd2law` skill。

### 项目规则
- 开发规则以 [docs/rules.md](../../docs/rules.md) 为准，本文件只是提醒，不替代它。
- 功能任务只跑基本 CI 测试（规则 26）：工作中 `make test-changed`，推送前跑一次完整的 `go test -race ./...`；不在本机跑压测、基准、A/B 或性能剖析（规则 16-18）。
- 收尾清理二进制、测试二进制、临时文件、容器与 worktree（规则 25）。
- 迭代完成时同步更新 `docs/dev-plan.md`、`docs/dev-plan.zh-CN.md`、`docs/progress.md`、`docs/progress.zh-CN.md`。
- 约定：branch `main`；build `go build ./...`；test `make test-changed`
<!-- wd2law:end -->

# fit

The development rules below are loaded into every session and bind every change here; the
summary after them does not replace them.

@docs/rules.md

In short: nothing blocks a fib worker, bodies are streamed with `OnBody` and fib's asynchronous
clients, every buffer, queue and resource is bounded, every data plane feature is tested against
slow peers, large bodies and cut connections, every feature the assistant can explain or act on
ships with its prompt, tools, skill and Ask AI buttons in the same task (rule 29), and what fib
cannot do yet is written up in [docs/fib-api-requests.md](docs/fib-api-requests.md) and added to
fib (the sibling repository `../fib`), by fit's sessions too, then pushed to fib's `main`, and fit
moves to that commit by its hash (rule 19), with no tag needed; it is never worked around in fit in
breach of the rules.

**Load tests (rules 16-18) never run on this machine.** The benchmark host's Linux is the only
reference: no load tests or benchmarks on Windows, macOS, or Docker on Windows or macOS. Benchmarks (`go test -bench`), A/B
comparisons, perf profiles, and stress or flake reproduction (high `-count`, `-cpu`, GOMAXPROCS
limits, parallel packages under load) run on the benchmark host,
`ssh -S ~/.ssh/fitbench.sock root@100.64.0.2` (Linux, no Go: cross-build with
`GOOS=linux GOARCH=amd64 go build` or `go test -c`, copy over, run there). Locally run only
ordinary tests: `go test -race ./...`, vet, staticcheck. A brief for another session that
involves any of this says so explicitly. A user-level hook refuses such commands locally.

**Feature tasks run only the basic CI tests** (rule 26): no load tests, benchmarks, A/B
comparisons, profiles or stress runs, here or on the benchmark host, unless the user asks for one in
that task. Benchmarks are the maintainer's separate tasks (HTTPArena and the like); a feature task
says in its report what should be measured.

**A feature ships with its assistant content** (rule 29): a new or changed feature people configure
or operate also gets the system prompt's concepts, its read and propose tools, a built-in skill, the
Functions page's words, the pages' Ask AI buttons and both languages of docs, in the same task. A
feature none of that fits — a benchmark, an internal refactor, an fib request — says so in its
report.

**Verification is sized to the change (rules 20-23):** `make test-changed` while working, the
full `go test -race ./...` once before a push; benchmarks only for the hot path and only in a benchmark task (rule 26), with
`bench/ab.sh` (started in the background, read with `-report` before the push) and
`bench/microbench.sh`; the full harness only at a milestone's end.

**Clean up after every development, test and benchmark run (rule 25):** binaries, test binaries,
`bench/.work`, copies, worktrees, containers and temporary files, here and on the benchmark host,
whose disk every session shares.

For iteration work, also read [docs/progress.md](docs/progress.md) and the iteration's section in
[docs/dev-plan.md](docs/dev-plan.md); when an iteration is done, update both dev-plan files and
both progress files.

<!-- wd2law:begin -->
## wd2law 项目管理
- 项目状态在 `.wd2law/`，只通过 `wd2law` CLI 修改，不要整体读取；开始或继续工作先运行 `wd2law`。
- 开始任务 `wd2law start [任务]`；暂停或上下文很长时 `wd2law note "进展"`。
- 任务完成用 `wd2law done` 并按其输出清理；交接用 `wd2law save`。命令详见 `wd2law` skill。

### 项目规则
- 开发规则以 `docs/rules.md` 为准，本文件只是提醒，不替代它。
- 功能任务只跑基本 CI 测试（规则 26）：工作中 `make test-changed`，推送前跑一次完整的 `go test -race ./...`；不在本机跑压测、基准、A/B 或性能剖析（规则 16-18）。
- 收尾清理二进制、测试二进制、临时文件、容器与 worktree（规则 25）。
- 迭代完成时同步更新 `docs/dev-plan.md`、`docs/dev-plan.zh-CN.md`、`docs/progress.md`、`docs/progress.zh-CN.md`。
- 约定：branch `main`；build `go build ./...`；test `make test-changed`
<!-- wd2law:end -->

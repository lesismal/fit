# 047：bench 中参考 HttpArena 的健壮性攻击

[English](047-bench-resilience.md) | [简体中文](047-bench-resilience.zh-CN.md)

状态：已接受（2026-12-18）。

## 背景

fit 的 bench 比较服务器的吞吐和空闲内存，但没有用对抗性请求测试它们会不会耗尽内存、CPU、连接或文件描述符。HttpArena 有
一套健壮性测试集：43 个攻击覆盖 HTTP/1.1、HTTP/2、WebSocket 和 TLS，每个攻击都跑在一个新的、限制内存和 CPU 的容器里，
判定来自容器的 OOM 状态、每秒存活探测、峰值内存和恢复时间。它的 Go 攻击客户端无第三方依赖，采用 MIT 许可。bench 的服务器
都是代理，提供 `/proxy`、`/proxy/upload`、`/proxy/large` 和 `/ws`，不是 HttpArena 的 `/baseline11`、`/echo`、`/json/N`
和 `/parse`。

## 决定

1. **`fitbench resilience` 子命令对 bench 的服务器跑这些攻击。** 它移植 HttpArena Go 攻击客户端的 42 个攻击；不包含
   `dheat`，因为它需要能提供有限域 DHE 的 TLS 客户端，而 Go 的 `crypto/tls` 做不到。每个攻击启动一个新的服务器容器，
   带 `--memory 4g --memory-swap 4g`，绑在一个物理核及其 SMT 兄弟线程上；后端拿另一个核，其余 CPU 给攻击客户端。
   `abort-storm` 和 `fd-exhaustion` 还把服务器的文件描述符上限降到 4096，`abort-storm` 在 Docker 的 init 下运行。

2. **用 bench 的路由替代 HttpArena 的端点。** `/proxy` 是存活探测和 GET 路由，`/proxy/upload` 是接收请求体的后端；
   `/proxy/vendor.js` 是慢读、Range、窗口挂死和 abort-storm 攻击使用的 300 KiB 资源，`/proxy/large` 仍是吞吐下载的
   1 MiB 响应。nginx、Caddy 和 fit 在 fitbench 把资源写入 www volume 后由自己的静态处理器提供它；Traefik、Envoy 和
   Gately 把它代理到 sink。`pipelining-flood` 对有 `/fixed` 的服务器使用 `/fixed`，其余使用 `/proxy`。`/ws` 是
   WebSocket 路由；`/parse` 由 `idleconn -serve-sink` 后端返回 404，因此解析器差异攻击记为 `no-endpoint`、不计分。
   没有 h2c 的服务器跳过 h2c 攻击。

3. **攻击客户端按 MIT 许可改编自 HttpArena。** `bench/cmd/resilienceattacker` 保留许可和署名。内存盒子和攻击规模沿用
   HttpArena 的 `RES_*` 环境变量名与默认值，结果沿用它的判定和计分：`survived` 1 分、`degraded` ½ 分、
   `hung`/`crashed`/`oom-killed`/`error` 0 分；`no-endpoint` 与 `skipped` 不计分。一次运行把 JSON 写到
   `bench/results/resilience-<时间>/`。

## 被否决的方案

- **自己重写这些攻击。** HttpArena 的客户端是攻击报文格式与判定规则的参考；移植它能保持两者可比。
- **运行时依赖一份 HttpArena 仓库。** bench 必须自包含，因此把攻击客户端和许可复制进本仓库。
- **同时使用 HttpArena 的 Python 客户端。** Go 客户端已覆盖 bench 需要的全部 42 个攻击，也让压测机不必依赖 Python；
  只有 `dheat` 是 Python 独有的攻击。
- **对每个服务器自己的静态处理器跑静态文件的 Range 攻击。** Traefik、Envoy 和 Gately 在这里不提供文件；通过共享后端的
  大响应让六个服务器可以比较，不过它测的是经过代理的 Range 路径，而不是文件服务器。

## 影响

- `fitbench resilience` 是单独的、有破坏性的模式；吞吐方案和 `benchreport` 不变。
- `idleconn` 增加 `-serve-sink`，作为健壮性测试的后端。
- 攻击客户端在 `bench/cmd/resilienceattacker` 引入 MIT 许可；bench 的中英文 README 说明该模式、端点和 `RES_*` 旋钮。
- 健壮性结果是单独的 JSON，不计入吞吐得分；功能任务不在压测机上运行它。

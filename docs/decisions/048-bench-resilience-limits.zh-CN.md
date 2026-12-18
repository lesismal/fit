# 048：让 bench 通过健壮性盒子的服务器限制

[English](048-bench-resilience-limits.md) | [简体中文](048-bench-resilience-limits.zh-CN.md)

状态：已接受（2026-12-18）。

## 背景

2026-12-17 在 5090 上的第一轮健壮性测试留下 50 个 OOM 和 4 个启动错误，主要来自 4 GiB 盒子
里 32,768 个连接下的请求头、请求体、慢响应和 300 KiB vendor 资源。用户要求逐个调整各框架的
bench 配置，在修复这些失败的同时尽量保持吞吐测试的性能。这一轮还发现第一份报告的 h2c 结果无效：
主机的 8081 被 `strata.py serve` 占用，配置改到了 18081，但 fitbench 二进制仍攻击 8081。
用同样的端口重映射重新编译后，真实的 h2c 失败也暴露出来。

## 决定

1. **保留吞吐配置的共有上限，只加入吞吐场景不会触发的边界。** nginx 使用更小的请求头缓冲、
   `max_ranges 8`、`lingering_close off`、更小的代理/输出缓冲，以及 h2c 32 流和 1 秒
   `send_timeout`。Caddy 上限 2 KiB 请求头、16 MiB 请求体，2 秒超时只作用于 `/proxy/upload`
   与 `/proxy/vendor.js`，另有 h2c 服务器超时和 `GOMEMLIMIT=2GiB`。Traefik 使用
   `maxHeaderBytes 2048`、h2c 32 流和 2 秒超时、`GOMEMLIMIT=2GiB`。Envoy 使用 16 KiB
   每连接缓冲和 4 KiB 请求头上限。Gately 使用 `GOMEMLIMIT=2GiB`（它的配置没有请求头或请求体
   上限）。fit 使用 `max_header_bytes 8KiB` 和 `GOMEMLIMIT=2GiB`。

2. **使用攻击真正对应的端点。** fitbench 向 www volume 写入 300 KiB 的 `vendor.js`。
   nginx、Caddy 和 fit 由静态处理器提供 `/proxy/vendor.js`，和 HttpArena 提供
   `/static/vendor.js` 一样；Traefik、Envoy 和 Gately 把该路径代理到 sink。`pipelining-flood`
   对有 `/fixed` 的服务器使用 `/fixed`，其余使用 `/proxy`。`/proxy/large` 仍是 1 MiB 的吞吐下载。

3. **单独调整 h2c 限制。** nginx 的 h2c 服务器使用 32 流和 1 秒 `send_timeout`；Caddy 与
   Traefik 的 h2c 服务器使用 2 秒超时，Traefik 另把 h2c 限制为 32 流。TLS 与 WebSocket 路径
   保留原有限制，因此吞吐测试和长连接 WebSocket 不会被缩短。

4. **调整后测量正常一轮。** 默认测试与之前的 5090 一轮相差约 5% 以内：nginx、Caddy、Traefik
   和 fit 约 2–3%；Caddy 的 fixed h2c 约低 3.4%，Envoy 的 proxy h2 约低 4.7%。结果在
   `bench/results/run-20261218-tuned/`。

## 修正后的结果

修正后的全量运行在 `bench/results/resilience-final/report.md`：nginx 36/36、Caddy 32.5/36、
Traefik 27/36、Envoy 30/36、Gately 19.5/28、fit 36/36（随后由决定 049 进一步修复）。更早的 2026-12-17/164003 目录已标记
作废，因为它的 h2c 结果打到了主机服务而不是被测服务器。

## 仍然存在的失败

框架配置不能覆盖所有 h2c 控制帧洪水和停滞流；Caddy/Traefik 的 settings 与 ping 帧、Envoy 的
rapid-reset 与 window-stall，以及 Traefik 和 Envoy 的 slow-read/large-upload/range-bomb、Gately 的
请求头/慢读/range 仍会 OOM 或挂起。Gately 没有请求头或请求体上限配置；Traefik 和 Envoy 没有既能限制
响应又不影响 WebSocket 的安全路由超时。fit 自身的失败随后由决定 049 修复：它的 36 个计分攻击全部通过。
降低攻击连接数或提高 `RES_MEM` 只会掩盖这些问题，所以套件保留 HttpArena 的盒子并如实报告。

## 影响

bench 的吞吐轮保持可比，而健壮性测试现在暴露的是各框架真正剩下的限制，不再是配置里没有边界的
缓冲。限制放在服务器配置和 Go 服务器在 `servers.go` 里的 `GOMEMLIMIT` 中，不放在攻击客户端里。

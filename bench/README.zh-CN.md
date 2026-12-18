# fit 压测工具

[English](README.md) | [简体中文](README.zh-CN.md)

这套工具用等价的配置、同样的压测客户端跑 nginx、Caddy、Traefik、Envoy、Gately 和 fit，把结果连同硬件、版本和
参数一起写成 JSON。fit 用它对照[路线图](../docs/roadmap.zh-CN.md)里的性能目标检查自己。

## 运行

在仓库根目录、一台装有 Docker 和 Go 的 Linux 机器上，一条命令：

```bash
go run ./bench/cmd/fitbench
```

它为 Linux 编译 fit 和 `idleconn`，构建压测客户端镜像，拉取各服务器镜像，让每个服务器跑完每个场景，
写出 `bench/results/run-<时间>/results.json`。默认参数下全程约 20 分钟。`go run ./bench/cmd/fitbench -h`
列出全部参数，常用的有：

| 参数 | 默认值 | |
| --- | --- | --- |
| `-servers` | `nginx,caddy,traefik,envoy,gately,fit` | 要跑的服务器 |
| `-scenarios` | `fixed,static,proxy` | 吞吐场景；为空则不跑 |
| `-protocols` | `http/1.1,h2c,h2,h3` | |
| `-idle` | `http1,tls,ws` | 要测内存的空闲连接类型；为空则不测 |
| `-duration`、`-warmup` | `30s`、`5s` | 每轮测量时长，以及测量前不计入的预热 |
| `-connections` | `256` | wrk 的连接数 |
| `-h2-connections`、`-h2-streams` | `64`、`32` | h2load 的连接数和每连接并发流数，h2c、h2 和 h3 相同 |
| `-idle-connections`、`-idle-settle` | `10000`、`5s` | |
| `-network` | Linux 上为 `host`，其他系统为 `bridge` | |
| `-server-cpus`、`-client-cpus`、`-backend-cpus` | 按 Docker 可用的 CPU 划分 | CPU 列表，如 `0-7` |
| `-backend-conns`、`-backlog` | 本轮在途请求数的 1.5 倍向上取到 2 的幂、至少 16,384；压测机的 `somaxconn` | 渲染配置所用的[对齐设置](#对齐的设置) |
| `-derived` | | 本轮所属的方案，即 `fitbench plan -format json` 的输出，记入结果的 `params` |
| `-nginx-image`、`-caddy-image`、`-traefik-image`、`-envoy-image`、`-gately-image`、`-base-image` | 固定的版本 | |
| `-out` | `bench/results/run-<时间>/results.json` | |

fit 的结果只来自压测机，即使用 `-network host` 的 Linux 机器（[规则 16](../docs/rules.zh-CN.md#八压测)）。
工具在 macOS 或 Windows 的 Docker Desktop 下（虚拟机里，走 bridge 网络）仍能启动，但这样跑出的结果不采用：
虚拟机、bridge 网络和共享的 CPU 都有 Linux 主机没有的开销。

## 对比两个版本

大多数改动用不到完整的基准框架（[规则 20–23](../docs/rules.zh-CN.md#十按改动大小验证)）。下面两个脚本都在本机
交叉编译 linux/amd64，通过 ssh master 在压测机上运行。

- `bench/ab.sh [选项] A B` 对比 fit 的两个 git ref（或 `work`，即工作区）：只跑 fit，只跑给定的场景和协议
  （`-scenarios`、`-protocols`），预热 2 秒后每次跑 10 秒，A、B 交替 3 轮；`-extra` 追加到 fit 的配置
  `bench/configs/fit/fit.conf`（访问日志、指标等）。它在压测机上启动后返回一个 id；`bench/ab.sh -report ID` 取回已完成的结果，汇总每秒请求数和每请求
  CPU，变化超过 1%（`AB_NOISE`）且超出各轮波动才标出；`-wait ID` 等到结束。一个场景一个协议约一分半，默认组合约
  八分钟。
- `bench/microbench.sh [-C 仓库] -pkg 包 -bench 正则 A B` 在压测机上对两个 ref 交替各跑 10 次某个包的微基准，
  本机用 benchstat 对比；`-C ../fib` 用于 fib。约一分钟。
- `bench/vod.sh [输出目录]` 对比 `vod` 处理器与用 nginx 提供事先用 ffmpeg 切好的同一批文件的 HLS：每秒分片数、MB/s、
  p99 以及服务器的常驻内存；fit 分两种情形：缓存装得下所有分片（`fit-hot`），以及只装得下少数分片（`fit-cold`，
  每个分片都重新读取和封装）。它在本机构建 fit，在压测机上以 `flock /root/bench.lock` 运行 `bench/vod/host.sh`；
  媒体库在第一次运行时在压测机上用 ffmpeg 生成。约五分钟。
- `bench/relay/host.sh DIR [ROUNDS] [SCENARIOS...]` 对比 fit 字节转发的两个构建，这是 fitbench 的场景测不到的：L4 TCP 代理和
  WebSocket（HTTP/1.1 Upgrade）代理。[`relaybench`](cmd/relaybench) 既做后端（echo、在 101 之后的 echo、一直写的数据源），也做
  负载（`echo`：64 B 或 16 KiB 的往返，ops/s 和 p50/p99/p999；`download`：尽快读，或 200 个每秒 2 MB 的慢读者），并从 `/proc`
  读取 fit 的 CPU 和 RSS 峰值。DIR 里放 `fit-A`、`fit-B`（linux/amd64）、`relaybench` 和 [`relay/fit.json`](relay/fit.json)；
  每次运行单独启动一个 fit，fit 绑 CPU 0,1,8,9，后端 2,3,10,11，负载 4-7,12-15，每轮交换 A、B 的顺序。在
  `/root/akio-bench/quiet.sh run flock -x /root/fitbench.lock` 下运行。8 个场景跑 5 轮约 20 分钟。

## 各进程跑在哪里

每个进程都在自己的容器里，绑定到各自的 CPU，`nofile` 调到 1048576：

- **被测服务器**：一次一个，用官方镜像（fit 用本次编译的二进制，跑在 `ubuntu:24.04` 上）；
- **压测客户端**：wrk 和 h2load，用 Ubuntu 的 glibc 版本，另有 curl 和 `idleconn`；HTTP/3 用从源码构建的
  h2load 1.68（ngtcp2 1.16、nghttp3 1.12，基于 OpenSSL 3.5 的 QUIC API，见
  [`loadgen/Dockerfile.h3`](loadgen/Dockerfile.h3)）和 Debian trixie 的 curl，在单独的容器里、同样的 CPU 上；
  没有发行版提供支持 HTTP/3 的 h2load，所以第一次运行时要花几分钟构建；
- **代理后端**：nginx，对 API、大文件下载和上传之外的所有请求返回固定响应，端口 9000
  （[`configs/backends/proxy.conf`](configs/backends/proxy.conf)）；
- **缓存源站**：nginx 对 `/cache/` 下的每个路径都回答 4 KiB，对 `/edge/` 下的路径回答网站的文件，新鲜期 10 分钟
  （`Cache-Control: max-age=600`），端口 9003，并在 127.0.0.1:9004 用 `stub_status` 计数它回答的请求
  （[`configs/backends/origin.conf`](configs/backends/origin.conf)）；
- **WebSocket 后端**：`idleconn -serve-ws`，接受升级并保持连接，端口 9001。

单独运行、有 N 个 CPU 时，后端分八分之一（至少一个），其余的服务器和压测客户端各一半。nginx 每个服务器 CPU
一个 worker；Go 写的服务器通过 CPU 亲和性看到分给它的 CPU。

## 场景

[`configs`](configs) 里每个服务器的配置都在五个端口上提供同样的路由：8080 是 HTTP/1.1，由 wrk 压；8443 是 TLS 1.3
上的 HTTP/1.1（`https/1.1`），由 wrk 压；8081 是 h2c（预先知道的明文 HTTP/2），由 h2load 压；8445 是 h2（走 TLS
1.3、经 ALPN 协商的 HTTP/2），由 h2load 压；UDP 8444 是 HTTP/3，走 TLS 1.3，由支持 HTTP/3 的 h2load 压。Gately
没有 h2c 入口：它的另外四个端口提供这些路由。fit 的配置用它自己的 `.conf` 格式；Gately 的是
[`configs/gately`](configs/gately) 下的 JSON 文件，fitbench 把它挂进容器，Gately 启动时按 `-apply` 应用到自己的配置
目录。h2 和 HTTP/3 用工具自带的一次性证书；Gately 的证书以上传方式写进它的配置，因为它的文件来源要到第一次 30 秒
检查才读文件。连接数和并发流数与 h2c 相同。

自己设置 UDP socket 缓冲区的 QUIC 服务器（Caddy 和 Traefik 通过 quic-go 申请约 7 MB）最多只能拿到主机的
`net.core.rmem_max` 和 `wmem_max`。压测机自 2026-10-23 起把两者设为 7500000，写在
`/etc/sysctl.d/90-fitbench-udp-buffers.conf`。

| 场景 | 路径 | 响应 |
| --- | --- | --- |
| `fixed` | `/fixed` | 200，`text/plain`，`hello, world` |
| `static` | `/static/small.html` | [`www/static/small.html`](www/static/small.html)，1 KiB |
| `proxy` | `/proxy` | 经 HTTP/1.1 长连接代理到后端；`hello, world` |
| `cache-hot` | `/cache/hot` | 经服务器的缓存到缓存后端：同一个路径，反复请求；4 KiB |
| `cache-zipf` | `/cache/1` 到 `/cache/100000` | 同上，100,000 个路径，第 n 热门的路径被请求的频率为 1/n（齐夫定律，见 [`loadgen/zipf.lua`](loadgen/zipf.lua)）；只用 HTTP/1.1 |

缓存场景只有点名时才运行（`-scenarios cache-hot,cache-zipf`）。每个服务器保存 1 GiB 的响应：nginx 的
`proxy_cache` 在磁盘上（因而在页缓存中），并开启锁；fit 的 `cache` 在内存中；Gately 的代理站点缓存也在内存中
（单条最多 4 MiB，是它的上限）。100,000 个路径的 4 KiB 响应约 430 MB，因此齐夫场景既测速度，也测各自保住了多少
热门路径。其结果另外记录本轮中到达缓存后端的请求数（取自其 `stub_status`），以及命中率，即服务器不经源站回答的
请求所占比例。只有 Linux 的 host 网络能访问到源站的计数器。

后端都是 nginx，配置在单独的 [`configs/backends`](configs/backends) 目录：它不是被测服务器之一，在自己的 CPU 上（压测方案中为 6 个）
足够快，且对每个服务器都相同，代理的结果反映的是代理本身，而不是它的后端。

各服务器共有的设置都已对齐，见[对齐的设置](#对齐的设置)，没有服务器被其他服务器没有的自身配置限制拖累。

每轮之前，工具先用该协议请求一次，检查状态码、协议和响应体是否符合预期，配置走样的服务器会报错，
而不是测了别的东西。服务器不支持的场景记为跳过：Traefik 只能代理，Envoy 不提供静态文件，Caddy、Traefik 和 Envoy
在这里没有自带的缓存；fit 在 I12 支持 `static`，在 I15 支持 `proxy`，在 I69 支持缓存场景。Gately 在这里的站点是
带缓存的代理站点：它跑代理、API 和缓存场景，不提供文件，也没有 h2c。它的缓存不保存带 Cookie 的请求，而网站工作负载
的浏览器请求头带 Cookie，因此它不跑 `edge`。Gately 以默认模块运行，管理界面只监听回环地址上由系统分配的端口；配置关闭了它的更新检查
和网卡流量历史，运行日志只留在内存中。

每轮测量记录每秒请求数、延迟（wrk 给出百分位；h2load 不给百分位，只有均值、标准差和最大值）、按
类型分的错误数、服务器用掉的 CPU（取自其 cgroup 的 `cpu.stat`，以核数计），以及结束时的内存
（cgroup 的 `memory.current`，和 `memory.stat` 里的 `anon`）。

每轮都用一个为它新启动的服务器，上一轮留在内存里的东西不会算进下一轮。服务器稳定后读一次匿名内存
（`anon_start_bytes`），预热和测量期间每 100ms 读一次并保留最大值（`anon_peak_bytes`），都从主机上的 cgroup
文件读取，不占服务器的资源。由此算出每轮的能效：

| 字段 | |
| --- | --- |
| `cpu_us_per_request` | 每个请求花掉服务器的 CPU 时间，单位 µs |
| `requests_per_sec_per_mib` | 每 MiB 峰值匿名内存对应的每秒请求数 |
| `bytes_per_in_flight` | 峰值减去起始匿名内存，再除以在途请求数（`in_flight`：HTTP/1.1 为 256 个连接，或 wrk 实际打开的其线程数的倍数，h2c、h2 和 HTTP/3 为 64 个连接各 32 个流） |

fit 的协程数取自其 Admin API 的 `go_goroutines`，压测配置让它监听 127.0.0.1:9005（只有主机网络下工具才
连得到）：就绪一秒后读一次（`startup_goroutines`），每次预热和测量期间（每轮都用新启动的服务器）每 100ms 读一次并保留最大值
（`goroutines_max`），空闲连接打开前和保持时各读一次（`goroutines_before`、`goroutines_after`）。计数包括
Admin API 自己的几个协程；短于 100ms 的峰值可能落在两次采样之间。

## 工作负载

[压测方案](#压测方案)中的场景模拟代理的真实用途；负载和请求头在
[`cmd/fitbench/workloads.go`](cmd/fitbench/workloads.go)，wrk 的脚本在 [`loadgen`](loadgen)。

| 场景 | 路径 | 请求内容 |
| --- | --- | --- |
| `api` | `/api/item` | API 网关的流量，经代理：每 5 个请求中 4 个是 GET，返回 1 KiB JSON，第 5 个是 2 KiB 的 POST，返回 256 字节，都带 API 客户端的请求头（约 700 字节：bearer token、cookie）。wrk 用 [`api.lua`](loadgen/api.lua) 混合；h2load 只能发一种请求，分两组运行，五分之四的连接发 GET，其余发 POST |
| `site` | `/site/...` | 网站的 10,000 个文件，由 fitbench 每次以相同方式生成：十分之一是约 30 KiB 的页面，五分之一是 10 到 100 KiB 的样式表和脚本，其余是 5 到 300 KiB 的图片，共约 600 MB，第 n 热门的被请求的频率为 1/n，带浏览器的请求头；只走 HTTPS（TLS 上的 HTTP/1.1、h2、HTTP/3） |
| `edge` | `/edge/...` | 同样的文件经服务器的缓存，从缓存后端取，后端给出 10 分钟的有效期；附命中率 |
| `churn-1`、`churn-10` | `/fixed` | 每个请求或每 10 个请求后关闭连接，每次都有自己的 TLS 握手（wrk 不复用会话）；TLS 上的 HTTP/1.1 |
| `download` | `/site/large.bin` | 1 MiB 的文件 |
| `proxy-download` | `/proxy/large` | 后端的 1 MiB，经代理 |
| `proxy-upload` | `/proxy/upload` | 1 MiB 的 POST，经代理，返回 256 字节 |

`-rate N` 让每轮保持每秒 N 个请求，所有协议都用 h2load（它也支持 HTTP/1.1），并从它的逐请求日志读出延迟分位数；
benchreport 此时按 p99 排名。`-hold-idle N` 在每轮期间向服务器保持 N 个空闲 TLS 连接，并记录服务器关闭了多少。

## 健壮性攻击

`fitbench resilience` 按 HttpArena 的[健壮性测试集](https://http-arena.com/docs/test-profiles/resilience/)
对同样的服务器和配置跑对抗性客户端：HttpArena 的 Go 攻击客户端实现的 42 个攻击。`dheat` 没有包含，因为它需要能提供
有限域 DHE 的 TLS 客户端，而 Go 的 `crypto/tls` 做不到。

每个攻击都用一个新的服务器容器：内存限制 4 GiB（`--memory` 与 `--memory-swap`），绑在一个物理核及其 SMT 兄弟线程上；
后端拿另一个核，其余 CPU 给攻击客户端。每秒用一个明文 GET `/proxy` 探测存活；记录 cgroup 的 `memory.peak`、容器的 OOM
状态，以及攻击停止后多久重新应答。后端是 9000 端口上的 `idleconn -serve-sink` 和 9001 端口上的 `-serve-ws`：
`/proxy` 返回 200，`/proxy/upload` 边读边丢弃请求体而不缓冲，`/proxy/vendor.js` 返回慢读、Range、窗口挂死和
abort-storm 攻击使用的 300 KiB 资源，`/proxy/large` 是吞吐下载场景的 1 MiB 响应，`/parse` 返回 404，因此需要服务器解析
请求体的解析器差异攻击记为 `no-endpoint`、不计分。Gately 没有 h2c 监听，h2c 攻击对它跳过。

攻击使用服务器在 8080 上的路由、8081 的 h2c 监听、8443 的 TLS 监听和 `/ws`。`abort-storm` 与 `fd-exhaustion`
把服务器的文件描述符上限降到 4096，`abort-storm` 还在 Docker 的 init 下运行。判定为 `survived`（通过）、`degraded`
（先丢负载再恢复，半分）、`hung`、`crashed`、`oom-killed` 和 `error`；`no-endpoint` 与 `skipped` 不计分。这个套件有破坏性、
需要独占压测机，不在吞吐方案里运行。

运行前把 300 KiB 资源写入共享的 www volume。nginx、Caddy 和 fit 由自己的静态处理器提供该路径，和 HttpArena 提供
`/static/vendor.js` 一样；Traefik、Envoy 和 Gately 把它代理到 sink。`pipelining-flood` 对提供 `/fixed` 的服务器使用
`/fixed`，其余使用 `/proxy`。

各服务器配置带有让 4 GiB 盒子不先成为限制的上限，同时吞吐场景仍使用正常请求：

| 服务器 | 限制 |
| --- | --- |
| nginx | 2 KiB 加两个 4 KiB 请求头缓冲；`max_ranges 8`；`lingering_close off`；16 KiB 代理缓冲和 4 KiB 输出缓冲；h2c 32 流、1 秒 `send_timeout` |
| Caddy | `max_header_size 2KB`；16 MiB 请求体上限；`/proxy/upload` 2 秒读超时、`/proxy/vendor.js` 2 秒写超时；h2c 2 秒服务器超时；`GOMEMLIMIT=2GiB` |
| Traefik | `maxHeaderBytes 2048`；h2c 32 流与 2 秒读写超时；`GOMEMLIMIT=2GiB` |
| Envoy | 每个监听器和 cluster 的 16 KiB 每连接缓冲；`max_request_headers_kb 4` |
| Gately | `GOMEMLIMIT=2GiB`；框架没有请求头或请求体上限设置 |
| fit | `max_header_bytes 8KiB`；`max_chunks 1024`；HTTP/2 reset burst 100、rate 10；静态 `/proxy/vendor.js` 的 `max_ranges 8`；`GOMEMLIMIT=2GiB` |

```bash
go run ./bench/cmd/fitbench resilience -servers fit -attacks slow-headers,slow-body
go run ./bench/cmd/fitbench resilience -servers nginx,caddy,traefik,envoy,gately,fit
```

`-attacks` 默认是全部攻击，`-servers` 默认是六个服务器。内存盒子和攻击规模用 HttpArena 的环境变量名及其默认值：
`RES_MEM`（4g）、`RES_DURATION`（45 秒）、`RES_MIN_DURATION`（8）、`RES_SETTLE`（6）、`RES_RECOVERY`（15）、
`RES_NOFILE`（4096）、连接数 `RES_CONNS`、`RES_H2_CONNS`、`RES_DECOMP_CONNS`、`RES_WS_CONNS`、`RES_TLS_CONNS`、
`RES_ABORT_CONNS` 与 `RES_FD_CONNS`、`RES_FD_HOLD`（20 秒），以及各攻击的规模（`RES_BODY_SIZE`、`RES_DRIP`、
`RES_DRIP_BYTES` 等 HttpArena「Running & Tuning」里的旋钮）。结果写到
`bench/results/resilience-<时间>/results.json`。攻击客户端改编自 HttpArena 的 MIT 许可
[`scripts/resilience/attacker`](cmd/resilienceattacker)；使用 `-bin` 时该目录必须含 `fit`、`idleconn` 与
`resilienceattacker`。

最近一次在 5090 上的 4 GiB 运行在
[`results/resilience-final/report.md`](results/resilience-final/report.md)；这些配置限制之后的正常一轮在
[`results/run-20261218-tuned/`](results/run-20261218-tuned/)。

## 对齐的设置

各服务器的压测配置把它们共有的设置设成同样的值，使方案的最高档（以其 worker 数）之内，没有服务器被自身配置的限制拖累。这些
上限是 fitbench 按 `-backend-conns` 和 `-backlog` 填入的模板值（`{{BACKEND_CONNS}}`、`{{BACKEND_IDLE_PER_WORKER}}`、
`{{BACKLOG}}`，以及 nginx 的 `{{WORKER_CONNECTIONS}}`），由[方案按机器推导](#推导方案)；下表是压测机上的值，即 10,000
个请求在途、6 个 worker 时的，每轮自己的值记在 `params.aligned`：

| 设置 | 值 | 方式 |
| --- | --- | --- |
| 后端连接数 | 最多 16,384，即最高档的 1.5 倍向上取到 2 的幂 | nginx 带共享 `zone` 的 `max_conns`、Caddy `max_conns_per_host`、Envoy 熔断器、fit `max_conns`；Traefik 和 Gately 没有此设置 |
| 等待后端连接的请求 | 最多 16,384 | fit `max_pending`、Envoy `max_pending_requests`；nginx 不能排队，Caddy、Traefik 和 Gately 排队不设上限 |
| 保持的空闲后端连接 | 共 16,384，空闲 60 秒后关闭 | nginx 每个 worker 2,731（共 6 个，即上限除以 worker 数）和 `keepalive_timeout 60s`；Caddy `keepalive_idle_conns` 和 `keepalive 60s`（默认 2 分钟）；Traefik `maxIdleConnsPerHost` 和 `idleConnTimeout 60s`（默认 90 秒）；Envoy 不设上限，`idle_timeout 60s`（默认 1 小时）；fit `max_idle_conns`、`idle_timeout`；Gately 每个后端 256 个，空闲 90 秒后关闭（它的默认值，不能设置） |
| 被动健康检查 | 无：一次失败不会让唯一的后端退出轮转 | nginx `max_fails=0`、fit `max_fails 0`（两者默认都是 1）；Caddy、Traefik、Envoy 和 Gately 默认没有 |
| 发给后端的请求头 | 客户端的 `Host`，以及 `X-Forwarded-For`、`-Proto`、`-Host` | nginx `proxy_set_header`（默认把上游名作为 `Host`，且都不发）；Envoy `use_remote_address`，且不为每个请求生成 `x-request-id`（`generate_request_id: false`）；Caddy、Traefik、fit 默认如此，fit 还多发 `Forwarded`；Gately 开启 `forwardedHeaders`，加发 `X-Forwarded-For`、`-Proto`、`-Host`、`-Port` 和 `X-Real-IP` |
| 监听队列 | 2,048，即压测机的 `somaxconn` | nginx `backlog=2048`（默认 511）、Envoy `tcp_backlog_size`（默认 128）、fit `engine.backlog`；Go 服务器用 `somaxconn` |
| 请求体大小 | 16 MiB | nginx `client_max_body_size`（默认 1 MiB）、Caddy `request_body`、fit 的默认值；Traefik、Envoy 和 Gately 流式转发，不设限 |
| 代理的消息体 | 流式，或在内存中缓冲 | nginx 在内存中缓冲响应，但不写临时文件，上传流式转发；其余流式 |
| 等待后端 | 连接 5 秒，响应 60 秒 | nginx `proxy_connect_timeout`、`proxy_read_timeout`；Caddy `dial_timeout`、`response_header_timeout`；Traefik `forwardingTimeouts`；Envoy `connect_timeout` 和路由超时（默认 15 秒）；fit `connect_timeout` 和代理的 `timeout`；Gately `timeouts.connect` 和 `timeouts.responseHeader` |
| 每个客户端连接的请求数 | 不限 | nginx `keepalive_requests` 1,000,000,000（默认 1,000，HTTP/2 和 HTTP/3 也适用）；其余的没有此限制 |
| 空闲客户端连接 | 120 秒后关闭 | nginx `keepalive_timeout`（默认 65 秒）、Caddy `timeouts idle`、Traefik `idleTimeout`、Envoy `idle_timeout`；fit 用 fib 的默认值，不能设置；Gately 的监听器为 120 秒 |
| 每连接的 HTTP/2、HTTP/3 流 | 250 | Go 服务器和 fib 的默认值；nginx 和 Envoy 设成它 |
| HTTP/2 流接收窗口 | 1 MiB；Gately 为 4 MiB | nginx `http2_body_preread_size`（默认 64 KiB）、Envoy（默认 256 MiB）；Caddy、Traefik 和 fit 用 Go 的 1 MiB，Gately 用自己的 4 MiB |
| HTTP/2 连接接收窗口 | 能设的设为 16 MiB | Envoy、fit；Gately 为自己的 8 MiB；Caddy 和 Traefik 用 Go 的 1 MiB，可能拖慢它们在 h2 上的大上传 |
| 工作线程 | 每 CPU 一个：压测机上 6 个 | nginx `worker_processes`、Envoy `--cpuset-threads`，Go 服务器按绑定的 CPU 数 |
| 缓存 | 1 GiB，单条最多 2 MiB | nginx `proxy_cache_path`、fit 的 `cache`；Gately 的代理站点缓存（单条最多 4 MiB） |
| 静态文件 | 对路径所知的信息信任 1 秒 | fit 的静态处理器（`check_interval`），它还把 1 MiB 以内的文件放在内存里，最多 64 MiB；nginx `open_file_cache` 缓存 10,000 个路径，`open_file_cache_valid 1s`，内容经 `sendfile` 来自页缓存；Caddy 每次经页缓存读文件 |

每个 TLS 轮次都记录 curl 和服务器协商的结果（`tls`：版本、加密套件、密钥交换），与同容器的压测客户端协商一致。
压测客户端和 curl 优先 TLS 1.3 的 AES-128-GCM，只提供 X25519（fitbench 的 OpenSSL 配置，`OPENSSL_CONF`）：nginx 和
Envoy 按客户端的顺序选择，OpenSSL 默认把 AES-256-GCM 排在前面；Go 服务器和 fit 自行选择 AES-128-GCM，因此所有服务器
都协商为 AES-128-GCM 和 X25519。

后端则按自身性能调优：4 个 CPU 上各绑一个 worker，连接保持 300 秒，缓存文件元数据，不生成 ETag。

都不写访问日志，也都不压缩，无论是实时压缩还是预压缩文件：nginx 官方镜像只能提供 gzip 预压缩文件，其他服务器
还能提供 brotli 和 zstd，因此都不启用。工作负载仍发送浏览器和 API 客户端的 `Accept-Encoding`，所有服务器都忽略它。

## 压测方案

[`plan.sh`](plan.sh) 跑方案，规模[按所在机器推导](#推导方案)。在压测机上推导结果如下：
16 个线程按物理核划分（CPU n 和 n+8 是核 n 的两个
线程），各角色不共用核：被测服务器用核 0-2（CPU `0-2,8-10`，6 个 worker），后端用核 3-4（`3-4,11-12`，4 个 CPU），
压测客户端用核 5-7（`5-7,13-15`，6 个线程）。服务器拿走其余角色不需要的每一个核：压测客户端保留此前驱动 10,000 个
在途请求的 6 个线程，后端保留 4 个 CPU，接近上一轮方案中它们最多用掉的 2.18 个的两倍，服务器因此从 4 个 CPU 升到
6 个。每个结果都记录后端的 CPU（`backend_cpu_cores`、`origin_cpu_cores`），都远低于它们的 4 个。内核在所有 socket
的 TCP 缓冲超过 1 GiB 时开始限制，每轮在途的字节数都远低于此。每轮预热 5 秒、测 15 秒；252 轮约需 1 小时 41 分钟。

| 工作负载 | 场景 | 协议 | 在途请求 | 服务器 | 轮数 |
| --- | --- | --- | --- | --- | ---: |
| W0，原始上限 | `fixed` | HTTP/1.1、h2c、h2、HTTP/3 | 100、500、2,000、5,000、10,000 | nginx、Caddy、Envoy、fit | 80 |
| W1，API 网关 | `api` | HTTP/1.1、h2 | 100、500、2,000、5,000、10,000 | 全部六个 | 60 |
| W2，网站 | `site`、`edge` | TLS 上的 HTTP/1.1、h2、HTTP/3 | 500、2,000 | nginx、Caddy、fit（`edge`：nginx、fit） | 30 |
| W3，连接频繁新建 | `churn-1`、`churn-10` | TLS 上的 HTTP/1.1 | 100、500 个连接 | nginx、Caddy、Envoy、fit | 16 |
| W4，大文件传输 | `download`、`proxy-download`、`proxy-upload` | HTTP/1.1、h2 | 100 | 所有支持的 | 30 |
| W5，空闲加活跃 | `api`，并保持 40,000 个空闲 TLS 连接 | HTTP/1.1、h2 | 500 | 全部六个 | 12 |
| W6，固定速率下的延迟 | `api`，每秒 3 万和 20 万个请求（校准后） | HTTP/1.1、h2 | 500 个连接 | 全部六个 | 24 |

HTTP/1.1 每个连接一个请求在途，wrk 给它的 6 个线程各 `connections / threads` 个连接，所以每档是略低于它的 6 的倍数：
96、498、1,998、4,998 和 9,996，每个结果的 `in_flight` 都有记录。h2c、h2 和 HTTP/3 的档位是 h2load 的连接数乘以流数：
100 为 10 × 10，其后每个连接 25 个流（500 为 20 × 25，2,000 为 80 × 25，5,000 为 200 × 25，10,000 为 400 × 25），
每个连接数都不少于压测客户端的 6 个线程。

W6 的速率由先于它运行、在 500 个在途时的 W1 结果校准：低速率约为最慢服务器上限的一半，使每个服务器都低于自己的上限，
延迟是它自己的而不是排队造成的；高速率高于较慢服务器的上限、落在较快服务器的上限之内，此时只有 nginx 和 fit 跟得上，
其余的延迟显示它们落后的程度。上一轮方案中，后端（6 个 CPU 上的 nginx）最多用了其中 2 个。

## 推导方案

`fitbench plan` 从 Linux 的 `/sys` 和 `/proc` 读取机器规格，据此推导方案的规模；`plan.sh` 先运行它，再按它的输出跑方案。
`bench/plan.sh -n DATE` 只打印推导出的方案，什么也不跑：CPU 划分、各档负载、各工作负载的轮数、对齐设置和预计时长（预热和测量
之外每轮另加约 4 秒）。`DATE` 之后的参数都交给 `fitbench plan`，用来替代推导出的对应值，方案会列出哪些是显式设置的：
`-server-cpus`、`-backend-cpus`、`-client-cpus`、`-levels 100,500,2000`、`-top`、`-w5-idle`、`-w6-rates 20000,100000`、
`-backend-conns`、`-backlog`、`-duration`、`-warmup`。整个方案的试跑是 `bench/plan.sh DATE -duration 3s -warmup 1s`，在压测机上
约 31 分钟。`DATE` 对应的结果已存在时 `plan.sh` 拒绝运行。`plan.txt` 和 `plan-derived.json` 与结果放在一起保存方案，每轮的
`params.derived` 也有一份；fitbench 还把读到的机器规格记入 `host`（`cores`、`threads_per_core`、`numa_nodes`、`max_mhz`、
`somaxconn`、`nr_open`、`file_max`、`port_range`、`rmem_max`、`tcp_mem_pressure_bytes`）。

| 输入 | 来源 | 影响什么 |
| --- | --- | --- |
| CPU 及其物理核 | `cpu/online`，各 CPU 的 `topology/thread_siblings_list` | CPU 划分，按物理核，各角色不共用核：压测客户端得到能容纳驱动最高档所需线程的核（每个在途请求 1,667 个线程，至少两个），后端得到能容纳应答它所需 CPU 的核（每 4,000 个在途一个，至少两个），服务器得到剩下的每一个核（至少一个）；压测客户端的预留不超过一半的核，后端不超过四分之一。压测机上即服务器 3 个核（6 个 CPU）、后端 2 个核（4 个 CPU）、压测客户端 3 个核（6 个线程）。不足 3 个核时改按线程划分，并警告各角色共用核；不足 3 个 CPU 无法划分，除非三组 CPU 都显式给出。服务器的 worker 数是它的 CPU 数，压测客户端的线程数是它们的 |
| NUMA 节点 | `node/node*/cpulist` | 按节点依次取核，使每个角色尽量在一个节点内；跨两个节点的角色会被警告 |
| 服务器的 CPU | CPU 划分 | 最高档的第一个上限：每个服务器 CPU 2,500 个在途请求，压测机的 6 个 CPU 允许 15,000，超过 `somaxconn` 允许的 10,000 |
| 内存 | `MemTotal` | 四分之一给被测服务器，每个在途请求按 512 KiB（Envoy 在 HTTP/3、10,000 在途时占 4.9 GiB），每个空闲 TLS 连接按 64 KiB（Traefik 保持 40,000 个时 2.4 GiB）；其余留给压测客户端、后端、页缓存（W2 的网站 600 MB）和内核 |
| `somaxconn` | `net.core.somaxconn` | 所有服务器共用的监听队列，以及最高档不超过它的 5 倍：wrk 一次打开全部连接，超出 accept 队列的要等 SYN 重传（1 秒、3 秒），占用预热时间；压测机上 10,000 对 2,048 能顺利启动 |
| 本地端口 | `net.ipv4.ip_local_port_range` | 范围的五分之四是最高档的上限，因为每个客户端连接，以及它引起的每个后端连接，都占用一个到同一地址的端口；空闲连接每满五分之四就换一个回环源地址 |
| TCP 内存 | `tcp_mem` 的压力值 | 它的一半按每个在途请求 16 KiB 的 TCP 缓冲限定最高档，按每个 1 MiB 传输 4 MiB（它经过的四个 socket 各至多 1 MiB）限定 W4 的档位：压测机的 1 GiB 下为 100 |
| 文件描述符 | `fs.nr_open`、`fs.file-max` | 每个容器的 `nofile` 是 1,048,576，要求 `nr_open` 不低于它，否则方案拒绝；它的四分之一限定最高档（每个在途请求 4 个描述符），一半限定 W5 的空闲连接 |
| 主频 | `cpuinfo_max_freq`（或 `/proc/cpuinfo`） | 只影响校准之前 W6 速率的估计：以最初选定速率时的压测机 4 个 CPU、5,053 MHz 下的 2 万和 10 万为基准，按服务器 CPU 数乘主频缩放 |
| `rmem_max` | `net.core.rmem_max` | 不改变任何值；低于 7.5 MB 时警告 HTTP/3 服务器得到的 UDP 缓冲小于所要的 |

最高档是各上限中最小的——服务器 CPU 每个 2,500 个在途请求、压测客户端线程每个 1,667 个、后端 CPU 每个 4,000 个，以及机器的内存、
端口、`somaxconn`、TCP 内存和描述符——向下取到 1、2 或 5 乘以 10 的幂；各档为 100、500、最高档的五分之一和二分之一（大于 500 时）以及最高档：
压测机上是 100、500、2,000、5,000 和 10,000。HTTP/1.1 下一档是 wrk 的连接数；h2c、h2 和 HTTP/3 下是 h2load 的连接数乘以流数，
当每连接 25 个流能有至少 10 个连接、且不少于压测客户端的线程数时用 25 个流，否则取接近正方形（100 为 10 × 10），连接数从不少于
线程数。W2 在最接近 500 的一档及其下一档，W3 在 100 和 500 个连接，W4 在 100 或 TCP 内存允许的档位，W5 在最接近 500 的一档、
空闲 TLS 连接为最高档在途请求数的 4 倍（40,000），受内存和描述符限制并向下取两位有效数字，W6 在最接近 500 的一档。后端连接上限
和等待队列是最高档的 1.5 倍向上取到 2 的幂（16,384），nginx 每个 worker 保持的空闲连接是它除以 worker 数（2,731），它的
`worker_connections` 至少 65,536，并不少于一个 worker 分到的客户端、后端和空闲连接数的两倍；后端自己的配置仍按自身速度调优。
被测 nginx 保持 `keepalive_requests 1000000000`，因为更低的限制会让连接数少的 h2 和 HTTP/3 轮次提前中断。

W6 的速率由先于它运行的 W1 在最接近 500 一档的结果校准，正是当初首次选定速率所依据的同类测量，不需要额外的轮次。每个服务器的上限
是它在 HTTP/1.1 和 h2 下答得最少的值；低速率是最慢上限的一半，取一位有效数字；按相邻上限之间最大的间隔把服务器分成两侧，高速率
是慢的一侧最高值（任何协议）与快的一侧最低值之间最整的数，两者重叠时取快的一侧最低值的 0.9。按压测机 2026-10-27 的 W1 结果，
得到 30,000（Caddy 在 h2 下的 58,010 的一半取整）和 200,000（介于 Envoy 在 h2 下的 113,057 和 fit 的 207,144 之间）。

在压测机上，推导出的方案保留手工调定的各档、W2 到 W6 和 252 轮，CPU 划分则让被测服务器拿到 16 个 CPU 中的 6 个，
而不是原来的 4 个：压测客户端保留驱动 10,000 个在途请求的 6 个线程，后端保留 4 个 CPU，接近它们最多用掉的 2.18 个的
两倍。它的各上限显示压测机离极限多近：`somaxconn` 允许 10,240，压测客户端允许 10,002；服务器 6 个 CPU 允许 15,000，
后端 16,000，内存 31,715，TCP 内存 32,768，端口 51,609。

## 空闲连接

`idleconn` 打开 `-idle-connections` 个连接，每个先发一个请求，然后保持空闲：

| 类型 | 连接 |
| --- | --- |
| `http1` | 8080 上的 HTTP/1.1 长连接，先请求 `/idle`，各服务器都返回 404 |
| `tls` | 同上，走 8443 上的 TLS 1.3，用一次性的 ECDSA P-256 证书 |
| `ws` | 8080 上 `/ws` 的 WebSocket，由服务器代理到 WebSocket 后端 |

每种类型都对一个新启动的服务器测。工具在打开连接前、以及连接空闲 `-idle-settle` 之后各读一次服务器
的匿名内存，用差值除以连接数。匿名内存是服务器各进程持有的内存，包括容器里的所有进程（如 nginx 的
worker），不含页缓存；相当于 RSS 去掉文件映射的部分。WebSocket 的开销包含服务器到后端的那条连接，
因为这里每个服务器都是代理 WebSocket。

## 结果

每次测试把测得的结果和对它的报告单独放在 [`results`](results) 下的一个文件夹里：方案的 `plan-DATE`（扫描的
`sweep-DATE`）中，每轮 fitbench 一个 JSON，以工作负载和档位命名（`w1-api-500.json`），还有为它推导的方案（`plan.txt`、
`plan-derived.json`）和报告 `report.md`、`report.zh-CN.md`，报告引用的表格在 `tables.md`。单独运行 fitbench 时写出
`results/run-<时间>/results.json`，git 忽略它。同步基准测试（I193）的报告单独放在 `results/sync-日期` 下，最新的是
[2026-11-11 的同步计划（第二次运行）](results/sync-2026-11-11b/report.zh-CN.md)。最新的报告是
[2026-11-06 的方案，基于 fib v1.7.2 的 fit v1.0.0](results/plan-2026-11-06/report.zh-CN.md)。要复现某个结果，在压测机上用其中记录的
`params` 运行：

```bash
go run ./bench/cmd/fitbench -servers nginx,caddy,traefik,envoy,gately,fit -out bench/results/run-$(date +%Y%m%d)/results.json
```

报告里的表格由 `benchreport` 从结果 JSON 生成：每个场景和协议一张表，每个服务器一行，按每秒请求数（TPS）、
CPU 能效（每 CPU 秒的请求数）、内存能效（每 MiB 的每秒请求数）依次排序，每个参与排序的值后面跟着它占该列最佳值的
百分比；另有一张每个空闲连接内存的表，最低的排前。`-prev` 为每一行加上相对之前某次运行的吞吐变化：

```bash
go run ./bench/cmd/benchreport -in bench/results/RUN/w1-api-500.json -prev bench/results/EARLIER/w1-api-500.json -prev-name EARLIER
```

吞吐只计成功的响应：压测客户端判为错误的（5xx、超时）不计入，Errors 列给出其数量和比例。没有结果的轮次会说明原因：
**hung**（压测客户端没有结束）、**did not start**（服务器没能启动）或 **no responses**（没有任何应答）。`-sweep` 接受
按连接数从低到高跑出的多次结果（`-connections`、`-h2-connections`），为每个场景和协议生成一张表，每个服务器一行、每次
运行一列，按服务器在任一次达到的最大值排序：

```bash
go run ./bench/cmd/benchreport -sweep bench/results/sweep-DATE/l1-c16-h8.json,bench/results/sweep-DATE/l2-c64-h16.json
```

### 评分

`-plan DIR`（该结果文件所在的测试计划结果目录）让每张表给出它在计划中的权重、每一行给出它的得分；
`-scores DIR` 生成各服务器的综合评分排名、评分方法，以及每一项的权重和得分。测试计划的报告两者都要有
（[规则 24](../docs/rules.zh-CN.md)）：

```bash
go run ./bench/cmd/benchreport -plan bench/results/plan-DATE -in bench/results/plan-DATE/w1-api-500.json
go run ./bench/cmd/benchreport -scores bench/results/plan-DATE
```

一项就是一张表：某个结果文件里的一个场景和一个协议。服务器在一项上的得分（满分 100）是它的吞吐量、CPU 效率、
内存效率和延迟（最好者的延迟除以它自己的：有 p99 时用 p99，否则用平均值）各自占表中最好者的比例的加权和，
再乘以它未失败请求的比例；运行失败或无法支持该场景的服务器得 0 分。每个负载的权重由它的各项平分，服务器的
综合评分是它参加的各项的加权平均，这些项所占计划总权重的比例记为覆盖率。

| 负载 | 权重 | TPS | CPU EER | MEM EER | 延迟 |
| --- | ---: | ---: | ---: | ---: | ---: |
| W0，原始上限 | 15% | 50% | 25% | 15% | 10% |
| W1，API 网关 | 25% | 50% | 25% | 15% | 10% |
| W2，网站 | 15% | 50% | 25% | 15% | 10% |
| W3，连接抖动 | 10% | 50% | 25% | 15% | 10% |
| W4，大文件传输 | 10% | 50% | 25% | 15% | 10% |
| W5，空闲与活跃 | 10% | 40% | 20% | 30% | 10% |
| W6，固定速率下的延迟 | 15% | 20% | 20% | 10% | 50% |

API 网关权重最高，因为这是 fit 最主要的用途；W5 因为保持大量空闲连接，内存权重更高；W6 是固定速率，能跟上
的服务器回答的请求数一样多，所以 p99 延迟权重最高。

[`sweep.sh`](sweep.sh) 在压测机上跑完整的连接数扫描，七档，从 16 个 HTTP/1.1 连接（8×32 个流）到 32,768
个（8,192×32），与 2026-10-23 的扫描相同，结果写入 `results/sweep-DATE`；proxy 只跑第 1-5 档，
因为超过之后测到的是压测客户端和代理后端，而不是代理本身。

结果 JSON 包含 `host`（CPU、内核、内存）、`versions` 和 `images`（带摘要）、`params`，`results`
里每个服务器、场景、协议一项，`idle` 里每个服务器、连接类型一项。

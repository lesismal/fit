# 配置

[English](configuration.md) | [简体中文](configuration.zh-CN.md)

fit 从一个或多个文件读取配置，可以是三种格式之一：**.conf** 文件、**YAML** 或 **JSON**。三者逐字段表达相同的内容：fit
监听的地址、为每个请求选择应答者的路由、请求被代理到的 upstream，日志、限制、证书和 Admin API 的设置，以及 fit 在网关旁边运行的角色：llm、tunnel 和 WebRTC。Admin API
收发的是 JSON；三种格式的字段完全相同，彼此之间都可以转换。

| 格式 | 适合 | 参考 |
| --- | --- | --- |
| .conf | 手写的配置：像 nginx 和 Caddy 那样的指令块，支持站点 | [.conf 参考](reference/fit.zh-CN.md) |
| YAML | 手写或工具生成的配置，可用锚点复用重复内容 | [YAML 参考](reference/yaml.zh-CN.md) |
| JSON | Admin API 收发的格式，工具生成的格式 | [JSON 参考](reference/json.zh-CN.md) |

每个字段的类型、默认值和含义，以及三种格式的示例，见 [配置参考](reference/config.zh-CN.md)。[配置模板](../templates/README.zh-CN.md)
为每种格式提供一份包含全部字段的完整配置，可复制后修改。

## 三种格式

### .conf

fit 自己的格式：每个字段一条指令，每个对象一个块，用 `site` 把一组域名的路由写在一起。以 `.conf` 结尾的文件。

```fit
upstream api {
	addresses 127.0.0.1:9000
}

# 以 HTTPS 提供，自动为 example.com 申请证书。
site example.com {
	middleware compress
	route /api/* {
		handler proxy { upstream api }
	}
	route {
		handler static { root /srv/www }
	}
}
```

语法、各类字段的写法、站点和多个文件，见 [.conf 参考](reference/fit.zh-CN.md)。

### YAML

用 YAML 语法写的 fit 配置：可写注释，大多数值无需引号和括号，重复内容可用锚点和别名。以 `.yaml` 或 `.yml` 结尾的文件。

```yaml
# 同一个站点。
upstreams:
  - name: api
    addresses: ["127.0.0.1:9000"]
routes:
  - match: {host: [example.com], path: ["/api/*"]}
    middleware: [{module: compress}]
    handler: {module: proxy, params: {upstream: api}}
  - match: {host: [example.com]}
    middleware: [{module: compress}]
    handler: {module: static, params: {root: /srv/www}}
```

YAML 如何对应到配置，以及需要注意的地方，见 [YAML 参考](reference/yaml.zh-CN.md)。

### JSON

fit 的原生格式，严格读取：未知字段、类型错误的值、重复的键都是错误，并给出行号和列号。允许 `//` 和 `/* */` 注释，以及
最后一个元素后的逗号。以 `.json` 结尾的文件，以及单独指定的其他文件，都按 JSON 读取，默认是 `fit.json`。

```json
{
  // 同一个站点。
  "upstreams": [{"name": "api", "addresses": ["127.0.0.1:9000"]}],
  "routes": [
    {"match": {"host": ["example.com"], "path": ["/api/*"]},
     "middleware": [{"module": "compress"}],
     "handler": {"module": "proxy", "params": {"upstream": "api"}}},
    {"match": {"host": ["example.com"]},
     "middleware": [{"module": "compress"}],
     "handler": {"module": "static", "params": {"root": "/srv/www"}}},
  ],
}
```

更多内容见 [JSON 参考](reference/json.zh-CN.md)。

## 配置包含什么

| 部分 | 是什么 | 参考 |
| --- | --- | --- |
| `listeners` | 地址和协议；不写时由默认 HTTPS 生成；每个监听器可在内核支持时选用多路径 TCP（Multipath TCP），默认关闭 | [Listeners](reference/config.md#listeners) |
| `routes` | 每类请求的匹配条件、中间件和处理器 | [Routes](reference/config.md#routes) |
| `hosts` | fit 提供、超出其路由所匹配的主机名，含所属监听器与备注；自动 HTTPS 为其获取证书 | [Hosts](reference/config.md#hosts) |
| `certificates` | 从文件加载、由每个 TLS 监听在自身证书之外一并提供的证书（默认 HTTPS 生成的监听也提供）；每一张都可以停用 | [Certificates](reference/config.md#certificates) |
| `upstreams` | 被代理的服务器，带负载均衡和健康检查 | [Upstreams](reference/config.md#upstreams) |
| `services` | TCP 和 UDP 代理 | [Services](reference/config.md#services) |
| 处理器 | `proxy`、`static`、`respond`、`fastcgi`、`forward_proxy`；把 WebSocket 桥接到 TCP 服务（如 noVNC）的 `websockify`；WebRTC 用的 `whip`、`whep` 和 `webrtc_proxy`；流媒体用的 `httpflv`、`hls`、`stream_whip` 和 `stream_whep`；媒体库用的 `vod`；边下载边播放种子文件的 `bt_stream`、提供客户端所发布种子的 `bt_publish` 和 tracker 的 HTTP announce 用的 `bt_tracker` | [Handlers](reference/config.md#handlers) |
| 中间件 | 认证、限流、缓存、压缩、头部、改写等 | [Middleware](reference/config.md#middleware) |
| `log`、`access_log`、`telemetry`、`metrics`、`pprof` | 日志、链路追踪、指标和运行时性能剖析 | [Log](reference/config.md#log)、[Access log](reference/config.md#access-log)、[Telemetry](reference/config.md#telemetry)、[Metrics](reference/config.md#metrics)、[Profiling](reference/config.md#pprof) |
| `limits` | 连接、头部、请求体和内存的上限 | [Limits](reference/config.md#limits) |
| `auto_https`、`acme` | 默认 HTTPS 和证书 | [HTTPS by default](reference/config.md#https-by-default)、[ACME](reference/config.md#acme) |
| `cache` | 响应缓存对每个缓存区的默认值：区在内存中保留的最大字节数（`max_size`）、没有自带有效期的响应的保鲜时长（`default_ttl`），以及区满时是否按 LRU 淘汰（`lru`，默认开启） | [Cache](reference/config.md#cache)、[缓存中间件](reference/config.md#http-middleware-cache) |
| `engine` | fib 的事件循环、worker 和缓冲区 | [Engine](reference/config.md#engine) |
| `admin` | Admin API；加密保存配置的 store（`store`）；控制台（`console`）及其助手（`assistant`） | [Admin API](reference/config.md#admin-api)、[控制台](console.zh-CN.md) |
| `llm` | llm 的 hub、node 和 proxy，在多台机器间共享 AI 模型并提供给 agent 调用 | [LLM](reference/config.md#llm)、[llm](llm.zh-CN.md) |
| `tunnel` | tunnel 的 hub、node 和 proxy，用于访问 NAT 后的服务 | [Tunnel](reference/config.md#tunnel)、[tunnel](tunnel.zh-CN.md) |
| `webrtc` | TURN 服务器（`turn`）、`whip` 和 `whep` 的媒体端口（`media`）、`webrtc_proxy` 的转发（`proxy`） | [WebRTC](reference/config.md#webrtc)、[WebRTC](webrtc.zh-CN.md) |
| `streaming` | 流媒体角色：带 RTMP、RTSP、SRT 监听器以及 `stream_whip` 和 `stream_whep` 的 WebRTC 端口的媒体 hub；由媒体库条目组成的频道，以及推流目标 | [Streaming](reference/config.md#streaming)、[流媒体](streaming.zh-CN.md)、[频道](channels.zh-CN.md) |
| `media_library` | 媒体库：把媒体文件所在的目录编目成条目，及其版本、音轨、字幕和海报 | [Media library](reference/config.md#media-library)、[媒体库](media-library.zh-CN.md) |
| `sync` | 同步角色：从源读取记录并写入目标的流水线，只在所有目标都确认后才保存检查点；其连接器是 `sync.sources`、`sync.sinks`、`sync.transforms` 和 `sync.codecs` 中的模块，内置变换有 `filter`、`route`、`fields`、`key`、`cast`、`mask` 和 `envelope`，内置编解码器有 `line`、`json`、`csv`、`raw`、`canal_json`、`debezium` 和 `ticdc_simple`，文件可作源（`file`，跨轮转跟踪通配符匹配的文件）和目标（`file`，经由日志文件写入器，像日志一样轮转），Elasticsearch 和 OpenSearch 可作目标（`elasticsearch`，用 `_bulk`，按由键生成的 `_id` 写文档，等过 429）和源（`elasticsearch`，经时间点读快照，再按游标字段轮询），ClickHouse 可作目标（`clickhouse`，带去重令牌插入，更新和删除写成 `ReplacingMergeTree` 的行）和源（`clickhouse`，按键读取表或查询，再按游标列轮询），HTTP 可作源（`http`，记录 POST 到路由的 `sync_ingest` 处理器，每个请求在所有目标拿到记录后才应答）和目标（`http`，以 NDJSON 或 JSON 批量 POST，带幂等键），Redis 和 Valkey 可作源（`redis`，用 `XREAD` 从上次读到的条目 ID 之后读取流）和目标（`redis`，用 `XADD` 写流条目，可取键为 ID 以精确复制，或每条记录一个键，用 `SET`、`HSET` 和 `DEL`），S3 及兼容存储可作目标（`s3`，每个批次写成以其第一条记录命名、由行组成的对象，可选 gzip）和源（`s3`，按键的顺序逐行读取某前缀下的对象，可在对象内部续读），MongoDB 可作源（`mongo`，按 `_id` 读快照，再从 resume token 读 change stream）和目标（`mongo`，按由键得到的 `_id` 做无序批量 upsert 和 delete），MySQL、MariaDB 和 TiDB 可作目标（`mysql`，按键 upsert 与 delete，多行语句，每个源事务写成服务器的一个事务），PostgreSQL 可作目标（`postgres`，按键用 `INSERT ... ON CONFLICT DO UPDATE` upsert 并删除，按表成批，大批经 `COPY` 写入，每个批次或每个源事务一个事务），PostgreSQL 可作源（`postgres`，先按分块读取 slot 导出快照中的各表，再用 `pgoutput` 从 slot 和 publication 做逻辑复制，只在每个目标都已有时才向 slot 确认 LSN），Kafka 和 Redpanda 可作源（`kafka`，从检查点中保存的 offset 读取每个分区，不用消费者组）和目标（`kafka`，带键消息批量、压缩写入，删除写成墓碑），TiDB 可作源（`tidb`，在一个时间戳上读快照，再从 Kafka 读 TiCDC changefeed 的变更），MySQL 和 MariaDB 可作源（`mysql`，先不加锁按键读取快照，再以副本身份从检查点的 GTID 集合或文件与偏移读取 binlog，每个变更的行和每个 DDL 一条记录，在每个事务结束处一个检查点），WebAssembly 插件（`wasm`）可作变换、编解码器、源和目标；`mode: "once"` 的流水线是批处理作业：快照按块并行读取、按块续传，可按 `job.schedule` 定时运行，也可用 `fit sync run` 单独运行 | [Sync](reference/config.md#sync)、[同步](sync.zh-CN.md)、[决定 036](decisions/036-sync.zh-CN.md) |
| `bittorrent` | BitTorrent 客户端角色 `bittorrent.client`：在 fit 的引擎上下载和做种，TCP 和 UDP 共用一个端口，种子及其续传数据保存在 `data_dir` 下的文件中，重启后无需重新哈希；上限和 access 就地更改；分类、队列、磁盘检查、`alt_speed` 时间表、`watch_dir`，以及把目录中的文件发布为混合种子并以 fit 的静态文件作为 web seed 做种的 `publish` 条目。tracker 角色 `bittorrent.tracker`：HTTP 的 announce 和 scrape 经由 `bt_tracker` 处理器，UDP 在它自己的 `listen` 上，内存中有上限的存储，以 `media_auth` 的 passkey 实现私有，info hash 允许列表来自配置和被监视的文件。已与 libtorrent 和 anacrolix 互通验证 | [BitTorrent](reference/config.md#bittorrent)、[BitTorrent](bittorrent.zh-CN.md)、[决定 037](decisions/037-bittorrent.zh-CN.md) |
| `providers` | Docker、Consul、etcd 和 Kubernetes | [Providers](reference/config.md#providers) |
| `schema_version` | 配置的版本，1；可不写 | [兼容性](compatibility.zh-CN.md#schema-的版本) |

## 多个文件和目录

一份配置可以分散在多个文件（任一种格式）和目录中，每个用一个 `-c` 给出：

```bash
fit run -c /etc/fit/base.conf -c /etc/fit/sites
```

目录代表其中（包括子目录中）的 `.conf`、`.yaml`、`.yml` 和 `.json` 文件，按字典序，名字以 `.` 开头的除外。配置顶层的列表
`listeners`、`routes`、`upstreams`、`services` 和 `providers` 按文件顺序拼接；其他字段只能在一个文件中给出。错误会指出
所在的文件。详见 [多个文件和目录](reference/fit.zh-CN.md#多个文件和目录)。`.conf` 文件自己也可以引用文件：`import` 像 `-c`
一样合并完整的 config 文件，`include` 在任意块中原地读入一个文件的指令（[import 与 include](reference/fit.zh-CN.md#import-与-include)）。按种类分文件（运行规格、listener、证书、
可观测性、四层服务、provider，每个站点一个文件）的完整目录模板见 [配置模板](../templates/README.zh-CN.md#目录形式)，
也可用 `fit schema -template fit -dir <目录>` 生成。

## 运行、检查和转换

格式由每个文件的名字判断；三种格式的命令相同：

```bash
fit run -c fit.conf
```

```bash
fit validate -c fit.yaml -c conf.d
```

`fit validate` 像 `fit run` 那样加载配置，并检查每个模块的参数，每个错误都给出文件、行号和列号，指向原始文件中的位置，
无论哪种格式。`fit adapt` 在格式之间转换，并可把多个文件合并为一个：

| 从 | 到 | 命令 |
| --- | --- | --- |
| JSON 或 YAML | .conf | `fit adapt -c fit.json -to fit -o fit.conf` |
| .conf 或 YAML | JSON | `fit adapt -c fit.conf -o fit.json` |
| .conf 或 JSON | YAML | `fit adapt -c fit.conf -to yaml -o fit.yaml` |
| 一个目录 | 一个文件 | `fit adapt -c conf.d -to fit -o fit.conf` |

`fit schema` 打印配置的 JSON Schema，编辑器可以用它在编写 JSON 和 YAML 时补全和检查；`fit schema -template fit` 打印
.conf 模板。`fit hash-password` 在终端中提示输入两次密码（输入显示为 `*`，非终端时从标准输入读取）并打印其 bcrypt 哈希，用于 `basic_auth` 的用户、控制台的用户和 `media_auth` 的用户。
`fit media-token -c fit.conf -policy live -publish 'live/*' -play '*' -ttl 1h -subject obs` 打印一个用
[`media_auth`](reference/config.md#media-auth) 策略的 `secret` 签名的 token，供 WHIP 或 WHEP 客户端作为 bearer token 发送；
使用同一 secret 的运行中的 fit 在其过期前都接受它。`fit token create -c fit.conf -role tunnel.hub -name lab -ttl 90d`
经 Admin API 向运行中的 fit 申请一个由其[隧道 hub](tunnel.zh-CN.md#令牌)或 [LLM 角色](llm.zh-CN.md#令牌)签发的连接
令牌，并打印它，只此一次；`fit token list`、`expiry` 和 `revoke` 列出令牌及其最近使用、修改某个令牌的过期时间、吊销某个令牌。

`fit sync run -c fit.conf --once copy-orders` 单独运行一条[同步](reference/config.md#sync)流水线，不提供配置中的监听器或其他任何服务，
像 cron 任务或脚本那样，在它结束时退出：`--once` 即使其 `mode` 为 `stream` 也把它作为批处理作业运行，源能拆分快照时按块读取。
之前已完成的作业重新开始，被中断的作业从其检查点继续，也不等待其 `job.schedule`。它打印作业读取、写入和失败的记录数；
每条记录都已写入时退出码为 0，有记录失败（`on_error` 为 `skip` 或 `dead_letter`）时为 3 并给出失败数，流水线停止或作业被中断时为 1。
`fit sync status -c fit.conf` 经 Admin API 向运行中的 fit 查询其流水线的状态、检查点、计数、吞吐和延迟；`fit sync pause` 与 `resume`
让流水线的源停下和继续，`snapshot` 从头重新读取源，`checkpoint` 查看、设置（`-set`）或重置（`-reset`）其检查点，会跳过或重放
记录的改动需要 `-confirm`，`test` 测试其连接器的连接，`dry-run` 打印前几条记录经过变换后的样子，不写入任何东西。

## 一个地址，一个服务器

fib 的引擎以 SO_REUSEPORT 监听，让每个事件循环各在自己的套接字上接受连接；这样内核也会让同一用户的第二个服务器
无错误地监听同一地址，并把连接分给两者。fit 不让这种情况发生：

- **在配置中。** 加载配置时（`fit validate`、`fit run`、重载、Admin API 或角色的页面），两处在同一地址和同一传输上
  监听的配置会被拒绝，错误中写明两者：两个监听器；监听器与 Admin API 或 `admin.console`；角色的页面、链路监听器或
  API（`llm`）；隧道 hub 的监听器和 `console_socket`，隧道 proxy 的转发和网页代理；流媒体的 RTMP、RTSP、SRT 和
  WebRTC 端口；TURN 服务器的 `listen`、`listen_tcp` 和 `listen_tls`，`webrtc.media` 和 `webrtc.proxy`。
  `:8080`、`0.0.0.0:8080` 和 `[::]:8080` 是同一个地址，即所有地址，也包含 `127.0.0.1:8080`；`localhost` 即
  `127.0.0.1`。同一号码的 TCP 端口和 UDP 端口不冲突，所以 HTTP 和 HTTP/3 可共用一个端口；由内核挑选的 0 端口
  从不冲突。

  ```text
  tunnel.proxy.web_proxies[0].listen: listener "web" listens on TCP :8080 already, the same address as 0.0.0.0:8080; two servers on one address would share its connections, so give one of them another port
  ```

- **绑定时。** 每个监听器和角色在绑定之前，先以普通绑定检查是否有其他套接字占着它的地址（已在那里的套接字会拒绝
  这种绑定）：别的进程的，或之后被某个角色的页面改到那里的。若有，它以 `TCP 127.0.0.1:8080 is taken: another
  process, or another part of fit, listens there` 失败，配置的其余部分照常运行，与任何无法绑定的地址一样。

## 谁可以连接

`access` 是客户端地址的允许名单（白名单）与拒绝名单（黑名单）：IP 地址与 CIDR 前缀，可直接写也可放在文件中。顶层的是全局的；
listener、路由、service 以及每个角色（`admin`、`admin.console`、`streaming`、`webrtc.*`、`tunnel.*`、`llm.*`）都可以设置自己的，
并且先由它决定。名单的 `deny` 拒绝，`allow` 放行，`allow` 非空时拒绝其外的地址；三者都不适用时交给外一层，所以路由可以放开全局
名单关闭的地址，也可以关闭全局名单放开的地址：

```yaml
access:
  deny: [203.0.113.0/24]
  deny_files: [/etc/fit/drop.txt]
listeners:
  - {name: web, address: ":8080"}
upstreams:
  - {name: backoffice, addresses: ["10.0.0.9:8080"]}
routes:
  - match: {path: [/admin/*]}
    access: {allow: [10.0.0.0/8]}
    handler: {module: proxy, params: {upstream: backoffice}}
```

凡是 fit 在 accept 时就能决定的，被拒的连接在读取任何内容之前就被关闭；否则被拒的 HTTP 请求得到 `403`。详见
[参考](reference/config.md#access)。

## 修改运行中的配置

无论哪种格式，`fit run` 在收到 SIGHUP 时，或使用 `-watch` 时每当某个文件变化、目录中加入或移除文件，都会重新应用配置。
加载或编译失败的配置会被拒绝，运行中的配置保持不变。[Admin API](reference/config.md#admin-api) 以 JSON 读取和替换运行中的
配置，可以整体替换，也可以按 JSON pointer 修改，并保留版本以便回滚。任何带 `?dry_run=1` 的修改都会走完整个应用流程
（加载、编译、试绑新监听的地址）接受检查，应答与应用时相同，但什么都不应用；`GET /node` 说明本 fit 是谁（节点 ID、版本、
运行中的配置与 API 的能力），`GET /schema` 给出它接受的配置的 JSON Schema，供管理其他 fit 的 fit 使用
（[决定 033](decisions/033-cluster-management.zh-CN.md)）。

设置 `admin.store` 后，配置加密保存在单独的文件 store 中，fit 从它运行：启动 fit 的文件给出 `admin`，其中其余的内容只是
store 的初始内容，仅在 store 还不存在时使用。每个被应用的配置，无论来自 Admin API、控制台还是某个角色的页面，都会写入
store；SIGHUP 重新读取 store，`-watch` 会被拒绝。`fit store export -c fit.conf` 以 JSON 打印 store 中的配置，
`fit store import -c fit.conf new.json` 检查一份配置并把它封存为 store，替换原有内容。`admin.console` 提供需要登录的网页，
可以修改配置中 `admin` 以外的所有部分。详见 [控制台](console.zh-CN.md)。

## 从其他服务器迁移

`fit adapt` 可以把 nginx 配置或 Caddyfile 转换为 fit 的配置，作为起点，并列出未转换的部分：
`fit adapt -from nginx -c nginx.conf -to fit -o fit.conf`。[nginx](migrating-from-nginx.zh-CN.md)、[Caddy](migrating-from-caddy.zh-CN.md)
和 [Traefik](migrating-from-traefik.zh-CN.md) 的迁移指南给出同一套配置在各服务器和 fit 中的写法，以及各部分如何对应到 fit。

# 按需选择模块构建 fit

[English](building.md) | [简体中文](building.zh-CN.md)

`go install` 和发布版构建出的 `fit` 包含 fit 自带的全部模块。只需要其中一部分的 fit，可以不带其余模块构建：
二进制更小，要审计的依赖更少，配置也用不了本不打算用的功能。只有静态文件、反向代理和压缩的 fit 约 25 MB；
全部模块约 56 MB（darwin/arm64，Go 1.27.3）。

## 原理

每个模块是一个 Go 包，被导入时在 `init` 中注册自己：handler 和 middleware、provider、角色、sync 的连接器，
以及属于它们的命令行子命令、Admin API 端点和控制台页面。fit 的其他代码都不导入模块，所以 main 没有导入的包
根本不会进入二进制。测试 [`cli/deps_test.go`](../cli/deps_test.go) 保证这一点：fit 的命令行和 Admin API
不链接任何可选包。

[`cmd/fit`](../cmd/fit/main.go) 导入三个“全家桶”包：

| 包 | 导入的内容 |
| --- | --- |
| [`modules/standard`](../modules/standard/standard.go) | 全部 handler 和 middleware，以及 sync 的连接器 |
| [`provider/standard`](../provider/standard/standard.go) | 全部 provider：Consul、Docker、etcd、Kubernetes |
| [`app/standard`](../app/standard/standard.go) | 各角色（LLM、tunnel、WebRTC、流媒体、媒体库、sync、BitTorrent），工作台的页面和助手，以及管理其他 fit 的 `fit cluster` |

少带模块有两种方式：用 `fit build` 去掉这三个包中的某个，或者自己写一个只导入所需包的 main。

## 去掉一整组：fit build

`fit build` 生成 main 包并构建，就像 xcaddy 构建 Caddy：

```bash
fit build -o fit-gateway -without github.com/lesismal/fit/app/standard
```

构建出不带各角色、工作台和 `fit cluster` 的网关。`-without` 可以是上面三个包中的任意一个，每个包写一次；
`-with` 加入自己的模块（全部参数见[编写模块](modules.zh-CN.md#编译进-fit)）。`-keep dir` 把生成的 main 模块保留在
`dir` 中，可作为下一种方式的起点。

## 逐个选择模块：自己写 main

main 导入 fit 的命令行（`cli` 包）和需要的模块，模块只为其副作用而导入：

```go
// Command fit-lite is fit with only the static file server, the reverse
// proxy and compression.
package main

import (
	"os"

	"github.com/lesismal/fit/cli"
	_ "github.com/lesismal/fit/handler/proxy"
	_ "github.com/lesismal/fit/handler/static"
	_ "github.com/lesismal/fit/middleware/compress"
)

// version is set at build time with -ldflags "-X main.version=v1.2.0".
var version string

func main() {
	cli.Version = version
	os.Exit(cli.Main(os.Args[1:], os.Stdout, os.Stderr))
}
```

在它所在的独立模块中：

```bash
go mod init example.com/fit-lite
```

```bash
go get github.com/lesismal/fit@latest
```

```bash
go build -o fit-lite .
```

`fit-lite` 像 `fit` 一样运行、检查和转换配置，并带有所有不属于模块的子命令。配置中用到了未编入的模块时，
启动前就会被拒绝，并列出已有的模块：

```text
fit.conf:10:13: routes[0].middleware[0].module: there is no module "headers" in http.middleware (it has "compress")
```

可选的包就是三个 `standard` 包所导入的包；下面的表格列出配置中对应的名称。

### Handler

| 配置名 | 包 |
| --- | --- |
| `static` | `github.com/lesismal/fit/handler/static` |
| `proxy` | `github.com/lesismal/fit/handler/proxy` |
| `respond` | `github.com/lesismal/fit/handler/respond` |
| `fastcgi` | `github.com/lesismal/fit/handler/fastcgi` |
| `forward_proxy` | `github.com/lesismal/fit/handler/forward` |
| `websockify` | `github.com/lesismal/fit/handler/websockify` |
| `webdav` | `github.com/lesismal/fit/handler/webdav` |
| `vod` | `github.com/lesismal/fit/handler/vod` |
| `media_pages` | `github.com/lesismal/fit/handler/mediapages` |
| `media_tokens` | `github.com/lesismal/fit/handler/mediatokens` |
| `sync_ingest` | `github.com/lesismal/fit/handler/syncingest` |
| `bt_publish` | `github.com/lesismal/fit/handler/btpublish` |
| `bt_stream` | `github.com/lesismal/fit/handler/btstream` |
| `bt_tracker` | `github.com/lesismal/fit/bittorrent/tracker` |
| `httpflv`、`hls`、`stream_whip`、`stream_whep` | `github.com/lesismal/fit/streaming` |
| `whip`、`whep`、`webrtc_proxy` | `github.com/lesismal/fit/webrtc/media` |

### Middleware

| 配置名 | 包 |
| --- | --- |
| `compress` | `github.com/lesismal/fit/middleware/compress` |
| `headers` | `github.com/lesismal/fit/middleware/headers` |
| `cache` | `github.com/lesismal/fit/middleware/cache` |
| `basic_auth`、`jwt`、`forward_auth`、`client_cert` | `github.com/lesismal/fit/middleware/auth` |
| `rate_limit`、`concurrency_limit`、`body_limit` | `github.com/lesismal/fit/middleware/limit` |
| `rewrite`、`redirect` | `github.com/lesismal/fit/middleware/rewrite` |
| `circuit_breaker` | `github.com/lesismal/fit/middleware/breaker` |
| `wasm` | `github.com/lesismal/fit/plugin/wasm`（同时带有 sync 的 WASM source、sink、transform 和 codec） |

### 角色及其他

| 配置名 | 包 |
| --- | --- |
| `llm.hub`、`llm.node`、`llm.proxy` | `github.com/lesismal/fit/llm/hub`、`.../llm/node`、`.../llm/proxy` |
| `tunnel.hub`、`tunnel.node`、`tunnel.proxy` | `github.com/lesismal/fit/tunnel/hub`、`.../tunnel/node`、`.../tunnel/proxy` |
| `webrtc.turn` | `github.com/lesismal/fit/webrtc/turn` |
| `webrtc.media`、`webrtc.proxy` | `github.com/lesismal/fit/webrtc/media` |
| `streaming` | `github.com/lesismal/fit/streaming` |
| `media_auth`，以及 `fit media-token` | `github.com/lesismal/fit/mediaauth` |
| `media_library` | `github.com/lesismal/fit/medialib` |
| `sync`，以及 `fit sync` | `github.com/lesismal/fit/sync`，加上用到的每个连接器的包：`github.com/lesismal/fit/sync/kafka`、`.../sync/mysql`、`.../sync/postgres`、`.../sync/postgres/sink` 以及 `sync/` 下的其他包 |
| `bittorrent.client`，以及 `fit bt` | `github.com/lesismal/fit/bittorrent` |
| `bittorrent.tracker` | `github.com/lesismal/fit/bittorrent/tracker` |
| `admin.console` 的页面 | `github.com/lesismal/fit/app/workbench` |
| `admin.assistant` | `github.com/lesismal/fit/assistant/attach` |
| `admin.cluster`、`admin.cluster_member`，以及 `fit cluster` | `github.com/lesismal/fit/cluster/clustercli` |
| provider `consul`、`docker`、`etcd`、`kubernetes` | `github.com/lesismal/fit/provider/consul`、`.../provider/docker`、`.../provider/etcd`、`.../provider/kubernetes` |

角色的包会带上它自己的 Admin API 端点、控制台页面和子命令：只有编入了对应的包，`fit help` 中才有
`fit sync`、`fit bt` 和 `fit media-token`。未编入某个角色、provider、`fit cluster` 或工作台页面的 fit，
遇到设置了它的配置会拒绝，并指出缺少的包；控制台 `admin.console` 需要 `app/workbench`。没有
`assistant/attach` 时，`admin.assistant` 只记录一条日志并保持关闭，控制台照常运行。

## 查看二进制中有什么

```bash
go version -m fit-lite
```

列出二进制由哪些模块构建，`fit-lite help` 列出它有的子命令。对配置执行 `fit validate`，可以在部署前确认
二进制是否带有配置中用到的每个模块。

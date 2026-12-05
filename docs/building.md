# Building fit with the modules you choose

[English](building.md) | [简体中文](building.zh-CN.md)

The `fit` that `go install` and the releases build has every module fit ships with. A fit that
needs only some of them can be built without the rest: a smaller binary, fewer dependencies to
audit, and a config that cannot use what it was not meant to. A fit with the static file server,
the reverse proxy and compression is about 25 MB; with everything, about 56 MB (darwin/arm64,
Go 1.27.3).

## How it works

Each module is a Go package that registers itself when it is imported, in its `init`: handlers
and middleware, providers, roles, sync's connectors, and with them the command line subcommands,
Admin API endpoints and console pages that belong to them. Nothing else in fit imports a module,
so a package a main does not import is not in the binary at all. A test,
[`cli/deps_test.go`](../cli/deps_test.go), keeps it that way: fit's command line and Admin API
link none of the optional packages.

[`cmd/fit`](../cmd/fit/main.go) imports three packages that import everything:

| Package | What it imports |
| --- | --- |
| [`modules/standard`](../modules/standard/standard.go) | every handler and middleware, and sync's connectors |
| [`provider/standard`](../provider/standard/standard.go) | every provider: Consul, Docker, etcd, Kubernetes |
| [`app/standard`](../app/standard/standard.go) | the roles (LLM, tunnel, WebRTC, streaming, media libraries, sync, BitTorrent), the workbench's pages and assistant, and the manager of other fits, `fit cluster` |

There are two ways to build a fit with less: leave out one of these three with `fit build`, or
write a main of your own that imports only the packages you want.

## Leaving out a whole group: fit build

`fit build` writes the main package and builds it, as xcaddy builds Caddy:

```bash
fit build -o fit-gateway -without github.com/lesismal/fit/app/standard
```

builds a gateway without the roles, the workbench and `fit cluster`. `-without` takes any of the
three packages above, repeated for each; `-with` adds modules of your own
([Writing modules](modules.md#building-it-in) lists every flag). `-keep dir` keeps the main
module it generated in `dir`: a starting point for the next way.

## Choosing each module: a main of your own

A main imports fit's command line, package `cli`, and the modules it wants, each for its side
effect:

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

// version is set at build time with -ldflags "-X main.version=v1.3.0".
var version string

func main() {
	cli.Version = version
	os.Exit(cli.Main(os.Args[1:], os.Stdout, os.Stderr))
}
```

In a module of its own, next to it:

```bash
go mod init example.com/fit-lite
```

```bash
go get github.com/lesismal/fit@latest
```

```bash
go build -o fit-lite .
```

`fit-lite` runs, validates and converts configs as `fit` does, and has every subcommand that is not
a module's. A config that names a module it was built without is refused, before it starts, with
the modules it has:

```text
fit.conf:10:13: routes[0].middleware[0].module: there is no module "headers" in http.middleware (it has "compress")
```

The packages to choose from are the imports of the three `standard` packages; the tables below
give the name a config uses for each.

### Handlers

| Config name | Package |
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
| `httpflv`, `hls`, `stream_whip`, `stream_whep` | `github.com/lesismal/fit/streaming` |
| `whip`, `whep`, `webrtc_proxy` | `github.com/lesismal/fit/webrtc/media` |

### Middleware

| Config name | Package |
| --- | --- |
| `compress` | `github.com/lesismal/fit/middleware/compress` |
| `headers` | `github.com/lesismal/fit/middleware/headers` |
| `cache` | `github.com/lesismal/fit/middleware/cache` |
| `basic_auth`, `jwt`, `forward_auth`, `client_cert` | `github.com/lesismal/fit/middleware/auth` |
| `rate_limit`, `concurrency_limit`, `body_limit` | `github.com/lesismal/fit/middleware/limit` |
| `rewrite`, `redirect` | `github.com/lesismal/fit/middleware/rewrite` |
| `circuit_breaker` | `github.com/lesismal/fit/middleware/breaker` |
| `wasm` | `github.com/lesismal/fit/plugin/wasm` (also sync's WASM sources, sinks, transforms and codecs) |

### Roles and the rest

| Config name | Package |
| --- | --- |
| `llm.hub`, `llm.node`, `llm.proxy` | `github.com/lesismal/fit/llm/hub`, `.../llm/node`, `.../llm/proxy` |
| `tunnel.hub`, `tunnel.node`, `tunnel.proxy` | `github.com/lesismal/fit/tunnel/hub`, `.../tunnel/node`, `.../tunnel/proxy` |
| `webrtc.turn` | `github.com/lesismal/fit/webrtc/turn` |
| `webrtc.media`, `webrtc.proxy` | `github.com/lesismal/fit/webrtc/media` |
| `streaming` | `github.com/lesismal/fit/streaming` |
| `media_auth`, and `fit media-token` | `github.com/lesismal/fit/mediaauth` |
| `media_library` | `github.com/lesismal/fit/medialib` |
| `sync`, and `fit sync` | `github.com/lesismal/fit/sync`, with a package for each connector it uses: `github.com/lesismal/fit/sync/kafka`, `.../sync/mysql`, `.../sync/postgres`, `.../sync/postgres/sink` and the others under `sync/` |
| `bittorrent.client`, and `fit bt` | `github.com/lesismal/fit/bittorrent` |
| `bittorrent.tracker` | `github.com/lesismal/fit/bittorrent/tracker` |
| `admin.console`'s pages | `github.com/lesismal/fit/app/workbench` |
| `admin.assistant` | `github.com/lesismal/fit/assistant/attach` |
| `admin.cluster`, `admin.cluster_member`, and `fit cluster` | `github.com/lesismal/fit/cluster/clustercli` |
| providers `consul`, `docker`, `etcd`, `kubernetes` | `github.com/lesismal/fit/provider/consul`, `.../provider/docker`, `.../provider/etcd`, `.../provider/kubernetes` |

A role's package brings its Admin API endpoints, its console pages and its subcommands with it:
`fit sync`, `fit bt` and `fit media-token` are in `fit help` only when their package is built in.
A fit built without a role, a provider, `fit cluster` or the workbench's pages refuses a config
that sets it, naming the package it lacks; the console, `admin.console`, needs `app/workbench`.
`admin.assistant` without `assistant/attach` is logged and left off, and the console runs without
it.

## Checking what is in a binary

```bash
go version -m fit-lite
```

lists the modules a binary was built from, and `fit-lite help` the subcommands it has. A config's
`fit validate` tells, before it is deployed, whether the binary has every module it names.

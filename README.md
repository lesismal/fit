# fit

[![CI](https://img.shields.io/endpoint?url=https%3A%2F%2Fraw.githubusercontent.com%2Flesismal%2Ffit%2Fbadges%2Fci.json)](https://github.com/lesismal/fit/actions/workflows/ci.yml) [![Coverage](https://img.shields.io/endpoint?url=https%3A%2F%2Fraw.githubusercontent.com%2Flesismal%2Ffit%2Fbadges%2Fcoverage.json)](https://github.com/lesismal/fit/actions/workflows/ci.yml) [![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)

[English](README.md) | [简体中文](README.zh-CN.md)

fit is a reverse proxy, load balancer, TLS terminator, static file server and API gateway built on
[fib](https://github.com/lesismal/fib), in the same space as nginx, Caddy and Traefik.

It serves HTTP/1.1, HTTP/2 and HTTP/3, with HTTPS by default; proxies HTTP, WebSockets, gRPC, TCP
and UDP, with health checks and load balancing; serves static files; caches responses; and takes
its routes from a strict config, written in fit's own .conf format, in YAML or in JSON and changed in
place through an Admin API, or from Docker, Consul, etcd and Kubernetes. Its config may be kept
encrypted in a file of its own and changed from a web console behind logins. Beside the gateway, on
the same engine, it runs a TURN server and serves WebRTC's WHIP and WHEP, as a media server or in
front of other media servers; the tunnel, which reaches services behind NAT; and the LLM feature
(`llm`), which shares AI models among machines and serves them to agents. Every milestone's
iterations are done, 1.0's included, and 1.0's external security review is still to come; see
[progress](docs/progress.md) for what works, and
[bench](bench/README.md) for how it is measured against nginx, Caddy and Traefik.

## Video

[![fit: An Alternative to nginx / Caddy / Traefik — Features, Performance and Overhead in 8 Minutes](https://img.youtube.com/vi/dr6PMvPvf4E/maxresdefault.jpg)](https://youtu.be/dr6PMvPvf4E)

An 8-minute introduction: fit against nginx, Caddy and Traefik on their home ground, where it leads and where it
trails in the [2026-11-06 load test](bench/results/plan-2026-11-06/report.md), and what none of the three has.
[中文版](https://youtu.be/bx3kXgjSDeI). The video's sources are in [fit-video](https://github.com/lesismal/fit-video).

## Docs

- [Getting started](docs/getting-started.md): from nothing to a site over HTTPS.
- [Configuration](docs/configuration.md): the three formats a config may be written in,
  [.conf](docs/reference/fit.md), [YAML](docs/reference/yaml.md) and [JSON](docs/reference/json.md),
  how a config is split across files, and how it is run, checked, converted and changed.
- [Config templates](templates/README.md): a complete config in each format, every field in it with
  its choices in comments.
- [Config reference](docs/reference/config.md): every field and every module's params, chapter by
  chapter, with examples in all three formats; generated from the code.
- Migrating from [nginx](docs/migrating-from-nginx.md), [Caddy](docs/migrating-from-caddy.md) and
  [Traefik](docs/migrating-from-traefik.md).
- [The console](docs/console.md): the config kept encrypted in a store, `admin.store`, and changed
  from web pages behind logins, `admin.console`; `fit store export` and `import`.
- [Cluster management](docs/cluster.md): one fit managing others from the workbench's Cluster pages,
  their states together, their credentials kept in its store, members behind NAT linking out to it;
  not in the data path.
- [The tunnel](docs/tunnel.md) and [the LLM feature](docs/llm.md): roles run beside the gateway on its
  engine, reaching services behind NAT and sharing AI models among machines.
- [WebRTC](docs/webrtc.md): a TURN server on fib's WebRTC, beside the gateway, WHIP and WHEP
  with fit as the media server, and other media servers behind fit's one HTTP endpoint and UDP port.
- [Streaming](docs/streaming.md): a stream published once over RTMP, RTSP, SRT or WHIP and played over
  those, HTTP-FLV, HLS and WHEP, on fib's media hub, each protocol behind a `media_auth` policy.
- [WebDAV](docs/webdav.md): a directory shared over WebDAV for Finder, Windows Explorer, Linux file
  managers, rclone and sync apps, behind the route's authentication, with a directory per user,
  read-only users, locks kept across reloads, and every disk call off fib's workers.
- [Media library](docs/media-library.md): directories of film and episode files catalogued, without
  transcoding, their renditions, audio, subtitles and posters grouped, scanned off fib's workers, and
  served as video on demand over HLS, fMP4 or MPEG-TS segments cut from the files as they are, to
  the viewers a site's API signs [playback URLs that expire](docs/media-library.md#playback-urls-that-expire) for.
- [Channels](docs/channels.md): a media library's items played as live streams, in order, shuffled
  or on a schedule, over every egress of the streaming role, and pushed on to RTMP and SRT servers.
- [Sync](docs/sync.md): pipelines that move records from files, databases' changes, topics, indices
  and buckets to other systems, as Filebeat, Canal, Debezium and DataX do, with checkpoints that lose
  nothing, exactly once into transactional sinks, batch jobs and WASM plugins.
- [BitTorrent](docs/bittorrent.md): a client that downloads and seeds on fit's engine and keeps its
  torrents across restarts, a directory published as torrents with fit's static files as web seeds,
  a torrent's file played over HTTP while it downloads, and a private HTTP and UDP tracker; checked
  against libtorrent and anacrolix.
- [Writing modules](docs/modules.md): extending fit with Go, built in with `fit build`.
- [Building with the modules you choose](docs/building.md): a smaller fit with only some of its
  modules, with `fit build -without` or a main of your own, and the package of each module.
- [nginx, Caddy and Traefik compared](docs/comparison.md): what fit takes from each.
- [Roadmap](docs/roadmap.md): goals, design principles and milestones.
- [Development plan](docs/dev-plan.md): the milestones broken into small iterations.
- [Progress](docs/progress.md): what is done, and where to pick up.
- [Compatibility](docs/compatibility.md): what stays stable from 1.0, and how renamed fields are handled.
- [Examples](https://github.com/lesismal/fit-examples): a config for each feature, in .conf, and fit run with Docker Compose and in
  Kubernetes, in the fit-examples repository.
- [Deploying](deploy/README.md): the container image, the Helm chart and systemd units.

## Installing

With Go 1.27.3 or later, `go install` builds fit into `$(go env GOPATH)/bin`, the latest release
or any version, tag or commit you name:

```bash
go install github.com/lesismal/fit/cmd/fit@latest
```

```bash
go install github.com/lesismal/fit/cmd/fit@v1.2.0
```

`go get github.com/lesismal/fit@latest` (or `@v1.2.0`) adds fit to a module of your own, to use
it as a library or to build fit with plugins (`fit build`); it installs no command. A fit with only
the modules you choose is built the same way: [Building with the modules you choose](docs/building.md).

Without Go, download a prebuilt binary from
[GitHub Releases](https://github.com/lesismal/fit/releases): Linux (amd64, arm64, armv7, 386),
macOS (amd64, arm64), Windows (amd64, arm64) and FreeBSD (amd64, arm64), each a `.tar.gz` (a
`.zip` for Windows) named `fit_<version>_<os>_<arch>`, with their SHA-256 sums in
`checksums.txt`. The latest release, for Linux on amd64:

```bash
VERSION=$(curl -fsSLI -o /dev/null -w '%{url_effective}' https://github.com/lesismal/fit/releases/latest | sed 's|.*/v||')
curl -fsSLO "https://github.com/lesismal/fit/releases/download/v${VERSION}/fit_${VERSION}_linux_amd64.tar.gz"
tar -xzf "fit_${VERSION}_linux_amd64.tar.gz"
sudo install "fit_${VERSION}_linux_amd64/fit" /usr/local/bin/fit
```

Set `VERSION=1.0.0` instead for a given version. A container image is published as well:
`ghcr.io/lesismal/fit` ([deploy/README.md](deploy/README.md)).

## Building

fit needs Go 1.27.3 or later.

```bash
make build
```

A config such as this one, `hello.conf`, [hello](https://github.com/lesismal/fit-examples/blob/main/hello/fit.conf) in fit-examples,
answers `/hello` on port 8080:

```fit
listener web {
	address :8080
	protocols http/1.1 h2c
}

route hello {
	match {
		path /hello
	}
	handler respond {
		body "hello from fit\n"
	}
}

route not-found {
	priority -1
	handler respond {
		status 404
		body "not found\n"
	}
}
```

```bash
./bin/fit validate -c hello.conf
./bin/fit run -c hello.conf
```

A config may be a [.conf file](docs/reference/fit.md), fit's own format, as above, YAML or JSON
(with `//` and `/* */` comments and trailing commas allowed), each with the same fields, and may be split across several files and directories
(`fit run -c base.conf -c conf.d`). `fit adapt` converts between the formats, and from nginx configs
and Caddyfiles, listing what it left out. [Configuration](docs/configuration.md) has the details.

`fit run` reloads its config files on SIGHUP (the store, with `admin.store`), keeping the listeners
that did not change and the running config if the new one is broken, and shuts down gracefully on
SIGINT or SIGTERM.

`make check` runs gofmt, go vet, staticcheck and the tests with the race detector.

## License

Apache License 2.0, see [LICENSE](LICENSE).

# fit benchmark harness

[English](README.md) | [简体中文](README.zh-CN.md)

The harness runs nginx, Caddy, Traefik, Envoy, Gately and fit with equivalent configs under the same load
generators, and writes the results as JSON along with the hardware, the versions and the
settings they were measured with. It is how fit checks itself against the
[roadmap's](../docs/roadmap.md#performance-targets) performance targets.

## Running it

One command, from the repository root, on a Linux host with Docker and Go:

```bash
go run ./bench/cmd/fitbench
```

It builds fit and `idleconn` for Linux, builds the load generator image, pulls the server images,
runs every server through every scenario, and writes `bench/results/run-<time>/results.json`. A full run
takes about 20 minutes with the defaults. `go run ./bench/cmd/fitbench -h` lists the flags; the
common ones are:

| Flag | Default | |
| --- | --- | --- |
| `-servers` | `nginx,caddy,traefik,envoy,gately,fit` | the servers to run |
| `-scenarios` | `fixed,static,proxy` | the throughput scenarios; empty for none |
| `-protocols` | `http/1.1,h2c,h2,h3` | |
| `-idle` | `http1,tls,ws` | the kinds of idle connection to measure memory for; empty for none |
| `-duration`, `-warmup` | `30s`, `5s` | each measured run, and the unmeasured load before it |
| `-connections` | `256` | wrk's connections |
| `-h2-connections`, `-h2-streams` | `64`, `32` | h2load's connections and streams per connection, for h2c, h2 and h3 alike |
| `-idle-connections`, `-idle-settle` | `10000`, `5s` | |
| `-network` | `host` on Linux, `bridge` elsewhere | |
| `-server-cpus`, `-client-cpus`, `-backend-cpus` | split from what Docker has | CPU lists, as in `0-7` |
| `-backend-conns`, `-backlog` | half again the run's requests in flight, rounded up to a power of two and at least 16,384; the host's `somaxconn` | the [aligned settings](#aligned-settings) the configs are rendered with |
| `-derived` | | the plan the run belongs to, from `fitbench plan -format json`, kept in the results' `params` |
| `-nginx-image`, `-caddy-image`, `-traefik-image`, `-envoy-image`, `-gately-image`, `-base-image` | pinned versions | |
| `-out` | `bench/results/run-<time>/results.json` | |

fit's results come only from the benchmark host, a Linux machine with `-network host`
([rule 16](../docs/rules.md#8-load-testing)). The harness can still start under Docker Desktop on
macOS or Windows, in its VM on a bridge network, but those runs are not used: the VM, the bridge
and the shared CPUs all cost something a Linux host does not pay.

## Comparing two builds

Most changes need far less than the full harness ([rules 20-23](../docs/rules.md#10-verification-sized-to-the-change)).
Both scripts below build here for linux/amd64 and run on the benchmark host through its ssh
master.

- `bench/ab.sh [options] A B` compares two git refs of fit (or `work`, the working tree): fit
  alone, only the scenarios and protocols given (`-scenarios`, `-protocols`), 10s runs after a 2s
  warm-up, 3 rounds alternating A and B, with `-extra` appended to fit's config, `bench/configs/fit/fit.conf`
  (an access log, metrics). It starts on the host and returns an id; `bench/ab.sh -report ID` fetches what has
  finished and summarizes requests a second and CPU per request, marking a change only past 1%
  (`AB_NOISE`) and the spread of the rounds; `-wait ID` waits for the end. One scenario over one
  protocol takes about a minute and a half, the default set about eight.
- `bench/microbench.sh [-C repo] -pkg PKG -bench REGEX A B` runs a package's micro-benchmarks
  for two refs, alternating, 10 times each, on the host, and compares them with benchstat here;
  `-C ../fib` does it for fib. About a minute.
- `bench/vod.sh [out-dir]` measures the `vod` handler against nginx serving the same files cut
  beforehand into HLS with ffmpeg: segments a second, MB/s, p99 and the servers' resident memory,
  with fit's cache holding every segment (`fit-hot`) and holding few (`fit-cold`, each segment
  read and muxed again). It builds fit here and runs `bench/vod/host.sh` on the host under
  `flock /root/bench.lock`; the library is made there with ffmpeg the first time. About five
  minutes.
- `bench/relay/host.sh DIR [ROUNDS] [SCENARIOS...]` compares two builds of fit's byte relays, which
  fitbench's scenarios do not reach: the L4 TCP proxy and the WebSocket (HTTP/1.1 Upgrade) proxy,
  with [`relaybench`](cmd/relaybench) as backend (an echo, the same behind a 101, and a source that
  writes without end) and load (`echo`: round trips of 64 B or 16 KiB, ops/s and p50/p99/p999;
  `download`: as fast as it can, or 200 slow readers at 2 MB/s each), reading fit's CPU and peak
  RSS from `/proc`. DIR holds `fit-A`, `fit-B` (linux/amd64), `relaybench` and
  [`relay/fit.json`](relay/fit.json); each run starts its own fit on CPUs 0,1,8,9, the backends on
  2,3,10,11 and the load on 4-7,12-15, the order of A and B swapped every round. Run it under
  `/root/akio-bench/quiet.sh run flock -x /root/fitbench.lock`. Five rounds of the eight scenarios
  take about 20 minutes.

## What runs where

Every process runs in a container pinned to CPUs of its own, with `nofile` raised to 1048576:

- **the server under test**: one at a time, from its official image (fit from the binary built for
  the run, on `ubuntu:24.04`);
- **the load generators**: wrk and h2load, Ubuntu's glibc builds, with curl and `idleconn`; and
  for HTTP/3, h2load 1.68 built with HTTP/3 (on ngtcp2 1.16 and nghttp3 1.12 over OpenSSL 3.5's
  QUIC API, [`loadgen/Dockerfile.h3`](loadgen/Dockerfile.h3)) with Debian trixie's curl, in a
  container of its own on the same CPUs; no distribution packages an h2load that speaks HTTP/3,
  so it is built from source the first time, in a few minutes;
- **the proxy backend**: nginx answering every request with the fixed response, but the API, the
  large download's and the upload's paths, on port 9000
  ([`configs/backends/proxy.conf`](configs/backends/proxy.conf));
- **the cache origin**: nginx answering every path under `/cache/` with 4 KiB and under `/edge/`
  with the website's files, fresh for 10 minutes (`Cache-Control: max-age=600`), on port 9003,
  counting what it answers with `stub_status` at 127.0.0.1:9004
  ([`configs/backends/origin.conf`](configs/backends/origin.conf));
- **the WebSocket backend**: `idleconn -serve-ws`, which accepts upgrades and holds them, on port
  9001.

Run alone, with N CPUs, the backends get an eighth (at least one) and the server and the load generators
half each of the rest. nginx gets one worker per server CPU; the Go servers see the CPU set
through their affinity.

## Scenarios

Every server's config, in [`configs`](configs), serves the same routes on five ports: 8080 for
HTTP/1.1, driven by wrk; 8443 for HTTP/1.1 over TLS 1.3 (`https/1.1`), driven by wrk; 8081 for
h2c (HTTP/2 with prior knowledge), driven by h2load; 8445 for h2 (HTTP/2 over TLS 1.3, by ALPN),
driven by h2load; and UDP 8444 for HTTP/3, over TLS 1.3, driven by the HTTP/3 h2load. Gately has
no h2c entry: its other four ports serve the routes. fit's configs are in its own format, `.conf`;
Gately's are its JSON files under [`configs/gately`](configs/gately), which fitbench mounts and
Gately applies to its config directory at startup (`-apply`). h2 and HTTP/3 use the harness's
throwaway certificate, which fitbench embeds in Gately's config as an uploaded certificate
(Gately's file source reads the file only at its first 30s check); connections and streams are
the same as h2c.

QUIC servers that size their own UDP socket buffers (Caddy and Traefik, through quic-go, ask for
about 7 MB) get no more than the host's `net.core.rmem_max` and `wmem_max`. The benchmark host
sets both to 7500000, in `/etc/sysctl.d/90-fitbench-udp-buffers.conf`, since 2026-10-23.

| Scenario | Path | Response |
| --- | --- | --- |
| `fixed` | `/fixed` | 200, `text/plain`, `hello, world` |
| `static` | `/static/small.html` | [`www/static/small.html`](www/static/small.html), 1 KiB |
| `proxy` | `/proxy` | proxied to the backend over HTTP/1.1 with keep-alive; `hello, world` |
| `cache-hot` | `/cache/hot` | through the server's cache to the cache backend: one path, asked again and again; 4 KiB |
| `cache-zipf` | `/cache/1` to `/cache/100000` | the same, 100,000 paths, the n-th most popular asked for as often as 1/n (Zipf's law, by [`loadgen/zipf.lua`](loadgen/zipf.lua)); HTTP/1.1 only |

The cache scenarios are not run unless named (`-scenarios cache-hot,cache-zipf`). Each server keeps
1 GiB of responses: nginx's `proxy_cache` on disk (and so in the page cache), with a lock, fit's
`cache` in memory, and Gately's proxy-site cache in memory (entries of up to 4 MiB, its limit);
4 KiB responses to 100,000 paths are about 430 MB, so the Zipf scenario measures what each keeps
of the popular paths as much as its speed. Their results add the requests that reached the cache
origin during the run, from its `stub_status`, and the hit ratio, the share of the requests the
server answered without it. Only Linux host networking reaches the origin's counters.

The backends are nginx, in configs of their own, [`configs/backends`](configs/backends): no server
under test, fast on their own CPUs (6 in the load test plan), and the same for every server, so that a proxy's results are its
own and not its backend's.

The settings the servers share are aligned, as [Aligned settings](#aligned-settings) says, so that
no server is held back by a limit of its own config the others do not have.

Before each run, the harness fetches the path once over the protocol and checks the status, the
protocol and the body against the expected ones, so a server whose config drifted fails rather
than being measured doing something else. A server that cannot serve a scenario is recorded as
skipped: Traefik only proxies, Envoy serves no files, Caddy, Traefik and Envoy have no cache of
their own here, and fit gains
`static` in I12, `proxy` in I15 and the cache scenarios in I69. Gately's site here is a proxy site
with its cache: it serves the proxy, API and cache scenarios, not files, and it has no h2c. Its
cache does not store a request that carries cookies, as the website workload's browser headers
do, so it does not run `edge`. Gately runs its default modules with its admin UI on a loopback
port the OS picks;
its config turns off its update check and net-traffic history and keeps its runtime log in
memory.

Each measured run records requests per second, latency (percentiles from wrk; mean, standard
deviation and maximum from h2load, which reports no percentiles), errors by kind, the CPU the
server used (from its cgroup's `cpu.stat`, in cores) and its memory at the end of the run (cgroup
`memory.current`, and `anon` from `memory.stat`).

Each run gets a server started for it, so that what one run leaves in memory is not counted in the
next. Its anonymous memory is read once it has settled (`anon_start_bytes`) and every 100ms during
the warm-up and the run, of which the most is kept (`anon_peak_bytes`), from the cgroup's files on
the host, which costs the server nothing. From these, each run's efficiency:

| Field | |
| --- | --- |
| `cpu_us_per_request` | the server's CPU time per request, in µs |
| `requests_per_sec_per_mib` | requests a second for each MiB of peak anonymous memory |
| `bytes_per_in_flight` | peak less starting anonymous memory, for each request in flight (`in_flight`: wrk's 256 connections, or the multiple of its threads it opens of them, or 64 connections of 32 streams for h2c, h2 and HTTP/3) |

fit's goroutines are counted from `go_goroutines` on its Admin API, which its config has listen at
127.0.0.1:9005 (only with host networking does the harness reach it): once a second after it is
ready (`startup_goroutines`), every 100ms during each warm-up and measured run, on its own freshly
started server, of which the most is kept (`goroutines_max`), and before and with the idle connections (`goroutines_before`,
`goroutines_after`). The count includes the Admin API's own few goroutines; a spike shorter than
100ms can fall between two samples.

## Workloads

The scenarios of [the load test plan](#the-load-test-plan) model what a proxy is used for; their
payloads and headers are in [`cmd/fitbench/workloads.go`](cmd/fitbench/workloads.go), and wrk's
scripts in [`loadgen`](loadgen).

| Scenario | Path | What it asks for |
| --- | --- | --- |
| `api` | `/api/item` | an API gateway's traffic, proxied: four of five requests a GET answered with 1 KiB of JSON, the fifth a POST of 2 KiB answered with 256 bytes, all with an API client's headers (about 700 bytes: a bearer token, cookies). wrk mixes them in [`api.lua`](loadgen/api.lua); h2load, which sends one kind of request, runs as two groups, four fifths of the connections with GET and the rest with POST |
| `site` | `/site/...` | a website's 10,000 files, written by fitbench the same every time: a tenth pages of about 30 KiB, a fifth stylesheets and scripts of 10 to 100 KiB, the rest images of 5 to 300 KiB, about 600 MB in all, the n-th most popular asked for as often as 1/n, with a browser's headers; over HTTPS only (HTTP/1.1 over TLS, h2, HTTP/3) |
| `edge` | `/edge/...` | the same files through the server's cache, from the cache backend, which serves them fresh for 10 minutes; with the hit ratio |
| `churn-1`, `churn-10` | `/fixed` | a connection closed after every request, or every ten, so that each request or ten has its own TLS handshake (wrk resumes no session); HTTP/1.1 over TLS |
| `download` | `/site/large.bin` | a 1 MiB file |
| `proxy-download` | `/proxy/large` | 1 MiB from the backend, proxied |
| `proxy-upload` | `/proxy/upload` | a POST of 1 MiB, proxied, answered with 256 bytes |

`-rate N` keeps each run to N requests a second, with h2load over every protocol (it speaks
HTTP/1.1 too), and reads the latency percentiles from its per-request log; benchreport then ranks
the servers by their p99. `-hold-idle N` holds N idle TLS connections open to the server during
each run, and records how many the server closed.

## Resilience attacks

`fitbench resilience` runs adversarial clients against the same servers and configs, following
HttpArena's [resilience suite](https://http-arena.com/docs/test-profiles/resilience/): the 42
attacks of HttpArena's Go attack client. `dheat` is left out because it needs a TLS client that
can offer finite-field DHE, which Go's `crypto/tls` cannot.

Each attack gets a fresh server container capped at 4 GiB (`--memory` and `--memory-swap`), pinned
to one physical core and its SMT sibling; the backends get another core and the attack client the
rest. A plaintext GET to `/proxy` runs every second as the liveness probe; the cgroup's
`memory.peak`, the container's OOM state and the time it takes to answer again after the attack
are recorded. The backends are `idleconn -serve-sink` on 9000 and `-serve-ws` on 9001:
`/proxy` answers 200, `/proxy/upload` reads and discards a body without buffering,
`/proxy/vendor.js` serves the 300 KiB asset the slow-read, range-bomb, window-stall and
abort-storm attacks use, `/proxy/large` is the 1 MiB response of the throughput download
scenario, and `/parse` is 404, so the parser-differential attacks — which need a server that
parses request bodies — are reported as `no-endpoint` and not scored. Gately is skipped for the
h2c attacks; it has no h2c listener.

The attacks use the servers' routes on 8080, the h2c listener on 8081, the TLS listener on 8443
and `/ws`. `abort-storm` and `fd-exhaustion` cut the server's open-file limit to 4096, and
`abort-storm` runs under Docker's init. The verdicts are `survived` (pass), `degraded` (shed load
then recovered, half a point), `hung`, `crashed`, `oom-killed` and `error`; `no-endpoint` and
`skipped` attacks are not counted. The suite is destructive and needs the host to itself; it is
not part of the throughput plan.

The 300 KiB asset is written into the shared www volume for the run. nginx, Caddy and fit serve
that path from their static handler, as HttpArena serves `/static/vendor.js`; Traefik, Envoy and
Gately proxy it from the sink. `pipelining-flood` uses `/fixed` on the servers that have that
direct response and `/proxy` on the others.

The server configs carry the limits that keep the 4 GiB box from being the first limit, while the
throughput scenarios still use their normal requests:

| Server | Limits |
| --- | --- |
| nginx | 2 KiB + two 4 KiB request-header buffers; `max_ranges 8`; `lingering_close off`; 16 KiB proxy buffers and 4 KiB output buffers; h2c 32 streams, 1 s `send_timeout` |
| Caddy | `max_header_size 2KB`; 16 MiB body cap; 2 s read deadline on `/proxy/upload` and 2 s write deadline on `/proxy/vendor.js`; 2 s h2c server timeouts; `GOMEMLIMIT=2GiB` |
| Traefik | `maxHeaderBytes 2048`; h2c 32 streams and 2 s read/write timeouts; `GOMEMLIMIT=2GiB` |
| Envoy | 16 KiB per-connection buffer on every listener and cluster; `max_request_headers_kb 4` |
| Gately | `GOMEMLIMIT=2GiB`; the framework has no header or body limit setting |
| fit | `max_header_bytes 8KiB`; `max_chunks 1024`; HTTP/2 reset burst 100 and rate 10; static `/proxy/vendor.js` `max_ranges 8`; `GOMEMLIMIT=2GiB` |

```bash
go run ./bench/cmd/fitbench resilience -servers fit -attacks slow-headers,slow-body
go run ./bench/cmd/fitbench resilience -servers nginx,caddy,traefik,envoy,gately,fit
```

The default `-attacks` is every attack and the default `-servers` is all six. The box and the
attack sizes are environment variables with HttpArena's names and defaults: `RES_MEM` (4g),
`RES_DURATION` (45 s), `RES_MIN_DURATION` (8), `RES_SETTLE` (6), `RES_RECOVERY` (15),
`RES_NOFILE` (4096), the connection counts `RES_CONNS`, `RES_H2_CONNS`, `RES_DECOMP_CONNS`,
`RES_WS_CONNS`, `RES_TLS_CONNS`, `RES_ABORT_CONNS` and `RES_FD_CONNS`, `RES_FD_HOLD` (20 s), and
the per-attack sizes (`RES_BODY_SIZE`, `RES_DRIP`, `RES_DRIP_BYTES` and the rest of HttpArena's
Running & Tuning knobs). Results go to `bench/results/resilience-<time>/results.json`. The
attack client is adapted from HttpArena's MIT-licensed
[`scripts/resilience/attacker`](cmd/resilienceattacker); with `-bin`, that directory must hold
`fit`, `idleconn` and `resilienceattacker`.

The latest 4 GiB run on the 5090 is in
[`results/resilience-final/report.md`](results/resilience-final/report.md); the normal round after
these config limits is in [`results/run-20261218-tuned/`](results/run-20261218-tuned/).

## Aligned settings

Each server's bench config sets what the servers have in common to the same value, so that
within the plan's top level, with its workers, no server is held back by a limit of its own. The
bounds are template values fitbench fills in from `-backend-conns` and `-backlog` (`{{BACKEND_CONNS}}`,
`{{BACKEND_IDLE_PER_WORKER}}`, `{{BACKLOG}}`, nginx's `{{WORKER_CONNECTIONS}}`), which
[the plan derives](#deriving-the-plan) for the machine; the values below are the benchmark host's,
for 10,000 requests in flight with 6 workers, and each run records its own in `params.aligned`:

| Setting | Value | How |
| --- | --- | --- |
| Backend connections | at most 16,384, half again the top level rounded up to a power of two | nginx `max_conns` with a shared `zone`, Caddy `max_conns_per_host`, Envoy's circuit breakers, fit `max_conns`; Traefik and Gately have no such setting |
| Requests waiting for a backend connection | at most 16,384 | fit `max_pending`, Envoy `max_pending_requests`; nginx cannot queue, Caddy, Traefik and Gately do without a bound |
| Idle backend connections kept | 16,384 in all, each closed after 60s idle | nginx 2,731 for each of its 6 workers (the bound divided by its workers) and `keepalive_timeout 60s`; Caddy `keepalive_idle_conns` and `keepalive 60s` (2m by default); Traefik `maxIdleConnsPerHost` and `idleConnTimeout 60s` (90s by default); Envoy has no bound, `idle_timeout 60s` (1h by default); fit `max_idle_conns`, `idle_timeout`; Gately 256 for each backend, closed after 90s (its default, not settable) |
| Passive health checks | none: a failure does not take the only backend out of rotation | nginx `max_fails=0` and fit `max_fails 0` (1 by default for both); Caddy, Traefik, Envoy and Gately have none by default |
| Headers sent to the backend | the client's `Host`, and `X-Forwarded-For`, `-Proto` and `-Host` | nginx `proxy_set_header` (it sends its upstream's name as `Host`, and none of them, by default); Envoy `use_remote_address`, and no `x-request-id` made up for each request (`generate_request_id: false`); Caddy, Traefik and fit by default, fit adding `Forwarded` as well; Gately `forwardedHeaders`, which adds `X-Forwarded-For`, `-Proto`, `-Host`, `-Port` and `X-Real-IP` |
| Listen backlog | 2,048, the host's `somaxconn` | nginx `backlog=2048` (511 by default), Envoy `tcp_backlog_size` (128 by default), fit `engine.backlog`; the Go servers use `somaxconn` |
| Request body size | 16 MiB | nginx `client_max_body_size` (1 MiB by default), Caddy `request_body`, fit's default; Traefik, Envoy and Gately, streaming, set none |
| Proxied bodies | streamed, or buffered in memory | nginx buffers responses in memory but never in temporary files, and streams uploads; the others stream |
| Waiting for the backend | 5s to connect, 60s for a response | nginx `proxy_connect_timeout`, `proxy_read_timeout`; Caddy `dial_timeout`, `response_header_timeout`; Traefik `forwardingTimeouts`; Envoy `connect_timeout` and its route's (15s by default); fit `connect_timeout` and the proxy's `timeout`; Gately `timeouts.connect` and `timeouts.responseHeader` |
| Requests a client connection | no limit | nginx `keepalive_requests` 1,000,000,000 (1,000 by default, for HTTP/2 and HTTP/3 too); the others have none |
| Idle client connections | closed after 120s | nginx `keepalive_timeout` (65s by default), Caddy `timeouts idle`, Traefik `idleTimeout`, Envoy `idle_timeout`; fit's, fib's default, cannot be set; Gately's listener has 120s |
| HTTP/2 and HTTP/3 streams a connection | 250 | the Go servers' and fib's default; nginx and Envoy set to it |
| HTTP/2 stream receive window | 1 MiB; Gately's 4 MiB | nginx `http2_body_preread_size` (64 KiB by default), Envoy (256 MiB by default); Caddy, Traefik and fit keep Go's 1 MiB, Gately its 4 MiB |
| HTTP/2 connection receive window | 16 MiB where it can be set | Envoy, fit; Gately's 8 MiB (its own); Caddy and Traefik, in Go, keep 1 MiB, which can slow their large uploads over h2 |
| Workers | one a CPU: 6 on the benchmark host | nginx `worker_processes`, Envoy `--cpuset-threads`, the Go servers by the CPUs they are pinned to |
| Cache | 1 GiB, entries of up to 2 MiB | nginx `proxy_cache_path`, fit's `cache`; Gately's proxy-site cache (entries of up to 4 MiB) |
| Static files | what is learned of a path trusted for 1s | fit's static handler (`check_interval`), which also keeps files of up to 1 MiB in memory, 64 MiB at most; nginx `open_file_cache` for 10,000 paths, `open_file_cache_valid 1s`, the bytes from the page cache by `sendfile`; Caddy reads each file through the page cache |

Every TLS run records what curl and the server agreed on (`tls`: version, cipher, key exchange),
as the load generators beside it negotiate. The load generators and their curl prefer TLS 1.3's
AES-128-GCM and offer X25519 alone (an OpenSSL config of fitbench's, `OPENSSL_CONF`): nginx and
Envoy follow the client's order, which by OpenSSL's default put AES-256-GCM first, while the Go
servers and fit choose AES-128-GCM by their own, so every server agrees on AES-128-GCM and X25519.

The backends are tuned for their own speed instead: a worker pinned to each of their 4 CPUs,
connections kept 300s, file metadata cached, no ETags.

None writes an access log, and none compresses, on the fly or from precompressed files: nginx's
official image could serve only gzip from precompressed files, the others gzip, brotli and zstd,
so none does. The workloads still send a browser's and an API client's `Accept-Encoding`, which
every server ignores.

## The load test plan

[`plan.sh`](plan.sh) runs the plan, its sizes [derived from the machine](#deriving-the-plan) it
runs on. On the benchmark host they come out as below: 16 threads, split by physical core (CPUs n
and n+8 are the two threads of core n) so that no role shares a core with another: the server
under test gets cores 0-2 (CPUs `0-2,8-10`, 6 workers), the backends cores 3-4 (`3-4,11-12`, 4
CPUs) and the load generators cores 5-7 (`5-7,13-15`, 6 threads). The server takes every core the
others do not need: the load generators keep the 6 threads that drove 10,000 requests in flight
before, and the backends get 4 CPUs, nearly twice the 2.18 they used at most in the earlier plan,
so the server has 6 CPUs where it had 4. Every result records the backends' CPU
(`backend_cpu_cores`, `origin_cpu_cores`), which stays well below their 4. The kernel pressures TCP
buffers past 1 GiB across all sockets, which keeps the bytes in flight of every run well below.
Each run is a 5s warm-up and 15s measured; the 252 runs take about 1 h 41 min.

| Workload | Scenarios | Protocols | Requests in flight | Servers | Runs |
| --- | --- | --- | --- | --- | ---: |
| W0, the raw ceiling | `fixed` | HTTP/1.1, h2c, h2, HTTP/3 | 100, 500, 2,000, 5,000, 10,000 | nginx, Caddy, Envoy, fit | 80 |
| W1, the API gateway | `api` | HTTP/1.1, h2 | 100, 500, 2,000, 5,000, 10,000 | all six | 60 |
| W2, the website | `site`, `edge` | HTTP/1.1 over TLS, h2, HTTP/3 | 500, 2,000 | nginx, Caddy, fit (`edge`: nginx, fit) | 30 |
| W3, connection churn | `churn-1`, `churn-10` | HTTP/1.1 over TLS | 100, 500 connections | nginx, Caddy, Envoy, fit | 16 |
| W4, large transfers | `download`, `proxy-download`, `proxy-upload` | HTTP/1.1, h2 | 100 | all that serve them | 30 |
| W5, idle and active | `api` with 40,000 idle TLS connections | HTTP/1.1, h2 | 500 | all six | 12 |
| W6, latency at a fixed rate | `api` at 30k and 200k requests a second (calibrated) | HTTP/1.1, h2 | 500 connections | all six | 24 |

Over HTTP/1.1 each connection has one request in flight, and wrk gives each of its 6 threads
`connections / threads`, so a level is a multiple of 6 just under it: 96, 498, 1,998, 4,998 and
9,996, as each result's `in_flight` records. Over h2c, h2 and HTTP/3 the level is h2load's
connections times streams: 100 as 10 × 10, then 25 streams a connection (500 as 20 × 25, 2,000 as
80 × 25, 5,000 as 200 × 25, 10,000 as 400 × 25), every connection count at least the load
generators' 6 threads.

W6's rates are calibrated from the servers' own W1 results at 500 in flight, which run before it:
the low rate about half the slowest server's ceiling, so every server runs below it and its latency
is its own and not a queue's; the high rate past the slower servers' ceilings and within the
faster ones', where only nginx and fit keep up and the others' latencies show how they fall
behind. In the earlier plan the backends, nginx on 6 CPUs, used at most 2 of them.

## Deriving the plan

`fitbench plan` reads the machine from Linux's `/sys` and `/proc` and derives the plan's sizes from
it; `plan.sh` runs it first and runs what it prints, and `bench/plan.sh -n DATE` prints it alone,
with the split, the levels, each workload's runs, the aligned settings and an estimated duration
(warm-up and measured load and about 4s a run besides), running nothing. Any flag after `DATE` is
`fitbench plan`'s and sets what it names in place of what would be derived, and the plan lists what
was set: `-server-cpus`, `-backend-cpus`, `-client-cpus`, `-levels 100,500,2000`, `-top`,
`-w5-idle`, `-w6-rates 20000,100000`, `-backend-conns`, `-backlog`, `-duration`, `-warmup`. A trial
of the whole plan is `bench/plan.sh DATE -duration 3s -warmup 1s`, about 31 minutes on the host.
`plan.sh` refuses a `DATE` whose results are there already. `plan.txt` and `plan-derived.json` keep
the plan beside its results, and every run's `params.derived` holds it; fitbench records what it
reads of the machine in `host` too (`cores`, `threads_per_core`, `numa_nodes`, `max_mhz`,
`somaxconn`, `nr_open`, `file_max`, `port_range`, `rmem_max`, `tcp_mem_pressure_bytes`).

| Input | Read from | What it changes |
| --- | --- | --- |
| CPUs and their cores | `cpu/online`, each CPU's `topology/thread_siblings_list` | the split, by physical core so that no role shares a core with another: the load generators get the cores that hold the threads they need to drive the top level (one for each 1,667 requests in flight, at least two), the backends the cores that hold the CPUs they need to answer it (one for each 4,000, at least two), and the server every core left, at least one; the load generators' reservation is capped at half the cores and the backends' at a quarter. On the host that is 3 cores (6 CPUs) to the server, 2 (4 CPUs) to the backends and 3 (6 threads) to the load generators. With fewer than 3 cores the threads are split instead, with a warning that the roles share cores; fewer than 3 CPUs cannot be split, unless all three CPU lists are given. The server's workers are its CPUs, the load generators' threads theirs |
| NUMA nodes | `node/node*/cpulist` | the cores are taken node by node, so a role stays within one where it can; a role that spans two is warned of |
| The server's CPUs | the split | the top level's first bound: 2,500 requests in flight for each server CPU, which on the host's 6 allows 15,000, past the 10,000 `somaxconn` allows |
| Memory | `MemTotal` | a quarter of it for the server under test, at 512 KiB a request in flight (Envoy held 4.9 GiB at 10,000 over HTTP/3) and 64 KiB an idle TLS connection (Traefik, 2.4 GiB with 40,000 held); the rest is the load generators', the backends', the page cache's (W2's site is 600 MB) and the kernel's |
| `somaxconn` | `net.core.somaxconn` | the backlog every server shares, and the top level at 5 times it: wrk opens all its connections at once, and those past the accept queue wait for SYN retransmits (1s, 3s), eating into the warm-up; 10,000 against the host's 2,048 started cleanly |
| Local ports | `net.ipv4.ip_local_port_range` | four fifths of the range bounds the top level, since each client connection, and each backend connection it causes, takes a port toward one address; idle connections take another loopback source for every four fifths |
| TCP memory | `tcp_mem`'s pressure value | half of it bounds the top level at 16 KiB in TCP buffers a request in flight, and W4's level at 4 MiB a 1 MiB transfer (up to 1 MiB in each of its four sockets): 100 on the host's 1 GiB |
| Descriptors | `fs.nr_open`, `fs.file-max` | every container gets `nofile` 1,048,576, which needs `nr_open` at least that, or the plan refuses; a quarter of it bounds the top level (4 descriptors a request in flight), half of it W5's idle connections |
| Frequency | `cpuinfo_max_freq` (or `/proc/cpuinfo`) | only W6's rates before the calibration sets them: the host's 20k and 100k scaled by the server's CPUs times their frequency against the 4 at 5,053 MHz they were first chosen at |
| `rmem_max` | `net.core.rmem_max` | nothing, but below 7.5 MB a warning that the HTTP/3 servers get smaller UDP buffers than they ask for |

The top level is the least of its bounds—the server's CPUs at 2,500 requests in flight each, the
load generators' threads at 1,667 each, the backends' CPUs at 4,000 each, and the machine's memory,
ports, `somaxconn`, TCP memory and descriptors—rounded down to 1, 2 or 5 times a power of ten,
and the levels are 100, 500, a fifth and a half of the top where they are above 500, and the top:
on the host 100, 500, 2,000, 5,000 and 10,000. Over HTTP/1.1 a level is wrk's connections; over h2c, h2
and HTTP/3 h2load's connections times 25 streams when that makes at least 10 connections and one for
each load generator thread, or else near a square (100 as 10 × 10), never fewer connections than
threads. W2 runs at the level nearest 500 and the next, W3 at 100 and 500 connections, W4 at 100 or
what TCP memory allows, W5 at the level nearest 500 with 4 idle TLS connections for each request in
flight at the top level (40,000), bounded by memory and descriptors and rounded down to two
significant digits, and W6 at the level nearest 500. The backend connection bound and waiting queue
are half again the top level, rounded up to a power of two (16,384), nginx's idle keep-alive that
divided by its workers (2,731), its `worker_connections` at least 65,536 and twice a worker's share
of the client, backend and idle connections; the backends' own configs keep their own tuning. nginx
under test keeps `keepalive_requests 1000000000`, since a lower limit cut few-connection h2 and
HTTP/3 runs short.

W6's rates are calibrated from W1's results at the level nearest 500, which run before it: the same
kind of measurement the rates were first chosen from, at no extra run. Each server's ceiling is the least
it answered over HTTP/1.1 and h2; the low rate is half the slowest ceiling, rounded to one
significant digit; the servers are split at the widest gap between consecutive ceilings, and the
high rate is the roundest number between the slower side's most (over any protocol) and the faster
side's least, or 0.9 of the faster side's least when they overlap. From the host's 2026-10-27 W1
results this gives 30,000 (Caddy's 58,010 over h2, halved and rounded) and 200,000 (between Envoy's
113,057 over h2 and fit's 207,144).

On the benchmark host the derived plan keeps the levels, W2 to W6 and the 252 runs, and splits the
CPUs so that the server under test gets 6 of the 16 rather than 4: the load generators keep the 6
threads that drove 10,000 in flight, and the backends keep 4 CPUs, nearly twice the 2.18 they used
at most in the earlier plan. Its bounds show how near the host is to its limits: `somaxconn` allows 10,240 and the load
generators 10,002, while the server's 6 CPUs allow 15,000, the backends 16,000, memory 31,715, TCP
memory 32,768 and the ports 51,609.

## Idle connections

`idleconn` opens `-idle-connections` connections, each making one request first, and holds them
idle:

| Kind | Connection |
| --- | --- |
| `http1` | HTTP/1.1 keep-alive on 8080, after a request for `/idle`, which every server answers 404 |
| `tls` | the same over TLS 1.3 on 8443, with a throwaway ECDSA P-256 certificate |
| `ws` | a WebSocket on 8080 at `/ws`, which the server proxies to the WebSocket backend |

Each kind runs against a freshly started server. The harness reads the server's anonymous memory
before the connections open and after they have sat for `-idle-settle`, and divides the
difference by the number of connections. Anonymous memory is what the server's processes hold,
across every process in the container (nginx's workers included), without the page cache; it is
what RSS measures less the file-backed pages. A WebSocket's cost includes the server's
connection to the backend, since every server here proxies them.

## Results

Every run keeps what it measured, and the report on it, in a folder of its own under
[`results`](results): a plan's `plan-DATE` (or a sweep's `sweep-DATE`) holds one JSON for each
fitbench run, named by its workload and level (`w1-api-500.json`), the plan derived for it
(`plan.txt`, `plan-derived.json`), and the report, `report.md` and `report.zh-CN.md`, with the
tables it cites in `tables.md`. fitbench run alone writes `results/run-<time>/results.json`, which
git ignores. The sync benchmarks (I193) have reports of their own, under `results/sync-DATE`; the
latest is [the 2026-11-11 sync plan (second run)](results/sync-2026-11-11b/report.md). The latest report is
[the 2026-11-06 plan, fit v1.0.0 on fib v1.7.2](results/plan-2026-11-06/report.md). To
reproduce a run, run the harness with the `params` recorded in it, on the benchmark host:

```bash
go run ./bench/cmd/fitbench -servers nginx,caddy,traefik,envoy,gately,fit -out bench/results/run-$(date +%Y%m%d)/results.json
```

The reports' tables are rendered from a run's JSON by `benchreport`: a table for each scenario and
protocol, a row for each server, ranked by requests a second (TPS), then CPU efficiency (requests
per CPU-second), then memory efficiency (requests a second per MiB), each ranked value followed by
its share of the best; and a table of memory per idle connection, lowest first. `-prev` adds each
row's throughput change from an earlier run:

```bash
go run ./bench/cmd/benchreport -in bench/results/RUN/w1-api-500.json -prev bench/results/EARLIER/w1-api-500.json -prev-name EARLIER
```

Throughput counts successful responses only: what the load generator counted as errors (5xx,
timeouts) is left out, and the Errors column gives their number and share. A run with no result
says why: **hung** (the load generator did not finish), **did not start**, or **no responses**.
`-sweep` takes runs made at rising connection counts (`-connections`, `-h2-connections`) and
renders, for each scenario and protocol, a row for each server and a column for each run, ranked by
the most the server answered at any of them:

```bash
go run ./bench/cmd/benchreport -sweep bench/results/sweep-DATE/l1-c16-h8.json,bench/results/sweep-DATE/l2-c64-h16.json
```

### Scores

`-plan DIR`, the folder of the plan's results the file is in, has every table give its weight in the
plan and every row its score; `-scores DIR` renders the servers ranked by their overall score, how
the items are scored, and every item's weight and scores. A plan's report has both
([rule 24](../docs/rules.md#11-load-test-reports)):

```bash
go run ./bench/cmd/benchreport -plan bench/results/plan-DATE -in bench/results/plan-DATE/w1-api-500.json
go run ./bench/cmd/benchreport -scores bench/results/plan-DATE
```

An item is one table, a scenario over a protocol in one results file. A server's score for it, out
of 100, is the weighted sum of its shares of the table's best throughput, CPU efficiency, memory
efficiency and latency (the best's over its own: p99 where it is measured, the mean otherwise),
times the share of its requests that did not fail; a failed run, or a scenario the server cannot
serve, scores 0. Each workload's weight is shared equally by its items, and a server's overall
score is the weighted mean over the items it was run in, with the share of the plan's weight they
hold as its coverage.

| Workload | Weight | TPS | CPU EER | MEM EER | Latency |
| --- | ---: | ---: | ---: | ---: | ---: |
| W0, the raw ceiling | 15% | 50% | 25% | 15% | 10% |
| W1, the API gateway | 25% | 50% | 25% | 15% | 10% |
| W2, the website | 15% | 50% | 25% | 15% | 10% |
| W3, connection churn | 10% | 50% | 25% | 15% | 10% |
| W4, large transfers | 10% | 50% | 25% | 15% | 10% |
| W5, idle and active | 10% | 40% | 20% | 30% | 10% |
| W6, latency at a fixed rate | 15% | 20% | 20% | 10% | 50% |

The API gateway weighs most, being what fit is most used as; W5 counts memory more, for the idle
connections it holds, and W6 the p99 latency, since at a fixed rate every server that keeps up
answers as many.

[`sweep.sh`](sweep.sh) runs the whole sweep on the benchmark host, seven levels from 16 HTTP/1.1
connections (8×32 streams) to 32,768 (8,192×32), as the 2026-10-23 sweep did, into
`results/sweep-DATE`; the proxy runs at levels 1-5 only,
since past them it measures the load generator and the proxy backend rather than the proxies.

A run's JSON holds `host` (CPU, kernel, memory), `versions` and `images` (with digests),
`params`, one entry in `results` per server, scenario and protocol, and one in `idle` per server
and kind.

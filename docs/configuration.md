# Configuration

[English](configuration.md) | [简体中文](configuration.zh-CN.md)

fit reads its config from one file or several, in any of three formats: a **.conf** file, **YAML**
or **JSON**. Each says the same things, field for field: the addresses fit listens on, the routes
that pick what answers each request, the upstreams requests are proxied to, settings for logs,
limits, certificates and the Admin API, and the roles fit runs beside the gateway: the LLM feature's, the
tunnel's and WebRTC's. JSON is what the Admin API takes and returns; the three
formats have exactly the same fields, and any of them can be converted to the others.

| Format | Best for | Reference |
| --- | --- | --- |
| .conf | Configs written by hand: blocks of directives, as nginx and Caddy write theirs, with sites | [.conf reference](reference/fit.md) |
| YAML | Configs written by hand or by tools, with anchors for what repeats | [YAML reference](reference/yaml.md) |
| JSON | What the Admin API takes and returns, and what tools write | [JSON reference](reference/json.md) |

Every field, its type, default and meaning, with examples in all three formats, is in the
[config reference](reference/config.md). [Templates](../templates/README.md) holds a complete
config in each format, every field in it, ready to copy and edit.

## The formats

### .conf

fit's own format: a directive for each field, a block for each object, and `site` to write the
routes of a set of host names together. Files ending in `.conf`.

```fit
upstream api {
	addresses 127.0.0.1:9000
}

# Served over HTTPS, with a certificate obtained for example.com.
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

The syntax, how each type of field is written, sites, and several files: the
[.conf reference](reference/fit.md).

### YAML

fit's config with YAML's syntax: comments, no quotes or braces for most values, and anchors and
aliases for what repeats. Files ending in `.yaml` or `.yml`.

```yaml
# The same site.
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

How YAML maps onto the config, and its pitfalls: the [YAML reference](reference/yaml.md).

### JSON

fit's native format, strictly read: an unknown field, a value of the wrong type or a key written
twice is an error, given with its line and column. `//` and `/* */` comments and a comma after the
last element are allowed. Files ending in `.json`, and any other file named on its own, `fit.json`
by default.

```json
{
  // The same site.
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

More: the [JSON reference](reference/json.md).

## What a config holds

| Part | What it is | Reference |
| --- | --- | --- |
| `listeners` | Addresses and protocols; made by HTTPS by default when left out; each may opt into Multipath TCP where the kernel offers it, off by default | [Listeners](reference/config.md#listeners) |
| `routes` | A match, middleware and a handler for each kind of request | [Routes](reference/config.md#routes) |
| `hosts` | Host names fit serves beyond those its routes match, with the listeners they belong to and a note; HTTPS by default obtains their certificates | [Hosts](reference/config.md#hosts) |
| `certificates` | Certificates from files that every TLS listener serves, in addition to its own, the HTTPS by default ones included; each may be turned off | [Certificates](reference/config.md#certificates) |
| `upstreams` | Servers to proxy to, balanced and health checked | [Upstreams](reference/config.md#upstreams) |
| `services` | TCP and UDP proxying | [Services](reference/config.md#services) |
| handlers | `proxy`, `static`, `respond`, `fastcgi`, `forward_proxy`; `websockify` for a WebSocket bridged to a TCP service, as for noVNC; `whip`, `whep` and `webrtc_proxy` for WebRTC; `httpflv`, `hls`, `stream_whip` and `stream_whep` for streaming; `vod` for a media library; `bt_stream` for a torrent's files while they download, `bt_publish` for the client's published torrents and `bt_tracker` for the tracker's HTTP announces | [Handlers](reference/config.md#handlers) |
| middleware | authentication, rate limits, caching, compression, headers, rewrites and more | [Middleware](reference/config.md#middleware) |
| `log`, `access_log`, `telemetry`, `metrics`, `pprof` | Logs, traces, metrics and runtime profiles | [Log](reference/config.md#log), [Access log](reference/config.md#access-log), [Telemetry](reference/config.md#telemetry), [Metrics](reference/config.md#metrics), [Profiling](reference/config.md#pprof) |
| `limits` | Bounds on connections, headers, bodies and memory | [Limits](reference/config.md#limits) |
| `auto_https`, `acme` | HTTPS by default and certificates | [HTTPS by default](reference/config.md#https-by-default), [ACME](reference/config.md#acme) |
| `cache` | The response cache's defaults for every zone: the most memory a zone keeps (`max_size`), the lifetime of a response that names none (`default_ttl`), and whether a full zone evicts the least recently used responses (`lru`, on by default) | [Cache](reference/config.md#cache), [the cache middleware](reference/config.md#http-middleware-cache) |
| `engine` | fib's event loops, workers and buffers | [Engine](reference/config.md#engine) |
| `admin` | The Admin API; the config kept encrypted in a store (`store`); the console (`console`) and its assistant (`assistant`) | [Admin API](reference/config.md#admin-api), [the console](console.md) |
| `llm` | The LLM feature's hub, node and proxy, which share AI models among machines and serve them to agents | [LLM](reference/config.md#llm), [the LLM feature](llm.md) |
| `tunnel` | The tunnel's hub, node and proxy, which reach services behind NAT | [Tunnel](reference/config.md#tunnel), [the tunnel](tunnel.md) |
| `webrtc` | A TURN server (`turn`), the media port of `whip` and `whep` (`media`), and the relay of `webrtc_proxy` (`proxy`) | [WebRTC](reference/config.md#webrtc), [WebRTC](webrtc.md) |
| `streaming` | The streaming role: a media hub with RTMP, RTSP and SRT listeners and the WebRTC port of `stream_whip` and `stream_whep`; channels of a media library's items, and push targets | [Streaming](reference/config.md#streaming), [streaming](streaming.md), [channels](channels.md) |
| `media_library` | Media libraries: directories of media files catalogued into items, their renditions, audio, subtitles and posters | [Media library](reference/config.md#media-library), [media library](media-library.md) |
| `sync` | The sync role: pipelines that read records from a source and write them to sinks, with a checkpoint saved only once every sink has them; its connectors are modules of `sync.sources`, `sync.sinks`, `sync.transforms` and `sync.codecs`, with built-in transforms `filter`, `route`, `fields`, `key`, `cast`, `mask` and `envelope`, built-in codecs `line`, `json`, `csv`, `raw`, `canal_json`, `debezium` and `ticdc_simple`, files as a source (`file`, tailing globs across rotations) and a sink (`file`, through the log file sink, rotated as a log is), Elasticsearch and OpenSearch as a sink (`elasticsearch`, with `_bulk`, documents by `_id` from the key, 429s waited out) and a source (`elasticsearch`, a snapshot through a point in time, then polled by a cursor field), ClickHouse as a sink (`clickhouse`, inserts with deduplication tokens, updates and deletes as rows of a `ReplacingMergeTree`) and a source (`clickhouse`, a table or query read by its key and then polled by a cursor column), HTTP as a source (`http`, records posted to a route's `sync_ingest` handler, each request answered once every sink has them) and a sink (`http`, batches posted as NDJSON or JSON with an idempotency key), Redis and Valkey as a source (`redis`, streams read with `XREAD` from the last entry IDs read) and a sink (`redis`, stream entries with `XADD`, IDs from the keys for an exact copy, or a key per record with `SET`, `HSET` and `DEL`), S3 and compatibles as a sink (`s3`, each batch as objects of lines named by its first record, gzipped if asked) and a source (`s3`, the objects under a prefix in key order, read as lines and resumed inside an object), MongoDB as a source (`mongo`, a snapshot by `_id`, then the change stream from its resume token) and a sink (`mongo`, unordered bulk upserts and deletes by `_id` from the key), MySQL, MariaDB and TiDB as a sink (`mysql`, upserts and deletes by key in multi-row statements, each source transaction one of the server's), PostgreSQL as a sink (`postgres`, upserts with `INSERT ... ON CONFLICT DO UPDATE` and deletes by key, batched per table, large runs through `COPY`, each batch or each source transaction in one transaction), PostgreSQL as a source (`postgres`, a snapshot in chunks from the slot's exported snapshot, then logical replication from the slot and a publication with `pgoutput`, the LSN confirmed to the slot only once every sink has it), Kafka and Redpanda as a source (`kafka`, every partition read from offsets kept in the checkpoint, no consumer group) and a sink (`kafka`, keyed messages batched and compressed, deletes as tombstones), TiDB as a source (`tidb`, a snapshot at one timestamp, then a TiCDC changefeed's changes from Kafka), MySQL and MariaDB as a source (`mysql`, a snapshot read by key without locks, then the binlog read as a replica from the checkpoint's GTID set or file and offset, a record per row changed and per DDL, a checkpoint at each transaction's end), and WebAssembly plugins (`wasm`) as transforms, codecs, sources and sinks; a pipeline of `mode: "once"` is a batch job, its snapshot read in parallel chunks and resumed by chunk, run again by `job.schedule` or on its own by `fit sync run` | [Sync](reference/config.md#sync), [sync](sync.md), [decision 036](decisions/036-sync.md) |
| `bittorrent` | The BitTorrent client role, `bittorrent.client`: downloading and seeding on fit's engine, one port for TCP and UDP, its torrents and resume data kept in files under `data_dir` so that a restart does not hash again; limits and access change in place; categories, a queue, disk checks, `alt_speed` schedules, a `watch_dir`, and `publish` entries seeding a directory's files as hybrid torrents with fit's static files as web seeds. The tracker role, `bittorrent.tracker`: HTTP announces and scrapes through the `bt_tracker` handler, UDP on its own `listen`, a bounded store in memory, private with `media_auth` passkeys, an allow-list of info hashes from the config and watched files. Checked against libtorrent and anacrolix | [BitTorrent](reference/config.md#bittorrent), [BitTorrent](bittorrent.md), [decision 037](decisions/037-bittorrent.md) |
| `providers` | Docker, Consul, etcd and Kubernetes | [Providers](reference/config.md#providers) |
| `schema_version` | The version of the config, 1; optional | [Compatibility](compatibility.md#the-schemas-version) |

## Several files and directories

A config may be split across files, in any of the formats, and directories of them, each given
with `-c`:

```bash
fit run -c /etc/fit/base.conf -c /etc/fit/sites
```

A directory stands for its `.conf`, `.yaml`, `.yml` and `.json` files, in its subdirectories too,
in lexical order, those whose names begin with a `.` left out. The lists at the top of the config,
`listeners`, `routes`, `upstreams`, `services` and `providers`, are joined in the files' order;
any other field is given in one file only. An error names its file. The details:
[several files and directories](reference/fit.md#several-files-and-directories). A `.conf`
file may also name files itself: `import` merges whole config files, as `-c` does, and
`include` reads a file's directives in its place, in any block
([import and include](reference/fit.md#import-and-include)). A whole
template as a directory, with a file for each kind (the runtime, listeners, certificates,
observability, layer 4 services, providers) and one for each site, is in
[the config templates](../templates/README.md#as-a-directory); `fit schema -template fit -dir <dir>`
writes one.

## Running, checking and converting

The format is told from each file's name; the commands are the same for all three:

```bash
fit run -c fit.conf
```

```bash
fit validate -c fit.yaml -c conf.d
```

`fit validate` loads the config as `fit run` would and checks every module's params, printing each
error with its file, line and column, in the file as written, whatever its format. `fit adapt`
converts between the formats, merging several files into one:

| From | To | Command |
| --- | --- | --- |
| JSON or YAML | .conf | `fit adapt -c fit.json -to fit -o fit.conf` |
| .conf or YAML | JSON | `fit adapt -c fit.conf -o fit.json` |
| .conf or JSON | YAML | `fit adapt -c fit.conf -to yaml -o fit.yaml` |
| a directory | one file | `fit adapt -c conf.d -to fit -o fit.conf` |

`fit schema` prints the config's JSON Schema, for editors to complete and check JSON and YAML as
they are written; `fit schema -template fit` prints the .conf template. `fit hash-password` asks for a
password twice, masked, from a terminal (or reads it from standard input) and prints its bcrypt hash, for `basic_auth`'s users, the
console's and `media_auth`'s. `fit media-token -c fit.conf -policy live -publish 'live/*' -play '*' -ttl 1h -subject obs`
prints a token signed with a [`media_auth`](reference/config.md#media-auth) policy's `secret`, for a WHIP or WHEP client to send as its
bearer token; a running fit with the same secret takes it until it expires. `fit token create -c fit.conf
-role tunnel.hub -name lab -ttl 90d` asks a running fit, through its Admin API, for a link token its
[tunnel hub](tunnel.md#tokens) or [LLM role](llm.md#tokens) issues, and prints it, once; `fit token
list`, `expiry` and `revoke` list the tokens with their last use, change one's expiry and revoke one.

`fit sync run -c fit.conf --once copy-orders` runs one [sync](reference/config.md#sync) pipeline on its
own, without serving the config's listeners or anything else, as a cron job or a script would, and exits
when it ends: `--once` runs it as a batch job even when its `mode` is `stream`, its source's snapshot
read in chunks where the source splits one. A job that finished before starts anew, one interrupted goes
on from its checkpoint, and its `job.schedule` is not waited for. It prints the job's records read,
written and failed, and exits 0 when every record was written, 3 when records failed (`on_error`
`skip` or `dead_letter`), with their count, and 1 when the pipeline stopped or the job was interrupted.
`fit sync status -c fit.conf` asks a running fit, through its Admin API, for its pipelines' state,
checkpoints, counts, throughput and lag; `fit sync pause` and `resume` hold and release a pipeline's
source, `snapshot` reads it again from the start, `checkpoint` shows, sets (`-set`) or resets
(`-reset`) its checkpoint, a change that would skip or replay records only with `-confirm`, `test`
tests its connectors' connections, and `dry-run` prints its first records as its transforms leave
them, writing nothing.

## One address, one server

fib's engines listen with SO_REUSEPORT, so that each of their event loops accepts connections on a
socket of its own; the kernel would then let a second server of the same user listen on the same
address without an error, and split the connections between the two. fit does not let that happen:

- **In the config.** Loading a config, with `fit validate`, `fit run`, a reload, the Admin API or a
  role's pages, refuses two parts of it that listen on one address and transport, and the error
  names both: two listeners; a listener and the Admin API or `admin.console`; a role's pages,
  links listener or API (`llm`); a tunnel hub's listeners and `console_socket`, a tunnel proxy's
  forwards and web proxies; streaming's RTMP, RTSP, SRT and WebRTC ports; the TURN server's
  `listen`, `listen_tcp` and `listen_tls`, `webrtc.media` and `webrtc.proxy`. `:8080`,
  `0.0.0.0:8080` and `[::]:8080` are one address, every address, which takes in `127.0.0.1:8080`
  as well; `localhost` is `127.0.0.1`. A TCP port and a UDP port of the same number do not clash,
  so HTTP and HTTP/3 share one, and port 0, which the kernel picks, never clashes.

  ```text
  tunnel.proxy.web_proxies[0].listen: listener "web" listens on TCP :8080 already, the same address as 0.0.0.0:8080; two servers on one address would share its connections, so give one of them another port
  ```

- **When it binds.** Each listener and role checks, just before it binds, that no other socket
  holds its address, with a plain bind that a socket already there refuses: another process's, or
  one a role's pages moved there since. It fails with `TCP 127.0.0.1:8080 is taken: another
  process, or another part of fit, listens there`, and the rest of the config runs, as for any
  address that cannot be bound.

## Who may connect

`access` holds allow lists (whitelists) and deny lists (blacklists) of client addresses: IP
addresses and CIDR prefixes, inline or in files. The top-level one is global; a listener, route,
service and every role (`admin`, `admin.console`, `streaming`, `webrtc.*`, `tunnel.*`, `llm.*`)
may set its own, which decides first. A list's `deny` refuses, its `allow` serves, and an `allow`
with entries refuses what it does not hold; a list that says none of these leaves the address to
the next one out, so a route can open what the global list closes, or close what it opens:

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

Refused connections are closed as they are accepted wherever fit can decide then, before anything
is read; otherwise a refused HTTP request gets `403`. The [reference](reference/config.md#access)
has the details.

## Changing a running config

`fit run` applies its config files again on SIGHUP, or with `-watch` each time one changes, or a
directory's files are added or taken out, whatever their format. A config that fails to load or
compile is refused, and the running one stays. The [Admin API](reference/config.md#admin-api)
reads and replaces the running config as JSON, by whole config or by JSON pointer, with versions
to roll back to. Any change sent with `?dry_run=1` is checked through the whole path an apply takes,
loaded, compiled and its new listeners' addresses tried, and answered as the apply would be, with
nothing applied; `GET /node` says who this fit is (its node ID, versions, running config and the
API's capabilities) and `GET /schema` the JSON Schema of the configs it takes, for a fit that
manages others ([decision 033](decisions/033-cluster-management.md)).

With `admin.store`, the config is kept encrypted in a file of its own, the store, and fit runs from
it: the files fit is started with give `admin`, and the rest of what they hold is only the store's
first content, used when the store does not exist yet. Every config applied, through the Admin API,
the console or a role's pages, is written to the store; SIGHUP reads the store again, and `-watch`
is refused. `fit store export -c fit.conf` prints what the store holds, as JSON, and
`fit store import -c fit.conf new.json` checks a config and seals it as the store, replacing it.
`admin.console` serves web pages behind logins from which every part of the config but `admin` is
changed. [The console](console.md) has the details.

## Coming from another server

`fit adapt` converts an nginx config or a Caddyfile to fit's config, listing what it leaves out,
to start from: `fit adapt -from nginx -c nginx.conf -to fit -o fit.conf`. The guides for
[nginx](migrating-from-nginx.md), [Caddy](migrating-from-caddy.md) and
[Traefik](migrating-from-traefik.md) show the same setup in each server and in fit, and how their
parts map onto fit's.

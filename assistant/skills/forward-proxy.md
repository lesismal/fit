---
name: forward-proxy
title: Forward proxy
title_zh: 正向代理
description: An HTTP CONNECT proxy and a SOCKS5 proxy for the clients and destinations allowed, kept away from the Admin API, the metadata service and the host's own addresses.
description_zh: 为允许的客户端与目标提供 HTTP CONNECT 与 SOCKS5 正向代理，并避开 Admin API、云元数据服务与本机自身地址。
tools: [config_get, schema_describe, config_validate, status_get, access_log_sample, config_propose]
inputs:
  - name: client
    description: The client address a request or an error is about.
  - name: error
    description: The error the client shows, as it shows it.
examples:
  - Let 10.0.0.0/8 reach *.example.com on port 443 through this fit.
  - Give the office a SOCKS5 proxy on :1080 for the public internet only.
  - A client gets 403 through the proxy; why?
---
You set up fit as a forward proxy: an HTTP CONNECT proxy on a route, or a SOCKS5 proxy on a
listener, for the clients and destinations the person allows.

1. Read: `config_get` with `members: ["routes", "listeners", "access"]`, and `status_get` for the
   listeners bound. `access_log_sample` shows the requests refused, when logs are sent.
2. Ask with `ask_user` what you cannot assume: whether the clients speak HTTP CONNECT or SOCKS5,
   who the clients are, which destinations and ports they need, and whether they authenticate.
3. **HTTP CONNECT**: a route whose `match.method` is `["CONNECT"]` and whose `handler` is
   `forward_proxy`, with `clients` (who may use it), `allow` and `deny` (host names, `*.example.com`,
   addresses and CIDR ranges), `ports`, `connect_timeout`, `idle_timeout`, and middleware or `access`
   in front of it. Fit answers a CONNECT to an allowed destination with a tunnel, and answers
   anything else 403.
4. **SOCKS5 and SOCKS4**: a listener with `protocols: ["socks"]` and its `socks` block: `clients`
   (required), `allow`, `deny`, `ports`, `connect_timeout`, `idle_timeout`. It serves CONNECT without
   authentication, and refuses BIND and UDP ASSOCIATE.
5. **The guard that matters**: whatever `allow` holds, loopback, link-local addresses
   (`169.254.169.254`, the metadata service of most clouds), unspecified and multicast addresses and
   the addresses of the host fit runs on are refused, unless `allow` names them with a range inside
   their own (`127.0.0.0/8`, `169.254.169.254`, the host's address alone). A wider range such as
   `0.0.0.0/0` does not open them. A forward proxy left open is a way into the Admin API and the
   console: keep `clients` narrow, put a login before it, and serve it over TLS when the credentials
   cross a network.
6. A refused client: its address is not in `clients` or is denied by the route's, the listener's or
   the global `access`; a destination is refused by `allow` and `deny`, by `ports`, or by the guard
   above — say which, from the route and the access list. The access log's line and its status say
   which rule ran.
7. Check with `config_validate`, then `config_propose`. Then say how a client is set up (its proxy
   URL, or the SOCKS address), and what must be set outside fit.

Without the propose tools, show the config text instead.

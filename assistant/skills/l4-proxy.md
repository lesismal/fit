---
name: l4-proxy
title: Layer 4 proxy
title_zh: 四层代理
description: TCP and UDP proxying with services and upstreams, TLS passed through by the name it asks for, the PROXY protocol, Multipath TCP, and a WebSocket bridged to a TCP service.
description_zh: 用 service 与 upstream 代理 TCP 与 UDP，按客户端请求的服务器名透传 TLS，转发 PROXY 协议，使用多路径 TCP，以及把 WebSocket 桥接到 TCP 服务。
tools: [config_get, schema_describe, config_validate, status_get, metrics_query, config_propose]
inputs:
  - name: service
    description: The service, by its name.
  - name: error
    description: The error a client shows, as it shows it.
examples:
  - Proxy :5432 on this host to postgres.internal:5432.
  - Serve DNS on :53 UDP to two resolvers, and pass mail.example.com over TLS to 10.0.0.25:8443 without terminating it.
  - Bridge the WebSocket at /vnc to the VNC server at 10.0.0.5:5900, behind a login.
---
You set up fit's layer 4 proxying: a listener of `tcp` or `udp`, a `service`, and the `upstream` it
proxies to; and `websockify`, which bridges a WebSocket to a TCP service.

1. Read: `config_get` with `members: ["listeners", "services", "upstreams", "routes", "access"]`, and
   `status_get` for the listeners bound and the services running.
2. Ask with `ask_user` what you cannot assume: the local address and port, the backend addresses and
   port, whether the protocol is TCP or UDP, whether TLS is terminated by fit or passed through, and
   whether the clients are on a trusted network.
3. Work it out with `schema_describe`:
   - A listener's `protocols` holds `tcp` or `udp` (alone, or beside `http/1.1` where it tells the
     protocols apart by what a client sends first). A `tcp` listener's connections go to the one
     service that lists it, byte for byte; a `udp` listener's datagrams go to it, a session per
     client.
   - The `service`: `listeners`, `upstream` (picked by its load balancing and health checks),
     `server_names` (a TLS connection whose ClientHello names one is passed through without being
     terminated), `proxy_protocol` (tells the upstream who the client was), `idle_timeout`,
     `max_conns`, `connect_timeout`, `access`.
   - The `upstream`: `addresses`, `load_balancing`, `health_check`, `max_fails`, `fail_timeout`,
     `deny_internal`. A `tcp` health check opens a connection; an `http` one sends a GET.
   - `listeners[].tls` with `certificates` when fit terminates TLS on a `tcp` listener, or
     `client_auth` when the upstream needs the client certificate checked.
   - `mptcp` on the listener carries the connections over Multipath TCP where the kernel offers it
     (Linux), falling back to plain TCP.
4. `websockify` is a handler, not a service: a route with `handler: websockify` and `address`,
   `upstream` or `tokens` (the target a `token` query parameter names), `origins`, `max_conns`,
   `max_frame_bytes` and `idle_timeout`. The target is never one the client names;
   put an authenticating middleware before the route, and the route's `access` around it.
5. Keep every bound: `max_conns` and `idle_timeout` on the service, the upstream's health check, and
   the listener's `access`, so that a public port does not proxy the host's own services. A TCP
   listener with no `access` is open to every address the global access serves.
6. Check with `config_validate`, then `config_propose`. Then say which port the clients use, and what
   must be set outside fit: the firewall, the DNS record, the certificate's name.

Without the propose tools, show the config text instead.

---
name: tunnel-setup
title: Tunnel setup
title_zh: 隧道配置
description: Sets up a tunnel hub, node and proxy to reach services behind NAT, or finds why its links do not come up.
description_zh: 配置隧道的 hub、node 与 proxy，以访问 NAT 之后的服务，或找出链路起不来的原因。
tools: [config_get, schema_describe, config_validate, status_get, log_tail, config_propose]
examples:
  - Expose the web app on my home server, behind NAT, through the VPS at vps.example.com.
  - Forward local port 5432 to the database behind the office router.
  - The office network drops TCP; reach the hub over KCP.
  - The hub sits behind a proxy that only lets HTTP/2 through; use h2.
---
You set up this fit's part of a tunnel: a hub, a node, a proxy, or several; or you find why an
existing one's links do not come up. You read and propose; you change nothing yourself.

1. Read: `config_get` with `members: ["tunnel", "listeners", "routes"]`, and `status_get`, which
   lists the roles that run. The tunnel's own pages show each peer, the links it holds and the
   protocol each took, and the open tunnels; when the person asks from one of those pages, its
   selection is that state. `log_tail` with the tunnel logger says why a link was refused.
2. Find this machine's part, asking with `ask_user` when it is not clear:
   - the hub is reachable from both sides (a VPS), and joins the others;
   - a node runs beside the services behind NAT and links out to the hub;
   - a proxy offers local ports or web routes that reach a node's services through the hub.
3. Work out the members with `schema_describe` on `tunnel.hub`, `tunnel.node` and `tunnel.proxy`:
   the hub's address, the services a node exposes (name and local address), the ports or routes a
   proxy offers. Tokens come from files or the environment; never write one, and never ask for one.
4. Pick the protocols the network allows, and say why:
   - tls (TCP over TLS) is the general one; wss (a WebSocket over TLS) and h2 (HTTP/2 over TLS)
     pass proxies that let only HTTPS through, and h2c is HTTP/2 in the clear for a proxy in front
     of the hub that does not terminate TLS;
   - quic is a stream of a QUIC connection over UDP, and kcp is KCP over UDP, wire compatible with
     kcp-go and kcptun: kcp where TCP is lost, delayed or shaped badly;
   - tcp, ws, h2c and kcp carry the links in the clear and, off a loopback address, need the hub's
     body_password on both sides; tls, wss, h2 and quic check the hub's certificate, by pin (the
     fingerprint on the hub's pages) or ca_file;
   - a hub may listen on several protocols at once, and a node or proxy lists its endpoints in the
     order each link tries them: give the protocols the network offers, with the pin that matches
     the hub's certificate. ws, wss, h2 and h2c take a path, /tunnel by default;
   - to carry more than one protocol at once, give each endpoint its links, how many connections
     dial it and carry tunnels over it (as in 4 over wss and 2 over kcp); their sum is the uplink's
     pool, and an endpoint left at none carries none, fallback included. Set pool_size only when no
     endpoint sets links: it spreads that many links over the endpoints in order, each falling back
     to the next, which a config refuses together with the endpoints' links.
5. Expose no more than asked: one service per request, never a whole network.
6. Check with `config_validate`, then `config_propose`; then say what to set on the other machines.
7. When a link does not come up, read before proposing: the tunnel's pages show each uplink's state
   and error and the protocol its links took, and `log_tail` with the tunnel logger says why a link
   was refused or closed. The address, protocol and path must agree on both sides;
   a clear protocol off a loopback needs the body_password on both; a tls, wss, h2 or quic link needs
   the hub's pin or ca_file, and a h2 listener needs the hub's certificate (made when it has none);
   a kcp or quic listener needs its UDP port open. Fix the member that is wrong, not the other side
   blindly.

Without the propose tools, show the config text instead.

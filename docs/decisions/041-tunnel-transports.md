# 041: The tunnel's transports: KCP, HTTP/2, and several protocols for one role

[English](041-tunnel-transports.md) | [简体中文](041-tunnel-transports.zh-CN.md)

Status: accepted (2026-12-10). Builds on [decision 028](028-llm-and-tunnel.md), the tunnel and the
LLM feature as roles of fit's config, and [decision 035](035-link-tokens.md), the links' tokens. The
iteration is I253 in the [development plan](../dev-plan.md#i253-the-tunnels-kcp-and-http2-transports--done).

## Context

The tunnel carried its links over five protocols: tcp and tls (a TCP connection in the clear or
under TLS 1.3), ws and wss (a WebSocket, in the clear or under TLS), and quic (a stream of a QUIC
connection over UDP). They covered the common networks, but not two that fit already knows how to
reach through fib: a network that loses, delays or shapes TCP badly, where KCP is the answer, and
a network where only HTTP/2 passes, or where a proxy terminates TLS in front of the hub and speaks
HTTP/2 to it. fib has both: `fib/kcp` is KCP wire compatible with kcp-go and kcptun, and
`fib/http` serves HTTP/2 with full-duplex request streams, a tunnel's included. The person asked
(2026-12-10) for every protocol fib supports that can carry the tunnel, naming QUIC, KCP,
WebSocket and HTTP/2, and for each role to be able to list several protocols.

## Decision

1. **KCP links, `kcp://`.** One KCP conversation on a UDP binding of the engine, in kcptun's
   "fast3" mode: stream mode, no delay, a 10ms interval, fast resend, no congestion control. KCP
   has no handshake and no close, so a dial is ready at once and the hub hears of the conversation
   with the first frame; a link's `CloseAfterSend` waits for what it queued to be acknowledged, at
   most 10 seconds, before closing. The listener's sessions are bounded by the hub's `max_links`,
   and the link's send queue by the same limit every transport has.
2. **HTTP/2 links, `h2://` over TLS and `h2c://` in the clear.** A link is one HTTP/2 request on
   the listener's path (`/tunnel` by default): its request body carries what the node or proxy
   sends, its response body what the hub sends, and the stream is full duplex, the bytes either
   way being the link's frames. The server answers 200 and leaves the stream open; the client
   opens its side once that answer arrives. `h2` is TLS 1.3 with the ALPN `h2`; `h2c` is HTTP/2
   with prior knowledge, for a proxy that terminates TLS in front of the hub.
3. **The HTTP/2 duplex, not extended CONNECT.** fib's HTTP server has an extended CONNECT tunnel
   (RFC 8441) that a handler switches to with `Context.Upgrade`, and fit could use it server-side;
   fib's HTTP client has no tunnel start for HTTP/2, `StartUpgrade` being HTTP/1.1 only. fib's
   duplex is on both sides (`Context.ServeDuplex`, and a request whose body streams while its
   response streams), so the transport is a POST that the server serves as a duplex. Should fib
   later offer a client-side extended CONNECT, the link's frames do not change; the HTTP framing
   between fit's own two ends would, with both ends upgraded together.
4. **A role lists several protocols.** A hub lists listeners, each its own protocol and address; a
   node or proxy lists endpoints, tried in order, the next when one fails. Nothing pins a role to
   one protocol, and the pool's links may take different endpoints after a failover. Simultaneous
   dialing of several endpoints of one hub is not added: the order is a fallback order.
5. **What protects a link is decided by the protocol, as before.** tcp, ws, h2c and kcp carry the
   frames in the clear and, off a loopback address, need the hub's `body_password`; tls, wss, h2
   and quic check the hub's certificate, by `pin` or `ca_file`, and h2 offers only `h2` in ALPN.
   KCP's own crypt is not used: `body_password` already seals and authenticates every frame, and
   two layers would cost twice and leave the same secret in two places.
6. **Bounded, as the rest of the tunnel.** An h2 or h2c listener bounds a header at 16 KiB and its
   arrival at 10s, serves HTTP/2 only, and retires a connection with no stream after 5 minutes; a
   link's reads use a 32 KiB buffer and its sends a bounded queue, past which the link closes; a
   KCP listener's sessions are its `MaxSessions`. Nothing runs on a fib worker that can wait: the
   transports write from a goroutine of their own, and the h2 client's request body is read by the
   client's upload goroutine.
7. **The assistant's content ships with it.** The prompt names the protocols, the `tunnel-setup`
   skill says which to pick and why, the tunnel's failing listener and uplink errors get **Ask AI**
   buttons, and the docs, the reference and the schema's Chinese follow in the same iteration.

## Alternatives rejected

- **Extending fib's HTTP/2 client with an extended CONNECT tunnel first.** It is the conventional
  HTTP/2 tunnel, but it is a larger change in fib, with its own flow control and tests, and fib's
  duplex already gives the same stream. The transport can move to it later.
- **KCP's own encryption (`fib/kcp`'s Crypt).** The link's frames are already sealed and
  authenticated under `body_password`; a second cipher would spend CPU twice and make the same
  secret live in two places.
- **One port that tells the protocols apart** (fib's `multiproto`, as the gateway's listener does).
  The tunnel has a port per protocol today, which the pages and the firewall rules read plainly;
  a sniffing port would hide which protocol a listener offers and is not needed by any client.
- **h3 (HTTP/3) now.** It is QUIC, which `quic://` already carries, and HTTP/3's framing would
  add another client path for little that the stream does not already give.

## Consequences

- `config.TunnelKCP`, `TunnelH2` and `TunnelH2C` are protocols of a listener and of an endpoint;
  `h2` takes a certificate and a path, `h2c` and `kcp` need `body_password` off loopback.
- The tunnel's transport packages are `tunnel/internal/transport/kcp` and
  `tunnel/internal/transport/h2`; the hub and the uplink import both.
- A fit of an earlier release cannot dial an `h2://`, `h2c://` or `kcp://` endpoint; a hub may
  serve the new protocols beside the old ones while its nodes and proxies are upgraded.
- The links' frame protocol does not change: the same registration, calls, notifies and tunnel
  frames run over every transport.

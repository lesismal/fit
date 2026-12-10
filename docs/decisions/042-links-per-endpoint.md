# 042: Links per endpoint, a count for each protocol

[English](042-links-per-endpoint.md) | [简体中文](042-links-per-endpoint.zh-CN.md)

Status: accepted (2026-12-10). Builds on [decision 041](041-tunnel-transports.md), the tunnel's KCP
and HTTP/2 transports, and [decision 028](028-llm-and-tunnel.md), the tunnel as roles of fit's
config. The iteration is I255 in the [development plan](../dev-plan.md#i255-links-per-endpoint-a-count-for-each-protocol--done).

## Context

A hub lists a listener per protocol, so the protocols a hub serves are chosen one by one. A node or
a proxy, though, had one pool: `pool_size` links, every one of them dialing the first endpoint that
answers, so the whole pool took one protocol and the other endpoints were only a fallback order.
The person asked (2026-12-10) for each role's protocols to be chosen, and for a node and a proxy to
say how many connections each protocol carries to the hub: a protocol for each link count, as in 4
over wss and 2 over kcp.

## Decision

1. **A count on the endpoint: `links`.** A tunnel endpoint takes `links`, how many of the uplink's
   links dial it. The uplink makes one link per count, so the protocols its endpoints carry are the
   protocols it supports, and each has its own number of connections. At most 100 together.
2. **Pool size or the endpoints' links, not both.** When any endpoint sets `links`, the pool is
   their sum and `pool_size` is not set; the config refuses both (the field's presence, not its
   default, is what counts). When no endpoint sets it, `pool_size` links are made and each tries
   the endpoints in order, as before, so old configs are unchanged.
3. **An endpoint without links carries none.** In the per-endpoint mode an endpoint left at zero is
   not dialed at all, fallback included: the counts are the protocols the uplink supports, and a
   protocol left out must not quietly take links. A config whose only endpoints with links are
   disabled is refused.
4. **Each link prefers its endpoint, and falls back among the carriers.** A link dials the endpoint
   whose count made it first; when that does not answer, it tries the other endpoints that carry
   links, in the uplink's order. When its own endpoint answers again, the link returns there on
   its next dial, so a protocol that was down resumes its count rather than keeping the links the
   fallback gave it.
5. **The pages say the count, set and now.** The hub editor of a node or proxy has a Links column,
   one number per endpoint, and a total; the pool size field is used only when no endpoint sets
   links, and the page says so. A hub's card on those pages shows each endpoint's protocol, its
   links and how many are registered now, next to the protocols the links actually took.
6. **Nothing of the wire changes.** The link frames, registration and tunnels are as they were; only
   how many dials go to which address changes. An older fit cannot read a config with `links`
   (its decoder refuses unknown fields), so configs and binaries are upgraded together, as before.

## Alternatives rejected

- **One more field on the uplink, a map of protocol to count.** It would duplicate the endpoints
  (an endpoint already names its protocol) and would leave two places to say where a link dials.
- **Round-robin over the endpoints from `pool_size`.** It would give the protocols a share but not
  a number, and a protocol's count would drift with the order and with failures.
- **`links` on the endpoint as a weight rather than a count.** A weight only says how to divide
  `pool_size`, and the person asked for the number of connections per protocol, which a count says
  exactly.

## Consequences

- `config.TunnelEndpoint.Links`; `TunnelUplink.PerEndpoint` and `PoolTotal`; validation of the sum,
  the mix with `pool_size` and the disabled carriers.
- `uplink.Assignments` and `dialOrder`: one preferred endpoint per link, fallback among the
  endpoints that carry links; `Status` gains each endpoint's `links` and `conns`, and its
  `pool_size` is the sum.
- The pages: the Links column and total in the hub editor, and the endpoints' counts on the hub
  cards; the assistant's prompt and `tunnel-setup` skill, and the docs in both languages.

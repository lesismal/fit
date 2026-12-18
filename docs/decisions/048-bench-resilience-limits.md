# 048: Limits that make the bench pass the resilience box

[English](048-bench-resilience-limits.md) | [简体中文](048-bench-resilience-limits.zh-CN.md)

Status: accepted (2026-12-18).

## Context

The first resilience round on the 5090 (2026-12-17) left 50 OOM kills and
four startup errors, mostly from headers, bodies, slow responses and the 300
KiB vendor asset at 32,768 connections in a 4 GiB box. The user asked for
each framework's bench configuration to be adjusted, fixing those failures
while keeping the throughput round's performance. The run also showed that
the first report's h2c results were invalid: the host's 8081 is held by
`strata.py serve`, the configs were moved to 18081, but the fitbench binary
still attacked 8081. Rebuilding it with the same remap exposed real h2c
failures too.

## Decision

1. **Keep the throughput configs' common limits and add only bounds the
   throughput scenarios do not reach.** nginx gets smaller header buffers,
   `max_ranges 8`, `lingering_close off`, smaller proxy/output buffers and
   h2c 32 streams with a 1 s `send_timeout`. Caddy gets a 2 KiB header cap,
   a 16 MiB body cap, 2 s deadlines only on `/proxy/upload` and
   `/proxy/vendor.js`, h2c server timeouts, and `GOMEMLIMIT=2GiB`. Traefik
   gets `maxHeaderBytes 2048`, h2c 32 streams and 2 s timeouts, and
   `GOMEMLIMIT=2GiB`. Envoy gets 16 KiB per-connection buffers and a 4 KiB
   request-header cap. Gately gets `GOMEMLIMIT=2GiB` (its config has no header
   or body bound). fit gets `max_header_bytes 8KiB` and `GOMEMLIMIT=2GiB`.

2. **Use the attack's real endpoints.** fitbench writes a 300 KiB
   `vendor.js` into the www volume. nginx, Caddy and fit serve
   `/proxy/vendor.js` from their static handler, as HttpArena serves
   `/static/vendor.js`; Traefik, Envoy and Gately proxy that path to the sink.
   `pipelining-flood` uses `/fixed` on servers that have it and `/proxy` on
   the others. `/proxy/large` remains the 1 MiB throughput download.

3. **Tune the h2c limits separately.** nginx's h2c server has 32 streams and
   `send_timeout 1s`; Caddy and Traefik have 2 s h2c server timeouts, and
   Traefik also caps h2c at 32 streams. The TLS and WebSocket paths keep their
   previous limits, so the throughput rounds and long-lived WebSockets are
   not shortened.

4. **Measure the normal round after tuning.** A default run after the limits
   is within about 5% of the previous 5090 round: nginx, Caddy, Traefik and
   fit are within about 2–3%; Caddy's fixed-h2c case is about 3.4% lower and
   Envoy's proxy-h2 is about 4.7% lower. The result is in
   `bench/results/run-20261218-tuned/`.

## Corrected results

The corrected all-attack run is in
`bench/results/resilience-final/report.md`: nginx 36/36, Caddy 32.5/36,
Traefik 27/36, Envoy 30/36, Gately 19.5/28, fit 36/36 (after decision 049). The earlier
2026-12-17/164003 directory is marked superseded because its h2c results hit
the host service, not the servers.

## What remains

The framework configs do not cover every h2c control-frame flood or stalled
stream; Caddy/Traefik settings and ping frames, Envoy rapid-reset and
window-stall, and the slow-read/large-upload/range-bomb targets on Traefik and
Envoy and the header/slow/range targets on Gately still OOM or hang. Gately
has no header or body limit setting; Traefik and Envoy have no safe per-route
response deadline that leaves WebSocket alone. fit's own failures were later
fixed by decision 049: it passes all 36 scored attacks. Lowering the attack's
connection count or raising `RES_MEM` would hide these rather than fix them,
so the suite keeps the HttpArena box and reports them.

## Consequences

The bench's throughput round stays comparable, while the resilience run now
exposes the remaining framework limits instead of the configs' unbounded
buffers. The limits live in the server configs (and the Go servers'
`GOMEMLIMIT` in `servers.go`), not in the attack client.

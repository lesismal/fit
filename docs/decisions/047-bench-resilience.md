# 047: Resilience attacks in the bench, adapted from HttpArena

[English](047-bench-resilience.md) | [简体中文](047-bench-resilience.zh-CN.md)

Status: accepted (2026-12-18).

## Context

fit's bench compares servers on throughput and idle memory, but none of the
servers is tested against the adversarial requests that exhaust a proxy's
memory, CPU, connections or descriptors. HttpArena has a resilience suite for
this: 43 attacks over HTTP/1.1, HTTP/2, WebSocket and TLS, each run against a
fresh memory- and CPU-capped container, with verdicts read from the
container's OOM state, a per-second liveness probe, peak memory and recovery.
Its Go attack client is dependency-free and MIT-licensed. The bench's servers
are proxies and serve `/proxy`, `/proxy/upload`, `/proxy/large` and `/ws`, not
HttpArena's `/baseline11`, `/echo`, `/json/N` and `/parse`.

## Decision

1. **A `fitbench resilience` subcommand runs the attacks against the bench's
   servers.** It ports the 42 attacks of HttpArena's Go client; `dheat` is not
   included because it needs a TLS client that can offer finite-field DHE,
   which Go's `crypto/tls` cannot. Each attack starts a fresh server container
   with `--memory 4g --memory-swap 4g`, on one physical core and its SMT
   sibling; the backends get another core and the attack client the rest. The
   `abort-storm` and `fd-exhaustion` attacks also cut the server's open-file
   limit to 4096, and `abort-storm` runs under Docker's init.

2. **The bench routes stand in for HttpArena's endpoints.** `/proxy` is the
   liveness and GET route, `/proxy/upload` the body sink, and `/proxy/vendor.js`
   the 300 KiB asset the slow-read, range-bomb, window-stall and abort-storm
   attacks use; `/proxy/large` stays the 1 MiB response of the throughput
   download. nginx, Caddy and fit serve the vendor asset from their static
   handler after fitbench writes it into the www volume; Traefik, Envoy and
   Gately proxy it to the sink. `pipelining-flood` uses `/fixed` where the
   server has it and `/proxy` otherwise. `/ws` is the WebSocket route, and
   `/parse` returns 404 from the `idleconn -serve-sink` backend, so the
   parser-differential attacks report `no-endpoint` and are not scored.
   Servers without h2c skip the h2c attacks.

3. **The attack client is adapted from HttpArena under its MIT licence.**
   `bench/cmd/resilienceattacker` keeps the licence and attribution. The box
   and sizes keep HttpArena's `RES_*` environment names and defaults, and the
   results keep its verdicts and scoring: `survived` 1, `degraded` ½,
   `hung`/`crashed`/`oom-killed`/`error` 0; `no-endpoint` and `skipped` are not
   counted. A run writes its JSON under `bench/results/resilience-<time>/`.

## Alternatives rejected

- **Write the attacks from scratch.** HttpArena's client is the reference for
  the attack wire formats and the verdict rules; porting it keeps the two
  comparable.
- **Depend on an HttpArena checkout at run time.** The bench must be
  self-contained. The attack client and its licence are copied into the
  repository instead.
- **Use HttpArena's Python client as well.** The Go client covers all 42
  attacks the bench needs and keeps the host free of a Python dependency;
  `dheat` is the one Python-only attack.
- **Run the static-file range attack against each server's own static handler.**
  Traefik, Envoy and Gately serve no files here; the shared large response
  through the sink keeps the attack comparable across the six servers, though
  it measures the range path through a proxy rather than a file server.

## Consequences

- `fitbench resilience` is a separate, destructive mode; the throughput plan
  and `benchreport` are unchanged.
- `idleconn` gains `-serve-sink` for the resilience backend.
- The attack client adds the MIT licence to `bench/cmd/resilienceattacker`; the
  bench README (both languages) documents the mode, its endpoints and its
  `RES_*` knobs.
- The resilience results are a separate JSON and not part of the throughput
  scores; a feature task does not run them on the benchmark host.

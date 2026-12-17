# fitbench on gpu51 (RTX 5090), 2026-12-17

The default fitbench round on the benchmark host `gpu51`: servers nginx, Caddy,
Traefik, Envoy, Gately and fit; scenarios `fixed`, `static` and `proxy`;
protocols `http/1.1`, `h2c`, `h2` and `h3`; idle connections `http1`, `tls`
and `ws`. Each run was 30s after a 5s warm-up, with 256 HTTP/1.1 connections,
64 h2 connections of 32 streams and 10,000 idle connections, over host
networking.

Host: gpu51, a Ryzen 7 7800X3D (8 cores, 16 threads) with 64 GiB, Ubuntu and
Docker 29.1.3. The round ran the pushed `main` at `a6f7903c`. One local change
was made in the temporary checkout on the host: the h2c port was changed from
8081 to 18081 because 8081 was held by an LLM terminal service. No other part
of the harness or the server configs differs from `main`.

Traefik did not start in this round:

```
listen tcp :8444: bind: address already in use
```

The full round on this host on 2026-12-14 failed the same way. A Traefik-only
rerun after this round completed; it is in
[`../run-20261217-143633`](../run-20261217-143633), and its proxy results fill
that gap. The other servers, including Gately, completed without errors.

`results.json` is the round's raw output, `report.md` is rendered from it by
`benchreport`, and `run.log` is the run's console output. Gately's
`fixed`/`static` results are skipped (its site here is a proxy site), and h2c
is skipped because it has no h2c entry.

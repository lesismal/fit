> **Superseded:** the h2c results in this directory are invalid (the binary still attacked 8081, held by strata). See `../resilience-final/report.md`.

# Resilience attacks on the 5090 — 2026-12-18

The 42 attacks of HttpArena's Go client against all six bench servers, on `gpu51` (`AMD Ryzen 7 7800X3D`, 16 threads, 64 GiB, Linux 7.0.0-44-generic), 2026-12-17 16:40–17:57 UTC (01:40–01:57 local).

## Box and knobs

- Server: 4 GiB (`--memory` and `--memory-swap`), CPUs `0,8`; backends `1,9`; attack client `2-7,10-15`.
- Defaults: 45 s max, 8 s minimum, 6 s settle, 15 s recovery; `RES_NOFILE=4096` for `abort-storm` and `fd-exhaustion`.
- The h2c listener was moved from 8081 to 18081 for this run: `strata.py serve` held 8081 on the host. This is the only change from the working tree; the other bench listener ports were unchanged.
- Each attack runs in a fresh server container; the backends are `idleconn -serve-sink` (9000) and `idleconn -serve-ws` (9001).

## Scores (merged)

| Server | Score | Survived | Degraded | Failed (OOM) | Skipped | No-endpoint |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| nginx | 31.5/36 | 31 | 1 | 4 | 0 | 6 |
| caddy | 26/36 | 25 | 2 | 9 | 0 | 6 |
| traefik | 24.5/36 | 23 | 3 | 10 | 0 | 6 |
| envoy | 24.5/36 | 22 | 5 | 9 | 0 | 6 |
| gately | 17/28 | 17 | 0 | 11 | 8 | 6 |
| fit | 29/36 | 29 | 0 | 7 | 0 | 6 |

`no-endpoint` is the six parser-differential attacks: the bench servers proxy `/parse` to the sink, which answers 404. Gately has no h2c listener, so its eight HTTP/2 attacks are `skipped` and its score is out of 28 (42 minus 8 skipped minus 6 no-endpoint).

## Degraded

- **nginx**: percent-decode-quadratic
- **caddy**: tiny-chunk-flood, percent-decode-quadratic
- **traefik**: tiny-chunk-flood, percent-decode-quadratic, fd-exhaustion
- **envoy**: redos-headers, qvalue-cpu-bomb, cookie-flood, percent-decode-quadratic, fd-exhaustion

## Failed (all `oom-killed` at the 4 GiB cap)

- **nginx** (4): slow-read, header-count-flood, duplicate-header-merge, range-bomb
- **caddy** (9): slow-read, large-upload, header-bomb, header-count-flood, duplicate-header-merge, redos-headers, qvalue-cpu-bomb, cookie-flood, range-bomb
- **traefik** (10): slow-read, large-upload, header-bomb, header-count-flood, duplicate-header-merge, redos-headers, qvalue-cpu-bomb, cookie-flood, range-bomb, ws-pong-flood
- **envoy** (9): slow-read, large-upload, header-bomb, header-count-flood, duplicate-header-merge, pipelining-flood, range-bomb, ws-fragment-bomb, ws-deflate-bomb
- **gately** (11): slow-read, large-upload, header-bomb, header-count-flood, duplicate-header-merge, redos-headers, qvalue-cpu-bomb, cookie-flood, percent-decode-quadratic, range-bomb, ws-fragment-bomb
- **fit** (7): slow-read, tiny-chunk-flood, header-bomb, header-count-flood, duplicate-header-merge, pipelining-flood, range-bomb

No attack was `hung`, `crashed` or `error` in the merged results.

## Port conflicts and the merged file

The initial run (`results.json`) recorded four `error` verdicts because the host port was momentarily taken at server startup; none was a server failure:

- `traefik slow-body` and `slow-headers`: Traefik's h3 entrypoint could not bind TCP 8444. The rerun in `supp2.json` both survived and replaces them.
- `fit slow-body` and `slow-headers`: fit's admin listener could not bind `127.0.0.1:9005`. The rerun in `supp.json` both survived and replaces them.

`results-merged.json` is the initial run with only those four entries replaced; all other results are from the same 77-minute run. `results.json` is the untouched initial output, and `supp.json` / `supp2.json` are the reruns.

## Verdict rules

`survived` 1, `degraded` ½, `hung`/`crashed`/`oom-killed`/`error` 0; `no-endpoint` and `skipped` are not counted. Killed by the cgroup OOM at 4 GiB is recorded as `oom-killed`.

# Resilience attacks on the 5090 — tuned configs, 2026-12-18

The 42 attacks of HttpArena's Go client against all six bench servers, on `gpu51` (`AMD Ryzen 7 7800X3D`, 16 threads, 64 GiB): the main run was 2026-12-17 21:25–22:51 UTC, and fit was rerun on 2026-12-18 03:27–03:39 UTC with its chunk, range and HTTP/2 limits. The box was 4 GiB, server CPUs `0,8`, backends `1,9`, attack client `2-7,10-15`, with HttpArena's default attack sizes and timings.

The h2c listener is on 18081 in this run because `strata.py serve` holds 8081 on the host; the fitbench binary was rebuilt with the same remap, so the h2c attacks really reached the servers. The earlier 2026-12-17/164003 run did not rebuild fitbench and is superseded.

## Scores

| Server | Score | Survived | Degraded | Failed | Skipped | No-endpoint |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| nginx | 36/36 | 36 | 0 | 0 | 0 | 6 |
| caddy | 32.5/36 | 31 | 3 | 2 | 0 | 6 |
| traefik | 27/36 | 24 | 6 | 6 | 0 | 6 |
| envoy | 30/36 | 29 | 2 | 5 | 0 | 6 |
| gately | 19.5/28 | 18 | 3 | 7 | 8 | 6 |
| fit | 36/36 | 36 | 0 | 0 | 0 | 6 |

`no-endpoint` is the six parser-differential attacks. Gately has no h2c listener, so its eight h2c attacks are skipped and its score is out of 28.

## Remaining failures and degraded results

- **caddy failed**: settings-flood, ping-flood
- **caddy degraded**: percent-decode-quadratic, madeyoureset, empty-frame-flood
- **traefik failed**: slow-read, large-upload, range-bomb, settings-flood, ping-flood, window-stall
- **traefik degraded**: tiny-chunk-flood, percent-decode-quadratic, fd-exhaustion, rapid-reset, madeyoureset, empty-frame-flood
- **envoy failed**: slow-read, rapid-reset, window-stall, ws-fragment-bomb, ws-deflate-bomb
- **envoy degraded**: large-upload, fd-exhaustion
- **gately failed**: slow-read, large-upload, header-bomb, header-count-flood, duplicate-header-merge, cookie-flood, range-bomb
- **gately degraded**: redos-headers, qvalue-cpu-bomb, percent-decode-quadratic

The remaining OOM/hangs are mostly the HTTP/2 frame and stalled-stream attacks (Caddy/Traefik settings and ping frames, Envoy rapid-reset/window-stall) plus the slow-read/large-upload/range-bomb targets on Traefik, slow-read and WebSocket targets on Envoy, and the header/slow/range targets on Gately. Caddy and Envoy still have frame-flood or WebSocket memory failures. nginx and fit pass all 36 scored attacks.

## Supplements

- The main run and a supplement for nginx `ping-flood`/`window-stall` replaced two OOMs with survived results; the supplement used the final 1 s h2c `send_timeout`.
- Traefik `slow-body` and `slow-headers` hit a transient missing 8444 bind in the main run. A rerun with the Traefik h3 port temporarily moved to 18444 (no h3 attack is used here) survived both.
- fit was rerun in full after its `max_chunks`, static `max_ranges`, and HTTP/2 reset limits (see `fit-all.json`); all 36 scored attacks survived. A second h2c pass with `max_http2_streams` left at fib's 250 (see `fit-h2c-final.json`) confirmed those eight too; the stream cap is not part of the final bench config because it cost about 4-6% on the normal h2 fixed/static cases. `results.json` is the untouched main run; `results-merged.json` combines the supplements and the fit entries. `nginx-h2c-final.json` reran all eight nginx h2c attacks with the final 1 s `send_timeout`; all eight survived.

## Normal round

A normal benchmark round with these configs is in `../../run-20261218-tuned/`. On the same host most cases are within about 5% of the previous round: nginx, Caddy and Traefik are within about 2–3%, Caddy's h2c fixed case is about 3.4% lower and Envoy's proxy h2 is about 4.7% lower. After the fib update, fit's fixed/static HTTP/2 cases are about 4–6% lower while its HTTP/1.1, h3 and proxy cases are within about 3%. Caddy, Traefik and fit were re-run alone to fill host port conflicts and to measure the final configs.

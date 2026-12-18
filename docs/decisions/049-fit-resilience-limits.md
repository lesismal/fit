# 049: fit's chunk, range and HTTP/2 limits

[English](049-fit-resilience-limits.md) | [简体中文](049-fit-resilience-limits.zh-CN.md)

Status: accepted (2026-12-18).

## Context

The corrected resilience run left fit with three failures: `tiny-chunk-flood`
(a chunked body of 500,000 one-byte chunks whose decoded size stays under the
body limit), `range-bomb` (1,000 byte ranges of the 300 KiB vendor asset), and
`madeyoureset` (WINDOW_UPDATE increment 0 making the server reset a stream per
stream). The user asked to update fib to its latest version, add fit config
switches, and make these attacks pass or degrade.

## Decision

1. **Move fib to its latest commit, which includes a new chunk bound.** fib
   `a022e35` adds `http.Config.MaxChunks`: a buffered chunked body with more
   than that many chunks is answered 413, and a streamed body's decoder fails
   with `ErrBodyTooLarge`. `MaxChunks` is zero when left out, so existing
   callers keep their behavior. fit now uses
   `github.com/lesismal/fib@a022e356...`; the fib request is A111 in
   [docs/fib-api-requests.md](../fib-api-requests.md).

2. **Add the matching switches to fit.** `limits.max_chunks` passes to fib's
   `MaxChunks`. A static handler has `max_ranges`; a request asking for more
   ranges gets 416. The bench config uses `max_chunks 1024` and `max_ranges 8`
   on the resilience vendor route. The HTTP/2 fields `max_http2_streams`,
   `http2_stream_reset_burst` and `http2_stream_reset_rate` pass to fib's
   `MaxConcurrentStreams`, `StreamResetBurst` and `StreamResetRate`; the bench
   sets a reset burst of 100 and rate of 10, and leaves the stream count at
   fib's 250.

3. **Do not keep the stream cap.** A cap of 32 streams was tested, but it did
   not help `madeyoureset` beyond the reset budget and did not improve normal
   H2 throughput; the final bench config leaves the stream count at 250. The
   reset budget alone makes the reset attack survive.

4. **Carry the fields through the product.** Config parsing, listener binding
   and reload identity, the HTTP config, schema JSON, configuration reference,
   templates, the Chinese schema descriptions and the assistant prompt all
   describe the new bounds. The config pages are generated from the schema, so
   they show the fields without a bespoke form.

5. **Keep the normal round measured.** The fit-only default round after the
   change is in `bench/results/run-20261218-tuned/fit-final-results.json`.
   HTTP/1.1, h3 and proxy cases are within about 3% of the prior round; the
   fixed/static HTTP/2 cases are about 4–6% lower after the fib update.

## Results

The fit-only rerun of all 42 attacks is in
`bench/results/resilience-final/fit-all.json`: **36/36 scored attacks
survived**, including `tiny-chunk-flood`, `range-bomb`, `madeyoureset`, and
`abort-storm`. The h2c attacks were rerun with the final 250-stream config in
`fit-h2c-final.json`; all eight survived. The main all-server tables and the
supplement notes are in
`bench/results/resilience-final/report.md`.

## Tests

fib's `go test -race ./...` passed before the fib commit was pushed. fit's
changed packages pass, including config/listener/static/schema tests, the
assistant tests after the prompt grew and its test window was raised, and the
workbench's Chinese schema test. The repository's full race run has one known
failure, `cluster.TestAlertsEndToEnd`, which also fails on the clean tree before
these changes; the new fields are not involved.

## Consequences

fit's remaining resilience failures are fixed without changing the throughput
scenarios' requests. The new limits are opt-in at the product level; the bench
turns them on. Updating fib to the latest commit accounts for the small HTTP/2
fixed/static throughput change in the normal round.

# APIs fit needs from fib

[English](fib-api-requests.md) | [简体中文](fib-api-requests.zh-CN.md)

A review of M0 and M1 against the [development rules](rules.md) found places where fit cannot
follow them with fib v1.3.0's API alone. This document lists what fit asks of fib, why, and how fit
would use each API. The names and signatures are suggestions; fib decides the final shape. Since
R07e, fit's sessions may make the change in fib themselves ([rule 15](rules.md#7-when-fib-falls-short)).

The fit iterations that depend on these are R03–R06 and R07c in the [development plan](dev-plan.md#m1-review-fixes).

## Summary

| ID | API | Status | Rules it unblocks | fit iterations |
| --- | --- | --- | --- | --- |
| A1 | `ClientResponse.HoldBody(hold bool)` | done, v1.4.0 | 1, 8 | R04 |
| A2 | A response write that never waits, and a writable notification | done, v1.4.0 | 1, 8, 9 | R04, R05 |
| A3 | Asynchronous file sending | done, v1.4.0 | 1, 4 | R05 |
| A4 | Engine connection limit | done, v1.4.0 | 11 | R06 |
| A5 | Client limit on requests waiting for a connection | done, v1.4.0 | 11 | R06 |
| A6 | Trailers set on a `BodyWriter` before it closes | done, v1.4.0 | 1, 4 | R04 |
| A7 | A per-request value slot on `Context` | done, v1.4.0 | 12 | R07c |
| A8 | Documentation fixes | done, v1.4.0 (the rest not needed) | — | — |
| A9 | Refuse a header field name that is not a token | done, v1.4.0 | 13 | — |
| A10 | Stream a client response of unknown length from its header | done, v1.3.1 | 5 | — |
| A11 | The body of a client response that arrived whole, without a copy | done, v1.4.0 | 12 | R07c |
| A12 | Fewer timers and contexts per client request | done, v1.5.0 | 12 | R07c |
| A13 | No header copy for a response that only `OnFinish` hooks | done, v1.4.0 | 12 | R07c |
| A14 | `Release` on a Context that has no connection | done, v1.5.1 | 13 | R05 |
| A15 | `MaxPendingPerHost` not to count requests whose connection is being dialed | done, v1.5.1 | 11 | R06 |
| A16 | A file queued by `SendFile` counted in a connection's unsent output | done, v1.5.4 | 10, 11 | R05, R07e |
| A17 | Cheaper `OnFinish` and `SetValue` on every request | done, v1.5.4 | 12 | R07d, R07e |
| A18 | A response's status, and when its request arrived, without a hook | partly, v1.5.4 | 12 | I34, R07e |
| A19 | A streamed request's `Trailer` set where its end is handed over | done, v1.5.3 | 13 | I35 |
| A20 | Client requests written and response heads read without net/http | done, v1.5.6 | 12 | R07f |
| A21 | One `epoll_ctl` per park of an event loop, not two | not done: `EPOLLONESHOT` cannot save the call | 12 | R07f |
| A22 | A client connection's idle clock without a timer reset per request | done, `7f632cb` (main after v1.5.6) | 12 | R07f |
| A23 | `OnClose` for the connections `Engine.Close` cuts | done, v1.5.6 | 11, 13 | — |
| A24 | A new taskpool ring that writes none of its cells | done, `a6d78cd` (main after v1.5.6) | 11 | — |
| A25 | A per-request limit on a request body, streamed or not | done, `cfb4f09` (main after v1.5.6) | 7, 11 | I39 |
| A26 | More than one `OnCancel` callback on a Context | done, `cfb4f09` (main after v1.5.6) | 1, 12 | I39 |
| A27 | A hook that transforms a response body as it is written | done, `fc7ec5e` (main after v1.5.6) | 5, 7, 11 | I46 |
| A28 | Upgrade a request the handler retained, after it returned | done, `929924e` (main after v1.5.6) | 1, 9 | I47, I48 |
| A29 | A client request whose 101 hands over its connection as a tunnel | done, `929924e` (with A28) | 1, 9 | I47 |
| A30 | Extended CONNECT from the HTTP/3 client | done, `929924e` (with A28) | 13 | I48 tests |
| A31 | A callback when an HTTP/2 or HTTP/3 tunnel's unsent output drains | done, fib `70f76c8` on main | 1, 8, 9 | I48 |
| A32 | A request body streamed from its header, picked per request; `te: trailers` from the HTTP/2 client | done, `0bd2447` | 1, 5, 9 | I49 |
| A33 | A peer's end seen while reads are held is not lost | done, `9ab22e8` | 8, 9 | I50 |
| A34 | A UDP peer's own idle timeout, or none | done, `11de9eb` | 10, 11 | I51 |
| A35 | A connection's peer address replaced, as a PROXY header gives it | done, `530d222` | 13 | I52 |
| A36 | An idle timeout for SOCKS and CONNECT relays | done, `4f1c3e9` | 10 | I53, I53b |
| A37 | `ConnectProxy` answers from its dial's callback, not waiting on the worker | done, `4f1c3e9` | 1 | I53b |
| A38 | An HTTP/1 response to a request whose body failed says the connection ends | done, `86071b8` | 13 | I66's CI fixes |
| A39 | A cheaper read round for a client connection's response | not done, dropped: items 1 and 2 save no measurable CPU | 12 | — |
| A41 | A response's header held back while an asynchronous hook runs | done, fib `76c0275` on main | 1, 4 | I72 |
| A40 | Body filters aborted when their response ends without its body; no length after a filter | done, `3998953`, v1.6.0 | 6, 11 | I67 |
| A42 | The HTTP/3 server sends a round's datagrams in one batch | done, `a34c5db` | 12 | — |
| A43 | Fewer wakeups and goroutine switches for HTTP/2 over TLS | done, `5a02929` | 12 | — |
| A44 | The client turns a request away past `MaxPendingPerHost` without walking its queue | done, `ee1a859` | 1, 11, 12 | — |
| A45 | A peer's end that comes with a read the round stops short is not taken for the end of its data | done, `9f99ea5` | 5, 13 | — |
| A46 | A body filter whose work is done elsewhere | done, fib `dbe5c274` (`main`) | 1, 4, 5, 8 | I81 |
| A47 | A streamed request body passed on without needless copies | done, fib `309a6cd4` (`main`) | 1, 5, 8 | W4 |
| A48 | A whole response's body taken from the pool, and a buffered request body not copied | done, fib `46827ea7`, HTTP/2 `d3707ca7` (`main`) | 1, 5, 8 | W1 |
| A49 | A UDP peer opened toward an address on a listener's socket | done, `96a2331` (in `80c7f76`) | 1, 9 | I85 (P2P), I87 |
| A50 | QUIC DATAGRAM frames | requested | 9 | I90 (P2P) |
| A51 | A packet device's descriptor on the poller | requested | 1, 8, 11 | I95 (VPN) |
| A52 | A WebSocket connection's transport: a forced close, and its address | done, fib `fd94050` (`main`) | 10, 13 | llm (028), I226 |
| A53 | Backpressure on a WebSocket connection's sends | done, fib `fd94050` (`main`) | 8, 9, 11 | llm, tunnel (028), I226, I227 |
| A54 | A raw QUIC endpoint on an engine's UDP binding | requested | 15 | tunnel (028) |
| A55 | TURN over TCP and TLS | done, `97201b6` (in `84a67f7`) | — | I111 (029) |
| A56 | A TURN server that never waits on a worker | done, `74100b2` (in `84a67f7`) | 1 | I87, I111 (029) |
| A57 | A TURN server's limits and hooks | done, `bf669ce` (in `84a67f7`) | 11 | I111 (029) |
| A58 | A TURN server changed in place, and drained | done, `496301d` (in `84a67f7`) | 10, 11 | I111 (029) |
| A59 | A dial from a chosen local address and port range | done, `3655193` (in `84a67f7`); Windows fix `63b38d4` (in `9824c68`) | — | I111 (029) |
| A60 | Header blocks passed through a proxy as lines, both ways | done, fib branch `perf/header-blocks` (not yet on `main`) | 12 | — |
| A61 | An RTSP server's UDP bindings removed | done, fib `2f3a50e` (CI pending) | 4, 11 | I116 (030) |
| A62 | A proxied HTTP/1.1 upload moved by splice(2) | done, fib `main` at `60d67aa` | 12 | — |
| A63 | Multipath TCP as a listener's option | done, fib `5c0e5b9` | — | — |
| A64 | A reader of MP4 files that are not fragmented | done, fib `8998d58` | 1, 11 | I131–I134 (032) |
| A70 | TURN relays that never share a port of the range | done, fib `856ad5b` | 11 | I162 |
| A72 | A segment's tracks begin at its keyframe | done, fib `e4e10c0` | 11 | I134, I136 |
| A73 | A binding refuses peers by address at accept | done, fib `8de0a75` | 11, 12 | I195 |
| A74 | `webrtc.MuxConfig.Filter`: a Mux that refuses peers at their first datagram | done, fib `f957983` | 11 | I195 |
| A75 | The BitTorrent client's storage and hashing off fib's workers | done, fib `1f1d2e7` | 1, 8, 11 | I196 |
| A76 | BitTorrent fast-resume data | done, fib `1f1d2e7` | — | I196, I197 |
| A77 | BitTorrent limits that change at run time, and per torrent | done, fib `1f1d2e7` | 11 | I196, I199 |
| A78 | `bittorrent.Config.Filter`: refusing peers by address | done, fib `1f1d2e7` | 11 | I196, I199 |
| A79 | The BitTorrent client on the caller's engine | done, fib `1f1d2e7` | 11 | I196, I197 |
| A80 | The BitTorrent client's event queue bounded | done, fib `ecdcec0` | 11 | I197 |
| A81 | Adding a torrent as complete (seed mode) | done, fib `ecdcec0` | — | I202 |
| A82 | A Builder that keeps a piece's leaves, not a file's, and stops on a context | done, fib `ecdcec0` | 11 | I202 |
| A83 | Reader.Close interrupts a Read | done, fib `ecdcec0` | 1, 10 | I200 |
| A84 | Piece layers for a hybrid torrent added from a magnet link | done, fib `ecdcec0` | — | I196 |
| A85 | A tracker store that lists its torrents and changes its bounds in place | done, fib `ecdcec0` | 11 | I201 |
| A86 | A seed does not announce a completed download | done, fib `ecdcec0` | — | I201 |
| A87 | A BitTorrent torrent's trackers and their announces | done, fib `404da7e` | — | I203 |
| A88 | Checking a running torrent's data again | done, fib `404da7e` | — | I203 |
| A89 | One torrent's download not held back by its lock and its picker | done, fib `404da7e` | 11 | I205 |
| A90 | The defaults of a client's own engine | done, fib `404da7e` | — | I205 |
| A91 | An asynchronous tracker store | requested | 1 | I207 |
| A92 | A store's answer that sets its own interval | requested | — | I207 |
| A93 | Response decompression in the HTTP client | requested | — | I208 |
| A94 | A response size limit per request | requested | 11 | I208 |
| A95 | A WebSocket connection's local address, transport and attachment, set at upgrade too | done, fib `8f81545` (`main`) | — | I225, I226, I227, I228 |
| A96 | A handshake timeout and a path for a WebSocket handler bound directly | done, fib `20eab8b` (`main`) | — | I227 |
| A97 | A WebSocket client's frames from the buffer pool | done, fib `081d83e` (`main`) | — | I227 |

## Evidence

The download direction of fit's proxy calls `Context.Write` from `ClientResponse.OnBody`'s function
(`handler/proxy/exchange.go`, `exchange.onBody`). For HTTP/1 and HTTP/2 upstreams that function runs
on the worker that reads the upstream connection, and `Write` waits once 64 KB are queued for the
client. fit leaves `Config.WriteTimeout` at its default of 0, so the wait has no limit.
Measured against fit at commit `511f64b`, with fib v1.3.0:

| Setup | One or more clients ask for a 200 MB download and never read | Other requests to the same upstream |
| --- | --- | --- |
| h2c upstream, `max_conns: 1` | 1 client | time out (5 s), still after 7 s; served again only once the stuck client disconnects |
| HTTP/1.1 upstream, `max_conns: 4` | 8 clients | time out (5 s), still after 7 s; served again only once they disconnect |
| HTTP/1.1 upstream, no `max_conns` | 512 clients | served (fib's adaptive pool adds workers), at the cost of a blocked goroutine and an upstream connection per stuck client, without limit |

`response_idle_timeout` (2 s in these runs) does not help: it cancels the upstream request, but the
goroutine stays in `Write`.

## A1: `ClientResponse.HoldBody(hold bool)`

**Status.** Done in fib v1.4.0 (`b520601`): `ClientResponse.HoldBody(hold bool)` as asked, on
HTTP/1, HTTP/2 and HTTP/3. Delivery resumes on fib's side pool. While held, the end of the body
waits too, but an error is delivered at once; a whole response is held before its one call.

**Problem.** A client response body can only be paced by its `OnBody` function blocking ("what holds
the connection back is fn itself"). On HTTP/2 the function runs on the worker that reads the shared
connection, so one slow consumer stalls every stream on it.

**Request.** The mirror of `Context.HoldBody` for client responses:

```go
// HoldBody pauses, with hold set, the delivery of the body to OnBody's
// function, and resumes it without. While held, what arrives waits in the
// client's buffer: HTTP/1 stops reading the connection once
// StreamResponseBodyBuffer waits; HTTP/2 and HTTP/3 stop returning window for
// this stream only, so other streams on the connection go on. Resuming
// delivers on the engine's handler pool, never on the caller's goroutine, so
// HoldBody may be called from inside the function and from anywhere else.
func (c *ClientResponse) HoldBody(hold bool)
```

**fit's use.** In `onBody`, after a write that leaves the client's queue above its limit:
`resp.HoldBody(true)`, then resume from the A2 notification.

## A2: A response write that never waits, and a writable notification

**Status.** Done in fib v1.4.0 (`24da9bb`): `Context.WriteNoWait(p) (above bool, err error)` and
`Context.OnWritable(fn func(error)) bool`, as asked, one fn at a time. HTTP/1 uses
`Connection.NotifyOutput`, HTTP/2 its stream windows, and HTTP/3 a new `http.ResponseNotifier`
interface; an external stream without it falls back to `Write`. `OnWritable` reports false before
the response streams, since small writes are held back and never above the watermark.

**Problem.** `Context.Write` waits when 64 KB are queued (HTTP/1) or held back by flow control
(HTTP/2, HTTP/3). There is no way to write without waiting and learn when there is room again.
`Connection.NotifyOutput` covers an HTTP/1 connection only, and not HTTP/2 or HTTP/3 streams.

**Request.**

```go
// WriteNoWait adds p to the response body as Write does, but never waits: it
// takes all of p, and reports above when more than the response's limit
// (64 KB) is now queued or held back by flow control. A caller that gets
// above stops writing until OnWritable's function runs.
func (c *Context) WriteNoWait(p []byte) (above bool, err error)

// OnWritable arranges for fn to run, once, on another goroutine, when the
// response's queued output falls to half its limit, or with an error when the
// connection or stream ends or the write deadline passes. It reports false,
// and never runs fn, when the output is already at or below half.
func (c *Context) OnWritable(fn func(error)) bool
```

**fit's use.** Together with A1:

```go
above, err := c.WriteNoWait(data)
if err != nil { /* client gone: resp.Close(), release */ }
if above {
    resp.HoldBody(true)
    if !c.OnWritable(func(err error) { if err == nil { resp.HoldBody(false) } else { /* abort */ } }) {
        resp.HoldBody(false)
    }
}
```

This is the same shape as the upload direction, which already uses `Context.HoldBody` and
`BodyWriter.OnDrain`. WebSocket, gRPC and tunnel forwarding (M3) need the same pair.

## A3: Asynchronous file sending

**Status.** Done in fib v1.4.0 (`ecd62b0`), as the first option: `Context.SendFile(f *os.File,
offset, n int64, done func(error))`. Plain HTTP/1 sends 16 KB or more with `Connection.SendFile`;
TLS, HTTP/2 and HTTP/3 read 64 KB pieces on a file pool of fib's (`sidepool.File()`, 256 workers)
and write them with `WriteNoWait` and `OnWritable`. `done` runs on another goroutine, and the
response is retained until then. It sets `Content-Length` when unset; the handler sets 206 and
`Content-Range` itself. Not tied to `FileCache`.

**Problem.** fit's static handler serves files with `http.ServeContent`, which reads the file on the
worker and writes through `Context.Write` or `ReadFrom` (sendfile), both of which wait for the
client. Disk reads and the waits both block the worker.

**Request.** One of:

- `Context.SendFile(f *os.File, offset, n int64, done func(error))`, which sends a range of a file
  without waiting: sendfile paced by A2's notification on HTTP/1, and chunks read on a bounded file
  I/O pool and sent with A2 on HTTP/2 and HTTP/3; or
- an `http.FileCache` method that serves a cached file, or a range of it, through A2, with misses
  read on a bounded pool.

**fit's use.** The static handler serves from `FileCache` and sends large files with this API; it
calls no blocking file operation on a worker.

## A4: Engine connection limit

**Status.** Done in fib v1.4.0 (`eb0fe89`): `fib.Config.MaxConns int`, engine-wide (no per-binding
setting), 0 for no cap. Connections accepted past it are closed at once, before `OnOpen`, and
counted in `Stats.ConnsRefused`; `Stats.OpenConns` is the count. UDP peers and dialed connections
are not counted.

**Problem.** `fib.Config` has no limit on open connections. Rule 11 requires one, with a safe
default.

**Request.** `Config.MaxConns int` (and optionally per `Binding`): past it, accepted connections are
closed at once (or accepting pauses), counted in a statistic. Zero keeps today's behaviour.

## A5: Client limit on requests waiting for a connection

**Status.** Done in fib v1.4.0 (`7179521`): `ClientConfig.MaxPendingPerHost int` and
`ErrTooManyPending`, as asked, in `http` only (`http3` has no per-host cap). Retried requests bypass
it.

**Problem.** With `MaxConnsPerHost` reached, requests wait for a connection with no limit on how
many wait; only their context bounds how long.

**Request.** `ClientConfig.MaxPendingPerHost int`: a request beyond it fails at once with a
distinct error (for example `ErrTooManyPending`), which fit maps to 503.

## A6: Trailers set on a `BodyWriter` before it closes

**Status.** Done in fib v1.4.0 (`b51db73`), narrower than asked: `Close` already sends `req.Trailer`
as it is at `Close`, so values set before it go out, provided the names were in `req.Trailer` before
`Do`. `BodyWriter.CloseWithTrailer(trailer http.Header) error` hands the values over from a producer
that does not hold the request. HTTP/1 sends a trailer only with a chunked body.

**Problem.** fib's client reads a request's `Trailer` when it sends the header. A body whose trailer
values are known only when it ends (a client upload with trailers) cannot use `BodyWriter`, so fit
uses a blocking pipe read on the client's own goroutine, one goroutine per such upload.

**Request.** `BodyWriter.CloseWithTrailer(trailer http.Header) error`, or the client reading the
request's `Trailer` after the body's EOF rather than with the header.

## A7: A per-request value slot on `Context`

**Status.** Done in fib v1.4.0 (`21eeb62`, `dbb6ef2`): `Context.SetValue(v any)` and
`Context.Value() any`, cleared when the Context is recycled. The slot lives with the Context's
cancellation hooks, so the first `SetValue` on a fresh Context allocates them (about 48 bytes); a
recycled one keeps them.

**Problem.** fit attaches its access log entry to a request with `r.WithContext`, which copies the
whole `http.Request` and allocates a context value on every request.

**Request.** `Context.SetValue(v any)` and `Context.Value() any` (one slot, cleared when the
`Context` is recycled), or a small keyed map with the same lifetime.

## A8: Documentation fixes

**Status.** Done in fib v1.4.0 (`75e7005`): `StreamResponseBody` and `OnBody` now say that an
`OnBody` function that waits holds up the connection's other streams. `WriteStallTimeout` was not
added and is not needed: with `WriteNoWait` (A2) fit's proxy no longer waits on a client, and
`SendFileStall` (A16) bounds the static handler's waits. Checked again on 2026-10-21: nothing is left
to ask.

- `StreamResponseBody` says a stalled reader "never holds up the other streams on the connection".
  That holds for a reader of `Body`, but not for an `OnBody` function that waits, which runs on the
  connection's reader. Say so.
- `Config.WriteTimeout` defaults to 0, so a streaming `Write` to a client that stops reading waits
  forever. Consider a per-wait bound (`WriteStallTimeout`) with a non-zero default, separate from the
  whole-response `WriteTimeout`, which long downloads cannot use.

## A9: Refuse a header field name that is not a token

**Status.** Done in fib v1.4.0 (`25064b3`), the patch of `f02a0bc` rebased onto `main`.

**Problem.** fib v1.3.0's HTTP/1 server accepts `X-A : one` as a field named `X-A ` (with the
space), where RFC 9112 section 5.1 asks a server to refuse whitespace between a field name and its
colon with 400: a server downstream may read it as another field, which is a way to smuggle one.
The fast parser (`simpleField`) refuses such a name and hands the head to net/http's
`ReadRequest`, which keeps it as sent; net/http's own server checks names after reading, and fib's
does not. A tab before the colon is refused already. `Host : x` was refused only because the
request then has no `Host`.

**Evidence.** I23's proxy conformance suite (`test/e2e/conformance_test.go`), and a request written
by hand to a fib handler: `X-A : one` reaches it as `[X-A ]=[one]`.

**Suggested change.** In the HTTP/1 server, after `parseRequestHead` falls back to net/http's
reader, refuse with `ErrMalformed` (so 400) a request whose header has a name that is not a token,
as net/http's server does; the fast path takes only tokens. `parseRequestHead` itself can keep
matching `ReadRequest`, as its tests ask. A patch that does this, with conformance cases for a
space before another field's colon, a tab, and a space inside a name, is on a local branch of the
fib checkout, `fix-field-name-whitespace` (commit `f02a0bc`, not pushed), for the maintainer to take
or redo.

**How fit uses it.** It needs nothing new: the request never reaches a handler. Until then fit's
proxy refuses with 400 a request with a field name that is not a token (I23, in the loop that
copies the header anyway), so such a field never reaches an upstream; other handlers do not pass
headers on. The check stays as defence in depth once fib refuses them.

## A10: Stream a client response of unknown length from its header

**Status.** Done in fib v1.3.1 (`ClientConfig.StreamUnknownLengthAtHeader`, in `http` and
`http3`); fit uses it from then on.

**Problem.** `ClientConfig.StreamResponseBodyThreshold` does two jobs. For a body with a
`Content-Length`, it decides whether the body arrives whole (up to the threshold) or streams. For a
body of no declared length (chunked, ended by the server's close, or an HTTP/2 body that declares
none), it is how much of the body must arrive before the callback runs. fit sets it to 64 KB, so
that small responses arrive whole and are written to the client in one go; but then a response
that trickles, as server-sent events and long polls do, reaches fit's callback, and so the
client, only once 64 KB of it have arrived, or the stream ends, or fit's
`response_idle_timeout` (60s) cuts it off. A threshold of 0 streams those at once, but it also
streams every body with a length, however small: none of them is complete when the callback runs,
so each takes the streaming path, with a write for the header and more for the body, instead of one.

**Evidence.** `handler/proxy/sse_test.go` (skipped until this lands): a backend that sends
`data: 0`, then two more events 200 ms apart, through fit's proxy over HTTP/1.1, h2c and h2
upstreams. With fib v1.3.0 and fit's threshold of 64 KB the first event reaches the client after
606–617 ms, when the stream ends; a stream that does not end shows nothing for 60 s. With the
threshold at 0 it arrives at once, but of 20 small responses with a `Content-Length` through
`upstream.Pool`, none was complete when its callback ran, against all 20 at 64 KB.

**Request.** A setting that runs the callback of a body of unknown length as soon as its header
has arrived, with whatever of the body came with it, and leaves bodies with a length to the
threshold as now:

```go
// StreamUnknownLengthAtHeader runs the callback of a response whose body
// has no declared length as soon as its header has arrived, rather than
// once StreamResponseBodyThreshold of the body has, so that a body that
// trickles is passed on as it comes. Bodies with a Content-Length are kept
// whole or streamed by StreamResponseBodyThreshold as before. It has no
// effect without StreamResponseBody, and applies to HTTP/1 and HTTP/2.
StreamUnknownLengthAtHeader bool
```

A patch that adds `StreamUnknownLengthAtHeader` to `http.ClientConfig` and `http3.ClientConfig`,
with tests over HTTP/1, HTTP/2 and HTTP/3, is on a local branch of the fib checkout,
`stream-unknown-length` (commit `5fd41c1`, from `main`), merged and released as v1.3.1. fib's tests pass under the race
detector, and with the branch put in place of fib v1.3.0 and the setting turned on, fit's
`sse_test.go` passes and the rest of its tests still do.

An alternative that keeps small chunked bodies whole too would be a wait,
`StreamResponseBodyMaxWait time.Duration`: the callback runs once the threshold has arrived, the
body has ended, or the wait has passed since the header, whichever is first.

**How fit uses it.** `upstream.New` sets it beside `StreamResponseBody`; the proxy's streaming
path already writes each piece as it arrives and flushes it unless more is coming at once, so
events reach the client as the upstream sends them. `sse_test.go` is then run instead of skipped.
Until then there is no stopgap that keeps both: fit keeps the 64 KB threshold.

## A11: The body of a client response that arrived whole, without a copy

**Status.** Done in fib v1.4.0 (`3661093`): `ClientResponse.BodyBytes() ([]byte, bool)`, what `Body`
has yet to read, false for a streamed body; fib never reuses the bytes. HTTP/3 too.

**Problem.** A response that arrived whole holds its body in a `bufferedBody`, which `Body` reads
from. The proxy passes such a body on with `Context.WriteResponse`, whose `Body` is a `[]byte`, so
it reads the body into a slice of its own first: an allocation and a copy of every small proxied
response. `OnBody` delivers the same bytes without a copy, but they are valid only during the call,
and `WriteResponse` reads `Body` until it is sent, which over HTTP/2 is after it returns.

**Evidence.** `BenchmarkProxy` (`handler/proxy/bench_test.go`): since R07b the read is one
allocation of the body's length (`readBody`), about 1 of fit's 12 allocations per proxied request.

**Request.** `ClientResponse.BodyBytes() ([]byte, bool)`: the body of a response that arrived
whole, which stays valid for as long as the response is referenced, and false for one that
streams. Or `Response.Body` taking the bytes `NewBufferedBody` was given, under the same terms.

**How fit uses it.** `exchange.onResponse` hands the bytes to `WriteResponse` without reading them.

## A12: Fewer timers and contexts per client request

**Status.** Done in fib v1.5.0 (`b580ea7`, `f4afaa6`, `c58eb4b`, `783e89c`, `2f68795`): the
connection's deadline timer and the client's idle timer are reset rather than made anew;
`ClientConfig.ResponseHeaderTimeout`, failing with `ErrResponseHeaderTimeout` (which matches
`os.ErrDeadlineExceeded`), shares the request's one timer with `Timeout`, and a request requeued for
a retry restarts it. It is a config setting, not per request, which suits fit, with a client per
upstream pool. `Client.Start(req, cb) Call` and `Call.Cancel(err)` cancel a request without a
cancellable context: 45 allocations a request against `Do`'s 48 with one.

**Problem.** Each request through `Client.Do` makes several timers and contexts that could be
reused or left out, and the proxy adds one of its own for its response header timeout, which the
client has no setting for.

**Evidence.** A memory profile of `BenchmarkProxy` (HTTP/1.1 upstream, keep-alive, fib v1.3.1),
per request: four `time.AfterFunc` timers, each a timer and a closure: `Client.do`'s for
`ClientConfig.Timeout` (`client.go:284`); `Client.release`'s idle timer, made anew each time a
connection goes back to the pool (`client.go:716` and `774`) rather than reset; the connection's
read deadline (`Connection.armDeadlineLocked`); and the proxy's `response_header_timeout`. Besides
those, `context.AfterFunc` for the request's context (`client.go:287`, four allocations with
`propagateCancel`), and a `context.WithCancel` in the client. The whole exchange, net/http backend
included, makes 81 allocations a request.

**Request.**

- The idle timer kept with the connection and `Reset` when the connection goes idle, and stopped
  when it is taken, rather than made each time.
- The connection's deadline timer reused across deadlines.
- `ClientConfig.ResponseHeaderTimeout` (and a per-request way to set it, as fit's upstreams each
  have their own): the time from the request's end to its response's header, failing the request
  with an error fit can tell apart from `Timeout`'s.
- If the timeouts can share one timer per request (or a wheel per worker), so much the better.

**How fit uses it.** `upstream.New` sets `ResponseHeaderTimeout` from `response_header_timeout`,
and the proxy drops its own timer for it; the idle timeout stays a timer of the proxy's, reset as
the body arrives.

## A13: No header copy for a response that only `OnFinish` hooks

**Status.** Done in fib v1.4.0 (`67bc31d`), as asked: only `OnHeader` and `OnResponse` hooks make
`WriteResponse`, `Upgrade` and `Connect` copy the header. No API change.

**Problem.** `Context.WriteResponse` clones the response's header whenever any hook is registered
(`handler.go`, `WriteResponse`: `c.hooked() != nil`), since a hook may change it. An `OnFinish`
hook cannot: its header "must not be changed". fit's access log registers one on every request, so
with the log on, every response written whole, as `respond` and the proxy's small responses are,
pays for a copy of its header that nothing needs.

**Evidence.** `BenchmarkDispatch` (`listener/dispatch_test.go`, a `respond` route with the access
log on): `net/http.Header.Clone` is 3 of the 12 allocations per request. On the benchmark host,
fit's fixed response over h2c serves 3.78M requests a second without the access log and 2.28M with
it (written to `/dev/null`), and 783k and 752k over HTTP/1.1.

**Request.** Clone the header only when an `OnHeader` or `OnResponse` hook is registered: keep a
flag beside `whole` set by those two, and test it in `WriteResponse` instead of `hooked() != nil`.

**How fit uses it.** Nothing changes in fit; logged responses stop paying for the copy.

## A14: `Release` on a Context that has no connection

**Status.** Done in fib v1.5.1 (`c9dd792`), as asked: the last `Release` skips the flush when
`c.Conn` is nil, and `NewStreamContext`'s doc allows a nil connection.

**Problem.** `fibhttp.NewStreamContext(nil, req, stream)` makes a Context for a stream served
outside fib, with no `fib.Connection`; fit's `internal/fibtest` uses one to run handlers in tests
without a network. `fibhttp.Serve` runs a handler on it, and a handler that answers from the
handler's goroutine works. One that retains the request and answers later, from another
goroutine, panics at its last `Release`. `Context.giveBack` calls `c.Conn.Flush()` after
`Finish` on that path, and `Conn` is nil.

**Evidence.** With fib v1.4.0, a handler that calls `c.Retain()`, then from a goroutine
`c.WriteResponse(...)` and `c.Release()`, served through `fibhttp.Serve` on a
`NewStreamContext(nil, ...)`: nil pointer dereference in `(*Connection).Flush`, from
`(*Context).giveBack` (`http/context.go:895`). R05 moves the static handler's file work to a pool
that answers from its own goroutines, so every static handler test takes that path.

**Request.** Skip the flush when `c.Conn` is nil (an external stream sends what it is given
itself), and say in `NewStreamContext`'s doc that a nil connection is allowed.

**How fit uses it.** `fibtest.ServeRequest` serves through `fibhttp.Serve` and waits for a
retained response to be written, so the static handler's tests run unchanged against its
asynchronous paths.

## A15: `MaxPendingPerHost` not to count requests whose connection is being dialed

**Status.** Done in fib v1.5.1 (`f627cd4`): a request is refused when the requests waiting, less
those covered by dials under way and by the room `MaxConnsPerHost` leaves, reach the limit. For a
host that may be HTTP/2, the room counts as the dials it would become. The bound while dials hang is
`MaxConnsPerHost + MaxPendingPerHost`. Without `MaxConnsPerHost` the cap no longer applies; fit
always sets one.

**Problem.** `ClientConfig.MaxPendingPerHost` counts every request in a host's queue, those
waiting for a connection that `MaxConnsPerHost` lets the client dial, and is dialing for them,
included. So a burst of new requests to a host with no idle connections is refused past
`MaxPendingPerHost` while the connections it is allowed are still opening. fit's `max_pending` is
meant as nginx's `queue`: the requests waiting once `max_conns` are busy. R02 counted it that way,
in fit, and `upstream.TestDefaultMaxConns` tested it.

**Evidence.** With fib v1.4.0, an upstream with `max_conns` 256 (the default) and `max_pending`
8, and 256 requests at once to a backend that holds them: 179 connections open and the rest of
the requests get `ErrTooManyPending` at once, while R02's count let all 256 open. With
`max_conns` 1 and `max_pending` 2, three requests at once to a cold host: the third is refused
while the first's connection is dialing.

**Request.** Leave out of the count the requests the dials under way are for: refuse when
`pendingLocked(h) - h.dialing >= limit` (for HTTP/1, where each dial carries one request; for a
host that may be HTTP/2, the one dial a time stands for all of them until it has answered). The
queue stays bounded, at `MaxConnsPerHost + MaxPendingPerHost` for a host whose dials hang, and a
burst within `MaxConnsPerHost` is not turned away.

**How fit uses it.** No change: `upstream.TestDefaultMaxConns` goes back to sending its 256
requests at once.

## A16: A file queued by `SendFile` counted in a connection's unsent output

**Status.** Partly done in fib v1.5.2 (`6f66bcc`): a file segment queued by `SendFile` counts in the
backlog that `NotifyOutput`, `WriteNoWait`, the write deadline and `MaxPendingBytes` see, so the
static handler's transfer is paced and its stall timeout cuts off a client that stops reading, over
plain HTTP/1 too. The stall bound came in fib v1.5.4 (`fe60763`), done by fit's session with the
maintainer's leave: `Context.SendFileStall(f, offset, n, stall, done)` sends a range a piece at a
time, queued for sendfile or read, and waits for room between pieces under a write deadline of
`stall`; `SendFile` is it without a bound. fit's static handler hands it whole ranges (R07e).

**Problem.** On a plain HTTP/1 connection, `Context.SendFile` queues the range as a file segment
with `Connection.SendFile`, which `pushLocked` adds to the send queue without counting it in
`pendingBytes`. So nothing that paces a response sees it: `WriteNoWait` does not report it as
above the limit, `OnWritable` (`Connection.NotifyOutput`) reports room at once, and
`outputwait.Unsent` leaves it out. A client that stops reading keeps its file queued, and its
descriptor duplicated, for as long as it keeps the connection, with no write deadline cutting it
off, since nothing waits. `SendFile` itself bounds no wait on any protocol either: where it copies
pieces, it waits for `OnWritable` without a limit.

**Evidence.** R05's static handler sends a range through `SendFile` in pieces of 256 KB on plain
HTTP/1 (64 KB elsewhere), and between pieces waits on `OnWritable` under a write deadline of the
stall timeout. Over h2c and h3, a client that stops reading a 64 MB file is cut off after the
1 s stall timeout. Over plain HTTP/1, `OnWritable` reports room after every piece: the whole file
is queued, the deadline never set, and the client, once it reads, gets all 64 MB after 2.5 s.
`handler/static/stall_test.go`, `TestStuckClient/http/1.1`, is skipped until this lands.

**Request.** Count a queued file segment's remaining bytes in `pendingBytes` (adding them when it
is queued, taking them off as `sendfile` sends them), so that `NotifyOutput`, `WriteNoWait` and
the server-wide `MaxPendingBytes` budget see a file queued for a client as they see bytes. And,
better still, a stall bound in `SendFile` itself (a `stall time.Duration` argument or a field set
before it), so that it can send a whole range with every wait for the client bounded, and fit
need not split it.

**How fit uses it.** With the first, nothing changes in fit: the transfer's waits work on HTTP/1
too, and the test runs. With the second, `send` hands `SendFile` the whole range.

## A17: Cheaper `OnFinish` and `SetValue` on every request

**Status.** Done in fib v1.5.4 (`b39373d`), by fit's session with the maintainer's leave, as the
first option of each: a recycled Context keeps its response writer, cleared, for its next request,
and `SetValue` and `Value` take no lock (the value is set before the request goes to another
goroutine and read after). On the benchmark host, fixed and static over h2c with the access log on
gained 2.2% and 2.1% (R07e); a single-threaded micro-benchmark of `SetValue`, `OnFinish` and
`Respond` went from 105.6 to 94.2 ns.

**Problem.** fit's access log calls `SetValue` and `OnFinish` on every request it logs. Each costs
more in fib than the work it stands for:

- `OnFinish` calls `addHook`, which calls `Context.writer()`. For a response written whole, as
  `respond`'s is, the Context has no `responseWriter` yet, so the hook takes one from the global
  `writerPool` (`sync.Pool.Get`), and `recycle` resets it and puts it back. That is a pool round
  trip per request for a slot that holds one function.
- `SetValue` takes `c.mu`, which the connection's goroutine also takes, so the unlock often finds
  the lock's cache line on another core.

**Evidence.** `perf` on the benchmark host, fit's fixed response over h2c (h2load, 64 connections,
32 streams; fit on 7 cores) with the access log to `/dev/null`, at R07d's build: of the
0.51 µs a request the log costs, about 54 ns is `addHook` and the `writerPool.Get` under it, and
about 31 ns `SetValue`, mostly in `Mutex.Unlock`; `Context.recycle` goes from 2.1% of the CPU
without the log to 3.3% with it. Together about a sixth of the log's cost, on a path that serves
3.78M requests a second without the log and 2.83M with it.

**Request.** Either or both:

- Keep a Context's `responseWriter`, reset, when it is recycled, as its `cancelHooks` are kept,
  instead of returning it to `writerPool`; or keep `OnFinish` hooks in storage of the Context's
  own, so that registering one needs no writer.
- A value slot that is not behind `c.mu`: say an atomic pointer, set and read without the lock,
  since the slot is set once, before the handler runs, and read after.

**How fit uses it.** Nothing changes in fit: `observe.Track` and the dispatcher's `OnFinish` cost
less.

## A18: A response's status, and when its request arrived, without a hook

**Status.** Partly done in fib v1.5.4 (`b39373d`): `Context.Status()`, with `Retained`. Not done:
`Received`. fib reads no clock for a request unless a timeout needs it, so a read for every
request, or every read round, would cost every server for one of fit's two reads; fit keeps
reading the clock itself. Status alone is read safely only where nothing else answers, so fit counts
without a hook only a handler that declares it answers before returning (`module.Inline`:
`respond`, and the dispatcher's 404 and redirects); fixed over h2c with metrics on gained 8.5%
(R07e).

**Problem.** fit's request metrics (I34) need, for each request, the status it was answered with
and how long it took. fib gives the status only to an `OnFinish` hook, so fit registers one on
every request, with a closure that holds the time the dispatcher read when the request came in,
and reads the clock again in the hook. For a handler that has answered by the time it returns, as
`respond` and `static` have, the hook, the closure and one of the clock reads stand for nothing
fit could not read after the handler returns.

**Evidence.** On the benchmark host, fit's fixed response over h2c (h2load, 64 connections, 32
streams; fit on 7 cores), at I34's build, with the Admin API on: 3.86M requests a second without
`metrics`, 3.28M with it, 0.32 µs more CPU a request. `perf` puts about 110 ns of it in fib's hook
path (`addHook`, `responseHooks.before` and `finished`, `writeResponse`, `recycle`, and the
`sync.Pool` traffic for the writer, as A17 describes), about 60 ns in the two clock reads, about 30
to 45 ns in allocating the closure and collecting it, and about 15 ns in fit's counting. fitbench,
two rounds: fixed h2c 3.79M → 3.29M (−13%), static h2c 2.46M → 2.25M (−9%); HTTP/1.1, held by
the load generator at about 775k, and the proxy, at about 230k, do not move.

**Request.**

- `Context.Status() int`: the status of the response sent, or begun, so far; 0 before any. With
  `Retained`, a dispatcher can tell after the handler returns that the response is settled, and
  count it then, keeping `OnFinish` for handlers that answer later.
- `Context.Received() time.Time`, or a monotonic nanosecond count: when the request's head was
  read, from a clock fib reads anyway for the read round or its deadlines, however coarse, so that
  a duration takes one clock read rather than two.

**How fit uses it.** The dispatcher reads `Received` instead of the clock when a request comes in,
and after the handler returns counts a response that `Status` says is sent and is not `Retained`,
with one clock read and no hook; the proxy's responses keep the hook, which A17 makes cheaper.

## A19: A streamed request's Trailer set where its end is handed over

**Status.** Done in fib v1.5.3 (`aa7c1b0`); fit uses it from then on.

**Problem.** `BodyStream.finish` set the request's `Trailer` on the goroutine that took the body's
end off the connection. On HTTP/2 and HTTP/3 that is the connection's reader, not the handler's
goroutine, so a handler that reads the `Trailer` its request came with, as net/http lets it before
it reads the body, races with the body ending. fit's proxy reads the trailer names its client
announced as it starts, to declare them upstream.

**Evidence.** CI has failed since the M1 review; with three CPUs, as a CI runner has,
`handler/proxy` `TestTrailers/h2c` fails under the race detector: `trailerNames` reads
`Request.Trailer` while `BodyStream.finish`, called from `h2ServerConn.handleTrailers`, writes it.
Five runs in a row fail one in five with fib v1.5.2, and none with the branch.

**Change.** The trailer is kept in the `BodyStream` and becomes the request's `Trailer` only
where the body's end is handed to the handler, on the goroutine taking it: by `Read` as it returns
`io.EOF`, and before `OnBody`'s function is called with `fin`. Until then the request keeps the
`Trailer` it came with. Tests over HTTP/2 and HTTP/3, a handler reading its `Trailer` while the
body and trailer arrive, fail under the race detector without the change and pass with it.

**How fit uses it.** Nothing changes in fit: the proxy's `trailerNames` stops racing.

## A20: Client requests written and response heads read without net/http

**Status.** Done in fib v1.5.6 (`0a9339f`), by fit's session with the maintainer's leave; fit uses
it. The client writes request heads and reads response heads itself, and decodes a whole
chunked body without a trailer, producing net/http's output exactly, which tables and fuzzing
against net/http check; anything outside the common shape still goes through net/http. Writing
fit's proxied request: 1 allocation and 300 ns, against 8 and 645 ns; reading a plain response
head: 5 and 400 ns, against 13 and 1.1 µs. On the benchmark host, fit's proxy (3f25679) over
HTTP/1.1 went from 226.6k to 245.8k requests a second (+8.4%, three rounds each), at 26.0 µs of
CPU a request instead of 29.7; over h2c 235.5k to 238.1k. fib's race suite and fit's, against the
branch, pass.

**Problem.** fib's client frames every HTTP/1 request with `net/http`'s `Request.Write`
(`marshalRequest`, `marshalStreamedHead`) and reads every response head with
`net/http.ReadResponse` over a new `bufio.Reader` (`responseParser.parseHead`, and
`completeChunked` again for a chunked body). Both do much more than a proxy's request needs:
`Request.Write` sorts the header's keys, formats with `fmt.Fprintf` and grows a `bytes.Buffer`;
`ReadResponse` allocates a 4 KiB reader for a head of 100 bytes, a `textproto.Reader`, a `Header`
map and a string per field, and a `Response`. fib's server side does neither: it parses request
heads and writes response heads itself (`parseSimpleRequestHead`, `appendResponseHead`,
`appendHeaderLines`).

**Evidence.** `perf` on the benchmark host (R07f), fit's proxy over HTTP/1.1 at 2b37a8e on fib
v1.5.4: wrk, 256 connections, fit on 7 CPUs, its backend another fit on 2. fit serves 226.8k
requests a second at 29.7 µs of CPU each; nginx, the same way, 265.3k at 20.7 µs. The kernel's share
is about the same (fit 15.2 µs, nginx 17.0 µs, with 5.9 and 6.3 system calls a request); the
difference is user time, 14.5 µs against 3.6. Of fit's, fib's code and what it calls take 10.3
µs and fit's own 1.8 µs. `parseHead` is 2.23 µs a request (7.5% of all CPU), 1.38 µs of it in
`ReadResponse`, and `marshalRequest` 1.49 µs (5.0%), 1.43 µs of it in `Request.write`; between them
they make over half of the request's allocations (0.9 and 0.24 µs of the 2.1 µs in `mallocgc` and
GC assists), which the GC's background marking, another 1.3 µs, follows. Alone, on the development
Mac: `ReadResponse` as `parseHead` calls it, for a head of four lines, takes 1.0 µs, 5,015 bytes and
13 allocations; `Request.Write` for the request fit's proxy sends, 0.63 µs, 704 bytes and 8
allocations.

**Request.**

- Write an HTTP/1 request head with fib's own appender, into a buffer from `bufferpool`: request
  line, `Host`, the header's fields in map order (net/http sorts them, which no peer needs),
  framing; the checks `Request.Write` makes on names and values kept, as `appendHeaderLines` makes
  them for responses.
- Parse a response head with fib's own parser, as the server parses requests: status line, fields
  into a `Header` whose keys are canonical (one string for the whole head, sliced, as
  `parseSimpleRequestHead` does, or interned common names), `Content-Length`, `Transfer-Encoding`
  and `Connection` read as it goes; no `bufio.Reader`. `ClientResponse` keeps its shape.
- Chunked bodies decoded without a second `ReadResponse`.

Together about 3.7 µs a request, an eighth of the proxy's CPU, and most of what puts its user time
above nginx's; fib's HTTP/1 client and every caller of `Client.Do` gain, not only fit.

**How fit uses it.** Nothing changes in fit; the proxy's requests cost less.

## A21: One `epoll_ctl` per park of an event loop, not two

**Status.** Not done: the change asked for cannot save the call. `EPOLLONESHOT` disarms an item only
when `epoll_wait` on the relay delivers it, and nothing calls `epoll_wait` on the relay: Go's
runtime watches it from its own edge-triggered epoll, which learns only that it is ready. On the
benchmark host (Linux 7.0), a relay holding an instance with `EPOLLIN | EPOLLONESHOT`, watched as the
runtime watches it, reported the instance ready to the runtime's epoll for every new event, three
in a row and again after an `epoll_wait` on the relay that found the instance drained. A one-shot
relay would stay armed while the loop runs, and the runtime's poller would look at a busy loop's
instance, which is what the relay is there to stop (4.3% of the CPU in fib's own measurement, in
`poller_epoll.go`). Leaving the relay armed after a wake-up until the loop next finds work is the
other way to save calls; fib's notes measured a variant of it at 1.6% less at 20k and 50k
connections, so it would need fib's WebSocket benchmarks too, not only fit's proxy. Tried on
2026-10-21: the relay left armed after a wake-up and disarmed only when the look before parking
finds events, so that a loop that parks again with nothing to do makes neither call. On the
benchmark host, fit at cbdca26 against the same fit on that fib, three rounds each, alternating:
the proxy over HTTP/1.1 248k → 246k requests a second (−0.8%), over h2c 240k → 240k (−0.1%), at
the same CPU a request (23.15 µs → 23.12 over HTTP/1.1); fixed over HTTP/1.1 +0.9% and h2c −0.3%;
all within the noise. The calls it saves do not show in fit's throughput, so it was not kept, and
fib's WebSocket benchmarks were not needed. Left as it is.

**Problem.** An event loop with nothing to do parks in Go's netpoller through a relay epoll
instance (`epollWaiter.wait`): it polls once, arms the relay with `EPOLL_CTL_MOD` (`EPOLLIN`),
parks, and disarms it with another `EPOLL_CTL_MOD` once woken. Under a proxy's load the loops park
often, so these add system calls nginx does not make.

**Evidence.** The run of A20, with `perf stat` on fit's process: 0.48 `epoll_ctl` and 1.25
`epoll_pwait` a request (nginx: no `epoll_ctl`, 1.36 `epoll_wait`). `epollWaiter.wait` is 1.25
µs a request with its kernel time, `arm` 0.31 µs, and the polls that find nothing, in
`pollEvents`, 0.82 µs.

**Request.** Register the relay's interest with `EPOLLIN | EPOLLONESHOT`: an event disarms it, so
only arming takes a call, and the disarm after waking goes. If the look after arming that the
comment in `wait` explains is still needed, it stays. Or another way to park that costs one call.

**How fit uses it.** Nothing changes in fit.

## A22: A client connection's idle clock without a timer reset per request

**Status.** Done in fib's `main` at `7f632cb`, after v1.5.6; fit uses it from `a6d78cd` on, by
commit (rule 19). The connection's clock is `idleUntil` alone, and its timer is set only when none
is pending; one that fires finds the connection taken, idle until later (and is set again for what
is left), or idle long enough. A connection still closes `IdleConnTimeout` after it last went idle.
On the benchmark host, fit's proxy over HTTP/1.1 (ca450dd on v1.5.6, against the same with the
change): 24.85 and 24.86 µs of CPU a request against 24.64 and 24.80, about 0.13 µs less;
throughput within noise, 245.8k → 246.1k over HTTP/1.1 and 240.2k → 238.8k over h2c (three rounds
each). fib's CI on `7f632cb` (run 215) failed on two macOS tests in packages the change does not
touch (`TestRemoveUDPBindingClosesPeers/pollers-no-reuseport`, http3's `TestStreamTimeoutMidBody`);
both pass 20 times in a row alone.

**Problem.** Each time a request's response ends and its connection goes back to the pool,
`Client.idleLocked` reads the clock and calls `Timer.Reset` on the connection's idle timer, which
takes the timer's lock and moves it in the runtime's timer heap, and taking the connection stops
it again; with keep-alive that is every request.

**Evidence.** The run of A20: `idleLocked` is 0.23 µs a request, mostly `Timer.Reset`.

**Request.** Keep the idle deadline as a time on the connection, written when it goes idle, and
have one timer per client (or per host) sweep idle connections every `IdleConnTimeout` / 4 or so,
closing those past their deadline; or reset the timer only when the deadline moves by more than a
fraction of the timeout. A connection closes up to that fraction late, which `IdleConnTimeout`
allows.

**How fit uses it.** Nothing changes in fit.

## A23: `OnClose` for the connections `Engine.Close` cuts

**Status.** Done in fib v1.5.6 (`6fb6479`); fit uses it from then on.

**Problem.** `Engine.Close` on the epoll, kqueue and IOCP backends cut every connection at once
without running its `OnClose`, which the portable backend's `Close` did run. What a protocol lets
go of in `OnClose` stayed held: an HTTP/2 connection's idle timer, set for `IdleTimeout` (two
minutes by default) once its last stream ended, kept the connection, and through it the closed
engine, its task pool and the 20000-slot queues of its stream pool, until it fired. Every fit a
test starts and closes, after one h2c request, stayed in memory for two minutes.

**Evidence.** fit's CI failed on macOS in `handler/proxy` `TestStreamedBodyLimit`, h2c case
`{150000 false 200}`: the client timed out awaiting headers. Under load the same hang came back
locally in every GOMAXPROCS=2 copy of the test run 16 at a time; the goroutine dump showed the
client waiting for flow control with its first 65535 bytes sent, and fit's connection reader still
building the engine's stream pool in `newH2ServerConn`, before it had sent its SETTINGS. The
machine was swapping: one test process had grown to 4.2GB. Each start and close of fit with one
h2c request kept about 1MB (56MB under the race detector); with fib's HTTP timer sites tagged,
every timer still pending was the idle timer of a connection `OnClose` never reached. The whole
`handler/proxy` package under the race detector peaked at 5.3GB, which on a 7GB runner running
several packages at once is swapping, and stalls of seconds.

**Change.** `Close` records the connections it cuts, and runs their `OnClose` once no round
runs, before the task pools go, as their last round would have. fib's
`TestCloseRunsOnClose` (an idle connection and one whose handler is running at `Close`) and
`TestCloseLetsGoOfAnIdleHTTP2Connection` (a closed engine with an idle HTTP/2 connection is
collected) fail without the change and pass with it.

**How fit uses it.** Nothing changes in fit's code. `handler/proxy` under the race detector now
peaks at 1.8GB rather than 5.3GB and runs in 104s rather than 142s, and 16 copies of
`TestStreamedBodyLimit` at once, 400 times each, all pass, each under 510MB.

## A24: A new taskpool ring that writes none of its cells

**Status.** Done on fib's `main` as `a6d78cd`, after v1.5.6, whose CI passed on every job; fit uses
it by commit (`v1.5.7-0.20261020131351-a6d78cd9d925`, rule 19).

**Problem.** `taskpool.newTaskRing` stored every cell's `seq` with an atomic when it made the
ring: 100,000 cells for a pool at the default sizing on a machine of ten cores or more, 40,000 on
four. Under the race detector each address an atomic touches costs a sync object of a few hundred
bytes in the detector's own memory, which the Go heap does not count, so each engine's pool cost
tens of megabytes before it ran a task. Outside the detector the stores touched every page of the
queue.

**Evidence.** After A23, `handler/proxy` under `go test -race` still peaked at 1.27GB resident
(1.42GB peak footprint) on a 14-core Mac, and at 1.25GB footprint with GOMAXPROCS=4, though the
Go heap of a test such as `TestHostHeader` never passed 18MB, nearly all of it the rings. One fit
started with no traffic had a footprint of 179MB, 155MB of it the region `vmmap` names
`Sanitizer`, against 9MB of Go heap; without the race detector the same test peaked at 25MB.
`runtime.AddCleanup` probes on twelve fits started, used over HTTP/1.1, h2c and h2 and stopped,
found every closed engine collected and the heap in use flat at 3MB, so nothing was leaking.

**Change.** A cell keeps its `seq` less its index, so that a zeroed cell is already free for its
first position and a new ring writes none of its cells. fib's `TestTaskRingStartsUntouched`
checks a new ring's cells are zero and that a ring of four keeps its order and limit over 1000
laps; fib's tests pass with and without the race detector, vet passes for Linux, macOS, Windows
and FreeBSD and staticcheck for the first three. A push and a pop cost the same as before (5.0
against 5.3ns, and 142 against 142ns with four CPUs), and a ring of 100,000 is made in 82µs
rather than 263µs.

**How fit uses it.** Nothing changes in fit's code. With it, one idle fit under the race detector
has a footprint of 67MB rather than 179MB, and `handler/proxy` peaks at 540–720MB rather than
1.27–1.42GB (runs differ by about 100MB), and at 518MB rather than 1.25GB with GOMAXPROCS=4, in
the same time. What is left is what the heaviest tests hold on purpose: in
`TestStuckClientsPastMaxConns` and `TestStuckClientWithoutStallTimeout` eight downloads that are
not read fill their flow-control windows in the test's own h2c client and in fib's HTTP/3
streams, and the stream tests move 64MB each way, with the race detector's shadow of that memory
on top. Closing the idle connections of the test helper `client`'s transports at the end of each
test was tried, and changed nothing beyond the noise: fit's listener cuts them when it closes.

## A25: A per-request limit on a request body, streamed or not

**Status.** Done on fib's `main` in `ad0d175`, with its test made reliable in `cfb4f09`, whose CI
passed on every job (run 39569138260); fit uses it by commit (`v1.5.7-0.20261021080904-cfb4f09f0283`, rule 19).

**As built.** `func (c *Context) LimitBody(n int64) error`, called on the goroutine serving the
request, before the body is taken and before anything answers it; a negative `n` does nothing, and
`n` of zero allows no body. The lower of `n` and `MaxBodyBytes` (a body read whole) or
`MaxStreamedBodyBytes` (one that streams) applies. A body known to be past `n` already — a
`Content-Length` past it, a body that arrived whole and is longer, or a streamed one that has
brought more than `n` bytes — is refused at once: the body ends with `ErrBodyTooLarge`, fib answers
413 unless a response has been begun (closing an HTTP/1 connection with a lingering close; HTTP/2
and HTTP/3 refuse only the stream), and `LimitBody` returns `ErrBodyTooLarge`. Otherwise it returns
nil, and a body of no declared length (HTTP/1 chunked, HTTP/2 and HTTP/3 without content-length) is
ended past `n` with `ErrBodyTooLarge`, which `Read` and the `OnBody` callback see, as past
`MaxStreamedBodyBytes`. A request whose streamed body was ended for its size and that is let go
unanswered is answered with 413 rather than the empty 200 (this holds for `MaxStreamedBodyBytes`
too). fib's `TestLimitBody` covers HTTP/1.1, h2c and h2 over TLS, and HTTP/3, for servers that read
bodies whole, stream them, and stream them past a threshold, with declared and undeclared lengths.

**Problem.** fit's `body_limit` middleware bounds a route's request bodies below the listener's
`max_body_bytes`. It can refuse a body whose `Content-Length` declares too much, but not one of no
declared length (chunked on HTTP/1.1, or HTTP/2 and HTTP/3 without the field): the bytes reach the
handler's `OnBody` callback, which the middleware does not see, and a `Context` holds one. Such a
body is bounded only by the listener's `MaxBodyBytes` and `MaxStreamedBodyBytes`, so a route that
should take 1MB takes what the whole listener allows.

**Suggested API.** `Context.LimitBody(n int64)`, callable before the body is taken: past `n` bytes
fib ends the body with an error the handler's `OnBody` sees (as it does past
`MaxStreamedBodyBytes`), and answers 413 itself when no response has begun; a `Content-Length`
past `n` is refused at once. The lower of `n` and the connection's limits applies.

**How fit would use it.** `body_limit` calls `c.LimitBody(max_bytes)`, returns without calling the
next handler when it reports an error (fib has answered), and drops its own `Content-Length` check.

## A26: More than one `OnCancel` callback on a Context

**Status.** Done on fib's `main` in `ad0d175` (with A25; CI passed on `cfb4f09`); fit uses it by
commit (`v1.5.7-0.20261021080904-cfb4f09f0283`, rule 19).

**As built.** `Context.OnCancel(fn func(error))`, its signature unchanged, keeps every callback and
runs them in the reverse of the order they were registered. Each still runs once, on the engine's
handler pool, never after the response is written, and at once on a request already ended;
registering one once the response is written does nothing. The first is a field, the rest a slice
behind a pointer that a recycled Context keeps, so neither one callback nor several allocate. fib's
`BenchmarkOnCancel` (a registration and a recycle, on the benchmark host, 10 alternating runs): one
callback 7.00 → 7.48ns, the residual being the hooks' extra word cleared on recycle; two 10.4 →
14.4ns, where before the second replaced the first; no allocations before or after. fib's tests
cover several callbacks on a request whose connection is cut, and a recycled Context.

**Problem.** `Context.OnCancel` keeps one callback: a second replaces the first. A middleware that
must hear of a client leaving, as fit's `concurrency_limit` must to give a request's place back,
loses its callback when the handler registers its own, as fit's proxy does for every request.
fit's test `TestConcurrencyClientGone` failed that way: the place stayed taken after the client
hung up.

**Stopgap in fit.** The middleware waits on `Context.Context()` with `context.AfterFunc`, asked for
only once the handler has returned with the request retained, and stopped when the response is
sent. On fit's micro-benchmark that path costs a context and its cancel machinery per retained
request; a cancelled one costs a goroutine too.

**Suggested API.** `OnCancel` keeps every callback registered, and runs them in the reverse of the
order they were registered, as the response hooks do; one callback stays as cheap as today (a
field, with a slice only for a second).

**How fit would use it.** `concurrency_limit` registers `OnCancel` beside `OnFinish` before the
handler runs, and no longer asks for the request's context.

## A27: A hook that transforms a response body as it is written

**Status.** Done on fib's `main` in `fc7ec5e`, made by fit's session with the maintainer's leave;
fit uses it by commit (`v1.5.7-0.20261021111325-fc7ec5e327d4`, rule 19). fib's `http`, `http3` and middleware race tests pass on the benchmark host, `go vet`
and staticcheck pass for linux, darwin, windows and freebsd, and fib's root package fails there
only in its UDP and socket-buffer tests, as it does on `main` in the same container.

**Problem.** fit's `compress` middleware (I46) must compress responses whichever way the handler
writes them. fib's only hook that sees a body is `OnResponse`, and registering it holds a response
written through the ResponseWriter methods whole until the handler is done: without a bound, and
without streaming. The proxy streams every response past 64 KB, and server-sent events through
it; holding them would break rules 5, 7 and 11.

**Evidence.** `holdsWhole` in `http/response_writer.go` holds every write once an `OnResponse`
hook is registered (`hooks.whole`); nothing limits `w.buf`, and `Flush` does nothing for such a
response.

**As built.** `Context.OnBodyFilter(fn func(status int, header http.Header) BodyFilter)`. `fn` runs
as the header is settled, in turn with the OnHeader hooks, may change the header, and returns a
`BodyFilter` (`Filter(p) ([]byte, error)`, `Close() ([]byte, error)`) or nil. Every part of the
body goes through it as it is written: `Write`, `WriteNoWait`, `ReadFrom` (which then copies rather
than sendfiles); `Flush` and `FlushError` hand over what a filter that is also a `BodyFlusher`
holds back; `Finish` sends what `Close` leaves. A response sent whole (`WriteResponse`, `Respond`)
is filtered whole, and its hook sees the body's length as its `Content-Length`. A filtered response
goes without `Content-Length`; HEAD and statuses without a body are not filtered. Filters
registered on one response run in turn. fib's `TestBodyFilter`, `TestBodyFilterFlush` and
`TestBodyFilterChainAndSkips` cover HTTP/1.1 and h2c. `bench/microbench.sh` on the benchmark host,
10 alternating runs, `cfb4f09` against it: `BenchmarkServerKeepAlive`, `ServerKeepAliveHooked`,
`StreamRespond` and `StreamAccessLog`, no slowdown and the same allocations.

**How fit uses it.** `compress` registers an `OnBodyFilter` that decides from the status and the
header, sets `Content-Encoding`, `Vary` and a weak `ETag`, and returns a streaming zstd, brotli or
gzip encoder.

## A28: Upgrade a request the handler retained, after it returned

**Status.** Done on fib's `main` in `929924e`, made by fit's session with the maintainer's leave;
fit uses it by commit (`v1.5.7-0.20261021130553-929924e17392`, rule 19).

**Problem.** A proxy can switch its client's request to WebSocket only once the upstream has
answered 101, with the subprotocol and extensions it chose, which the proxy learns in the fib
client's callback, after its handler has returned. `Context.Upgrade` refused a request whose
handler was no longer running; waiting for the upstream in the handler would block a worker.

**As built.** `Upgrade` and `Connect` also take a request the handler retained, before anything
answered it, from any goroutine. On HTTP/1 the switch takes the connection's parser lock: what the
client sent while the request waited (the parser keeps it while the request is busy) is the
tunnel's first data, a round that read meanwhile hands its bytes to the tunnel, and the last
`Release` no longer carries the connection on to another request. HTTP/2 and HTTP/3 streams switch
under their own locks, as before; the DATA that came first is queued, bounded, in the stream's
tunnel. fib's `TestLateUpgradeHTTP1`, `TestLateUpgradeHTTP2`, `TestCcTunnelLateUpgrade` and
`TestLateUpgradeAfterAnswer`.

**How fit uses it.** The proxy retains a request that asks to switch, sends the handshake
upstream, and calls `Upgrade` in the callback, with the upstream's answer.

## A29: A client request whose 101 hands over its connection as a tunnel

**Status.** Done with A28 (`929924e`).

**Problem.** fib's client closed a connection on a 101 before the callback ran: a proxy had no way
to keep the connection the upstream switched.

**As built.** `Client.StartUpgrade(req, handler, callback)`. On a 101 the connection leaves the
client, no longer counted against `MaxConnsPerHost`, and becomes a tunnel,
`ClientResponse.Tunnel()`, whose handler opens once the callback returns, with what followed the
101 queued. Any other answer is an ordinary response. A request that would go out on an HTTP/2
connection fails with `ErrNotUpgradable`. fib's `TestClientStartUpgrade` and
`TestClientStartUpgradeHTTP2`.

**How fit uses it.** `upstream.Pool.SendUpgrade` sends the handshake through the upstream's pool,
with its dial, TLS and limits.

## A30: Extended CONNECT from the HTTP/3 client

**Status.** Done with A28 (`929924e`).

**Problem.** I48's tests open WebSockets over h3 entries, and no client fit could use sent an
extended CONNECT over HTTP/3.

**As built.** The HTTP/3 client sends a CONNECT whose header has `:protocol` as an extended CONNECT
(RFC 9220), as net/http's HTTP/2 transport does. fib's `TestClientExtendedConnect`.

## A31: A callback when an HTTP/2 or HTTP/3 tunnel's unsent output drains

**Status.** Made on 2026-10-24 as suggested, fib `70f76c8`, on fib's `main` since 2026-10-24: `Tunnel.NotifySendable`
is `Connection.NotifyOutput` over HTTP/1.1, and over HTTP/2 and HTTP/3 runs fn once what the
stream's flow control holds back is down to half of limit, or with an error once the stream ends.
fib's `ConnectProxy` uses it in place of its goroutine. Over HTTP/3 a stream has room for one such
callback at a time.

**Problem.** A relay holds one side's reads while the other has too much unsent, and resumes them
once it drains. Over HTTP/1 `Connection.NotifyOutput` says when, with nothing waiting; over HTTP/2
and HTTP/3 a tunnel only has `WaitSendable`, which blocks a goroutine for the while.

**Evidence.** fit's proxy relays a WebSocket that came in over h2 or h3 to an HTTP/1.1 upstream;
when its client reads slowly, one goroutine per held tunnel waits in `WaitSendable` (fib's own
`ConnectProxy` does the same).

**Suggested API.** `Tunnel.NotifySendable(limit int, fn func(error)) bool`, as
`Connection.NotifyOutput`: when more than limit is unsent, run fn once no more than half is, or
with an error once the tunnel ends, and report true.

**How fit would use it.** The relay registers it in place of the goroutine, which goes.

## A32: A request body streamed from its header, picked per request

**Status.** Done (`0bd2447` on fib's `main`), made by fit's session.

**Problem.** fit streams a request body to its handler only past 64 KB (`StreamRequestBodyThreshold`),
so that ordinary bodies arrive whole and can be retried and mirrored. A gRPC call's body has no
length and comes in small messages, and a client of a bidirectional or client-streaming call may
wait for an answer to its first message before it sends the next: the proxy's handler then never
runs. fib's HTTP/2 client also dropped every `TE` field, and gRPC servers expect `te: trailers`.

**Evidence.** I49's `TestGRPCBidiStreaming`, with the hook below taken out of fit's listener, stalls
until its 10 s deadline on its first answer, over h2c and h2 upstreams alike.

**As built.** `Config.StreamRequestBodyAtHeader func(*http.Request) bool` in package `http` (HTTP/1
and HTTP/2) and in package `http3`: with `StreamRequestBody`, it is called once for each request
with a body still to come, and a request it picks runs its handler at once, its body streaming
through `OnBody` whatever the threshold. HTTP/3 cannot tell at the header whether a body follows
that declares no length, so a picked request there streams even if its body is empty. A nil
function costs a nil check, and only for requests with a body. The HTTP/2 client sends
`te: trailers` when the request's `TE` lists `trailers`, the one value HTTP/2 allows, and drops any
other. fib's `TestStreamRequestBodyAtHeaderH2`, `TestStreamRequestBodyAtHeaderH1`,
`TestH2ClientSendsTETrailers` and http3's `TestStreamRequestBodyAtHeader`.

**How fit uses it.** The listener picks gRPC calls (HTTP/2 or HTTP/3 POSTs of `application/grpc` or
a subtype of it), and the proxy sends them upstream with `TE: trailers`.

## A33: A peer's end seen while reads are held is not lost

**Status.** Done (`9ab22e8` on fib's `main`), fixed by fit's session.

**Problem.** A connection whose reads are held when its peer sends and then ends its side never
hears the end: the round that saw the end stalled the read and dropped the end, whose edge-triggered
event was spent, and the read the release handed back took the data and stopped at a short read,
before reaching the end. The connection stayed open, and `OnClose` never ran. A read deferred
behind queued output lost the end the same way.

**Evidence.** I50's `TestTCPHangUp`: a client that writes and closes while fit still dials its
upstream, holding the client's reads, left the upstream waiting for 10 s; fib's
`TestHoldReadsFromOpenThenHangup` reproduces it with a hold from `OnOpen`.

**As built.** The connection keeps the end owed (`hupOwed`) with the stalled or deferred read, and
the round that next reads is handed both. fib's `TestHoldReadsFromOpenThenHangup`.

**How fit uses it.** `l4` holds a client's reads from `OnOpen` until its upstream has opened, and
holds either side's for the other's backlog.

## A34: A UDP peer's own idle timeout, or none

**Status.** Done (`11de9eb` on fib's `main`), made by fit's session.

**Problem.** fib closes a UDP listener's peer that has been silent for `Config.UDPIdleTimeout`, one
value for the whole engine (60 s by default), which also bounds the peers of HTTP/3, whose QUIC
idle timeout must stay below it. A udp service's session has the service's own `idle_timeout`, which
may be longer, and fit's listeners share one engine across reloads, so the engine's value cannot
follow the config.

**Evidence.** I51's `TestUDPSessionsExpire` and an `idle_timeout` above a minute: without a way out
of the engine's sweep, a session would end at 60 s whatever the service says.

**As built.** `Connection.SetUDPIdleTimeout(d)` on a UDP listener's peer: `d > 0` replaces the
engine's timeout for that peer (looked at as often as the engine's sweep runs), zero goes back to
the engine's, and a negative value keeps the peer until it is closed. It costs an atomic load per
peer per sweep. fib's `TestUDPPeerIdleTimeout`.

**How fit uses it.** `l4` sets -1 on each udp session's client side and closes the session with its
own timer, as it does a TCP relay.

## A35: A connection's peer address replaced, as a PROXY header gives it

**Status.** Done (`530d222` on fib's `main`), made by fit's session.

**Problem.** A listener behind a load balancer that sends the PROXY protocol learns the client's
address from the header, but fib's HTTP handler takes a request's `RemoteAddr` from the
connection's peer, which is the load balancer, and nothing could change it.

**Evidence.** I52's `TestProxyProtocolHTTP`: the upstream's `X-Forwarded-For` must name the client
of the header, which only the connection's own address can carry into the request.

**As built.** `Connection.SetRemoteAddrPort(ap)`: from then on `RemoteAddrPort` reports `ap` and
`RemoteAddr` a `*net.TCPAddr` of it, in place of the socket's; it is called by the handler that
reads the header, before the connection reaches the one that serves it. It reuses the packed peer
address a connection already keeps and a flag bit, so a connection is no larger; UDP connections
and invalid or zoned addresses are left alone. fib's `TestSetRemoteAddrPort`.

**How fit uses it.** `l4.AcceptProxy` wraps the HTTP (and TLS) handler of a listener with
`proxy_protocol`, and `l4` sets it on a tcp listener's connection, so `ip_hash` and the PROXY
header it sends on name the client.

## A36: An idle timeout for SOCKS and CONNECT relays

**Status.** Done (`4f1c3e9` on fib's `main`), made by fit's session.

**Problem.** A relayed SOCKS CONNECT and a `ConnectProxy` tunnel stayed open as long as both peers
kept their connections, with nothing passing: rule 10 asks for an idle timeout on every exchange
with the outside, and fit's own tcp relays have one.

**Evidence.** I53's `TestSOCKSIdleTimeout` and I53b's `TestConnectIdleTimeout`: without it, a
client that connects and goes quiet holds two sockets until the peers time out on their own.

**As built.** `socks.Config.IdleTimeout` and `ConnectProxyConfig.IdleTimeout`: a relay that carries
nothing either way for that long closes both sides; zero or less keeps the old behaviour. Each relay
keeps the time it last carried something, an atomic store per callback, and one timer that looks
at it, from the reply (or the tunnel's open) until a side closes. fib's `TestRelayIdleTimeout` and
`TestConnectProxyIdleTimeout`.

**How fit uses it.** `l4.NewSOCKS` and the `forward_proxy` handler set it from the rules'
`idle_timeout` (5 minutes by default).

## A37: `ConnectProxy` answers from its dial's callback

**Status.** Done (`4f1c3e9` on fib's `main`), made by fit's session.

**Problem.** `ConnectProxy.ServeHTTP` waited on a channel for its dial, on the goroutine serving
the request, which is a fib worker: rule 1. A destination slow to answer held a worker for up to
the dial timeout, and enough of them stalled every request on the engine.

**Evidence.** Its own documentation said so ("its handler waits for the dial"); I53b serves CONNECT
on fit's listeners, which share one task pool with every route.

**As built.** `ServeHTTP` retains the request and returns; the dial's callback opens the tunnel with
`Context.Connect`, or answers 502, 504 or 400, and releases it (`Connect` on a retained request
after its handler returned is A28's). fib's `TestConnectProxyDoesNotWait` holds the dial until the
handler has returned.

**How fit uses it.** The `forward_proxy` handler is a `ConnectProxy` whose `Allow` checks the client
and the destination, and whose `Dial` is `l4.Rules.Dial`, which refuses a host name whose address
the rules refuse.

## A38: An HTTP/1 response to a request whose body failed says the connection ends

**Status.** Done (`86071b8` on fib's `main`), made by fit's session.

**Problem.** On HTTP/1, when a streamed request body fails (it grows past its limit, is misframed,
is held too long or is cut), fib ends the connection once the response is out, since the rest of
the body is never read. But the response's head did not say so: `commit` and `writeHTTP1` set
`Connection: close` only for the request's own `Connection: close`, the response's, or a server
draining. A client was told the connection stays open, kept it, and sent its next request on a
connection that was closing, which reset it.

**Evidence.** fit's `TestBodyOverNetwork` (`middleware/limit`) failed on CI's Linux runner (run
39777797515): after a 1 MiB chunked body refused with 413, Go's client sent the next POST on the
same connection and got `connection reset by peer`. On the benchmark host it failed about 10 times
in 1,500 runs on one, two and four CPUs.

**As built.** `Context.bodyFailed` reports a streamed body that failed, and both places that write
an HTTP/1 response's head close the connection for it. fib's `TestLimitBodyEndedPastTheLimitCloses`
reads, with net/http's parser, the 413 fib writes for a handler that leaves such a request
unanswered and the 413 a handler writes itself, and wants `Connection: close` on both; without the
change the first has none. With it, fit's test passed 1,500 runs out of 1,500.

**How fit uses it.** Nothing to call: `body_limit`'s refusals, and any route's answer to a request
whose upload failed, now tell the client to open a new connection.

## A39: A cheaper read round for a client connection's response

**Status.** Not done, and dropped: items 1 and 2 were made and save no measurable CPU, so fib
keeps neither. On a fib branch that was not pushed, one commit let a read round's uncork wait for
the lock the next pass of `process` takes anyway, and another read into a buffer kept per P (with
a `linkname` into the runtime) rather than one borrowed from `bufferpool`; tests, the race
detector, vet and staticcheck passed for the four systems. fib's `BenchmarkReadRound` for a client
round went 1.701 → 1.684 µs (noise), and the profile showed the uncork's saving partly back in
`process` and the per-P buffers costing about what the pool calls did: about 0.06 µs a request.
Item 3 was not tried.

With fit's own share (`fad911f`: the open exchanges as a list through the exchanges rather than a
map; `be8cf0c`: the `Forwarded` element and a whole body's reader kept in the exchange; both kept),
on the benchmark host on 2026-10-23, fit's `main` (4aa8196) against those on fib's change, 3
alternating rounds: the proxy over h2c 235.4k → 236.2k requests a second and
25.88 → 25.64 µs of CPU a request; over HTTP/1.1 242.6k → 242.1k and 23.72 → 23.63. Both within
the noise. The open set without its map saves 0.05 µs, not 0.14, since its shard lock stays.

So the 1.65 µs below is not overhead that can be cut from the round: the blocking client paid for
the same work, waking for the upstream's response and reading it, in Go's netpoller and scheduler,
which the attribution charged to it only in part. Where the blocking path's 2.7 µs comes from is
not explained by any one function; it is spread thin over the h2 server, fit and the GC, as the
cache misses of handing an exchange from one core to another would be. That was not measured.

**Problem.** Every response fit's proxy gets from an upstream costs a full read round of fib's
engine on the upstream connection, on top of the client's own work: the poller wakes for it and
re-arms (`epollWaiter.wait`, `arm`, `pollEvents`, `runLoop`), hands the connection to a worker
(`submitReady`, the taskpool), and the worker runs the round (`process`, `readLoop`), which
borrows a read buffer from `bufferpool` and gives it back, corks the connection at the start
because the engine coalesces writes, and uncorks it at the end under the connection's lock
(`uncork`, `foldCorkedLocked`, `flushLocked`). On a client connection the cork buys nothing: what
`OnData` writes in the round goes to another connection, the client's, and the only send on the
upstream connection is the next request, which `Client.release` may hand it during the round. The
round is the same for every response, a 12-byte one included, and the proxy pays it once per
request over HTTP/1.1 and h2c alike.

**Evidence.** An experiment on fit's branch `exp/blocking-quota` (not merged; report and data in
`bench/results/exp-blocking-quota/`, the CPU profile in its `profile/`) proxied h2c through a
minimal blocking client of fit's own, which reads and writes its upstream connections on the
handler's goroutine through Go's netpoller, and compared it with fit's async path through fib's
client. On the benchmark host (fitbench `proxy` over h2c, 7 server CPUs, 3 alternating rounds),
the blocking path served 250.2k requests a second against 235.0k (+6.3%, 98.7% of nginx's
253.5k), at 23.2 µs of CPU a request against 25.9. It is no way forward, since it blocks the
handler's goroutine and gives up drain, cancellation and streaming, but it shows what the async
path pays.

`perf record` of the fit server (`-F 1999 -g`, 5 s inside the measured window, two runs of each),
each sample charged to its nearest fit or fib frame from the leaf, user-space samples only (the
kernel's time is the same in both, 14.0 against 14.1 µs a request), in µs per request:

| | async | blocking | async − blocking |
| --- | ---: | ---: | ---: |
| The upstream client: fib's `Client` / fit's own, Go's net read and write included | 2.93 | 2.81 | +0.12 |
| fib's engine for connections (pollers, read rounds, send queue, bufferpool, syscall wrappers) | 3.21 | 1.57 | **+1.65** |
| fib's HTTP/2 server and `Context` | 1.95 | 1.57 | +0.38 |
| fit's exchange | 0.46 | 0.18 | +0.28 |
| GC, in the background | 0.59 | 0.31 | +0.28 |
| fib's taskpool | 0.99 | 0.86 | +0.12 |
| Everything | 26.11 | 23.40 | +2.71 |

So the client's own parsing and framing are not the gap; the engine's handling of the upstream
connection is. With the blocking path fib's engine serves only the client connections, and of the
1.65 µs it costs more with the async path, the largest parts are the poller's wait and re-arm
(`epollWaiter.wait` +0.14, `pollEvents` +0.12, `runLoop` +0.09, the relay's callback +0.05,
`arm` +0.04), the syscall wrappers (`rawSockIO6` +0.29, `sys.Read`/`Write` +0.10, which the
blocking path pays in Go's own wrappers instead), the read buffer (`bufferpool.Get` +0.11,
`Put` +0.08), the uncork (+0.14, with `flushLocked` +0.03) and the round itself (`process` +0.06,
`readLoop` +0.05). The rest of the gap is fit's (its exchange and allocations) and is fit's to
trim.

A21 already tried leaving the relay armed after a wake-up, which saved calls but no throughput;
this request is about the work around each round rather than the calls that park the loop.

**Request.** Make the round a client connection runs for each response cheaper; which of these
pays is fib's to measure:

- **No cork for a client connection's round**, or a cork that costs nothing when nothing was
  sent during the round: `uncork` could see that, without the lock, before folding and flushing.
- **No pool round trip for the read buffer**: the buffer never outlives the round (`OnData`'s
  data is valid only during the call), so a buffer owned by the worker, or a stack of them per
  poller, would do, without growing an idle connection.
- **Fewer hand-offs for a short response**: for instance, a poller that finds several client
  connections ready hands them to one worker together, or a worker that ends a client round
  looks for the next ready client connection before parking.

**How fit uses it.** Nothing changes in fit. It is measured with `bench/ab.sh -scenarios proxy`
over HTTP/1.1 and h2c, by the CPU a request; the profile above is the baseline, and the target is
most of the 1.65 µs.

## A40: Body filters aborted when their response ends without its body; no length after a filter

**Status.** Made by fit's session, `3998953`, on fib's `main` since 2026-10-23 with a fix after it,
`b5d406a`, met in I77: a whole response sent while the request's body is still arriving, more of it
left than the server will throw away, says Connection: close. Released in v1.6.0, which fit
uses.

**Problem.** Two gaps in fib's body filters (A27), met by I67's cache, which keeps a copy of a
response as it goes through a filter that changes nothing:

1. A `BodyFilter` whose response ended without its body ending was dropped without a word: a
   response whose client went in the middle of it, or whose write failed, one retained and
   cancelled, a response to HEAD, and the filters after one whose `Close` failed. A filter that
   holds something cannot give it back: the cache's copy of the body counts against a bound on
   what all the copies hold, and compress's in-flight place and encoder. compress gave its place
   back in `OnCancel`, which does not run once a response whose write failed has been written:
   after 1024 such responses (`max_in_flight`), nothing would be compressed again.
2. A hook that runs after one that returned a filter was given the `Content-Length` of the body
   before that filter, and for a response sent whole fib added it back for each hook. The cache,
   run after compress, took it for the length of what it saw, found the compressed body short of
   it, and kept nothing.

**Evidence.** I67's `TestClientGone`: with a client gone in the middle of a streamed response, the
cache's bound kept 2 KB for good, over HTTP/1.1 and h2c, as neither `Close` nor `OnCancel` came.
`TestCompressed`: behind compress, no compressed variant was ever kept.

**As built.** `BodyAborter`, an optional interface of a `BodyFilter`: `Abort(err)` is called in
place of `Close`, once, with why, when the `Context` ends with filters still open
(`Context.ended`, so for every kind of stream), when a response to HEAD drops its filters, and
for the filters after one whose `Close` fails. Once a hook has returned a filter, the hooks after
it are given no `Content-Length`. fib's `TestBodyFilterAbort` and
`TestBodyFilterLengthAfterFilter` cover both, over HTTP/1.1 and HTTP/2.

**How fit uses it.** The cache's copy and compress's filter implement `Abort`, which gives back
what they hold; compress no longer registers `OnCancel`. The cache trusts a `Content-Length` it is
given as the length of the body it copies.

## A41: A response's header held back while an asynchronous hook runs

**Status.** Made on 2026-10-24 as suggested, fib `76c0275`, on fib's `main` since 2026-10-24. One difference: the
response of `Upgrade` or `Connect` passes over the hook, since it goes at once. Proxy-Wasm's
response callbacks waited for it ([decision 018](decisions/018-proxy-wasm-subset.md)), and with
A46 fit makes them since I81 ([decision 023](decisions/023-proxy-wasm-response.md)), as below,
except that a local response sent once the response has begun fails it, the status being fixed.

**Problem.** A middleware that must decide on a response's header with work it cannot do on the
goroutine settling it, as a WebAssembly plugin's `proxy_on_response_headers` (which fit runs on a
pool of its own, rule 4), has no way to hold the header back. `OnHeader`, `OnBodyFilter` and
`OnResponse` all run where the header is settled and must decide there; `OnResponse` holds the
response, but whole and without bound, and only until the handler is done.

**Evidence.** I72: the Proxy-Wasm Go SDK's `http_headers` example adds its response headers in
`OnHttpResponseHeaders`, which fit cannot call without running the plugin on a fib worker.

**Suggested API.** `Context.OnHeaderAsync(fn func(status int, header http.Header, resume func(err error)))`:
fn runs where the header would be settled, and the header does not go until `resume` is called,
from any goroutine, with the header as fn's caller left it (nil), or with an error that fails the
response. Meanwhile what the handler writes is held: whole responses as they are, a streamed body
up to the response's 64 KB bound, past which `WriteNoWait` reports above and `OnWritable` waits for
the resume and the drain, and `Write` waits as it would for a slow client. A response whose client
goes meanwhile ends as one cut short does, and `resume` then does nothing.

**How fit would use it.** The wasm middleware registers it for a Proxy-Wasm plugin, hands
`proxy_on_response_headers` to its pool with the status and header, and resumes once the call
returns, the plugin's changes made; a local response it sends replaces the response.

## A42: The HTTP/3 server sends a round's datagrams in one batch

**Status.** Done (`a34c5db` on fib's `main`), made by fit's session. On the
benchmark host, 3 alternating rounds of 10s: cache-hot over HTTP/3 from 308k to 639k requests a
second, 22.4 to 10.8 µs of CPU a request, all of it GSO's (with GSO off the gain is gone). fixed
over HTTP/3 measured 2-4% lower in four comparisons. That was the host's noise, not the change.
In fixed every round is one datagram, so the batch path never runs: a perf profile of fixed with
`a34c5db` has no sample under `SendBatch` or sendmmsg, and 7,738 under `syscall.Sendto`, which is
7.4% of fit's CPU, as without it. On a quiet host (2026-10-24, http/1.1 first) fixed
over HTTP/3 is 1800k against 1798k requests a second, −0.1%, at 3.77 µs a request on both sides,
while cache-hot gains +107%. Runs on a busy host dip to 1.1-1.6M at 4.1-4.5 µs a request, and the
dips land on either build: swapping A and B moved the "regression" to the other side. Nothing in
fib needs fixing. fitbench with `-protocols h3` alone checks the h3 listener before fit's UDP
listener is up and fails every run, so put http/1.1 first.

**Problem.** `quic.sendDatagrams` sends a round of more than one datagram with one call when its
`PacketConn` is a `quic.BatchSender`, and `fib.Connection.SendBatch` sends a batch with one system
call (sendmmsg, with UDP GSO where it can). The HTTP/3 client hands quic its `fib.Connection`, and
gets that. The server hands quic an `http3.peerPath`, which has `Send` alone, so every datagram the
server sends is a system call of its own, and a packet of its own through the kernel's UDP and
netfilter paths.

**Evidence.** The [v1.0.0 report](https://github.com/lesismal/fit/blob/3658ae9/bench/results/v1.0.0-report-2026-10-23.md): fit's cache-hot
over HTTP/3, a 4 KiB response, answers 309k requests a second against nginx's 490k, at 22.4 µs a
request against 14.1. A perf profile of that run on the benchmark host has 63.5% of fit's CPU under
`syscall.Sendto`, reached from `quic.sendDatagrams` through `http3.(*peerPath).Send`, most of it in
the kernel (`udp_sendmsg` 52%, netfilter 10%). fixed over HTTP/3 spends 7% there, proxy over HTTP/3
more.

**Suggested API.** None new: `func (p *peerPath) SendBatch(datagrams [][]byte) error { return
p.peer.c.SendBatch(datagrams) }`, so that the server's path is a `quic.BatchSender`.

**How fit would use it.** As it is: every HTTP/3 listener sends through it. fit measures cache-hot,
fixed and proxy over HTTP/3 before and after.

## A43: Fewer wakeups and goroutine switches for HTTP/2 over TLS

**Status.** Done (`5a02929` on fib's `main`), made by fit's session: the TLS
layer holds what a corked connection sends and seals it as one record when the cork comes off
(`fib.CorkHolder`), where every frame was sealed into a record of its own under the connection's
lock. On the benchmark host, 3 alternating rounds of 10s: fixed over h2 from 1.64M to 3.52M
requests a second (h2c 3.82M), 3.65 to 1.97 µs of CPU a request; cache-hot over h2 +6.4%; h2c
unchanged.

**Problem.** A connection's work under TLS is handed between goroutines far more often than without
it. fit answers fixed over h2 at 43% of its rate over h2c, spending 3.80 µs a request against 1.83,
and leaves 0.8 of its 7 CPUs idle while doing it. The crypto is not the cost: AES-GCM is about 1%
of its CPU.

**Evidence.** The v1.0.0 report's runs, and perf on the benchmark host over 5 seconds of each:

| | h2 (TLS) | h2c |
| --- | ---: | ---: |
| requests | 8.1 M | 19.2 M |
| system calls per request | 0.39 | 0.11 |
| `epoll_pwait` per request | 0.13 | 0.013 |
| context switches | 68,453 | 1,826 |
| CPU migrations | 1,503 | 2 |

The profile has writes going through `http.(*h2Flusher).RunTask` (28% of CPU) rather than inline,
and some spinning (`runtime.procyield`) in `Context.writeResponse`. nginx answers h2 faster than
h2c.

**Suggested API.** None new: that h2 over fib's TLS writes and flushes as h2c does, inline from the
goroutine that answers when it can, so that a round of responses goes out in one write without a
task of its own, and the poller is woken no more often per request than without TLS.

**How fit would use it.** As it is: every h2 listener. fit measures fixed, static and proxy over h2
before and after.

## A44: The client turns a request away past `MaxPendingPerHost` without walking its queue

**Status.** Done (`ee1a859` on fib's `main`), made by fit's session; fit is on it. On the
benchmark host, fit's proxy over h2c at 256×32 (8,192 requests in flight, `max_conns` 4,096,
`max_pending` 1,024) went from nothing but 503s to 194k successful responses a second; at the
harness's default load, proxy over HTTP/1.1 and h2c is unchanged (`bench/ab.sh`, within noise).

**Problem.** Past `MaxPendingPerHost`, `overPendingLocked` counted the waiting requests by
dropping those that had ended (`pendingLocked`), walking the host's whole queue, about
`MaxPendingPerHost` requests, under the client's one lock, for every request it then turned away.
Past the bound almost every request is turned away, and the same lock is taken by the connections'
responses (`release`) and settled dials (`dialed`), on the client engine's event loops. The lock
was held nearly all the time; the event loops waited behind thousands of goroutines in `enqueue`,
responses stopped coming back, dials expired, and the upstream requests in flight froze.

**Evidence.** The [2026-10-23 sweep](https://github.com/lesismal/fit/blob/3658ae9/bench/results/sweep-report-2026-10-23.md): fit's proxy fell
to 77k successful responses a second at 256×32 over h2c (nginx 206k), 19k at 1,024×32, and none at
all from 4,096×32. Rerun on the host with a goroutine dump at 22 s: at 256×32, 3,071 goroutines in
`Client.enqueue` waiting for `Client.mu`, and an event loop in `Client.dialed` waiting for it too;
at 4,096×32, 13,957 and two event loops. fit's `fit_upstream_requests_in_flight` stayed at 8,182
and 19,080 for 20 s, and not one response was a 2xx.

**Suggested API.** None new: the host counts the requests that end while they wait
(`hostPool.ended`, through `clientRequest.waitingIn`, settled once by whichever of the request's
end and its leaving the queue comes first), so the bound is checked in constant time; the queue
is swept only once most of it has ended.

**How fit would use it.** As it is: every HTTP/1.1 upstream with `max_pending`. fit also answers
503 before building a request whose pool already holds `max_conns` plus `max_pending` requests
(`upstream.Pool.Saturated`), so that turning one away costs one counter read.

## A45: A peer's end that comes with a read the round stops short is not taken for the end of its data

**Status.** Done (`9f99ea5` on fib's `main`), fixed by fit's session.

**Problem.** A read round that is handed the peer's end with its read (the end owed by A33, or a
fresh one) can stop reading before the socket is empty: the handler holds reads from `OnData`, as a
relay does for the other side's backlog, or the connection's own write budget fills. It then
decided what to do with the end by whether reads were held *after* the read: when the hold had
been lifted meanwhile, on another goroutine, or the stop was the write budget's, which holds
nothing, it closed the connection with `io.EOF`, and what the peer had sent and was still in the
socket was lost.

**Evidence.** fit's `TestTCPHangUp/upstream`, a backend that writes 1 MB and closes, failed on
macOS in CI twice (runs 39776469190 and 40042387673): the client read 606,208 bytes, then the end.
On macOS's loopback the client takes fit's output so fast that the l4 relay's hold on the upstream
is lifted within the round. fib's `TestStalledRoundThenHangup`, an echo past a 16 KiB watermark to
a peer that has sent 64 KiB and ended, loses 16 KiB of it on Linux every time without the fix.

**As built.** The round records that its read stopped short (`roundStalled`), and then owes the
end, as for a hold, whatever the hold says by then: the read handed back takes the rest and then
the end.

**How fit uses it.** As it is: `l4` relays, and anything that holds reads or has a write
watermark.

## A46: A body filter whose work is done elsewhere

**Status.** Done on fib's `main` (`a88c75d2`). Proxy-Wasm's response body and trailer callbacks
(I81, [decision 023](decisions/023-proxy-wasm-response.md)) are built on it.

**Problem.** A middleware that transforms a response body with work it may not run on the goroutine
writing the response, as a WebAssembly plugin's `proxy_on_response_body`, which fit runs on a pool
of its own (rule 4), has no filter for it. An `OnBodyFilter` filter runs on the goroutine writing
the body and returns its output there, and its `Close` must return the end of the body there too.
A41 holds the header while a call is made elsewhere, but not the body, nor its end.

**Evidence.** I81: the Proxy-Wasm Go SDK's `http_body` example holds the response's body until its
end and then replaces it; fit cannot call it, nor `proxy_on_response_trailers` at the end, without
running the plugin on a fib worker.

**As built.** `Context.OnBodyFilterAsync(fn func(status int, header http.Header) AsyncBodyFilter)`
registers a hook that runs where an `OnBodyFilter` hook would. The filter's
`FilterAsync(p []byte, end bool, trailer http.Header, done func(out []byte, err error))` takes each
part of the body and calls `done`, from any goroutine, with what goes out in its place, or an error
that fails the response; `p` is the filter's until then, and `out` is sent or copied before `done`
returns. One call is made at a time. What is written meanwhile is held, up to 64 KB, and goes to the
next call whole: past that `Write` waits, `WriteNoWait` reports above, and `OnWritable` runs once
what is held has gone through the filter and the client has taken its output; the filter's output
is paced by the client the same way, the next call waiting for it. `Finish` hands the end to the
last call (`end` true), which is given the trailer, never nil, to change; the response is retained
until it comes back, and a handler that returns without finishing hands its last hold over. A
response sent whole, or held whole by `OnHeaderAsync`, goes through in one last call. Synchronous
filters registered inside it run as the body is written, those outside it on its output. A filter
that is a `BodyAborter` is aborted when the response ends without its end. Tests cover each way a
response is written over HTTP/1.1 and HTTP/2, with calls that come back later, in place or that hold
the body to its end, beside `OnHeaderAsync` and synchronous filters on either side; HEAD, a failing
call, a client going while `Write` waits, and a nil filter. The race detector, vet and staticcheck
for linux, darwin, windows and freebsd pass.

**How fit uses it.** The wasm middleware registers one for a Proxy-Wasm plugin that exports
`proxy_on_response_body` or `proxy_on_response_trailers`: each call is queued for the plugin
instance that has the request's context, `proxy_on_response_body` runs with what the plugin holds,
and the last call runs `proxy_on_response_trailers` with the trailer, then closes the context.
## A47: A streamed request body passed on without needless copies

**Status.** Made on 2026-10-25 by fit's session, on fib's `main` (`309a6cd4`).

**Problem.** Proxying an upload, fit hands fib's `BodyStream` a body piece as the peer's bytes
arrive and the upstream takes them. Two copies stood between the two. A `BodyStream` whose
callback was still busy, which on HTTP/2 is every piece handed to the handler pool, buffered what
came meanwhile by appending into a buffer of its own: from nothing, a copy at a time, and left to
the collector once handed on. `Pusher.Write` copied every piece into its queue before sending it,
even when the queue was empty and the piece could go as it was.

**Evidence.** fit's W4 HTTP/2 proxy upload on the benchmark host put 20% of fit's CPU in
`BodyStream.push`'s copying. With both copies gone, 1 MiB uploads rose from 2748 to 4742 requests
a second (+73%), the slowest response from 200ms to 62ms, and HTTP/1.1 uploads from 6957 to 8300
(+18%), with peak memory lower.

**As built.** A `BodyStream`'s buffers come from `bufferpool`; the one handed on comes back as the
next buffer or as a spare, and both return to the pool once the body is done with them. A
`Pusher.Write` piece that nothing waits ahead of goes to a sink with room as it is, and is copied
only when it has to wait.

**How fit uses it.** As it is: `handler/proxy`'s upload path, which passes a streamed body on
without gathering it.

## A48: A whole response's body taken from the pool, and a buffered request body not copied

**Status.** Made on 2026-10-31 by fit's session, on fib's `main` (`46827ea7`); HTTP/2's give-back in `d3707ca7`.

**Problem.** fib `861689c9` started a connection's read round at 16 KiB, which halved fit's W1
memory and with it the heap the collector paces itself by: over the same 1.06 GB/s of allocation
the collector ran 56% more often, and W1 over HTTP/1.1 lost 3%. Two of the largest allocations of
a proxied request were copies fib's client made for a moment: a response that arrived whole had
its body copied out of the parser's buffer into one of its own size, 18% of the bytes allocated,
and a request body that was bytes already was read into a copy before it was framed, 9%.

**Evidence.** W1 at 500 over HTTP/1.1 on the benchmark host, before and after, with fit's
runtime counters: allocation 1,064 to 776 MB/s, collections 29% fewer, the collector's CPU 2.63% to
1.84%, throughput +3.0% (27.25 to 26.53 µs a request), peak memory 57-65 to 55-60 MiB.

**As built.** A response that arrived whole with a body of up to 4 KiB has it copied into a
buffer from `bufferpool`. `ClientResponse.TakeBody` hands the body over with its ownership and
says whether it is such a buffer; `Context.WriteResponseOwned` sends a body from the pool and gives
it back once the send path has done with it, or leaves it to the collector where the send path
keeps a body by reference (HTTP/1 past 4 KiB, and the tail HTTP/2's windows hold back). `BodyBytes` keeps its promise of bytes
that are never reused. A request whose `Body` is a `NewBufferedBody` is taken as its bytes: HTTP/1
copies them into the request's framing at once, and HTTP/2 copies them before sending.

**How fit uses it.** `handler/proxy` sends the client's whole request body upstream as a
`NewBufferedBody` of `Context.Body`, which stays put until the exchange is over, and passes a
whole upstream response on with `TakeBody`, then `WriteResponseOwned` when the body is from the
pool.

**HTTP/2, `d3707ca7`.** `46827ea7` left an HTTP/2 response's pooled body to the collector, as a
stream keeps its body by reference. Each was a buffer taken from the pool and not returned, so the
1 KiB size class ran dry and the next `Get` of that size allocated: one allocation a request under
W1 over h2, which the profile laid on fib's request framing. HTTP/2's framing copies the body, so
the stream gives the buffer back before `respond` returns, unless the windows keep a tail of it
back, which still goes to the collector (the stream, at 1024 bytes, has no room to remember the
buffer). W1 at 500 over h2 against `6bd106d9`: +1.3% (28.63 against 29.00 µs a request),
allocation 677 from 850 MB/s, collections 25% fewer, the collector's CPU 1.36% from 1.65%;
HTTP/1.1 within noise.

## A49: A UDP peer opened toward an address on a listener's socket

**Status.** Done, fib `96a2331`, on fib's `main` since `80c7f76`, which fit moved to in I108. An earlier version of this entry named a commit `4febcdf5` on fib's local `main`, with the asynchronous API below; no such commit was pushed, and what was built is the synchronous one under "As built".

**Problem.** A UDP listener's peer becomes a connection only once it has sent a datagram, and a
dialed UDP connection has a socket, and so a local port, of its own. Hole punching needs the
opposite: a socket bound once, whose port the NAT has mapped and a STUN server has seen, sending
first to an address that has sent nothing yet, then hearing from it on the same port. A TURN
server needs the same from each allocation's relayed address, which sends to the peers its client
permits, whether or not they have written first. Neither can be done with fib's API: a second
socket is a second mapping, and the hole it punches is not the one the peer was told about.

**Evidence.** ICE (RFC 8445, section 7.2) sends its connectivity checks from the base of each
candidate, the very socket the candidate was gathered on, and TURN (RFC 8656, section 11) relays
a Send indication's data from the allocation's relayed transport address.

**Suggested API.** Open a peer on one of a binding's UDP sockets toward an address:

```go
// OpenUDPPeer returns the connection for addr on binding i's UDP socket (the
// one bound to local, or the binding's only one when local is not valid),
// opening it with handler if the address has not sent yet. Its datagrams then
// go to it as any peer's do, and its Send sends from the listener's socket.
func (e *Engine) OpenUDPPeer(i int, local, addr netip.AddrPort, handler Handler) (*Connection, error)
```

The peer is the listener's like any other: the binding's idle timeout, `SetUDPIdleTimeout`,
`NotifyWritable` and `OnClose` apply, and a peer already open for the address is returned as it
is. Opening it does not block and sends nothing.

**As built.** `Engine.OpenUDPPeer(binding int, addr netip.AddrPort) (*Connection, error)` (fib
`96a2331`, `udp_peer.go`): the peer gets the binding's handler and its `OnOpen`, as if it had sent
first, and is opened on the first socket of the binding's address; with `ReusePort` its replies may
arrive on another socket, which opens a connection of its own for the same address, so a protocol
that opens peers keys them by address, as fib's `webrtc` and `turnserver` do. It waits for the
socket's event loop, so it must not be called from a callback that loop runs (a UDP peer's
`OnOpen`, `OnHangup`); it reports `net.ErrClosed` once the engine stops or the binding drains, and
an error for an index that names no UDP binding or an address of the other family. Called from
`OnData` on a worker, as `turnserver` does, the wait breaches fit's rule 1;
[A56](#a56-a-turn-server-that-never-waits-on-a-worker) asks for the TURN server not to wait.

**How fit uses it.** Through fib's `webrtc` packages: `webrtc/turn/turnserver` speaks from each
allocation's relayed address to its permitted peers with it (I87, [decision 029](decisions/029-webrtc.md)),
and `webrtc/ice` sends its checks from the socket it gathered on.

## A50: QUIC DATAGRAM frames

**Status.** Requested on 2026-11-01, for fit's P2P milestone ([decision 025](decisions/025-p2p.md)).

**Problem.** A UDP flow carried over QUIC must stay unreliable and unordered: on a stream, one
lost packet holds up every datagram behind it, and a game or a voice call's late datagram is worse
than a lost one. fib's `quic` has no DATAGRAM frame (RFC 9221).

**Suggested API.** `Config.MaxDatagramFrameSize` advertises the `max_datagram_frame_size`
transport parameter; `Conn.SendDatagram(b []byte) error` queues one DATAGRAM frame, which is
never retransmitted, and is dropped (with an error) when it does not fit the peer's limit or the
connection's window; a `DatagramHandler` with `OnDatagram(c *Conn, data []byte)` receives them.
HTTP/3 datagrams (RFC 9297) and CONNECT-UDP (RFC 9298) can build on it later.

**How fit would use it.** `p2p` sends each UDP flow's datagrams as DATAGRAM frames with a varint
flow ID in front.


## A51: A packet device's descriptor on the poller

**Status.** Requested on 2026-11-01, for fit's VPN milestone ([decision 026](decisions/026-vpn.md)).

**Problem.** A TUN device is a descriptor that is neither a socket fib accepted nor one it dialed:
`/dev/net/tun` on Linux, a `PF_SYSTEM` socket on macOS, `/dev/tun` on FreeBSD. Each read returns
one IP packet and each write takes one, and both can be made non-blocking. fib has no way to put
such a descriptor on its poller, so fit would have to read it on a goroutine of its own, blocking
in `read`, against rule 1, and pay a goroutine switch for every packet.

**Evidence.** A VPN node moves every packet of its overlay through the device; wireguard-go and
Tailscale read theirs on dedicated goroutines, and cite the switch as a cost they batch around
with `IFF_VNET_HDR` offloads.

**Suggested API.** Attach a descriptor the caller opened, set non-blocking, to the engine:

```go
// AttachPacketFD puts fd on one of the engine's pollers as a connection whose
// reads and writes keep packet boundaries: OnData gets one packet a call, and
// Send writes data as one packet. A write the device refuses (EAGAIN or
// ENOBUFS) drops the packet and counts it, rather than queueing it. The
// connection owns fd from then on and closes it on Close.
func (e *Engine) AttachPacketFD(fd int, maxPacket int, handler Handler) (*Connection, error)
```

The connection is a connection like any other: `OnClose`, `HoldReads`, statistics, the engine's
`Close`. It has no remote address. epoll and kqueue first; Windows has no such descriptor for
Wintun and is not needed.

**How fit would use it.** `vpn/tun` opens the device, sets it up, and attaches it; the node's
handler routes each packet `OnData` hands it and sends the peers' packets with `Send`.

## A52: A WebSocket connection's transport: a forced close, and its address

**Status.** Requested on 2026-11-01, for the LLM feature's roles ([decision 028](decisions/028-llm-and-tunnel.md)).
Done, fib `fd94050` (on fib's `main`): `websocket.Connection.Abort(err)` ends a connection at once, without the
close handshake, dropping what is queued, and `OnClose` follows with 1006 and err; `RemoteAddr()` reads the peer's
address on either side (nil once the connection has closed, so fit keeps it from the open). Since I226 the mesh
links abort a dead or slow peer on both sides and take its address from `RemoteAddr`; the listener's map and the
dialer's hook are gone.

**Problem.** The LLM feature's mesh links are WebSockets of fib's. A link whose peer is dead, or so far
behind that a ping has waited 30 seconds for its pong, must be dropped at once. `Connection.Close`
sends a close frame, which queues behind everything still unsent, so the socket of a peer that
reads nothing stays open until the engine's write queue limit or the kernel gives up.
`websocket.Connection` does not expose the `fib.Connection` under it, nor a close that skips the
handshake, nor its remote address on the dialing side.

**Evidence.** `llm/internal/wire/conn.go`: the listener keeps a map of its binding's
`fib.Connection`s by remote address, filled by a wrapper around the WebSocket handler, and looks a
link's up by its upgrade request's `RemoteAddr`; the dialer catches its `fib.Connection` through
`DialerConfig.Dial`. Both are stopgaps, within the rules, that this request replaces.

**Suggested API.**

```go
// Abort closes the connection at once, without the close handshake, dropping
// what is still queued; OnClose follows with err.
func (c *Connection) Abort(err error)

// RemoteAddr returns the peer's address, on either side.
func (c *Connection) RemoteAddr() net.Addr
```

**How fit would use it.** `wire.Conn.forceClose` calls `Abort` on both sides, and the listener's
map and the dialer's hook go.

## A53: Backpressure on a WebSocket connection's sends

**Status.** Requested on 2026-11-01, for the LLM feature's roles ([decision 028](decisions/028-llm-and-tunnel.md)).
Done, fib `fd94050` (on fib's `main`): `WriteMessageNoWait` and `WritePreparedMessageNoWait` report `above` past
`Config.PendingWriteLimit` / `DialerConfig.PendingWriteLimit` (64 KiB by default), `OnWritable` runs once the queue
falls to half of it, and `HoldReads` holds reading, pings included. Since I226 a mesh link above its limit holds the
streams that feed it and, for at most a quarter of the shorter of its ping interval and slow timeout, its reads,
until `OnWritable`. The tunnel's WebSockets move to it in I227.

**Problem.** `websocket.Connection.WriteMessage` queues whatever it is given and never says how
much waits, and the handler cannot hold a connection's reads. The LLM feature's wire protocol bounds
each stream with a credit window (256 KiB), so a link's queue is bounded by its streams' windows
and its replies, but nothing ties a link's own queue to the producers that fill it: a peer that
reads slowly is found only by the ping that waits behind its queue (30 seconds by default), and
until then the queue grows to the engine's `MaxWriteQueueBytes`.

**Evidence.** `llm/internal/wire/conn.go` and `session.go`: `ConnConfig.SlowTimeout` closes a link
whose ping waited too long; streams pace themselves with credits (`Stream.TrySend`, `OnCredit`,
`Release`), but calls' replies and pushes do not wait for anything.

**Suggested API.** As `fibhttp.Context` has for responses (A2):

```go
// WriteMessageNoWait queues a message as WriteMessage does, and reports above
// when more than the connection's limit is now queued.
func (c *Connection) WriteMessageNoWait(op Opcode, payload []byte) (above bool, err error)
// OnWritable runs fn once, when the queue falls to half the limit, or with an
// error when the connection ends; it reports false when it is below already.
func (c *Connection) OnWritable(fn func(error)) bool
// HoldReads stops, and resumes, reading the connection.
func (c *Connection) HoldReads(hold bool)
```

**How fit would use it.** A link above its limit stops granting credit to the streams that feed it
and holds its reads, until `OnWritable`; the slow timeout stays as the last resort. The tunnel's web proxies and console socket, which frame WebSocket themselves over a
`fib.Connection` (`tunnel/internal/transport/ws`) to have `HoldReads` and `NotifyOutput`, move to
fib's `websocket.Connection`.

## A54: A raw QUIC endpoint on an engine's UDP binding

**Status.** Requested on 2026-11-01, for the tunnel's roles ([decision 028](decisions/028-llm-and-tunnel.md)).

**Problem.** The tunnel's links may run over QUIC, one bidirectional stream a link, with an ALPN of
their own: not HTTP/3. fib's `http3.ServerHandler` puts QUIC on a UDP binding for HTTP/3 only; for
any other protocol, a caller of `http3/quic` must itself route each datagram to its connection by
connection ID, bound the handshakes under way, retire connections and their IDs, and drive the
connections' timers.

**Evidence.** `tunnel/internal/transport/quic/listen.go` and `conn.go` do all of that on the
engine's UDP binding, duplicating part of `http3.ServerHandler`. They follow the rules, as a
stopgap this request replaces; a client that migrates is not followed (its connection idles out).

**Suggested API.** A `quic.Endpoint` that is a `fib.Handler` for a UDP binding, taking a
`*tls.Config` and a `quic.Config`, with `OnConn(func(*quic.Conn))` for each connection accepted, and
`Dial(engine, addr, tlsConfig, config, done)` for the client side; the demultiplexing, handshake
bounds, migration and timers inside it, shared with `http3.ServerHandler`.

**How fit would use it.** The tunnel's QUIC listener and dialer become a few lines over it, and
follow migrating clients.

## A55: TURN over TCP and TLS

**Status.** Requested on 2026-11-01, for fit's TURN server ([decision 029](decisions/029-webrtc.md)). Done, fib `97201b6`, on fib's `main` in `84a67f7`, which fit moved to in I111.

**Problem.** fib's `webrtc/turn` speaks TURN over UDP only: its `FiveTuple` has no transport, and
`turnserver` listens on a UDP binding. A client on a network that lets only TCP, or only TLS on
port 443, through cannot reach the server, and those clients are why WebRTC services run TURN at
all. Decision 025 planned allocations over UDP and TCP to the server.

**Evidence.** RFC 8656 section 3.1 has a client reach its server over UDP, TCP or (D)TLS, with UDP
relayed in every case; browsers list `turn:host?transport=tcp` and `turns:host:443` servers, and
coturn and pion serve both.

**Suggested API.** The core takes a transport in `FiveTuple` (UDP or a stream) and frames STUN
and ChannelData out of a stream (ChannelData padded to four bytes over a stream, RFC 8656 section
12.5); `turnserver` serves a TCP binding, and a TLS one through `fib/tls`, with the same handler:
a connection is one client, its allocation freed when it closes. A bound on a stream's buffered
bytes, and an idle timeout before the first Allocate.

**How fit would use it.** `webrtc.turn.listen` takes `tcp` and `tls` addresses with a certificate,
as listeners do.

**As built.** `FiveTuple.Transport` (UDP or TCP, TLS being TCP to the core), `FrameLen` for a stream's STUN and padded ChannelData, `ClientConfig.Stream` for the client; `turnserver.Server.StreamHandler()`, served on a `fib.Binding{Network: "tcp"}` or wrapped in `fibtls.NewServer(cfg, ...)`, and `ListenTCP`/`ListenTLS`; `Config.MaxStreamMessage` (8 KiB) and `Config.StreamIdleTimeout` (30s, checked every sweep). A connection is one client, its allocation freed when it closes; the listening bindings are the caller's to remove.

**How fit uses it.** `webrtc.turn.listen_tcp` and `listen_tls`, each one TCP binding of the listeners' engine serving `StreamHandler()`, the TLS one through `fibtls.NewServer` with certificates from `webrtc.turn.tls.certificates`, loaded by `tlsmgr` and watched as a listener's; `max_stream_message` and `stream_idle_timeout` (I111).


## A56: A TURN server that never waits on a worker

**Status.** Requested on 2026-11-01, for fit's TURN server ([decision 029](decisions/029-webrtc.md)). Done, fib `74100b2`, on fib's `main` in `84a67f7`, which fit moved to in I111.

**Problem.** `turnserver` runs the core in the `OnData` of the datagram that asks, on a fib
worker, and from there binds relayed addresses and opens peers with calls that wait: an Allocate
calls `AllocateRelay`, which calls `Engine.AddBinding` (fib's binding lock, which a binding being
removed holds while it waits for its loops, then a bind and a wait for the loops to take the new
socket), up to once a port in a range that is taken; a datagram to a peer that has not spoken
first calls `Engine.OpenUDPPeer`, which waits for the socket's event loop. A busy loop or a binding
being removed elsewhere stalls the worker, and every other datagram behind the core's one mutex,
which every allocation shares.

**Evidence.** `webrtc/turn/turnserver/turnserver.go` at `80c7f76`: `allocateRelay` (`AddBinding`
under `s.mu`), `conn` (`OpenUDPPeer` from `flush`, called by `OnData`); `relay.Close` already moves
`RemoveBinding` to a goroutine for this reason.

**Suggested API.** The core asks for a relay asynchronously, `AllocateRelay(t, user, ipv6,
done func(Relay, error))`, answering the Allocate when `done` runs (its retransmissions meanwhile
dropped); `turnserver` binds on a bounded pool of its own, or keeps a few relays bound ahead.
`OpenUDPPeer` gets an asynchronous form, as `Dial` has, or `turnserver` sends a peer's first
datagram with a `sendto` on the relay's socket and lets the reply open the peer. The core's
mutex split by allocation, so that relaying for one does not wait for another.

**How fit would use it.** As it does now, with no change: the breach of rule 1 recorded for I87
goes.

**As built.** `ServerConfig.AllocateRelay(t, user, ipv6, done)` is asynchronous; the core is safe for concurrent use, a lock per allocation and its tables in 64 shards; `turnserver` binds relayed addresses and opens peers on goroutines of its own fed by a bounded queue (`Config.SetupWorkers`, 4, and `SetupQueue`, 1024), a full one refusing the allocation with 508 or dropping the datagram, which `Server.Unsent()` counts.

**How fit uses it.** As before, with nothing to change: the breach of rule 1 recorded for I87 is gone. `Unsent()` is `fit_turn_dropped_total{reason="unsent"}` (I111).


## A57: A TURN server's limits and hooks

**Status.** Requested on 2026-11-01, for fit's TURN server ([decision 029](decisions/029-webrtc.md)). Done, fib `bf669ce`, on fib's `main` in `84a67f7`, which fit moved to in I111.

**Problem.** Rule 11 bounds every resource, and the core bounds allocations, but an allocation's
permissions are a map that grows with every CreatePermission (each lasting five minutes) and its
channels with every ChannelBind up to 4096: a client with credentials can make the server keep
memory without bound. `PeerAllowed` sees an address and not its port, so a server cannot allow
peers on its own address only on its relay ports, which relaying between two clients of the same
server needs while its other ports stay closed to the relay. And a host sees only the bytes
`OnRelay` reports: no event when an allocation is made or freed, nor when a request is refused
and why, which metrics and logs need.

**Evidence.** `webrtc/turn/server.go` at `80c7f76`: `createPermission` and `channelBind` add to
`a.perms` and `a.chans` with no count; `ServerConfig.PeerAllowed func(netip.Addr) bool`;
`OnRelay` is the only hook.

**Suggested API.** `ServerConfig.MaxPermissions` and `MaxChannels` per allocation (refused with
508, as RFC 8656 section 9 allows); `SendAllowed func(peer netip.AddrPort) bool`, checked when
data is relayed to a peer; `OnEvent func(Event)` with the allocation's user and 5-tuple for
allocated, refreshed, freed (and why: deleted, expired, closed) and refused (with the error code),
and auth failures; `Server.Stats()` with allocations, permissions and channels held.

**How fit would use it.** `webrtc.turn` gets `max_permissions` and `max_channels`, a default that
allows the server's own address on its relay ports alone, and counters in `/metrics` and lines in
the `webrtc` logger for each event.

**As built.** `Limits.MaxPermissions` and `MaxChannels` per allocation, refused with 508; `PeerAllowed func(netip.AddrPort) bool`, asked with port 0 on CreatePermission and with the peer's port on ChannelBind and every datagram relayed either way, in place of the suggested `SendAllowed`; `Server.HoldsRelay(addr)`; `ServerConfig.OnEvent` (allocated, refreshed, freed with its reason and traffic, refused with its code, auth failed); `Server.Stats()`.

**How fit uses it.** `max_permissions` and `max_channels` (64 each); a peer check that allows `relay_ip` and `public_ip` on the ports the servers hold relays on (`HoldsRelay`) and on ports `allowed_peers` names with them, never on fit's other ports; `OnEvent` counted in `/metrics` and logged by the `webrtc` logger at debug; `Stats()` as gauges (I111).


## A58: A TURN server changed in place, and drained

**Status.** Requested on 2026-11-01, for fit's TURN server ([decision 029](decisions/029-webrtc.md)). Done, fib `496301d`, on fib's `main` in `84a67f7`, which fit moved to in I111.

**Problem.** A config reload must not drop what is unchanged (decision 028), and a server being
removed should let its allocations end rather than cut them. The core's lifetimes, nonce lifetime
and allocation quotas are fixed when it is made, and `turnserver.Close` frees every allocation at
once. fit swaps what the core reads through functions (`Auth`, `PeerAllowed`, `OnRelay`) without
a restart, but a change of a lifetime or a quota makes a new server, and the allocations held are
lost: browsers then restart ICE.

**Evidence.** `turn.ServerConfig` is copied into the `Server` by `NewServer`; `turnserver` has
`Close` and nothing between it and running.

**Suggested API.** `Server.SetLimits(Limits)` for the lifetimes and quotas, applied to the next
request (an allocation past a lowered quota kept until it ends); `Server.Drain()`, which refuses
new allocations with 508 and lets the held ones refresh until `Close`, and `turnserver.Shutdown(ctx)`,
which drains, waits until none is left or ctx ends, then closes.

**How fit would use it.** A reload changes lifetimes and quotas in place; a changed address or
realm starts the new server beside the old one, which drains for the listeners' drain timeout,
as a listener a reload removed does.

**As built.** `turn.Limits`, embedded in `ServerConfig`; `Server.SetLimits`, `Limits` and `SetAuth`, from the next request on; `Server.Drain()`, and `turnserver.Server.Shutdown(ctx)`, which drains, waits until no allocation is left or ctx ends, and closes.

**How fit uses it.** A reload changes the quotas, caps and lifetimes with `Core().SetLimits` and the users and secret with `SetAuth`; a change of the addresses starts the new server beside the old one, which `Shutdown` drains for fit run's `-shutdown-timeout` (`app.Host.DrainTimeout`); a change of the realm, relay addresses, nonce secret or stream bounds on the same addresses still closes the old server first, since the two cannot share an address (I111).


## A59: A dial from a chosen local address and port range

**Status.** Requested on 2026-11-01, for fit's WebRTC proxy ([decision 029](decisions/029-webrtc.md)). Done, fib `3655193`, on fib's `main` in `84a67f7`, which fit moved to in I111; a fix for Windows, `63b38d4` (a dial from a local port skips one held on another address), with its test `749189e`, is in `9824c68`, which fit uses.

**Problem.** `webrtc.proxy` relays each peer address to its media server from a UDP socket of its
own, which `Engine.DialWithHandler` opens. The kernel picks its local address by the route and its
port from the whole ephemeral range. Media servers on a private network often sit behind a
firewall that admits one source address and a port range, and a multi-homed host may need the
relays to leave from the interface on the media servers' network. The TURN server binds a range
itself with `AddBinding`, which fit cannot use for a socket per peer without a binding each.

**Evidence.** `dialRequest` has a network, an address, a timeout and a handler; nothing names a
local address, and the socket is bound only by `connect`.

**Suggested API.** `Engine.DialWith(DialOptions{Network, Addr, LocalAddr netip.AddrPort, PortMin,
PortMax uint16, Timeout, Handler}, done)`: the socket is bound to `LocalAddr`, trying ports
`PortMin`-`PortMax` from a random start when the port is 0 and a range is set, before it
connects, all on the loop as the dial is now; `EADDRINUSE` on every port fails the dial.

**How fit would use it.** `webrtc.proxy` gets `relay_ip`, `port_min` and `port_max` for its
sockets toward the media servers, as `webrtc.turn` has for its relayed addresses.

**As built.** `fib.DialOptions{Network, Addr, Timeout, Handler, LocalAddr netip.AddrPort, PortMin, PortMax uint16}` and `Engine.DialWith(opts, done)`: the socket is bound without SO_REUSEADDR, a range searched from a random port, and a range with no port free fails the dial with an error matching `fib.ErrNoLocalPort`; the local address fixes the family.

**How fit uses it.** `webrtc.proxy.relay_ip`, `port_min` and `port_max`, checked when the config loads; each relay dials its media server with `DialWith`, and a range with no port free drops the peer address, counted as `fit_webrtc_proxy_dropped_total{reason="no_port"}` (I111).

## A60: Header blocks passed through a proxy as lines, both ways

**Status.** Requested on 2026-11-03, for the HTTP/1.1 API workload (W1) of the load test plan
(`bench/results/plan-2026-11-03/report.md`, "What is left"). Done on fib branch `perf/header-blocks`;
fit's proxy uses it on its branch `perf/hdr-passthrough`. Neither is on `main` yet.

**Problem.** A request proxied over HTTP/1 had its header built into a map four times over: fib's
server parsed the client's head into `Request.Header`, the proxy edited that map, fib's client
gathered, sorted and wrote it out again, read the upstream's response head into another map, the
proxy dropped the hop-by-hop fields from it, and fib's server gathered, sorted and wrote that one
out. At 500 in flight on six CPUs fit spent 61k cycles a request in user space against nginx's 26k;
the header maps, the sorts and the two marshals were about a fifth of fit's CPU.

**Evidence.** pprof of W1 at 500 in flight (`fit` on fib `3664a1e`): `fastRequest` 5.5% (its
`collectRequestFields` 2.5%, `appendCollectedFields` 1.6%), `parseResponseHead` 3.5%,
`Proxy.outgoing` 3.4%, `appendResponseHead` 1.8%, `removeHopByHop` 1.2%, of which the map
iteration, `sortHeaderFields`, hashing and inserts were most.

**Suggested API.** The request's field lines as they arrived on `Context`; a client request that
takes a pre-framed block of field lines for its header; a client response that hands over its field
lines in place of a map; and a server `Response` that writes field lines as they are.

**As built.** `Context.RequestHeaderBlock() string`: the field lines of an HTTP/1 request as they
arrived, each ended by CRLF, Host among them, names in the client's case (`""` over HTTP/2 and
HTTP/3, and for a head fib leaves to `net/http`); it does not follow changes to `Request.Header`.
`Client.StartFramed(req, Framing{HeaderBlock []byte, ResponseHeaderBlock bool}, callback)`:
`HeaderBlock` is written as it is after the request line, Host and Content-Length, in place of
`req.Header`, with no User-Agent of the client's own (it must not hold Host, Content-Length,
Transfer-Encoding or Trailer); a request that goes out on HTTP/2, with a streamed body, or through
`net/http` has its fields added to `req.Header` instead. With `ResponseHeaderBlock`, a response head
fib reads itself comes as `ClientResponse.HeaderBlock() string`, every line as it arrived, with a nil
`Header`; one over HTTP/2, or left to `net/http`, has its map as before. `Response.HeaderBlock []byte`
is written after `Header`'s fields on HTTP/1, unsorted and unchecked (no framing fields), with no
`Date` of fib's when it holds one; over HTTP/2 and HTTP/3, and when an `OnHeader` or `OnResponse`
hook may change the header, its fields are added to a copy of `Header`, and an `OnFinish` hook is
handed `Header` alone.

**How fit uses it.** A route whose proxy no middleware wraps (`module.Unwrapped`, which the route
compiler calls) passes an HTTP/1 request's header on from `RequestHeaderBlock` (`outgoingFramed`):
it drops the hop-by-hop fields, those Connection names, Content-Length, Host and the client's
forwarding fields, matched without regard to case, and appends `X-Forwarded-For`, `-Proto`, `-Host`,
`Forwarded` and the trace's `Traceparent`; a client that is a trusted proxy, a request with Expect
or Trailer, a gRPC call and a mirrored route keep the map path. Every HTTP/1 client's response but
HEAD's asks for the upstream's head as lines, which go on through `Response.HeaderBlock` without the
hop-by-hop fields, those Connection names and Content-Length, with the sticky cookie after them; a
304, and a body that streams, go back to a map. The lines keep the order and case they came in, and
the upstream's Date. A/B on W1 at 500 in flight, three rounds each: the request side +5.6% requests
a second over HTTP/1.1 (24.69 to 23.37 µs a request), the response side +4.0% more (23.37 to 22.41);
h2c within noise, peak memory unchanged.


## A61: An RTSP server's UDP bindings removed

**Status.** Requested on 2026-11-03, for fit's streaming role ([decision 030](decisions/030-media-auth-and-pages.md)).
Done on 2026-12-07 as the suggested `Server.CloseUDP` (fib task M2-T03, decision D003), fib `main`
at `2f3a50e`; fit moves to it once fib's CI has passed on that commit.

**Problem.** `media/rtsp`'s `Server.ListenUDP(engine)` adds two UDP bindings to the engine, the
server's RTP and RTCP ports, so that a SETUP may take RTP/AVP over UDP. Nothing removes them: the
binding indices stay unexported, and the server has no `Close`. fit's streaming role starts an RTSP
listener again when a reload changes its settings, and stops it when the config leaves it out; on
the shared engine, each of those would leave two sockets bound for the life of the process, and the
next `ListenUDP` on the same ports would fail.

**Evidence.** `serverUDP` keeps `rtp` and `rtcp`, the indices `AddBinding` returned, and no method
reads them back; `Server` has `ListenUDP` and `UDPPorts` and nothing that ends the bindings or the
routes of the UDP sessions.

**Suggested API.** `Server.CloseUDP() error`: removes the two bindings and forgets the routes, ending
the sessions set up over UDP; `ListenUDP` may be called again after it. Or `ListenUDP` returning
the binding indices for the caller to remove.

**How fit would use it.** `streaming.rtsp` gets `udp_rtp` and `udp_rtcp` (the RTP and RTCP ports);
the listener calls `ListenUDP` when it starts and `CloseUDP` when a reload restarts it or the role
stops. Until then the listener takes RTP over TCP alone: a SETUP asking for UDP is answered `461`,
and ffmpeg and most players set up again over TCP.

**As built.** `rtsp.Server.CloseUDP() error` removes the RTP and RTCP bindings with
`Engine.RemoveBinding`, closing their sockets and the UDP peers sessions sent from, clears the
address and SSRC routes, and ends the sessions set up over UDP by closing their RTSP connections, as
`Shutdown` does (a player reconnects, and gets RTP over TCP or `461` until `ListenUDP` again).
Sessions over TCP are left alone. A second `CloseUDP`, or one without `ListenUDP`, returns nil; one
after the engine stopped returns the engine's error, its bindings being gone already. `ListenUDP`
may be called again once it returns, on the same ports. A SETUP that `CloseUDP` overtakes is
answered `461`. fit's listener calls `ListenUDP` when it starts and `CloseUDP` when a reload
restarts it or the role stops.


## A62: A proxied HTTP/1.1 upload moved by splice(2)

**Status.** Requested on 2026-11-04, for W4's proxied uploads (`bench/results/plan-2026-11-04b/report.md`,
"Proxied uploads over HTTP/1.1"). Done on fib's `main` at `60d67aa` (`v1.6.1-0.20261104101432-60d67aa22f8d`); fit's proxy uses it by
default, and fit is on that commit.

**Problem.** A proxied upload passed through user space twice: fib's server read it out of the client's
socket, and fib's client wrote it into the upstream's, whose send buffer took fresh pages the kernel
zeroes first. W4 (1 MiB POSTs through fit to nginx over HTTP/1.1, 100 in flight, fit on six CPUs) cost
fit ~620 µs of CPU a request, 87% of it in the kernel, against Caddy's ~588.

**Evidence.** perf on fit's CPUs during W4 (fit `ca704c3`, fib `07ee9e0`): `_copy_to_iter` 22.5% (the
receive copy), `kernel_init_pages` 17.1% (zeroing the upstream's send-buffer pages, from `tcp_sendmsg` →
`sk_page_frag_refill`), `_copy_from_iter` 5.0%.

**Suggested API.** A way to move the rest of a request body from the client's connection to the upstream
connection fib's client sends it on, with `splice(2)` through a pipe: Linux only, plaintext HTTP/1.1 on both
sides, a body framed by its `Content-Length`, falling back to the copy for everything else.

**As built.** `fib.Connection.SpliceTo(dst, fib.Splice{Begin, Read, Written}) error` moves the next n
bytes that arrive on a connection to `dst`'s socket through a pooled pipe (128 KiB, at most 256 per
poller), with `SPLICE_F_NONBLOCK|SPLICE_F_MOVE`, never waiting: from the source's next round its reads go
to the splice instead of `OnData`; `Begin`, on that round, sends `dst` what goes ahead and says how many
bytes to move; a full pipe pauses the source's reads as a hold does, and `dst`'s drain resumes them;
exactly n bytes are moved, and what follows them reaches `OnData`. `Read` hears the source's side end,
before its last bytes are handed on, and `Written` the destination's; a source that fails closes `dst`,
and a destination that fails leaves the source's reads held. It refuses (`ErrSpliceUnsupported`,
`ErrSpliceBusy`) off Linux, for a connection with a layer such as TLS, or with no pipe free, and the caller
copies. `fibhttp.Context.SpliceBody(w *BodyWriter, fallback func()) bool` offers a streamed HTTP/1 body
framed by its `Content-Length` to the request `w` is the body of; fib's client takes it up on an HTTP/1
connection it can splice to — the bytes the server had read already go first, by an ordinary write, then
exactly the rest by splice — and otherwise calls `fallback`, once, before it wants any of the body, for the
caller to push it through `OnBody` as before. The server ends the body as it would one it read, and parses
the request pipelined behind it; a body whose upstream failed is handed back to be read and dropped, or
the connection closed past 256 KB, as a body nothing took. The client counts a response that comes once
the splice's last write has gone as answering a whole request, so the upstream connection is reused.

**How fit uses it.** The proxy offers every upload of 128 KB or more framed by its length, with no
trailers, to `SpliceBody` (`spliceMinBody`), pushing it through its `BodyWriter` from the fallback; the
proxy's `splice_uploads` (true by default) turns it off. An upload to an h2, h2c or TLS upstream is
declined by fib's client and goes the old way. A/B on W4, five rounds: HTTP/1.1 uploads 9.55k → 10.33k
requests a second (+8.2%, now held by nginx's four CPUs rather than fit's six), 616 → 369 µs of CPU a
request (-40%), p99 23.6 → 18.3 ms, peak memory 46 → 29 MiB; h2 uploads, and downloads, within noise.
perf on fit's CPUs: `_copy_to_iter` 665k → 36k cycles a request, `kernel_init_pages` 505k → 60k,
`_copy_from_iter` 148k → 26k; fit's cycles a request 2.95M → 1.74M. W1 (`api`) and W0 (`fixed`) over
HTTP/1.1 at 500 in flight within noise (273k → 273k and 680k → 681k requests a second).


## A63: Multipath TCP as a listener's option

**Status.** Requested on 2026-11-05, for fit's listeners: a client whose address changes, as a phone's
between Wi-Fi and a mobile network, keeps its connection. Done in fib's `main` at `5c0e5b9`
(`v1.7.1-0.20261105042253-5c0e5b925fc9`), made by fit's session per
[rule 15](rules.md#7-when-fib-falls-short); fit is on that commit ([rule 19](rules.md#9-the-fib-version)).
fib's CI on `5c0e5b9` passed: every job green, the Windows one after a rerun, whose first attempt
failed on a data race in `webrtc.TestMedia`, a test this change does not touch.

**Problem.** Every TCP listener fit runs is a plain TCP one: the config's `listeners`, the Admin API,
its console and the roles' consoles, streaming's RTMP and RTSP listeners, and TURN's TCP and TLS
listeners. A TCP connection is fixed to the addresses it was made on: when a client's address changes,
the connection breaks and what is above it — TLS and HTTP, RTMP, RTSP, TURN — starts again. Multipath
TCP lets one connection run over several paths at once, the kernel moving it as addresses come and go,
which is what a mobile client needs; fit's users asked to turn it on per listener, off by default
everywhere else. fit could not offer it: fib makes every listening socket, and fit only names bindings
(`listener/listener.go`'s two `fib.Binding` literals, `admin/server.go`, `app/console/console.go`,
`streaming/listeners.go`, `webrtc/turn/turn.go`), while `fib.Binding` said the network, the addresses
and the handler, and the engine its settings, but nothing of a listening socket's transport. Opening
the sockets in fit would take the listener out of fib's event loops, pollers and prefork, and mean an
accept loop of fit's own; [rule 1](rules.md#1-never-block-a-worker) does not allow either. The plain-TCP
default is not merely a default: the previous change, `24dba02` ("listeners fit opens through net are
plain TCP, never MPTCP"), settled it, after the published exploit of CVE-2026-98432 (a use-after-free
in the kernel's IPv4 TCP handshake), because an MPTCP listener is what the exploit needs on its target;
turning Multipath TCP off never fixed the kernel bug, which is the kernel's to fix, and an operator who
sets `mptcp` on an unpatched kernel takes that exposure.

**Evidence.** `net.ListenConfig.SetMultipathTCP(true)` gives an MPTCP listener on Linux 5.6+ with
`net.mptcp.enabled` set, and since Go 1.24 `net.Listen` opens one wherever `GODEBUG=multipathtcp`
allows, so the kernel's support is reachable from the net package alone; fib's bindings go through
fib's own listening path, which had no such option, and `fib.Binding` held `Network`, `Addr`, `Addrs`
and `Handler` with the rest the engine's, so no fit config could ask for it. On the benchmark host
(Linux 7.0.0-38-generic, 16 CPUs, `net.mptcp.enabled`=1) a net listener that asks for it and a client
that dials it get an end-to-end Multipath TCP connection, the pair the tests below use.

**Suggested API.** `Binding.MultipathTCP bool`, between `Addrs` and `Handler` and off by default: when
set, fib opens the binding's TCP listening sockets as `IPPROTO_MPTCP` on Linux where the kernel offers
it, falling back to plain TCP per socket where it does not, as `net.ListenConfig.SetMultipathTCP(true)`
does; every socket a binding makes takes it, the claim socket a spread listener uses for its port and
the per-poller sockets and prefork children's copies too. UDP and Unix bindings are unaffected, other
platforms listen plain TCP, and a bind, listen or `SO_REUSEPORT` error is still returned as one.

**As built.** As suggested: `fib.Binding.MultipathTCP` between `Addrs` and `Handler`. A TCP binding
with it listens with `IPPROTO_MPTCP` (262) on Linux 5.6+ where `net.mptcp.enabled` is set, on the claim
socket a spread listener uses for its port, on every per-poller socket and on prefork children's copies,
and falls back to plain TCP on any socket error, as `SetMultipathTCP(true)` does; a peer without
Multipath TCP falls back in the handshake. It is off by default, so a binding is plain TCP; UDP and
Unix bindings are unaffected; on macOS, Windows and the BSDs a binding listens plain TCP; and failures
of bind, listen and `SO_REUSEPORT` are still returned, never swallowed.

**How fit uses it.** A `mptcp` boolean on seven members: `listeners[]`, `admin`, `admin.console`, a
role's `console` (the tunnel's and LLM feature's, `config.RoleConsole`, whose `Console()` carries it to
its console's binding, as `admin.console`'s does), `streaming.rtmp`, `streaming.rtsp` and `webrtc.turn` (its
`listen_tcp` and `listen_tls`). The graph's `runtime.Listener.MPTCP` reaches the two `fib.Binding`
literals in `listener/listener.go`, and the binding's identity includes it, so a reload that changes it
makes a new binding, a listening socket's transport being fixed once it is made; `udp` listeners and
HTTP/3 get none, and validation refuses `mptcp` on a UDP-only listener and on a TURN server with no
`listen_tcp` or `listen_tls`. The Admin API takes no fib binding: it listens through `internal/nettcp`
(renamed from `internal/plaintcp`), `net.Listen` with `SetMultipathTCP` on or off exactly as the config
asks, because Go 1.24's `net.Listen` would otherwise open a Multipath TCP listener wherever
`GODEBUG=multipathtcp` allows. The consoles bind on the engine through `app/console`, which passes the
console's `mptcp`. Streaming's RTMP and RTSP listener keys and TURN's static key include it, so a change
restarts that listener, or starts a new TURN server and drains the old one. The tunnel's and LLM
feature's own link listeners stay plain TCP: their fib bindings have the same option, and fit's config
has no `mptcp` there yet. A client or peer without Multipath TCP falls back to plain TCP, there being
no config to require it, and Unix sockets and UDP take none. The workbench's Engine menu tags a port
that has it.


## A64: A reader of MP4 files that are not fragmented

**Status.** Requested on 2026-11-06, for the media library (I131–I136, [decision 032](decisions/032-media-library.md)).
Done in fib at `8998d58` (with `ba47477`), made by fit's session per [rule 15](rules.md#7-when-fib-falls-short),
on fib's `main`; fit is on that commit ([rule 19](rules.md#9-the-fib-version)).

**Problem.** The media library serves files as HLS without transcoding (I133) and plays them into the hub as
channels (I134). For both, fit must know each track's codec and every sample's place and time in a file: the
MP4 files ffmpeg, encoders and cameras write, which are not fragmented, the samples described by the `moov`'s
sample tables. A file of a two-hour film holds hundreds of thousands of samples and a `moov` of megabytes,
at the front of the file or at its end; reading the file, or its `moov`, whole would break
[rule 11](rules.md#4-timeouts-and-limits), and an entry a sample would make the memory of the tables
unknown until they are read.

**Evidence.** fib's `media/fmp4` reads fragmented MP4 only: `ParseInit` takes a `moov` held whole as bytes
and reads each track's sample entry, and `ParseFragment` reads `moof` and `mdat`; it reads none of `stts`,
`ctts`, `stss`, `stsc`, `stsz`/`stz2`, `stco`/`co64` or `elst`, and it says that it leaves edit lists out.
Nothing else in fib reads a file's sample tables.

**Suggested API.** A reader in `media/fmp4` or a new `media/mp4` that parses the `moov` through an
`io.ReaderAt` without reading the whole file, finds a `moov` at the end as well as at the front, gives each
track's codec config as `media/av` does (H.264, H.265, AV1; AAC, Opus), finds samples by time and by
keyframe, keeps its sample table in a compact form whose size is known before it is built, and is fuzzed.

**As built.** A new package `media/mp4`, since `fmp4` reads fragments held in memory and this reads a file
through a `ReaderAt` and keeps tables; the two share `fmp4.ParseSampleEntry`, the sample entry reader
`ParseInit` uses, exported for it.

- `mp4.Open(r io.ReaderAt, size int64) (*File, error)` reads the top-level box headers to the `moov`,
  wherever it is, and the `moov`'s boxes but for the sample tables, of which it reads only where they are
  and their entry counts. `File` has `Size`, `MajorBrand`, `Timescale`, `Duration`, `MoovOffset` and
  `MoovSize`, and `Tracks []*Track`. A `Track` has `ID`, `Handler` (`vide`, `soun`, ...), `Language`,
  `Timescale`, `Duration`, `Track *av.Track` (codec, `Config` as `media/av` has it, picture size, sample
  rate, channels; `av.CodecUnknown` for other formats), `Edits []Edit`, `Shift` (what the edit list adds
  to a media time), `Samples` and `Chunks`. A file whose `moov` has an `mvex` is `ErrFragmented`; one
  without a `moov`, or cut before it, `ErrNoMoov`. `File` holds nothing of the reader.
- `Track.TableBytes() int64` is the memory the track's table will take, from the counts alone: 4 bytes a
  sample for `stsz` sizes (2 for `stz2`, none when every sample has one size), 12 a chunk, 16 an `stts`
  entry, 4 a sync sample, the smaller of 8 a `ctts` entry and 4 a sample, and the `Table` itself. It is
  never more than four times the bytes of the file's own tables.
- `Track.ReadTable(r io.ReaderAt) (*Table, error)` reads the tables in one pass through a 16 KiB buffer and
  allocates `TableBytes`; it checks that `stts` and `stsc` cover every sample and that every chunk's samples
  lie within the file (`ErrSampleData`). A `Table` is immutable and safe from several goroutines:
  `Len`, `Sample(i) Sample` (O(log n)), `Samples(from) iter.Seq2[int, Sample]` (decode order, constant cost a
  sample), `IndexAt(d)`, `SeekKeyframe(d)`, `Keyframes`, `Keyframe(k)`, `KeyframeBefore(i)`,
  `KeyframeAfter(i)`, `Time(ticks)` and `Ticks(d)` (the presentation timeline, after the edit list),
  `MinCTS` (the decode delay negative composition offsets need), `End`, `DataSize` and `Bytes`. A `Sample` has
  `Offset`, `Size`, `DTS`, `CTS`, `Duration` (ticks of the track's timescale) and `Keyframe`;
  `ReadSample(r, s, buf)` reads its data.
- Edit lists: the empty edits before the first that plays delay the track, and that edit's media time is
  presented at its start, as ffmpeg and players do; later edits are in `Edits`, not applied.
- Limits: `MaxTracks` (256), `MaxBoxes` (65536 headers), `MaxSampleEntries` (1 MiB of `stsd`), `MaxEdits`
  (1024) and `MaxSamples` (2^31-1); past them `ErrTooLarge`. Nothing in a file is trusted.
- Tests: seven files ffmpeg 7.1 wrote (`media/mp4/testdata/gen.sh`, 129 KB with ffprobe's output): H.264,
  H.265 and AV1 with AAC and Opus, `moov` at the front and the back, B-frames, negative composition offsets
  (`ctts` version 1), and audio 0.2 s late (an empty edit); every track's codec, size, rate, channels and
  configuration (its SHA-256 against ffprobe's `extradata_hash`), and every sample's offset, size, duration,
  DTS, PTS and sync flag match ffprobe's, without the edit list and with it; the same after the tables are
  rewritten as `co64` and `stz2`. Files built with every form of each table (`stz2` of 4, 8 and 16 bits,
  constant sizes, `ctts` of both versions or none, `stss` absent, empty or out of order, 64-bit `mdat`,
  version 1 headers and edit lists) read back sample for sample, every lookup checked against a walk of
  all of them. An hour at 60 fps with B-frames: 216,000 samples, a table of 1.82 MB (8.4 bytes a sample),
  1.86 MB allocated by `ReadTable` in all. `FuzzOpen` ran a minute locally with no failure and joins fib CI's
  fuzz job; `media/interop`'s `TestMP4` has ffmpeg write ten-second files of the same pairs, two audio
  tracks, AAC at 44.1 kHz, and checks them against ffprobe in the `media-interop` job.

**How fit uses it.** I132 probes each file with `mp4.Open` on the library's file pool (a few kilobytes
read, whatever the file's length) for the catalog's durations, tracks and codecs; I133 admits a track's
table to the library's bounded table cache by `TableBytes` before it reads it on the pool, and cuts HLS
segments at the sync samples `SeekKeyframe` and `KeyframeAfter` find, reading their bytes on the pool with the
offsets and sizes of `Samples`; MPEG-TS segments decode `-MinCTS` earlier where it is negative. I134 paces a
channel by `Table.Time` of the samples it reads.

## A65: A refused protocol switch streamed back

**Status.** Requested on 2026-11-05, from fit's security review. Done in fib's `main` at
`4848eeb`; fit is on `v1.7.2` (`d6f8809`). fit's stopgap, a 64 KiB bound on a body the upstream pool's client
buffers whole and a 502 for a refused upgrade past it, is gone with it.

**Problem.** Any client may send `Connection: Upgrade` and `Upgrade: websocket` to a proxied route.
A backend that does not switch answers as usual, often with a large body, and fib's
`Client.StartUpgrade` waits for that answer whole before its callback, up to
`MaxResponseBodyBytes`: with fib's default of 64 MiB, eight such requests held 1.3 GiB of fit's heap.

**Evidence.** `StartUpgrade` calls `c.do(req, callback, true, handler)`: `whole` is fixed to true,
so `StreamResponseBody` and its threshold do not apply to a non-101 answer.

**Suggested API.** `StartUpgrade` honours `StreamResponseBody` for an answer other than 101 (a 101
has no body, so the switch is unchanged), or a `StartUpgradeStreamed` that does.

**As built.** The first suggestion: `StartUpgrade` sends its request as `Start` does, so an answer other
than 101 honours `StreamResponseBody`, `StreamResponseBodyThreshold` and `StreamUnknownLengthAtHeader`,
its body read with the connection's backpressure (`StreamResponseBodyBuffer`); a 101 has no body and
switches as before, and a client that does not stream still gets every refusal whole. No new method:
`StartUpgrade`'s doc already called such an answer an ordinary response, a client that sets
`StreamResponseBody` asked for large bodies to stream, and fib's only other caller,
`http3.AltSvcClient.StartUpgrade`, passes the TCP client's behaviour on. The one change for a caller
is that, with `StreamResponseBody` on, a large refusal's body has to be taken inside the callback, as
any response's is.

**How fit uses it.** A refused upgrade is handed to the exchange the relay built its request in:
`relay.refused` gives it the backend, the config and a hold on the request, adds it to the proxy's open
exchanges (so a drain cuts it short) and calls `exchange.onResponse`, the ordinary path, so a small
refusal is written whole and a large one streamed back with `HoldBody` against the client's backlog,
bounded by the response idle and write stall timeouts. The relay and its exchange share one `Call` and
one cause, so a client that goes, or a drain, abandons the handshake and the refusal's body alike. The
upstream pool's client is back to fib's default `MaxResponseBodyBytes`: with the threshold at 64 KiB
and bodies of no declared length streamed from their header, no body it buffers whole can be larger
than 64 KiB anyway, and the bound only ever caught refused upgrades. The pool-saturation check and the
h2c handling from the stopgap stay.

## A66: An RTSP PLAY or RECORD bound to its session's stream

**Status.** Requested on 2026-11-05, from fit's security review. Done in fib's `main` at
`e216884`; fit is on `v1.7.2` (`d6f8809`). fit's stopgap until then, from 6c4a5937: `streaming/rtspauth.go`
authorized SETUP, kept per connection the streams its ANNOUNCE and SETUPs named (at most 8), and
checked a PLAY against each of them; it is gone.

**Problem.** `media/rtsp`'s server plays the stream SETUP chose (`session.path`) and never compares
it with the PLAY's URL. An auth hook that checks each request by its own URL let a client with a token
for stream `a` SETUP `secret/trackID=0` and PLAY `a?token=…`, and receive `secret`.

**Evidence.** `server.go` subscribes in `session.afterResponse` on the path from SETUP; PLAY and
RECORD read no path of their own.

**Suggested API.** PLAY and RECORD answer `455 Method Not Valid in This State` when their stream path
differs from the session's; and `ServerConn.SessionPath() string`, so that a hook can authorize the
stream the session really carries.

**As built.** PLAY and RECORD answer `455 Method Not Valid in This State`, after `OnRequest` has run,
when their URL names another stream than the session's. The URL's stream is derived as SETUP derives
it: the path without the slashes around it, a `/trackID=N` ending the query moved to the path, then a
trailing `trackID=N` segment taken off; host, port and query do not count, and slashes inside the
path do. So the aggregate URL, the Content-Base with its slash, a track's URL, and ffmpeg's forms
with a query (`rtsp://h/s?token=T/`, `rtsp://h/s?token=T/trackID=0`) still play, and a recorder
RECORDs the URL it announced; a RECORD of a track's URL (`rec/streamid=0`) is refused, as no client
sends one. `ServerConn.SessionPath() (string, bool)` returns the session's stream, and false without
a session (a stream's path may be empty, so `""` alone could not say); it is atomic, as `User()` is.
Checked against ffmpeg 9.0 publishing and playing over TCP and UDP.

**How fit uses it.** `rtspAuth.onRequest` checks PLAY (play) and RECORD (publish) on `SessionPath()`,
or on the URL's stream without a session, which fib answers 454. A SETUP without a session, which
makes one playing the stream it names, needs play on that stream; with a session, which a SETUP only
adds a track to, play or publish on the session's stream (fib does not say whether the session plays
or records, and the PLAY or RECORD after it is checked for what it does). The per-connection list of
streams, its bound of 8 and the `OnClose` wrapper that dropped it are gone; the Digest `uri` check
stays.

## A67: An idle timeout for one HTTP connection

**Status.** Requested on 2026-11-05, from fit's security review. Done in fib's `main` at
`27f5c88`; fit is on `v1.7.2` (`d6f8809`).

**Problem.** A console holds idle connections for two minutes. fit wants a client that has not yet
sent a request with a session to be held for seconds, so that unauthenticated connections cannot
fill the console's few places; fib's HTTP handler sets each connection's read deadline itself, and a
handler cannot reach the connection to change it.

**Evidence.** The Admin API, on `net/http`, does this with its own `ConnState`; `fibhttp.Context`
exposes no `*fib.Connection` and no per-connection idle timeout.

**Suggested API.** `Context.SetIdleTimeout(d time.Duration)`, applying to the connection the request
came on until it is set again, or the connection exposed on `Context`.

**As built.** As suggested: `Context.SetIdleTimeout(d time.Duration) error` stands in for
`Config.IdleTimeout` (`ReadTimeout` when it is not set) on the connection the request came on, from
the end of this response until a handler sets it again, whether or not the server sets any timeout;
a `d` of zero or less gives the connection the server's back, and it reports `ErrResponseWritten`
once the response is finished. On HTTP/1 it bounds the wait for the next request (requests
pipelined behind the one that sets it are answered first). On HTTP/2 and HTTP/3 it is the
connection's, set by any of its requests: it bounds how long the connection may carry no stream
before GOAWAY, from when its last one ends; an h2c upgrade keeps what HTTP/1 set, and QUIC's
`MaxIdleTimeout` is not changed. A `Stream` served outside fib's `http` package takes it through
`StreamIdleTimeouter`, which `http3` implements. A request that does not call it pays one atomic
load where the idle deadline is chosen, and no allocation.

**How fit uses it.** A console serves with `IdleTimeout` 5s (`console.UnauthIdleTimeout`, as the
Admin API keeps an unauthenticated connection), and a request that carries a valid session, or a
login that succeeds, gives its connection the console's usual 2 minutes (`console.IdleTimeout`)
with `SetIdleTimeout`; a logout gives it the 5s back.

## A68: New tracks on the same clock

**Status.** Requested on 2026-11-06, from I134 (channels). Done in fib at `826c2c3` (with `40b3e2c`,
`7fd6218` and `a8a475f`), made by fit's session per [rule 15](rules.md#7-when-fib-falls-short), the
first way below: each egress compares a packet after `OnTracks` with the last of its own kind (video,
or the rest), and HLS keeps the decode times across the discontinuity (`fmp4.Writer.Offset` and
`Follow`); fit is on that commit.

**Problem.** A publisher that changes its tracks mid-stream, its clock running on
(`hub.Publisher.SetTracks`, as a channel moving to an item encoded otherwise does, or a codec change),
has its packets moved on by the egresses, as though the clock had started again. Each takes the
first packet after `OnTracks` that comes at or before the last packet of *any* track for a new
clock, and moves what follows past that packet by at least 20ms. With B-frames the next item's first
pictures are decoded before the last item's audio ends (by the B-frames' delay, 80ms with two), so a
channel's video jumps by about 100ms where nothing restarted.

**Evidence.** `media/flv`'s `Timeline.Stamp` after `Restart` compares the packet with `t.last`, the
largest timestamp of either track (RTMP play and HTTP-FLV); `media/srt`'s `sendPacket` after
`restart` compares with `s.lastDTS`, the largest of all; `media/hls`'s muxer starts the next writer
at the last one's `End()`, its largest; `media/rtsp`'s player rebases from `restart`. In fit's
`TestChannelInterop` a channel of two items whose SPS differ (320x240, then 480x270, two B-frames)
shows a step of 120 to 135ms in the video's decode times over RTMP, HTTP-FLV, SRT, RTSP and HLS, where
items whose tracks are the same (no `SetTracks`) show none.

**Suggested API.** Either of:

1. The egresses' restart checks per track: a packet after `OnTracks` starts a new clock only when it
   comes at or before its own track's last timestamp (`lastVideo`, `lastAudio`), or more than the
   bound past it. A republish whose clock starts again is still found (its video comes before the
   last video), and a change on the same clock carries on.
2. Or the hub tells the two apart: an optional `hub.TracksChanger` (`OnTracksChanged(tracks)`) that
   `Publisher.SetTracks` of the publisher that runs calls in place of `OnTracks`, which the
   egresses implement without `Restart`, while a new publisher's `OnTracks` keeps today's handling.

**How fit uses it.** Nothing in fit changes: `streaming/channels` calls `SetTracks` when an item's
tracks differ from the last one's, its timestamps already continuous per track, and the egresses then
pass them on as they are. The tolerance of 0.2s for such items in `TestChannelInterop` and
`TestChannelEgresses` comes down to a frame.

## A69: Encrypted HLS segments

**Status.** Requested on 2026-11-06, from I136 (encrypted segments). Done in fib at `70a9acc` (with
`9852eee` and `b4a9036`), made by fit's session per [rule 15](rules.md#7-when-fib-falls-short), as
"As built" below has it; fit is on that commit. Until then fit encrypted a channel's segments itself,
in its `hls` handler (`streaming/hlsenc.go`): it copied each segment the Muxer cut, encrypted it on
the library's file pool, kept it within `max_bytes`, rewrote the media playlists with the keys' tags,
and served no Low-Latency parts. That stopgap is gone.

**Problem.** `media/hls` encrypts nothing (its doc says so: "Left out: ... and encryption"). A live
stream served encrypted, AES-128 of RFC 8216 section 4.3.2.4 (`METHOD=AES-128`), needs the media
playlist to carry `#EXT-X-KEY` tags, at the start and wherever the key changes, kept out of the way
of `#EXT-X-MAP` (a key before it encrypts the initialization section too), and every segment
encrypted with the key in force and the IV its media sequence number. Neither can be done by a
`SegmentWriter`: it knows neither the stream nor the segment's msn, and the Muxer writes the
playlist. So fit copies and encrypts each segment outside the Muxer, a second copy of every segment
kept, and parses and rewrites every playlist the Muxer renders, on the worker, for every request.
Parts (Low-Latency HLS) it cannot encrypt at all, since a part's bytes are a slice of its segment's.

**Evidence.** `streaming/hlsenc.go` in fit: `withKeys` rewrites each media playlist line by line;
`serveEncrypted` answers `seg-*` names itself, from `Muxer.File`, a copy encrypted on a pool and
cached; `keyServed` renders a whole playlist to learn the session and the last msn before it serves a
key; LL-HLS tags are stripped and parts refused.

**Suggested API.**

```go
// Encryption encrypts a Muxer's segments with AES-128 (RFC 8216 section 4.3.2.4).
type Encryption struct {
	// Rotation is how many segments one key encrypts; 0 for one key.
	Rotation int
	// Key returns the key of epoch (msn / Rotation) of the Muxer whose
	// session is session, and the URI the playlist names it by, relative
	// to the playlist. Called on the publisher's goroutine, once an epoch.
	Key func(session string, epoch uint64) (key [16]byte, uri string)
}

// in Config:
	// Encryption, when not nil, encrypts every segment as it completes, each
	// part too, with an IV of its msn (a part's, its own explicit IV), and
	// writes #EXT-X-KEY, after any #EXT-X-MAP, wherever the key changes.
	Encryption *Encryption

// in HandlerConfig:
	// Encrypt returns the Encryption of the stream at path, nil for none:
	// asked once a Muxer starts.
	Encrypt func(path string) *Encryption
```

and `Muxer.Session()`, `Muxer.Next()` (the msn of the segment being cut), so that a key server can
check a key's session and epoch without rendering a playlist.

**How fit uses it.** The `hls` handler's `HandlerConfig.Encrypt` returns, for a channel with
`encrypt`, an `Encryption` of its `key_rotation` whose `Key` derives the key from the library's
secret (`medialib.Keys`) and names it `key-<session>-<epoch>.key`; its key URIs are answered as now,
checked with `Session` and `Next`. `withKeys`, the encrypted segments' cache and the copy go; parts of
encrypted channels are served.

**As built.** As suggested, with these differences:

- `Key` returns an error too, which ends the stream (`EXT-X-ENDLIST`) rather than serve it clear, and
  is called where the encryption runs, without the Muxer's lock, not on the publisher's goroutine.
- `Encryption.Run func(job func()) bool` runs the encryption on the caller's pool; nil, or false, on
  a goroutine of its own. Segments and parts are listed and served only once encrypted, and a stream
  with more than 4 segments waiting for their encryption ends.
- A part is encrypted on its own with its segment's key and IV (its media sequence number), not an
  IV of its own: the specification says nothing of a part's IV, and hls.js takes its segment's. The
  `#EXT-X-KEY` goes before the segment's first `#EXT-X-PART`; a later `#EXT-X-MAP` is preceded by
  `METHOD=NONE`, and the key named again after it.
- `HandlerConfig.Encrypt` returns `(*Encryption, error)`, asked with the Handler's lock held; an
  error starts no Muxer and answers the playlist 503.
- In place of `Next`, a key server checks `Handler.SessionMuxer(path, session)` and
  `Muxer.KeyEpoch()`, the epoch of the segment being cut.

fit's `hls` handler gives fib's handler an `Encrypt` that, for a channel with `encrypt`, returns an
`Encryption` of its `key_rotation`, whose `Key` derives `medialib.Keys.Key(KeyChannel,
"<stream>/<session>", epoch)` as the stopgap did and names it `key-<session>-<epoch>.key`, and whose
`Run` is the library's file pool (`Library.Submit`, a job that waited past `file_timeout` run on a
goroutine of its own); a library not loaded is an error (503). It answers the key URIs before fib's
handler, under its `auth`, for `ok && epoch <= cur` of `SessionMuxer(stream, session).KeyEpoch()`,
and ends a channel's Muxers at a playlist request when a reload changed the channel's encryption,
so that fib starts them again under the new one. Low-Latency HLS works for encrypted channels.

## A70: TURN relays that never share a port of the range

**Status.** Requested on 2026-11-06, from I162 (one address, one server). Done in fib at `856ad5b`,
made by fit's session per [rule 15](rules.md#7-when-fib-falls-short); fit is on that commit. No
stopgap in fit: fit's TURN role cannot choose its relays' ports.

**Problem.** With `Config.PortMin` and `PortMax` set, `turnserver.bindRelay` tried each port of the
range with `Engine.AddBinding`. The engine binds with SO_REUSEPORT (`Config.ReusePort`, fib's
default), and the kernel lets a socket that sets it join a port another such socket holds: so a
relay could bind the port of another allocation's relay, of a fit listener's UDP port in the range,
or of another fib process, and the kernel would split the peers' datagrams between the two.

**Evidence.** A test with a one-port range: the first relay bound with the kernel's choice of port,
the range set to that port, and a second `bindRelay` bound the same port without an error
(`127.0.0.1:55826` twice), where it should have answered `turn.ErrNoRelay`.

**Suggested API.** None: a fix inside `bindRelay`. A port of the range is reserved in the server's
set of relayed ports, so two setup goroutines cannot both pick it, and claimed with a bind without
SO_REUSEPORT, which a socket on it refuses, before the relay binds; a port that fails is skipped as
a taken one always was. The reservation is given back once the relay's binding is removed.

**How fit uses it.** `webrtc.turn`'s `port_min` and `port_max` go to `Config.PortMin` and `PortMax`
as before; allocations now get ports of their own.

**As built.** As suggested (`claimPort`, `releasePort`, `relay.port`), with
`TestRelayPortsNotShared` (a port another relay or another engine with SO_REUSEPORT holds is
skipped, and is the range's again once its relay closes) and `TestRelayPortsConcurrent` (relays bound
at once over a range of four ports each get a port of their own).

## A71: Low-Latency HLS parts after new tracks

**Status.** Found on 2026-11-06, from I136 (encrypted segments) and I134 (channels). Done in fib at
`925f292` and `0ddaba3`, made by fit's session per [rule 15](rules.md#7-when-fib-falls-short); fit is on
`856ad5b`, which has it.

**Problem.** A channel moving to an item whose tracks differ (`hub.Publisher.SetTracks`: another SPS,
another resolution) played by Low-Latency HLS failed in hls.js at the first segment after the
discontinuity (`bufferAppendError`, part 1: the media element had already failed), clear or encrypted
alike, while whole segments played on. Two things in `media/hls`:

1. Until a segment's first part was listed, the media playlist ended with the hint of that part and
   none of the segment's tags. hls.js makes the segment to come (its fragment hint) of the tags in force
   before the hint, the last discontinuity sequence and init section, and keeps that init section once
   the segment is listed (`mergeDetails` copies it from the fragment of the same number), so it appended
   the new item's parts after the old init section, and the decoder failed on them.
2. A segment ended by new tracks lasted until the last packet of any track and the stream's last step:
   AAC runs on past an item's last video frame (about 100ms), and hls.js, which places the segment after
   a discontinuity by the duration of a segment it read by its parts, left a hole past what the muxed
   buffer held, and stalled there two seconds at every item.

**Evidence.** In `TestChannelInterop` with hls.js 1.5.20: the init appended at the first segment after
the discontinuity carried the old codec string (`avc1.4D400D`), the new one (`avc1.4D4015`) came a
segment later; then, fixed, a buffer hole from 6.08s to 6.176s where segment 5's `EXTINF` was 1.096s.

**As built.** The hint of a segment's first part follows that segment's `EXT-X-DISCONTINUITY` and
`EXT-X-MAP` (with the key in force named again after a new map), the open segment's or, before it
begins, the next one's, known when the tracks change; a segment or part ended with no packet after it
lasts until the earliest of the tracks in its last part ends. No API changes.

**How fit uses it.** Nothing changes in fit but the version; `TestChannelInterop` plays `live/secll`
and `live/mixll` by their parts across items whose tracks differ.

## A72: A segment's tracks begin at its keyframe

**Status.** Found on 2026-11-06, from I134 (channels) and I136 (encrypted segments), after A71. Done
in fib at `e4e10c0`, made by fit's session per [rule 15](rules.md#7-when-fib-falls-short); fit is on
`e4e10c0`.

**Problem.** A channel moving to an item whose tracks differ, played by whole fMP4 segments (not
Low-Latency HLS's parts), froze its picture for about 0.8s at every item in hls.js with Chrome: the
audio and `currentTime` played on, but 4 of the 25 frames of that second decoded. fMP4's writer holds
each track's last packet until the next one tells its duration, so the AAC frame decoding just before
a keyframe went in the segment the keyframe began: every segment's audio began up to a frame (here
13ms) before its keyframe. hls.js takes a whole segment to start at its earliest decode time and to
last as long as its video, and places the first segment after a discontinuity where the one before
ends, so it placed the new item 13ms early, and its first audio decoded before the last audio of the
item before. Chrome then starts every track over at a keyframe, and dropped the new item's video up to
its next keyframe, a second on. Items with the same tracks (`live/tv`) and Low-Latency HLS's parts,
which hls.js places by `EXTINF`, played on.

**Evidence.** In `TestChannelInterop` with hls.js 1.5.20: the init PTS hls.js found grew by 13ms at
every discontinuity (0, 0.0133, 0.0267, …); the muxed buffer grew to 12.213s, not 13.05s, when the
first segment of an item was appended; `requestVideoFrameCallback` showed the frames presented going
from 12.173s to 13.053s. In the segments, audio began at 10.987s where the video's keyframe was at
11.000s.

**As built.** The Muxer's cut at a keyframe waits for the other tracks to reach it: their packets
decoding before the keyframe go in the segment it ends, the fMP4 writer's held one completed by the
first packet after the keyframe, written before the cut; the packets after the keyframe wait in order,
by up to 250ms or 256 packets; a stream that ends, or changes its tracks, while a cut waits keeps the
keyframe in its last segment. No API changes; the publisher's time per second of media and its
allocations are unchanged (`BenchmarkMuxerEncryption`).

**How fit uses it.** Nothing changes in fit but the version; `TestChannelInterop` now checks every
channel hls.js plays for its decoded frames (95% of 25 a second played) and for the largest step
between frames presented one after the other (at most 0.2s).

## A73: A binding refuses peers by address at accept

**Status.** Found on 2026-11-08, from I195 (access lists). Done in fib at `8de0a75`, made by fit's
session per [rule 15](rules.md#7-when-fib-falls-short); fit is on `8de0a75`.

**Problem.** fit's allow and deny lists of client addresses had nowhere to refuse a peer before fib
had made a Connection for it: a handler's `OnOpen` can close a TCP connection, but the connection has
been allocated, registered with a loop and counted against `MaxConns` by then, and a UDP peer closed
in `OnOpen` is made again by its next datagram, so a refused QUIC, TURN or SRT client costs a
Connection per datagram.

**As built.** `Binding.Filter func(netip.AddrPort) bool`, asked about every TCP connection right after
accept (epoll, kqueue, IOCP and the portable backend) and every UDP peer before its first datagram
makes it a connection; a refusal closes the socket, or drops the datagram, with no Connection, no
`OnOpen` and no `MaxConns` slot. It runs on the event loop and is asked again each time, never cached,
so a policy read from an atomic pointer changes with a store. Unix sockets and `OpenUDPPeer` are not
asked; open connections and known UDP peers are not checked again. A nil Filter costs a nil check.

**How fit uses it.** Every listener's bindings, and every role's, set `Filter` to an `access.Gate`,
which a config applied swaps; see I195.

## A74: A Mux that refuses peers at their first datagram

**Status.** Requested on 2026-11-08, from the client-address access of the roles. Done in fib at
`f957983`, on `8de0a75` (`Binding.Filter`), made by fit's session per
[rule 15](rules.md#7-when-fib-falls-short); fit moves to that commit.

**Problem.** fit decides a role's access where fib accepts a peer, with `fib.Binding.Filter`, before
a Connection is made: the `streaming` role's RTMP, RTSP and SRT listeners, `webrtc.turn`'s and
`webrtc.proxy`'s port do. `webrtc.NewMux` adds its UDP binding itself, from `MuxConfig`, which has no
filter to pass, so the port `streaming.webrtc` and `webrtc.media` listen on answers STUN from every
address.

**Evidence.** `webrtc/mux.go`: `engine.AddBinding(fib.Binding{Network: network, Addr: addr,
Handler: muxHandler{m}})`, with nothing of the config's beyond the address.

**Suggested API.** `MuxConfig.Filter func(peer netip.AddrPort) bool`, passed as the binding's
`Filter`, with `Binding.Filter`'s meaning: asked about each new peer, a refused one's datagrams
dropped before a Connection is made.

**How fit uses it.** `streaming` and `webrtc.media` set `Filter: gate.Allows` in their `MuxConfig`,
the gate set by every Apply as the other roles' are, and `webrtc.media` takes an `access` of its own.

**As built.** As suggested: `MuxConfig.Filter`, passed as the Mux binding's `Filter`; addresses the
Mux opens itself with `Engine.OpenUDPPeer` are not asked. fib covers it with a test of its own.
`streaming`'s WebRTC port and `webrtc.media` pass their gates, and `webrtc.media` has an `access`
(`TestMediaAccess`, and the WebRTC port in `streaming`'s `TestAccess`).

## A75: The BitTorrent client never touches storage or hashes pieces on a worker

**Status.** Requested on 2026-11-08, from I196 ([decision 037](decisions/037-bittorrent.md)); done
in fib at `1f1d2e7`, made by fit's session per [rule 15](rules.md#7-when-fib-falls-short); fit is
on `1f1d2e7`.

**Problem.** `bittorrent/peer.Server.OnData` runs on a fib worker and calls the client's
`OnMessage`, which writes each block to storage (`writeData`), hashes a whole piece once it is in
(`verifyPiece`, SHA-1 or SHA-256 over up to several MiB) and reads the data a peer asked for
(`readData` in the upload pump), all before it returns. Rule 1.

**Suggested API.** A bounded pool of the client's for storage and hashing (`Config.DiskWorkers`,
and a bound on bytes queued); a block is copied out of the read buffer and queued, and a peer's reads
are held (`Connection.HoldReads`) while the bound is reached; uploads read on the pool and send from
it.

**How fit uses it.** Through the client; it also lets fit size the pool from the role's config.

**As built.** `Config.DiskWorkers` (GOMAXPROCS, at most 8) and `Config.DiskQueueBytes` (64 MiB): one FIFO pool of the client's runs block writes, piece checks, upload reads (one job per peer, 16 blocks a job), BEP 52 hash answers and layer checks; past the byte bound the senders' reads are held through `peer.Conn.HoldReads` until half is written. `Stop`, `Remove` and `Close` wait only for I/O under way. `TestStorageOffWorkers` fails if storage is called with `fib/core` or the uTP reader on the stack. Still not on the pool: the initial check (a goroutine per torrent), web seed writes (their fetch goroutine), `Reader` reads (the caller's goroutine) and the `StorageOpener` (on a worker when a magnet's info arrives, so fit's opener must not block).

## A76: Fast-resume data

**Status.** Requested on 2026-11-08, from I196; done in fib at `1f1d2e7`, made by fit's session per [rule 15](rules.md#7-when-fib-falls-short); fit is on `1f1d2e7`.

**Problem.** A torrent added with data in storage is hash-checked whole, so every restart of a
server seeding terabytes reads them all again.

**Suggested API.** `Torrent.ResumeData()`: a versioned blob of the verified pieces and each file's
size and modification time; `AddOptions.Resume`: pieces whose files still match are had without a
check, the rest checked; a blob that is invalid or for another torrent falls back to a full check.

**How fit uses it.** The `bittorrent.client` role keeps each torrent's resume data in its state file
under `data_dir` and passes it back at start (I197).

**As built.** `Torrent.ResumeData`, `Torrent.ResumeGen` (save when it moves, and after `Stop` or `Close`), `AddOptions.Resume`, and the `StatStorage` interface, which both built-in storages implement. Size and mtime are trusted, as in libtorrent; pieces the blob does not list, and unfinished pieces, are downloaded again; unusable data is an `EventError` wrapping `ErrResumeData` and a full check.

## A77: Limits that change at run time, and limits per torrent

**Status.** Requested on 2026-11-08, from I196; done in fib at `1f1d2e7`, made by fit's session per [rule 15](rules.md#7-when-fib-falls-short); fit is on `1f1d2e7`.

**Problem.** `bittorrent.Config`'s rates, connection bounds, upload slots and seed limits are read
once by `NewClient`; nothing limits one torrent. fit reloads its config live and switches rates by
schedule (`alt_speed`), per category and per torrent.

**Suggested API.** `Client.SetLimits` and `Limits`; `Torrent.SetLimits`, `Limits` and
`AddOptions.Limits`, zero inheriting the client's; lowered connection bounds close the least useful
peers.

**How fit uses it.** A reload, a schedule's switch and the Admin API set them without dropping peers
(I197, I199, I203).

**As built.** `Limits`, `Client.SetLimits` and `Client.Limits`; `TorrentLimits`, `Torrent.SetLimits`, `Torrent.Limits` and `AddOptions.Limits`, zero inheriting and negative meaning no limit for the torrent. The download rate is spent when a block is requested, so it holds requests back; lowered connection bounds close the least useful peers at once.

## A78: Refusing BitTorrent peers by address

**Status.** Requested on 2026-11-08, from I196; done in fib at `1f1d2e7`, made by fit's session per [rule 15](rules.md#7-when-fib-falls-short); fit is on `1f1d2e7`.

**Problem.** fit's `access` lists (I195), and the `.p2p` and `.dat` blocklists I199 adds, have no
way into the client: its TCP binding, uTP, the DHT and the peers it dials from trackers, PEX, LSD
and the DHT take any address.

**Suggested API.** `Config.Filter func(peer netip.AddrPort) bool`, with `fib.Binding.Filter`'s
meaning, asked on every way a peer comes in or is dialed; `Client.Refilter` closing the open
connections it now refuses.

**How fit uses it.** `Filter: gate.Allows`, and `Refilter` after a config applied changes the
policy (I199).

**As built.** `Config.Filter`, applied to the TCP binding, uTP SYNs (`utp.Config.Accept`), the DHT (a new `dht.Config.Filter`), every peer source and each dial and handshake; `Client.Refilter` closes open and handshaking connections now refused. The UDP binding itself is not filtered, since UDP trackers share it.

## A79: The BitTorrent client on the caller's engine

**Status.** Requested on 2026-11-08, from I196 (the user chose fit's shared engine for the role);
done in fib at `1f1d2e7`, made by fit's session; fit is on `1f1d2e7`.

**Problem.** `bittorrent.NewClient` always makes and runs an engine of its own from
`Config.Engine`.

**Suggested API.** A way to hand it a running engine; it adds its TCP and UDP bindings to it and, on
`Close`, removes only its own bindings and connections.

**How fit uses it.** The `bittorrent.client` role runs on fit's engine, under its `limits` (I197).

**As built.** `Config.SharedEngine`: the client adds its TCP and UDP bindings to the caller's running engine, builds its HTTP client on it, and on `Close` removes its bindings (`ShutdownBinding`) and closes the connections it dialed, leaving the engine running. No core change was needed.

## A80: The BitTorrent client's event queue bounded

**Status.** Requested on 2026-11-09, from I197 (the BitTorrent track); done in fib at `ecdcec0` (merged with `cab3d6a`), made by fit's session; fit is on `ecdcec0`.

**Problem.** `bittorrent.Client` queues the events `Config.OnEvent` hears in a slice with no bound; a handler that falls behind, or a burst of piece events, grows it without limit.

**Suggested API.** A bound (`Config.EventQueue`), with what happens past it said: piece events coalesced or dropped first, state changes kept, and a count of those dropped.

**How fit uses it.** The role's event handler (I197) and the SSE stream (I203).

**Used** (I209): the client role sets `Config.EventQueue` (fib's default, 4096, not configurable), counts `EventDropped` as `fit_bittorrent_events_dropped_total` and publishes it once a second as the stream's `events_dropped`.

## A81: Adding a torrent as complete (seed mode)

**Status.** Requested on 2026-11-09, from I202 (the BitTorrent track); done in fib at `ecdcec0` (merged with `cab3d6a`), made by fit's session; fit is on `ecdcec0`.

**Problem.** A torrent just built from files on disk is hashed twice: by `metainfo.Builder`, then by the client's initial check, since the client cannot be told the storage already holds every piece.

**Suggested API.** `AddOptions.Seed`: trust the storage as complete (libtorrent's seed mode), each piece verified when first served or a hash failure reported; or resume data made from a `Builder` result.

**How fit uses it.** Publishing a directory (I202): a published file is hashed once.

**Used** (I209): a newly built published torrent is added with `AddOptions.Seed`, reading no data at add (a test counts the storage reads); its resume data, saved afterwards, is passed back with `Resume` alone.

## A82: A Builder that keeps a piece's leaves, not a file's, and stops on a context

**Status.** Requested on 2026-11-09, from I202 (the BitTorrent track); done in fib at `ecdcec0` (merged with `cab3d6a`), made by fit's session; fit is on `ecdcec0`.

**Problem.** `metainfo.Builder` keeps every 16 KiB leaf hash of a v2 file until the file ends: size/512 bytes, 2 GiB for a 1 TiB file; and it cannot be cancelled except by failing its reads.

**Suggested API.** Leaves folded into each piece's subtree root as the piece completes; `BuildContext(ctx, ...)`.

**How fit uses it.** Publishing (I202): bounded memory per build, builds stopped at once on a config change.

**Used** (I209): publishing builds with `BuildContext` on the entry's context; a stop or a config change ends a build within a megabyte (tested), and the leaf-folding bounds its memory with no change in fit.

## A83: Reader.Close interrupts a Read

**Status.** Requested on 2026-11-09, from I200 (the BitTorrent track); done in fib at `ecdcec0` (merged with `cab3d6a`), made by fit's session; fit is on `ecdcec0`.

**Problem.** `bittorrent.Reader.Close` waits for a `Read` under way, both taking one lock; a stream whose client went away waits for a piece it no longer wants unless its context was cancelled first.

**Suggested API.** Close cancels the read in progress and returns at once.

**How fit uses it.** `bt_stream` (I200) closing a reader whose client left.

**Used** (I209): nothing to remove in `bt_stream`, which never closed a reader during a `Read` (it cancels the stream's context, which also ends its other waits and drives `read_timeout`); its comment says so.

## A84: Piece layers for a hybrid torrent added from a magnet link

**Status.** Requested on 2026-11-09, from I196 (the BitTorrent track); done in fib at `ecdcec0` (merged with `cab3d6a`), made by fit's session; fit is on `ecdcec0`.

**Problem.** fib's docs say the client computes v2 piece layers after a hybrid magnet download, but `Torrent.computeLayers` is never called: such a torrent cannot answer v2 peers' hash requests as a seed.

**Suggested API.** Compute the layers on the disk pool when the download completes (and on a check of complete data), and test a v2-only peer fetching hashes from it.

**How fit uses it.** Seeding hybrid torrents added by magnet link to v2 peers.

**Used** (I209): through the client, with no change in fit: a hybrid torrent added by magnet link answers v2 peers' hash requests once seeding (fib's tests cover it; not tested in fit).

## A85: A tracker store that lists its torrents and changes its bounds in place

**Status.** Requested on 2026-11-09, from I201 (the BitTorrent track); done in fib at `ecdcec0` (merged with `cab3d6a`), made by fit's session; fit is on `ecdcec0`.

**Problem.** `tracker.MemoryStore` cannot list the torrents it keeps, and its bounds and peer TTL are fixed when made, so a reload that changes them starts the swarms empty.

**Suggested API.** `MemoryStore.Range(func(InfoHash, Stats) bool)` and `MemoryStore.SetConfig(MemoryStoreConfig)`.

**How fit uses it.** The tracker role's statistics for a public tracker and reloads that keep the swarms (I201, I203).

**Used** (I209): the tracker role lists a public tracker's torrents by info hash through `Range` (Admin API, console, pages, paged by `offset` or `after`) and applies new bounds and `peer_ttl` with `SetConfig`, keeping the swarms.

## A86: A seed does not announce a completed download

**Status.** Requested on 2026-11-09, from I201 (the BitTorrent track); done in fib at `ecdcec0` (merged with `cab3d6a`), made by fit's session; fit is on `ecdcec0`.

**Problem.** The client announces `started` while a seed checks its data and `completed` when the check ends, so trackers count every seed as a finished download.

**Suggested API.** Announce `completed` only when a download finishes, never for data that was complete when added.

**How fit uses it.** Correct statistics on fit's tracker and others.

**Used** (I209): through the client, with no change in fit: fit's seeds and published torrents no longer count as completed downloads on trackers (fib's tests cover it; not tested in fit).

## A87: A torrent's trackers and their announces

**Status.** Requested on 2026-11-09, from I203; done in fib at `4c6780e` (`Torrent.Trackers`, `Sources`, `WebSeeds`), made by fit's session; fit is on `404da7e` and uses it since I210. Before I210 fit reported the trackers a torrent's .torrent file or magnet link lists, without their state.

**Problem.** The Admin API's `/bittorrent/torrents/<id>/trackers` and the pages (I204) should show
each tracker's last announce, its result or error, the seeders and leechers it reported and when
it announces next, as qBittorrent and Transmission do. fib's `Torrent` keeps this in its announce
loops (`announceLoop`, `tracker.Tiers`) and exposes none of it; the trackers a magnet link's info
or PEX brought in later are not visible either.

**Suggested API.** `Torrent.Trackers() []TrackerInfo`, one per URL in tier order: `URL`, `Tier`,
`Last` (time), `Next` (time), `Err` (the last failure or warning message), `Seeders`, `Leechers`,
`Downloaded` (from the last announce or scrape), and `Updating` while an announce is under way;
and DHT, PEX and LSD as their own sources with the peers each found.

**How fit uses it.** `Role.Trackers` returns it in place of the metainfo's list, and the Admin API
and the pages show it as it is.

**Used** (I210): `Role.Trackers` answers each tracker's announces from `Torrent.Trackers` (a
hybrid's v2 hash in `v2`, a refusal told apart from a failure by `*tracker.Error`), the peer
sources from `Sources` and the web seeds' state from `WebSeeds`; the Admin API's `/trackers`, the
console, the Trackers tab and the assistant's `bt_torrent` (URLs redacted, and the URLs and
secrets in errors) show them. Tested with an answering, a refusing and an unreachable fib tracker
and a web seed answering 404.

## A88: Checking a running torrent's data again

**Status.** Requested on 2026-11-09, from I203; done in fib at `4c6780e` (`Torrent.Recheck`), made by fit's session; fit is on `404da7e` and uses it since I210. Before I210 fit's `Role.Recheck` took the torrent out of the client (`Remove(false)`) and added it again without resume data, which dropped its connections and fib's counts of what it downloaded and uploaded.

**Problem.** A recheck (qBittorrent's "Force recheck") is needed after files were changed or
restored behind the client's back. fib checks data only when a torrent is added.

**Suggested API.** `Torrent.Recheck()`: pause the torrent's requests, forget the pieces had, run
the initial check again on the disk pool (`StateChecking`), then go on as it was (paused or
running), keeping its peers, counters and limits; an `EventChecked` at the end.

**How fit uses it.** `Role.Recheck` calls it, and the Admin API's `{"action": "recheck"}` and
`fit bt` keep their meaning.

**Used** (I210): `Role.Recheck` calls `Torrent.Recheck` on the torrent in place, removing its
resume data at the start (a restart during the check checks again) and saving it anew once fib
gives it after the check; fib's refusal (a torrent in its error state) is a 409. Tested: a seed
keeps its leecher connected, its torrent and its upload counter while checking; a leecher whose
file was changed loses two pieces and downloads them again.

## A89: One torrent's download not held back by its lock and its picker

**Status.** Requested on 2026-11-09, from I205 (the BitTorrent track's benchmarks); done in fib at `4c6780e` (with `404da7e` for a test), made by fit's session; fit is on `404da7e`.

**Problem.** On the benchmark host fib's client downloads one torrent from 4 seeders at 478 MiB/s (fit's role 705 MiB/s, anacrolix 1039 MiB/s) on under 2 of 4 CPUs: every block received takes `Torrent.mu` and refills that peer's requests; `nextRequest`/`pickPiece` scan the pieces with `math/rand` (24% of CPU, `pickPiece` 21%); each 16 KiB block is a `pwrite` of its own (30%).

**Suggested API.** No API: a peer reserves a piece and requests its blocks, refilling only below half its reqq; rarest-first kept in buckets updated on have and bitfield messages; blocks written per piece or run (`pwritev`) on the disk pool.

**How fit uses it.** The `bittorrent.client` role downloads faster with no change of its own.

## A90: The defaults of a client's own engine

**Status.** Requested on 2026-11-09, from I205 (the BitTorrent track's benchmarks); done in fib at `4c6780e` (with `404da7e` for a test), made by fit's session; fit is on `404da7e`.

**Problem.** fib's client made without `Config.SharedEngine` downloads at 0.68 of the rate of the same client on fit's shared engine on the benchmark host; its own engine's defaults were not profiled.

**Suggested API.** Review the defaults `NewClient` gives the engine it makes (pollers, task pool, read buffers) against the shared engine's, and document or change them.

**How fit uses it.** None directly (fit uses `SharedEngine`); other users of fib's client.

## A91: An asynchronous tracker store

**Status.** Requested on 2026-11-09, from I207 (the BitTorrent track); not made yet.

**Problem.** fib's tracker `Server` calls `Store.Announce` and `Scrape` on the fib worker that read the request, so a store shared through Redis can never ask it per announce: fit's shared store answers from local memory and shares in the background, and the first announce of a torrent on an instance gets only that instance's peers.

**Suggested API.** `AnnounceAsync(a StoreAnnounce, done func(StoreResult, error))` and `ScrapeAsync`, the Server retaining the HTTP Context (or keeping the UDP peer) and answering from `done`.

**How fit uses it.** The shared tracker store (I207) asks Redis per announce, closing the first-announce gap.

## A92: A store's answer that sets its own interval

**Status.** Requested on 2026-11-09, from I207 (the BitTorrent track); not made yet.

**Problem.** A store whose answer was partial (a shared store's first announce on an instance) cannot ask the client to come back sooner.

**Suggested API.** `StoreResult.Interval` (and `MinInterval`), overriding the Server's for that answer.

**How fit uses it.** The shared tracker store asks clients whose answer was partial to announce again within a refresh.

## A93: Response decompression in the HTTP client

**Status.** Requested on 2026-11-09, from I208 (the BitTorrent track); not made yet.

**Problem.** fib's HTTP client does not decompress responses, so fit's RSS polls send no Accept-Encoding and feeds come uncompressed.

**Suggested API.** Opt-in `Accept-Encoding: gzip` with transparent, size-bounded decompression (the limit applying to the decompressed body).

**How fit uses it.** RSS polls (I208) and .torrent downloads take less bandwidth.

## A94: A response size limit per request

**Status.** Requested on 2026-11-09, from I208 (the BitTorrent track); not made yet.

**Problem.** `MaxResponseBodyBytes` is the client's, not a request's, so RSS keeps a client of its own beside the one for .torrent URLs.

**Suggested API.** A per-request limit (on the request or its options) under the client's.

**How fit uses it.** One HTTP client for the BitTorrent role's fetches.

## A95: A WebSocket connection's local address, transport and attachment

**Status.** Requested and done on 2026-11-21, fib `8f81545`, from I225, I226 and I227.

**Problem.** Moving the tunnel, the LLM mesh and the new `websockify` bridge onto `websocket.Connection`
(A52, A53) left each of them finding its own state in a map keyed by remote address, request or
connection, looked up on every message, and unable to change a served connection's queue limit or
keep-alive, or to give an accepted link's local address.

**API.** `LocalAddr()`; `NetConn() *fib.Connection` (nil when upgraded) and `Tunnel() *http.Tunnel`
(when upgraded); `SetAttachment(any)` and `Attachment() any`, atomic and still readable in `OnClose`;
`ServerHandler.UpgradeWithAttachment(c, header, v)`, which sets it before `OnOpen`. A connection's
state stays at 160 bytes.

## A96: A handshake timeout and a path for a WebSocket handler bound directly

**Status.** Requested and done on 2026-11-21, fib `20eab8b`, from I227.

**Problem.** A `ServerHandler` bound straight to a binding had no limit on its upgrade head and no path
check; the tunnel scanned each read for the head's end under a timer of its own and refused wrong
paths through `CheckOrigin` with 403.

**API.** `Config.HandshakeTimeout` (10 s by default, below zero for none) and `Config.Path` (other paths
get 404).

## A97: A WebSocket client's frames from the buffer pool

**Status.** Requested and done on 2026-11-21, fib `081d83e`, from I227.

**Problem.** A client masked each frame into a new slice, where the tunnel's own client had used the
buffer pool. Now a client's send allocates nothing (`TestClientWriteMessageAllocs`).

## A98: Watch of a directory watched already without the lock

**Status.** Requested and done on 2026-11-21, fib `047fd40`, from I231.

**Problem.** The static handler asks `filewatch.Watcher.Watch` for the directory of every path it
looks up on the disk, and each call took the Watcher's mutex: 4% of the scheduling delay of fit's
file pool on random files (an execution trace on .51).

**API.** None: `Watch` finds a watched directory in a `sync.Map` mirror of the set, changed under the
mutex, with no lock taken and nothing allocated. `BenchmarkWatchWatched`: 29 → 12.5 ns alone, 41.5 →
3.0 ns from 8 CPUs at once.

## A99: Event loops woken late on a saturated process

**Status.** Requested on 2026-11-21, from I231; done on 2026-11-21, fib `9dcfc6b`: a worker that
finishes a connection's round wakes a loop parked past 100 µs whose epoll instance has events
waiting, through a deadline on the relay's `Read`. Static files on .51 at 128/256 connections: p99
8.34 → 4.78 ms and 5.87 → 3.23 ms, throughput +0.2..+1.0%, a hello server within −0.5..+0.4%
([bench/results/fib-loop-nudge-2026-11-21](../bench/results/fib-loop-nudge-2026-11-21/README.md)).

**Problem.** A loop with no event ready parks in Go's network poller, which the runtime looks at
when a P runs out of work, or else from sysmon every 10 ms. When handlers and file work keep every P
busy, a parked loop waits up to that long for its next event: fit's static handler at 320k requests a
second on 8 CPUs had a p99 of 5-8 ms at 128 and 256 connections against 2.2-2.5 ms for a build
slower by a fifth, whose wasted CPU left Ps idle. Below saturation (226k a second) the faster build
was better at every percentile (p99 1.2-1.4 against 1.65 ms). `loop_wait block` made it worse
(p99 7.7-8.9 ms, 8% less throughput): the loop wakes in its thread, then waits for a P. Earlier
attempts (`fd-sharded dispatch`, waiter variants) are in fib's own notes.

**Wanted.** A loop's events found without waiting for an idle P: such as fib's workers polling a
loop's epoll without blocking as they finish a task, when it has gone a while without a round.

## A100: HTTP/1 gives a large owned body back to the pool once sent

**Status.** Requested and done on 2026-11-21, fib `2db63ea`, from the review of I231.

**Problem.** `WriteResponseOwned` on HTTP/1 sent a body above 4 KiB by reference and left the buffer
to the collector; its doc said it gave it back. fit's proxy sends bodies from fib's client with it.

**API.** `core.Connection.SendPartsOwned(first, second)`: takes second, a bufferpool buffer, and
gives it back once sent, dropped with a closing connection's queue, or at once when the socket takes
it all or the send fails. `WriteResponseOwned` and `*Copy` calls hand such a body above 4 KiB to it.

## A101: The client keeps whole bodies up to 1 MiB in pooled buffers

**Status.** Requested and done on 2026-11-21, fib `415e755`, with A100.

**Problem.** The client copied a whole body above 4 KiB into a buffer of its own size, so
`TakeBody` reported `pooled=false` and fit's proxy wrote every such body with `WriteResponse`, as
garbage: 133 and 152 collections a second proxying 8 and 32 KiB bodies.

**API.** None: bodies up to 1 MiB are pooled; `BodyBytes` hands out a copy of its own size above
4 KiB. With A100: the proxy +4.4% (8 KiB) and +19.8% (32 KiB), 17 and 7 collections a second
([bench/results/fib-owned-bodies-2026-11-21](../bench/results/fib-owned-bodies-2026-11-21/README.md)).

## A102: SendFile from a descriptor the file hands over

**Status.** Requested and done on 2026-11-22, fib `cec2122`, for I232.

**Problem.** `SendFile` duplicated every file's descriptor (`dup`, `F_SETFD`, a second `close`), so
that the caller could close its file at once; fit's static handler opens a file for one response
and closes it when the send is done, and paid three system calls a request for nothing.

**API.** `core.FileHandover` (`fib.FileHandover`): a `File` with `HandOverFD() (fd int, ok bool)`.
On Unix `SendFile` asks once; ok gives the descriptor up, and the connection sends from it and
closes it. `http.Context.SendFile` and `SendFileStall` take a `fib.File`; a file queued in pieces
hands over only on the last. With fit I232: 17-32 KiB files +15-16%
([bench/results/static-sendfile-path-2026-11-22](../bench/results/static-sendfile-path-2026-11-22/README.md)).

## A103: SendFile sends the handler's header without a copy where it can

**Status.** Requested and done on 2026-11-22, fib `cc74d2c`, for I234.

**Problem.** WriteHeader copies the header map it sends, so that what a handler does to it later
changes nothing; SendFile went through it for every response. fit's static handler sends a file
by SendFile on HTTP/1, where the header is built and sent before SendFile returns, and paid 435
bytes and 1.75% of the CPU a request for a copy nothing used.

**Change.** No API: SendFile on HTTP/1, queuing the file, of a response without hooks, sends the
handler's map as it is; on every other path (HTTP/2 and 3, a file read a piece at a time, HEAD,
an empty range) it copies it as before. TestSendFileHeaderAfter changes the header once SendFile
returns. With fit I234 [bench/results/static-open-stat-2026-11-22](../bench/results/static-open-stat-2026-11-22/README.md).

## A104: A relay helper, and a read hold of its own for relays

**Status.** Requested and done on 2026-11-29 on fib branch `claude/relay-helper-dfabb3` (not on
`main` yet), for fit's L4, Upgrade and websockify relays. Design: fib `docs/relay.md`.

**Problem.** fit paired `Send`, `NotifyOutput` and `HoldReads` by hand in `l4/l4.go`,
`handler/proxy/upgrade.go` and `handler/websockify/bridge.go`, each with its own held flag and lock,
and fib did the same in `socks` and `http/connect_proxy.go`. `HoldReads` is one flag, so a relay's
release could lift a hold the application set for its own reason, and every copy re-derived how a
release that comes before its hold is ordered. The L4 relay called `NotifyOutput`, which takes the
target's lock, on every read, and the upgrade relay `Tunnel.Unsent`; HTTP/2 and HTTP/3 tunnels were
paced by a goroutine waiting in `WaitSendable`.

**Change.** `Connection.HoldReadsFor(reason, hold)` with `fib.HoldApp` (what `HoldReads` sets) and
`fib.HoldRelay`: reads stop while any reason's hold is set. `fib.Relay` (`NewRelay`, `Attach`,
`Forward`, `Closed`, `Fail`, `Bytes`) carries two `fib.RelaySide`s, each paced by the other's backlog
with a `HoldRelay` hold, a flag and lock per direction, a lock-free look at a connection's backlog
first; side A's bytes are kept up to the watermark until B is attached; a close closes the other
side after its queue; `RelayConfig.Splice` splices where both sides allow it. `http.Tunnel` and
`websocket.Connection` gain `HoldReadsFor`, `Tunnel` gains `NotifyOutput`, so a tunnel over
HTTP/1.1, HTTP/2 or HTTP/3 is a `RelaySide`. Benchmarked with fit:
[bench/results/relay-2026-11-29.md](../bench/results/relay-2026-11-29.md).

## A105: WebDAV's FileSystem work off fib's workers

**Status.** Requested and done on 2026-12-02 in fib (`webdav`), for fit's `webdav` handler
([WebDAV](webdav.md), I237–I240).

**Problem.** fib's `webdav.Handler` called its `FileSystem` (Stat, Open, Readdir, Rename, writes) on
the goroutine serving the request, which is a fib worker (rule 1); a streamed PUT wrote each piece
from `OnBody`, on the worker; a PROPFIND waited in `Write` while the client was behind, holding
whatever goroutine ran it (rule 4: a pool slot per slow reader); GET went through
`http.ServeContent`, which also waits in `Write`; and `MemLS` held any number of locks (rule 11).

**Change.** `Handler.Offload func(work func(error))`: every `FileSystem` and `File` call runs in
`work`, on the caller's pool, the request retained meanwhile; `work(err)` answers 503 with
`Retry-After`. A streamed PUT copies each piece and writes on the pool one piece of work at a time,
holding the body (`HoldBody`) past 1 MiB waiting; PROPFIND walks an iterator and writes with
`WriteNoWait`, giving the pool back and resuming on `OnWritable`; GET settles preconditions and
range as `ServeContent` does without reading, then `SendFile`s a `Dir` file (sendfile on HTTP/1) or
pumps another 32 KiB at a time paced by `OnWritable`. `Handler.MaxLocks` (10000 by default) bounds
the `MemLS` the `Handler` makes, and `MemLS.MaxLocks` / `ErrTooManyLocks` bound one of your own.
Unset, `Offload` changes nothing but PROPFIND's pacing. Design and decisions pending review: fib
`docs/webdav.md`.

fit's use: the `webdav` handler (I237) passes its disk pool's submit, with `disk_io_timeout`, as
`Offload`.

## A106: A read-only WebDAV Handler, hidden names, a PUT bound, no listings

**Status.** Requested and done on 2026-12-02 in fib (`webdav`, `dc1e3ca`), for fit's `webdav` handler
(I237).

**Problem.** fit's `read_only`, `dotfiles: deny`, `max_upload_bytes` and `browse: false` had no
counterpart in fib's `webdav.Handler`. Refusing methods and checking a request's path could be done
in front of it, but leaving names out of a PROPFIND or a listing, refusing them as a COPY or MOVE
destination, and bounding a chunked PUT as it streams could not, short of wrapping every `File`,
which would lose `SendFile` (A105) and the dead properties `Dir` keeps.

**Change.** `Handler.ReadOnly` serves OPTIONS, GET, HEAD and PROPFIND, answers every other method
405 and reports `DAV: 1`; `Handler.Hide func(name string) bool` hides member names (404 for a path
through one, 403 as a destination, left out of PROPFIND and listings); `Handler.MaxPutBytes` answers
413 by Content-Length up front and, streamed, the moment the body passes it, removing the temporary
file; `Handler.NoListing` answers GET of a collection 403. Decisions pending review: fib
`docs/webdav.md`.

## A107: A directory of a WebDAV Dir served as a root of its own

**Status.** Requested and done on 2026-12-02 in fib (`webdav`, `00b2b58`), for fit's `webdav`
handler's `user_dirs` (I238).

**Problem.** `user_dirs` serves each user `root/<user>` as the whole share. A `FileSystem` wrapper
in fit that put the user in front of every name would lose what the `Handler` asks of `Dir` alone
(reading dead properties without opening the file, the creation time), and a `Dir` opened on each
home would hold a descriptor per user.

**Change.** `Dir.Sub(name)` returns a `Dir` serving the directory `name` of the `Dir` as its root:
it shares the `os.Root`, so it is confined as the `Dir` is, and the sidecar properties' lock and
the write stamps, so both may serve the same files at once; it does no I/O, and its `Close` does
nothing. Decision pending review: fib `docs/webdav.md`.

## A108: How each WebDAV PUT ended; a MemLS bound changed in use

**Status.** Requested and done on 2026-12-02 in fib (`webdav`, `f571691`), for fit's WebDAV metrics
and its locks kept across reloads (I239).

**Problem.** fit counts upload bytes and failed uploads, but a chunked body's length and an upload
given up when its client goes are known only inside the `Handler`'s PUT. And fit keeps a root's
`MemLS` across config reloads, while `MemLS.MaxLocks` could only be set before first use.

**Change.** `Handler.OnPut func(name string, n int64, err error)`, called once when each PUT that
reached its temporary file ends, with the body bytes it took and nil or why it ended; it takes the
name, not the `Context`, which may be another request's by then. `MemLS.SetMaxLocks` changes the
bound under the `MemLS`'s lock; `MemLS.Len` counts its live locks.

## A109: A WebDAV LockSystem that can fail, and called only off the worker

**Status.** Requested and done on 2026-12-03 in fib (`webdav`, `eee2f72`), for fit's locks shared
through Redis (I241).

**Problem.** fit keeps a share's locks in Redis when several instances serve one directory. A
`LockSystem` call is then a round trip that can fail, but `Lookup` returns no error, so a store that
cannot be reached could only answer "no locks", letting a change through a lock another instance
holds. And UNLOCK called the `LockSystem` on the serving goroutine, a fib worker.

**Change.** `LookupErrer` (`LookupErr(now, name, deep) ([]Lock, error)`), which the `Handler` calls
in `Lookup`'s place, and `ErrLockSystemUnavailable`, which a `LockSystem` wraps in its other errors:
every change, LOCK, a refresh and UNLOCK whose lookup or lock operation fails is answered 503 with
`Retry-After`; GET and PROPFIND are served, `lockdiscovery` showing none; locks a DELETE or MOVE
could not drop are left to expire and told to `Logger`. With `Offload` set and a `LockSystem` given,
UNLOCK runs in `work` too, so no `LockSystem` call is made on the serving goroutine. A 503 without
its own `Retry-After` gets one of 5 seconds.

## A110: A chunked body whose chunk declares past MaxBodyBytes streams rather than gets 413

**Status.** Requested and done on 2026-12-06 in fib (`http`, `b822b07`), for fit's
`limits.max_streamed_body_bytes`.

**Problem.** fit now bounds a body held whole (`max_body_bytes`, 16 MiB) and one that streams
(`max_streamed_body_bytes`, 1 GiB) apart. An HTTP/1 chunked request whose first chunk declares more
than `MaxBodyBytes` was answered 413 if its size line arrived before the stream threshold of the body
had: `chunkedFrame` checked the chunk against the limit on bodies held whole, though the body was past
the threshold and would have streamed. A Go client sending an `io.MultiReader` writes a whole body as
one chunk, so a 150 KB upload to a listener with `max_body_bytes: 100000` and
`max_streamed_body_bytes: 200000` got 413. A `Content-Length` past the threshold streamed as it
should.

**Change.** With `StreamRequestBody` and `MaxBodyBytes` no smaller than the threshold, a chunked body
whose chunks declare more than `MaxBodyBytes` streams at once, bounded by `MaxStreamedBodyBytes`.
With `MaxBodyBytes` below the threshold it is still refused, since it could not have streamed yet.
fit's `TestStreamedBodyLimit` then sends such a body as one chunk again.

## A111: A bound on the count of chunks in an HTTP/1 chunked request

**Status.** Requested and done on 2026-12-18 in fib (`http`, `a022e35`), for fit's
`limits.max_chunks`.

**Problem.** fib bounds a body held whole by `MaxBodyBytes`, including the wire
size of a chunked body's framing, and a streamed body by
`MaxStreamedBodyBytes`. A streamed chunked body's decoded size can stay small
while its sender spends a large number of one-byte chunks and their framing;
the count was not bounded, so a proxy forwarding the body had no configuration
to stop tiny-chunk framing before it spent the memory of its connections.

**Change.** `http.Config.MaxChunks` bounds the number of chunks a chunked
request body may carry: a buffered body with more is answered 413, and a
streamed body's decoder fails with `ErrBodyTooLarge`. Zero leaves it
unbounded. fit exposes it as `limits.max_chunks` and its listener passes it to
fib's HTTP config.

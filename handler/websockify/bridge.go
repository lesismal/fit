package websockify

import (
	"context"
	"encoding/base64"
	"errors"
	"math"
	"net"
	stdhttp "net/http"
	"os"
	"sync"
	"sync/atomic"
	"time"

	fib "github.com/lesismal/fib"
	"github.com/lesismal/fib/bufferpool"
	fibhttp "github.com/lesismal/fib/http"
	"github.com/lesismal/fib/websocket"

	"github.com/lesismal/fit/upstream"
)

// A bridge's states, under its mu.
const (
	// dialing: the target is being dialed, and the request is held.
	dialing = iota
	// open: the WebSocket is open, joined to the target's connection.
	open
	// done: the request was answered without a bridge, or given up.
	done
)

// bridge is a WebSocket and the connection to its target.
type bridge struct {
	w    *Websockify
	addr string // the target, "" for an upstream's
	// c is the request, held while dialing.
	c       *fibhttp.Context
	backend *upstream.Backend
	attempt int
	failed  bool // the last dial failed, which counts against the backend

	up atomic.Pointer[fib.Connection]
	// ws is the WebSocket once it is open and what the target sent before
	// has gone to it.
	ws  atomic.Pointer[websocket.Connection]
	b64 bool
	// pace carries the bytes both ways, the target as side A, from its
	// open, and the WebSocket as side B, once it is open: what the target
	// sends before then is kept, up to the watermark, and its reads held
	// past it.
	pace *fib.Relay

	// mu orders the dial's outcome, the switch, the target's close and a
	// cancel.
	mu          sync.Mutex
	state       int
	gone        bool // given up while dialing
	cause       error
	targetEnded bool

	// carry is the base64 of the client's that did not make whole groups of
	// four, for the next frame; only the client's reads touch it.
	carry  [3]byte
	ncarry uint8

	// last is when data last went either way, in Unix nanoseconds.
	last    atomic.Int64
	timer   *time.Timer
	closing atomic.Bool // the idle timeout closed the WebSocket once
	ended   atomic.Int32
	once    sync.Once
}

// dial connects to the target: the address, or an address of the upstream.
func (b *bridge) dial() {
	w := b.w
	var err error
	if w.pool != nil {
		b.attempt++
		b.backend = w.pool.Pick(b.c.Request)
		err = w.pool.Dial(w.engine, "tcp", b.backend.Address, w.pool.ConnectTimeout(), (*target)(b), b.dialed)
	} else {
		err = w.engine.DialWithHandler("tcp", b.addr, w.connect, (*target)(b), b.dialed)
	}
	if err != nil {
		b.dialed(nil, err)
	}
}

// dialed hears how the dial went, after the target side's OnOpen when it
// opened. A failed one is tried on the upstream's next address, up to
// maxAttempts, while the client is still there; otherwise the request is
// answered 502, or 504 for a timeout.
func (b *bridge) dialed(up *fib.Connection, err error) {
	w := b.w
	b.mu.Lock()
	gone := b.gone
	retry := !gone && err != nil && w.pool != nil && b.attempt < w.tries
	if gone || err != nil && !retry {
		b.state = done
	}
	b.mu.Unlock()
	switch {
	case gone:
		if up != nil {
			_ = up.Close()
		}
		b.c.Release()
		b.finish()
	case retry:
		w.pool.Done(b.backend, true)
		b.dial()
	case err != nil:
		b.failed = true
		w.st.failed.Add(1)
		status := dialStatus(err)
		_ = b.c.Respond(status, "text/plain; charset=utf-8", statusBody(status))
		b.c.Release()
		b.finish()
	default:
		b.upgrade(up)
	}
}

// dialStatus is the status of a request whose target could not be reached.
func dialStatus(err error) int {
	var netErr net.Error
	if errors.Is(err, os.ErrDeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) ||
		errors.As(err, &netErr) && netErr.Timeout() {
		return stdhttp.StatusGatewayTimeout
	}
	return stdhttp.StatusBadGateway
}

// upgrade accepts the WebSocket, once the target is open, and joins the
// two.
func (b *bridge) upgrade(up *fib.Connection) {
	w, c := b.w, b.c
	ws, err := w.ws.UpgradeWithAttachment(c, nil, b)
	if err != nil {
		// Upgrade answered the request, 400 or 403.
		b.mu.Lock()
		b.state = done
		b.mu.Unlock()
		_ = up.Close()
		w.st.refused.Add(1)
		c.Release()
		b.finish()
		return
	}
	b.last.Store(time.Now().UnixNano())
	w.st.bridged.Add(1)
	w.st.open.Add(1)
	b.mu.Lock()
	// What the target sent meanwhile goes first; a target that has ended
	// already has the WebSocket closed once that has gone.
	b.pace.Attach(&wsSide{b: b, ws: ws})
	b.ws.Store(ws)
	// Made before the bridge is open, which is before it can finish and
	// stop it.
	b.timer = time.AfterFunc(math.MaxInt64, b.checkIdle)
	b.timer.Reset(w.idle)
	b.state = open
	ended, gone, cause := b.targetEnded, b.gone, b.cause
	b.mu.Unlock()
	c.Release()
	if ended {
		// The target's end, which targetClosed left to this.
		b.sideEnded()
	}
	if gone {
		// Given up while it switched.
		b.abandon(cause)
	}
}

// abandon gives up the dial for cause, or closes the bridge at once once it
// is open.
func (b *bridge) abandon(cause error) {
	b.mu.Lock()
	state := b.state
	if state == dialing {
		// dialed, or upgrade once it has switched, will see it.
		b.gone, b.cause = true, cause
	}
	b.mu.Unlock()
	if state != open {
		return
	}
	b.ws.Load().Abort(cause)
	if up := b.up.Load(); up != nil {
		_ = up.Close()
	}
}

// checkIdle closes a bridge that carried nothing for the idle timeout, and
// looks again when it last carried something otherwise: the first time
// with a close frame, 1001, and if the client has not taken it by the next,
// at once.
func (b *bridge) checkIdle() {
	since := time.Since(time.Unix(0, b.last.Load()))
	if since < b.w.idle {
		b.timer.Reset(b.w.idle - since)
		return
	}
	if b.closing.Swap(true) {
		b.abandon(errIdle)
		return
	}
	_ = b.ws.Load().Close(websocket.CloseGoingAway, "idle timeout")
	if up := b.up.Load(); up != nil {
		_ = up.Close()
	}
	b.timer.Reset(b.w.idle)
}

// fromClient passes a frame the client sent to the target, and holds the
// client's reads while the target has more than the watermark unsent.
func (b *bridge) fromClient(ws *websocket.Connection, fin bool, payload []byte) {
	b.last.Store(time.Now().UnixNano())
	if !b.b64 {
		b.pace.Forward(fib.RelayB, payload)
		b.w.st.toTarget.Add(uint64(len(payload)))
		return
	}
	data, err := b.decode(payload, fin)
	if err != nil {
		_ = ws.Close(websocket.CloseInvalidPayload, "invalid base64")
		return
	}
	if data != nil {
		b.pace.Forward(fib.RelayB, data)
		b.w.st.toTarget.Add(uint64(len(data)))
		bufferpool.Put(data)
	}
}

// decode decodes what the frame payload carries of a base64 message, and
// keeps what does not make a whole group of four for the next frame. The
// result is borrowed from the bufferpool. A message whose base64 does not
// end at a group of four is invalid.
func (b *bridge) decode(payload []byte, fin bool) ([]byte, error) {
	n := int(b.ncarry)
	total := n + len(payload)
	whole := total &^ 3
	if fin && whole != total {
		return nil, base64.CorruptInputError(total)
	}
	src := payload[:max(whole-n, 0)]
	if n > 0 && whole > 0 {
		joined := bufferpool.Get(whole)
		copy(joined, b.carry[:n])
		copy(joined[n:], payload[:whole-n])
		src = joined[:whole]
		defer bufferpool.Put(joined)
	}
	if whole == 0 {
		// Too little for a group: it all waits for the next frame.
		b.ncarry = uint8(copy(b.carry[n:], payload)) + b.ncarry
		return nil, nil
	}
	rest := payload[whole-n:]
	b.ncarry = uint8(copy(b.carry[:], rest))
	dst := bufferpool.Get(base64.StdEncoding.DecodedLen(whole))
	m, err := base64.StdEncoding.Decode(dst, src)
	if err != nil {
		bufferpool.Put(dst)
		return nil, err
	}
	return dst[:m], nil
}

// wsSide is the WebSocket as the relay's side B: what it is sent goes to the
// client as a binary message, or a text one of base64. Its drain is the
// WebSocket's, at half its PendingWriteLimit, which is the watermark.
type wsSide struct {
	b  *bridge
	ws *websocket.Connection
	// above says the last message left more than the limit unsent; only
	// the target's reads, one at a time, send.
	above bool
}

func (s *wsSide) Send(data []byte) error {
	var err error
	if s.b.b64 {
		enc := bufferpool.Get(base64.StdEncoding.EncodedLen(len(data)))
		base64.StdEncoding.Encode(enc, data)
		s.above, err = s.ws.WriteMessageNoWait(websocket.Text, enc)
		bufferpool.Put(enc)
	} else {
		s.above, err = s.ws.WriteMessageNoWait(websocket.Binary, data)
	}
	s.b.w.st.toClient.Add(uint64(len(data)))
	return err
}

// NotifyOutput looks no further than the last send, which said whether the
// WebSocket is past its limit.
func (s *wsSide) NotifyOutput(_ int64, fn func(error)) bool { return s.above && s.ws.OnWritable(fn) }

func (s *wsSide) HoldReadsFor(reason fib.HoldReason, hold bool) { s.ws.HoldReadsFor(reason, hold) }

// CloseAfterSend closes the WebSocket with a close frame behind what it was
// sent, as the target's end does.
func (s *wsSide) CloseAfterSend() { _ = s.ws.Close(websocket.CloseNormal, "") }

func (s *wsSide) Close() error {
	s.ws.Abort(net.ErrClosed)
	return nil
}

// fromTarget passes what the target sent to the client, or keeps it until
// the WebSocket is open, and holds the target's reads while the client has
// more than the watermark unsent.
func (b *bridge) fromTarget(data []byte) {
	b.last.Store(time.Now().UnixNano())
	b.pace.Forward(fib.RelayA, data)
}

// clientClosed ends the target's side once what the client sent has gone.
func (b *bridge) clientClosed() {
	b.pace.Closed(fib.RelayB)
	b.sideEnded()
}

// targetClosed closes the WebSocket once what the target sent has gone, or
// leaves that to upgrade when it is not open yet.
func (b *bridge) targetClosed() {
	b.mu.Lock()
	b.targetEnded = true
	state := b.state
	b.mu.Unlock()
	// The WebSocket is closed once what the target sent has gone: now, or
	// by Attach as it opens. The client's reads may be held for the
	// target's backlog, which will never drain now; its NotifyOutput lifts
	// them as the target closes.
	if b.pace != nil {
		b.pace.Closed(fib.RelayA)
	}
	if state != open {
		return
	}
	b.sideEnded()
}

// sideEnded counts a side's end; once both are over, the bridge lets go of
// what it holds.
func (b *bridge) sideEnded() {
	if b.ended.Add(1) == 2 {
		b.w.st.open.Add(-1)
		b.finish()
	}
}

// finish lets go of what the bridge holds, once: its place among the
// handler's bridges and its connection limit, the upstream's backend and
// the config.
func (b *bridge) finish() {
	b.once.Do(func() {
		if b.timer != nil {
			b.timer.Stop()
		}
		b.remove()
		w := b.w
		if w.pool != nil {
			w.pool.Done(b.backend, b.failed)
		}
		w.conns.Add(-1)
		w.graph.Release()
	})
}

// target is the target connection's handler.
type target bridge

// OnOpen makes the relay, which keeps what the target sends until the
// WebSocket is open: a server that speaks first, as VNC does, has its
// greeting sent once there is somewhere to send it.
func (t *target) OnOpen(up *fib.Connection) {
	b := (*bridge)(t)
	b.pace = fib.NewRelay(up, fib.RelayConfig{Watermark: watermark})
	b.up.Store(up)
}

func (t *target) OnData(_ *fib.Connection, data []byte) { (*bridge)(t).fromTarget(data) }

func (t *target) OnPriorityData(*fib.Connection, []byte) {}

func (t *target) OnClose(*fib.Connection, error) { (*bridge)(t).targetClosed() }

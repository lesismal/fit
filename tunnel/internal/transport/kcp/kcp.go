//go:build linux || darwin || dragonfly || freebsd || netbsd || openbsd || windows

// Package kcp is the KCP transport of the tunnel's links, for networks that
// lose, delay or shape TCP badly: kcp://host:port is one KCP conversation
// on a UDP binding of fib's engine (package fib/kcp), reliable and ordered
// as TCP is but over UDP.
//
// KCP has no handshake and no close: a conversation is ready as soon as it
// is made, and ends when either side stops answering (its idle timeout) or
// closes it. A listener's session is opened when the peer's first segment
// arrives, so the server side of a link opens once the node or proxy has
// sent its first frame. The session's datagrams are not encrypted by KCP
// itself: a link's frames are sealed by the hub's body_password, which a
// kcp listener off a loopback address needs, as a tcp or ws one does.
package kcp

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"sync"
	"time"

	fib "github.com/lesismal/fib"
	fibkcp "github.com/lesismal/fib/kcp"

	"github.com/lesismal/fit/internal/bindcheck"
	"github.com/lesismal/fit/tunnel/internal/transport"
)

func init() { transport.Register(Scheme, relay{}) }

// Scheme is the protocol this transport serves.
const Scheme = "kcp"

const (
	// readBuffer is the most of a session one read takes.
	readBuffer = 32 << 10
	// ackWait is how long CloseAfterSend waits for what it queued to be
	// acknowledged before closing the session anyway: KCP has no close, so
	// closing at once could drop segments the peer had not taken.
	ackWait = 10 * time.Second
)

// config is the KCP of a link: kcptun's "fast3" (NoDelay 1, a 10ms
// interval, Resend 2, no congestion control), in stream mode, so that a
// link's frames go out as bytes of one conversation rather than as
// messages of their own.
func config() fibkcp.Config {
	return fibkcp.Config{
		NoDelay:      1,
		Interval:     10 * time.Millisecond,
		Resend:       2,
		NoCongestion: true,
		StreamMode:   true,
	}
}

// relay is the transport of kcp:// addresses.
type relay struct{}

// Dial makes a KCP conversation with the server at addr and opens it. KCP
// has no handshake, so the conversation is ready at once; the server hears
// of it with the first frame the link sends, after open has run.
func (relay) Dial(engine *fib.Engine, addr string, _ time.Duration, _ transport.ClientOptions, open transport.OpenFunc) (transport.Conn, error) {
	hostport, err := transport.HostPort(addr, Scheme)
	if err != nil {
		return nil, err
	}
	s, err := fibkcp.Dial(engine, hostport, config())
	if err != nil {
		return nil, err
	}
	c := newConn(s, open)
	if c == nil {
		return nil, transport.ErrClosedOpening
	}
	c.start()
	return c, nil
}

// Listen serves KCP on the UDP binding of addr.
func (relay) Listen(engine *fib.Engine, addr string, o transport.ListenOptions, open transport.OpenFunc) (transport.Listener, error) {
	hostport, err := transport.HostPort(addr, Scheme)
	if err != nil {
		return nil, err
	}
	if err := bindcheck.Free("udp", hostport); err != nil {
		return nil, err
	}
	cfg := fibkcp.ServerConfig{Config: config()}
	if o.MaxConns > 0 {
		cfg.MaxSessions = o.MaxConns
	}
	srv, err := fibkcp.Listen(engine, hostport, cfg)
	if err != nil {
		return nil, err
	}
	l := &listener{srv: srv, open: open, filter: o.Filter, conns: map[*conn]struct{}{}}
	go l.accept()
	return l, nil
}

// listener accepts the sessions of the KCP server.
type listener struct {
	srv    *fibkcp.Server
	open   transport.OpenFunc
	filter func(netip.AddrPort) bool
	mu     sync.Mutex
	conns  map[*conn]struct{}
	closed bool
}

// accept takes the sessions as they open, refusing those the access filter
// refuses, and opens each that is left.
func (l *listener) accept() {
	for {
		c, err := l.srv.Accept()
		if err != nil {
			return
		}
		s, ok := c.(*fibkcp.Session)
		if !ok {
			_ = c.Close()
			continue
		}
		if l.filter != nil && !l.filter(s.RemoteAddrPort()) {
			_ = s.Close()
			continue
		}
		cn := newConn(s, l.open)
		if cn == nil {
			continue
		}
		l.mu.Lock()
		if l.closed {
			l.mu.Unlock()
			_ = cn.Close()
			return
		}
		l.conns[cn] = struct{}{}
		l.mu.Unlock()
		cn.start()
	}
}

// URL is the address peers dial.
func (l *listener) URL() string { return Scheme + "://" + dialable(l.srv.Addr()) }

// Close stops listening and closes the links it carries.
func (l *listener) Close() error {
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return nil
	}
	l.closed = true
	conns := make([]*conn, 0, len(l.conns))
	for c := range l.conns {
		conns = append(conns, c)
	}
	l.mu.Unlock()
	err := l.srv.Close()
	for _, c := range conns {
		_ = c.Close()
	}
	return err
}

// dialable is addr as peers dial it, an unspecified host being the
// loopback.
func dialable(addr net.Addr) string {
	ua, ok := addr.(*net.UDPAddr)
	if !ok || ua == nil {
		if addr == nil {
			return ""
		}
		return addr.String()
	}
	ip := ua.IP
	if ip == nil || ip.IsUnspecified() {
		ip = net.IPv4(127, 0, 0, 1)
	}
	return net.JoinHostPort(ip.String(), fmt.Sprint(ua.Port))
}

// conn is a link's transport.Conn on a KCP session.
type conn struct {
	s      *fibkcp.Session
	q      *transport.SendQueue
	h      transport.Handler
	local  net.Addr
	remote net.Addr
	once   sync.Once
	// hmu keeps the handler's calls one at a time: a panic, or a queue past
	// its limit, ends the conn from another goroutine than the reader's, and
	// OnClose must not run beside OnData.
	hmu sync.Mutex
}

// newConn makes the conn of s and gives it the link's handler, or closes
// the session when open refuses it. It starts nothing: start does.
func newConn(s *fibkcp.Session, open transport.OpenFunc) *conn {
	c := &conn{s: s, q: transport.NewSendQueue(transport.DefaultSendQueue), local: s.LocalAddr(), remote: s.RemoteAddr()}
	c.h = open(c)
	if c.h == nil {
		_ = s.Close()
		return nil
	}
	return c
}

// start runs the writer and the reader of the session.
func (c *conn) start() {
	go c.writeLoop()
	go c.readLoop()
}

// Send queues b to go out after what earlier Sends queued; it does not
// block.
func (c *conn) Send(b []byte) error { return c.q.Put(b) }

// SetQueueLimit sets the most the link may have queued to send.
func (c *conn) SetQueueLimit(n int64) { c.q.SetLimit(n) }

// Close closes the session at once, dropping what is queued.
func (c *conn) Close() error {
	c.finish(transport.ErrQueueClosed)
	_ = c.s.Close()
	return nil
}

// CloseAfterSend closes the session once what is queued has gone out and
// been acknowledged, or after ackWait.
func (c *conn) CloseAfterSend() {
	c.q.Drain()
}

func (c *conn) LocalAddr() net.Addr  { return c.local }
func (c *conn) RemoteAddr() net.Addr { return c.remote }

// writeLoop writes the queued sends, in order, and ends the conn when the
// queue is done or the session fails.
func (c *conn) writeLoop() {
	for {
		b, err := c.q.Take()
		if err != nil {
			if errors.Is(err, io.EOF) {
				c.finish(nil)
				return
			}
			c.finish(err)
			return
		}
		if _, err := c.s.Write(b); err != nil {
			c.finish(err)
			return
		}
	}
}

// readLoop hands what arrives to the link, and ends the conn when the
// session does.
func (c *conn) readLoop() {
	buf := make([]byte, readBuffer)
	for {
		n, err := c.s.Read(buf)
		if n > 0 {
			if perr := c.deliver(buf[:n]); perr != nil {
				c.finish(perr)
				return
			}
		}
		if err != nil {
			c.finish(err)
			return
		}
	}
}

// deliver calls the link's OnData, and reports a panic in it as the error
// the conn ends with, as the engine closes a connection whose handler
// panicked.
func (c *conn) deliver(data []byte) (err error) {
	c.hmu.Lock()
	defer c.hmu.Unlock()
	defer func() {
		if r := recover(); r != nil {
			err = transport.PanicError{Value: r}
		}
	}()
	c.h.OnData(data)
	return nil
}

// finish closes the conn once: the queue, the session, and the link's
// handler.
func (c *conn) finish(err error) {
	c.once.Do(func() {
		c.q.Close(err)
		// CloseAfterSend waits for what it queued to be acknowledged, so
		// that the peer gets it before the session goes; KCP has no FIN.
		if err == nil {
			deadline := time.Now().Add(ackWait)
			for c.s.WaitSend() > 0 && time.Now().Before(deadline) {
				time.Sleep(10 * time.Millisecond)
			}
		}
		_ = c.s.Close()
		if c.h != nil {
			func() {
				c.hmu.Lock()
				defer c.hmu.Unlock()
				defer func() { _ = recover() }()
				c.h.OnClose(err)
			}()
		}
	})
}

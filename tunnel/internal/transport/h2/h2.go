//go:build linux || darwin || dragonfly || freebsd || netbsd || openbsd || windows

// Package h2 is the HTTP/2 transport of the tunnel's links, for networks
// that let HTTP/2 through and little else, and for a proxy that terminates
// TLS in front of the hub: h2://host:port/path is an HTTP/2 connection over
// TLS, and h2c://host:port/path the same in the clear (HTTP/2 with prior
// knowledge).
//
// A link is one POST on the path, whose request body carries what the node
// or proxy sends and whose response body carries what the hub sends: the
// stream is full duplex, and the link's frames are the bytes either way.
// The server answers the request 200 and leaves it open, as a duplex
// (package fib/http ServeDuplex), so the connection can carry other
// requests, though a link uses it alone. The frames are sealed by the hub's
// body_password, which an h2c listener off a loopback address needs, as a
// tcp or ws one does.
//
// The link's frames go out from a bounded queue on a goroutine of the
// connection's own, because neither an HTTP duplex' write nor an HTTP
// client's request body can be written without the risk of waiting: Send
// never blocks a fib worker, and a queue past its limit closes the link.
package h2

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	stdhttp "net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	fib "github.com/lesismal/fib"
	fibhttp "github.com/lesismal/fib/http"
	fibtls "github.com/lesismal/fib/tls"

	"github.com/lesismal/fit/internal/bindcheck"
	"github.com/lesismal/fit/tunnel/internal/transport"
)

func init() {
	transport.Register(Scheme, relay{})
	transport.Register(SchemeClear, relay{})
}

// The protocols this transport serves: h2 over TLS, h2c in the clear.
const (
	Scheme      = "h2"
	SchemeClear = "h2c"
)

// ALPN is the TLS application protocol of an h2 listener: HTTP/2, and
// nothing else, since the link needs only that.
const ALPN = "h2"

const (
	// DefaultPath is the path of a link's request when an address leaves it
	// out.
	DefaultPath = "/tunnel"
	// readBuffer is the most of a link one read takes.
	readBuffer = 32 << 10
	// handshakeTimeout bounds the dial, and an HTTP header's arrival.
	handshakeTimeout = 10 * time.Second
	// maxHeaderBytes bounds a request's header: a link's is small.
	maxHeaderBytes = 16 << 10
	// idleTimeout retires a connection that carries no stream for that long.
	idleTimeout = 5 * time.Minute
)

// ErrProtocol is what a dial reports when the server answers the link's
// request with anything but 200.
var ErrProtocol = errors.New("h2: the hub did not accept the link")

// relay is the transport of h2:// and h2c:// addresses.
type relay struct{}

// path returns the listener's path, that of addr or DefaultPath.
func path(u *url.URL) (string, error) {
	p := u.Path
	if p == "" {
		p = DefaultPath
	}
	if !strings.HasPrefix(p, "/") {
		return "", fmt.Errorf("tunnel: %q does not have a path starting with '/'", u.String())
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("tunnel: %q has a query or a fragment, which an address does not", u.String())
	}
	return p, nil
}

// hostport returns addr's host and port, which an h2 or h2c address needs.
func hostport(u *url.URL) (string, error) {
	if u.Hostname() == "" || u.Port() == "" {
		return "", fmt.Errorf("tunnel: %q is not a %s:// URL with a host and port", u.String(), u.Scheme)
	}
	return u.Host, nil
}

// Dial opens an HTTP/2 connection to addr, posts the link's request on its
// path over it, and opens the link once the hub has answered 200. A TLS
// dial checks the hub's certificate as opts says. It waits for the answer
// for at most timeout, and not on a fib worker.
func (relay) Dial(engine *fib.Engine, addr string, timeout time.Duration, opts transport.ClientOptions, open transport.OpenFunc) (transport.Conn, error) {
	u, err := transport.ParseURL(addr)
	if err != nil {
		return nil, err
	}
	secure := u.Scheme == Scheme
	if !secure && u.Scheme != SchemeClear {
		return nil, fmt.Errorf("tunnel: %q is not an h2:// or h2c:// address", addr)
	}
	hp, err := hostport(u)
	if err != nil {
		return nil, err
	}
	p, err := path(u)
	if err != nil {
		return nil, err
	}
	if timeout <= 0 {
		timeout = handshakeTimeout
	}
	target := "http://" + hp + p
	cfg := fibhttp.DefaultClientConfig()
	cfg.Timeout = 0
	cfg.ResponseHeaderTimeout = timeout
	cfg.StreamResponseBody = true
	cfg.StreamResponseBodyThreshold = 0
	cfg.StreamUnknownLengthAtHeader = true
	cfg.MaxConnsPerHost = 1
	cfg.MaxIdleConnsPerHost = 0
	cfg.ReadIdleTimeout = 30 * time.Second
	cfg.PingTimeout = 15 * time.Second
	if secure {
		target = "https://" + hp + p
		tc, err := transport.TLSClientConfig(u, opts, ALPN, false)
		if err != nil {
			return nil, err
		}
		cfg.TLSConfig = tc
	} else {
		cfg.UnencryptedHTTP2 = true
	}
	ctx, cancel := context.WithCancel(context.Background())
	pr, pw := io.Pipe()
	req, err := stdhttp.NewRequestWithContext(ctx, stdhttp.MethodPost, target, pr)
	if err != nil {
		cancel()
		return nil, err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	c := &clientConn{
		q:      transport.NewSendQueue(transport.DefaultSendQueue),
		pw:     pw,
		cancel: cancel,
		remote: hostAddr(hp),
		client: fibhttp.NewClient(engine, cfg),
	}
	opened := make(chan error, 1)
	c.client.Start(req, func(resp *fibhttp.ClientResponse, err error) {
		if err != nil {
			c.opened(opened, err)
			return
		}
		if resp.StatusCode != stdhttp.StatusOK {
			resp.Close()
			c.opened(opened, fmt.Errorf("%w: %s answered %s", ErrProtocol, target, resp.Status))
			return
		}
		if c.abandoned.Load() {
			resp.Close()
			return
		}
		c.hmu.Lock()
		h := open(c)
		if h != nil {
			c.h = h
		}
		c.hmu.Unlock()
		if h == nil {
			resp.Close()
			c.opened(opened, transport.ErrClosedOpening)
			return
		}
		resp.OnBody(func(data []byte, fin bool, err error) {
			if len(data) > 0 {
				if perr := c.deliver(data); perr != nil {
					c.finish(perr)
					return
				}
			}
			if fin {
				c.finish(err)
			}
		})
		c.opened(opened, nil)
	})
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case err = <-opened:
	case <-timer.C:
		err = fmt.Errorf("%w: the hub did not answer %s in %s", ErrProtocol, target, timeout)
	}
	if err != nil {
		c.abandoned.Store(true)
		c.finish(err)
		return nil, err
	}
	go c.writeLoop()
	return c, nil
}

// hostAddr is a host and port as a net.Addr, without a lookup: the hub's
// address, for the pages and the logs.
type hostAddr string

func (a hostAddr) Network() string { return "tcp" }
func (a hostAddr) String() string  { return string(a) }

// Listen serves an HTTP/2 server on addr (h2, with o's certificate) or in
// the clear (h2c), whose requests on the path become links.
func (relay) Listen(engine *fib.Engine, addr string, o transport.ListenOptions, open transport.OpenFunc) (transport.Listener, error) {
	u, err := transport.ParseURL(addr)
	if err != nil {
		return nil, err
	}
	secure := u.Scheme == Scheme
	if !secure && u.Scheme != SchemeClear {
		return nil, fmt.Errorf("tunnel: %q is not an h2:// or h2c:// address", addr)
	}
	hp, err := hostport(u)
	if err != nil {
		return nil, err
	}
	p, err := path(u)
	if err != nil {
		return nil, err
	}
	if secure && o.Cert == nil {
		return nil, errors.New("h2: a listener needs a certificate")
	}
	if err := bindcheck.Free("tcp", hp); err != nil {
		return nil, err
	}
	h := &handler{path: p, open: open}
	cfg := fibhttp.Config{
		StreamRequestBody: true,
		// The handler of a link's request runs as its header arrives, so
		// that the server can answer 200 and open the link before the
		// client has sent anything: a request's body of a link never ends.
		StreamRequestBodyAtHeader: func(r *stdhttp.Request) bool { return r.URL.Path == p },
		ReadHeaderTimeout:         handshakeTimeout,
		HTTP2Only:                 true,
		MaxHeaderBytes:            maxHeaderBytes,
		IdleTimeout:               idleTimeout,
	}
	srv := fibhttp.NewHandlerWithConfig(cfg, h)
	var fh fib.Handler = srv
	if secure {
		fh = fibtls.NewServer(transport.ServerTLSConfig(*o.Cert, ALPN), srv)
	}
	return transport.ListenFib(engine, hp, fh, o.Filter, func(hp string) string {
		return u.Scheme + "://" + hp + p
	})
}

// handler makes a link of each request on its path.
type handler struct {
	path string
	open transport.OpenFunc
}

// ServeHTTP takes a request on the listener's path, a POST over HTTP/2, and
// makes its stream the link's.
func (h *handler) ServeHTTP(c *fibhttp.Context) {
	if c.Request.URL.Path != h.path {
		_ = c.Respond(stdhttp.StatusNotFound, "text/plain; charset=utf-8", []byte("404 page not found\n"))
		return
	}
	if c.Request.Method != stdhttp.MethodPost {
		_ = c.Respond(stdhttp.StatusMethodNotAllowed, "text/plain; charset=utf-8", []byte("405 method not allowed\n"))
		return
	}
	if err := c.ServeDuplex(h.duplex); err != nil {
		_ = c.Respond(stdhttp.StatusInternalServerError, "text/plain; charset=utf-8", []byte("500 "+err.Error()+"\n"))
	}
}

// duplex runs the link of one request, on the goroutine ServeDuplex gives
// it, until the stream ends.
func (h *handler) duplex(d *fibhttp.Duplex) {
	c := &serverConn{
		d:      d,
		q:      transport.NewSendQueue(transport.DefaultSendQueue),
		local:  connAddr(d.Context().Conn, false),
		remote: connAddr(d.Context().Conn, true),
	}
	// 200 begins the response, which stays open for the link; the client
	// waits for it before it opens its side.
	if err := d.Flush(); err != nil {
		_ = d.Close()
		return
	}
	c.h = h.open(c)
	if c.h == nil {
		_ = d.Close()
		return
	}
	go c.writeLoop()
	c.readLoop()
}

// connAddr is c's remote address, or its local one.
func connAddr(c *fib.Connection, remote bool) net.Addr {
	if c == nil {
		return nil
	}
	if remote {
		return c.RemoteAddr()
	}
	return c.LocalAddr()
}

// serverConn is a link's transport.Conn on the server side of an HTTP/2
// stream.
type serverConn struct {
	d      *fibhttp.Duplex
	q      *transport.SendQueue
	h      transport.Handler
	local  net.Addr
	remote net.Addr
	once   sync.Once
	// hmu keeps the handler's calls one at a time; see kcp's conn.
	hmu sync.Mutex
	// wmu keeps the stream's writes, flushes and close one at a time: a
	// Duplex must not be closed while a Write runs.
	wmu sync.Mutex
}

// Send queues b to go out after what earlier Sends queued; it does not
// block.
func (c *serverConn) Send(b []byte) error { return c.q.Put(b) }

// SetQueueLimit sets the most the link may have queued to send.
func (c *serverConn) SetQueueLimit(n int64) { c.q.SetLimit(n) }

// Close ends the stream at once, dropping what is queued.
func (c *serverConn) Close() error {
	c.finish(transport.ErrQueueClosed)
	return nil
}

// CloseAfterSend ends the stream once what is queued has gone out.
func (c *serverConn) CloseAfterSend() { c.q.Drain() }

func (c *serverConn) LocalAddr() net.Addr  { return c.local }
func (c *serverConn) RemoteAddr() net.Addr { return c.remote }

// writeLoop writes the queued frames to the stream, in order, and ends the
// link when the queue is done or fails.
func (c *serverConn) writeLoop() {
	for {
		b, err := c.q.Take()
		if err != nil {
			if errors.Is(err, io.EOF) {
				// What is queued has gone; end the stream, flushing what
				// the response holds.
				c.endStream()
				c.finish(nil)
				return
			}
			c.finish(err)
			return
		}
		if err := c.write(b); err != nil {
			c.finish(err)
			return
		}
	}
}

// write sends b through the stream and flushes it, one writer at a time.
func (c *serverConn) write(b []byte) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	if _, err := c.d.Write(b); err != nil {
		return err
	}
	return c.d.Flush()
}

// endStream ends the duplex, waiting for a write under way.
func (c *serverConn) endStream() {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	_ = c.d.Close()
}

// readLoop hands what arrives on the stream to the link, and ends it when
// the stream does.
func (c *serverConn) readLoop() {
	buf := make([]byte, readBuffer)
	for {
		n, err := c.d.Read(buf)
		if n > 0 {
			if perr := c.deliver(buf[:n]); perr != nil {
				c.finish(perr)
				return
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				err = nil
			}
			c.finish(err)
			return
		}
	}
}

// deliver calls the link's OnData, a panic in it ending the link.
func (c *serverConn) deliver(data []byte) (err error) {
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

// finish ends the link once: the queue, the stream, and the handler.
func (c *serverConn) finish(err error) {
	c.once.Do(func() {
		c.q.Close(err)
		c.endStream()
		c.closer(err)
	})
}

// closer calls the handler's OnClose, guarded as deliver is.
func (c *serverConn) closer(err error) {
	c.hmu.Lock()
	defer c.hmu.Unlock()
	defer func() { _ = recover() }()
	c.h.OnClose(err)
}

// clientConn is a link's transport.Conn on the client side of an HTTP/2
// stream.
type clientConn struct {
	q      *transport.SendQueue
	h      transport.Handler
	pw     *io.PipeWriter
	cancel context.CancelFunc
	remote net.Addr
	client *fibhttp.Client
	once   sync.Once
	hmu    sync.Mutex
	// abandoned is set when the dial gave up before the hub answered: the
	// answer that comes after must not open a link.
	abandoned atomic.Bool
}

// Send queues b to go out after what earlier Sends queued; it does not
// block.
func (c *clientConn) Send(b []byte) error { return c.q.Put(b) }

// SetQueueLimit sets the most the link may have queued to send.
func (c *clientConn) SetQueueLimit(n int64) { c.q.SetLimit(n) }

// Close ends the request and the connection at once, dropping what is
// queued.
func (c *clientConn) Close() error {
	c.finish(transport.ErrQueueClosed)
	return nil
}

// CloseAfterSend ends the request's body once what is queued has gone out,
// and with it the stream.
func (c *clientConn) CloseAfterSend() { c.q.Drain() }

func (c *clientConn) LocalAddr() net.Addr  { return nil }
func (c *clientConn) RemoteAddr() net.Addr { return c.remote }

// opened reports the dial's outcome once.
func (c *clientConn) opened(ch chan<- error, err error) {
	select {
	case ch <- err:
	default:
	}
}

// writeLoop writes the queued frames to the request's body, in order.
func (c *clientConn) writeLoop() {
	for {
		b, err := c.q.Take()
		if err != nil {
			if errors.Is(err, io.EOF) {
				_ = c.pw.Close()
				return
			}
			c.finish(err)
			return
		}
		if _, err := c.pw.Write(b); err != nil {
			c.finish(err)
			return
		}
	}
}

// deliver calls the link's OnData, a panic in it ending the link.
func (c *clientConn) deliver(data []byte) (err error) {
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

// finish ends the link once: the queue, the request, and the handler.
func (c *clientConn) finish(err error) {
	c.once.Do(func() {
		c.q.Close(err)
		if err != nil {
			_ = c.pw.CloseWithError(err)
		} else {
			_ = c.pw.Close()
		}
		c.cancel()
		c.client.Close()
		c.hmu.Lock()
		defer c.hmu.Unlock()
		defer func() { _ = recover() }()
		if c.h != nil {
			c.h.OnClose(err)
		}
	})
}

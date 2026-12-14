package hub

import (
	"net"
	stdhttp "net/http"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lesismal/fib"
	"github.com/lesismal/fib/websocket"

	"github.com/lesismal/fit/config"
	"github.com/lesismal/fit/internal/bindcheck"
	"github.com/lesismal/fit/tunnel/internal/common"
	"github.com/lesismal/fit/tunnel/internal/transport/ws"
	"github.com/lesismal/fit/tunnel/internal/wscrypt"
)

// The console socket, the console pages' encrypted WebSocket: each WebSocket,
// once the hellos are exchanged, gets a TCP connection of its own to the
// console, and the two pass on what they receive, the WebSocket's messages
// opened, the console's bytes sealed, one message per piece of at most
// sealChunk. Each side's reads wait for the other's backlog (rule 8), and
// what arrives before the console is connected holds the WebSocket's
// reads. The WebSockets are fib's, served as ws.NewServer serves them, and
// each carries its proxy as its attachment.

// sealChunk is the most of the console's bytes one message carries.
const sealChunk = 64 << 10

// maxSocketMessage bounds a message the socket takes: a sealed chunk, with
// room to spare.
const maxSocketMessage = 2 * sealChunk

// socketDialTimeout bounds the connect to the console.
const socketDialTimeout = 5 * time.Second

// socketAuthTimeout is how long a WebSocket may take to prove it knows the
// password, with a first message that opens, before it is closed: until
// then anyone who reaches the address could hold its place.
var socketAuthTimeout = 10 * time.Second

// unauthPerIP is the most WebSockets from one IP address that may be open
// at once and not have proven the password: a share of max_conns, so that
// one address cannot hold every place.
func unauthPerIP(conns int64) int64 {
	return max(1, conns/4)
}

// socket is the console socket's binding.
type socket struct {
	address string
	index   int
	h       *socketHandler
}

// applySocket moves the console socket to cfg, which may be nil for none:
// it listens anew only when its address changes. amu is held.
func (s *Hub) applySocket(cfg *config.TunnelConsoleSocket) error {
	if s.socket != nil && cfg != nil && s.socket.address == cfg.Address {
		s.socket.h.max.Store(int64(cfg.Conns()))
		return nil
	}
	if s.socket != nil {
		_ = s.h.Engine.RemoveBinding(s.socket.index)
		s.socket.h.closeAll()
		s.socket = nil
		s.lmu.Lock()
		s.socketAddr = ""
		s.lmu.Unlock()
	}
	if cfg == nil {
		return nil
	}
	if err := bindcheck.Free("tcp", cfg.Address); err != nil {
		return err
	}
	h := &socketHandler{s: s, conns: map[*websocket.Connection]*proxy{}, unauth: map[netip.Addr]int{}}
	h.max.Store(int64(cfg.Conns()))
	wcfg := websocket.DefaultConfig()
	wcfg.MaxMessageBytes = maxSocketMessage
	wcfg.PendingWriteLimit = common.Watermark
	// The socket's Gate holds reads past the watermark and waits for the
	// queue to drain; fib 1.13 closes a connection whose send queue passes a
	// cap, which would drop a slow console before the Gate's hold ends it, so
	// the connection keeps the limit the engine gives it, none when it has
	// none.
	wcfg.MaxWriteQueueBytes = -1
	i, err := s.h.Engine.AddBinding(fib.Binding{Addr: cfg.Address, Handler: ws.NewServer(wcfg, h, ""), Filter: s.gate.Allows})
	if err != nil {
		return err
	}
	s.socket = &socket{address: cfg.Address, index: i, h: h}
	if addrs, err := s.h.Engine.BindingAddrs(i); err == nil && len(addrs) > 0 {
		s.lmu.Lock()
		s.socketAddr = addrs[0].String()
		s.lmu.Unlock()
		s.log.Infof("console over an encrypted WebSocket on ws://%s/", addrs[0])
	}
	return nil
}

// SocketAddr returns where the console socket listens, or "".
func (s *Hub) SocketAddr() string {
	s.lmu.Lock()
	defer s.lmu.Unlock()
	return s.socketAddr
}

// socketHandler is the websocket.Handler of the socket's WebSockets.
type socketHandler struct {
	s   *Hub
	max atomic.Int64

	// mu guards conns, the open WebSockets, which bound their number and
	// are closed as the socket stops.
	mu     sync.Mutex
	conns  map[*websocket.Connection]*proxy
	closed bool
	// unauth counts, by IP address, the WebSockets that have not proven
	// the password.
	unauth map[netip.Addr]int
}

// proxy is one WebSocket and its connection to the console.
type proxy struct {
	h      *socketHandler
	ws     *websocket.Connection
	addr   net.Addr
	wsGate *common.Gate
	hello  []byte
	secret wscrypt.Secret
	// ip is where the WebSocket came from; it counts in the handler's
	// unauth until the WebSocket proves the password or closes, under the
	// handler's lock.
	ip      netip.Addr
	counted bool
	timer   *time.Timer

	mu      sync.Mutex
	sess    *wscrypt.Session
	up      *fib.Connection
	upGate  *common.Gate
	dialing bool
	pending [][]byte
	closed  bool
}

func (h *socketHandler) OnOpen(c *websocket.Connection, _ *stdhttp.Request) {
	set := h.s.settings()
	addr := c.RemoteAddr()
	ip := addrIP(addr)
	h.mu.Lock()
	conns := h.max.Load()
	if h.closed || int64(len(h.conns)) >= conns || set.secret == nil || int64(h.unauth[ip]) >= unauthPerIP(conns) {
		h.mu.Unlock()
		c.Abort(nil)
		return
	}
	p := &proxy{h: h, ws: c, addr: addr, wsGate: common.NewGate(c), hello: wscrypt.Hello(), secret: set.secret, ip: ip, counted: true}
	h.conns[c] = p
	c.SetAttachment(p)
	h.unauth[ip]++
	// Set under the lock, so that authed and close find it.
	p.timer = time.AfterFunc(socketAuthTimeout, func() {
		h.mu.Lock()
		waiting := p.counted
		h.mu.Unlock()
		if waiting {
			h.s.log.Warnf("console socket: %s did not prove the password in %v", addr, socketAuthTimeout)
			c.Abort(nil)
		}
	})
	h.mu.Unlock()
	_ = c.WriteMessage(websocket.Binary, p.hello)
}

// uncount takes p off the WebSockets that have not proven the password.
func (h *socketHandler) uncount(p *proxy) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !p.counted {
		return
	}
	p.counted = false
	p.timer.Stop()
	if h.unauth[p.ip] <= 1 {
		delete(h.unauth, p.ip)
	} else {
		h.unauth[p.ip]--
	}
}

func (h *socketHandler) OnMessage(c *websocket.Connection, _ websocket.Opcode, data []byte) {
	if p, ok := c.Attachment().(*proxy); ok {
		p.message(data)
	}
}

func (h *socketHandler) OnClose(c *websocket.Connection, _ uint16, _ string, _ error) {
	p, ok := c.Attachment().(*proxy)
	if !ok {
		return
	}
	h.mu.Lock()
	delete(h.conns, c)
	h.mu.Unlock()
	h.uncount(p)
	p.close()
}

// closeAll closes every WebSocket, as the socket stops.
func (h *socketHandler) closeAll() {
	h.mu.Lock()
	h.closed = true
	conns := make([]*websocket.Connection, 0, len(h.conns))
	for c := range h.conns {
		conns = append(conns, c)
	}
	h.mu.Unlock()
	for _, c := range conns {
		c.Abort(nil)
	}
}

// message is the proxy's hello, and then what the browser sends,
// encrypted.
func (p *proxy) message(data []byte) {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	if p.sess == nil {
		sess, err := wscrypt.NewSession(p.secret, p.hello, data, true)
		p.sess = sess
		p.mu.Unlock()
		if err != nil {
			p.ws.Abort(err)
		}
		return
	}
	plain, err := p.sess.Open(data)
	if err != nil {
		p.mu.Unlock()
		p.h.s.log.Warnf("console socket: a message from %s failed to decrypt; is the password right?", p.addr)
		p.ws.Abort(err)
		return
	}
	// A message that opens proves the password.
	p.h.uncount(p)
	if len(plain) == 0 {
		// A proof alone, which a web proxy sends after its hello.
		p.mu.Unlock()
		return
	}
	if up := p.up; up != nil {
		p.mu.Unlock()
		_ = up.Send(plain)
		p.wsGate.Pace(common.Out(up))
		return
	}
	// The console is not connected yet: what arrives waits, and the
	// WebSocket's reads with it.
	p.pending = append(p.pending, plain)
	p.wsGate.Hold()
	dial := !p.dialing
	p.dialing = true
	p.mu.Unlock()
	if !dial {
		return
	}
	addr := consoleAddr(p.h.s.console.Addr())
	if addr == "" {
		p.ws.Abort(nil)
		return
	}
	err = p.h.s.h.Engine.DialWithHandler("tcp", addr, socketDialTimeout, &socketUpstream{p: p}, func(_ *fib.Connection, err error) {
		if err != nil {
			p.ws.Abort(err)
		}
	})
	if err != nil {
		p.ws.Abort(err)
	}
}

// consoleAddr is where the console is dialed: its address, with an
// unspecified host the loopback.
func consoleAddr(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return ""
	}
	if ip := net.ParseIP(host); host == "" || ip != nil && ip.IsUnspecified() {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port)
}

func (p *proxy) close() {
	p.mu.Lock()
	p.closed = true
	up := p.up
	p.pending = nil
	p.mu.Unlock()
	if up != nil {
		up.CloseAfterSend()
	}
}

// socketUpstream is the handler of a proxy's connection to the console.
type socketUpstream struct{ p *proxy }

func (u *socketUpstream) OnOpen(c *fib.Connection) {
	p := u.p
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		_ = c.Close()
		return
	}
	p.up, p.upGate = c, common.NewGate(c)
	pending := p.pending
	p.pending = nil
	p.mu.Unlock()
	for _, b := range pending {
		_ = c.Send(b)
	}
	p.wsGate.Release()
	p.wsGate.Pace(common.Out(c))
}

// OnData seals what the console sends, a message per piece.
func (u *socketUpstream) OnData(_ *fib.Connection, data []byte) {
	p := u.p
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed || p.sess == nil {
		return
	}
	for len(data) > 0 {
		n := min(len(data), sealChunk)
		// Sealed and sent under the lock, so that the messages go out in
		// the order of their numbers.
		_ = p.ws.WriteMessage(websocket.Binary, p.sess.Seal(data[:n]))
		data = data[n:]
	}
	p.upGate.Pace(p.ws)
}

func (u *socketUpstream) OnPriorityData(*fib.Connection, []byte) {}

func (u *socketUpstream) OnClose(*fib.Connection, error) {
	_ = u.p.ws.Close(websocket.CloseNormal, "")
}

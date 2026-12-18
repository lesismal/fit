// Package listener binds the listeners of a runtime graph on one fib engine
// and dispatches the requests they take to the graph's routes.
//
// Every listener is a binding of the same engine, so all of them share one
// event loop, task pool and buffer pool. A request takes a reference to the
// graph that is current when it arrives and keeps it until its handler
// returns, so a graph swapped in later serves only the requests that start
// after the swap.
//
// Reload moves the server to a new graph: a listener whose name, address and
// protocols are unchanged keeps its binding and its connections; the others
// are bound before the graph is swapped in, and those the new graph lacks are
// drained after, finishing the requests they have.
package listener

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	stdhttp "net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	fib "github.com/lesismal/fib"
	fibhttp "github.com/lesismal/fib/http"
	"github.com/lesismal/fib/http3"
	"github.com/lesismal/fib/mux"
	fibtls "github.com/lesismal/fib/tls"

	"github.com/lesismal/fit/access"
	"github.com/lesismal/fit/config"
	"github.com/lesismal/fit/internal/bindcheck"
	"github.com/lesismal/fit/internal/fibconf"
	"github.com/lesismal/fit/l4"
	"github.com/lesismal/fit/observe"
	"github.com/lesismal/fit/runtime"
	"github.com/lesismal/fit/tlsmgr"
)

// DefaultDrainTimeout is how long a listener a reload removed may take to
// finish the requests it has, unless SetDrainTimeout says otherwise.
const DefaultDrainTimeout = 30 * time.Second

// Server serves the listeners of a Runtime's graph.
type Server struct {
	rt      *runtime.Runtime
	engine  *fib.Engine
	running chan error

	// kernelTLS is engine.kernel_tls_offload, read when fit starts as the
	// rest of engine is: TLS listeners that do not decide for themselves
	// hand their connections' sealing to the kernel right after the
	// handshake (see kernelTLSFor).
	kernelTLS bool

	mu    sync.Mutex // orders reloads
	bound []*binding // the current graph's listeners, in its order
	drain time.Duration
}

// binding is a listener the engine serves.
type binding struct {
	// index and udpIndex are the engine's bindings for the listener's TCP
	// protocols and for HTTP/3, or -1 for one it does not have.
	index     int
	udpIndex  int
	name      string
	address   string
	protocols []string
	// certs picks the certificates of its handshakes, for a listener with
	// TLS: the Manager of the graph's listener, replaced when a reload keeps
	// the binding, so that a change of certificates needs no new binding.
	certs atomic.Pointer[certs]
	// clientAuth identifies how it verifies client certificates, if it
	// does; a reload that changes it binds it anew, since the TLS
	// configuration is fixed once the binding is made.
	clientAuth [sha256.Size]byte
	// maxHeaderBytes, maxBodyBytes, maxStreamedBodyBytes and maxChunks are
	// the limits its handlers were made with; a reload that changes them
	// binds it anew.
	maxHeaderBytes       int
	maxBodyBytes         int64
	maxStreamedBodyBytes int64
	maxChunks            int
	maxHTTP2Streams      int
	streamResetBurst     int
	streamResetRate      int
	// proxyTrusted are the addresses its HTTP takes PROXY headers from, and
	// socks identifies its SOCKS rules; a reload that changes either binds
	// it anew.
	proxyTrusted l4.Trusted
	socks        string
	// mptcp is whether its TCP connections were bound asking for Multipath
	// TCP; a reload that changes it binds it anew, since a listening
	// socket's transport is fixed once it is made.
	mptcp bool
	// kernelTLS is whether its TLS connections hand their sealing to the
	// kernel right after the handshake; a reload that changes it binds it
	// anew, since the TLS handler is fixed once the binding is made.
	kernelTLS bool
	// maxTLSVersion is the newest TLS version its TCP connections may use;
	// a reload that changes it binds it anew, as clientAuth does.
	maxTLSVersion uint16
	// addr is where it listens: its TCP address, or for HTTP/3 alone its
	// UDP one; udpAddr is HTTP/3's.
	addr    net.Addr
	udpAddr net.Addr
	// accept is the policy its sockets ask about each TCP connection and
	// each new UDP peer as fib accepts them, and socks the one its socks
	// checks clients against: the current graph's listener's AcceptAccess
	// and SOCKSAccess, taken on when a reload keeps the binding.
	accept      access.Gate
	socksAccess access.Gate
	filter      func(netip.AddrPort) bool
}

// setAccess has b go by l's policies.
func (b *binding) setAccess(l *runtime.Listener) {
	b.accept.Set(l.AcceptAccess)
	b.socksAccess.Set(l.SOCKSAccess)
}

// certs is a listener's tlsmgr.Manager, as a binding holds it.
type certs struct{ tlsmgr.Manager }

// same reports whether b can serve the listener l as it is: the same name,
// address and protocols, and TLS or not as l has it, and the same TLS
// versions and client authentication, limits,
// proxy trust, SOCKS rules and Multipath TCP choice, each of which is fixed
// in the binding. Its certificates may differ: b takes on l's when it is
// kept.
func (b *binding) same(l *runtime.Listener) bool {
	return b.name == l.Name && b.address == l.Address && slices.Equal(b.protocols, l.Protocols) &&
		(b.certs.Load() != nil) == (l.Certificates != nil) &&
		b.maxHeaderBytes == l.MaxHeaderBytes && b.maxBodyBytes == l.MaxBodyBytes &&
		b.maxStreamedBodyBytes == l.MaxStreamedBodyBytes && b.maxChunks == l.MaxChunks &&
		b.maxHTTP2Streams == l.MaxHTTP2Streams && b.streamResetBurst == l.HTTP2StreamResetBurst &&
		b.streamResetRate == l.HTTP2StreamResetRate &&
		slices.Equal(b.proxyTrusted, l.ProxyTrusted) && b.socks == l.SOCKS.Key() &&
		b.clientAuth == clientAuthSum(l) && b.maxTLSVersion == l.MaxTLSVersion && b.mptcp == l.MPTCP
}

// keeps reports whether b can serve l as it is: same, and the same choice
// of kernel TLS.
func (s *Server) keeps(b *binding, l *runtime.Listener) bool {
	return b.same(l) && b.kernelTLS == s.kernelTLSFor(l)
}

// kernelTLSFor is whether l's TLS connections hand their sealing to the
// kernel right after the handshake: its tls.kernel_tls_offload, or
// engine.kernel_tls_offload where it sets none.
func (s *Server) kernelTLSFor(l *runtime.Listener) bool {
	if l.KernelTLSOffload != nil {
		return *l.KernelTLSOffload
	}
	return s.kernelTLS
}

// clientAuthSum identifies how l verifies client certificates: zero for a
// listener that does not.
func clientAuthSum(l *runtime.Listener) [sha256.Size]byte {
	if l.ClientAuth == nil {
		return [sha256.Size]byte{}
	}
	return l.ClientAuth.Sum
}

// getCertificate is the GetCertificate of b's TLS configuration.
func (b *binding) getCertificate(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	return b.certs.Load().GetCertificate(hello)
}

// Addr is where a listener listens.
type Addr struct {
	Name string
	Addr net.Addr
	// UDPAddr is where HTTP/3 listens, for a listener that serves it.
	UDPAddr   net.Addr
	Protocols []string
}

// Start binds every listener of rt's current graph and starts serving them.
func Start(rt *runtime.Runtime) (*Server, error) {
	g := rt.Current()
	if g == nil {
		return nil, errors.New("listener: the runtime has no graph")
	}
	defer g.Release()

	cfg := fibconf.Config("fit", g.Engine)
	// What waits for clients, across every connection, is bounded; a client
	// that stops reading loses its response after the write stall timeout,
	// so it cannot hold the budget for long.
	cfg.MaxPendingBytes = g.MaxPendingBytes
	// Connections past max_conns are closed as they are accepted, and
	// counted in Stats.ConnsRefused.
	cfg.MaxConns = g.MaxConns
	cfg.MaxWriteQueueBytes = g.MaxWriteQueueBytes
	if cfg.MaxWriteQueueBytes <= 0 {
		cfg.MaxWriteQueueBytes = fib.DefaultSizing(cfg.ReadBufferSize, cfg.MaxPendingBytes, cfg.MaxConns).MaxWriteQueueBytes
	}
	engine, err := fib.New(cfg)
	if err != nil {
		return nil, err
	}
	s := &Server{rt: rt, engine: engine, running: make(chan error, 1), drain: DefaultDrainTimeout}
	s.kernelTLS = g.Engine != nil && g.Engine.KernelTLSOffload
	for _, l := range g.Listeners {
		b, err := s.bind(l, false)
		if err != nil {
			_ = engine.Close()
			return nil, err
		}
		s.bound = append(s.bound, b)
	}
	go func() { s.running <- engine.Run() }()
	manageACME(g)
	return s, nil
}

// Stats returns the listeners' engine's counters: connections, those
// max_conns refused, bytes queued for clients, and the pauses the write
// watermark and max_pending_bytes caused.
func (s *Server) Stats() fib.Stats { return s.engine.Stats() }

// Engine returns the listeners' engine, which the agent's and the tunnel's
// roles add their own bindings to and dial on. Their bindings are theirs to
// remove; the server's Shutdown ends their connections with the rest.
func (s *Server) Engine() *fib.Engine { return s.engine }

// Settings returns the listeners' engine's effective configuration: the
// values it runs with after fib has filled in and sized what the config left
// out. It is what the startup log prints.
func (s *Server) Settings() fib.Settings { return s.engine.Settings() }

// SetDrainTimeout sets how long a listener a reload removed may take to
// finish the requests it has before its connections are closed, and, in the
// runtime, how long requests may keep using a graph once it is swapped out.
func (s *Server) SetDrainTimeout(d time.Duration) {
	s.mu.Lock()
	s.drain = d
	s.mu.Unlock()
	s.rt.SetDrainTimeout(d)
}

// bind has the engine serve l. shared says another of the server's own
// bindings may be listening on the address, which fib's SO_REUSEPORT lets
// the two share while one replaces the other.
func (s *Server) bind(l *runtime.Listener, shared bool) (*binding, error) {
	for attempt := 1; ; attempt++ {
		b, err := s.bindOnce(l, shared)
		if err != nil && errors.Is(err, errUDPPortTaken) && attempt < maxPortZeroBinds {
			continue
		}
		return b, err
	}
}

// errUDPPortTaken is the HTTP/3 port a listener at port 0 found taken: the
// port TCP got, which UDP shares so that Alt-Svc names one port, can be held
// by another socket for UDP alone, and bind tries another port.
var errUDPPortTaken = errors.New("the port TCP got is taken for UDP")

// maxPortZeroBinds bounds how many ports bind tries for a listener at port 0
// whose HTTP/3 port is taken.
const maxPortZeroBinds = 8

// bindOnce is bind's one try.
func (s *Server) bindOnce(l *runtime.Listener, shared bool) (*binding, error) {
	b := &binding{index: -1, udpIndex: -1, name: l.Name, address: l.Address, protocols: l.Protocols,
		maxHeaderBytes: l.MaxHeaderBytes, maxBodyBytes: l.MaxBodyBytes, maxStreamedBodyBytes: l.MaxStreamedBodyBytes, maxChunks: l.MaxChunks,
		maxHTTP2Streams: l.MaxHTTP2Streams, streamResetBurst: l.HTTP2StreamResetBurst, streamResetRate: l.HTTP2StreamResetRate,
		clientAuth: clientAuthSum(l), proxyTrusted: l.ProxyTrusted, socks: l.SOCKS.Key(),
		mptcp: l.MPTCP, kernelTLS: s.kernelTLSFor(l), maxTLSVersion: l.MaxTLSVersion}
	b.setAccess(l)
	b.filter = b.accept.Allows
	var tlsConfig *tls.Config
	if l.Certificates != nil {
		b.certs.Store(&certs{l.Certificates})
		tlsConfig = tlsmgr.ServerConfig(l.Protocols, b.getCertificate)
		tlsConfig.MaxVersion = l.MaxTLSVersion
		if ca := l.ClientAuth; ca != nil {
			tlsConfig.ClientAuth = ca.Type
			tlsConfig.ClientCAs = ca.CAs
		}
	}
	fail := func(err error) (*binding, error) {
		s.unbind(b)
		return nil, fmt.Errorf("listener %q: %w", l.Name, err)
	}
	if slices.Equal(l.Protocols, []string{config.ProtocolTCP}) {
		// Raw TCP, which the listener's service proxies.
		if !shared {
			if err := checkFree(l.Address); err != nil {
				return fail(err)
			}
		}
		h := &l4Listener{dispatcher: dispatcher{rt: s.rt, name: l.Name}}
		var err error
		if b.index, b.addr, err = s.addBinding(fib.Binding{Addr: l.Address, Handler: h, MultipathTCP: l.MPTCP, Filter: b.filter}); err != nil {
			return fail(err)
		}
		return b, nil
	}
	if slices.Equal(l.Protocols, []string{config.ProtocolUDP}) {
		// UDP, whose sessions the listener's service proxies.
		if !shared {
			if err := checkFreeUDP(l.Address); err != nil {
				return fail(err)
			}
		}
		h := &l4Listener{dispatcher: dispatcher{rt: s.rt, name: l.Name}}
		var err error
		if b.udpIndex, b.udpAddr, err = s.addBinding(fib.Binding{Network: "udp", Addr: l.Address, Handler: h, Filter: b.filter}); err != nil {
			return fail(err)
		}
		b.addr = b.udpAddr
		return b, nil
	}
	h3 := slices.Contains(l.Protocols, config.ProtocolH3)
	tcp := slices.ContainsFunc(l.Protocols, func(p string) bool { return p != config.ProtocolH3 })
	httpTCP := slices.ContainsFunc(l.Protocols, func(p string) bool {
		return p == config.ProtocolHTTP1 || p == config.ProtocolH2C || p == config.ProtocolH2
	})
	udpAddress := l.Address
	var tcpDispatcher *dispatcher
	if tcp {
		if !shared {
			if err := checkFree(l.Address); err != nil {
				return fail(err)
			}
		}
		var h fib.Handler
		if httpTCP {
			tcpDispatcher = &dispatcher{rt: s.rt, name: l.Name}
			if h3 {
				tcpDispatcher.announceH3()
			}
			h = fibhttp.NewHandlerWithConfig(httpConfig(l), tcpDispatcher)
			if tlsConfig != nil {
				// fib's TLS hands the HTTP handler plaintext, which serves
				// HTTP/2 or HTTP/1.1 as ALPN chose. A connection that sends
				// a large file hands its sealing to the kernel's TLS, by
				// fib's default, or every connection right after its
				// handshake with kernel_tls_offload (kernelTLSFor).
				h = &fibtls.Handler{Config: tlsConfig, Handler: h, KernelTLSFromHandshake: b.kernelTLS}
			}
		}
		switch {
		case config.Sniffs(l.Protocols):
			h = s.sniff(l, b, h, tlsConfig != nil)
		case l.SOCKS != nil:
			h = l4.NewSOCKS(l.SOCKS, &b.socksAccess)
		}
		if len(l.ProxyTrusted) > 0 {
			// The PROXY header comes first, before TLS.
			h = l4.AcceptProxy(l.ProxyTrusted, h)
		}
		var err error
		if b.index, b.addr, err = s.addBinding(fib.Binding{Addr: l.Address, Handler: h, MultipathTCP: l.MPTCP, Filter: b.filter}); err != nil {
			return fail(err)
		}
		// HTTP/3 goes on the port TCP got, which is the one Alt-Svc names.
		host, _, _ := net.SplitHostPort(l.Address)
		udpAddress = net.JoinHostPort(host, strconv.Itoa(b.addr.(*net.TCPAddr).Port))
	}
	if h3 {
		// Port 0 with TCP: the port TCP got may be taken for UDP.
		taken := func(err error) error {
			if _, port, _ := net.SplitHostPort(l.Address); tcp && port == "0" && errors.Is(err, syscall.EADDRINUSE) {
				return fmt.Errorf("%w: %w", errUDPPortTaken, err)
			}
			return err
		}
		if !shared {
			if err := checkUDP(udpAddress); err != nil {
				return fail(taken(err))
			}
		}
		h := http3.NewHandlerWithConfig(http3Config(l, tlsConfig), &dispatcher{rt: s.rt, name: l.Name})
		var err error
		if b.udpIndex, b.udpAddr, err = s.addBinding(fib.Binding{Network: "udp", Addr: udpAddress, Handler: h, Filter: b.filter}); err != nil {
			return fail(taken(err))
		}
		if tcpDispatcher != nil {
			tcpDispatcher.setAltSvc(http3.AltSvc(b.udpAddr.(*net.UDPAddr).Port))
		}
	}
	if b.addr == nil {
		b.addr = b.udpAddr
	}
	return b, nil
}

// sniff returns the handler of a listener that serves more than one of
// HTTP, tcp and socks on its port, which tells them apart by what a client
// sends first, with fib's mux: a TLS ClientHello goes to the service whose
// server_names hold its name, or else is terminated, as HTTPS, when the
// listener has tls, or else goes to its service without server_names; a
// SOCKS greeting to SOCKS; an HTTP request, on a listener in the clear, to
// HTTP; and the rest to the service without server_names, or it is closed.
// web is the listener's HTTP handler, with its TLS when tls says it has.
func (s *Server) sniff(l *runtime.Listener, b *binding, web fib.Handler, tls bool) fib.Handler {
	var routes []mux.Route
	var fallback fib.Handler
	switch {
	case slices.Contains(l.Protocols, config.ProtocolTCP):
		var term fib.Handler
		if tls {
			term = web
		}
		routes = append(routes, mux.Route{Match: mux.TLS(),
			Handler: &l4Listener{dispatcher: dispatcher{rt: s.rt, name: l.Name}, term: term}})
		fallback = &l4Listener{dispatcher: dispatcher{rt: s.rt, name: l.Name}}
	case tls:
		routes = append(routes, mux.Route{Match: mux.TLS(), Handler: web})
	}
	if l.SOCKS != nil {
		routes = append(routes, mux.Route{Match: mux.SOCKS(), Handler: l4.NewSOCKS(l.SOCKS, &b.socksAccess)})
	}
	if web != nil && !tls {
		h1, h2c := slices.Contains(l.Protocols, config.ProtocolHTTP1), slices.Contains(l.Protocols, config.ProtocolH2C)
		match := mux.HTTP()
		switch {
		case !h2c:
			match = mux.HTTP1()
		case !h1:
			match = mux.HTTP2()
		}
		routes = append(routes, mux.Route{Match: match, Handler: web})
	}
	return mux.NewWithConfig(mux.Config{Fallback: fallback, Timeout: l4.OpeningTimeout}, routes...)
}

// addBinding adds a binding to the engine and returns its index and the
// address it got.
func (s *Server) addBinding(fb fib.Binding) (int, net.Addr, error) {
	i, err := s.engine.AddBinding(fb)
	if err != nil {
		return -1, nil, err
	}
	addrs, err := s.engine.BindingAddrs(i)
	if err != nil || len(addrs) == 0 {
		_ = s.engine.RemoveBinding(i)
		return -1, nil, fmt.Errorf("no address bound: %v", err)
	}
	return i, addrs[0], nil
}

// unbind removes b's bindings at once.
func (s *Server) unbind(b *binding) {
	for _, i := range [...]int{b.index, b.udpIndex} {
		if i >= 0 {
			_ = s.engine.RemoveBinding(i)
		}
	}
}

// http3Config is the fib HTTP/3 config for a listener with tls.
func http3Config(l *runtime.Listener, tlsConfig *tls.Config) http3.Config {
	c := http3.DefaultConfig()
	c.TLSConfig = http3.ConfigureTLS(tlsConfig)
	// QUIC is TLS 1.3 alone, whatever tls.max_version caps TCP at.
	c.TLSConfig.MaxVersion = 0
	c.StreamRequestBody = true
	c.StreamRequestBodyThreshold = StreamThreshold
	c.StreamRequestBodyAtHeader = streamsAtHeader
	c.MaxHeaderBytes = l.MaxHeaderBytes
	c.MaxBodyBytes = l.MaxBodyBytes
	c.MaxStreamedBodyBytes = l.MaxStreamedBodyBytes
	return c
}

// Plan says what Reload would do with g without doing it: the listeners it
// would bind and those it would remove. A new listener's address is tried
// as bind tries it, a plain bind closed at once, so that an address another
// socket holds gives the error Reload would give; nothing is bound, and g
// stays the caller's. The address of a listener to be bound is the one
// written, its port 0 unresolved.
func (s *Server) Plan(g *runtime.Graph) (added, removed []Addr, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var kept []*binding
	fresh := make([]*runtime.Listener, 0, len(g.Listeners))
	for _, l := range g.Listeners {
		i := slices.IndexFunc(s.bound, func(b *binding) bool { return s.keeps(b, l) && !slices.Contains(kept, b) })
		if i < 0 {
			fresh = append(fresh, l)
			continue
		}
		kept = append(kept, s.bound[i])
	}
	var gone []*binding
	for _, b := range s.bound {
		if !slices.Contains(kept, b) {
			gone = append(gone, b)
		}
	}
	for _, l := range fresh {
		if !slices.ContainsFunc(gone, func(b *binding) bool { return b.address == l.Address }) {
			if err := tryBind(l); err != nil {
				return nil, nil, fmt.Errorf("listener %q: %w", l.Name, err)
			}
		}
		network := "tcp"
		if slices.Equal(l.Protocols, []string{config.ProtocolUDP}) {
			network = "udp"
		}
		added = append(added, Addr{Name: l.Name, Addr: plannedAddr{network, l.Address}, Protocols: l.Protocols})
	}
	return added, addrsOf(gone), nil
}

// tryBind tries l's address as bindOnce does before it binds, for TCP, UDP
// or both, and binds nothing.
func tryBind(l *runtime.Listener) error {
	switch {
	case slices.Equal(l.Protocols, []string{config.ProtocolTCP}):
		return checkFree(l.Address)
	case slices.Equal(l.Protocols, []string{config.ProtocolUDP}):
		return checkFreeUDP(l.Address)
	}
	if slices.ContainsFunc(l.Protocols, func(p string) bool { return p != config.ProtocolH3 }) {
		if err := checkFree(l.Address); err != nil {
			return err
		}
	}
	if slices.Contains(l.Protocols, config.ProtocolH3) {
		return checkUDP(l.Address)
	}
	return nil
}

// plannedAddr is the address of a listener Plan would bind, as written.
type plannedAddr struct{ network, address string }

func (a plannedAddr) Network() string { return a.network }
func (a plannedAddr) String() string  { return a.address }

// Reload makes g the runtime's current graph, taking over the caller's
// reference to it, and moves the listeners to g's: those g has unchanged are
// kept, the new and changed ones bound first, and those g has no more drained
// once g is current. A kept listener with TLS takes on g's certificates
// once g is current, for the handshakes after. If a listener cannot be bound, nothing changes: the
// bindings made for g are removed, g is released, and the error returned. It
// returns the listeners it bound and those it removed.
func (s *Server) Reload(g *runtime.Graph) (added, removed []Addr, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var kept, fresh, gone, early []*binding
	next := make([]*binding, len(g.Listeners))
	for i, l := range g.Listeners {
		for _, b := range s.bound {
			if s.keeps(b, l) {
				next[i] = b
				kept = append(kept, b)
				break
			}
		}
	}
	for _, b := range s.bound {
		if !slices.Contains(kept, b) {
			gone = append(gone, b)
		}
	}
	for i, l := range g.Listeners {
		if next[i] != nil {
			continue
		}
		shared := slices.ContainsFunc(gone, func(b *binding) bool { return b.address == l.Address })
		b, err := s.bind(l, shared)
		if err != nil && shared {
			// A system without SO_REUSEPORT: the old listener stops listening
			// first. Its connections stay open and finish what they have, but
			// it cannot be put back if the reload fails after this.
			var old []*binding
			gone = slices.DeleteFunc(gone, func(b *binding) bool {
				if b.address == l.Address {
					old = append(old, b)
					return true
				}
				return false
			})
			s.retire(old, 0)
			early = append(early, old...)
			b, err = s.bind(l, false)
		}
		if err != nil {
			for _, b := range fresh {
				s.unbind(b)
			}
			s.bound = slices.DeleteFunc(s.bound, func(b *binding) bool { return slices.Contains(early, b) })
			g.Release()
			return nil, nil, err
		}
		next[i] = b
		fresh = append(fresh, b)
	}
	s.rt.Swap(g)
	for i, l := range g.Listeners {
		if !slices.Contains(fresh, next[i]) {
			if l.Certificates != nil {
				next[i].certs.Store(&certs{l.Certificates})
			}
			next[i].setAccess(l)
		}
	}
	s.bound = next
	s.retire(gone, s.drain)
	manageACME(g)
	return addrsOf(fresh), addrsOf(gone), nil
}

// manageACME tells g's certificate manager, if it has one, the names to keep
// certificates for, now that g is current.
func manageACME(g *runtime.Graph) {
	if g.ACME != nil {
		g.ACME.Manage(g.ACMENames)
	}
}

// retire stops the listeners bs taking connections and lets the ones they
// have finish, for at most drain, in the background. With no drain, the
// listeners stop at once and their connections are left open, to end as
// they would.
func (s *Server) retire(bs []*binding, drain time.Duration) {
	for _, b := range bs {
		if drain <= 0 {
			s.unbind(b)
			continue
		}
		for _, i := range [...]int{b.index, b.udpIndex} {
			if i < 0 {
				continue
			}
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), drain)
				defer cancel()
				_ = s.engine.ShutdownBinding(ctx, i)
			}()
		}
	}
}

func addrsOf(bs []*binding) []Addr {
	addrs := make([]Addr, len(bs))
	for i, b := range bs {
		addrs[i] = Addr{Name: b.name, Addr: b.addr, UDPAddr: b.udpAddr, Protocols: b.protocols}
	}
	return addrs
}

// checkFree fails when another socket already listens on address: see
// package bindcheck.
func checkFree(address string) error { return bindcheck.Free("tcp", address) }

// checkUDP is checkFreeUDP for an HTTP/3 port, which a test replaces to
// find the port taken.
var checkUDP = checkFreeUDP

// checkFreeUDP is checkFree for HTTP/3's UDP port.
func checkFreeUDP(address string) error { return bindcheck.Free("udp", address) }

// StreamThreshold is the body size past which a request body streams to its
// handler rather than being read whole first.
const StreamThreshold = 64 << 10

// StreamBuffer is how much of a streamed HTTP/1 request body is buffered for
// its handler before the connection stops reading the client.
const StreamBuffer = 64 << 10

// streamsAtHeader picks the requests whose bodies reach their handlers from
// their headers, before StreamThreshold of them has arrived: gRPC calls,
// HTTP/2 or HTTP/3 POSTs of application/grpc or a subtype of it, whose
// clients may wait for an answer to a first small message before sending
// more. The proxy knows gRPC calls the same way.
func streamsAtHeader(r *stdhttp.Request) bool {
	if r.ProtoMajor < 2 || r.Method != stdhttp.MethodPost {
		return false
	}
	ct := r.Header["Content-Type"]
	const prefix = "application/grpc"
	if len(ct) != 1 || len(ct[0]) < len(prefix) || !strings.EqualFold(ct[0][:len(prefix)], prefix) {
		return false
	}
	rest := ct[0][len(prefix):]
	return rest == "" || rest[0] == '+' || rest[0] == ';'
}

// httpConfig is the fib HTTP config for a listener's TCP protocols.
func httpConfig(l *runtime.Listener) fibhttp.Config {
	protocols := l.Protocols
	c := fibhttp.DefaultConfig()
	// A body that streams has its own bound: past the threshold every body
	// streams, and MaxBodyBytes alone would leave those unbounded.
	c.MaxHeaderBytes = l.MaxHeaderBytes
	c.MaxBodyBytes = l.MaxBodyBytes
	c.MaxStreamedBodyBytes = l.MaxStreamedBodyBytes
	c.MaxChunks = l.MaxChunks
	c.MaxConcurrentStreams = uint32(l.MaxHTTP2Streams)
	c.StreamResetBurst = l.HTTP2StreamResetBurst
	c.StreamResetRate = l.HTTP2StreamResetRate
	// A body past the threshold reaches its handler as it arrives, so that
	// the proxy can pass an upload on without holding it whole; smaller ones
	// arrive whole, as most do.
	c.StreamRequestBody = true
	c.StreamRequestBodyThreshold = StreamThreshold
	// What of an HTTP/1 body its handler has not taken is buffered up to a
	// read, rather than fib's 256 KiB, before the client's reads are held:
	// the proxy, which takes a body as it arrives, buffers what its upstream
	// is behind with itself (see the proxy's uploadPending).
	c.StreamRequestBodyBuffer = StreamBuffer
	c.StreamRequestBodyAtHeader = streamsAtHeader
	h1 := slices.Contains(protocols, config.ProtocolHTTP1)
	h2 := slices.Contains(protocols, config.ProtocolH2C) || slices.Contains(protocols, config.ProtocolH2)
	switch {
	case h1 && !h2:
		c.DisableHTTP2 = true
	case h2 && !h1:
		c.HTTP2Only = true
	}
	return c
}

// Addrs returns where each listener of the current graph listens, in the
// graph's order: with the port the kernel chose for an address whose port is
// 0.
func (s *Server) Addrs() []Addr {
	s.mu.Lock()
	defer s.mu.Unlock()
	return addrsOf(s.bound)
}

// Shutdown stops taking connections and waits for the ones open to finish:
// idle connections are closed at once, and busy ones once the response in
// flight is written, with HTTP/2 GOAWAY. If ctx ends first, the connections
// still open are closed and ctx's error returned.
func (s *Server) Shutdown(ctx context.Context) error {
	err := s.engine.Shutdown(ctx)
	if runErr := s.close(); err == nil {
		err = runErr
	}
	return err
}

// Close stops the server and closes every connection at once.
func (s *Server) Close() error {
	s.engine.Stop()
	return s.close()
}

func (s *Server) close() error {
	err := <-s.running
	s.running <- err // for a later Close or Shutdown
	_ = s.engine.Close()
	return err
}

// l4Listener hands a tcp listener's connections, or a udp listener's
// sessions, to the service the current graph has for it. A connection keeps
// the graph it started on until it ends.
type l4Listener struct {
	l4.Clients
	dispatcher dispatcher
	// term, on a listener with tls that tells its protocols apart, is its
	// HTTPS handler, which takes the TLS connections whose server name no
	// service's server_names hold.
	term fib.Handler
}

func (t *l4Listener) OnOpen(c *fib.Connection) {
	g := t.dispatcher.rt.Current()
	if g == nil {
		_ = c.Close()
		return
	}
	l := t.dispatcher.listener(g)
	switch {
	case l != nil && l.L4 != nil:
		l.L4.Open(c, g.Release, t.term)
	case l != nil && t.term != nil:
		// No service: the listener's own TLS serves every TLS connection.
		g.Release()
		l4.HandOff(c, t.term)
	default:
		g.Release()
		_ = c.Close()
	}
}

// dispatcher serves one listener's requests from whatever graph is current.
type dispatcher struct {
	rt   *runtime.Runtime
	name string
	// altSvc, for a listener that also serves HTTP/3, is the Alt-Svc value
	// announcing it, set once its port is known; addAltSvc is the hook that
	// adds it, made once so that registering it allocates nothing.
	altSvc    atomic.Pointer[[]string]
	addAltSvc func(int, stdhttp.Header)
	// found is where the listener was in the last graph d looked it up in,
	// so that the requests after it find it there at once, without
	// scanning the graph's listeners.
	found atomic.Pointer[listenerAt]
}

// listenerAt says a listener is the index'th of the graph of a version.
type listenerAt struct {
	version uint64
	index   int
}

// listener returns d's listener in g, or nil when g has none of its name.
// Only the first request on each graph scans g's listeners for it.
func (d *dispatcher) listener(g *runtime.Graph) *runtime.Listener {
	if at := d.found.Load(); at != nil && at.version == g.Version {
		return g.Listeners[at.index]
	}
	for i, l := range g.Listeners {
		if l.Name == d.name {
			d.found.Store(&listenerAt{version: g.Version, index: i})
			return l
		}
	}
	return nil
}

// announceH3 has d add an Alt-Svc field to every response, once setAltSvc
// has said what.
func (d *dispatcher) announceH3() {
	d.addAltSvc = func(_ int, h stdhttp.Header) {
		if v := d.altSvc.Load(); v != nil {
			h["Alt-Svc"] = *v
		}
	}
}

func (d *dispatcher) setAltSvc(value string) { d.altSvc.Store(&[]string{value}) }

// remoteIP returns the address of a request's RemoteAddr, which fib writes
// as host:port; an invalid one when it is not.
func remoteIP(remoteAddr string) netip.Addr {
	ap, err := netip.ParseAddrPort(remoteAddr)
	if err != nil {
		return netip.Addr{}
	}
	return ap.Addr()
}

var (
	forbidden      = []byte("403 forbidden\n")
	notFound       = []byte("404 page not found\n")
	badRequestPath = []byte("400 bad request path\n")
)

func (d *dispatcher) ServeHTTP(c *fibhttp.Context) {
	g := d.rt.Current()
	if g == nil {
		_ = c.Respond(stdhttp.StatusServiceUnavailable, "", nil)
		return
	}
	defer g.Release()
	// The routes, the ACME challenges and every handler go by the
	// canonical path; a path that has none is answered 400 below.
	badPath := !canonicalize(c.Request)
	if !badPath && g.ACME != nil && c.Request.TLS == nil && strings.HasPrefix(c.Request.URL.Path, tlsmgr.ACMEChallengePrefix) {
		// The CA checks an HTTP-01 challenge in the clear; the answer is in
		// memory. Without a shared storage, a token with no challenge under
		// way goes to the routes.
		token := c.Request.URL.Path[len(tlsmgr.ACMEChallengePrefix):]
		if answer, ok := g.ACME.HTTPChallenge(token); ok {
			_ = c.Respond(stdhttp.StatusOK, "text/plain", []byte(answer))
			return
		}
		if g.ACME.Shared() {
			// Another instance's challenge, maybe: looked up in the shared
			// storage off the worker, and answered then; one there is not
			// gets a 404, not the routes.
			c.Retain()
			g.ACME.LookupHTTPChallenge(token, c.Request.RemoteAddr, func(answer string, ok bool) {
				defer c.Release()
				if ok {
					_ = c.Respond(stdhttp.StatusOK, "text/plain", []byte(answer))
				} else {
					_ = c.Respond(stdhttp.StatusNotFound, "text/plain; charset=utf-8", notFound)
				}
			})
			return
		}
	}
	if d.addAltSvc != nil {
		c.OnHeader(d.addAltSvc)
	}
	var route *runtime.Route
	var metrics *observe.RequestMetrics
	redirect := 0
	l := d.listener(g)
	if l != nil {
		redirect = l.RedirectHTTPS
		if !badPath {
			route, _ = l.Router.Match(c.Request)
		}
		metrics = l.RequestMetrics(route)
	}
	// inline is the metrics of a request answered before its handler
	// returns, which are counted then rather than by a hook.
	var inline *observe.RequestMetrics
	var start time.Time
	var traced *observe.Entry
	if t := g.Tracer; t != nil {
		if trace, ok := t.Sample(c.Request); ok {
			traced = observe.TrackTraced(c, trace)
		}
	}
	if log := g.AccessLog; log != nil || traced != nil {
		d.logRequest(c, log, g.Tracer, traced, route, metrics)
	} else if metrics != nil {
		start = time.Now()
		if route == nil || route.Inline {
			inline = metrics
		} else {
			c.OnFinish(func(status int, _ stdhttp.Header, _ int64) {
				metrics.Observe(uintptr(unsafe.Pointer(c)), status, time.Since(start))
			})
		}
	}
	switch {
	case l != nil && l.CheckRequests && !l.RequestAccess(route).Allows(remoteIP(c.Request.RemoteAddr)):
		_ = c.Respond(stdhttp.StatusForbidden, "text/plain; charset=utf-8", forbidden)
	case route != nil:
		route.Handler.ServeHTTP(c)
	case badPath:
		_ = c.Respond(stdhttp.StatusBadRequest, "text/plain; charset=utf-8", badRequestPath)
	case redirect != 0:
		redirectHTTPS(c, redirect)
	default:
		_ = c.Respond(stdhttp.StatusNotFound, "text/plain; charset=utf-8", notFound)
	}
	// Status is read only for an inline answer: another handler's may be
	// written meanwhile on another goroutine. It is 0 when the client went
	// first, which a hook would not have counted either.
	if inline != nil {
		if status := c.Status(); status != 0 {
			inline.Observe(uintptr(unsafe.Pointer(c)), status, time.Since(start))
		}
	}
}

// redirectHTTPS answers c's request with a permanent redirect to the same
// host and target over HTTPS, on port: 308, so that a client repeats its
// method and body there.
func redirectHTTPS(c *fibhttp.Context, port int) {
	host := c.Request.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if host == "" {
		_ = c.Respond(stdhttp.StatusBadRequest, "text/plain; charset=utf-8", []byte("400 no host to redirect to\n"))
		return
	}
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		host = "[" + host + "]" // an IPv6 address, from host and port
	}
	target := c.Request.RequestURI
	if target == "" || target[0] != '/' {
		target = c.Request.URL.RequestURI()
	}
	location := "https://" + host
	if port != 443 {
		location += ":" + strconv.Itoa(port)
	}
	_ = c.WriteResponse(fibhttp.Response{StatusCode: stdhttp.StatusPermanentRedirect,
		Header: stdhttp.Header{"Location": {location + target}}})
}

// logRequest has the access log, if not nil, write a line for c's request
// once its response is finished, metrics, if not nil, count it, and, for a
// traced request, whose entry traced is, the tracer record its span. The
// log, the tracer and the metrics outlive the graph, so a response finished
// after the graph is released still has somewhere to go.
func (d *dispatcher) logRequest(c *fibhttp.Context, log *observe.AccessLog, tracer *observe.Tracer, traced *observe.Entry,
	route *runtime.Route, metrics *observe.RequestMetrics) {
	r := c.Request
	e := traced
	if e == nil {
		e = observe.Track(c)
	}
	e.Start, e.Listener, e.BytesIn = time.Now(), d.name, r.ContentLength
	if body := c.Body(); body != nil {
		e.BytesIn = int64(len(body))
	} else if e.BytesIn < 0 {
		e.BytesIn = 0
	}
	if route != nil {
		e.Route = route.Name
	}
	if traced == nil {
		// Without the tracer, so that the closure stays as small as it
		// was before there was one.
		c.OnFinish(func(status int, _ stdhttp.Header, size int64) {
			log.Log(e, r, status, size)
			if metrics != nil {
				metrics.Observe(uintptr(unsafe.Pointer(c)), status, time.Since(e.Start))
			}
		})
		return
	}
	c.OnFinish(func(status int, _ stdhttp.Header, size int64) {
		if log != nil {
			log.Log(e, r, status, size)
		}
		tracer.End(e, r, status, size)
		if metrics != nil {
			metrics.Observe(uintptr(unsafe.Pointer(c)), status, time.Since(e.Start))
		}
	})
}

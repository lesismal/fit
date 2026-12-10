// Package uplink is a node's or proxy's connection to a tunnel hub: a
// pool of links that keep dialing until they connect, register each time
// they connect, and dial again once they lose the hub. A link serves
// nothing the hub sends until the hub's answer to its registration has
// proven the hub knows the password. The uplink pings
// the hub to measure the link, over the registered link the hub
// numbered lowest. Each tunnel goes over one link of the pool throughout, so
// its frames keep their order, and closes when that link loses the hub.
//
// An uplink runs on goroutines of its own, one for each link of its pool
// and one that pings, which wait on dials and calls; nothing of it blocks a
// fib worker. Every dial and call has its timeout from the config.
package uplink

import (
	"encoding/hex"
	"errors"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	fib "github.com/lesismal/fib"

	"github.com/lesismal/fit/config"
	"github.com/lesismal/fit/internal/linktoken"
	"github.com/lesismal/fit/logs"
	"github.com/lesismal/fit/tunnel/internal/bodycrypt"
	"github.com/lesismal/fit/tunnel/internal/latency"
	"github.com/lesismal/fit/tunnel/internal/link"
	"github.com/lesismal/fit/tunnel/internal/proto"
	"github.com/lesismal/fit/tunnel/internal/transport"
	"github.com/lesismal/fit/tunnel/internal/tunnel"

	// Hubs may be reached over QUIC, KCP, HTTP/2 and WebSocket.
	_ "github.com/lesismal/fit/tunnel/internal/transport/h2"
	_ "github.com/lesismal/fit/tunnel/internal/transport/kcp"
	_ "github.com/lesismal/fit/tunnel/internal/transport/quic"
	_ "github.com/lesismal/fit/tunnel/internal/transport/ws"
)

// Dials is the addresses a link tries, in order: the endpoints not
// disabled. How a tls, wss or quic one checks the hub's certificate is
// CheckBy's, given to the dial beside the address, never added to it.
func Dials(cfg *config.TunnelUplink) []string {
	var out []string
	for _, e := range cfg.Endpoints {
		if e.Disabled || e.Address == "" {
			continue
		}
		out = append(out, e.Address)
	}
	return out
}

// Assignments is the address each link of the pool dials first, one per
// link: by the endpoints' links when the uplink sets them, and empty for a
// link that tries the endpoints in order, as pool_size links do.
func Assignments(cfg *config.TunnelUplink) []string {
	if !cfg.PerEndpoint() {
		return make([]string, cfg.Pool())
	}
	out := make([]string, 0, cfg.PoolTotal())
	for _, e := range cfg.Endpoints {
		if e.Disabled || e.Address == "" {
			continue
		}
		for range e.Links {
			out = append(out, e.Address)
		}
	}
	return out
}

// dialOrder is the addresses a link that prefers one dials, in order: the
// preferred one when it is set, then the uplink's, so that a protocol that
// does not answer falls back to the others. When the uplink sets the
// endpoints' links, only those that carry links are dialed: an endpoint
// left at none carries none, fallback included.
func dialOrder(cfg *config.TunnelUplink, preferred string) []string {
	if !cfg.PerEndpoint() {
		return Dials(cfg)
	}
	out := make([]string, 0, cfg.PoolTotal())
	if preferred != "" {
		out = append(out, preferred)
	}
	for _, e := range cfg.Endpoints {
		if e.Disabled || e.Address == "" || e.Links <= 0 || e.Address == preferred {
			continue
		}
		out = append(out, e.Address)
	}
	return out
}

// CheckBy is how a link to addr checks the hub's certificate: pinned to
// cfg's pin, or by its ca_file's CAs, or, for quic with quic_insecure, not
// at all; tcp and ws ignore it.
func CheckBy(cfg *config.TunnelUplink, addr string) transport.ClientOptions {
	return transport.CheckBy(cfg.Pin, cfg.CAFile, cfg.QUICInsecure && transport.Scheme(addr) == config.TunnelQUIC)
}

// Same reports whether a and b are the same uplink, so that one moved from
// a to b keeps its links: everything but its name, which the role keys it
// by, is compared.
func Same(a, b *config.TunnelUplink) bool {
	return a.Password == b.Password && a.Token == b.Token && a.BodyPassword == b.BodyPassword && a.Pin == b.Pin && a.CAFile == b.CAFile &&
		a.QUICInsecure == b.QUICInsecure && a.Pool() == b.Pool() && a.Dial() == b.Dial() && a.Call() == b.Call() &&
		a.Retry() == b.Retry() && a.Ping() == b.Ping() && a.PingWait() == b.PingWait() &&
		slices.EqualFunc(a.Endpoints, b.Endpoints, func(x, y config.TunnelEndpoint) bool {
			return x.Address == y.Address && x.Disabled == y.Disabled
		})
}

// The states of an uplink.
const (
	StateConnecting = "connecting"
	StateRegistered = "registered"
	StateFailed     = "failed"
	StateStopped    = "stopped"
)

// Status is an uplink as a status page shows it.
type Status struct {
	Name    string    `json:"name"`
	Addr    string    `json:"addr"`
	State   string    `json:"state"`
	Error   string    `json:"error,omitempty"`
	Hub     string    `json:"hub,omitempty"`
	PeerID  uint32    `json:"peer_id,omitempty"`
	Since   time.Time `json:"since,omitempty"`
	Tunnels int       `json:"tunnels"`
	// RTT is the round trip to the hub, as the pings measure it.
	RTT latency.Stats `json:"rtt"`
	// BodyEncrypted reports whether frame bodies are encrypted.
	BodyEncrypted bool `json:"body_encrypted"`
	// PoolSize is how many connections the uplink makes, Pool how many of
	// them are registered now, and Places the places the hub gave those
	// among the connections of the peer's name, lowest first.
	PoolSize int   `json:"pool_size"`
	Pool     int   `json:"pool"`
	Places   []int `json:"places"`
	// Links are the registered connections, by their places, with the
	// protocol each one took, and Protos how many took each.
	Links  []LinkStatus   `json:"links"`
	Protos map[string]int `json:"protos"`
	// Endpoints, Pin, CAFile and QUICInsecure are the settings, for the
	// web page to edit, and HasPassword and HasBodyPassword whether the
	// passwords are set, which the page does not get.
	Endpoints       []EndpointView `json:"endpoints"`
	Pin             string         `json:"pin,omitempty"`
	CAFile          string         `json:"ca_file,omitempty"`
	QUICInsecure    bool           `json:"quic_insecure,omitempty"`
	HasPassword     bool           `json:"has_password"`
	HasBodyPassword bool           `json:"has_body_password"`
	// TokenID is the ID of the token the links register with, "" for
	// the password; the token itself is not shown.
	TokenID string `json:"token_id,omitempty"`
}

// EndpointView is an endpoint as the pages show it.
type EndpointView struct {
	Protocol string `json:"protocol"`
	Address  string `json:"address"`
	Enabled  bool   `json:"enabled"`
	// Links is how many links the uplink sets on the endpoint, 0 when it
	// leaves that to pool_size, and Conns how many of them are registered
	// now.
	Links int `json:"links"`
	Conns int `json:"conns"`
}

// LinkStatus is a registered connection of an uplink.
type LinkStatus struct {
	Place int    `json:"place"`
	Proto string `json:"proto"`
	Addr  string `json:"addr"`
}

// Uplink is the connection to one hub.
type Uplink struct {
	// Name is the hub's, as the role names it.
	Name    string
	Config  *config.TunnelUplink
	Tunnels *tunnel.Table
	// OnRegistered, if set, runs each time the uplink registers its first
	// connection, after it had none.
	OnRegistered func(*Uplink)
	// OnPing, if set, adds to each ping what else the peer measured.
	OnPing func(*proto.PingReq)
	// OnPong, if set, gets the hub's answer to each ping.
	OnPong func(*Uplink, *proto.PingRsp)

	engine *fib.Engine
	log    *logs.Logger
	info   func() proto.Info
	router *link.Router
	coder  *bodycrypt.Coder
	// token is what the links register with, nil for the password.
	token   *linktoken.Secret
	seq     atomic.Uint32
	rtt     latency.Meter
	pinging atomic.Bool

	mu sync.Mutex
	// pool is every link open, with the address it was dialed on, and conns
	// those registered, with what their registrations were answered with.
	pool    map[*link.Link]string
	conns   map[*link.Link]proto.RegisterRsp
	state   string
	lastErr string
	hub     string
	since   time.Time
	stopped bool
	stop    chan struct{}
}

// New is an uplink to the hub cfg names, which registers as what info
// returns, its tunnels bounded by limit. setup registers the methods the
// hub may call on it.
func New(engine *fib.Engine, cfg *config.TunnelUplink, limit *tunnel.Limit, log *logs.Logger, info func() proto.Info, setup func(u *Uplink, r *link.Router)) *Uplink {
	u := &Uplink{Name: cfg.HubName(), Config: cfg, Tunnels: tunnel.NewTable(limit), engine: engine, log: log, info: info, pool: map[*link.Link]string{}, conns: map[*link.Link]proto.RegisterRsp{}, state: StateConnecting, stop: make(chan struct{})}
	if cfg.Token != "" {
		sec, err := linktoken.Parse(cfg.Token)
		if err != nil {
			// Config validation refuses it: nothing to dial with.
			u.state, u.lastErr = StateFailed, "token: "+err.Error()
		}
		u.token = &sec
	}
	if cfg.BodyPassword != "" {
		// The uplink dials its links: the hub listens.
		cd, _ := bodycrypt.New(cfg.BodyPassword) // fails only for an empty password
		u.coder = cd.Dialer()
		if u.token != nil {
			// A token's link seals with keys from the token.
			u.coder = bodycrypt.NewToken(u.token.ID, linktoken.BodyKey(u.token.Stored()), cfg.BodyPassword).Dialer()
		}
	}
	r := link.NewRouter()
	r.Log = log
	u.Tunnels.Register(r)
	r.HandleNotify(proto.MethodKick, func(_ *link.Link, body []byte) {
		u.fail("kicked by the hub: "+string(body), true)
	}, true)
	if setup != nil {
		setup(u, r)
	}
	// The hub's calls and notifies, a kick and a tunnel's frames among
	// them, are served on a link only once the answer to its registration
	// has proven the hub: one that does not know the password, at an
	// address taken over, opens no tunnel and sets no service.
	guard := r.Guard
	r.Guard = func(l *link.Link, m proto.Method) error {
		if _, ok := l.Value().(hubProven); !ok {
			return errUnproven
		}
		if guard != nil {
			return guard(l, m)
		}
		return nil
	}
	u.router = r
	return u
}

// hubProven is the value of a link whose registration's answer proved
// the hub.
type hubProven struct{}

var errUnproven = errors.New("tunnel: the hub has not proven itself on this link yet")

// Start dials the pool's links to the hub, each of which goes on dialing
// until it connects, and again whenever it loses the hub, until the
// uplink stops. Each link dials the endpoint it is assigned to first, when
// the uplink sets the endpoints' links, and falls back to the others.
func (u *Uplink) Start() {
	u.mu.Lock()
	failed := u.state == StateFailed
	u.mu.Unlock()
	if failed {
		// The config is wrong, which dialing again does not fix.
		return
	}
	go u.pingLoop()
	for _, preferred := range Assignments(u.Config) {
		go u.keep(preferred)
	}
}

// keep keeps a link of the pool to the hub: it dials, registers, and
// once the link closes dials again, an interval after each failure or
// loss, until the uplink stops.
func (u *Uplink) keep(preferred string) {
	for {
		if l, err := u.dialPreferred(preferred); err != nil {
			u.fail(err.Error(), false)
		} else {
			u.register(l)
			<-l.Done()
			u.lost(l)
		}
		t := time.NewTimer(u.Config.Retry())
		select {
		case <-u.stop:
			t.Stop()
			return
		case <-t.C:
		}
	}
}

// dial opens a link to the hub that tries the endpoints in order.
func (u *Uplink) dial() (*link.Link, error) { return u.dialPreferred("") }

// dialPreferred opens a link to the hub, unless the uplink stopped: on the
// first of its addresses that it connects to, the preferred one first when
// set, then the others in the order of their priority.
func (u *Uplink) dialPreferred(preferred string) (*link.Link, error) {
	dials := dialOrder(u.Config, preferred)
	if len(dials) == 0 {
		return nil, errors.New("no address to dial")
	}
	var errs []string
	for _, addr := range dials {
		var l *link.Link
		_, err := transport.Dial(u.engine, addr, u.Config.Dial(), CheckBy(u.Config, addr), func(c transport.Conn) transport.Handler {
			l = link.New(c, u.router, u.coder)
			return l
		})
		if err != nil {
			errs = append(errs, addr+": "+err.Error())
			select {
			case <-u.stop:
				return nil, ErrStopped
			default:
			}
			continue
		}
		u.mu.Lock()
		defer u.mu.Unlock()
		if u.stopped {
			_ = l.Close()
			return nil, ErrStopped
		}
		u.pool[l] = addr
		if len(errs) > 0 {
			u.log.Infof("hub %s: fell back to %s, after %s", u.Name, addr, strings.Join(errs, "; "))
		}
		return l, nil
	}
	return nil, errors.New(strings.Join(errs, "; "))
}

// ErrStopped is the error of a dial of an uplink that stopped.
var ErrStopped = errors.New("tunnel: uplink stopped")

// register authenticates and registers on l, which has just connected,
// and has the hub's answer prove the hub knows the password too; it closes
// l if either fails.
func (u *Uplink) register(l *link.Link) {
	req := proto.RegisterReq{Info: u.info()}
	var checkProof func(*proto.RegisterRsp) error
	err := error(nil)
	if u.token != nil {
		checkProof, err = u.challenge(l, &req)
	} else {
		proto.Sign(&req, u.Config.Password)
		checkProof = func(got *proto.RegisterRsp) error { return proto.CheckProof(&req, got, u.Config.Password) }
	}
	var rsp proto.RegisterRsp
	// The answer is checked where the link is read, so that the frames the
	// hub sends after it are served once it has proven the hub, and none
	// is served on a link whose answer did not.
	check := func(body []byte) error {
		var got proto.RegisterRsp
		if err := link.Decode(body, &got); err != nil {
			return err
		}
		if err := checkProof(&got); err != nil {
			return err
		}
		l.SetValue(hubProven{})
		return nil
	}
	if err == nil {
		err = l.CallChecked(proto.MethodRegister, &req, &rsp, u.Config.Call(), check)
	}
	if err != nil {
		u.fail("register: "+err.Error(), false)
		u.log.Warnf("hub %s: registering failed: %v", u.Name, err)
		_ = l.Close()
		return
	}
	u.mu.Lock()
	if _, ok := u.pool[l]; u.stopped || !ok {
		u.mu.Unlock()
		return
	}
	select {
	case <-l.Done():
		u.mu.Unlock()
		return
	default:
	}
	first := len(u.conns) == 0
	u.conns[l] = rsp
	u.state, u.lastErr, u.hub = StateRegistered, "", rsp.Hub
	if first {
		u.since = time.Now()
	}
	f := u.OnRegistered
	u.mu.Unlock()
	u.log.Debugf("hub %s: registered with %q as peer %d, link %d in place %d", u.Name, rsp.Hub, rsp.Peer, rsp.Conn, rsp.Index)
	if !first {
		return
	}
	u.rtt.Reset()
	if f != nil {
		f(u)
	}
	// Measure the link at once, rather than an interval from now.
	go u.ping()
}

// challenge asks the hub on l for a challenge to register with the token,
// proves the token in req over both nonces, and returns how the hub's
// answer is checked.
func (u *Uplink) challenge(l *link.Link, req *proto.RegisterReq) (func(*proto.RegisterRsp) error, error) {
	own := linktoken.Nonce()
	var ch proto.ChallengeRsp
	err := l.Call(proto.MethodChallenge, &proto.ChallengeReq{Token: u.token.ID, Nonce: hex.EncodeToString(own)}, &ch, u.Config.Call())
	var remote link.RemoteError
	if errors.As(err, &remote) && (strings.Contains(string(remote), "register first") || strings.Contains(string(remote), "no method")) {
		return nil, proto.ErrOldHubTokens
	}
	if err != nil {
		return nil, err
	}
	hub, err := proto.DecodeNonce(ch.Nonce)
	if err != nil {
		return nil, err
	}
	sec := *u.token
	proto.ProveToken(req, sec, own, hub)
	return func(got *proto.RegisterRsp) error { return proto.CheckTokenProof(req, got, sec, own, hub) }, nil
}

// lost records that l lost the hub, and closes the tunnels it carried.
func (u *Uplink) lost(l *link.Link) {
	u.mu.Lock()
	delete(u.pool, l)
	_, was := u.conns[l]
	delete(u.conns, l)
	none := len(u.conns) == 0
	if none && u.state == StateRegistered {
		u.state = StateConnecting
	}
	u.mu.Unlock()
	if !was {
		return
	}
	if none {
		u.rtt.Reset()
	}
	u.Tunnels.CloseLink(l, "hub connection lost")
}

// fail records why the uplink is not registered: always, or only while
// none of its connections is.
func (u *Uplink) fail(msg string, always bool) {
	u.mu.Lock()
	if !u.stopped && (always || len(u.conns) == 0) {
		u.state, u.lastErr = StateFailed, msg
	}
	u.mu.Unlock()
}

// pingLoop pings the hub every PingInterval until the uplink stops.
func (u *Uplink) pingLoop() {
	t := time.NewTicker(u.Config.Ping())
	defer t.Stop()
	for {
		select {
		case <-u.stop:
			return
		case <-t.C:
			u.ping()
		}
	}
}

// ping measures a round trip to the hub, telling it what the uplink
// and OnPing measured before.
func (u *Uplink) ping() {
	if !u.pinging.CompareAndSwap(false, true) {
		return
	}
	defer u.pinging.Store(false)
	c, err := u.Proxy()
	if err != nil {
		return
	}
	req := proto.PingReq{RTT: u.rtt.Stats()}
	if u.OnPing != nil {
		u.OnPing(&req)
	}
	var rsp proto.PingRsp
	start := time.Now()
	err = c.Call(proto.MethodPing, &req, &rsp, u.Config.PingWait())
	d := time.Since(start)
	if now, _ := u.Proxy(); now != c {
		// The connection the ping went over is gone, which says nothing of
		// the link.
		return
	}
	if err != nil {
		u.rtt.Lost()
		return
	}
	u.rtt.Add(d)
	if u.OnPong != nil {
		u.OnPong(u, &rsp)
	}
}

// RTT is the round trip to the hub.
func (u *Uplink) RTT() latency.Stats { return u.rtt.Stats() }

// ErrNotRegistered is the error of a call on an uplink that is not
// registered.
var ErrNotRegistered = errors.New("tunnel: not registered with the hub")

// linksLocked is the registered links, by the places the hub gave
// them. Callers hold mu.
func (u *Uplink) linksLocked() []*link.Link {
	links := make([]*link.Link, 0, len(u.conns))
	for c := range u.conns {
		links = append(links, c)
	}
	sort.Slice(links, func(i, j int) bool { return u.conns[links[i]].Index < u.conns[links[j]].Index })
	return links
}

// Proxy is the registered link the hub numbered lowest, which the
// uplink calls the hub over.
func (u *Uplink) Proxy() (*link.Link, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	links := u.linksLocked()
	if u.stopped || len(links) == 0 {
		return nil, ErrNotRegistered
	}
	return links[0], nil
}

// NextTunnelID is the ID of a new tunnel, and the registered link of the
// pool that carries it: the one that carries the fewest tunnels, the links
// taking turns among those that carry as few.
func (u *Uplink) NextTunnelID() (uint64, *link.Link, error) {
	load := u.Tunnels.Load()
	u.mu.Lock()
	defer u.mu.Unlock()
	links := u.linksLocked()
	if u.stopped || len(links) == 0 {
		return 0, nil, ErrNotRegistered
	}
	seq := u.seq.Add(1)
	link := links[int(seq%uint32(len(links)))]
	for _, c := range links {
		if load[c] < load[link] {
			link = c
		}
	}
	if load[link] >= proto.MaxTunnelsPerLink {
		return 0, nil, ErrLinksFull
	}
	return proto.TunnelID(u.conns[link].Conn, seq), link, nil
}

// ErrLinksFull is the error of a tunnel that every link of the pool has no
// room for: each carries proto.MaxTunnelsPerLink.
var ErrLinksFull = errors.New("tunnel: every link to the hub carries as many tunnels as it may; a larger pool_size carries more")

// Call calls method on the hub.
func (u *Uplink) Call(method proto.Method, req, rsp any) error {
	c, err := u.Proxy()
	if err != nil {
		return err
	}
	return c.Call(method, req, rsp, u.Config.Call())
}

// Stop closes the connections and their tunnels, and dials no more.
func (u *Uplink) Stop() {
	u.mu.Lock()
	if u.stopped {
		u.mu.Unlock()
		return
	}
	u.stopped = true
	u.state = StateStopped
	close(u.stop)
	pool := make([]*link.Link, 0, len(u.pool))
	for l := range u.pool {
		pool = append(pool, l)
	}
	u.mu.Unlock()
	u.Tunnels.CloseAll("stopped")
	for _, l := range pool {
		_ = l.Close()
	}
}

// Status is the uplink's state.
func (u *Uplink) Status() Status {
	u.mu.Lock()
	defer u.mu.Unlock()
	cfg := u.Config
	st := Status{Name: u.Name, State: u.state, Error: u.lastErr, Hub: u.hub, Since: u.since, Tunnels: u.Tunnels.Len(), RTT: u.rtt.Stats(), BodyEncrypted: cfg.BodyPassword != "", PoolSize: cfg.PoolTotal(), Places: []int{},
		Links: []LinkStatus{}, Protos: map[string]int{}, Endpoints: []EndpointView{}, Pin: cfg.Pin, CAFile: cfg.CAFile, QUICInsecure: cfg.QUICInsecure, HasPassword: cfg.Password != "", HasBodyPassword: cfg.BodyPassword != ""}
	if u.token != nil {
		st.TokenID = u.token.ID
	}
	now := map[string]int{}
	for l := range u.conns {
		now[u.pool[l]]++
	}
	for _, e := range cfg.Endpoints {
		st.Endpoints = append(st.Endpoints, EndpointView{Protocol: e.Protocol(), Address: e.Address, Enabled: !e.Disabled, Links: e.Links, Conns: now[e.Address]})
	}
	if d := Dials(cfg); len(d) > 0 {
		st.Addr = d[0]
	}
	for i, c := range u.linksLocked() {
		rsp := u.conns[c]
		addr := u.pool[c]
		if i == 0 {
			st.PeerID = rsp.Peer
			// The address the uplink calls the hub over.
			st.Addr = addr
		}
		st.Places = append(st.Places, rsp.Index)
		proto := transport.Scheme(addr)
		st.Links = append(st.Links, LinkStatus{Place: rsp.Index, Proto: proto, Addr: addr})
		st.Protos[proto]++
	}
	st.Pool = len(st.Places)
	return st
}

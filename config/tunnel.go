package config

import (
	"crypto/tls"
	"encoding/hex"
	"net"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The tunnel's roles: a hub that nodes and proxies link to, a node beside
// the services it exposes, and a proxy that forwards local ports and web
// proxies through a hub to them; see docs/tunnel.md.

// The protocols a tunnel listener or endpoint may take: tcp, ws, h2c and
// kcp in the clear, tls, wss and h2 the same over TLS, and quic.
const (
	TunnelTCP  = "tcp"
	TunnelTLS  = "tls"
	TunnelWS   = "ws"
	TunnelWSS  = "wss"
	TunnelQUIC = "quic"
	// TunnelKCP is KCP, the reliable protocol over UDP, wire compatible
	// with kcp-go and kcptun.
	TunnelKCP = "kcp"
	// TunnelH2 is an HTTP/2 connection over TLS, whose stream carries a
	// link; TunnelH2C is the same in the clear, for a proxy in front of
	// the hub that does not terminate TLS.
	TunnelH2  = "h2"
	TunnelH2C = "h2c"
)

// TunnelTakesTLS reports whether a tunnel protocol runs TLS: tls, wss,
// quic and h2.
func TunnelTakesTLS(protocol string) bool {
	return protocol == TunnelTLS || protocol == TunnelWSS || protocol == TunnelQUIC || protocol == TunnelH2
}

// The defaults of the tunnel's roles.
const (
	// DefaultTunnelWSPath is the path of a ws, wss, h2 or h2c listener.
	DefaultTunnelWSPath          = "/tunnel"
	DefaultTunnelPoolSize        = 10
	DefaultTunnelMaxLinks        = 1024
	DefaultTunnelMaxUnregistered = 256
	DefaultTunnelMaxUnregPerIP   = 32
	DefaultTunnelMaxLinksPerPeer = 128
	DefaultTunnelMaxPeers        = 1024
	DefaultTunnelHubTunnels      = 16384
	DefaultTunnelTunnels         = 4096
	DefaultTunnelMaxHandshakes   = 64
	DefaultTunnelProxyConns      = 32
)

// The defaults of the tunnel's durations.
var (
	DefaultTunnelRegisterTimeout = Duration(10 * time.Second)
	DefaultTunnelHubCall         = Duration(15 * time.Second)
	DefaultTunnelCallTimeout     = Duration(10 * time.Second)
	DefaultTunnelDialTimeout     = Duration(5 * time.Second)
	DefaultTunnelRetryInterval   = Duration(3 * time.Second)
	DefaultTunnelPingInterval    = Duration(5 * time.Second)
	DefaultTunnelPingTimeout     = Duration(5 * time.Second)
	DefaultTunnelOpenTimeout     = Duration(20 * time.Second)
	DefaultTunnelIdleTimeout     = Duration(2 * time.Hour)
	DefaultTunnelQUICIdle        = Duration(30 * time.Second)
	DefaultTunnelQUICKeepAlive   = Duration(10 * time.Second)
	DefaultTunnelQUICHandshake   = Duration(10 * time.Second)
)

// TunnelHub is the tunnel's hub role.
type TunnelHub struct {
	Name                 string               `json:"name,omitempty" fit:"common" doc:"The name the hub tells the nodes and proxies that register. The host's name when left out."`
	Password             string               `json:"password,omitempty" doc:"The password every node and proxy may register with, which they prove they know without sending it: deprecated for tokens, which give each member a credential of its own. Still taken in this release, with a warning on the pages while a member uses it; refused in the next. Without it, only tokens register."`
	Tokens               []LinkToken          `json:"tokens,omitempty" fit:"common" doc:"The tokens the hub issued, which nodes and proxies register with in place of the password: each its own credential, kept as a hash, with an optional expiry. The hub's pages, its Admin API module and fit token make, list, change and revoke them; not written by hand."`
	BodyPassword         string               `json:"body_password,omitempty" doc:"When set, the body of every frame on the links is encrypted with AES-256-GCM, and nodes and proxies need the same one: each frame is authenticated, so a tcp, ws, h2c or kcp listener on an address that is not a loopback one is allowed only with it. A link registered with a token derives its keys from the token and this, by HKDF; one with the password, from the password's PBKDF2. It applies to the links that open after it changes."`
	Listeners            []TunnelListener     `json:"listeners,omitempty" fit:"common" doc:"Where nodes and proxies link to the hub, each over its protocol. A tcp, ws, h2c or kcp listener on an address that is not a loopback one needs body_password: use tls, wss, h2 or quic there. None when left out: the console's pages add them."`
	Access               *Access              `json:"access,omitempty" doc:"The client addresses the hub's listeners and its console_socket take, deciding before the global access: a connection it refuses is closed as soon as it is accepted, and the datagrams a quic or kcp listener gets from an address it refuses are dropped. A change applies to the connections that open from then on, without listening anew; those already open stay. Its console's pages take console.access."`
	ConsoleSocket        *TunnelConsoleSocket `json:"console_socket,omitempty" doc:"An encrypted WebSocket that carries the hub's console pages to the web_proxies of proxies that cannot reach them otherwise. Needs console. None when left out."`
	QUIC                 *TunnelHubQUIC       `json:"quic,omitempty" doc:"The hub's certificate, which its tls, wss, h2 and quic listeners present unless they have cert_file, and the connections of the quic listeners. The hub makes a self-signed certificate and writes it here when a listener needs one and none is set."`
	RegisterTimeout      Duration             `json:"register_timeout,omitempty" default:"\"10s\"" doc:"How long a link may take to register once it is open; it is closed past it. 10s when left out."`
	CallTimeout          Duration             `json:"call_timeout,omitempty" default:"\"15s\"" doc:"How long a node may take to answer the hub: to open a tunnel, or to list or set its services. 15s when left out."`
	MaxLinks             int                  `json:"max_links,omitempty" min:"0" default:"1024" doc:"The most links the hub keeps open at once, registered or not; one past it is closed as soon as it opens. 1024 when left out or 0."`
	MaxUnregistered      int                  `json:"max_unregistered,omitempty" min:"0" default:"256" doc:"The most links open at once that have not registered yet, which anyone who reaches a listener can open; one past it is closed as soon as it opens, so that they cannot take every link from the nodes and proxies that register. 256 when left out or 0."`
	MaxUnregisteredPerIP int                  `json:"max_unregistered_per_ip,omitempty" min:"0" default:"32" doc:"The most links from one IP address open at once that have not registered yet; one past it is closed as soon as it opens, and its node or proxy links again after its retry_interval. 32 when left out or 0."`
	MaxLinksPerPeer      int                  `json:"max_links_per_peer,omitempty" min:"0" default:"128" doc:"The most links one node or proxy may register, from however many processes of the same name. 128 when left out or 0."`
	MaxPeers             int                  `json:"max_peers,omitempty" min:"0" default:"1024" doc:"The most nodes and proxies registered at once. 1024 when left out or 0."`
	MaxTunnels           int                  `json:"max_tunnels,omitempty" min:"0" default:"16384" doc:"The most tunnels the hub passes at once; a proxy's request for one more is refused. 16384 when left out or 0."`
	AllowProxyServices   bool                 `json:"allow_proxy_services,omitempty" doc:"Let registered proxies set nodes' services through the hub, as a proxy's pages do; a node takes them only with its allow_hub_services. Every proxy that has the password could then do it. Off when left out: only the hub's own pages ask nodes to change their services."`
	Console              *RoleConsole         `json:"console,omitempty" fit:"common" doc:"The hub's web pages; none when left out."`

	At Value `json:"-" fit:"self"`
}

// TunnelListener is where nodes and proxies link to a hub.
type TunnelListener struct {
	Protocol string `json:"protocol" fit:"required" enum:"tcp,tls,ws,wss,quic,kcp,h2,h2c" doc:"The protocol: tls, TCP over TLS; wss, a WebSocket over TLS, for networks that let only HTTPS through; h2, an HTTP/2 connection over TLS, whose stream carries the link, for networks that let HTTP/2 through; quic, over UDP; kcp, KCP over UDP, wire compatible with kcp-go and kcptun, for networks that drop or delay TCP or that shape it badly; or tcp, ws, h2c (HTTP/2 in the clear, for a proxy in front of the hub that does not terminate TLS) and kcp in the clear, which only a loopback address, or a hub with body_password, may take."`
	Address  string `json:"address" fit:"required" doc:"The host and port it listens on, as in \":7000\"; an empty host is every address."`
	Path     string `json:"path,omitempty" default:"\"/tunnel\"" doc:"A ws, wss, h2 or h2c listener's path. /tunnel when left out."`
	CertFile string `json:"cert_file,omitempty" doc:"A tls, wss, quic or h2 listener's certificate: a PEM file with it, followed by any intermediates, for nodes and proxies that check it with ca_file or the system's roots; with key_file. Read when the hub's member is applied, and again when it changes on disk (fit run -watch-certs). The hub's own certificate, in quic and h2, when left out."`
	KeyFile  string `json:"key_file,omitempty" doc:"The PEM private key of cert_file."`

	At Value `json:"-" fit:"self"`
}

// TunnelConsoleSocket is the encrypted WebSocket that carries a hub's
// console to proxies.
type TunnelConsoleSocket struct {
	Address  string `json:"address" fit:"required" doc:"The host and port the WebSocket listens on; it answers on any path."`
	Password string `json:"password,omitempty" doc:"The password the WebSocket's messages are encrypted with, which a proxy's web_proxy needs. The hub's password when left out."`
	MaxConns int    `json:"max_conns,omitempty" min:"0" default:"32" doc:"The most WebSockets open at once; one past it is closed as soon as it opens. A WebSocket that has not proven the password, with a message it seals, is closed after 10s, and one IP address may have a quarter of them open that have not. 32 when left out or 0."`

	At Value `json:"-" fit:"self"`
}

// TunnelHubQUIC is the QUIC of a hub's quic listeners.
type TunnelHubQUIC struct {
	Cert             string   `json:"cert,omitempty" doc:"The PEM certificate the tls, wss, h2 and quic listeners without cert_file present, which nodes and proxies pin by its SHA-256 fingerprint; with key. When a listener needs one and none is set, the hub makes a self-signed one and keeps it: here, with admin.store, or else in a file beside the config, 0600, as fit.tunnel.hub.pem beside fit.json; so that it outlives a restart, and the pins of it stay good."`
	Key              string   `json:"key,omitempty" doc:"The PEM private key of cert."`
	IdleTimeout      Duration `json:"idle_timeout,omitempty" default:"\"30s\"" doc:"How long a QUIC connection may hear nothing from its peer before it is closed. 30s when left out."`
	KeepAlive        Duration `json:"keep_alive,omitempty" default:"\"10s\"" doc:"How often a quiet QUIC connection is pinged, so that it neither idles out nor loses its NAT mapping. 10s when left out."`
	HandshakeTimeout Duration `json:"handshake_timeout,omitempty" default:"\"10s\"" doc:"How long a QUIC handshake may take. 10s when left out."`
	MaxHandshakes    int      `json:"max_handshakes,omitempty" min:"0" default:"64" doc:"The most QUIC handshakes under way at once; a new connection past it is dropped, and its proxy tries again. Past half of them, a client proves its address with a Retry first, so that Initials from forged addresses hold at most half. 64 when left out or 0."`

	At Value `json:"-" fit:"self"`
}

// TunnelNode is the tunnel's node role, beside the services it exposes.
type TunnelNode struct {
	Name             string            `json:"name,omitempty" fit:"common" doc:"The node's name, which proxies name to reach its services. The host's name when left out."`
	Meta             map[string]string `json:"meta,omitempty" doc:"Anything else the node tells the hubs, which their pages show."`
	Hubs             []TunnelUplink    `json:"hubs,omitempty" fit:"common" doc:"The hubs the node links to and registers with. None when left out: the console's pages add them."`
	Services         []TunnelService   `json:"services,omitempty" fit:"common" doc:"The services the node reaches, and the only addresses it opens tunnels to."`
	AllowHubServices bool              `json:"allow_hub_services,omitempty" doc:"Let the hubs the node registers with set its services, which are the addresses it opens tunnels to, and write them into this member. Off when left out: only this member and the node's own pages set them."`
	DialTimeout      Duration          `json:"dial_timeout,omitempty" default:"\"5s\"" doc:"How long a connect to a service may take; shorter than a hub's call_timeout, so that the hub hears either way. 5s when left out."`
	IdleTimeout      Duration          `json:"idle_timeout,omitempty" default:"\"2h\"" doc:"How long a tunnel may carry nothing either way before it is closed. 2h when left out."`
	MaxTunnels       int               `json:"max_tunnels,omitempty" min:"0" default:"4096" doc:"The most tunnels open at once, over every hub; a hub's request for one more is refused. 4096 when left out or 0."`
	Console          *RoleConsole      `json:"console,omitempty" fit:"common" doc:"The node's web pages; none when left out."`

	At Value `json:"-" fit:"self"`
}

// TunnelService is a service a node reaches.
type TunnelService struct {
	Name        string `json:"name" fit:"required" doc:"The service's name among the node's, which proxies' forwards name."`
	Address     string `json:"address" fit:"required" doc:"The service's TCP address, host and port."`
	Description string `json:"description,omitempty" doc:"What the service is, for the pages."`

	At Value `json:"-" fit:"self"`
}

// TunnelProxy is the tunnel's proxy role.
type TunnelProxy struct {
	Name        string            `json:"name,omitempty" fit:"common" doc:"The proxy's name, which the hubs and nodes show. The host's name when left out."`
	Meta        map[string]string `json:"meta,omitempty" doc:"Anything else the proxy tells the hubs, which their pages show."`
	Hubs        []TunnelUplink    `json:"hubs,omitempty" fit:"common" doc:"The hubs the proxy links to and registers with. None when left out: the console's pages add them."`
	Forwards    []TunnelForward   `json:"forwards,omitempty" fit:"common" doc:"Local addresses whose connections are tunneled to a node's service."`
	WebProxies  []TunnelWebProxy  `json:"web_proxies,omitempty" fit:"common" doc:"Local addresses that serve a hub's console pages through its encrypted console_socket."`
	Access      *Access           `json:"access,omitempty" doc:"The client addresses the proxy's forwards and web_proxies take, deciding before the global access: a connection it refuses is closed as soon as it is accepted. A change applies to the connections that open from then on, without listening anew; those already open stay. Its console's pages take console.access."`
	OpenTimeout Duration          `json:"open_timeout,omitempty" default:"\"20s\"" doc:"How long the opening of a tunnel may take, through the hub to the node and on to the service. 20s when left out."`
	IdleTimeout Duration          `json:"idle_timeout,omitempty" default:"\"2h\"" doc:"How long a tunnel may carry nothing either way before it is closed. 2h when left out."`
	MaxTunnels  int               `json:"max_tunnels,omitempty" min:"0" default:"4096" doc:"The most tunnels open at once, over every forward; a connection past it is closed as soon as it is accepted. 4096 when left out or 0."`
	Console     *RoleConsole      `json:"console,omitempty" fit:"common" doc:"The proxy's web pages; none when left out."`

	At Value `json:"-" fit:"self"`
}

// TunnelForward is a local address whose connections are tunneled to a
// node's service.
type TunnelForward struct {
	Listen  string `json:"listen" fit:"required" doc:"The local host and port the forward listens on."`
	Node    string `json:"node" fit:"required" doc:"The node whose service the tunnels go to."`
	Service string `json:"service" fit:"required" doc:"The node's service the tunnels go to."`
	Hub     string `json:"hub,omitempty" doc:"The name of the hub the tunnels go through. When left out, they are spread over every hub that has the node, more of them through the faster ones."`

	At Value `json:"-" fit:"self"`
}

// TunnelWebProxy serves a hub's console pages locally, through the
// hub's console_socket.
type TunnelWebProxy struct {
	Name     string `json:"name,omitempty" doc:"The hub's name, for the pages."`
	Listen   string `json:"listen" fit:"required" doc:"The local host and port the pages are served on."`
	URL      string `json:"url" fit:"required" doc:"The hub's console_socket, as ws://host:port/."`
	Password string `json:"password" fit:"required" doc:"The console_socket's password."`
	MaxConns int    `json:"max_conns,omitempty" min:"0" default:"32" doc:"The most connections open at once; one past it is closed as soon as it is accepted. 32 when left out or 0."`

	At Value `json:"-" fit:"self"`
}

// TunnelUplink is a hub a node or proxy links to.
type TunnelUplink struct {
	Name          string           `json:"name,omitempty" fit:"common" doc:"The hub's name here, which forwards and the pages name it by. The first endpoint's address when left out."`
	Endpoints     []TunnelEndpoint `json:"endpoints" fit:"required" doc:"The hub's addresses, in the order each link tries them: it dials the first one not disabled, and the next when that fails. Each endpoint may set links, how many of the uplink's links dial it, so that each protocol carries its own count."`
	Token         string           `json:"token,omitempty" fit:"common" doc:"The token the hub issued for this node or proxy, as fitt1.<id>.<secret>, which its pages, its Admin API module or fit token show once when they make it. Set token or password, not both."`
	Password      string           `json:"password,omitempty" doc:"The hub's shared password: deprecated for token, taken by hubs of this release with a warning, and refused by the next."`
	BodyPassword  string           `json:"body_password,omitempty" doc:"The hub's body_password, when it has one. A tcp://, ws://, h2c:// or kcp:// endpoint whose host is not a loopback one needs it."`
	Pin           string           `json:"pin,omitempty" fit:"common" renamed:"quic_pin" doc:"The SHA-256 fingerprint of the hub's certificate, as its pages show it, which tls://, wss://, h2:// and quic:// endpoints check the certificate against, in place of the chain and name checks: for a hub with a self-signed certificate. Without it or ca_file, the certificate is checked against the system's roots."`
	CAFile        string           `json:"ca_file,omitempty" doc:"A PEM file of the CAs that sign the hub's certificate, which tls://, wss://, h2:// and quic:// endpoints check it against, its name too, in place of the system's roots. Read at each dial. Not with pin."`
	QUICInsecure  bool             `json:"quic_insecure,omitempty" doc:"Take any QUIC certificate, which lets anyone on the path read and change what the quic links carry: for tests only. Refused for a quic:// endpoint whose host is not a loopback one, unless body_password is set; pin and ca_file override it."`
	PoolSize      int              `json:"pool_size,omitempty" min:"0" max:"100" default:"10" doc:"How many links to the hub carry tunnels, when the endpoints leave their links out: each link dials the first endpoint not disabled and falls back to the next, and each tunnel goes over one link throughout. 10 when left out or 0. Set the endpoints' links instead to give each protocol its own count, not both."`
	DialTimeout   Duration         `json:"dial_timeout,omitempty" default:"\"5s\"" doc:"How long a link's dial may take. 5s when left out."`
	CallTimeout   Duration         `json:"call_timeout,omitempty" default:"\"10s\"" doc:"How long the hub may take to answer a registration or a call. 10s when left out."`
	RetryInterval Duration         `json:"retry_interval,omitempty" default:"\"3s\"" doc:"How long a link waits after a failed dial, or a lost hub, before it dials again. 3s when left out."`
	PingInterval  Duration         `json:"ping_interval,omitempty" default:"\"5s\"" doc:"How often the round trip to the hub is measured. 5s when left out."`
	PingTimeout   Duration         `json:"ping_timeout,omitempty" default:"\"5s\"" doc:"How long a ping may go unanswered before it counts as lost. 5s when left out."`

	At Value `json:"-" fit:"self"`
}

// TunnelEndpoint is one address of a hub.
type TunnelEndpoint struct {
	Address  string `json:"address" fit:"required" doc:"The hub's address: tls://host:port for TCP over TLS, wss://host:port/path for a WebSocket over TLS, h2://host:port/path for HTTP/2 over TLS, quic://host:port for QUIC, kcp://host:port for KCP; or, only to a loopback host or with body_password, host:port or tcp://host:port for TCP, ws://host:port/path for a WebSocket, h2c://host:port/path for HTTP/2 and kcp://host:port in the clear. An address has no query, fragment or user ('?', '#', '@'): pin and ca_file say how the hub's certificate is checked."`
	Links    int    `json:"links,omitempty" min:"0" max:"100" doc:"How many of the uplink's links dial this endpoint, and so carry its tunnels: the protocol's own count, as in 4 over wss and 2 over kcp. Each of them dials this endpoint first, and falls back to the other endpoints that carry links when it does not answer. When any endpoint sets it, the uplink makes their sum as its pool and does not set pool_size; an endpoint that leaves it out carries none, fallback included. At most 100 together."`
	Disabled bool   `json:"disabled,omitempty" doc:"Leave the endpoint out of the dials, keeping it for later."`

	At Value `json:"-" fit:"self"`
}

// tunnelHostName is the default name of a role.
func tunnelHostName() string {
	if h, err := os.Hostname(); err == nil && h != "" {
		return h
	}
	return "fit"
}

// The settings of a hub, their defaults when left out.

func (s *TunnelHub) HubName() string {
	if s.Name == "" {
		return tunnelHostName()
	}
	return s.Name
}
func (s *TunnelHub) Register() time.Duration {
	return time.Duration(orDefault(int64(s.RegisterTimeout), int64(DefaultTunnelRegisterTimeout)))
}
func (s *TunnelHub) Call() time.Duration {
	return time.Duration(orDefault(int64(s.CallTimeout), int64(DefaultTunnelHubCall)))
}
func (s *TunnelHub) Links() int { return int(orDefault(int64(s.MaxLinks), DefaultTunnelMaxLinks)) }
func (s *TunnelHub) Unregistered() int {
	return int(orDefault(int64(s.MaxUnregistered), DefaultTunnelMaxUnregistered))
}
func (s *TunnelHub) UnregisteredPerIP() int {
	return int(orDefault(int64(s.MaxUnregisteredPerIP), DefaultTunnelMaxUnregPerIP))
}
func (s *TunnelHub) LinksPerPeer() int {
	return int(orDefault(int64(s.MaxLinksPerPeer), DefaultTunnelMaxLinksPerPeer))
}
func (s *TunnelHub) Peers() int { return int(orDefault(int64(s.MaxPeers), DefaultTunnelMaxPeers)) }
func (s *TunnelHub) Tunnels() int {
	return int(orDefault(int64(s.MaxTunnels), DefaultTunnelHubTunnels))
}

// SocketPassword returns the console socket's password: its own, or the
// hub's.
func (s *TunnelHub) SocketPassword() string {
	if s.ConsoleSocket != nil && s.ConsoleSocket.Password != "" {
		return s.ConsoleSocket.Password
	}
	return s.Password
}

// Conns returns the most WebSockets open at once.
func (c *TunnelConsoleSocket) Conns() int {
	return int(orDefault(int64(c.MaxConns), DefaultTunnelProxyConns))
}

// The settings of a hub's QUIC, their defaults when left out; q may be
// nil.
func (q *TunnelHubQUIC) Idle() time.Duration {
	if q == nil {
		return DefaultTunnelQUICIdle.Std()
	}
	return time.Duration(orDefault(int64(q.IdleTimeout), int64(DefaultTunnelQUICIdle)))
}
func (q *TunnelHubQUIC) Ping() time.Duration {
	if q == nil {
		return DefaultTunnelQUICKeepAlive.Std()
	}
	return time.Duration(orDefault(int64(q.KeepAlive), int64(DefaultTunnelQUICKeepAlive)))
}
func (q *TunnelHubQUIC) Handshake() time.Duration {
	if q == nil {
		return DefaultTunnelQUICHandshake.Std()
	}
	return time.Duration(orDefault(int64(q.HandshakeTimeout), int64(DefaultTunnelQUICHandshake)))
}
func (q *TunnelHubQUIC) Handshakes() int {
	if q == nil {
		return DefaultTunnelMaxHandshakes
	}
	return int(orDefault(int64(q.MaxHandshakes), DefaultTunnelMaxHandshakes))
}

// URL returns the address the listener is dialed on, its scheme naming its
// protocol: host:port for tcp, ws://host:port/path, wss://host:port/path,
// h2://host:port/path and h2c://host:port/path, tls://host:port,
// quic://host:port and kcp://host:port.
func (l TunnelListener) URL() string {
	switch l.Protocol {
	case TunnelTCP:
		return l.Address
	}
	if l.HasPath() {
		return l.Protocol + "://" + l.Address + l.ListenPath()
	}
	return l.Protocol + "://" + l.Address
}

// IsWS reports whether the listener serves WebSockets: ws or wss.
func (l TunnelListener) IsWS() bool { return l.Protocol == TunnelWS || l.Protocol == TunnelWSS }

// HasPath reports whether the listener takes a path: ws and wss, and h2 and
// h2c, whose link is a request on it.
func (l TunnelListener) HasPath() bool {
	switch l.Protocol {
	case TunnelWS, TunnelWSS, TunnelH2, TunnelH2C:
		return true
	}
	return false
}

// ListenPath returns a ws, wss, h2 or h2c listener's path, its default when
// left out.
func (l TunnelListener) ListenPath() string {
	if l.Path == "" {
		return DefaultTunnelWSPath
	}
	return l.Path
}

// WSPath returns a ws or wss listener's path, its default when left out; it
// is ListenPath under the name the WebSocket code has used.
func (l TunnelListener) WSPath() string { return l.ListenPath() }

// Key returns what tells listeners apart: two with the same key are the
// same listener.
func (l TunnelListener) Key() string {
	k := l.Protocol + " " + l.Address
	if l.HasPath() {
		k += " " + l.ListenPath()
	}
	return k
}

// The settings of a node, their defaults when left out.

func (n *TunnelNode) NodeName() string {
	if n.Name == "" {
		return tunnelHostName()
	}
	return n.Name
}
func (n *TunnelNode) Dial() time.Duration {
	return time.Duration(orDefault(int64(n.DialTimeout), int64(DefaultTunnelDialTimeout)))
}
func (n *TunnelNode) Idle() time.Duration {
	return time.Duration(orDefault(int64(n.IdleTimeout), int64(DefaultTunnelIdleTimeout)))
}
func (n *TunnelNode) Tunnels() int { return int(orDefault(int64(n.MaxTunnels), DefaultTunnelTunnels)) }

// The settings of a proxy, their defaults when left out.

func (c *TunnelProxy) ProxyName() string {
	if c.Name == "" {
		return tunnelHostName()
	}
	return c.Name
}
func (c *TunnelProxy) Open() time.Duration {
	return time.Duration(orDefault(int64(c.OpenTimeout), int64(DefaultTunnelOpenTimeout)))
}
func (c *TunnelProxy) Idle() time.Duration {
	return time.Duration(orDefault(int64(c.IdleTimeout), int64(DefaultTunnelIdleTimeout)))
}
func (c *TunnelProxy) Tunnels() int {
	return int(orDefault(int64(c.MaxTunnels), DefaultTunnelTunnels))
}

// Conns returns the most connections a web proxy keeps open at once.
func (w *TunnelWebProxy) Conns() int {
	return int(orDefault(int64(w.MaxConns), DefaultTunnelProxyConns))
}

// The settings of an uplink, their defaults when left out.

// HubName returns the uplink's name: its own, or its first endpoint's
// address.
func (u *TunnelUplink) HubName() string {
	if u.Name != "" {
		return u.Name
	}
	if len(u.Endpoints) > 0 {
		return u.Endpoints[0].Address
	}
	return ""
}
func (u *TunnelUplink) Pool() int { return int(orDefault(int64(u.PoolSize), DefaultTunnelPoolSize)) }

// PerEndpoint reports whether the uplink sets its links on the endpoints
// rather than by pool_size: when any endpoint's links is above zero.
func (u *TunnelUplink) PerEndpoint() bool {
	for _, e := range u.Endpoints {
		if e.Links > 0 {
			return true
		}
	}
	return false
}

// PoolTotal returns how many links the uplink makes: the links of its
// endpoints that are not disabled when it sets them there, and pool_size
// otherwise.
func (u *TunnelUplink) PoolTotal() int {
	if !u.PerEndpoint() {
		return u.Pool()
	}
	n := 0
	for _, e := range u.Endpoints {
		if e.Disabled || e.Address == "" {
			continue
		}
		n += e.Links
	}
	return n
}

// Bare reports whether an endpoint at address would carry the uplink's
// links unauthenticated past registration: tcp or ws to a host that is not
// a loopback one, without body_password.
func (u *TunnelUplink) Bare(address string) bool {
	if u.BodyPassword != "" {
		return false
	}
	switch p := (TunnelEndpoint{Address: address}).Protocol(); p {
	case TunnelTCP:
		host, _, err := net.SplitHostPort(strings.TrimPrefix(address, "tcp://"))
		return err != nil || !TunnelLoopback(host)
	case TunnelWS, TunnelH2C:
		u, err := url.Parse(address)
		return err != nil || !TunnelLoopback(u.Hostname())
	case TunnelKCP:
		u, err := url.Parse(address)
		return err != nil || !TunnelLoopback(u.Hostname())
	}
	return false
}

// TunnelLoopback reports whether host, a name or IP address, is a loopback
// one: localhost, 127.0.0.0/8 or ::1. An empty host, every address, is not.
func TunnelLoopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip, err := netip.ParseAddr(strings.Trim(host, "[]"))
	return err == nil && ip.Unmap().IsLoopback()
}
func (u *TunnelUplink) Dial() time.Duration {
	return time.Duration(orDefault(int64(u.DialTimeout), int64(DefaultTunnelDialTimeout)))
}
func (u *TunnelUplink) Call() time.Duration {
	return time.Duration(orDefault(int64(u.CallTimeout), int64(DefaultTunnelCallTimeout)))
}
func (u *TunnelUplink) Retry() time.Duration {
	return time.Duration(orDefault(int64(u.RetryInterval), int64(DefaultTunnelRetryInterval)))
}
func (u *TunnelUplink) Ping() time.Duration {
	return time.Duration(orDefault(int64(u.PingInterval), int64(DefaultTunnelPingInterval)))
}
func (u *TunnelUplink) PingWait() time.Duration {
	return time.Duration(orDefault(int64(u.PingTimeout), int64(DefaultTunnelPingTimeout)))
}

// Protocol returns the protocol of the endpoint's address: its scheme, or
// tcp for host:port.
func (e TunnelEndpoint) Protocol() string {
	if s, _, ok := strings.Cut(e.Address, "://"); ok {
		return s
	}
	return TunnelTCP
}

// CheckTunnelEndpoint returns what is wrong with an endpoint's address, or
// "". An address is only where to dial: one with a query, a fragment or a
// user is refused, as nothing in it may say how the hub's certificate is
// checked; pin and ca_file do.
func CheckTunnelEndpoint(address string) string {
	if strings.ContainsAny(address, "?#@") {
		return "\"" + address + "\" has a query, a fragment or a user ('?', '#' or '@'), which an address does not: the hub's certificate is checked by pin or ca_file"
	}
	switch p := (TunnelEndpoint{Address: address}).Protocol(); p {
	case TunnelTCP:
		hostport := strings.TrimPrefix(address, "tcp://")
		host, port, err := net.SplitHostPort(hostport)
		if n, perr := strconv.ParseUint(port, 10, 16); err != nil || perr != nil || host == "" || n == 0 || strings.Contains(hostport, "/") {
			return "\"" + address + "\" is not a host and port to dial, as in \"hub.example:7000\""
		}
	case TunnelWS, TunnelWSS, TunnelTLS, TunnelQUIC, TunnelKCP, TunnelH2, TunnelH2C:
		u, err := url.Parse(address)
		needsPort := p == TunnelQUIC || p == TunnelTLS || p == TunnelKCP || p == TunnelH2 || p == TunnelH2C
		if err != nil || u.Hostname() == "" || needsPort && u.Port() == "" {
			return "\"" + address + "\" is not a " + p + ":// URL with a host and port"
		}
		takesPath := p == TunnelWS || p == TunnelWSS || p == TunnelH2 || p == TunnelH2C
		if !takesPath && u.Path != "" && u.Path != "/" {
			return "\"" + address + "\" has a path, which a " + p + ":// address does not"
		}
	default:
		return "\"" + address + "\" has the scheme " + p + ": use tls://, wss://, quic://, h2://, kcp://, or host:port and ws:// or h2c:// with body_password"
	}
	return ""
}

// checkTunnelPin returns what is wrong with a certificate pin, or "".
func checkTunnelPin(pin string) string {
	b, err := hex.DecodeString(strings.ReplaceAll(pin, ":", ""))
	if err != nil || len(b) != 32 {
		return "\"" + pin + "\" is not a certificate pin: the SHA-256 of the hub's certificate in hex, 64 digits, as its pages show it"
	}
	return ""
}

// checkTunnelName returns what is wrong with a role's name, or "".
func checkTunnelName(name string) string {
	if name != "" && strings.TrimSpace(name) != name || strings.ContainsAny(name, "/\n\r\t") {
		return "\"" + name + "\" is not a name: no spaces around it, and no '/' or control characters"
	}
	return ""
}

// checkTunnel checks the tunnel's roles beyond what decoding does.
func (c *Config) checkTunnel(add func(Value, string, ...any)) {
	r := c.Tunnel
	if r == nil {
		return
	}
	if s := r.Hub; s != nil {
		checkTunnelHub(s, add)
	}
	if n := r.Node; n != nil {
		checkRoleConsole(n.Console, add)
		if msg := checkTunnelName(n.Name); msg != "" {
			add(n.At.Field("name"), "%s", msg)
		}
		checkTunnelUplinks(n.Hubs, n.At.Field("hubs"), add)
		for i, s := range n.Services {
			at := n.At.Field("services").Index(i)
			switch msg := checkTunnelName(s.Name); {
			case s.Name == "":
				add(at.Field("name"), "the name is empty")
			case msg != "":
				add(at.Field("name"), "%s", msg)
			case slices.IndexFunc(n.Services, func(o TunnelService) bool { return o.Name == s.Name }) < i:
				add(at.Field("name"), "another service is already named %q", s.Name)
			}
			if host, port, err := net.SplitHostPort(s.Address); err != nil || host == "" || port == "" || port == "0" {
				add(at.Field("address"), "%q is not a host and port to connect to, as in \"10.0.0.5:22\"", s.Address)
			}
		}
	}
	if cl := r.Proxy; cl != nil {
		checkTunnelProxy(cl, add)
	}
}

func checkTunnelHub(s *TunnelHub, add func(Value, string, ...any)) {
	checkRoleConsole(s.Console, add)
	s.Access.check(add)
	if msg := checkTunnelName(s.Name); msg != "" {
		add(s.At.Field("name"), "%s", msg)
	}
	checkLinkTokens(s.Tokens, s.At.Field("tokens"), add)
	for i, l := range s.Listeners {
		at := s.At.Field("listeners").Index(i)
		if _, msg := checkAddress(l.Address); msg != "" {
			add(at.Field("address"), "%s", msg)
		}
		switch {
		case l.Path != "" && !l.HasPath():
			add(at.Field("path"), "only a ws, wss, h2 or h2c listener has a path")
		case l.Path != "" && !strings.HasPrefix(l.Path, "/"):
			add(at.Field("path"), "%q does not start with '/'", l.Path)
		}
		switch {
		case (l.CertFile != "" || l.KeyFile != "") && !TunnelTakesTLS(l.Protocol):
			add(at.Field("cert_file"), "only a tls, wss, quic or h2 listener has a certificate")
		case (l.CertFile == "") != (l.KeyFile == ""):
			add(at, "cert_file and key_file go together")
		}
		// tcp, ws, kcp and h2c carry the frames after registration
		// unauthenticated but for body_password: anyone who takes the hub's
		// address could relay a node's registration and then send it what it
		// likes.
		if (l.Protocol == TunnelTCP || l.Protocol == TunnelWS || l.Protocol == TunnelKCP || l.Protocol == TunnelH2C) && s.BodyPassword == "" {
			if host, _, err := net.SplitHostPort(l.Address); err == nil && !TunnelLoopback(host) {
				add(at.Field("protocol"), "a %s listener on %q, which is not a loopback address, carries the links in the clear and unauthenticated: use tls, wss or h2, with the hub's certificate pinned by the nodes and proxies, or quic; or set the hub's body_password", l.Protocol, l.Address)
			}
		}
	}
	if cs := s.ConsoleSocket; cs != nil {
		if s.Console == nil {
			add(cs.At, "console_socket carries the console, which this hub lacks")
		}
		if _, msg := checkAddress(cs.Address); msg != "" {
			add(cs.At.Field("address"), "%s", msg)
		}
		if s.SocketPassword() == "" {
			add(cs.At.Field("password"), "a password is needed, its own or the hub's")
		}
	}
	if q := s.QUIC; q != nil {
		switch {
		case (q.Cert == "") != (q.Key == ""):
			add(q.At, "cert and key go together")
		case q.Cert != "":
			if _, err := tls.X509KeyPair([]byte(q.Cert), []byte(q.Key)); err != nil {
				add(q.At.Field("cert"), "the certificate and key do not load: %v", err)
			}
		}
	}
}

func checkTunnelUplinks(ups []TunnelUplink, at Value, add func(Value, string, ...any)) {
	for i, u := range ups {
		uat := at.Index(i)
		if msg := checkTunnelName(u.Name); msg != "" {
			add(uat.Field("name"), "%s", msg)
		}
		if slices.IndexFunc(ups, func(o TunnelUplink) bool { return o.HubName() == u.HubName() }) < i {
			add(uat.Field("name"), "another hub is already named %q", u.HubName())
		}
		if len(u.Endpoints) == 0 {
			add(uat.Field("endpoints"), "list at least one endpoint")
		}
		on, links, carriers := 0, 0, 0
		for j, e := range u.Endpoints {
			if msg := CheckTunnelEndpoint(e.Address); msg != "" {
				add(uat.Field("endpoints").Index(j).Field("address"), "%s", msg)
			}
			if slices.IndexFunc(u.Endpoints, func(o TunnelEndpoint) bool { return o.Address == e.Address }) < j {
				add(uat.Field("endpoints").Index(j).Field("address"), "%q is listed twice", e.Address)
			}
			if !e.Disabled {
				on++
			}
			links += e.Links
			if e.Links > 0 && !e.Disabled && e.Address != "" {
				carriers += e.Links
			}
		}
		if len(u.Endpoints) > 0 && on == 0 {
			add(uat.Field("endpoints"), "every endpoint is disabled")
		}
		switch {
		case links > 0 && u.PoolSize != 0:
			add(uat.Field("pool_size"), "set pool_size or the endpoints' links, not both: the links say how many go over each protocol")
		case links > 100:
			add(uat.Field("endpoints"), "the endpoints' links add up to %d: at most 100", links)
		case links > 0 && carriers == 0:
			add(uat.Field("endpoints"), "every endpoint that sets links is disabled, or has no address: name an address, or set its links")
		}
		switch {
		case u.Token != "" && u.Password != "":
			add(uat.Field("password"), "set token or password, not both: the token replaces the password")
		case u.Token != "":
			if msg := CheckLinkTokenString(u.Token); msg != "" {
				add(uat.Field("token"), "%s", msg)
			}
		case u.Password == "":
			add(uat.Field("token"), "set the token the hub issued for this member (or, until the next release, its password)")
		}
		// quic_insecure takes any certificate, which leaves a quic link off
		// loopback as unauthenticated as a tcp one: refused alike, unless
		// body_password seals the frames, or pin or ca_file overrides it.
		if u.QUICInsecure && u.BodyPassword == "" && u.Pin == "" && u.CAFile == "" {
			for _, e := range u.Endpoints {
				if p := e.Protocol(); p != TunnelQUIC || CheckTunnelEndpoint(e.Address) != "" {
					continue
				}
				if pu, _ := url.Parse(e.Address); !TunnelLoopback(pu.Hostname()) {
					add(uat.Field("quic_insecure"), "quic_insecure takes any certificate, so the links to %q, whose host is not a loopback one, would be open to whoever is on the path: set pin (the fingerprint on the hub's pages) or ca_file instead, or body_password, as the hub has", e.Address)
					break
				}
			}
		}
		for j, e := range u.Endpoints {
			if CheckTunnelEndpoint(e.Address) == "" && u.Bare(e.Address) {
				add(uat.Field("endpoints").Index(j).Field("address"), "%q, whose host is not a loopback one, carries the links in the clear and unauthenticated: use tls://, wss:// or h2:// with pin (the fingerprint on the hub's pages) or ca_file, or quic://; or set body_password, as the hub has", e.Address)
			}
		}
		switch {
		case u.Pin != "" && u.CAFile != "":
			add(uat.Field("ca_file"), "pin and ca_file both check the hub's certificate: set one")
		case u.Pin != "":
			if msg := checkTunnelPin(u.Pin); msg != "" {
				add(uat.Field("pin"), "%s", msg)
			}
		}
	}
}

func checkTunnelProxy(cl *TunnelProxy, add func(Value, string, ...any)) {
	checkRoleConsole(cl.Console, add)
	cl.Access.check(add)
	if msg := checkTunnelName(cl.Name); msg != "" {
		add(cl.At.Field("name"), "%s", msg)
	}
	checkTunnelUplinks(cl.Hubs, cl.At.Field("hubs"), add)
	// Two of its addresses on one port, or one of them on another part's,
	// are checkBinds'.
	listen := func(at Value, address string) {
		if _, msg := checkAddress(address); msg != "" {
			add(at, "%s", msg)
		}
	}
	for i, f := range cl.Forwards {
		at := cl.At.Field("forwards").Index(i)
		listen(at.Field("listen"), f.Listen)
		if f.Hub != "" && !slices.ContainsFunc(cl.Hubs, func(u TunnelUplink) bool { return u.HubName() == f.Hub }) {
			add(at.Field("hub"), "there is no hub named %q", f.Hub)
		}
		if f.Node == "" {
			add(at.Field("node"), "the node is empty")
		}
		if f.Service == "" {
			add(at.Field("service"), "the service is empty")
		}
	}
	for i, w := range cl.WebProxies {
		at := cl.At.Field("web_proxies").Index(i)
		listen(at.Field("listen"), w.Listen)
		if u, err := url.Parse(w.URL); err != nil || u.Scheme != TunnelWS || u.Host == "" {
			add(at.Field("url"), "%q is not a ws:// URL", w.URL)
		}
		if w.Password == "" {
			add(at.Field("password"), "the password is empty")
		}
	}
}

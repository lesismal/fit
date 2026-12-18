// Package config defines fit's native config, and loads it strictly: an
// unknown field, a value of the wrong type, a missing required field or a
// duplicate key is an error, reported with its path and its line and column.
//
// The native format is JSON. A Config holds what was written, without
// defaults filled in, so that it can be written back out unchanged; package
// runtime applies the defaults when it compiles one.
package config

import (
	"encoding/base64"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"time"
)

// SchemaVersion is the version of the config's names and shapes this fit
// reads. Within a version, a config that loads keeps loading: fields are
// added, and a field renamed keeps its old name, deprecated, until the next
// version. docs/compatibility.md has the policy.
const SchemaVersion = 1

// Config is a whole fit config.
type Config struct {
	SchemaVersion int            `json:"schema_version,omitempty" min:"1" max:"1" default:"1" doc:"The version of fit's config this one is written for, 1; fit refuses a config written for a version it does not read, rather than read it wrongly. Optional: a config that leaves it out is read as version 1."`
	Listeners     []Listener     `json:"listeners,omitempty" doc:"The addresses fit listens on, and the protocols each one serves. When left out, HTTPS by default makes them from the routes' host names; see auto_https."`
	Certificates  []Certificate  `json:"certificates,omitempty" doc:"Certificates from files that every TLS listener serves, in addition to its own: a client is given the first whose names match, the listener's certificates first, then these. They serve the listeners HTTPS by default makes too. Each may be turned off (disabled), kept in the config and not served; a listener whose own certificates are all off needs these, acme or on_demand. The workbench's certificates page manages them."`
	Routes        []Route        `json:"routes,omitempty" doc:"How requests are matched, and what handles them."`
	Hosts         []Host         `json:"hosts,omitempty" doc:"Host names fit serves beyond those its routes match: HTTPS by default obtains certificates for them, and each names the listeners it belongs to and may note what it is for. The console's Host page lists them with the names the routes, listeners and services already serve."`
	Upstreams     []Upstream     `json:"upstreams,omitempty" doc:"The servers requests can be proxied to, by name."`
	Services      []Service      `json:"services,omitempty" doc:"Layer 4 services: the upstreams the connections of tcp listeners are proxied to, byte for byte, and the datagrams of udp listeners, one for one."`
	Log           *Log           `json:"log,omitempty" doc:"fit's own log: what it says about starting, reloading, certificates, providers and the engine, by logger, each with the least level written, and the format and output it writes in, as fib writes its own. Messages at info and debug to stdout and the rest to stderr, at info and above, as lines, when left out."`
	AccessLog     *AccessLog     `json:"access_log,omitempty" doc:"Where a line is written for each request, as JSON or, as its format says, text or line; no access log when left out."`
	Telemetry     *Telemetry     `json:"telemetry,omitempty" doc:"OpenTelemetry: traces of requests, with W3C trace context sent on to upstreams, and metrics, exported over OTLP/HTTP to a collector. Neither when left out. Read when fit starts: a change takes effect when fit restarts."`
	Limits        Limits         `json:"limits,omitzero" doc:"Limits that apply to every listener."`
	Access        *Access        `json:"access,omitempty" doc:"The client addresses fit serves, by allow (whitelist) and deny (blacklist) lists, for every listener, route, service and role, the Admin API and the consoles, that sets no access of its own that decides: a more specific one, set on a listener, route, service, role, admin or a console, decides first, and this one only for an address that one has no say on. Every address is served when left out."`
	Engine        *Engine        `json:"engine,omitempty" doc:"How fib, the network engine fit serves and dials on, is set up: its event loops, workers and buffers. fib's own defaults for what is left out, and for all of it when engine is. Read when fit starts: a change takes effect when fit restarts."`
	Admin         *Admin         `json:"admin,omitempty" doc:"The Admin API, through which the running config is read and replaced, and which serves metrics in Prometheus's text format at /metrics; off when left out. Its settings are read when fit starts: a change to them takes effect when fit restarts."`
	AutoHTTPS     *AutoHTTPS     `json:"auto_https,omitempty" doc:"HTTPS by default: a config that writes no listeners is served over HTTPS on port 443, with certificates obtained with acme for the host names its routes match, and over HTTP on port 80 only to be redirected; a listener whose tls is empty gets certificates for the host names of the routes it serves. On when left out."`
	Cache         *Cache         `json:"cache,omitempty" doc:"The cache middleware's defaults for every zone: the most memory a zone keeps, how long a response that names no lifetime stays fresh, and whether the least recently used responses go when a zone is full. A route's own cache params win over these. None when left out: the middleware's defaults, 128 MiB, a tenth of the Last-Modified age at most a day, and LRU eviction."`
	Metrics       *Metrics       `json:"metrics,omitempty" doc:"Count and time requests by listener and route, for the Admin API's /metrics, which serves the rest of fit's metrics without it; off when left out, since it costs every request a little. Needs admin."`
	Pprof         *Pprof         `json:"pprof,omitempty" doc:"Serve Go's runtime profiles, as net/http/pprof does, at the Admin API's /debug/pprof/: CPU, heap, allocations, goroutines, blocking, mutexes and execution traces, for go tool pprof and go tool trace. Off when left out: the endpoints answer 404, and blocking and mutexes are not sampled. Follows every config applied, with no restart. Needs admin; served on the Admin API's own address, behind its token, and not through the console."`
	ACME          *ACME          `json:"acme,omitempty" doc:"How certificates for the names listeners list in tls.acme are obtained and renewed; the defaults when left out. Its settings are read when fit starts: a change to them takes effect when fit restarts. The names follow every reload."`
	LLM           *LLM           `json:"llm,omitempty" doc:"The LLM feature's roles to run beside the gateway, on its engine: a hub, a node and a proxy, which share AI models among machines and serve them to agents. None when left out. What their web pages change is written back here."`
	Tunnel        *Tunnel        `json:"tunnel,omitempty" doc:"The tunnel's roles to run beside the gateway, on its engine: a hub, a node and a proxy, which reach services behind NAT through the hub. None when left out. What their web pages change is written back here."`
	WebRTC        *WebRTC        `json:"webrtc,omitempty" doc:"What fit runs for WebRTC beside the gateway, on its engine: a TURN server, the media port of the whip and whep handlers, and the relay of the webrtc_proxy handler. None when left out."`
	MediaAuth     []MediaAuth    `json:"media_auth,omitempty" doc:"Named policies of who may publish and play which streams, with tokens, users and keys for tokens fit signs: the handlers and roles that take media (whip, whep, webrtc_proxy) refer to one with their auth param. A handler without auth lets everyone in, as the route's middleware allow."`
	Streaming     *Streaming     `json:"streaming,omitempty" doc:"fit's streaming role, beside the gateway on its engine: one media hub where a stream is published once, over RTMP, RTSP, SRT or WHIP, and played over any of them, HTTP-FLV and HLS too, each listener and handler with its media_auth policy. None when left out."`
	MediaLibrary  []MediaLibrary `json:"media_library,omitempty" doc:"Named libraries of media files: directories scanned into a catalog of items, each a title with its renditions, audio, subtitles and poster, probed off fib's workers on a bounded file pool of the library's own, and read by the Admin API's /media/library. None when left out: no files are scanned or served."`
	Sync          *Sync          `json:"sync,omitempty" doc:"fit's sync role: pipelines that read records from a source (a database's changes, files, a queue) and write them to sinks, each with a checkpoint saved only once every sink has acknowledged the records it covers, kept in state_dir. None when left out: no connections out and no state on disk."`
	BitTorrent    *BitTorrent    `json:"bittorrent,omitempty" doc:"fit's BitTorrent roles, beside the gateway on its engine: a client that downloads and seeds torrents on one port for TCP and UDP, and a tracker. None when left out: no BitTorrent port and no state on disk."`
	Providers     []Provider     `json:"providers,omitempty" doc:"Sources of routes, upstreams, services and listeners other than this file and the Admin API, merged into the config: what this config writes wins over every provider, and a provider over those listed after it; a provider's element named as one before it is left out. The Admin API's /config/effective shows the result and where each part came from. Read when fit starts: a change takes effect when fit restarts."`
	Disabled      []string       `json:"disabled,omitempty" doc:"The roles to keep in this config but not run, by the path of their member: tunnel.hub, tunnel.node, tunnel.proxy, llm.hub, llm.node, llm.proxy, webrtc.turn, webrtc.media, webrtc.proxy, streaming, media_auth, media_library, sync, or bittorrent.client and bittorrent.tracker. A role listed here keeps all its settings and stops; removing it starts the role again. The workbench's role pages turn them off and on. A listener is turned off by its own disabled field."`

	// src is the document the config was loaded from, which keeps what
	// decoding it, and its modules' params, found deprecated.
	src *source
}

// RoleDisabled reports whether c keeps role id but does not run it.
func (c *Config) RoleDisabled(id string) bool {
	return c != nil && slices.Contains(c.Disabled, id)
}

// Metrics turns on the counting of requests. It has no settings yet.
type Metrics struct {
	At Value `json:"-" fit:"self"`
}

// The ACME directories of the CAs fit names, whose presets the workbench
// offers: Let's Encrypt's, its staging CA's for tests, and ZeroSSL's, which
// requires external account binding.
const (
	ACMEDirectoryLetsEncrypt        = "https://acme-v02.api.letsencrypt.org/directory"
	ACMEDirectoryLetsEncryptStaging = "https://acme-staging-v02.api.letsencrypt.org/directory"
	ACMEDirectoryZeroSSL            = "https://acme.zerossl.com/v2/DV90"
)

// The defaults of ACME.
const (
	DefaultACMEDirectory     = ACMEDirectoryLetsEncrypt
	DefaultACMEMaxConcurrent = 2
)

// The defaults of ACME's durations.
var (
	DefaultACMETimeout        = Duration(10 * time.Minute)
	DefaultACMERequestTimeout = Duration(30 * time.Second)
)

// ACME says where certificates are obtained, and where what is obtained is
// kept. Certificates are renewed once a third of their lifetime is left,
// give or take a little, so that instances sharing a storage do not all
// renew at once; a failure is tried again later and later, up to an hour
// apart.
type ACME struct {
	Directory              string                  `json:"directory,omitempty" fit:"common" default:"\"https://acme-v02.api.letsencrypt.org/directory\"" doc:"The URL of the CA's ACME directory: Let's Encrypt's when left out, or its staging CA, https://acme-staging-v02.api.letsencrypt.org/directory, for tests, or ZeroSSL's, https://acme.zerossl.com/v2/DV90, which needs external_account_binding. Another CA of one's own is any directory URL."`
	Email                  string                  `json:"email,omitempty" fit:"common" doc:"The address the CA may write to about the account's certificates; none when left out."`
	ExternalAccountBinding *ExternalAccountBinding `json:"external_account_binding,omitempty" doc:"How the CA knows the account is the person's own, for a CA that asks for it at registration, as ZeroSSL does: the key identifier and HMAC key its account page gives. Both, or neither; Let's Encrypt needs none."`
	CAFile                 string                  `json:"ca_file,omitempty" doc:"A PEM file of the certificates the directory's is checked against, in place of the system's roots, for a CA of one's own."`
	Storage                string                  `json:"storage,omitempty" fit:"common" doc:"The directory accounts, keys and certificates are kept in, which instances of fit may share. $XDG_DATA_HOME/fit, or ~/.local/share/fit, when left out."`
	SharedStorage          *SharedStorage          `json:"shared_storage,omitempty" doc:"Keep accounts, keys and certificates in Redis, etcd or Consul instead of a directory, for instances of fit on several hosts: one instance obtains a certificate, holding a lock there, and the others take it from there; each challenge's answer is kept there too, so that whichever instance the CA reaches answers it. Not with storage."`
	MaxConcurrent          int                     `json:"max_concurrent,omitempty" min:"0" default:"2" doc:"How many certificates are obtained at once; the rest wait their turn. 2 when left out or 0."`
	Timeout                Duration                `json:"timeout,omitempty" default:"\"10m\"" doc:"How long obtaining one certificate may take, challenges included, before it is given up and tried again later. 10m when left out."`
	RequestTimeout         Duration                `json:"request_timeout,omitempty" default:"\"30s\"" doc:"How long each request to the CA may take. 30s when left out."`
	OnDemand               *OnDemand               `json:"on_demand,omitempty" doc:"How certificates are obtained during handshakes, for listeners whose tls sets on_demand: whom to ask whether a name may have one, and how fast and how many."`
	Challenges             []string                `json:"challenges,omitempty" enum:"http-01,tls-alpn-01" default:"[\"http-01\",\"tls-alpn-01\"]" doc:"The challenges answered, in the order tried: http-01, which the CA checks on port 80 at the name, answered by any listener of fit's in the clear, and tls-alpn-01, which it checks on port 443, answered by the TLS listener that lists the name. A failed attempt is tried again with the next. Both, http-01 first, when left out."`

	At Value `json:"-" fit:"self"`
}

// ExternalAccountBinding is what a CA that requires one asks for when an
// account is registered, so that the account is the person's own and not
// one made in their name: the key identifier and HMAC key its account page
// gives, which fit signs the registration with. ZeroSSL requires one;
// Let's Encrypt does not.
type ExternalAccountBinding struct {
	KID     string `json:"kid" fit:"required" doc:"The key identifier the CA gives, as ZeroSSL's EAB KID."`
	HMACKey string `json:"hmac_key" fit:"required" doc:"The HMAC key the CA gives for kid, as ZeroSSL's EAB HMAC key, base64url as it is written; a secret, which fit decodes and signs the account's registration with."`

	At Value `json:"-" fit:"self"`
}

// Key returns the HMAC key decoded: base64url as the CAs write it, its
// padding left out or kept, and a standard base64 one accepted too, its
// whitespace ignored.
func (b *ExternalAccountBinding) Key() ([]byte, error) {
	s := strings.NewReplacer(" ", "", "\n", "", "\r", "", "\t", "").Replace(b.HMACKey)
	for _, enc := range []*base64.Encoding{base64.RawURLEncoding, base64.URLEncoding, base64.RawStdEncoding, base64.StdEncoding} {
		if key, err := enc.DecodeString(s); err == nil && len(key) > 0 {
			return key, nil
		}
	}
	return nil, fmt.Errorf("hmac_key is not base64url: %q", b.HMACKey)
}

// The defaults of OnDemand.
const (
	DefaultOnDemandRate     = 10
	DefaultOnDemandMaxNames = 1000
)

// The defaults of OnDemand's durations.
var (
	DefaultOnDemandInterval = Duration(time.Minute)
	DefaultOnDemandTimeout  = Duration(10 * time.Second)
	DefaultOnDemandIdle     = Duration(7 * 24 * time.Hour)
)

// OnDemand is how certificates are obtained during handshakes, for names no
// listener lists: only for names the ask URL allows, at most Rate every
// Interval, and MaxNames in all, each dropped once no handshake has asked for
// it for IdleTimeout. A handshake for such a name waits for its
// certificate, on fib's handshake pool and not on a worker, for at most
// Timeout; one that gives up leaves it being obtained for the next.
type OnDemand struct {
	Ask         string   `json:"ask" fit:"required" doc:"A URL fit asks, with the name in the query as domain=<name>, whether a name may have a certificate: an answer of 2xx allows it, and any other refuses it. Refusals are remembered for a minute. At most 8 asks are under way at once, and 5 a second on average, 20 at once, however they are answered; a handshake past them fails without asking."`
	Rate        int      `json:"rate,omitempty" min:"0" default:"10" doc:"How many certificates may be obtained every interval; a handshake past it fails. 10 when left out or 0."`
	Interval    Duration `json:"interval,omitempty" default:"\"1m\"" doc:"The interval rate counts over. 1m when left out."`
	MaxNames    int      `json:"max_names,omitempty" min:"0" default:"1000" doc:"How many names may have certificates obtained on demand, in all; past it, a handshake for another fails. 1000 when left out or 0."`
	Timeout     Duration `json:"timeout,omitempty" default:"\"10s\"" doc:"How long a handshake waits for its name's certificate, as long as fib's handshake timeout by default. 10s when left out."`
	IdleTimeout Duration `json:"idle_timeout,omitempty" default:"\"168h\"" doc:"How long a name taken on demand is kept, and renewed, with no handshake asking for it; then it is dropped and no longer counts against max_names, and its certificate stays in the storage for the next handshake that asks for it, which the ask URL must allow again. 168h, a week, when left out."`

	At Value `json:"-" fit:"self"`
}

// Limit, Every, Names, Wait and Idle return o's settings, their defaults when
// left out.
func (o *OnDemand) Limit() int {
	if o.Rate <= 0 {
		return DefaultOnDemandRate
	}
	return o.Rate
}

func (o *OnDemand) Every() time.Duration {
	if o.Interval <= 0 {
		return DefaultOnDemandInterval.Std()
	}
	return o.Interval.Std()
}

func (o *OnDemand) Names() int {
	if o.MaxNames <= 0 {
		return DefaultOnDemandMaxNames
	}
	return o.MaxNames
}

func (o *OnDemand) Wait() time.Duration {
	if o.Timeout <= 0 {
		return DefaultOnDemandTimeout.Std()
	}
	return o.Timeout.Std()
}

func (o *OnDemand) Idle() time.Duration {
	if o.IdleTimeout <= 0 {
		return DefaultOnDemandIdle.Std()
	}
	return o.IdleTimeout.Std()
}

// The challenges ACME answers.
const (
	ChallengeHTTP01    = "http-01"
	ChallengeTLSALPN01 = "tls-alpn-01"
)

// DefaultACMEChallenges are the challenges answered when acme names none.
var DefaultACMEChallenges = []string{ChallengeHTTP01, ChallengeTLSALPN01}

// ChallengeTypes returns the challenges a answers, in order.
func (a *ACME) ChallengeTypes() []string {
	if a == nil || len(a.Challenges) == 0 {
		return DefaultACMEChallenges
	}
	return a.Challenges
}

// DirectoryURL, Concurrency, OrderTimeout and HTTPTimeout return a's
// settings, their defaults when a is nil or they are left out.
func (a *ACME) DirectoryURL() string {
	if a == nil || a.Directory == "" {
		return DefaultACMEDirectory
	}
	return a.Directory
}

func (a *ACME) Concurrency() int {
	if a == nil || a.MaxConcurrent <= 0 {
		return DefaultACMEMaxConcurrent
	}
	return a.MaxConcurrent
}

func (a *ACME) OrderTimeout() time.Duration {
	if a == nil || a.Timeout <= 0 {
		return DefaultACMETimeout.Std()
	}
	return a.Timeout.Std()
}

func (a *ACME) HTTPTimeout() time.Duration {
	if a == nil || a.RequestTimeout <= 0 {
		return DefaultACMERequestTimeout.Std()
	}
	return a.RequestTimeout.Std()
}

// The defaults of Admin.
const (
	DefaultAdminAddress        = "127.0.0.1:2019"
	DefaultAdminHistory        = 10
	DefaultAdminMaxConfigBytes = 4 << 20
	DefaultAdminMaxConns       = 16
)

// AdminUnixPrefix starts an Admin address that is a Unix socket's path.
const AdminUnixPrefix = "unix/"

// Admin is where the Admin API listens, and who may use it.
type Admin struct {
	Address          string         `json:"address,omitempty" fit:"common" default:"\"127.0.0.1:2019\"" doc:"Where the Admin API listens: a host and port, or \"unix/\" and the path of a Unix socket, as in \"unix//run/fit/admin.sock\". A host that is not a loopback address or localhost needs token_file, cert_file and key_file, so that only holders of the token reach the API and the token never crosses a network in the clear. 127.0.0.1:2019 when left out."`
	MPTCP            bool           `json:"mptcp,omitempty" doc:"Listen the Admin API with Multipath TCP where the kernel offers it (Linux 5.6+, net.mptcp.enabled), falling back to plain TCP where it does not. Off by default; a Unix socket has no paths."`
	TokenFile        string         `json:"token_file,omitempty" fit:"common" doc:"A file holding a token that every request must carry, as \"Authorization: Bearer <token>\". The tokens issued on the console's Account pages are accepted beside it; while the API has one, every request must carry a token. No token is asked for when there is neither, on a loopback address."`
	CertFile         string         `json:"cert_file,omitempty" doc:"A PEM file with the Admin API's certificate, followed by any intermediates; with key_file, the API is served over TLS, 1.2 or later. The files are read again when they change, so that a renewed certificate is served without a restart. Not for a Unix socket."`
	KeyFile          string         `json:"key_file,omitempty" doc:"A PEM file with the certificate's private key."`
	ClientCAFile     string         `json:"client_ca_file,omitempty" doc:"A PEM file with the CAs that clients' certificates must chain to: with it, every client must present a valid certificate, besides the token, before it is heard. Needs cert_file and key_file; read again when it changes, as they are."`
	History          int            `json:"history,omitempty" min:"0" default:"10" doc:"How many of the configs applied, the running one included, are kept to be read back. 10 when left out or 0."`
	MaxConfigBytes   int64          `json:"max_config_bytes,omitempty" min:"0" default:"4194304" doc:"The largest config the Admin API takes; a larger one gets 413. 4 MiB when left out or 0."`
	MaxConns         int            `json:"max_conns,omitempty" min:"0" default:"16" doc:"The most connections the Admin API keeps open at once, a quarter of them kept for those that have made a request with the token (any request, without a token at all). When they are taken, a new connection closes the oldest of those that have not, of the client holding the most, and is closed as it is accepted only when every one has; one past a client's share, a quarter of them, is closed too, but for loopback clients. A connection that has not is closed 5s after it is accepted, whatever it is doing. 16 when left out or 0."`
	NodeID           string         `json:"node_id,omitempty" doc:"This fit's node ID, which the Admin API's GET /node answers and a manager of many fits knows it by: 1 to 64 letters, digits, '.', '_' and '-', starting with a letter or digit. Left out, fit makes one, a random UUID, once, and keeps it in the store, or without one in a file beside the config, as fit.node-id beside fit.json; set it where neither lasts, as in a container whose config is read-only."`
	DisableDashboard bool           `json:"disable_dashboard,omitempty" doc:"Do not serve the dashboard, the read-only web pages at /dashboard/ that show the routes, services, upstreams and their health, certificates and config versions from the Admin API's GET endpoints; served when left out or false."`
	Store            *Store         `json:"store,omitempty" doc:"Keep the config encrypted in a file of its own, the store, which is the base config fit runs from then on: every config applied is written to it, and what this file sets beside admin is only the store's first content, used when the store does not exist yet. Left out, the config lives in this file."`
	Console          *Console       `json:"console,omitempty" fit:"common" doc:"Serve the console, web pages behind a user name and password from which the whole config, admin aside, is read and changed; off when left out."`
	Assistant        *Assistant     `json:"assistant,omitempty" doc:"The workbench's assistant, a chat beside the console's pages that reads what fit does and drafts changes for a person to submit, calling the model APIs set here; off when left out, and then nothing is sent anywhere. Needs console. With a store, these settings are the first ones only: once the Settings page saves, the store's are used, keys included."`
	Cluster          *Cluster       `json:"cluster,omitempty" doc:"Manage other fits from this one, the manager: their addresses and credentials, added on the workbench's Cluster pages, are kept in the store, and each one's state is read every poll_interval. Off when left out, and then nothing is called. Needs store and console. See decision 033."`
	ClusterMember    *ClusterMember `json:"cluster_member,omitempty" doc:"Link this fit out to a manager of many fits, which then manages it through the link as it manages others over HTTP: for a fit behind NAT, or with no port open to the manager. The manager's Add by enrollment gives the line to paste here. Off when left out, and then nothing is dialed. Read when fit starts. See decision 033."`
	Tunnel           *AdminTunnel   `json:"tunnel,omitempty" doc:"An encrypted tunnel to the Admin API: a TLS listener that forwards to admin.address, so that the API itself stays on loopback while programs reach it over an encrypted port. It takes the API's token, checked before a request is forwarded. The workbench's API tokens page enables it, changes its address and certificate, and applies them at once, keeping the settings in the store; this block is what fit starts with, and what the page goes back to. Off when left out. See decision 041."`
	Access           *Access        `json:"access,omitempty" doc:"The client addresses the Admin API serves, deciding before the global access, which applies to the API too: a connection either refuses is closed as soon as it is accepted. Unlike the other admin settings it follows every config applied, without a restart. Set allow to \"127.0.0.1\" (and \"::1\") to keep local access whatever the global access says. A Unix socket's peers have no address and are never checked, and access is an error with one. Every address is served, unless the global access says otherwise, when left out."`

	At Value `json:"-" fit:"self"`
}

// Addr returns the address, its default when left out.
func (a *Admin) Addr() string {
	if a.Address == "" {
		return DefaultAdminAddress
	}
	return a.Address
}

// Network returns the network and address to listen on: "unix" and a path
// for an address with AdminUnixPrefix, and "tcp" and the address otherwise.
func (a *Admin) Network() (network, address string) {
	addr := a.Addr()
	if path, ok := strings.CutPrefix(addr, AdminUnixPrefix); ok {
		return "unix", path
	}
	return "tcp", addr
}

// Store is where the config is kept encrypted, and the password it is
// encrypted with: exactly one of Password, PasswordFile and PasswordEnv.
type Store struct {
	Path         string `json:"path" fit:"required" doc:"The store's file, made 0600 when it is written. fit stops at start if it exists and does not open with the password."`
	Password     string `json:"password,omitempty" doc:"The password the store is encrypted with. Written here, it protects a store copied away from this file, not one read beside it; password_file or password_env keep it out of the file."`
	PasswordFile string `json:"password_file,omitempty" doc:"A file holding the password, its surrounding spaces trimmed."`
	PasswordEnv  string `json:"password_env,omitempty" doc:"An environment variable holding the password."`

	At Value `json:"-" fit:"self"`
}

// The defaults of Console.
const (
	DefaultConsoleAddress         = "127.0.0.1:2020"
	DefaultConsoleSessionTimeout  = Duration(30 * time.Minute)
	DefaultConsoleSessionLifetime = Duration(12 * time.Hour)
	DefaultConsoleMaxSessions     = 64
	DefaultConsoleMaxConns        = 32
)

// Console is where the console listens, and who may log in to it.
type Console struct {
	Address         string        `json:"address,omitempty" fit:"common" default:"\"127.0.0.1:2020\"" doc:"The host and port the console listens on. A host that is not a loopback address needs cert_file and key_file, so that passwords never cross a network in the clear. 127.0.0.1:2020 when left out."`
	MPTCP           bool          `json:"mptcp,omitempty" doc:"Listen the console with Multipath TCP where the kernel offers it (Linux 5.6+, net.mptcp.enabled), falling back to plain TCP where it does not. Off by default."`
	CertFile        string        `json:"cert_file,omitempty" doc:"A PEM file with the console's certificate, followed by any intermediates; with key_file, the console is served over TLS."`
	KeyFile         string        `json:"key_file,omitempty" doc:"A PEM file with the certificate's private key."`
	Users           []ConsoleUser `json:"users" fit:"required" doc:"Who may log in: at least one user."`
	SessionTimeout  Duration      `json:"session_timeout,omitempty" default:"\"30m\"" doc:"How long a login lasts without a request. 30m when left out."`
	SessionLifetime Duration      `json:"session_lifetime,omitempty" default:"\"12h\"" doc:"How long a login lasts at most, however busy. 12h when left out."`
	MaxSessions     int           `json:"max_sessions,omitempty" min:"0" default:"64" doc:"The most logins kept at once; one more ends the oldest. 64 when left out or 0."`
	MaxConns        int           `json:"max_conns,omitempty" min:"0" default:"32" doc:"The most connections the console keeps open at once, a quarter of them kept for those with a login. When they are taken, a new connection closes the oldest of those without one, of the client holding the most, and is closed as it is accepted only when every one has a login; one past a client's share, a quarter of them, is closed too, but for loopback clients. 32 when left out or 0."`
	Access          *Access       `json:"access,omitempty" doc:"The client addresses the console serves, deciding before the global access, which applies to the console too: a connection either refuses is closed as soon as it is accepted. It follows every config applied, without a restart. Set allow to \"127.0.0.1\" (and \"::1\") to keep local access whatever the global access says. Every address is served, unless the global access says otherwise, when left out."`

	At Value `json:"-" fit:"self"`
}

// ConsoleUser is a user of the console.
type ConsoleUser struct {
	Username     string `json:"username" fit:"required" doc:"The user's name."`
	PasswordHash string `json:"password_hash" fit:"required" doc:"The bcrypt hash of the user's password, as fit hash-password makes it."`

	At Value `json:"-" fit:"self"`
}

// Addr returns the address, its default when left out.
func (c *Console) Addr() string {
	if c.Address == "" {
		return DefaultConsoleAddress
	}
	return c.Address
}

// Idle, Lifetime, Sessions and Conns return the limits, their defaults when
// left out.
func (c *Console) Idle() time.Duration {
	return time.Duration(orDefault(int64(c.SessionTimeout), int64(DefaultConsoleSessionTimeout)))
}
func (c *Console) Lifetime() time.Duration {
	return time.Duration(orDefault(int64(c.SessionLifetime), int64(DefaultConsoleSessionLifetime)))
}
func (c *Console) Sessions() int {
	return int(orDefault(int64(c.MaxSessions), DefaultConsoleMaxSessions))
}
func (c *Console) Conns() int { return int(orDefault(int64(c.MaxConns), DefaultConsoleMaxConns)) }

// HistoryLen, ConfigBytes and Conns return the limits, their defaults when
// left out.
// TLS says whether the Admin API is served over TLS: cert_file is set.
func (a *Admin) TLS() bool { return a.CertFile != "" }

func (a *Admin) HistoryLen() int    { return int(orDefault(int64(a.History), DefaultAdminHistory)) }
func (a *Admin) ConfigBytes() int64 { return orDefault(a.MaxConfigBytes, DefaultAdminMaxConfigBytes) }
func (a *Admin) Conns() int         { return int(orDefault(int64(a.MaxConns), DefaultAdminMaxConns)) }

// DefaultMaxPendingBytes is max_pending_bytes when it is left out: half the
// memory.
var DefaultMaxPendingBytes = MemoryPercent(50)

// The defaults of Limits.
const (
	DefaultWriteStallTimeout = Duration(30 * time.Second)
	// FallbackMaxPendingBytes is max_pending_bytes when it is a share of
	// memory and the memory cannot be read.
	FallbackMaxPendingBytes = 256 << 20
	DefaultMaxHeaderBytes   = 1 << 20
	DefaultMaxBodyBytes     = 16 << 20
	// DefaultMaxStreamedBodyBytes is max_streamed_body_bytes when it and
	// max_body_bytes are left out: a body that streams is not held, so its
	// bound is on what a client may send through, not on memory.
	DefaultMaxStreamedBodyBytes = 1 << 30
	DefaultMaxConns             = 100000
	// DefaultMaxWriteQueueBytes is max_write_queue_bytes when it is left out:
	// above what a normal fit response queues, and enough of a backstop for a
	// peer that stops reading.
	DefaultMaxWriteQueueBytes = 32 << 20
)

// Limits bound what clients can make fit hold for them.
type Limits struct {
	MaxPendingBytes Memory `json:"max_pending_bytes,omitempty" default:"\"50%\"" doc:"How many bytes of responses may wait, across every connection, for clients to take them, the backpressure on them all; past it, every connection stops reading until some go. A number of bytes, or a share of the memory fit may use, such as \"25%\": the machine's, or the container's memory limit where that is lower. Takes effect at start, not on a reload. \"50%\" when left out or 0; 256 MiB where the memory cannot be read."`
	MaxHeaderBytes  int    `json:"max_header_bytes,omitempty" min:"0" default:"1048576" doc:"The largest request header a listener takes; a larger one gets 431. 1 MiB when left out or 0."`
	MaxConns        int    `json:"max_conns,omitempty" min:"0" default:"100000" doc:"The most client connections the listeners keep open at once, across all of them; one past it is closed as soon as it is accepted. Takes effect at start, not on a reload. 100000 when left out or 0."`
	MaxBodyBytes    int64  `json:"max_body_bytes,omitempty" fit:"common" min:"0" default:"16777216" doc:"The largest request body a listener holds whole before its handler runs, decoded; a larger one gets 413. A body past 64 KiB streams to its handler instead and is bounded by max_streamed_body_bytes. 16 MiB when left out or 0."`
	// MaxStreamedBodyBytes bounds a body that streams through, which fit
	// does not hold; see fib's Config.MaxStreamedBodyBytes. Left out, it
	// keeps a config written before it had its own field as it was.
	MaxStreamedBodyBytes int64 `json:"max_streamed_body_bytes,omitempty" fit:"common" min:"0" default:"1073741824" doc:"The largest request body a listener lets stream through to its handler, as a proxied upload does; one whose Content-Length is larger gets 413, and one without a length is ended, its connection or stream with it, once it grows past this. A route's body_limit bounds it further. When left out or 0: max_body_bytes, if that is written, else 1 GiB."`
	// MaxChunks bounds the number of chunks in an HTTP/1 chunked request
	// body, separately from the decoded body size; see fib's
	// Config.MaxChunks. It does not apply to Content-Length bodies or
	// HTTP/2 and HTTP/3, which have no chunks.
	MaxChunks int `json:"max_chunks,omitempty" min:"0" doc:"The most chunks an HTTP/1 chunked request body may carry. A request with more is answered 413 when its body is held whole, and its streamed body ends with ErrBodyTooLarge. 0, no limit, when left out."`
	// MaxHTTP2Streams bounds the HTTP/2 streams one connection may have
	// open; see fib's Config.MaxConcurrentStreams. Zero means fib's default.
	MaxHTTP2Streams int `json:"max_http2_streams,omitempty" min:"0" doc:"The most HTTP/2 streams one connection may have open at once. 0 means 250, fib's default. HTTP/3 has its own limits."`
	// HTTP2StreamResetBurst and HTTP2StreamResetRate bound the HTTP/2
	// streams a client may reset, or have the server reset for its stream
	// error, before the connection ends; see fib's Config.StreamResetBurst
	// and StreamResetRate.
	HTTP2StreamResetBurst int `json:"http2_stream_reset_burst,omitempty" doc:"How many HTTP/2 streams a client may reset, or have the server reset for a stream error, in a burst before the connection ends with GOAWAY. 0 means fib's default of 1000; below zero, no limit."`
	HTTP2StreamResetRate  int `json:"http2_stream_reset_rate,omitempty" doc:"How many HTTP/2 resets the burst token bucket refills a second. 0 means fib's default of 100; below zero, no limit."`
	// MaxWriteQueueBytes caps the bytes one connection may have queued for its
	// client before fit closes it; see fib's Config.MaxWriteQueueBytes. It is
	// a backstop for a peer that stops reading, above what the response paths
	// queue, not a target.
	MaxWriteQueueBytes int64 `json:"max_write_queue_bytes,omitempty" min:"0" default:"33554432" doc:"The bytes one connection may have queued for its client before fit closes it, the bound on a peer that stops reading. 32 MiB when left out or 0. Takes effect at start, not on a reload."`

	WriteStallTimeout Duration `json:"write_stall_timeout,omitempty" default:"\"30s\"" doc:"How long a response may wait for its client to take what it was sent, each time it waits, before the client loses it: its HTTP/1 connection closed, its HTTP/2 or HTTP/3 stream reset. A client that keeps reading, however slowly, is not cut off, and nor is a response that has nothing to send. 30s when left out."`

	At Value `json:"-" fit:"self"`
}

// PendingBytes, HeaderBytes and BodyBytes return the limits, their defaults
// when left out.
func (l Limits) PendingBytes() int64 {
	m := l.MaxPendingBytes
	if m == 0 {
		m = DefaultMaxPendingBytes
	}
	return m.Bytes(FallbackMaxPendingBytes)
}
func (l Limits) HeaderBytes() int {
	return int(orDefault(int64(l.MaxHeaderBytes), DefaultMaxHeaderBytes))
}
func (l Limits) BodyBytes() int64 { return orDefault(l.MaxBodyBytes, DefaultMaxBodyBytes) }

// StreamedBodyBytes returns the bound on a body that streams: its own
// field, else max_body_bytes where that is written, which bounded streamed
// bodies too before they had their own field, else its default.
func (l Limits) StreamedBodyBytes() int64 {
	if l.MaxStreamedBodyBytes > 0 {
		return l.MaxStreamedBodyBytes
	}
	return orDefault(l.MaxBodyBytes, DefaultMaxStreamedBodyBytes)
}

// Conns returns the connection limit, its default when left out.
func (l Limits) Conns() int { return int(orDefault(int64(l.MaxConns), DefaultMaxConns)) }

// QueueBytes returns the per-connection send-queue limit, its default when
// left out.
func (l Limits) QueueBytes() int64 {
	return orDefault(l.MaxWriteQueueBytes, DefaultMaxWriteQueueBytes)
}

func orDefault(v, def int64) int64 {
	if v <= 0 {
		return def
	}
	return v
}

// WriteStall returns the write stall timeout, its default when left out.
func (l Limits) WriteStall() time.Duration {
	if l.WriteStallTimeout == 0 {
		return DefaultWriteStallTimeout.Std()
	}
	return l.WriteStallTimeout.Std()
}

// AccessLog says where access log lines go. Lines are buffered and written
// by a goroutine of their own, so that a slow disk never holds up a request:
// lines past the buffer's limit are dropped and counted.
type AccessLog struct {
	Output        string   `json:"output,omitempty" default:"\"stdout\"" doc:"\"stdout\", \"stderr\", or the path of a file lines are appended to; \"stdout\" when left out."`
	FlushInterval Duration `json:"flush_interval,omitempty" default:"\"1s\"" doc:"How long a line may wait in the buffer before it is written; 1s when left out."`
	BufferBytes   int      `json:"buffer_bytes,omitempty" min:"0" default:"4194304" doc:"How many bytes of lines may wait to be written; lines past it are dropped. 4 MiB when left out."`
	Level         string   `json:"level,omitempty" enum:"info,warn,error" default:"\"info\"" doc:"The least level of the requests written: a response with a status below 400 is info, a 4xx warn and a 5xx error, so warn writes the requests answered with 4xx and 5xx, and error those answered with 5xx. Every request when left out. A change takes effect on reload."`
	Format        string   `json:"format,omitempty" enum:"json,text,line" default:"\"json\"" doc:"How a request's line is written, with the same fields whichever: json, a JSON object; text, time, level, msg and the fields as key=value (logfmt); or line, the time and level, then the fields as key=value, as fit's own log writes lines. A request's level is its status's, as level says. json when left out. A change takes a restart."`
	TimeZone      string   `json:"time_zone,omitempty" doc:"The zone a line's time is written in, and the zone a file's interval is rotated at: local (the default), utc, or an IANA zone name such as Asia/Shanghai. json and text wrote UTC and line local before this setting; now every format writes this zone, local when left out, and 24h turns at local midnight. A change takes effect on reload."`
	Rotate        *Rotate  `json:"rotate,omitempty" doc:"Rotate the file output names, and remove old rotated files: the size and interval a file is rotated at, and the age, count and total size past which rotated files are removed. None when left out: the file grows without bound, as before."`

	At Value `json:"-" fit:"self"`
}

// TimeZoneLocation returns the zone every line's time and every file's
// interval uses: time_zone, or the local zone when left out.
func (l *AccessLog) TimeZoneLocation() (*time.Location, error) {
	if l == nil {
		return time.Local, nil
	}
	return LoadTimeZone(l.TimeZone)
}

// TimeZoneName returns the name of the zone the access log writes its times
// in, for the workbench: local when left out.
func (l *AccessLog) TimeZoneName() string {
	if l == nil {
		return TimeZoneLocal
	}
	return TimeZoneName(l.TimeZone)
}

// MinStatus returns the least status of the responses whose requests the
// access log writes, by its level.
func (l *AccessLog) MinStatus() int {
	switch l.Level {
	case LevelWarn:
		return 400
	case LevelError:
		return 500
	}
	return 0
}

// Service proxies the connections of tcp listeners, and the sessions of udp
// listeners, to an upstream.
type Service struct {
	Name          string   `json:"name" fit:"required" doc:"A name unique among the services."`
	Listeners     []string `json:"listeners" fit:"required" doc:"The names of the listeners whose connections the service takes: those that serve tcp, alone or beside other protocols, and udp listeners, each one service's. A udp listener's session is a client's address: the datagrams it sends go to one upstream address, from a socket of the session's own, and what comes back to that socket goes to the client."`
	Upstream      string   `json:"upstream" fit:"required" doc:"The name of the upstream connections go to: one of its addresses, picked by its load_balancing (ip_hash by the client's address; header, cookie and URI hashes, which a connection has none of, in turn), out of rotation for its max_fails and health checks as for HTTP, dialed within its connect_timeout. A connect that fails is tried on the next address picked, up to three addresses. Its protocol and HTTP settings are not used."`
	IdleTimeout   Duration `json:"idle_timeout,omitempty" doc:"How long a connection or a udp session may carry nothing either way before both sides are closed; 10m for a connection and 1m for a udp session when left out."`
	MaxConns      int      `json:"max_conns,omitempty" min:"0" default:"10000" doc:"The most connections and udp sessions the service proxies at once; a connection past it is closed as soon as it is accepted, and the datagrams of a session past it are dropped. 10000 when left out or 0."`
	ServerNames   []string `json:"server_names,omitempty" doc:"The server names (SNI) of the TLS connections the service takes from its tcp listeners, which it proxies as they are, without terminating their TLS; \"*.example.com\" takes the names one label below example.com. A tcp listener may then be listed by several services: a connection goes to the one whose names hold the name its ClientHello asks for, or else to the listener's service without server_names, if it has one, as one that is not TLS or asks for no name does; otherwise it is closed. The ClientHello must come within 10s."`
	Access        *Access  `json:"access,omitempty" doc:"The client addresses the service takes, deciding before its listener's access and the global one: a connection it refuses is closed, once its PROXY header and ClientHello are read when the listener needs them, and the datagrams of a udp session it refuses are dropped."`
	ProxyProtocol string   `json:"proxy_protocol,omitempty" enum:"v1,v2" doc:"Send each upstream connection a PROXY protocol header of this version (v1, text, or v2, binary) first, naming the client's address and the one it connected to. For tcp listeners."`

	At Value `json:"-" fit:"self"`
}

// The PROXY protocol versions a service can send.
const (
	ProxyProtocolV1 = "v1"
	ProxyProtocolV2 = "v2"
)

// The defaults Service's fields stand for when left out.
const (
	DefaultServiceIdleTimeout    = Duration(10 * time.Minute)
	DefaultServiceUDPIdleTimeout = Duration(time.Minute)
	DefaultServiceMaxConns       = 10000
)

// Idle returns the service's idle timeout for a connection, or its default.
func (s *Service) Idle() time.Duration {
	if s.IdleTimeout <= 0 {
		return DefaultServiceIdleTimeout.Std()
	}
	return s.IdleTimeout.Std()
}

// UDPIdle returns the service's idle timeout for a udp session, or its
// default.
func (s *Service) UDPIdle() time.Duration {
	if s.IdleTimeout <= 0 {
		return DefaultServiceUDPIdleTimeout.Std()
	}
	return s.IdleTimeout.Std()
}

// Conns returns the service's connection limit, or its default.
func (s *Service) Conns() int { return int(orDefault(int64(s.MaxConns), DefaultServiceMaxConns)) }

// Protocols a listener can serve.
const (
	ProtocolHTTP1 = "http/1.1"
	ProtocolH2C   = "h2c"
	ProtocolH2    = "h2"
	ProtocolH3    = "h3"
	// ProtocolTCP is raw TCP, which a service proxies to its upstream as
	// it is. A listener that serves it beside HTTP or SOCKS tells them
	// apart by what a client sends first.
	ProtocolTCP = "tcp"
	// ProtocolUDP is UDP, whose datagrams a service proxies to its upstream
	// as they are; a listener that serves it serves nothing else.
	ProtocolUDP = "udp"
	// ProtocolSOCKS is SOCKS5, SOCKS4 and SOCKS4a: a forward proxy, which
	// connects its clients where they ask, as the listener's socks allows.
	ProtocolSOCKS = "socks"
)

// ServesHTTP reports whether a listener of protocols serves HTTP: one that
// names none serves the default protocols.
func ServesHTTP(protocols []string) bool {
	return len(protocols) == 0 || slices.ContainsFunc(protocols, func(p string) bool {
		return p == ProtocolHTTP1 || p == ProtocolH2C || p == ProtocolH2 || p == ProtocolH3
	})
}

// Sniffs reports whether a listener of protocols serves more than one kind
// of them on its TCP port, HTTP, raw TCP and SOCKS, which it tells apart by
// what each client sends first.
func Sniffs(protocols []string) bool {
	kinds := 0
	if slices.ContainsFunc(protocols, func(p string) bool { return p == ProtocolHTTP1 || p == ProtocolH2C || p == ProtocolH2 }) {
		kinds++
	}
	if slices.Contains(protocols, ProtocolTCP) {
		kinds++
	}
	if slices.Contains(protocols, ProtocolSOCKS) {
		kinds++
	}
	return kinds > 1
}

// DefaultProtocols are what a listener that names none serves, and
// DefaultTLSProtocols what one with TLS does.
var (
	DefaultProtocols    = []string{ProtocolHTTP1}
	DefaultTLSProtocols = []string{ProtocolHTTP1, ProtocolH2}
)

// Listener is an address fit listens on.
type Listener struct {
	Name          string         `json:"name" fit:"required" doc:"A name unique among the listeners, by which routes refer to this one."`
	Address       string         `json:"address" fit:"required" doc:"The host and port to listen on, as in \":8080\" or \"127.0.0.1:8080\"."`
	Disabled      bool           `json:"disabled,omitempty" doc:"Keep the listener, its routes and its services, but do not listen on its address: the port is closed until disabled is removed. The workbench's Listeners page turns it off and on."`
	Protocols     []string       `json:"protocols,omitempty" enum:"http/1.1,h2c,h2,h3,tcp,udp,socks" doc:"The protocols served: http/1.1, h2c (HTTP/2 in the clear) and, with tls, h2 (HTTP/2 over TLS, chosen through ALPN) and h3 (HTTP/3 over QUIC, on the same port in UDP, announced to HTTP/1 and HTTP/2 clients with Alt-Svc); tcp, raw TCP, whose connections the services that list the listener proxy to their upstreams; socks, a SOCKS5 and SOCKS4 forward proxy, as socks says; or udp alone, whose datagrams a service proxies. A listener that serves more than one of HTTP, tcp and socks tells them apart on its port by what a client sends first: a TLS ClientHello goes to the service whose server_names hold its name, or else, with tls, is served HTTPS, or else goes to the service without server_names; a SOCKS greeting to socks; an HTTP request, in the clear, to HTTP; and whatever else to the service without server_names, or it is closed. A client that waits for the server to speak first is closed after 10s: such a protocol needs a listener of its own. http/1.1 alone when left out, or http/1.1 and h2 with tls."`
	MPTCP         bool           `json:"mptcp,omitempty" doc:"Listen the listener's TCP connections with Multipath TCP where the kernel offers it (Linux 5.6+, net.mptcp.enabled), falling back to plain TCP where it does not; a client without Multipath TCP falls back too. Off by default: a listener is plain TCP. udp listeners and HTTP/3 take none."`
	TLS           *TLS           `json:"tls,omitempty" doc:"Serve TLS, with these certificates: the listener's HTTP is HTTPS."`
	SOCKS         *ForwardProxy  `json:"socks,omitempty" doc:"Who may use the listener's socks, and where it connects them: needed with socks. It serves CONNECT, without authentication, and refuses BIND and UDP ASSOCIATE."`
	Access        *Access        `json:"access,omitempty" doc:"The client addresses the listener serves, deciding before the global access: a connection it refuses is closed as soon as it is accepted, or, for HTTP/3 and udp, its datagrams dropped, unless a route or service of the listener sets an access of its own, which then decides first, for its requests or connections. With proxy_protocol the address is the one the header names."`
	ProxyProtocol *ProxyProtocol `json:"proxy_protocol,omitempty" doc:"Take a PROXY protocol header, of version 1 or 2, at the start of each connection from a trusted address, and serve the connection as from the client it names. For listeners of tcp and of HTTP over TCP; with tls the header comes before TLS. HTTP/3 takes none."`

	At Value `json:"-" fit:"self"`
}

// ForwardProxy is who may use a forward proxy, SOCKS or HTTP CONNECT, and
// where it may connect them to.
type ForwardProxy struct {
	Clients        []string `json:"clients" fit:"required" doc:"The addresses and CIDR ranges of the clients that may use the proxy, as \"10.0.0.0/8\"; others are refused."`
	Allow          []string `json:"allow,omitempty" doc:"The destinations the proxy connects to: host names, \"*.example.com\" for every name below example.com, IP addresses and CIDR ranges, which also hold the address a host name resolves to. Every destination deny does not hold when left out, but for loopback, link-local (169.254.169.254, the metadata service of most clouds, among them), unspecified and multicast addresses and the host's own, which are refused unless a range here lies inside theirs, as \"127.0.0.0/8\" does and \"0.0.0.0/0\" does not, or, for the host's own, names that address alone."`
	Deny           []string `json:"deny,omitempty" doc:"Destinations refused, written as in allow, whatever allow holds: a host name that resolves to an address deny holds is refused once it is connected, before anything is sent."`
	Ports          []int    `json:"ports,omitempty" doc:"The destination ports allowed; any when left out."`
	ConnectTimeout Duration `json:"connect_timeout,omitempty" default:"\"10s\"" doc:"How long resolving and connecting to a destination may take. 10s when left out."`
	IdleTimeout    Duration `json:"idle_timeout,omitempty" default:"\"5m\"" doc:"How long a proxied connection may carry nothing either way before both sides are closed. 5m when left out."`

	At Value `json:"-" fit:"self"`
}

// The defaults ForwardProxy's fields stand for when left out.
const (
	DefaultForwardConnectTimeout = Duration(10 * time.Second)
	DefaultForwardIdleTimeout    = Duration(5 * time.Minute)
)

// Connect returns the proxy's connect timeout, or its default.
func (f *ForwardProxy) Connect() time.Duration {
	return time.Duration(orDefault(int64(f.ConnectTimeout), int64(DefaultForwardConnectTimeout)))
}

// Idle returns the proxy's idle timeout, or its default.
func (f *ForwardProxy) Idle() time.Duration {
	return time.Duration(orDefault(int64(f.IdleTimeout), int64(DefaultForwardIdleTimeout)))
}

// Access is an allow list (whitelist) and a deny list (blacklist) of client
// addresses, set for the whole config or for one listener, route, service
// or role. Of the lists that apply, the most specific decides: an address
// its deny holds is refused, one its allow holds served, and, when its allow
// has entries, any other address refused; otherwise it has no say and the
// next one, out to the global access, decides. An address none has a say on
// is served.
type Access struct {
	Allow      []string `json:"allow,omitempty" doc:"IP addresses and CIDR prefixes served, as \"10.0.0.0/8\" or \"2001:db8::/32\": with any entry here or in allow_files, every address neither holds is refused, unless deny refuses it first."`
	Deny       []string `json:"deny,omitempty" doc:"IP addresses and CIDR prefixes refused, whatever allow holds."`
	AllowFiles []string `json:"allow_files,omitempty" doc:"Files of more allow entries, one on each line, each line told apart by its content: an address or prefix, with what follows # or ; left out, as the lists published for firewalls are written; a range, first-last; an eMule ipfilter.dat line, first - last , level , name, where a level above 127 is not listed; or a PeerGuardian .p2p line, name:first-last. IPv4 addresses of ranges may have leading zeros. Blank lines and lines that begin with #, ; or // are left out; any other line is an error. Read when the config is applied, and applied again when one changes; each at most 64 MiB."`
	DenyFiles  []string `json:"deny_files,omitempty" doc:"Files of more deny entries, written as allow_files."`

	At Value `json:"-" fit:"self"`
}

// Files returns a's allow_files and deny_files, for a role to have them
// watched (app.Info.CertFiles); nil for a nil a.
func (a *Access) Files() []string {
	if a == nil {
		return nil
	}
	return append(append([]string(nil), a.AllowFiles...), a.DenyFiles...)
}

// ProxyProtocol is what a listener takes PROXY protocol headers from.
type ProxyProtocol struct {
	Trusted []string `json:"trusted" fit:"required" doc:"The addresses and CIDR ranges of the proxies that send the header, as \"10.0.0.0/8\": a connection from one of them must begin with a header, within 10s, or it is closed, and one from elsewhere is served as it is, with no header."`

	At Value `json:"-" fit:"self"`
}

// networks are the transports the listener takes its address in: "tcp",
// "udp" or both.
func (l *Listener) networks() []string {
	var tcp, udp bool
	for _, p := range l.Protocols {
		switch p {
		case ProtocolUDP, ProtocolH3:
			udp = true
		default:
			tcp = true
		}
	}
	switch {
	case udp && tcp:
		return []string{"tcp", "udp"}
	case udp:
		return []string{"udp"}
	}
	return []string{"tcp"}
}

// TLS is a listener's TLS: the certificates it serves, chosen by the name the
// client asks for (SNI), from files or obtained with ACME. It allows TLS 1.2
// and, unless max_version caps it, 1.3, and only AEAD cipher suites with
// forward secrecy for 1.2.
type TLS struct {
	Certificates []Certificate `json:"certificates,omitempty" doc:"Certificates from files. A client is given the first whose names match the one it asks for, or the first of all when none does or it asks for none."`
	ACME         []string      `json:"acme,omitempty" doc:"Host names to obtain certificates for with ACME, as the top-level acme says, through its challenges: the CA must reach fit at each name on port 80, where any listener of fit's in the clear answers HTTP-01, or on port 443, where this listener answers TLS-ALPN-01. A client asking for one of these names is given its certificate once there is one; until then, and for other names, the certificates from files."`
	OnDemand     bool          `json:"on_demand,omitempty" doc:"Obtain a certificate during the handshake for a name a client asks for that neither the files nor acme have, as the top-level acme.on_demand allows; needs it."`
	ClientAuth   *ClientAuth   `json:"client_auth,omitempty" doc:"Ask clients for certificates and verify them (mutual TLS)."`
	// KernelTLSOffload is a pointer so that a listener that leaves it out
	// follows engine.kernel_tls_offload.
	KernelTLSOffload *bool  `json:"kernel_tls_offload,omitempty" doc:"Hand the encryption of what this listener's connections send to the kernel's TLS right after their handshakes (true) or only when one sends a large file (false), whatever engine.kernel_tls_offload says; as engine.kernel_tls_offload when left out. For a machine whose network card encrypts TLS, where a listener of large files gains from it and one of small API responses may not. The card takes TLS 1.2 connections only (see max_version); the kernel encrypts TLS 1.3 ones itself. A reload that changes it binds the listener anew."`
	MaxVersion       string `json:"max_version,omitempty" enum:"1.2,1.3" doc:"The newest TLS version this listener's connections may use: 1.2 or 1.3; 1.3 when left out. Network cards that encrypt TLS (kernel_tls_offload) take TLS 1.2 connections only, Linux's offload having none for 1.3, so a listener meant for such a card sets 1.2; under 1.3 the kernel encrypts instead, at the CPU's cost. TLS 1.2 takes a round trip more to connect than 1.3. HTTP/3, which needs TLS 1.3, keeps it. A reload that changes it binds the listener anew."`

	At Value `json:"-" fit:"self"`
}

// Client authentication modes.
const (
	ClientAuthRequire       = "require"
	ClientAuthVerifyIfGiven = "verify_if_given"
)

// ClientAuth is how a TLS listener authenticates its clients by their
// certificates.
type ClientAuth struct {
	CAFiles []string `json:"ca_files" fit:"required" doc:"PEM files of the certificate authorities a client's certificate must chain to. They are watched as certificate files are: a change loads the config again."`
	Mode    string   `json:"mode,omitempty" enum:"require,verify_if_given" default:"\"require\"" doc:"require: a client without a valid certificate is refused in the handshake; verify_if_given: a client may send none, and a route that needs one says so with the client_cert middleware, but one it sends must be valid. require when left out. A listener that requires certificates cannot answer ACME's TLS-ALPN-01 challenge, whose CA sends none."`

	At Value `json:"-" fit:"self"`
}

// Certificate is a certificate and its key, from PEM files.
type Certificate struct {
	CertFile string `json:"cert_file" fit:"required" doc:"A PEM file with the certificate, followed by any intermediates."`
	KeyFile  string `json:"key_file" fit:"required" doc:"A PEM file with the certificate's private key."`
	Disabled bool   `json:"disabled,omitempty" doc:"Keep the certificate and its files in the config but do not serve it: a client is never given it, and the names it had are served by another certificate, ACME or on-demand TLS. The workbench's certificates page turns it off and on. A listener whose certificates are all disabled needs acme or on_demand."`

	At Value `json:"-" fit:"self"`
}

// HasCertificates reports whether t has a certificate to serve: one that is not disabled.
// HasCertificates 报告 t 是否有可提供的证书，即未被停用的证书。
func (t *TLS) HasCertificates() bool {
	if t == nil {
		return false
	}
	for i := range t.Certificates {
		if !t.Certificates[i].Disabled {
			return true
		}
	}
	return false
}

// Route matches requests and says what handles them: its middleware in
// order, then its handler.
type Route struct {
	Name       string      `json:"name,omitempty" doc:"A name unique among the routes, for logs and metrics."`
	Listeners  []string    `json:"listeners,omitempty" doc:"The names of the listeners the route serves; every listener when left out."`
	Priority   int         `json:"priority,omitempty" doc:"Routes with a higher priority are picked first; among equal ones, the most specific host, then path, then the one with the most other matchers set (method, header, query, remote_ip, path_regexp, expr), then the one written first."`
	Match      *Match      `json:"match,omitempty" doc:"What a request must match; every request when left out."`
	Access     *Access     `json:"access,omitempty" doc:"The client addresses the route serves, deciding before its listener's access and the global one: a request it refuses is answered 403. The address is the connection's, or the one its PROXY header names, not X-Forwarded-For's."`
	Middleware []ModuleRef `json:"middleware,omitempty" module:"http.middleware" doc:"Middleware a request passes through, in order, before the handler."`
	Handler    ModuleRef   `json:"handler" fit:"required" module:"http.handlers" doc:"What answers the request."`

	At Value `json:"-" fit:"self"`
}

// Match is what a request must match for a route to take it. Each field
// that is set must match; within a field, any one entry may.
type Match struct {
	Host       []string            `json:"host,omitempty" doc:"Host names, exact, or with a leading \"*.\" wildcard, which stands for one label, or a leading \"**.\" wildcard, which stands for one label or more, as the Gateway API's wildcards do."`
	Path       []string            `json:"path,omitempty" doc:"Paths, exact or ending in \"*\" to match a prefix."`
	PathRegexp []string            `json:"path_regexp,omitempty" doc:"Regular expressions in Go's syntax, matched against the path anywhere in it unless anchored with ^ and $."`
	Method     []string            `json:"method,omitempty" doc:"Methods, as in \"GET\"; compared as written, since methods are case-sensitive."`
	Header     map[string][]string `json:"header,omitempty" doc:"Headers the request must have, each with one of the values listed as the value of one of its fields, or with any value when none are listed. Names ignore case; values do not."`
	Query      map[string][]string `json:"query,omitempty" doc:"Query parameters the request must have, each with one of the values listed, or with any value when none are listed; compared once unescaped."`
	RemoteIP   []string            `json:"remote_ip,omitempty" doc:"IP addresses and CIDR prefixes, as in \"10.0.0.0/8\", the client's address must be in: the address of the connection, not of X-Forwarded-For."`
	Expr       string              `json:"expr,omitempty" doc:"An expression the request must match, combining matchers with &&, ||, ! and parentheses, as in Host(\"a.example\") && (PathPrefix(\"/api/\") || Method(\"POST\")). Its matchers are Host, Path, PathPrefix, PathRegexp, Method, Header(name, value...), Query(key, value...) and RemoteIP, whose arguments are strings quoted as in Go. It counts as one matcher in the order of routes, and its hosts and paths do not make a route more specific: give it a priority."`

	At Value `json:"-" fit:"self"`
}

// Host is a host name fit serves beyond those its routes match: a name
// HTTPS by default obtains a certificate for, the listeners it belongs to,
// and a note on what it is for. It serves no requests of its own; the
// console's Host page lists it with the names the routes, listeners and
// services already serve.
type Host struct {
	Name      string   `json:"name" fit:"required" doc:"The host name, exact, or with a leading \"*.\" wildcard, which stands for one label, or a leading \"**.\" wildcard, which stands for one label or more, as a route's match.host is written. Names are compared ignoring case, so a name is listed once."`
	Listeners []string `json:"listeners,omitempty" doc:"The names of the listeners the host belongs to: HTTPS by default obtains its certificate for those listeners, and a listener must exist, written or made by HTTPS by default. Every listener when left out."`
	Note      string   `json:"note,omitempty" doc:"What the host is for, in free text: shown in the console, and used for nothing else."`

	At Value `json:"-" fit:"self"`
}

// Upstream is a set of servers requests can be proxied to, and how the
// connections to them are kept.
type Upstream struct {
	Name           string        `json:"name" fit:"required" doc:"A name unique among the upstreams, by which handlers refer to this one."`
	Addresses      []string      `json:"addresses" fit:"required" doc:"The addresses of the upstream's servers, each a host and a port, as in \"10.0.0.1:8080\" or \"backend:80\"."`
	Weights        []int         `json:"weights,omitempty" min:"1" max:"1000" doc:"Each address's weight, in the order of addresses: its share of requests under weighted_round_robin, and how many requests it takes to be as busy as an address of weight 1 under least_conn. 1 each when left out."`
	LoadBalancing  string        `json:"load_balancing,omitempty" fit:"common" enum:"round_robin,weighted_round_robin,least_conn,random,p2c,ip_hash,uri_hash,header_hash,cookie_hash" doc:"How requests are spread over the addresses: round_robin, in turn; weighted_round_robin, in turn by weight (smoothly, as nginx does); least_conn, to the address with the fewest requests under way for its weight; random, at random by weight; p2c, to the less busy for its weight of two addresses chosen at random; ip_hash, uri_hash, header_hash and cookie_hash, by a consistent hash of the client's IP address, the request's path and query, the header hash_key names or the cookie it names, so that the same key goes to the same address while it is up, and adding or removing an address moves only the keys that went to it or will. A request without the header or cookie goes in turn. round_robin when left out, or weighted_round_robin when weights are given."`
	HashKey        string        `json:"hash_key,omitempty" doc:"With header_hash, the header, and with cookie_hash, the cookie, whose value requests are hashed by."`
	StickyCookie   *StickyCookie `json:"sticky_cookie,omitempty" doc:"Keep each client on one address with a cookie: a request whose cookie names an address that is up goes there, and any other gets the cookie for the address it went to. No cookie when left out."`
	MaxConns       int           `json:"max_conns,omitempty" min:"0" default:"10000" doc:"The most connections open, or being opened, to one address; a request past it waits for one to be free. 10000 when left out or 0: large enough that high concurrency against a slow upstream does not reach it, and still a bound."`
	MaxPending     int           `json:"max_pending,omitempty" min:"0" default:"50000" doc:"How many requests may wait for a connection to one address once its max_conns are busy; one past it is answered 503 at once. 50000 when left out or 0."`
	MaxIdleConns   *int          `json:"max_idle_conns,omitempty" min:"0" default:"32" doc:"How many idle connections to one address are kept for later requests; 32 when left out, and 0 keeps none."`
	IdleTimeout    Duration      `json:"idle_timeout,omitempty" default:"\"60s\"" doc:"How long an idle connection is kept before it is closed; 60s when left out."`
	ConnectTimeout Duration      `json:"connect_timeout,omitempty" default:"\"10s\"" doc:"How long opening a connection may take; 10s when left out. A request whose connect times out gets 504."`
	DenyInternal   bool          `json:"deny_internal,omitempty" doc:"Refuse to connect where an address, or the address its host name resolves to, is loopback, link-local (169.254.169.254, the metadata service of most clouds, among them), unspecified, multicast or the host's own, decided once each connection is open and before anything is sent on it; a request refused so gets 502, as one whose connect fails. For addresses others choose: the Kubernetes provider sets it on the upstreams of ExternalName Services. Off when left out."`

	Protocol      string `json:"protocol,omitempty" fit:"common" enum:"http/1.1,h2c,h2" default:"\"http/1.1\"" doc:"How requests reach the upstream: http/1.1 in the clear, h2c (HTTP/2 in the clear, which the servers must expect), or h2 (TLS, with HTTP/2 when the server chooses it through ALPN and HTTP/1.1 otherwise). http/1.1 when left out."`
	TLSServerName string `json:"tls_server_name,omitempty" doc:"With h2: the name the servers' certificates are checked against, and sent in SNI; each address's host when left out."`
	TLSCAFile     string `json:"tls_ca_file,omitempty" doc:"With h2: a PEM file of the certificates the servers' are checked against, in place of the system's roots. It is watched, as a listener's certificate files are: a change loads the config again."`
	TLSCertFile   string `json:"tls_cert_file,omitempty" doc:"With h2: a PEM file of the client certificate, and the chain after it, that fit presents to servers that ask for one (mutual TLS); needs tls_key_file. It is watched, as tls_ca_file is: a change loads the config again."`
	TLSKeyFile    string `json:"tls_key_file,omitempty" doc:"With h2: the PEM file of tls_cert_file's private key."`

	MaxFails    *int     `json:"max_fails,omitempty" min:"0" default:"1" doc:"How many failed requests to an address within fail_timeout take it out of rotation for fail_timeout, as nginx's max_fails does: a connect that failed, an upstream that broke off or timed out. 1 when left out; 0 keeps every address in rotation."`
	FailTimeout Duration `json:"fail_timeout,omitempty" default:"\"10s\"" doc:"The window max_fails are counted in, and how long an address that reached them stays out; 10s when left out."`

	ResponseHeaderTimeout Duration `json:"response_header_timeout,omitempty" default:"\"60s\"" doc:"How long the upstream may take, once the request is sent, to begin its response; 60s when left out. A request past it gets 504."`
	ResponseIdleTimeout   Duration `json:"response_idle_timeout,omitempty" default:"\"60s\"" doc:"How long the upstream may go silent in the middle of a response body; 60s when left out."`
	ResponseTimeout       Duration `json:"response_timeout,omitempty" default:"\"1h\"" doc:"How long a whole response may take, from sending the request to the end of its body; 1h when left out. A request past it before its response began gets 504, and one past it later is cut short."`

	HealthCheck *HealthCheck `json:"health_check,omitempty" fit:"common" doc:"Probe each address on a schedule, and take one that fails its probes out of rotation until it passes them again; no probes when left out. Probes and max_fails take an address out each on their own account."`

	At Value `json:"-" fit:"self"`
}

// The default of StickyCookie.Name.
const DefaultStickyCookieName = "fit_sticky"

// StickyCookie is the cookie that keeps a client on one of an upstream's
// addresses. Its value is a hash of the address, the same in every fit with
// the same addresses.
type StickyCookie struct {
	Name   string   `json:"name,omitempty" default:"\"fit_sticky\"" doc:"The cookie's name; fit_sticky when left out."`
	Path   string   `json:"path,omitempty" default:"\"/\"" doc:"The cookie's Path; / when left out."`
	MaxAge Duration `json:"max_age,omitempty" doc:"How long the client keeps the cookie, as its Max-Age; until the browser closes when left out."`
	Secure bool     `json:"secure,omitempty" doc:"Mark the cookie Secure, so that it is sent only over HTTPS. It is always HttpOnly and SameSite=Lax."`

	At Value `json:"-" fit:"self"`
}

// Health check types.
const (
	HealthHTTP = "http"
	HealthTCP  = "tcp"
)

// The defaults of HealthCheck.
const (
	DefaultHealthInterval  = Duration(5 * time.Second)
	DefaultHealthTimeout   = Duration(2 * time.Second)
	DefaultHealthThreshold = 2
)

// HealthCheck is an upstream's active health check: a probe sent to each of
// its addresses every interval.
type HealthCheck struct {
	Type         string   `json:"type,omitempty" fit:"common" enum:"http,tcp" default:"\"http\"" doc:"http sends a GET request, over the upstream's protocol, and passes on an expected status; tcp passes once a connection opens. http when left out."`
	Path         string   `json:"path,omitempty" fit:"common" default:"\"/\"" doc:"With http: the path, and query, the probe asks for; / when left out."`
	Host         string   `json:"host,omitempty" doc:"With http: the Host field the probe sends; the address's host when left out."`
	Port         int      `json:"port,omitempty" min:"1" max:"65535" doc:"The port probes go to, in place of each address's own."`
	ExpectStatus []int    `json:"expect_status,omitempty" min:"100" max:"599" doc:"With http: the statuses that pass; any from 200 to 399 when left out."`
	Interval     Duration `json:"interval,omitempty" fit:"common" default:"\"5s\"" doc:"How long from the start of one probe of an address to the start of the next; 5s when left out."`
	Timeout      Duration `json:"timeout,omitempty" default:"\"2s\"" doc:"How long a probe may take, connecting included, before it fails; 2s when left out. No longer than interval."`
	Jitter       Duration `json:"jitter,omitempty" doc:"Up to how much longer than interval each wait between probes may be, chosen at random each time, so that probes from many upstreams spread out; a tenth of interval when left out. Less than interval."`
	Fails        int      `json:"fails,omitempty" min:"0" default:"2" doc:"How many probes in a row must fail to take an address out of rotation; 2 when left out or 0."`
	Passes       int      `json:"passes,omitempty" min:"0" default:"2" doc:"How many probes in a row must pass to put an address that was out back in; 2 when left out or 0."`

	At Value `json:"-" fit:"self"`
}

// Every, Wait, Spread, FailsNeeded and PassesNeeded return the settings,
// their defaults when left out.
func (h *HealthCheck) Every() time.Duration {
	if h.Interval == 0 {
		return DefaultHealthInterval.Std()
	}
	return h.Interval.Std()
}
func (h *HealthCheck) Wait() time.Duration {
	if h.Timeout == 0 {
		return DefaultHealthTimeout.Std()
	}
	return h.Timeout.Std()
}
func (h *HealthCheck) Spread() time.Duration {
	if h.Jitter == 0 {
		return h.Every() / 10
	}
	return h.Jitter.Std()
}
func (h *HealthCheck) FailsNeeded() int {
	return int(orDefault(int64(h.Fails), DefaultHealthThreshold))
}
func (h *HealthCheck) PassesNeeded() int {
	return int(orDefault(int64(h.Passes), DefaultHealthThreshold))
}

// ModuleRef names a module and holds its params, which the module decodes
// itself.
type ModuleRef struct {
	Module string `json:"module" fit:"required" doc:"The module's name within its namespace."`
	Params Value  `json:"params,omitzero" doc:"The module's params."`

	At Value `json:"-" fit:"self"`
}

// Load parses and checks a config. Its error, when there is one, is Errors.
func Load(data []byte) (*Config, error) {
	root, err := parse(data)
	if err != nil {
		return nil, Errors{err.(*Error)}
	}
	if admin := root.member("admin"); admin != nil && admin.kind == kindObject {
		if a := admin.member("assistant"); a != nil {
			dropRetiredAssistantSettings(a, "admin.assistant")
		}
	}
	c := Config{src: root.src}
	var d decoder
	d.decode(root, "", reflect.ValueOf(&c).Elem(), nil)
	if len(d.errs) > 0 {
		return nil, d.errs
	}
	if errs := c.Validate(); len(errs) > 0 {
		return nil, errs
	}
	return &c, nil
}

// Warnings returns what was found deprecated in c, each with its path and
// position: in what Load decoded, and in the module params decoded since,
// as compiling c decodes them.
func (c *Config) Warnings() Errors {
	if c.src == nil {
		return nil
	}
	c.src.mu.Lock()
	defer c.src.mu.Unlock()
	return slices.Clone(c.src.warnings)
}

// LoadFile loads the config in the file at path.
func LoadFile(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Load(data)
}

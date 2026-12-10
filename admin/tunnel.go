package admin

import (
	"context"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/lesismal/fit/admin/store"
	"github.com/lesismal/fit/config"
	"github.com/lesismal/fit/internal/certpin"
	"github.com/lesismal/fit/login"
)

// The Admin API's encrypted tunnel (decision 041): a TLS listener that
// forwards each request to the Admin API's own address, checking the API's
// token itself, so that the API stays on loopback while programs reach it
// over an encrypted port. On a manager it is also the way a member's API is
// reached from outside.
//
// The settings are admin.tunnel's, or the store's section
// SectionAdminTunnel, which the workbench's API tokens page writes and which
// wins when it is there, so that the page can enable the tunnel, change its
// address and certificate, and apply it at once:

//	GET    /admin-api          the API's listener and the tunnel's, with
//	                           whether a store keeps the tunnel's settings
//	PUT    /admin-api/tunnel   set the tunnel's settings and apply them now,
//	                           keeping them in the store; answered with
//	                           GET /admin-api's
//	DELETE /admin-api/tunnel   go back to admin.tunnel, and apply it now

// SectionAdminTunnel is the store's section the tunnel's live settings are
// kept in.
const SectionAdminTunnel = "admin_tunnel"

// SectionAdminTunnelCert is the store's section the self-signed certificate
// is kept in: beside the settings, so that a certificate made once outlives
// a reset to admin.tunnel.
const SectionAdminTunnelCert = "admin_tunnel_cert"

// adminTunnelVersion is the format the section is written in.
const adminTunnelVersion = 1

// errNoAdminToken is why the tunnel cannot be enabled: nothing can be let
// through.
var errNoAdminToken = errors.New("the Admin API has no token: issue one on the API tokens page, or set admin.token_file, then enable the tunnel")

// errTunnelStore is a failure to keep the tunnel's settings in the store.
var errTunnelStore = errors.New("the tunnel's settings could not be kept")

// adminTunnelSection is the section's JSON, the tunnel's settings: the
// self-signed certificate is in the section beside it.
type adminTunnelSection struct {
	Version      int    `json:"version,omitempty"`
	Enabled      bool   `json:"enabled,omitempty"`
	Address      string `json:"address,omitempty"`
	Cert         string `json:"cert,omitempty"`
	CertFile     string `json:"cert_file,omitempty"`
	KeyFile      string `json:"key_file,omitempty"`
	ClientCAFile string `json:"client_ca_file,omitempty"`
	MaxConns     int    `json:"max_conns,omitempty"`
}

// adminTunnelCert is the certificate section's JSON.
type adminTunnelCert struct {
	Cert string `json:"cert,omitempty"`
	Key  string `json:"key,omitempty"`
}

// settings is the section as a config's tunnel.
func (s adminTunnelSection) settings() config.AdminTunnel {
	t := config.AdminTunnel{Enabled: s.Enabled, Address: s.Address, Cert: s.Cert, CertFile: s.CertFile, KeyFile: s.KeyFile,
		ClientCAFile: s.ClientCAFile, MaxConns: s.MaxConns}
	return t.Resolved()
}

// section is t as the section keeps it.
func (tm *tunnelManager) section(t config.AdminTunnel) adminTunnelSection {
	return adminTunnelSection{Version: adminTunnelVersion, Enabled: t.Enabled, Address: t.Address, Cert: t.CertMode(),
		CertFile: t.CertFile, KeyFile: t.KeyFile, ClientCAFile: t.ClientCAFile, MaxConns: t.Conns()}
}

// AdminAPIState is the Admin API's own listener as the API answers it.
type AdminAPIState struct {
	Address   string `json:"address"`
	Bound     string `json:"bound,omitempty"`
	TLS       bool   `json:"tls,omitempty"`
	TokenFile bool   `json:"token_file,omitempty"`
	Enforced  bool   `json:"enforced"`
}

// AdminTunnelState is the tunnel as the API answers it: its settings, where
// they come from, and whether it runs.
type AdminTunnelState struct {
	Enabled      bool   `json:"enabled"`
	Address      string `json:"address,omitempty"`
	Bound        string `json:"bound,omitempty"`
	Cert         string `json:"cert,omitempty"`
	CertFile     string `json:"cert_file,omitempty"`
	KeyFile      string `json:"key_file,omitempty"`
	ClientCAFile string `json:"client_ca_file,omitempty"`
	MaxConns     int    `json:"max_conns,omitempty"`
	Source       string `json:"source,omitempty"` // "config", "store" or "memory"
	Running      bool   `json:"running"`
	Fingerprint  string `json:"fingerprint,omitempty"` // a self-signed certificate's
	Error        string `json:"error,omitempty"`
}

// AdminListeners is the Admin API's listeners, as GET /admin-api and
// GET /status answer them.
type AdminListeners struct {
	API    AdminAPIState    `json:"api"`
	Tunnel AdminTunnelState `json:"tunnel"`
	Store  bool             `json:"store"`
}

// tunnelManager runs the Admin API's encrypted tunnel, keeps its settings
// and applies a change at once. It is made by Start, since it belongs to the
// Admin API's own listener, and the console's server reads it through
// Configs.
type tunnelManager struct {
	mu      sync.Mutex
	configs *Configs
	admin   *config.Admin
	warnf   func(format string, args ...any)

	api       AdminAPIState
	apiNet    string // "tcp" or "unix"
	apiDial   string // where the tunnel dials the API: its address or socket
	apiTarget string // the API's address for a URL: "localhost" for a socket
	apiScheme string // "http", or "https" when the API serves TLS
	token     []byte

	bootstrap config.AdminTunnel
	effective config.AdminTunnel
	store     *store.Store
	save      func([]byte) error // nil without a store
	source    string             // "config" or "store"

	// selfCert and selfKey are the self-signed certificate, as PEM, once it
	// is made: from the store, or made here and kept by the next save.
	selfCert, selfKey string

	ln          net.Listener
	srv         *http.Server
	running     bool
	bound       string
	fingerprint string
	err         string
}

// newTunnelManager makes the tunnel's manager: the API's listener as s has
// it, the tunnel admin.tunnel asks for, and the store's settings when it has
// any.
func newTunnelManager(configs *Configs, a *config.Admin, token []byte, tokenFile bool, bound string, tls bool, warnf func(string, ...any)) (*tunnelManager, error) {
	tm := &tunnelManager{configs: configs, admin: a, warnf: warnf, token: token,
		api: AdminAPIState{Address: a.Addr(), Bound: bound, TLS: tls, TokenFile: tokenFile}}
	network, dial := a.Network()
	tm.apiNet = network
	if network == "unix" {
		tm.apiDial, tm.apiTarget = dial, "localhost"
	} else {
		// The address the kernel bound: the configured one may be :0.
		tm.apiDial, tm.apiTarget = bound, bound
	}
	tm.apiScheme = "http"
	if tls {
		tm.apiScheme = "https"
	}
	if a.Tunnel != nil {
		tm.bootstrap = a.Tunnel.Resolved()
	} else {
		tm.bootstrap = (&config.AdminTunnel{}).Resolved()
	}
	if err := tm.loadStore(); err != nil {
		return nil, err
	}
	return tm, nil
}

// loadStore reads the section, when there is a store, and keeps its writer;
// the section wins over admin.tunnel when it is there.
func (tm *tunnelManager) loadStore() error {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	st := tm.configs.Sealer()
	if st == nil {
		tm.effective, tm.source = tm.bootstrap, "config"
		return nil
	}
	tm.store = st
	tm.save = func(data []byte) error { return st.SetSection(SectionAdminTunnel, data) }
	tm.effective, tm.source = tm.bootstrap, "config"
	if cert := st.Section(SectionAdminTunnelCert); len(cert) > 0 {
		var c adminTunnelCert
		if err := json.Unmarshal(cert, &c); err != nil {
			return fmt.Errorf("the certificate section is not a JSON object: %w", err)
		}
		tm.selfCert, tm.selfKey = c.Cert, c.Key
	}
	data := st.Section(SectionAdminTunnel)
	if len(data) == 0 {
		return nil
	}
	var sec adminTunnelSection
	if err := json.Unmarshal(data, &sec); err != nil {
		return fmt.Errorf("the section is not a JSON object: %w", err)
	}
	if sec.Version > adminTunnelVersion {
		return fmt.Errorf("the section is version %d, written by a newer fit; this fit reads version %d", sec.Version, adminTunnelVersion)
	}
	tm.effective, tm.source = sec.settings(), "store"
	return nil
}

// start starts the tunnel from tm.effective, binding its address and serving
// it; an error leaves the tunnel stopped. A tunnel that is enabled without
// any API token starts, answering 503 until one is made.
func (tm *tunnelManager) start() error {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	return tm.startLocked()
}

// startLocked is start with tm.mu held.
func (tm *tunnelManager) startLocked() error {
	tm.stopLocked()
	tm.err = ""
	if !tm.effective.Enabled {
		return nil
	}
	if n := tm.effective.Conns(); n < 1 || n > 1024 {
		tm.err = "max_conns is 1 to 1024"
		return errors.New(tm.err)
	}
	conf, fp, err := tm.tlsLocked()
	if err != nil {
		tm.err = err.Error()
		return err
	}
	return tm.startWithLocked(conf, fp)
}

// stop stops the tunnel.
func (tm *tunnelManager) stop() {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	tm.stopLocked()
}

// stopLocked is stop with tm.mu held.
func (tm *tunnelManager) stopLocked() {
	if tm.srv != nil {
		_ = tm.srv.Close()
	}
	if tm.ln != nil {
		_ = tm.ln.Close()
	}
	tm.srv, tm.ln, tm.running, tm.bound, tm.fingerprint = nil, nil, false, "", ""
}

// apply sets the tunnel's settings, keeps them in the store when there is
// one, and starts it at once; a change that cannot be served leaves the
// tunnel as it was.
func (tm *tunnelManager) apply(t config.AdminTunnel) error {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	t = t.Resolved()
	if err := tm.checkLocked(t); err != nil {
		return err
	}
	prev, prevCert, prevKey := tm.effective, tm.selfCert, tm.selfKey
	tm.effective = t
	// The certificate is loaded, or a self-signed one made, before anything
	// is written, so that a change that cannot serve its certificate never
	// reaches the store. A tunnel being turned off needs none.
	var conf *tls.Config
	var fp string
	if t.Enabled {
		var err error
		if conf, fp, err = tm.tlsLocked(); err != nil {
			tm.effective, tm.selfCert, tm.selfKey = prev, prevCert, prevKey
			tm.err = err.Error()
			return err
		}
	}
	if err := tm.saveLocked(); err != nil {
		tm.effective, tm.selfCert, tm.selfKey = prev, prevCert, prevKey
		return err
	}
	if tm.save == nil {
		tm.source = "memory"
	}
	tm.stopLocked()
	if !t.Enabled {
		return nil
	}
	if err := tm.startWithLocked(conf, fp); err != nil {
		tm.effective, tm.selfCert, tm.selfKey = prev, prevCert, prevKey
		if err := tm.saveLocked(); err != nil {
			tm.warnf("admin tunnel: going back to the stored settings: %v", err)
		}
		_ = tm.startLocked()
		return err
	}
	return nil
}

// startWithLocked starts the tunnel with conf, a TLS config already loaded,
// as its certificate; tm.mu is held and the tunnel stopped.
func (tm *tunnelManager) startWithLocked(conf *tls.Config, fp string) error {
	ln, err := net.Listen("tcp", tm.effective.Address)
	if err != nil {
		tm.err = fmt.Sprintf("listen on %s: %v", tm.effective.Address, err)
		return errors.New(tm.err)
	}
	limited := newLimitListener(ln, login.NewSlots(tm.effective.Conns()), unauthTimeout)
	proxy := tm.reverseProxy()
	srv := &http.Server{
		Handler:           http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { tm.serve(proxy, w, r) }),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    maxHeaderBytes,
		ErrorLog:          log.New(io.Discard, "", 0),
		ConnContext: func(ctx context.Context, c net.Conn) context.Context {
			if tc, ok := c.(*tls.Conn); ok {
				c = tc.NetConn()
			}
			return context.WithValue(ctx, connKey{}, c)
		},
		TLSNextProto: map[string]func(*http.Server, *tls.Conn, http.Handler){},
	}
	tm.ln, tm.srv, tm.running, tm.bound, tm.fingerprint = tls.NewListener(limited, conf), srv, true, ln.Addr().String(), fp
	tm.err = ""
	if !tm.hasCredentials() {
		tm.err = errNoAdminToken.Error()
		tm.warnf("admin tunnel: %s", tm.err)
	}
	go func() {
		_ = srv.Serve(tm.ln)
	}()
	return nil
}

// reset goes back to admin.tunnel: the section is removed, and the bootstrap
// settings are started at once.
func (tm *tunnelManager) reset() error {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	if tm.save == nil {
		return errors.New("no admin.store: there is no stored tunnel to reset; set admin.tunnel and restart fit")
	}
	if err := tm.store.SetSection(SectionAdminTunnel, nil); err != nil {
		return fmt.Errorf("the store: %w", err)
	}
	tm.effective, tm.source, tm.selfCert, tm.selfKey = tm.bootstrap, "config", "", ""
	return tm.startLocked()
}

// saveLocked writes the effective settings, and the self-signed certificate,
// to the store; it does nothing without one.
func (tm *tunnelManager) saveLocked() error {
	if tm.save == nil {
		return nil
	}
	data, err := json.Marshal(tm.section(tm.effective))
	if err != nil {
		return err
	}
	if err := tm.save(data); err != nil {
		return fmt.Errorf("%w: %v", errTunnelStore, err)
	}
	tm.source = "store"
	return nil
}

// checkLocked checks t as the tunnel's settings before they apply.
func (tm *tunnelManager) checkLocked(t config.AdminTunnel) error {
	if t.Enabled && t.Address == "" {
		return errors.New("the tunnel's address is needed while it is enabled, as \":8443\"")
	}
	if t.Address != "" {
		if _, _, err := net.SplitHostPort(t.Address); err != nil {
			return fmt.Errorf("%q is not a host and port, as in \":8443\" or \"127.0.0.1:8443\"", t.Address)
		}
		if _, port, err := net.SplitHostPort(t.Address); err == nil && port != "0" && (t.Address == tm.api.Bound || t.Address == tm.api.Address) {
			return fmt.Errorf("the tunnel cannot listen on %q, where the Admin API listens: give it another port", t.Address)
		}
	}
	switch t.CertMode() {
	case config.AdminTunnelCertAdmin, config.AdminTunnelCertSelf:
	case config.AdminTunnelCertOwn:
		if (t.CertFile == "") != (t.KeyFile == "") {
			return errors.New("cert_file and key_file go together")
		}
		if t.Enabled && t.CertFile == "" {
			return errors.New("cert \"own\" needs cert_file and key_file")
		}
	default:
		return fmt.Errorf("%q is not a certificate source: %s", t.Cert, strings.Join(config.CertSources, ", "))
	}
	if t.Conns() < 1 || t.Conns() > 1024 {
		return errors.New("max_conns is 1 to 1024")
	}
	if tm.apiNet == "tcp" && !loopbackHost(tm.api.Address) {
		return fmt.Errorf("the tunnel forwards to the Admin API on this host: keep admin.address on a loopback address or a Unix socket, not %s", tm.api.Address)
	}
	if t.Enabled && !tm.hasCredentials() {
		return errNoAdminToken
	}
	return nil
}

// hasCredentials reports whether the API has a token, the file's or one the
// store keeps: the tunnel serves only while there is something to check.
func (tm *tunnelManager) hasCredentials() bool {
	return tm.token != nil || tm.configs.tokens.len() > 0
}

// tlsLocked returns the tunnel's TLS config and a self-signed certificate's
// fingerprint; tm.mu is held.
func (tm *tunnelManager) tlsLocked() (*tls.Config, string, error) {
	t := tm.effective
	switch t.CertMode() {
	case config.AdminTunnelCertOwn:
		conf, err := loadCertFiles(&config.Admin{CertFile: t.CertFile, KeyFile: t.KeyFile, ClientCAFile: t.ClientCAFile}, tm.warnf)
		if err != nil {
			return nil, "", err
		}
		return conf.serverConfig(), "", nil
	case config.AdminTunnelCertSelf:
		certPEM, keyPEM := tm.selfCert, tm.selfKey
		if certPEM == "" || keyPEM == "" {
			cert, key, err := certpin.SelfSigned("fit admin tunnel", tunnelHosts(t.Address)...)
			if err != nil {
				return nil, "", fmt.Errorf("the self-signed certificate: %w", err)
			}
			certPEM, keyPEM = string(cert), string(key)
			tm.selfCert, tm.selfKey = certPEM, keyPEM
			if tm.store == nil {
				tm.warnf("admin tunnel: the self-signed certificate cannot be kept without a store: it changes at each restart")
			} else if data, err := json.Marshal(adminTunnelCert{Cert: certPEM, Key: keyPEM}); err == nil {
				if err := tm.store.SetSection(SectionAdminTunnelCert, data); err != nil {
					tm.warnf("admin tunnel: keeping the self-signed certificate: %v", err)
				}
			}
		}
		cert, err := tls.X509KeyPair([]byte(certPEM), []byte(keyPEM))
		if err != nil {
			return nil, "", fmt.Errorf("the self-signed certificate: %w", err)
		}
		conf := &tls.Config{MinVersion: tls.VersionTLS12, NextProtos: []string{"http/1.1"}, Certificates: []tls.Certificate{cert}}
		if t.ClientCAFile != "" {
			pool, err := clientCAPool(t.ClientCAFile)
			if err != nil {
				return nil, "", err
			}
			conf.ClientCAs, conf.ClientAuth = pool, tls.RequireAndVerifyClientCert
		}
		return conf, certpin.Fingerprint(cert), nil
	default: // config.AdminTunnelCertAdmin
		a := tm.apiAdmin()
		if a.CertFile == "" || a.KeyFile == "" {
			return nil, "", errors.New("cert \"admin\" serves admin.cert_file and key_file, which are not set: choose cert \"own\" or \"self\"")
		}
		conf, err := loadCertFiles(&config.Admin{CertFile: a.CertFile, KeyFile: a.KeyFile, ClientCAFile: t.ClientCAFile}, tm.warnf)
		if err != nil {
			return nil, "", err
		}
		return conf.serverConfig(), "", nil
	}
}

// apiAdmin is the bootstrap admin, for the certificate source "admin".
func (tm *tunnelManager) apiAdmin() *config.Admin { return tm.admin }

// clientCAPool reads a client CA's file into a pool.
func clientCAPool(path string) (*x509.CertPool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("admin: client_ca_file: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(data) {
		return nil, fmt.Errorf("admin: client_ca_file %s: no PEM certificate found", path)
	}
	return pool, nil
}

// tunnelHosts are the names a self-signed tunnel certificate is made for:
// localhost, the address's host and this host's name.
func tunnelHosts(address string) []string {
	hosts := []string{"localhost"}
	if h, _, err := net.SplitHostPort(address); err == nil && h != "" && h != "0.0.0.0" && h != "::" {
		hosts = append(hosts, h)
	}
	if hn, err := os.Hostname(); err == nil && hn != "" {
		hosts = append(hosts, hn)
	}
	return hosts
}

// reverseProxy is the tunnel's proxy to the Admin API: the token was
// checked, and the request goes to the API's own address, its streamed body
// and answer passed on as they come.
func (tm *tunnelManager) reverseProxy() *httputil.ReverseProxy {
	target := tm.apiTarget
	tr := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			d.Timeout = 10 * time.Second
			return d.DialContext(ctx, tm.apiNet, tm.apiDial)
		},
		MaxIdleConns:    32,
		IdleConnTimeout: 90 * time.Second,
	}
	if tm.apiScheme == "https" {
		// The hop is to the API on this host (admin.address is loopback or
		// a Unix socket), so its certificate is not what secures it: the
		// tunnel's own TLS does that for clients. Verify nothing here, as
		// the API's certificate may be the tunnel's, a name the socket
		// has not.
		tr.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: true}
	}
	return &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.Out.URL.Scheme = tm.apiScheme
			pr.Out.URL.Host = target
			// The client's address, host and scheme, for what the API logs
			// and audits. / 客户端的地址、主机与协议，供 API 记录与审计。
			pr.SetXForwarded()
		},
		Transport:     tr,
		FlushInterval: -1,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			tm.warnf("admin tunnel: %s %s: %v", r.Method, r.URL.Path, err)
			writeError(w, http.StatusBadGateway, "the Admin API could not be reached: "+err.Error())
		},
	}
}

// serve answers a request the tunnel took: the API's token, checked here
// first, and then the API.
func (tm *tunnelManager) serve(proxy *httputil.ReverseProxy, w http.ResponseWriter, r *http.Request) {
	if !tm.authenticated(r) {
		if !tm.hasCredentials() {
			w.Header().Set("Retry-After", "30")
			writeError(w, http.StatusServiceUnavailable, errNoAdminToken.Error())
			return
		}
		w.Header().Set("WWW-Authenticate", `Bearer realm="fit admin"`)
		w.Header().Set("Connection", "close")
		writeError(w, http.StatusUnauthorized, "a valid bearer token is needed")
		return
	}
	if c, ok := r.Context().Value(connKey{}).(*limitConn); ok {
		c.authenticate()
	}
	proxy.ServeHTTP(w, r)
}

// authenticated reports whether r carries the API's token, the file's or one
// the store keeps.
func (tm *tunnelManager) authenticated(r *http.Request) bool {
	got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || got == "" {
		return false
	}
	if tm.token != nil && subtle.ConstantTimeCompare([]byte(got), tm.token) == 1 {
		return true
	}
	return tm.configs.tokens.len() > 0 && tm.configs.tokens.verify(got, r.RemoteAddr)
}

// listeners is the Admin API's listeners, as GET /admin-api and GET /status
// answer them.
func (tm *tunnelManager) listeners() *AdminListeners {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	api := tm.api
	api.Enforced = tm.hasCredentials()
	err := tm.err
	if !tm.hasCredentials() && tm.running && err == "" {
		err = errNoAdminToken.Error()
	}
	if tm.hasCredentials() && err == errNoAdminToken.Error() {
		err = "" // a token was issued since the start: the tunnel serves
	}
	t := AdminTunnelState{Enabled: tm.effective.Enabled, Address: tm.effective.Address, Cert: tm.effective.CertMode(),
		CertFile: tm.effective.CertFile, KeyFile: tm.effective.KeyFile, ClientCAFile: tm.effective.ClientCAFile,
		MaxConns: tm.effective.Conns(), Source: tm.source, Running: tm.running, Bound: tm.bound, Fingerprint: tm.fingerprint, Error: err}
	return &AdminListeners{API: api, Tunnel: t, Store: tm.save != nil}
}

// setTunnelManager gives Configs the tunnel Start made; the console's
// server and the cluster's link read it from there.
func (cs *Configs) setTunnelManager(tm *tunnelManager) { cs.tunnel.Store(tm) }

// tunnelManager is the Admin API's tunnel, or nil when this fit serves no
// Admin API.
func (cs *Configs) tunnelManager() *tunnelManager { return cs.tunnel.Load() }

// adminListeners is the Admin API's listeners for GET /status, or nil when
// this fit serves no Admin API.
func (cs *Configs) adminListeners() *AdminListeners {
	if tm := cs.tunnelManager(); tm != nil {
		return tm.listeners()
	}
	return nil
}

// getAdminAPI answers GET /admin-api: the API's own listener and the
// tunnel's, with whether a store keeps the tunnel's settings.
func (s *Server) getAdminAPI(w http.ResponseWriter, _ *http.Request) {
	tm := s.configs.tunnelManager()
	if tm == nil {
		writeError(w, http.StatusNotFound, "the Admin API is not served here")
		return
	}
	writeJSON(w, http.StatusOK, tm.listeners())
}

// putAdminTunnel answers PUT /admin-api/tunnel: it sets the tunnel's
// settings, keeps them, and applies them at once.
func (s *Server) putAdminTunnel(w http.ResponseWriter, r *http.Request) {
	tm := s.configs.tunnelManager()
	if tm == nil {
		writeError(w, http.StatusNotFound, "the Admin API is not served here")
		return
	}
	var t config.AdminTunnel
	if !s.readTokenBody(w, r, &t) {
		return
	}
	if err := tm.apply(t); err != nil {
		adminTunnelError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, tm.listeners())
}

// deleteAdminTunnel answers DELETE /admin-api/tunnel: it goes back to
// admin.tunnel, removing the store's settings, and applies them at once.
func (s *Server) deleteAdminTunnel(w http.ResponseWriter, _ *http.Request) {
	tm := s.configs.tunnelManager()
	if tm == nil {
		writeError(w, http.StatusNotFound, "the Admin API is not served here")
		return
	}
	if err := tm.reset(); err != nil {
		adminTunnelError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, tm.listeners())
}

// adminTunnelError answers err, a change of the tunnel's settings.
func adminTunnelError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errNoAdminToken):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, errTunnelStore):
		writeError(w, http.StatusInternalServerError, err.Error())
	default:
		writeError(w, http.StatusBadRequest, err.Error())
	}
}

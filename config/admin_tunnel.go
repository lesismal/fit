package config

// The certificate sources of the Admin API's tunnel.
const (
	// AdminTunnelCertAdmin is the default: the tunnel serves the
	// certificate admin.cert_file and key_file give.
	AdminTunnelCertAdmin = "admin"
	// AdminTunnelCertOwn is the tunnel's own cert_file and key_file.
	AdminTunnelCertOwn = "own"
	// AdminTunnelCertSelf is a self-signed certificate fit makes once,
	// kept in the store, which clients pin by its fingerprint.
	AdminTunnelCertSelf = "self"
)

// CertSources lists the tunnel's certificate sources, the default first.
var CertSources = []string{AdminTunnelCertAdmin, AdminTunnelCertOwn, AdminTunnelCertSelf}

// DefaultAdminTunnelMaxConns is max_conns when it is left out or 0.
const DefaultAdminTunnelMaxConns = 16

// AdminTunnel is the Admin API's encrypted listener: a TLS listener that
// forwards each request to the Admin API's own address, so that the API
// itself stays on loopback while programs reach it over an encrypted port.
// It takes the API's token as the API does, checked here before a request is
// forwarded, and is managed on the workbench's API tokens page, where its
// settings are kept in the store and applied at once; the block here is what
// a fit starts with, and what the page goes back to. See decision 041.
type AdminTunnel struct {
	Enabled      bool   `json:"enabled,omitempty" fit:"common" doc:"Serve the encrypted tunnel: a TLS listener that forwards to the Admin API, so that the API itself can stay on loopback. Off when left out."`
	Address      string `json:"address,omitempty" fit:"common" doc:"Where the tunnel listens, a host and port as \":8443\"; it is needed when the tunnel is enabled. The API's own address is admin.address, which the tunnel forwards to."`
	Cert         string `json:"cert,omitempty" fit:"common" default:"\"admin\"" doc:"Where the tunnel's certificate comes from: \"admin\", admin.cert_file and key_file; \"own\", the tunnel's cert_file and key_file; or \"self\", a self-signed certificate fit makes once and keeps in the store, which clients pin by the fingerprint the page shows. \"admin\" when left out."`
	CertFile     string `json:"cert_file,omitempty" doc:"The tunnel's certificate, a PEM file with any intermediates, with cert \"own\"; with key_file, read again when it changes, as the Admin API's are."`
	KeyFile      string `json:"key_file,omitempty" doc:"The tunnel's certificate's private key, with cert \"own\"."`
	ClientCAFile string `json:"client_ca_file,omitempty" doc:"A PEM file with the CAs a client's certificate must chain to: with it, a client presents a valid certificate, besides the API token, before it is heard. Any certificate source may ask for one; read again when it changes."`
	MaxConns     int    `json:"max_conns,omitempty" min:"0" default:"16" doc:"The most connections the tunnel keeps open at once, a quarter of them kept for those that have made a request with a token, as admin.max_conns keeps the API's; a connection that has not made one is closed 5s after it is accepted. 16 when left out or 0."`

	At Value `json:"-" fit:"self"`
}

// CertMode is the certificate source t serves: one of CertSources.
func (t *AdminTunnel) CertMode() string {
	if t == nil {
		return AdminTunnelCertAdmin
	}
	switch t.Cert {
	case "", AdminTunnelCertAdmin:
		return AdminTunnelCertAdmin
	case AdminTunnelCertOwn:
		return AdminTunnelCertOwn
	case AdminTunnelCertSelf:
		return AdminTunnelCertSelf
	}
	return t.Cert
}

// Conns is max_conns, its default when left out or 0.
func (t *AdminTunnel) Conns() int {
	return int(orDefault(int64(t.MaxConns), DefaultAdminTunnelMaxConns))
}

// Resolved returns t with its defaults, for use by the server.
func (t *AdminTunnel) Resolved() AdminTunnel {
	if t == nil {
		return AdminTunnel{Cert: AdminTunnelCertAdmin, MaxConns: DefaultAdminTunnelMaxConns}
	}
	out := *t
	out.At = Value{}
	if out.Cert == "" {
		out.Cert = AdminTunnelCertAdmin
	}
	if out.MaxConns == 0 {
		out.MaxConns = DefaultAdminTunnelMaxConns
	}
	return out
}

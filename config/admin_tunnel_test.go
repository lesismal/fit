package config

import (
	"strings"
	"testing"
)

// TestAdminTunnel checks the tunnel's defaults and what Load refuses.
func TestAdminTunnel(t *testing.T) {
	doc := func(admin string) string {
		return `{"listeners": [{"name": "web", "address": "127.0.0.1:0"}], "admin": ` + admin + `}`
	}
	c, err := Load([]byte(doc(`{"tunnel": {"address": ":8443"}}`)))
	if err != nil {
		t.Fatal(err)
	}
	tun := c.Admin.Tunnel.Resolved()
	if tun.Enabled || tun.Address != ":8443" || tun.CertMode() != AdminTunnelCertAdmin || tun.Conns() != DefaultAdminTunnelMaxConns {
		t.Errorf("the defaults: %+v", tun)
	}
	for _, tt := range []struct {
		name, doc, want string
	}{
		{"enabled without an address", doc(`{"tunnel": {"enabled": true, "cert": "self"}}`), "address is needed"},
		{"an address that is not a host and port", doc(`{"tunnel": {"address": "8443"}}`), "is not a host and port"},
		{"cert own without files", doc(`{"tunnel": {"enabled": true, "address": ":8443", "cert": "own"}}`), `cert "own" needs cert_file and key_file`},
		{"cert own with one file", doc(`{"tunnel": {"address": ":8443", "cert": "own", "cert_file": "c"}}`), "cert_file and key_file go together"},
		{"cert admin without admin's files", doc(`{"tunnel": {"enabled": true, "address": ":8443"}}`), `serves admin.cert_file and key_file, which are not set`},
		{"an unknown certificate source", doc(`{"tunnel": {"address": ":8443", "cert": "nonsense"}}`), "is not a certificate source"},
		{"an API off loopback", doc(`{"address": "10.0.0.1:2019", "token_file": "t", "cert_file": "c", "key_file": "k", "tunnel": {"enabled": true, "address": ":8443", "cert": "self"}}`), "keep admin.address on a loopback address"},
		{"too many connections", doc(`{"tunnel": {"address": ":8443", "max_conns": 2000}}`), "0 to 1024 connections"},
	} {
		_, err := Load([]byte(tt.doc))
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s:\n%v\nwant %q", tt.name, err, tt.want)
		}
	}
	// The tunnel's default certificate source is the Admin API's, and with
	// that set the tunnel is valid.
	if _, err := Load([]byte(doc(`{"cert_file": "c", "key_file": "k", "tunnel": {"enabled": true, "address": ":8443"}}`))); err != nil {
		t.Errorf("cert admin with the API's certificate: %v", err)
	}
	// The tunnel's address is one of the config's binds: another part may
	// not listen there.
	if _, err := Load([]byte(`{"listeners": [{"name": "web", "address": ":8443"}], "admin": {"address": "127.0.0.1:0", "tunnel": {"enabled": true, "address": ":8443", "cert": "self"}}}`)); err == nil || !strings.Contains(err.Error(), `listener "web" listens on TCP :8443 already`) {
		t.Errorf("the tunnel's address taken: %v", err)
	}
}

package admin

import (
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lesismal/fit/admin/store"
	"github.com/lesismal/fit/config"
	"github.com/lesismal/fit/internal/certpin"
	"github.com/lesismal/fit/observe"
	"github.com/lesismal/fit/runtime"
)

// adminAPICall sends a JSON request to the Admin API, with a bearer token
// when token is not "", and returns its status and its AdminListeners.
func adminAPICall(t *testing.T, f *fixture, method, path, token string, body any) (int, AdminListeners) {
	t.Helper()
	var data []byte
	if body != nil {
		var err error
		if data, err = json.Marshal(body); err != nil {
			t.Fatal(err)
		}
	}
	req, _ := http.NewRequest(method, f.api+path, strings.NewReader(string(data)))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, out := f.do(t, req)
	var v AdminListeners
	if strings.HasPrefix(out, "{") {
		_ = json.Unmarshal([]byte(out), &v)
	}
	return resp.StatusCode, v
}

// tunnelClient is an HTTPS client for the tunnel: its certificate is
// self-signed, and a test checks it by its fingerprint.
func tunnelClient() *http.Client {
	return &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}, Timeout: 10 * time.Second}
}

// tunnelGet asks the tunnel at addr for the config, with token when not "".
func tunnelGet(t *testing.T, c *http.Client, addr, token string) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", "https://"+addr+"/config", nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	return resp, string(out)
}

// TestAdminTunnel checks the tunnel's whole life: off, enabled from the
// page's endpoint with a self-signed certificate, the token checked before a
// request is forwarded, a change that cannot be served leaving it as it was,
// and disabled again.
func TestAdminTunnel(t *testing.T) {
	f := start(t, doc("v1"), &config.Admin{})
	code, made := issueAPIToken(t, f, "", `{"name":"tunnel"}`)
	if code != http.StatusOK {
		t.Fatalf("issue: %d", code)
	}
	token := made.Token

	code, st := adminAPICall(t, f, "GET", "/admin-api", token, nil)
	if code != http.StatusOK || st.API.Address == "" || st.API.Bound == "" || st.Tunnel.Enabled || st.Tunnel.Running {
		t.Fatalf("GET /admin-api: %d %+v", code, st)
	}
	code, st = adminAPICall(t, f, "PUT", "/admin-api/tunnel", token, map[string]any{"enabled": true, "address": "127.0.0.1:0", "cert": "self"})
	if code != http.StatusOK || !st.Tunnel.Enabled || !st.Tunnel.Running || st.Tunnel.Bound == "" || st.Tunnel.Fingerprint == "" {
		t.Fatalf("enabling the tunnel: %d %+v", code, st)
	}
	c := tunnelClient()

	// Without the token: refused, with the certificate the state names.
	resp, _ := tunnelGet(t, c, st.Tunnel.Bound, "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("the tunnel without a token: %d", resp.StatusCode)
	}
	if resp.TLS == nil || len(resp.TLS.PeerCertificates) == 0 {
		t.Fatal("the tunnel served no certificate")
	}
	sum := sha256.Sum256(resp.TLS.PeerCertificates[0].Raw)
	if fmt.Sprintf("%x", sum) != st.Tunnel.Fingerprint {
		t.Errorf("the certificate %x is not the fingerprint %q", sum, st.Tunnel.Fingerprint)
	}
	// With it: the API's answer.
	resp, body := tunnelGet(t, c, st.Tunnel.Bound, token)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, `"v1"`) {
		t.Fatalf("the tunnel with the token: %d %s", resp.StatusCode, body)
	}

	// A change that cannot be served is refused, and the tunnel keeps
	// running.
	if code, _ := adminAPICall(t, f, "PUT", "/admin-api/tunnel", token, map[string]any{"enabled": true, "address": "bad", "cert": "self"}); code != http.StatusBadRequest {
		t.Errorf("a bad address: %d", code)
	}
	_, st = adminAPICall(t, f, "GET", "/admin-api", token, nil)
	if !st.Tunnel.Running || st.Tunnel.Bound == "" {
		t.Fatalf("after a refused change: %+v", st.Tunnel)
	}
	if resp, body := tunnelGet(t, c, st.Tunnel.Bound, token); resp.StatusCode != http.StatusOK || !strings.Contains(body, `"v1"`) {
		t.Errorf("the tunnel after a refused change: %d %s", resp.StatusCode, body)
	}
	// An unknown certificate source too.
	if code, _ := adminAPICall(t, f, "PUT", "/admin-api/tunnel", token, map[string]any{"enabled": true, "address": "127.0.0.1:0", "cert": "nonsense"}); code != http.StatusBadRequest {
		t.Errorf("an unknown certificate source: %d", code)
	}

	// Disabled: the listener is gone.
	code, st = adminAPICall(t, f, "PUT", "/admin-api/tunnel", token, map[string]any{"enabled": false, "address": st.Tunnel.Address, "cert": "self"})
	if code != http.StatusOK || st.Tunnel.Enabled || st.Tunnel.Running || st.Tunnel.Bound != "" {
		t.Fatalf("disabling the tunnel: %d %+v", code, st)
	}

	// With the last token revoked, enabling is refused: nothing could be
	// let through.
	req, _ := http.NewRequest("DELETE", f.api+"/api-tokens/"+made.ID, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	if resp, out := f.do(t, req); resp.StatusCode != http.StatusOK {
		t.Fatalf("revoking the token: %d %s", resp.StatusCode, out)
	}
	if code, st := adminAPICall(t, f, "PUT", "/admin-api/tunnel", "", map[string]any{"enabled": true, "address": "127.0.0.1:0", "cert": "self"}); code != http.StatusConflict || st.Tunnel.Running {
		t.Errorf("enabling without a token: %d %+v", code, st)
	}
}

// TestAdminTunnelWithoutToken checks a tunnel enabled in admin.tunnel before
// any token exists: it runs, answers 503, and starts serving as soon as a
// token is issued.
func TestAdminTunnelWithoutToken(t *testing.T) {
	f := start(t, doc("v1"), &config.Admin{Tunnel: &config.AdminTunnel{Enabled: true, Address: "127.0.0.1:0", Cert: config.AdminTunnelCertSelf}})
	st := f.configs.tunnelManager().listeners()
	if !st.Tunnel.Running || st.Tunnel.Error == "" {
		t.Fatalf("the tunnel without a token: %+v", st.Tunnel)
	}
	c := tunnelClient()
	if resp, _ := tunnelGet(t, c, st.Tunnel.Bound, ""); resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("the tunnel without a token: %d", resp.StatusCode)
	}
	_, made := issueAPIToken(t, f, "", `{"name":"now"}`)
	if resp, body := tunnelGet(t, c, st.Tunnel.Bound, made.Token); resp.StatusCode != http.StatusOK || !strings.Contains(body, `"v1"`) {
		t.Fatalf("the tunnel once a token exists: %d %s", resp.StatusCode, body)
	}
}

// TestAdminTunnelStore checks the settings kept in the store: a tunnel
// enabled there starts, its self-signed certificate is kept and reused, a
// change is written, and DELETE goes back to admin.tunnel.
func TestAdminTunnelStore(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Create(filepath.Join(dir, "fit.store"), "pw")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Write([]byte("{}")); err != nil {
		t.Fatal(err)
	}
	section, _ := json.Marshal(adminTunnelSection{Version: adminTunnelVersion, Enabled: true, Address: "127.0.0.1:0", Cert: config.AdminTunnelCertSelf})
	if err := st.SetSection(SectionAdminTunnel, section); err != nil {
		t.Fatal(err)
	}
	tokenFile := filepath.Join(dir, "token")
	if err := os.WriteFile(tokenFile, []byte("s3cret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := func(cs *Configs) { cs.UseSealer(st) }
	f := startEnv(t, doc("v1"), &config.Admin{TokenFile: tokenFile}, runtime.Env{Metrics: observe.NewMetrics()}, before)
	l := f.configs.tunnelManager().listeners()
	if !l.Store || !l.Tunnel.Running || l.Tunnel.Source != "store" || l.Tunnel.Fingerprint == "" {
		t.Fatalf("the stored tunnel: %+v", l)
	}
	// The self-signed certificate is kept in its own section.
	var kept adminTunnelCert
	if err := json.Unmarshal(st.Section(SectionAdminTunnelCert), &kept); err != nil || kept.Cert == "" || kept.Key == "" {
		t.Fatalf("the kept certificate: %v, %d bytes", err, len(kept.Cert))
	}
	// A fresh fit over the same store serves the same certificate.
	f2 := startEnv(t, doc("v2"), &config.Admin{TokenFile: tokenFile}, runtime.Env{Metrics: observe.NewMetrics()}, before)
	l2 := f2.configs.tunnelManager().listeners()
	if l2.Tunnel.Fingerprint != l.Tunnel.Fingerprint {
		t.Errorf("the certificate changed across a restart: %q, %q", l.Tunnel.Fingerprint, l2.Tunnel.Fingerprint)
	}
	// A change is written.
	code, l3 := adminAPICall(t, f2, "PUT", "/admin-api/tunnel", "s3cret", map[string]any{"enabled": false, "address": "127.0.0.1:0", "cert": "self"})
	if code != http.StatusOK || l3.Tunnel.Running {
		t.Fatalf("disabling the stored tunnel: %d %+v", code, l3)
	}
	var settings adminTunnelSection
	if err := json.Unmarshal(st.Section(SectionAdminTunnel), &settings); err != nil || settings.Enabled {
		t.Errorf("the section after a change: %v, enabled %v", err, settings.Enabled)
	}
	// DELETE goes back to admin.tunnel, and the section is gone.
	code, l4 := adminAPICall(t, f2, "DELETE", "/admin-api/tunnel", "s3cret", nil)
	if code != http.StatusOK || l4.Tunnel.Running || l4.Tunnel.Source != "config" || st.Section(SectionAdminTunnel) != nil {
		t.Fatalf("the reset: %d %+v, section %q", code, l4, st.Section(SectionAdminTunnel))
	}
}

// TestAdminTunnelOwnCertificate checks the tunnel's own certificate files.
func TestAdminTunnelOwnCertificate(t *testing.T) {
	dir := t.TempDir()
	certPEM, keyPEM, err := certpin.SelfSigned("test tunnel", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	certFile, keyFile := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	if err := os.WriteFile(certFile, certPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyFile, keyPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	f := start(t, doc("v1"), &config.Admin{})
	_, made := issueAPIToken(t, f, "", `{"name":"own"}`)
	set := map[string]any{"enabled": true, "address": "127.0.0.1:0", "cert": "own", "cert_file": certFile, "key_file": keyFile}
	code, st := adminAPICall(t, f, "PUT", "/admin-api/tunnel", made.Token, set)
	if code != http.StatusOK || !st.Tunnel.Running || st.Tunnel.Cert != config.AdminTunnelCertOwn {
		t.Fatalf("the tunnel with its own certificate: %d %+v", code, st)
	}
	if resp, body := tunnelGet(t, tunnelClient(), st.Tunnel.Bound, made.Token); resp.StatusCode != http.StatusOK || !strings.Contains(body, `"v1"`) {
		t.Fatalf("the tunnel: %d %s", resp.StatusCode, body)
	}
	// A client CA file that is not a certificate is refused, and the
	// tunnel keeps running.
	bad := filepath.Join(dir, "not-a-ca.pem")
	if err := os.WriteFile(bad, []byte("nope"), 0o600); err != nil {
		t.Fatal(err)
	}
	set["client_ca_file"] = bad
	if code, _ := adminAPICall(t, f, "PUT", "/admin-api/tunnel", made.Token, set); code != http.StatusBadRequest {
		t.Errorf("a client CA that is not a certificate: %d", code)
	}
	_, st = adminAPICall(t, f, "GET", "/admin-api", made.Token, nil)
	if !st.Tunnel.Running {
		t.Errorf("the tunnel after a refused client CA: %+v", st.Tunnel)
	}
}

// TestAdminTunnelAdminCertificate checks the default certificate source: the
// Admin API's own certificate, for an API served over TLS on loopback.
func TestAdminTunnelAdminCertificate(t *testing.T) {
	dir := t.TempDir()
	certPEM, keyPEM, err := certpin.SelfSigned("test admin", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	certFile, keyFile := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	if err := os.WriteFile(certFile, certPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyFile, keyPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	f := start(t, doc("v1"), &config.Admin{CertFile: certFile, KeyFile: keyFile})
	f.api = "https://" + f.admin.Addr().String()
	f.client = tunnelClient()
	code, made := issueAPIToken(t, f, "", `{"name":"admin"}`)
	if code != http.StatusOK {
		t.Fatalf("issue: %d", code)
	}
	code, st := adminAPICall(t, f, "PUT", "/admin-api/tunnel", made.Token, map[string]any{"enabled": true, "address": "127.0.0.1:0", "cert": "admin"})
	if code != http.StatusOK || !st.Tunnel.Running {
		t.Fatalf("the tunnel with the admin's certificate: %d %+v", code, st)
	}
	resp, body := tunnelGet(t, tunnelClient(), st.Tunnel.Bound, made.Token)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, `"v1"`) {
		t.Fatalf("the tunnel: %d %s", resp.StatusCode, body)
	}
	// It serves the Admin API's certificate.
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(resp.TLS.PeerCertificates[0].Raw)
	want := sha256.Sum256(pair.Certificate[0])
	if sum != want {
		t.Errorf("the tunnel served %x, not the admin certificate %x", sum, want)
	}
	// The API's own TLS still answers, and /status names both.
	req, _ := http.NewRequest("GET", f.api+"/status", nil)
	req.Header.Set("Authorization", "Bearer "+made.Token)
	sresp, out := f.do(t, req)
	var status Status
	if sresp.StatusCode != http.StatusOK || json.Unmarshal([]byte(out), &status) != nil || status.Admin == nil || !status.Admin.Tunnel.Running {
		t.Fatalf("GET /status: %d %s", sresp.StatusCode, out)
	}
}

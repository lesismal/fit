package runtime

import (
	"crypto/tls"
	"strings"
	"testing"

	"github.com/lesismal/fit/config"
	"github.com/lesismal/fit/internal/certtest"
)

// TestConfigCertificates checks the config's top-level certificates: every TLS listener serves them, the HTTPS by
// default listener included, and a listener whose tls names none of its own relies on them.
func TestConfigCertificates(t *testing.T) {
	c, err := certtest.Write(t.TempDir(), "shared.example")
	if err != nil {
		t.Fatal(err)
	}
	certs := `"certificates": [{"cert_file": "` + c.CertFile + `", "key_file": "` + c.KeyFile + `"}]`
	hello := &tls.ClientHelloInfo{ServerName: "shared.example"}
	// No listeners written: HTTPS by default makes the https listener, which serves the config's certificates.
	g := mustCompile(t, `{`+certs+`, "routes": [{"match": {"host": ["shared.example"]}, "handler": {"module": "respond", "params": {"body": "hi"}}}]}`)
	var https *Listener
	for _, l := range g.Listeners {
		if l.Name == "https" {
			https = l
		}
	}
	if https == nil || https.Certificates == nil {
		t.Fatalf("the generated https listener serves no certificate: %+v", g.Listeners)
	}
	if got, err := https.Certificates.GetCertificate(hello); err != nil || got == nil || got.Leaf.Subject.CommonName != "shared.example" {
		t.Errorf("the generated https listener: %v, %v", got, err)
	}
	// A written listener with an empty tls, HTTPS by default off, serves them too. / 写了空 tls、关闭默认 HTTPS 的监听也提供它们。
	g = mustCompile(t, `{`+certs+`, "auto_https": {"disable": true},
		"listeners": [{"name": "web", "address": ":8443", "tls": {}}]}`)
	if len(g.Listeners) != 1 || g.Listeners[0].Certificates == nil {
		t.Fatalf("the written listener serves no certificate: %+v", g.Listeners)
	}
	if got, err := g.Listeners[0].Certificates.GetCertificate(hello); err != nil || got == nil || got.Leaf.Subject.CommonName != "shared.example" {
		t.Errorf("the written listener: %v, %v", got, err)
	}
	// A disabled one is not served, and with none left the listener needs another source. / 停用的证书不提供；全部停用时
	// 监听需要其他来源。
	if _, err := config.Load([]byte(`{"certificates": [{"cert_file": "` + c.CertFile + `", "key_file": "` + c.KeyFile + `", "disabled": true}],
		"auto_https": {"disable": true}, "listeners": [{"name": "web", "address": ":8443", "tls": {}}]}`)); err == nil ||
		!strings.Contains(err.Error(), "a certificate, a name for acme or on_demand is needed") {
		t.Errorf("all config certificates disabled: %v", err)
	}
	// A certificate that does not load reports where it is written. / 无法加载的证书报告它所在的位置。
	if _, err := compile(t, `{"certificates": [{"cert_file": "/nonexistent.crt", "key_file": "/nonexistent.key"}],
		"routes": [{"match": {"host": ["shared.example"]}, "handler": {"module": "respond"}}]}`); err == nil ||
		!strings.Contains(err.Error(), "certificates[0]") {
		t.Errorf("a config certificate that does not load: %v", err)
	}
}

package admin

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lesismal/fit/config"
	"github.com/lesismal/fit/internal/certtest"
	"github.com/lesismal/fit/observe"
	"github.com/lesismal/fit/runtime"
	"github.com/lesismal/fit/tlsmgr"
)

// postInspect sends body to /tls/inspect, with token when it is not empty.
func postInspect(t *testing.T, f *fixture, token, body string) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest("POST", f.api+"/tls/inspect", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return f.do(t, req)
}

// TestInspectCertificates: POST /tls/inspect answers what each certificate and
// key pair says, and the error of one that does not load without failing the
// others.
func TestInspectCertificates(t *testing.T) {
	f := start(t, doc("v1"), &config.Admin{})
	dir := t.TempDir()
	cert, err := certtest.Write(dir, "a.example", "www.a.example")
	if err != nil {
		t.Fatal(err)
	}
	other, err := certtest.Write(dir, "b.example")
	if err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"certificates":[
		{"cert_file":%q,"key_file":%q},
		{"cert_file":%q,"key_file":%q},
		{"cert_file":%q,"key_file":%q},
		{"cert_file":"","key_file":""}
	]}`, cert.CertFile, cert.KeyFile, cert.CertFile, other.KeyFile, filepath.Join(dir, "none.pem"), other.KeyFile)
	resp, out := postInspect(t, f, "", body)
	if resp.StatusCode != 200 {
		t.Fatalf("POST /tls/inspect: %d %s", resp.StatusCode, out)
	}
	var got struct {
		Certificates []struct {
			CertFile string          `json:"cert_file"`
			KeyFile  string          `json:"key_file"`
			Details  *tlsmgr.Details `json:"details"`
			Error    string          `json:"error"`
		} `json:"certificates"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Certificates) != 4 {
		t.Fatalf("results: %+v", got.Certificates)
	}
	d := got.Certificates[0].Details
	if d == nil || got.Certificates[0].Error != "" {
		t.Fatalf("the valid pair: %+v", got.Certificates[0])
	}
	if strings.Join(d.Names, ",") != "a.example,www.a.example" || d.Subject != "a.example" ||
		d.KeyType != "ECDSA P-256" || d.Chain != 1 || d.Fingerprint != tlsmgr.Fingerprint(cert.Leaf) {
		t.Errorf("details: %+v", d)
	}
	if e := got.Certificates[1].Error; !strings.Contains(e, "does not match") {
		t.Errorf("the key of another certificate: %q", e)
	}
	if e := got.Certificates[2].Error; !strings.Contains(e, "cert_file") {
		t.Errorf("a missing certificate: %q", e)
	}
	if e := got.Certificates[3].Error; !strings.Contains(e, "both needed") {
		t.Errorf("an empty pair: %q", e)
	}
	if got.Certificates[0].CertFile != cert.CertFile || got.Certificates[0].KeyFile != cert.KeyFile {
		t.Errorf("the pair echoed: %+v", got.Certificates[0])
	}
}

// TestInspectCertificatesGet: the same pairs as repeated query fields, which
// a page that may only read uses.
func TestInspectCertificatesGet(t *testing.T) {
	f := start(t, doc("v1"), &config.Admin{})
	dir := t.TempDir()
	cert, err := certtest.Write(dir, "a.example")
	if err != nil {
		t.Fatal(err)
	}
	q := "/tls/inspect?cert_file=" + url.QueryEscape(cert.CertFile) + "&key_file=" + url.QueryEscape(cert.KeyFile)
	resp, out := f.get(t, q)
	if resp.StatusCode != 200 || !strings.Contains(out, `"a.example"`) || !strings.Contains(out, tlsmgr.Fingerprint(cert.Leaf)) {
		t.Fatalf("GET /tls/inspect: %d %s", resp.StatusCode, out)
	}
	if resp, out := f.get(t, "/tls/inspect?cert_file=/a"); resp.StatusCode != 400 || !strings.Contains(out, "needs its key_file") {
		t.Errorf("a pair without a key: %d %s", resp.StatusCode, out)
	}
	if resp, out := f.get(t, "/tls/inspect"); resp.StatusCode != 400 || !strings.Contains(out, "no certificates") {
		t.Errorf("no pairs: %d %s", resp.StatusCode, out)
	}
}

// TestInspectCertificatesBounds: a request without certificates, or with too
// many, is refused; a pair's paths are trimmed.
func TestInspectCertificatesBounds(t *testing.T) {
	f := start(t, doc("v1"), &config.Admin{})
	for _, tt := range []struct {
		name, body, want string
	}{
		{"none", `{"certificates":[]}`, "no certificates"},
		{"too many", func() string {
			items := make([]string, maxInspectCerts+1)
			for i := range items {
				items[i] = `{"cert_file":"/a","key_file":"/b"}`
			}
			return `{"certificates":[` + strings.Join(items, ",") + `]}`
		}(), "at most"},
		{"not json", `{`, "the body"},
	} {
		resp, out := postInspect(t, f, "", tt.body)
		if resp.StatusCode != 400 || !strings.Contains(out, tt.want) {
			t.Errorf("%s: %d %s, want 400 and %q", tt.name, resp.StatusCode, out, tt.want)
		}
	}
	// The paths are trimmed: the answer names them as read. / 路径会去掉首尾空白。
	resp, out := postInspect(t, f, "", `{"certificates":[{"cert_file":" /a.pem ","key_file":" "}]}`)
	if resp.StatusCode != 200 || !strings.Contains(out, `"/a.pem"`) || !strings.Contains(out, "both needed") {
		t.Errorf("trimmed paths: %d %s", resp.StatusCode, out)
	}
}

// TestInspectCertificatesToken: the endpoint is behind the Admin API's token,
// as every endpoint is.
func TestInspectCertificatesToken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(path, []byte("s3cret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := start(t, doc("v1"), &config.Admin{TokenFile: path})
	if resp, out := postInspect(t, f, "", `{"certificates":[{"cert_file":"/a","key_file":"/b"}]}`); resp.StatusCode != 401 {
		t.Errorf("without a token: %d %s", resp.StatusCode, out)
	}
	if resp, out := postInspect(t, f, "s3cret", `{"certificates":[{"cert_file":"/a","key_file":"/b"}]}`); resp.StatusCode != 200 {
		t.Errorf("with the token: %d %s", resp.StatusCode, out)
	}
}

// TestStatusCertificateSource: a served certificate says whether it is one of
// the config's, every TLS listener's, a listener's own or ACME's, and which
// file it is; the fields the workbench shows are filled in.
func TestStatusCertificateSource(t *testing.T) {
	dir := t.TempDir()
	global, err := certtest.Write(dir, "global.example")
	if err != nil {
		t.Fatal(err)
	}
	webOwn, err := certtest.Write(dir, "web.example")
	if err != nil {
		t.Fatal(err)
	}
	apiOwn, err := certtest.Write(dir, "api.example")
	if err != nil {
		t.Fatal(err)
	}
	doc := fmt.Sprintf(`{
  "certificates": [{"cert_file": %q, "key_file": %q}],
  "listeners": [
    {"name": "web", "address": "127.0.0.1:0", "tls": {"certificates": [{"cert_file": %q, "key_file": %q}]}},
    {"name": "api", "address": "127.0.0.1:0", "tls": {"certificates": [{"cert_file": %q, "key_file": %q}]}}
  ]
}`, global.CertFile, global.KeyFile, webOwn.CertFile, webOwn.KeyFile, apiOwn.CertFile, apiOwn.KeyFile)
	f := startEnv(t, doc, &config.Admin{}, runtime.Env{Metrics: observe.NewMetrics()})
	resp, body := f.get(t, "/status")
	if resp.StatusCode != 200 {
		t.Fatalf("GET /status: %d %s", resp.StatusCode, body)
	}
	var st Status
	if err := json.Unmarshal([]byte(body), &st); err != nil {
		t.Fatal(err)
	}
	if len(st.Certs) != 4 {
		t.Fatalf("certificates: %+v", st.Certs)
	}
	byFP := map[string][]certificateState{}
	for _, c := range st.Certs {
		byFP[c.Fingerprint] = append(byFP[c.Fingerprint], c)
	}
	for _, tt := range []struct {
		name, fp, file, source, listener string
	}{
		{"global", tlsmgr.Fingerprint(global.Leaf), global.CertFile, "all", "web"},
		{"web's own", tlsmgr.Fingerprint(webOwn.Leaf), webOwn.CertFile, "listener", "web"},
		{"api's own", tlsmgr.Fingerprint(apiOwn.Leaf), apiOwn.CertFile, "listener", "api"},
	} {
		var found *certificateState
		for i := range byFP[tt.fp] {
			if byFP[tt.fp][i].Listener == tt.listener {
				found = &byFP[tt.fp][i]
			}
		}
		if found == nil {
			t.Errorf("%s: not served on %s", tt.name, tt.listener)
			continue
		}
		if found.Source != tt.source || found.SourceFile != tt.file {
			t.Errorf("%s: source %q file %q, want %q %q", tt.name, found.Source, found.SourceFile, tt.source, tt.file)
		}
	}
	globalCerts := 0
	for _, c := range st.Certs {
		if c.Fingerprint == tlsmgr.Fingerprint(global.Leaf) {
			globalCerts++
		}
		if c.KeyType != "ECDSA P-256" || c.Chain != 1 || c.Subject == "" || c.Issuer == "" || len(c.Fingerprint) != 64 {
			t.Errorf("the fields of %s: %+v", c.Listener, c)
		}
	}
	if globalCerts != 2 {
		t.Errorf("the config's certificate served by %d listeners, want 2", globalCerts)
	}
}

// TestCertSourceACME covers a served certificate that is not a file's: ACME's
// for a listed name, or one obtained during a handshake.
func TestCertSourceACME(t *testing.T) {
	idx := &certSourceIndex{tls: map[string]*config.TLS{
		"web": {ACME: []string{"a.example", "www.a.example"}, OnDemand: true},
		"api": {ACME: []string{"b.example"}},
	}}
	for _, tt := range []struct {
		listener string
		names    []string
		want     string
	}{
		{"web", []string{"a.example"}, "acme"},
		{"web", []string{"A.Example."}, "acme"},
		{"web", []string{"other.example"}, "on_demand"},
		{"api", []string{"b.example"}, "acme"},
		{"none", []string{"a.example"}, ""},
	} {
		if got := idx.source(tt.listener, "unknown", tt.names); got.Scope != tt.want {
			t.Errorf("source(%s, %v) = %q, want %q", tt.listener, tt.names, got.Scope, tt.want)
		}
	}
}

package admin

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	fib "github.com/lesismal/fib"
	"golang.org/x/crypto/bcrypt"

	"github.com/lesismal/fit/config"
	"github.com/lesismal/fit/module"
	"github.com/lesismal/fit/observe"
)

func init() {
	module.RegisterAdmin(module.AdminExtension{
		Capability: "test_extension",
		Endpoints: []module.AdminEndpoint{{Pattern: "GET /test-extension", Handler: func(*fib.Engine) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("from the extension")) })
		}}},
		Metrics: func(w observe.MetricWriter, _ *fib.Engine) {
			w.Family("fit_test_extension", "gauge", "A test extension's metric.")
			w.Sample("fit_test_extension", 7)
		},
	})
}

// TestAdminExtension checks that what a module package registers is served
// behind the API's token, listed among the capabilities and scraped.
func TestAdminExtension(t *testing.T) {
	file := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(file, []byte("secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := start(t, doc("v1"), &config.Admin{TokenFile: file})
	if resp, _ := f.get(t, "/test-extension"); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("without the token: %d", resp.StatusCode)
	}
	get := func(path string) string {
		req, _ := http.NewRequest("GET", f.api+path, nil)
		req.Header.Set("Authorization", "Bearer secret")
		resp, body := f.do(t, req)
		if resp.StatusCode != 200 {
			t.Fatalf("GET %s: %d %s", path, resp.StatusCode, body)
		}
		return body
	}
	if body := get("/test-extension"); body != "from the extension" {
		t.Fatalf("GET /test-extension: %q", body)
	}
	if body := get("/node"); !strings.Contains(body, `"test_extension"`) {
		t.Fatalf("GET /node lacks the capability: %s", body)
	}
	if body := get("/metrics"); !strings.Contains(body, "fit_test_extension 7") {
		t.Fatalf("GET /metrics lacks the metric")
	}
}

// TestHashPassword checks POST /hash-password.
func TestHashPassword(t *testing.T) {
	f := start(t, doc("v1"), &config.Admin{})
	post := func(body string) (*http.Response, string) {
		req, _ := http.NewRequest("POST", f.api+"/hash-password", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		return f.do(t, req)
	}
	resp, body := post(`{"password": "s3cret"}`)
	var got struct{ Hash string }
	if err := json.Unmarshal([]byte(body), &got); resp.StatusCode != 200 || err != nil || resp.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %s", resp.StatusCode, body)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(got.Hash), []byte("s3cret")); err != nil {
		t.Fatalf("the hash %q: %v", got.Hash, err)
	}
	for _, bad := range []string{`{"password": ""}`, `{"password": "` + strings.Repeat("x", 73) + `"}`, `x`} {
		if resp, body := post(bad); resp.StatusCode != 400 {
			t.Fatalf("%s: %d %s", bad, resp.StatusCode, body)
		}
	}
}

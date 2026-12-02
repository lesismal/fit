package adminclient

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestRequestErrors: a base URL no request can be made to, and an answer
// cut short of the length it gave.
func TestRequestErrors(t *testing.T) {
	bad := &Client{client: &http.Client{}, baseURL: "http://bad host"}
	if _, _, err := bad.Do(http.MethodGet, "/config/check", nil, ""); err == nil || !strings.Contains(err.Error(), "invalid character") {
		t.Errorf("bad URL: %v", err)
	}

	cut := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		_, _ = w.Write([]byte(`{"version":`))
	}))
	t.Cleanup(cut.Close)
	api := &Client{client: &http.Client{Timeout: 5 * time.Second}, baseURL: cut.URL}
	defer api.Close()
	if _, _, err := api.Do(http.MethodGet, "/config/check", nil, ""); err == nil || !strings.Contains(err.Error(), "reading the Admin API's answer") {
		t.Errorf("cut answer: %v", err)
	}
	if api.HTTPClient() == nil || api.Token() != "" {
		t.Error("client or token")
	}
}

// TestAdminOf reads admin from a config's JSON, and says what is wrong.
func TestAdminOf(t *testing.T) {
	a, err := AdminOf([]byte(`{"admin": {"address": ":2019", "token_file": "t"}, "routes": []}`))
	if err != nil || a.Address != ":2019" || a.TokenFile != "t" {
		t.Errorf("%+v %v", a, err)
	}
	for in, want := range map[string]string{
		`[]`:                        "not a JSON object",
		`{`:                         "unexpected end",
		`{"routes": []}`:            "sets no admin",
		`{"admin": {"address": 1}}`: "admin: json",
	} {
		if _, err := AdminOf([]byte(in)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", in, err)
		}
	}
}

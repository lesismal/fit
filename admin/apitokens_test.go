package admin

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lesismal/fit/admin/store"
	"github.com/lesismal/fit/config"
	"github.com/lesismal/fit/internal/apitoken"
	"github.com/lesismal/fit/observe"
	"github.com/lesismal/fit/runtime"
)

// issueAPIToken makes a token through the Admin API, with auth as the
// Authorization header it sends, or none when it is "".
func issueAPIToken(t *testing.T, f *fixture, auth, body string) (int, apiTokenIssued) {
	t.Helper()
	req, _ := http.NewRequest("POST", f.api+"/api-tokens", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if auth != "" {
		req.Header.Set("Authorization", "Bearer "+auth)
	}
	resp, out := f.do(t, req)
	var made apiTokenIssued
	if resp.StatusCode == http.StatusOK {
		if err := json.Unmarshal([]byte(out), &made); err != nil {
			t.Fatalf("the issued token: %v: %s", err, out)
		}
	}
	return resp.StatusCode, made
}

// withToken sends a request to path with a bearer token.
func withToken(t *testing.T, f *fixture, method, path, token string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(method, f.api+path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, _ := f.do(t, req)
	return resp
}

// TestAPITokens checks the whole life of a token: the API open without one,
// issuing, the requests it is then asked of, its listing, its expiry and its
// revocation, which opens the API again when it was the last.
func TestAPITokens(t *testing.T) {
	f := start(t, doc("v1"), &config.Admin{})
	if resp, body := f.get(t, "/config"); resp.StatusCode != http.StatusOK {
		t.Fatalf("without a token: %d %s", resp.StatusCode, body)
	}

	code, made := issueAPIToken(t, f, "", `{"name":"ci","note":"deploy","ttl":"720h"}`)
	if code != http.StatusOK {
		t.Fatalf("issue: %d", code)
	}
	if !strings.HasPrefix(made.Token, apitoken.Prefix) || made.ID == "" || made.Name != "ci" || made.Note != "deploy" {
		t.Fatalf("issued %+v", made)
	}
	if made.ExpiresAt <= time.Now().Unix() {
		t.Errorf("the token expires at %d", made.ExpiresAt)
	}

	// A token exists: every request asks for one now, and the right one is
	// accepted.
	if resp, _ := f.get(t, "/config"); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("without a token now: %d", resp.StatusCode)
	}
	if resp := withToken(t, f, "GET", "/config", "wrong"); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("a wrong token: %d", resp.StatusCode)
	}
	if resp := withToken(t, f, "GET", "/config", made.Token); resp.StatusCode != http.StatusOK {
		t.Errorf("the token: %d", resp.StatusCode)
	}

	// The list has it, the last use recorded, and no store.
	var list apiTokensBody
	req, _ := http.NewRequest("GET", f.api+"/api-tokens", nil)
	req.Header.Set("Authorization", "Bearer "+made.Token)
	r, out := f.do(t, req)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("list: %d %s", r.StatusCode, out)
	}
	if err := json.Unmarshal([]byte(out), &list); err != nil {
		t.Fatalf("list: %v: %s", err, out)
	}
	if len(list.Tokens) != 1 || list.Tokens[0].ID != made.ID || list.Tokens[0].LastUsed == 0 {
		t.Fatalf("the list: %s", out)
	}
	if list.Store || list.TokenFile || !list.Enforced {
		t.Errorf("store %v, token_file %v, enforced %v", list.Store, list.TokenFile, list.Enforced)
	}

	// The expiry: one in the past, both, and a bad lifetime are refused;
	// a lifetime is kept.
	for _, tt := range []struct {
		body   string
		status int
	}{
		{`{"expires_at": 1}`, http.StatusBadRequest},
		{`{"expires_at": 1, "ttl": "1h"}`, http.StatusBadRequest},
		{`{"ttl": "nonsense"}`, http.StatusBadRequest},
		{`{"ttl": "1h"}`, http.StatusOK},
	} {
		req, _ := http.NewRequest("PATCH", f.api+"/api-tokens/"+made.ID, strings.NewReader(tt.body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+made.Token)
		if resp, out := f.do(t, req); resp.StatusCode != tt.status {
			t.Errorf("PATCH %s: %d %s", tt.body, resp.StatusCode, out)
		}
	}
	req, _ = http.NewRequest("GET", f.api+"/api-tokens", nil)
	req.Header.Set("Authorization", "Bearer "+made.Token)
	if _, out := f.do(t, req); !strings.Contains(out, `"expires_at"`) {
		t.Errorf("the list after a change: %s", out)
	}

	// Revoking is immediate: the revoked token is refused while another
	// remains, and with none left the API is open again.
	code, other := issueAPIToken(t, f, made.Token, `{"name":"other"}`)
	if code != http.StatusOK {
		t.Fatalf("the second token: %d", code)
	}
	if resp := withToken(t, f, "DELETE", "/api-tokens/"+made.ID, made.Token); resp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE: %d", resp.StatusCode)
	}
	if resp := withToken(t, f, "GET", "/config", made.Token); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("the revoked token: %d", resp.StatusCode)
	}
	if resp := withToken(t, f, "GET", "/config", other.Token); resp.StatusCode != http.StatusOK {
		t.Errorf("the other token: %d", resp.StatusCode)
	}
	if resp := withToken(t, f, "DELETE", "/api-tokens/"+other.ID, "wrong"); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("a revocation without a valid token: %d", resp.StatusCode)
	}
	if resp := withToken(t, f, "DELETE", "/api-tokens/"+other.ID, other.Token); resp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE the last: %d", resp.StatusCode)
	}
	if resp, body := f.get(t, "/config"); resp.StatusCode != http.StatusOK {
		t.Errorf("after the last token: %d %s", resp.StatusCode, body)
	}
}

// TestAPITokenExpiry checks that an expired token is refused and listed as
// expired.
func TestAPITokenExpiry(t *testing.T) {
	f := start(t, doc("v1"), &config.Admin{})
	_, made := issueAPIToken(t, f, "", `{"name":"short","ttl":"1h"}`)
	// Past its expiry, as a clock past it would find it.
	ts := f.configs.tokenSet()
	ts.mu.Lock()
	records := ts.records()
	records[0].ExpiresAt = time.Now().Add(-time.Minute).Unix()
	ts.set(records)
	ts.mu.Unlock()
	if resp := withToken(t, f, "GET", "/config", made.Token); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("an expired token: %d", resp.StatusCode)
	}
	if list := ts.list(); len(list) != 1 || !list[0].Expired {
		t.Fatalf("the list: %+v", list)
	}
}

// TestAPITokensStore checks that the store keeps the tokens: one written
// before fit starts is accepted at once, and a change is written to the
// section, for the next start.
func TestAPITokensStore(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Create(filepath.Join(dir, "fit.store"), "pw")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Write([]byte("{}")); err != nil {
		t.Fatal(err)
	}
	kept := apitoken.New()
	section, _ := json.Marshal(apiTokenSection{Version: apiTokensVersion, Tokens: []apiTokenRecord{{ID: kept.ID, Name: "kept", Hash: kept.Hash(), CreatedAt: time.Now().Unix()}}})
	if err := st.SetSection(SectionAPITokens, section); err != nil {
		t.Fatal(err)
	}
	env := runtime.Env{Metrics: observe.NewMetrics()}
	before := func(cs *Configs) { cs.UseSealer(st) }

	f := startEnv(t, doc("v1"), &config.Admin{}, env, before)
	if resp := withToken(t, f, "GET", "/config", kept.String()); resp.StatusCode != http.StatusOK {
		t.Fatalf("the kept token: %d", resp.StatusCode)
	}
	if resp, _ := f.get(t, "/config"); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("without a token: %d", resp.StatusCode)
	}
	code, made := issueAPIToken(t, f, kept.String(), `{"name":"new","note":"a second"}`)
	if code != http.StatusOK {
		t.Fatalf("issue: %d", code)
	}
	// The change is in the store, both tokens in it.
	var saved apiTokenSection
	if err := json.Unmarshal(st.Section(SectionAPITokens), &saved); err != nil {
		t.Fatalf("the section: %v", err)
	}
	if saved.Version != apiTokensVersion || len(saved.Tokens) != 2 {
		t.Fatalf("the section: %+v", saved)
	}
	// A fresh Configs over the same store loads both, as a restart would.
	f2 := startEnv(t, doc("v2"), &config.Admin{}, runtime.Env{Metrics: observe.NewMetrics()}, before)
	for _, tok := range []string{kept.String(), made.Token} {
		if resp := withToken(t, f2, "GET", "/config", tok); resp.StatusCode != http.StatusOK {
			t.Errorf("after the restart, a token: %d", resp.StatusCode)
		}
	}
	if resp := withToken(t, f2, "DELETE", "/api-tokens/"+made.ID, kept.String()); resp.StatusCode != http.StatusOK {
		t.Errorf("revoke: %d", resp.StatusCode)
	}
	if err := json.Unmarshal(st.Section(SectionAPITokens), &saved); err != nil || len(saved.Tokens) != 1 {
		t.Errorf("the section after a revocation: %v, %+v", err, saved)
	}
}

// TestAPITokensBesideTokenFile checks that the file's token and an issued
// one are both accepted, and that the file's token still asks every request
// for one after the issued token is revoked.
func TestAPITokensBesideTokenFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(file, []byte("s3cret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := start(t, doc("v1"), &config.Admin{TokenFile: file})
	req, _ := http.NewRequest("GET", f.api+"/api-tokens", nil)
	req.Header.Set("Authorization", "Bearer s3cret")
	resp, body := f.do(t, req)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, `"token_file":true`) || !strings.Contains(body, `"enforced":true`) || !strings.Contains(body, `"tokens":[]`) {
		t.Fatalf("the list with a token_file: %d %s", resp.StatusCode, body)
	}
	if code, made := issueAPIToken(t, f, "s3cret", `{"name":"one"}`); code != http.StatusOK {
		t.Fatalf("issue: %d", code)
	} else if resp := withToken(t, f, "GET", "/config", made.Token); resp.StatusCode != http.StatusOK {
		t.Errorf("the issued token: %d", resp.StatusCode)
	}
	if resp := withToken(t, f, "GET", "/config", "s3cret"); resp.StatusCode != http.StatusOK {
		t.Errorf("the file's token: %d", resp.StatusCode)
	}
	for _, tok := range f.configs.tokens.list() {
		if resp := withToken(t, f, "DELETE", "/api-tokens/"+tok.ID, "s3cret"); resp.StatusCode != http.StatusOK {
			t.Fatalf("revoke: %d", resp.StatusCode)
		}
	}
	if resp := withToken(t, f, "GET", "/config", "s3cret"); resp.StatusCode != http.StatusOK {
		t.Errorf("the file's token after the revocation: %d", resp.StatusCode)
	}
	if resp, _ := f.get(t, "/config"); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("without a token, a token_file set: %d", resp.StatusCode)
	}
}

// TestAPITokensUnkept checks a change the store refuses: it changes
// nothing, and a second load does not read the tokens again.
func TestAPITokensUnkept(t *testing.T) {
	var bad apiTokens
	if err := bad.load([]byte("not JSON"), nil); err == nil {
		t.Error("a load of a section that is not JSON: no error")
	}
	var ts apiTokens
	refused := errors.New("the disk")
	if err := ts.load(nil, func([]byte) error { return refused }); err != nil {
		t.Fatal(err)
	}
	if err := ts.load([]byte("not JSON"), nil); err != nil {
		t.Fatalf("the second load: %v", err)
	}
	if _, err := ts.issue(apiTokenIssueReq{Name: "one"}); !errors.Is(err, refused) {
		t.Fatalf("a change the store refused: %v", err)
	}
	if ts.len() != 0 {
		t.Errorf("the refused change kept %d tokens", ts.len())
	}
}

// TestAPITokenSection checks what the store's section may say.
func TestAPITokenSection(t *testing.T) {
	tok := apitoken.New()
	good := fmt.Sprintf(`{"version":1,"tokens":[{"id":%q,"name":"one","hash":%q,"created_at":1}]}`, tok.ID, tok.Hash())
	if records, err := parseAPITokenSection([]byte(good)); err != nil || len(records) != 1 {
		t.Fatalf("the section: %v, %d records", err, len(records))
	}
	if records, err := parseAPITokenSection(nil); err != nil || records != nil {
		t.Fatalf("no section: %v, %d records", err, len(records))
	}
	bad := func(tokens string) string { return `{"tokens":[` + tokens + `]}` }
	entry := func(id, name, hash string) string {
		return fmt.Sprintf(`{"id":%q,"name":%q,"hash":%q}`, id, name, hash)
	}
	for _, tt := range []struct{ name, data string }{
		{"not JSON", `nope`},
		{"a newer version", `{"version":2,"tokens":[]}`},
		{"an empty ID", bad(entry("", "one", tok.Hash()))},
		{"an upper-case ID", bad(entry(strings.ToUpper(tok.ID), "one", tok.Hash()))},
		{"no name", bad(entry(tok.ID, "", tok.Hash()))},
		{"a long name", bad(entry(tok.ID, strings.Repeat("x", apitoken.MaxName+1), tok.Hash()))},
		{"a control character", bad(entry(tok.ID, "one\ttwo", tok.Hash()))},
		{"a long note", `{"tokens":[{"id":"` + tok.ID + `","name":"one","hash":"` + tok.Hash() + `","note":"` + strings.Repeat("x", apitoken.MaxNote+1) + `"}]}`},
		{"a short hash", bad(entry(tok.ID, "one", "abcd"))},
		{"a negative time", `{"tokens":[{"id":"` + tok.ID + `","name":"one","hash":"` + tok.Hash() + `","created_at":-1}]}`},
		{"the same ID twice", bad(entry(tok.ID, "one", tok.Hash()) + "," + entry(tok.ID, "two", tok.Hash()))},
		{"too many", func() string {
			var b strings.Builder
			for i := 0; i <= apitoken.MaxTokens; i++ {
				tok := apitoken.New()
				if i > 0 {
					b.WriteByte(',')
				}
				b.WriteString(entry(tok.ID, "one", tok.Hash()))
			}
			return bad(b.String())
		}()},
	} {
		if _, err := parseAPITokenSection([]byte(tt.data)); err == nil {
			t.Errorf("%s: read without an error", tt.name)
		}
	}
}

// TestAPITokenLimits checks what issuing refuses, and the bounds of the
// tokens kept, without a server.
func TestAPITokenLimits(t *testing.T) {
	var ts apiTokens
	for _, req := range []apiTokenIssueReq{
		{Name: ""},
		{Name: "   "},
		{Name: strings.Repeat("x", apitoken.MaxName+1)},
		{Name: "one\ttwo"},
		{Name: "one", Note: strings.Repeat("x", apitoken.MaxNote+1)},
		{Name: "one", TTL: "nonsense"},
		{Name: "one", ExpiresAt: 1},
		{Name: "one", ExpiresAt: 1, TTL: "1h"},
		{Name: "one", ExpiresAt: -1},
	} {
		if _, err := ts.issue(req); !errors.Is(err, errBadAPIToken) {
			t.Errorf("issue %+v: %v", req, err)
		}
	}
	records := make([]apiTokenRecord, apitoken.MaxTokens)
	for i := range records {
		t := apitoken.New()
		records[i] = apiTokenRecord{ID: t.ID, Name: "one", Hash: t.Hash()}
	}
	ts.set(records)
	if _, err := ts.issue(apiTokenIssueReq{Name: "one"}); !errors.Is(err, errBadAPIToken) {
		t.Errorf("the last token: %v", err)
	}
	if _, ok := ts.get("no such id"); ok {
		t.Error("get found a token that is not there")
	}
	if err := ts.revoke("no such id"); !errors.Is(err, errAPITokenNotFound) {
		t.Errorf("a revocation of nothing: %v", err)
	}
	if _, err := ts.setExpiry("no such id", apiTokenExpiryReq{TTL: "1h"}); !errors.Is(err, errAPITokenNotFound) {
		t.Errorf("an expiry of nothing: %v", err)
	}
}

// TestAPITokensErrors checks what the endpoints answer to a request they
// cannot answer: a body that is not JSON, an ID that is no token's, and a
// change the store refuses.
func TestAPITokensErrors(t *testing.T) {
	f := start(t, doc("v1"), &config.Admin{})
	req, _ := http.NewRequest("POST", f.api+"/api-tokens", strings.NewReader("{"))
	req.Header.Set("Content-Type", "application/json")
	if resp, body := f.do(t, req); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("a body that is not JSON: %d %s", resp.StatusCode, body)
	}
	for _, tt := range []struct{ method, body string }{{"PATCH", `{"ttl":"1h"}`}, {"DELETE", ""}} {
		req, _ := http.NewRequest(tt.method, f.api+"/api-tokens/no-such-token", strings.NewReader(tt.body))
		req.Header.Set("Content-Type", "application/json")
		if resp, body := f.do(t, req); resp.StatusCode != http.StatusNotFound {
			t.Errorf("%s an ID that is no token's: %d %s", tt.method, resp.StatusCode, body)
		}
	}
	req, _ = http.NewRequest("PATCH", f.api+"/api-tokens/no-such-token", strings.NewReader("{"))
	req.Header.Set("Content-Type", "application/json")
	if resp, body := f.do(t, req); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("a PATCH that is not JSON: %d %s", resp.StatusCode, body)
	}
	// A change the store refuses is answered 500, and nothing is kept.
	ts := f.configs.tokenSet()
	ts.mu.Lock()
	ts.save = func([]byte) error { return errors.New("the disk") }
	ts.mu.Unlock()
	if code, _ := issueAPIToken(t, f, "", `{"name":"one"}`); code != http.StatusInternalServerError {
		t.Errorf("a change the store refused: %d", code)
	}
	if ts.len() != 0 {
		t.Errorf("the refused change kept %d tokens", ts.len())
	}
}

// TestConsoleAPITokens checks the workbench's own way to them: a token made
// through the console's Account page's endpoint is accepted by the Admin
// API at once, and a revocation is too.
func TestConsoleAPITokens(t *testing.T) {
	f := startConsole(t, &config.Console{})
	b := f.browser(t)
	if code := b.login("ada", "pw"); code != http.StatusOK {
		t.Fatalf("login: %d", code)
	}
	code, body, _ := b.do("GET", "/api/m/admin/api-tokens", "")
	if code != http.StatusOK || !strings.Contains(body, `"tokens":[]`) || !strings.Contains(body, `"store":false`) {
		t.Fatalf("the empty list: %d %s", code, body)
	}
	code, body, _ = b.do("POST", "/api/m/admin/api-tokens", `{"name":"cli","ttl":"1h"}`)
	var made apiTokenIssued
	if code != http.StatusOK || json.Unmarshal([]byte(body), &made) != nil || made.Token == "" {
		t.Fatalf("issue: %d %s", code, body)
	}
	code, body, _ = b.do("POST", "/api/m/admin/api-tokens", `{"name":"keep"}`)
	var other apiTokenIssued
	if code != http.StatusOK || json.Unmarshal([]byte(body), &other) != nil || other.Token == "" {
		t.Fatalf("a second issue: %d %s", code, body)
	}
	if resp, _ := f.get(t, "/config"); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("the Admin API without a token: %d", resp.StatusCode)
	}
	if resp := withToken(t, f.fixture, "GET", "/config", made.Token); resp.StatusCode != http.StatusOK {
		t.Errorf("the Admin API with the token: %d", resp.StatusCode)
	}
	if code, body, _ := b.do("DELETE", "/api/m/admin/api-tokens/"+made.ID, ""); code != http.StatusOK {
		t.Fatalf("revoke: %d %s", code, body)
	}
	if resp := withToken(t, f.fixture, "GET", "/config", made.Token); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("the revoked token: %d", resp.StatusCode)
	}
}

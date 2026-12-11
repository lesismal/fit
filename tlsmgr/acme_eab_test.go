package tlsmgr

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/lesismal/fit/config"
	"github.com/lesismal/fit/internal/pebbletest"
)

// eabTestKey is an HMAC key as the CAs write it: base64url, unpadded.
var eabTestKey = base64.RawURLEncoding.EncodeToString([]byte("fit's external account binding test key"))

// eabJWS decodes an externalAccountBinding member of a registration's
// payload: its protected header, the base64url strings the signature covers
// and the signature.
func eabJWS(t *testing.T, v any) (protected map[string]any, protectedB64, payloadB64 string, signature []byte) {
	t.Helper()
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("externalAccountBinding is %T, not an object", v)
	}
	str := func(name string) string {
		s, ok := m[name].(string)
		if !ok {
			t.Fatalf("externalAccountBinding.%s is %T, not a string", name, m[name])
		}
		return s
	}
	protectedB64, payloadB64 = str("protected"), str("payload")
	rawProtected, err := base64.RawURLEncoding.DecodeString(protectedB64)
	if err != nil {
		t.Fatalf("the protected header is not base64url: %v", err)
	}
	if err := json.Unmarshal(rawProtected, &protected); err != nil {
		t.Fatalf("the protected header: %v", err)
	}
	if signature, err = base64.RawURLEncoding.DecodeString(str("signature")); err != nil {
		t.Fatalf("the signature is not base64url: %v", err)
	}
	return protected, protectedB64, payloadB64, signature
}

// TestACMEExternalAccountBinding: with acme.external_account_binding, the
// account's registration carries it, signed with the decoded HMAC key over
// the account's own key; without it, the registration carries none.
func TestACMEExternalAccountBinding(t *testing.T) {
	ca := newFakeCA(t)
	var l logLines
	c := &config.ACME{Directory: ca.directory(), CAFile: ca.caFile,
		ExternalAccountBinding: &config.ExternalAccountBinding{KID: "kid-1", HMACKey: eabTestKey}}
	a := testACME(t, c, &l)
	if _, err := a.account(context.Background()); err != nil {
		t.Fatalf("registering: %v", err)
	}
	accts := ca.accountPayloads()
	if len(accts) != 1 {
		t.Fatalf("%d account requests, want 1", len(accts))
	}
	raw, ok := accts[0]["externalAccountBinding"]
	if !ok {
		t.Fatal("the registration carries no externalAccountBinding")
	}
	protected, protectedB64, payloadB64, signature := eabJWS(t, raw)
	if protected["alg"] != "HS256" || protected["kid"] != "kid-1" {
		t.Errorf("protected header %v, want alg HS256 and kid kid-1", protected)
	}
	if want := ca.srv.URL + "/account"; protected["url"] != want {
		t.Errorf("protected url %v, want the newAccount URL %s", protected["url"], want)
	}
	key, err := c.ExternalAccountBinding.Key()
	if err != nil {
		t.Fatal(err)
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(protectedB64 + "." + payloadB64))
	if !hmac.Equal(mac.Sum(nil), signature) {
		t.Error("the binding's signature is not the HMAC of the account key")
	}
	// The key the binding signs is the account's own JWK.
	payload, err := base64.RawURLEncoding.DecodeString(payloadB64)
	if err != nil {
		t.Fatalf("the payload is not base64url: %v", err)
	}
	var jwk map[string]any
	if err := json.Unmarshal(payload, &jwk); err != nil || jwk["kty"] == nil {
		t.Errorf("the binding's payload is %q, not a JWK", payload)
	}

	var l2 logLines
	b := testACME(t, &config.ACME{Directory: ca.directory(), CAFile: ca.caFile}, &l2)
	if _, err := b.account(context.Background()); err != nil {
		t.Fatalf("registering without a binding: %v", err)
	}
	accts = ca.accountPayloads()
	if len(accts) != 2 {
		t.Fatalf("%d account requests, want 2", len(accts))
	}
	if v, ok := accts[1]["externalAccountBinding"]; ok {
		t.Errorf("a registration without acme.external_account_binding carries one: %v", v)
	}
}

// TestACMEExternalAccountBindingBadKey: a key that is not base64url is
// refused when the ACME is made, not when the CA first asked.
func TestACMEExternalAccountBindingBadKey(t *testing.T) {
	c := &config.ACME{ExternalAccountBinding: &config.ExternalAccountBinding{KID: "kid-1", HMACKey: "not base64!"}}
	a, err := newACME(c, nil, nil)
	if err == nil {
		a.Close()
		t.Fatal("an HMAC key that is not base64url is taken")
	}
	if !strings.Contains(err.Error(), "hmac_key") {
		t.Errorf("error %q does not name hmac_key", err)
	}
}

// TestPebbleExternalAccountBinding obtains a certificate from a Pebble that
// requires external account binding, and has none come without it.
func TestPebbleExternalAccountBinding(t *testing.T) {
	port := pebbletest.FreePort(t)
	p := pebbletest.Start(t, pebbletest.Options{HTTPPort: port, EABKID: "fit-kid", EABKey: eabTestKey})
	var l logLines
	a := testACME(t, &config.ACME{Directory: p.Directory, CAFile: p.CAFile, Challenges: []string{"http-01"},
		ExternalAccountBinding: &config.ExternalAccountBinding{KID: "fit-kid", HMACKey: eabTestKey}}, &l)
	serveHTTP01(t, a, port)
	a.start()
	a.Manage([]string{"eab.fit.test"})
	t.Cleanup(func() { l.mu.Lock(); t.Log(strings.Join(l.lines, "\n")); l.mu.Unlock() })
	eventually(t, 30*time.Second, "a certificate with external account binding", func() bool {
		return a.Certificate("eab.fit.test") != nil
	})

	var l2 logLines
	b := testACME(t, &config.ACME{Directory: p.Directory, CAFile: p.CAFile, Challenges: []string{"http-01"}}, &l2)
	b.start()
	b.Manage([]string{"noeab.fit.test"})
	t.Cleanup(func() { l2.mu.Lock(); t.Log(strings.Join(l2.lines, "\n")); l2.mu.Unlock() })
	eventually(t, 30*time.Second, "the registration refused", func() bool { return l2.count("registering the account") > 0 })
	if b.Certificate("noeab.fit.test") != nil {
		t.Error("a certificate came without external account binding")
	}
}

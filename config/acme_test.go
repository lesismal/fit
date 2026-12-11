package config

import (
	"encoding/base64"
	"strings"
	"testing"
)

// eabDocument is a config with acme.external_account_binding as written.
func eabDocument(binding string) string {
	return `{"listeners": [{"name": "web", "address": ":80"}], "acme": {"external_account_binding": ` + binding + `}}`
}

// errorsOf returns Load's errors, which must be config errors.
func errorsOf(t *testing.T, doc string) Errors {
	t.Helper()
	_, err := Load([]byte(doc))
	if err == nil {
		t.Fatal("Load succeeded")
	}
	errs, ok := err.(Errors)
	if !ok {
		t.Fatalf("error is %T, not Errors", err)
	}
	return errs
}

// TestACMEExternalAccountBindingErrors: the binding needs a key identifier
// and an HMAC key, the key base64url, each reported at its path.
func TestACMEExternalAccountBindingErrors(t *testing.T) {
	for _, tt := range []struct {
		name, binding, path, msg string
	}{
		{"without kid", `{"kid": "", "hmac_key": "MDEyMzQ1Njc4OWFiY2RlZg"}`, "acme.external_account_binding.kid",
			"external_account_binding needs kid, the key identifier the CA gives"},
		{"without hmac_key", `{"kid": "kid-1", "hmac_key": ""}`, "acme.external_account_binding.hmac_key",
			"external_account_binding needs hmac_key, the HMAC key the CA gives"},
		{"hmac_key not base64", `{"kid": "kid-1", "hmac_key": "not base64!"}`, "acme.external_account_binding.hmac_key",
			`hmac_key is not base64url: "not base64!"`},
		{"kid left out", `{"hmac_key": "MDEyMzQ1Njc4OWFiY2RlZg"}`, "acme.external_account_binding.kid",
			"missing required field"},
		{"hmac_key left out", `{"kid": "kid-1"}`, "acme.external_account_binding.hmac_key",
			"missing required field"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			errs := errorsOf(t, eabDocument(tt.binding))
			if len(errs) != 1 {
				t.Fatalf("errors: %v, want one at %s", errs, tt.path)
			}
			if errs[0].Path != tt.path || !strings.Contains(errs[0].Msg, tt.msg) {
				t.Errorf("%s: %s, want %s: %s", errs[0].Path, errs[0].Msg, tt.path, tt.msg)
			}
		})
	}
}

// TestACMEExternalAccountBindingKey: the HMAC key is decoded as the CAs
// write it, base64url with its padding or without, and a standard base64 one
// is taken too.
func TestACMEExternalAccountBindingKey(t *testing.T) {
	raw := []byte("fit's external account binding key!")
	encodings := []string{
		base64.RawURLEncoding.EncodeToString(raw),
		base64.URLEncoding.EncodeToString(raw),
		base64.RawStdEncoding.EncodeToString(raw),
		base64.StdEncoding.EncodeToString(raw),
		" " + base64.RawURLEncoding.EncodeToString(raw) + "\n",
	}
	for _, s := range encodings {
		b := &ExternalAccountBinding{KID: "kid-1", HMACKey: s}
		key, err := b.Key()
		if err != nil {
			t.Errorf("%q: %v", s, err)
			continue
		}
		if string(key) != string(raw) {
			t.Errorf("%q: %q, want %q", s, key, raw)
		}
	}
	if _, err := (&ExternalAccountBinding{HMACKey: ""}).Key(); err == nil {
		t.Error("an empty key decodes")
	}
}

// TestACMEExternalAccountBindingConfig: a binding written with a kid and an
// HMAC key loads as written, and the marshaled config keeps it.
func TestACMEExternalAccountBindingConfig(t *testing.T) {
	key := base64.RawURLEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
	c, err := Load([]byte(eabDocument(`{"kid": "kid-1", "hmac_key": "` + key + `"}`)))
	if err != nil {
		t.Fatal(err)
	}
	if c.ACME == nil || c.ACME.ExternalAccountBinding == nil {
		t.Fatal("the binding is not in the config")
	}
	if b := c.ACME.ExternalAccountBinding; b.KID != "kid-1" || b.HMACKey != key {
		t.Errorf("%+v, want kid-1 and %s", b, key)
	}
	if _, err := c.ACME.ExternalAccountBinding.Key(); err != nil {
		t.Error(err)
	}
	if c.ACME.ExternalAccountBinding.At.Field("kid").Path() == "" {
		t.Error("the binding's key identifier does not know its path")
	}
}

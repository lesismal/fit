package apitoken

import (
	"encoding/base64"
	"encoding/hex"
	"strings"
	"testing"
)

// TestNew checks what a token is: its prefix, a 16 hex digit ID, a 32-byte
// secret in unpadded base64url, and a hash of the whole string that is not
// the token.
func TestNew(t *testing.T) {
	a, b := New(), New()
	if a.ID == b.ID || a.String() == b.String() {
		t.Fatalf("two tokens are the same: %q, %q", a.String(), b.String())
	}
	if !ValidID(a.ID) {
		t.Errorf("the ID %q is not 16 lowercase hex digits", a.ID)
	}
	rest, ok := strings.CutPrefix(a.String(), Prefix)
	if !ok {
		t.Fatalf("%q does not start with %q", a.String(), Prefix)
	}
	id, enc, dot := strings.Cut(rest, ".")
	if !dot || id != a.ID {
		t.Fatalf("%q does not hold its ID", a.String())
	}
	secret, err := base64.RawURLEncoding.DecodeString(enc)
	if err != nil || len(secret) != SecretSize {
		t.Fatalf("the secret: %d bytes, %v", len(secret), err)
	}
	if strings.Contains(enc, "=") {
		t.Errorf("the secret is written in padded base64url: %q", enc)
	}
	if h := a.Hash(); len(h) != 2*32 {
		t.Errorf("the hash %q is not 32 bytes in hex", h)
	} else if _, err := hex.DecodeString(h); err != nil {
		t.Errorf("the hash %q: %v", h, err)
	}
	if got, want := a.Hash(), (Token{ID: a.ID, secret: a.secret}).Hash(); got != want {
		t.Errorf("the hash is not the same for the same token: %q, %q", got, want)
	}
	if a.Hash() == a.String() {
		t.Error("the hash is the token")
	}
}

func TestHashOf(t *testing.T) {
	tok := Prefix + "0123456789abcdef.abcdefghijklmnopqrstuv"
	if HashOf(tok) != HashOf(tok) {
		t.Fatal("the same token hashes differently")
	}
	if HashOf(tok) == HashOf(tok+"x") {
		t.Fatal("two tokens hash alike")
	}
	if h := HashOf(tok); len(h) != 32 {
		t.Fatalf("the hash is %d bytes", len(h))
	}
}

func TestValidID(t *testing.T) {
	for _, tt := range []struct {
		id string
		ok bool
	}{
		{"0123456789abcdef", true},
		{"0123456789ABCDEF", false},
		{"0123456789abcde", false},
		{"0123456789abcdef0", false},
		{"0123456789abcdeg", false},
		{"", false},
	} {
		if got := ValidID(tt.id); got != tt.ok {
			t.Errorf("ValidID(%q) = %v", tt.id, got)
		}
	}
}

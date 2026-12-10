package tlsmgr

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lesismal/fit/internal/certtest"
)

// TestInspect checks what the workbench shows of a certificate its config
// holds but has not served yet: the names, subject, issuer, validity, key
// type, chain and fingerprint.
func TestInspect(t *testing.T) {
	dir := t.TempDir()
	ca, err := certtest.NewCA("test CA")
	if err != nil {
		t.Fatal(err)
	}
	cert, err := ca.Issue(dir, "", "a.example", "www.a.example", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	d, err := Inspect(cert.CertFile, cert.KeyFile)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"a.example", "www.a.example", "127.0.0.1"}
	if strings.Join(d.Names, ",") != strings.Join(want, ",") {
		t.Errorf("names: %v, want %v", d.Names, want)
	}
	if d.Subject != "a.example" || d.Issuer != "test CA" {
		t.Errorf("subject %q, issuer %q", d.Subject, d.Issuer)
	}
	if d.Serial != cert.Leaf.SerialNumber.Text(16) {
		t.Errorf("serial: %q, want %q", d.Serial, cert.Leaf.SerialNumber.Text(16))
	}
	if !d.NotBefore.Equal(cert.Leaf.NotBefore) || !d.NotAfter.Equal(cert.Leaf.NotAfter) {
		t.Errorf("validity: %v to %v", d.NotBefore, d.NotAfter)
	}
	if d.KeyType != "ECDSA P-256" {
		t.Errorf("key type: %q", d.KeyType)
	}
	if d.Chain != 2 {
		t.Errorf("chain: %d, want 2 (the certificate and the CA)", d.Chain)
	}
	if d.Fingerprint != Fingerprint(cert.Leaf) || len(d.Fingerprint) != 64 {
		t.Errorf("fingerprint: %q", d.Fingerprint)
	}
	if strings.Contains(strings.ToLower(d.Fingerprint), "private") {
		t.Errorf("fingerprint holds something else: %q", d.Fingerprint)
	}
}

// TestInspectErrors checks that a pair that does not load fails naming the
// file at fault, and that nothing is returned as if it loaded.
func TestInspectErrors(t *testing.T) {
	dir := t.TempDir()
	cert, err := certtest.Write(dir, "a.example")
	if err != nil {
		t.Fatal(err)
	}
	other, err := certtest.Write(dir, "b.example")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name, cert, key, want string
	}{
		{"cert missing", filepath.Join(dir, "none.pem"), cert.KeyFile, "cert_file"},
		{"key missing", cert.CertFile, filepath.Join(dir, "none.key"), "key_file"},
		{"key of another", cert.CertFile, other.KeyFile, "does not match"},
		{"cert not PEM", other.KeyFile, cert.KeyFile, "PEM"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d, err := Inspect(tt.cert, tt.key)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Inspect: %v, want an error holding %q", err, tt.want)
			}
			if len(d.Names) != 0 || d.Fingerprint != "" || d.Chain != 0 {
				t.Errorf("details on failure: %+v", d)
			}
		})
	}
}

// TestNames covers a certificate with no subject alternative names, which is
// known by its common name.
func TestNames(t *testing.T) {
	ca, err := certtest.NewCA("test CA")
	if err != nil {
		t.Fatal(err)
	}
	client, err := ca.IssueClient(t.TempDir(), pkix.Name{CommonName: "only-cn"})
	if err != nil {
		t.Fatal(err)
	}
	d, err := Inspect(client.CertFile, client.KeyFile)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Names) != 1 || d.Names[0] != "only-cn" {
		t.Errorf("names: %v", d.Names)
	}
}

// TestName covers the issuer of a certificate whose common name is empty, as
// a certificate from a public CA often has, which is called by its
// organization.
func TestName(t *testing.T) {
	for _, tt := range []struct {
		name pkix.Name
		want string
	}{
		{pkix.Name{CommonName: "a.example"}, "a.example"},
		{pkix.Name{Organization: []string{"Let's Encrypt"}}, "Let's Encrypt"},
		{pkix.Name{}, ""},
	} {
		if got := Name(tt.name); got != tt.want {
			t.Errorf("Name(%+v) = %q, want %q", tt.name, got, tt.want)
		}
	}
}

// TestKeyType covers the keys a certificate file may hold.
func TestKeyType(t *testing.T) {
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	ecdsaKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	_, edKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		key  any
		want string
	}{
		{rsaKey, "RSA 2048"},
		{&rsaKey.PublicKey, "RSA 2048"},
		{ecdsaKey, "ECDSA P-256"},
		{&ecdsaKey.PublicKey, "ECDSA P-256"},
		{edKey, "Ed25519"},
		{"not a key", ""},
	} {
		if got := KeyType(tt.key); got != tt.want {
			t.Errorf("KeyType(%T) = %q, want %q", tt.key, got, tt.want)
		}
	}
}

// TestFingerprint covers a nil certificate and tells two apart.
func TestFingerprint(t *testing.T) {
	if got := Fingerprint(nil); got != "" {
		t.Errorf("Fingerprint(nil) = %q", got)
	}
	a := &x509.Certificate{Raw: []byte("a"), SerialNumber: big.NewInt(1), NotAfter: time.Now()}
	b := &x509.Certificate{Raw: []byte("b"), SerialNumber: big.NewInt(1), NotAfter: time.Now()}
	if Fingerprint(a) == Fingerprint(b) || len(Fingerprint(a)) != 64 {
		t.Errorf("fingerprints: %q %q", Fingerprint(a), Fingerprint(b))
	}
}

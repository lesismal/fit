package config

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestRedisStorageTLSConfig checks the TLS config a Redis storage is reached
// with, and the files that do not read.
func TestRedisStorageTLSConfig(t *testing.T) {
	if tc, err := (&RedisStorage{}).TLSConfig(); tc != nil || err != nil {
		t.Fatalf("without tls: %v %v", tc, err)
	}

	dir := t.TempDir()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "redis"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	kder, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	write := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	cert := write("cert.pem", pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	keyFile := write("key.pem", pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kder}))
	junk := write("junk.pem", []byte("not pem"))

	tc, err := (&RedisStorage{Address: "redis.example:6380", TLS: true, CAFile: cert, CertFile: cert, KeyFile: keyFile}).TLSConfig()
	if err != nil {
		t.Fatal(err)
	}
	if tc.ServerName != "redis.example" || tc.RootCAs == nil || len(tc.Certificates) != 1 {
		t.Fatalf("%+v", tc)
	}
	if tc, err := (&RedisStorage{TLS: true}).TLSConfig(); err != nil || tc.ServerName != "127.0.0.1" || tc.RootCAs != nil {
		t.Fatalf("defaults: %+v %v", tc, err)
	}

	for _, tc := range []struct {
		r    RedisStorage
		want string
	}{
		{RedisStorage{TLS: true, CAFile: filepath.Join(dir, "missing")}, "missing"},
		{RedisStorage{TLS: true, CAFile: junk}, "no PEM certificates"},
		{RedisStorage{TLS: true, CertFile: cert, KeyFile: junk}, "PEM data"},
	} {
		if _, err := tc.r.TLSConfig(); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%+v: error %v, want one about %q", tc.r, err, tc.want)
		}
	}
}

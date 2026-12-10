package tlsmgr

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Details is what a certificate and key file pair say: what a person reads
// before the config is applied, as the workbench's certificates page shows
// each configured certificate. It holds nothing of the key but its type.
type Details struct {
	// Names are the host names and IP addresses the certificate is for,
	// its common name when it has none.
	Names []string `json:"names"`
	// Subject and Issuer are the common names, or an organization when a
	// name is empty, as a certificate from a CA usually is.
	Subject string `json:"subject,omitempty"`
	Issuer  string `json:"issuer,omitempty"`
	// Serial is the serial number in hexadecimal, as /status gives it.
	Serial    string    `json:"serial,omitempty"`
	NotBefore time.Time `json:"not_before"`
	NotAfter  time.Time `json:"not_after"`
	// KeyType is the private key's algorithm and size, as "ECDSA P-256" or
	// "RSA 2048". The key itself is never read out.
	KeyType string `json:"key_type,omitempty"`
	// Chain is how many certificates the certificate file holds: the
	// certificate and the intermediates after it.
	Chain int `json:"chain,omitempty"`
	// Fingerprint is the SHA-256 of the certificate's DER, in hexadecimal.
	Fingerprint string `json:"fingerprint,omitempty"`
}

// Inspect reads a certificate file and its key file and returns what they
// say, failing with the file that does not load or a key that does not match
// the certificate. It reads the files as LoadStatic does, at most
// MaxCertFileBytes each, and returns nothing of the key but its type, so that
// a page may show a certificate before the config is applied without
// handling a secret.
func Inspect(certFile, keyFile string) (Details, error) {
	certPEM, err := readFile(certFile)
	if err != nil {
		return Details{}, fmt.Errorf("cert_file: %w", err)
	}
	keyPEM, err := readFile(keyFile)
	if err != nil {
		return Details{}, fmt.Errorf("key_file: %w", err)
	}
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return Details{}, fmt.Errorf("%s and %s: %w", certFile, keyFile, err)
	}
	leaf := pair.Leaf
	if leaf == nil {
		// X509KeyPair leaves Leaf to the caller: parse the first
		// certificate, which is the one served.
		leaf, err = x509.ParseCertificate(pair.Certificate[0])
		if err != nil {
			return Details{}, fmt.Errorf("%s: %w", certFile, err)
		}
	}
	return Details{
		Names:       Names(leaf),
		Subject:     Name(leaf.Subject),
		Issuer:      Name(leaf.Issuer),
		Serial:      leaf.SerialNumber.Text(16),
		NotBefore:   leaf.NotBefore,
		NotAfter:    leaf.NotAfter,
		KeyType:     KeyType(pair.PrivateKey),
		Chain:       len(pair.Certificate),
		Fingerprint: Fingerprint(leaf),
	}, nil
}

// Names returns the host names and IP addresses a certificate is for, as a
// client may ask for them, in the order the certificate holds them; its
// common name when it holds none.
func Names(leaf *x509.Certificate) []string {
	names := make([]string, 0, len(leaf.DNSNames)+len(leaf.IPAddresses))
	names = append(names, leaf.DNSNames...)
	for _, ip := range leaf.IPAddresses {
		names = append(names, ip.String())
	}
	if len(names) == 0 && leaf.Subject.CommonName != "" {
		names = append(names, leaf.Subject.CommonName)
	}
	return names
}

// Name returns the name a certificate's subject or issuer is called by: its
// common name, else its first organization, else all it holds.
func Name(n pkix.Name) string {
	if n.CommonName != "" {
		return n.CommonName
	}
	if len(n.Organization) > 0 {
		return n.Organization[0]
	}
	return strings.TrimSpace(n.String())
}

// KeyType returns the algorithm and size of a public or private key, as
// "ECDSA P-256", "RSA 2048" or "Ed25519"; empty for a key of another kind.
func KeyType(key any) string {
	switch k := key.(type) {
	case *rsa.PublicKey:
		return "RSA " + strconv.Itoa(k.N.BitLen())
	case *rsa.PrivateKey:
		return "RSA " + strconv.Itoa(k.N.BitLen())
	case *ecdsa.PublicKey:
		return "ECDSA " + k.Curve.Params().Name
	case *ecdsa.PrivateKey:
		return "ECDSA " + k.Curve.Params().Name
	case ed25519.PublicKey, ed25519.PrivateKey:
		return "Ed25519"
	}
	return ""
}

// Fingerprint returns the SHA-256 of a certificate's DER, in hexadecimal, as
// the workbench's certificates page uses it to tell a configured certificate
// from the one a listener serves.
func Fingerprint(leaf *x509.Certificate) string {
	if leaf == nil {
		return ""
	}
	sum := sha256.Sum256(leaf.Raw)
	return hex.EncodeToString(sum[:])
}

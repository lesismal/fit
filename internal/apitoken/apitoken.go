// Package apitoken is the tokens the Admin API accepts beside the one
// admin.token_file holds (decision 040): a token its holder sends as
// "Authorization: Bearer", and the SHA-256 of it that fit keeps in the store
// beside the config. A token is shown once, when it is made, and every
// request is checked by a map lookup on that hash, so that what fit keeps
// cannot be used as a token.
//
// A token is Prefix, its ID (16 hex digits) and its secret in unpadded
// base64url: Prefix + ID + "." + base64url(secret). The secret is 256 random
// bits.
package apitoken

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strings"
)

// The bounds of a token and of what is kept beside it.
const (
	// Prefix starts every API token.
	Prefix = "fitad1."
	// SecretSize is a token's secret, in bytes.
	SecretSize = 32
	// IDSize is a token's ID, in bytes, written in hex.
	IDSize = 8
	// MaxTokens is the most tokens an Admin API keeps.
	MaxTokens = 256
	// MaxName is the longest name, in characters.
	MaxName = 64
	// MaxNote is the longest note, in bytes.
	MaxNote = 1024
)

// Token is a token as its holder has it: the ID the pages list, and the
// secret, kept nowhere.
type Token struct {
	ID     string
	secret []byte
}

// New makes a token: a random ID and a random secret.
func New() Token {
	id := make([]byte, IDSize)
	_, _ = rand.Read(id) // never fails: crypto/rand.Read crashes the program instead
	secret := make([]byte, SecretSize)
	_, _ = rand.Read(secret)
	return Token{ID: hex.EncodeToString(id), secret: secret}
}

// String is the token, which its holder configures and sends.
func (t Token) String() string {
	return Prefix + t.ID + "." + base64.RawURLEncoding.EncodeToString(t.secret)
}

// Hash is what fit keeps of the token: HashOf(t.String()), in hex.
func (t Token) Hash() string {
	h := HashOf(t.String())
	return hex.EncodeToString(h[:])
}

// HashOf is the SHA-256 of tok, the string a request carries: what a stored
// record's hash is, and the key a request is checked by. The hash is what a
// map is keyed by, so no request's token is ever compared by string.
func HashOf(tok string) [sha256.Size]byte {
	return sha256.Sum256([]byte(tok))
}

// ValidID reports whether id is a token's ID: 16 lowercase hex digits.
func ValidID(id string) bool {
	if len(id) != 2*IDSize || strings.ToLower(id) != id {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}

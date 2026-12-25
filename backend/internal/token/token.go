// Package token creates the random secrets used by sessions and invitations.
// The person holds the token; the database holds only its SHA-256 hash.
package token

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

const size = 32

// New returns a random token that is safe to use in cookies and URLs.
func New() (string, error) {
	raw := make([]byte, size)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// Hash returns the value to store for the token.
func Hash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

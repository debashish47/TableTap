package security

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
)

// GenerateOpaqueToken returns a cryptographically random base64url token and its SHA-256 hash.
// Store only the returned hash; never persist or log the raw token.
func GenerateOpaqueToken(numBytes int) (raw string, hash []byte, err error) {
	if numBytes < 16 {
		return "", nil, fmt.Errorf("token length must be at least 16 bytes")
	}
	buf := make([]byte, numBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", nil, fmt.Errorf("generate random token: %w", err)
	}
	raw = base64.RawURLEncoding.EncodeToString(buf)
	return raw, HashToken(raw), nil
}

// HashToken computes the SHA-256 digest of a raw high-entropy token.
func HashToken(raw string) []byte {
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}

// ConstantTimeEqualHash compares two token digests without timing side channels.
func ConstantTimeEqualHash(a, b []byte) bool {
	if len(a) == 0 || len(b) == 0 || len(a) != len(b) {
		return false
	}
	return subtle.ConstantTimeCompare(a, b) == 1
}

package security

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"math/big"
)

// GenerateNumericCode generates a cryptographically random fixed-length decimal code (e.g., 6-digit OTP or activation key).
func GenerateNumericCode(digits int) (string, error) {
	if digits < 4 || digits > 10 {
		return "", fmt.Errorf("digits must be between 4 and 10")
	}

	max := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(digits)), nil)
	n, err := rand.Int(rand.Reader, max)
	if err != nil {
		return "", fmt.Errorf("generate numeric code: %w", err)
	}
	return fmt.Sprintf("%0*d", digits, n.Int64()), nil
}

// ComputeKeyedVerifier computes HMAC-SHA256(secret, domain + ":" + value) for low-entropy secrets
// such as numeric OTPs and table activation keys.
func ComputeKeyedVerifier(secret []byte, domain, value string) []byte {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(domain))
	mac.Write([]byte{':'})
	mac.Write([]byte(value))
	return mac.Sum(nil)
}

// VerifyKeyedVerifier compares a candidate low-entropy secret against a stored HMAC verifier in constant time.
func VerifyKeyedVerifier(secret []byte, domain, candidate string, expectedHash []byte) bool {
	return ConstantTimeEqualHash(ComputeKeyedVerifier(secret, domain, candidate), expectedHash)
}

package security

import (
	"errors"
	"strings"
)

var ErrInvalidPhone = errors.New("phone number must be a valid E.164 number including country code")

// NormalizeE164 trims formatting separators and validates an E.164 phone number (+ followed by 8-15 digits).
func NormalizeE164(raw string) (string, error) {
	var b strings.Builder
	b.Grow(len(raw))

	for _, r := range strings.TrimSpace(raw) {
		switch r {
		case ' ', '-', '(', ')':
			continue
		default:
			b.WriteRune(r)
		}
	}

	normalized := b.String()
	if len(normalized) < 9 || len(normalized) > 16 || normalized[0] != '+' {
		return "", ErrInvalidPhone
	}
	if normalized[1] < '1' || normalized[1] > '9' {
		return "", ErrInvalidPhone
	}
	for i := 2; i < len(normalized); i++ {
		if normalized[i] < '0' || normalized[i] > '9' {
			return "", ErrInvalidPhone
		}
	}
	return normalized, nil
}

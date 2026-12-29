package security

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestGenerateOpaqueTokenAndVerify(t *testing.T) {
	raw1, hash1, err := GenerateOpaqueToken(32)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	raw2, hash2, err := GenerateOpaqueToken(32)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if raw1 == raw2 {
		t.Fatalf("expected unique tokens")
	}
	if !ConstantTimeEqualHash(hash1, HashToken(raw1)) {
		t.Fatalf("expected hash to match raw token")
	}
	if ConstantTimeEqualHash(hash1, hash2) {
		t.Fatalf("expected distinct hashes")
	}
}

func TestGenerateOpaqueTokenRejectsShortLength(t *testing.T) {
	if _, _, err := GenerateOpaqueToken(8); err == nil {
		t.Fatalf("expected error for short token length")
	}
}

func TestPasswordHashAndVerify(t *testing.T) {
	hash, err := HashPassword("CorrectHorseBatteryStaple!")
	if err != nil {
		t.Fatalf("hash failed: %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$") {
		t.Fatalf("expected argon2id PHC prefix, got %q", hash)
	}

	ok, err := VerifyPassword("CorrectHorseBatteryStaple!", hash)
	if err != nil || !ok {
		t.Fatalf("expected password to verify, ok=%v err=%v", ok, err)
	}

	ok, err = VerifyPassword("WrongPassword123!", hash)
	if err != nil || ok {
		t.Fatalf("expected wrong password to fail, ok=%v err=%v", ok, err)
	}

	if _, err := HashPassword("short"); !errors.Is(err, ErrPasswordTooShort) {
		t.Fatalf("expected ErrPasswordTooShort, got %v", err)
	}
	if _, err := HashPassword(strings.Repeat("a", MaxPasswordLength+1)); !errors.Is(err, ErrPasswordTooLong) {
		t.Fatalf("expected ErrPasswordTooLong, got %v", err)
	}
}

func TestVerifyPasswordRejectsMalformedHash(t *testing.T) {
	if _, err := VerifyPassword("ValidPassword123", "not-a-valid-hash"); !errors.Is(err, ErrInvalidHash) {
		t.Fatalf("expected ErrInvalidHash, got %v", err)
	}
}

func TestNormalizeE164(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"+91 98765-43210", "+919876543210", true},
		{"+1 (415) 555-0199", "+14155550199", true},
		{"9876543210", "", false},
		{"+0987654321", "", false},
		{"+91abc", "", false},
		{"+12345", "", false},
	}

	for _, tc := range cases {
		got, err := NormalizeE164(tc.in)
		if tc.ok && (err != nil || got != tc.want) {
			t.Fatalf("NormalizeE164(%q) = (%q, %v), want (%q, nil)", tc.in, got, err, tc.want)
		}
		if !tc.ok && err == nil {
			t.Fatalf("NormalizeE164(%q) expected error, got %q", tc.in, got)
		}
	}
}

func TestRateLimiterAllowAndReset(t *testing.T) {
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	rl := NewRateLimiter(2, time.Minute)
	rl.now = func() time.Time { return now }

	if !rl.Allow("ip1") || !rl.Allow("ip1") {
		t.Fatalf("expected first two attempts to be allowed")
	}
	if rl.Allow("ip1") {
		t.Fatalf("expected third attempt within window to be blocked")
	}
	if !rl.Allow("ip2") {
		t.Fatalf("expected separate key to be allowed")
	}

	now = now.Add(time.Minute)
	if !rl.Allow("ip1") {
		t.Fatalf("expected key to reset after window elapses")
	}
}

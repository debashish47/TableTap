package identity

import (
	"errors"
	"time"
)

const (
	PurposeRegister = "REGISTER"
	PurposeLogin    = "LOGIN"
)

var (
	ErrValidation  = errors.New("validation failed")
	ErrRateLimited = errors.New("too many requests")
	ErrInvalidOTP  = errors.New("invalid or expired verification code")
	ErrUnauth      = errors.New("authentication required")
	ErrNotFound    = errors.New("customer not found")
	ErrOTPDelivery = errors.New("unable to send verification code")
)

// Customer represents a verified guest profile. DateOfBirth is stored as a calendar date (DATE).
type Customer struct {
	ID              string
	Name            string
	PhoneE164       string
	PhoneVerifiedAt *time.Time
	DateOfBirth     time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// CustomerProfile is the safe DTO returned to the authenticated customer only.
type CustomerProfile struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	MaskedPhone     string `json:"masked_phone"`
	ProfileComplete bool   `json:"profile_complete"`
}

// ToProfile strips raw phone and full DOB from routine API responses.
func (c Customer) ToProfile() CustomerProfile {
	return CustomerProfile{
		ID:              c.ID,
		Name:            c.Name,
		MaskedPhone:     MaskPhone(c.PhoneE164),
		ProfileComplete: c.Name != "" && !c.DateOfBirth.IsZero(),
	}
}

// MaskPhone hides middle digits while keeping prefix and last 4 digits.
func MaskPhone(phone string) string {
	if len(phone) <= 6 {
		return "****"
	}
	return phone[:3] + "******" + phone[len(phone)-4:]
}

// OTPChallenge represents a hashed, short-lived, single-use OTP verification record.
type OTPChallenge struct {
	ID                string
	PhoneE164         string
	Purpose           string
	VerifierHash      []byte
	ExpiresAt         time.Time
	Attempts          int
	MaxAttempts       int
	ConsumedAt        *time.Time
	SupersededAt      *time.Time
	PendingName       *string
	PendingDOB        *time.Time
	ProviderReference *string
	DeliveryStatus    string
	CreatedAt         time.Time
}

// CustomerSession stores only token hashes for revocable guest sessions.
type CustomerSession struct {
	ID            string
	CustomerID    string
	TokenHash     []byte
	CSRFTokenHash []byte
	ExpiresAt     time.Time
	RevokedAt     *time.Time
	CreatedAt     time.Time
}

// Principal represents the authenticated customer identity attached to a request context.
type Principal struct {
	SessionID     string
	CustomerID    string
	Name          string
	CSRFTokenHash []byte
}

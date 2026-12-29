package staff

import (
	"errors"
	"time"
)

// Role enumerates supported staff authorization roles.
type Role string

const (
	RoleAdmin   Role = "ADMIN"
	RoleWaiter  Role = "WAITER"
	RoleKitchen Role = "KITCHEN"
)

// IsValid reports whether r is a supported staff role.
func (r Role) IsValid() bool {
	switch r {
	case RoleAdmin, RoleWaiter, RoleKitchen:
		return true
	default:
		return false
	}
}

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrUnauthenticated    = errors.New("authentication required")
	ErrForbidden          = errors.New("forbidden")
	ErrNotFound           = errors.New("staff user not found")
	ErrConflict           = errors.New("staff user already exists")
	ErrValidation         = errors.New("validation failed")
)

// User represents a restaurant staff account. PasswordHash is never serialized to JSON.
type User struct {
	ID           string    `json:"id"`
	RestaurantID string    `json:"restaurant_id"`
	Name         string    `json:"name"`
	PhoneE164    string    `json:"phone_e164"`
	Role         Role      `json:"role"`
	PasswordHash string    `json:"-"`
	IsActive     bool      `json:"is_active"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// PublicUser omits password hashes and masks full phone numbers for list responses.
type PublicUser struct {
	ID           string    `json:"id"`
	RestaurantID string    `json:"restaurant_id"`
	Name         string    `json:"name"`
	MaskedPhone  string    `json:"masked_phone"`
	Role         Role      `json:"role"`
	IsActive     bool      `json:"is_active"`
	CreatedAt    time.Time `json:"created_at"`
}

// ToPublic converts a User into a safe response DTO with masked phone number.
func (u User) ToPublic() PublicUser {
	return PublicUser{
		ID:           u.ID,
		RestaurantID: u.RestaurantID,
		Name:         u.Name,
		MaskedPhone:  MaskPhone(u.PhoneE164),
		Role:         u.Role,
		IsActive:     u.IsActive,
		CreatedAt:    u.CreatedAt,
	}
}

// MaskPhone hides middle digits while keeping country code prefix and last 4 digits.
func MaskPhone(phone string) string {
	if len(phone) <= 6 {
		return "****"
	}
	return phone[:3] + "******" + phone[len(phone)-4:]
}

// Session represents a database-backed staff session containing only token hashes.
type Session struct {
	ID            string
	StaffUserID   string
	RestaurantID  string
	TokenHash     []byte
	CSRFTokenHash []byte
	ExpiresAt     time.Time
	RevokedAt     *time.Time
	LastSeenAt    time.Time
	CreatedAt     time.Time
}

// Principal represents the authenticated staff identity attached to a request context.
type Principal struct {
	SessionID      string
	StaffUserID    string
	RestaurantID   string
	RestaurantSlug string
	Name           string
	Role           Role
	CSRFTokenHash  []byte
}

package table

import (
	"errors"
	"time"
)

const (
	SessionStatusActive = "ACTIVE"
	SessionStatusClosed = "CLOSED"
)

var (
	ErrTableUnavailable     = errors.New("table is unavailable")
	ErrSessionClosed        = errors.New("table session is closed")
	ErrInvalidActivationKey = errors.New("invalid or expired activation key")
	ErrNoActiveSession      = errors.New("no active table session")
	ErrOutstandingOrders    = errors.New("table has outstanding orders")
)

// StaffActivateResult returns the newly minted one-time activation key to authorized staff only.
type StaffActivateResult struct {
	TableSessionID string    `json:"table_session_id"`
	ActivationKey  string    `json:"activation_key"`
	ExpiresAt      time.Time `json:"expires_at"`
}

// GuestSessionView describes the active table session a guest has joined.
type GuestSessionView struct {
	TableSessionID string      `json:"table_session_id"`
	RestaurantID   string      `json:"restaurant_id"`
	RestaurantName string      `json:"restaurant_name"`
	Table          PublicTable `json:"table"`
	Status         string      `json:"status"`
	MembershipID   string      `json:"membership_id"`
}

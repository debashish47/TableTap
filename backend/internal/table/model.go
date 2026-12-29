package table

import (
	"errors"
	"time"
)

var (
	ErrNotFound   = errors.New("table not found")
	ErrConflict   = errors.New("table number already exists")
	ErrValidation = errors.New("validation failed")
	ErrForbidden  = errors.New("forbidden")
)

// Table represents a dining table belonging to a restaurant.
// Raw QR tokens and QR hashes are never included on list or read responses.
type Table struct {
	ID           string    `json:"id"`
	RestaurantID string    `json:"restaurant_id"`
	TableNumber  string    `json:"table_number"`
	DisplayName  string    `json:"display_name"`
	IsActive     bool      `json:"is_active"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// QRGeneratedResult returns the table along with a newly minted one-time raw QR token.
type QRGeneratedResult struct {
	Table   Table  `json:"table"`
	QRToken string `json:"qr_token"`
}

// PublicQRContext contains only safe display fields returned to guests scanning a QR code.
type PublicQRContext struct {
	Restaurant        PublicRestaurant `json:"restaurant"`
	Table             PublicTable      `json:"table"`
	OrderingAvailable bool             `json:"ordering_available"`
}

// PublicRestaurant exposes safe branding fields for the QR landing screen.
type PublicRestaurant struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// PublicTable exposes safe display fields for the scanned table.
type PublicTable struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
}

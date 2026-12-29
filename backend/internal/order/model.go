package order

import (
	"errors"
	"time"
)

const (
	StatusPlaced    = "PLACED"
	StatusAccepted  = "ACCEPTED"
	StatusPreparing = "PREPARING"
	StatusReady     = "READY"
	StatusServed    = "SERVED"
	StatusRejected  = "REJECTED"
	StatusCancelled = "CANCELLED"

	MaxItemsPerOrder  = 50
	MaxQuantityPerRow = 50
	MaxNoteLength     = 300
	DefaultTaxBPS     = 500 // 5.00% MVP default GST in basis points
)

var (
	ErrValidation      = errors.New("validation failed")
	ErrSessionInactive = errors.New("table session is closed or unauthorized")
	ErrItemUnavailable = errors.New("one or more menu items are unavailable")
	ErrNotFound        = errors.New("order not found")
	ErrForbidden       = errors.New("forbidden")
	ErrInvalidStatus   = errors.New("invalid order status transition")
)

// OrderItemOption stores the historical snapshot of a selected customization option.
type OrderItemOption struct {
	ID                      string  `json:"id"`
	OptionID                *string `json:"option_id,omitempty"`
	GroupNameSnapshot       string  `json:"group_name"`
	OptionNameSnapshot      string  `json:"option_name"`
	PriceDeltaMinorSnapshot int64   `json:"price_delta_minor"`
}

// OrderItem stores the historical snapshot of an ordered menu item.
type OrderItem struct {
	ID                      string            `json:"id"`
	MenuItemID              *string           `json:"menu_item_id,omitempty"`
	ItemNameSnapshot        string            `json:"item_name"`
	Quantity                int               `json:"quantity"`
	BaseUnitPriceMinor      int64             `json:"base_unit_price_minor"`
	CustomizationTotalMinor int64             `json:"customization_total_minor"`
	FinalUnitPriceMinor     int64             `json:"final_unit_price_minor"`
	LineTotalMinor          int64             `json:"line_total_minor"`
	SpecialInstructions     string            `json:"special_instructions,omitempty"`
	Options                 []OrderItemOption `json:"options"`
}

// Order represents a persisted customer order with server-calculated totals.
type Order struct {
	ID                  string      `json:"order_id"`
	RestaurantID        string      `json:"restaurant_id"`
	TableSessionID      string      `json:"table_session_id"`
	TableDisplayName    string      `json:"table_display_name,omitempty"`
	CustomerID          string      `json:"customer_id,omitempty"`
	OrderNumber         int64       `json:"order_number"`
	Status              string      `json:"status"`
	Currency            string      `json:"currency"`
	SubtotalMinor       int64       `json:"subtotal_minor"`
	TaxMinor            int64       `json:"tax_minor"`
	ServiceChargeMinor  int64       `json:"service_charge_minor"`
	DiscountMinor       int64       `json:"discount_minor"`
	TotalMinor          int64       `json:"total_minor"`
	SpecialInstructions string      `json:"special_instructions,omitempty"`
	RejectionReason     string      `json:"rejection_reason,omitempty"`
	Items               []OrderItem `json:"items"`
	CreatedAt           time.Time   `json:"created_at"`
	UpdatedAt           time.Time   `json:"updated_at"`
}

// PlaceOrderItemInput carries an untrusted client item draft.
type PlaceOrderItemInput struct {
	MenuItemID          string   `json:"menu_item_id"`
	Quantity            int      `json:"quantity"`
	SelectedOptionIDs   []string `json:"selected_option_ids"`
	SpecialInstructions string   `json:"special_instructions"`
}

// PlaceOrderInput carries an untrusted client order draft. Prices and totals are never accepted.
type PlaceOrderInput struct {
	TableSessionID      string
	IdempotencyKey      string
	SpecialInstructions string
	Items               []PlaceOrderItemInput
	RequestID           string
}

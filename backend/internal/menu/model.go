package menu

import (
	"errors"
	"time"
)

const (
	SelectionSingle   = "SINGLE"
	SelectionMultiple = "MULTIPLE"
)

var (
	ErrNotFound   = errors.New("menu resource not found")
	ErrConflict   = errors.New("menu resource already exists")
	ErrValidation = errors.New("validation failed")
	ErrForbidden  = errors.New("forbidden")
)

// Category represents a restaurant-scoped menu category.
type Category struct {
	ID           string    `json:"id"`
	RestaurantID string    `json:"restaurant_id"`
	Name         string    `json:"name"`
	DisplayOrder int       `json:"display_order"`
	IsActive     bool      `json:"is_active"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// Item represents a restaurant-scoped menu item with integer minor-unit pricing.
type Item struct {
	ID                  string               `json:"id"`
	RestaurantID        string               `json:"restaurant_id"`
	CategoryID          string               `json:"category_id"`
	Name                string               `json:"name"`
	Description         string               `json:"description"`
	BasePriceMinor      int64                `json:"price_minor"`
	Currency            string               `json:"currency"`
	ImageURL            *string              `json:"image_url,omitempty"`
	IsAvailable         bool                 `json:"is_available"`
	DisplayOrder        int                  `json:"display_order"`
	CreatedAt           time.Time            `json:"created_at"`
	UpdatedAt           time.Time            `json:"updated_at"`
	ArchivedAt          *time.Time           `json:"archived_at,omitempty"`
	CustomizationGroups []CustomizationGroup `json:"customization_groups,omitempty"`
}

// CustomizationGroup defines selection rules for an item's add-on/variant group.
type CustomizationGroup struct {
	ID            string                `json:"id"`
	RestaurantID  string                `json:"restaurant_id,omitempty"`
	MenuItemID    string                `json:"menu_item_id"`
	Name          string                `json:"name"`
	SelectionType string                `json:"selection_type"`
	MinSelect     int                   `json:"min_select"`
	MaxSelect     int                   `json:"max_select"`
	IsRequired    bool                  `json:"required"`
	DisplayOrder  int                   `json:"display_order"`
	Options       []CustomizationOption `json:"options"`
}

// CustomizationOption defines a selectable option and integer minor-unit price delta.
type CustomizationOption struct {
	ID              string `json:"id"`
	RestaurantID    string `json:"restaurant_id,omitempty"`
	GroupID         string `json:"group_id"`
	Name            string `json:"name"`
	PriceDeltaMinor int64  `json:"price_delta_minor"`
	IsAvailable     bool   `json:"is_available"`
	DisplayOrder    int    `json:"display_order"`
}

// GuestMenuCategory groups available items for guest display.
type GuestMenuCategory struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	DisplayOrder int    `json:"display_order"`
	Items        []Item `json:"items"`
}

// GuestMenuView is the restaurant-scoped menu response shown to active table guests.
type GuestMenuView struct {
	RestaurantID string              `json:"restaurant_id"`
	Categories   []GuestMenuCategory `json:"categories"`
}

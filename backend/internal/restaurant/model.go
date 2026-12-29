package restaurant

import (
	"errors"
	"regexp"
	"time"
)

var (
	ErrNotFound = errors.New("restaurant not found")
	ErrConflict = errors.New("restaurant slug already exists")

	slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
)

// Restaurant represents a tenant restaurant record.
type Restaurant struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	Phone     *string   `json:"phone,omitempty"`
	Address   *string   `json:"address,omitempty"`
	Currency  string    `json:"currency"`
	Timezone  string    `json:"timezone"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// IsValidSlug validates a lowercase kebab-case restaurant slug.
func IsValidSlug(slug string) bool {
	return len(slug) > 0 && len(slug) <= 100 && slugPattern.MatchString(slug)
}

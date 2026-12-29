package realtime

import "time"

const EventVersion = 1

const (
	EventOrderCreated       = "order.created"
	EventOrderStatusChanged = "order.status_changed"
	EventTableSessionClosed = "table.session_closed"
)

// Event is the versioned notification envelope sent over WebSockets.
// Events are hints only — clients must treat REST + PostgreSQL as authoritative.
// Never put OTPs, activation keys, session tokens, DOB, or phone numbers in Data.
type Event struct {
	Version    int            `json:"version"`
	Type       string         `json:"type"`
	OccurredAt time.Time      `json:"occurred_at"`
	Data       map[string]any `json:"data"`
}

// NewEvent constructs a versioned event stamped in UTC.
func NewEvent(eventType string, data map[string]any) Event {
	if data == nil {
		data = map[string]any{}
	}
	return Event{
		Version:    EventVersion,
		Type:       eventType,
		OccurredAt: time.Now().UTC(),
		Data:       data,
	}
}

func RestaurantTopic(restaurantID string) string {
	return "restaurant:" + restaurantID
}

func CustomerTopic(customerID string) string {
	return "customer:" + customerID
}

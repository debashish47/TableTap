package realtime

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHubTopicIsolationAndCleanup(t *testing.T) {
	hub := NewHub(10)

	subR1, err := hub.Subscribe(RestaurantTopic("rest-1"))
	if err != nil {
		t.Fatalf("subscribe r1: %v", err)
	}
	subR2, err := hub.Subscribe(RestaurantTopic("rest-2"))
	if err != nil {
		t.Fatalf("subscribe r2: %v", err)
	}
	subC1, err := hub.Subscribe(CustomerTopic("cust-1"))
	if err != nil {
		t.Fatalf("subscribe c1: %v", err)
	}

	ev := NewEvent(EventOrderCreated, map[string]any{"order_id": "ord-1", "order_number": 1001})
	hub.Publish(RestaurantTopic("rest-1"), ev)

	select {
	case got := <-subR1.Ch:
		if got.Type != EventOrderCreated || got.Version != EventVersion {
			t.Fatalf("unexpected event: %+v", got)
		}
	default:
		t.Fatalf("expected rest-1 subscriber to receive event")
	}

	select {
	case got := <-subR2.Ch:
		t.Fatalf("rest-2 subscriber leaked event from rest-1: %+v", got)
	default:
	}

	select {
	case got := <-subC1.Ch:
		t.Fatalf("customer subscriber leaked restaurant event: %+v", got)
	default:
	}

	hub.Unsubscribe(subR1)
	hub.Unsubscribe(subR2)
	hub.Unsubscribe(subC1)
	if hub.ActiveConnections() != 0 {
		t.Fatalf("expected 0 active connections after unsubscribe, got %d", hub.ActiveConnections())
	}
}

func TestHubConnectionLimit(t *testing.T) {
	hub := NewHub(1)
	sub1, err := hub.Subscribe(RestaurantTopic("rest-1"))
	if err != nil {
		t.Fatalf("expected first subscribe to succeed, got %v", err)
	}
	if _, err := hub.Subscribe(RestaurantTopic("rest-1")); err != ErrConnectionLimit {
		t.Fatalf("expected ErrConnectionLimit, got %v", err)
	}
	hub.Unsubscribe(sub1)
}

func TestHubNonBlockingSlowClientDrop(t *testing.T) {
	hub := NewHub(5)
	sub, err := hub.Subscribe(RestaurantTopic("rest-1"))
	if err != nil {
		t.Fatalf("subscribe failed: %v", err)
	}
	defer hub.Unsubscribe(sub)

	for i := 0; i < defaultSubscriberBuffer+10; i++ {
		hub.Publish(RestaurantTopic("rest-1"), NewEvent(EventOrderStatusChanged, map[string]any{"seq": i}))
	}
}

func TestOriginAllowlistCheck(t *testing.T) {
	h := NewHandler(NewHub(5), []string{"https://app.example.com"}, nil)

	allowedReq := httptest.NewRequest(http.MethodGet, "/api/v1/staff/ws", nil)
	allowedReq.Header.Set("Origin", "https://app.example.com")
	if !h.isOriginAllowed(allowedReq) {
		t.Fatalf("expected allowlisted origin accepted")
	}

	evilReq := httptest.NewRequest(http.MethodGet, "/api/v1/staff/ws", nil)
	evilReq.Header.Set("Origin", "https://evil.example.com")
	if h.isOriginAllowed(evilReq) {
		t.Fatalf("expected non-allowlisted origin rejected")
	}
}

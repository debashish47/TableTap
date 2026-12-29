package realtime

import (
	"errors"
	"sync"
)

const (
	defaultSubscriberBuffer = 16
	defaultMaxConnections   = 500
)

var ErrConnectionLimit = errors.New("realtime connection limit reached")

// Subscriber represents an authenticated client's bounded event channel.
type Subscriber struct {
	Topic string
	Ch    chan Event
}

// Publisher abstracts post-commit event fan-out so domain handlers stay decoupled from WebSockets.
type Publisher interface {
	Publish(topic string, event Event)
}

// Hub manages topic-scoped, bounded-buffer subscriptions in memory for the MVP modular monolith.
type Hub struct {
	mu             sync.RWMutex
	topics         map[string]map[*Subscriber]struct{}
	totalConns     int
	maxConnections int
}

// NewHub constructs a Hub with an optional maximum concurrent connection cap.
func NewHub(maxConnections int) *Hub {
	if maxConnections <= 0 {
		maxConnections = defaultMaxConnections
	}
	return &Hub{
		topics:         make(map[string]map[*Subscriber]struct{}),
		maxConnections: maxConnections,
	}
}

// Subscribe registers a new bounded subscriber on topic.
func (h *Hub) Subscribe(topic string) (*Subscriber, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.totalConns >= h.maxConnections {
		return nil, ErrConnectionLimit
	}

	sub := &Subscriber{
		Topic: topic,
		Ch:    make(chan Event, defaultSubscriberBuffer),
	}
	if h.topics[topic] == nil {
		h.topics[topic] = make(map[*Subscriber]struct{})
	}
	h.topics[topic][sub] = struct{}{}
	h.totalConns++
	return sub, nil
}

// Unsubscribe removes sub from its topic and closes its channel safely.
func (h *Hub) Unsubscribe(sub *Subscriber) {
	if sub == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()

	subs, ok := h.topics[sub.Topic]
	if !ok {
		return
	}
	if _, exists := subs[sub]; !exists {
		return
	}
	delete(subs, sub)
	if len(subs) == 0 {
		delete(h.topics, sub.Topic)
	}
	h.totalConns--
	close(sub.Ch)
}

// Publish fans out event non-blockingly to every subscriber on topic.
// Slow clients drop events (and reconcile via REST/polling) rather than blocking HTTP writers.
func (h *Hub) Publish(topic string, event Event) {
	h.mu.RLock()
	subs := h.topics[topic]
	for sub := range subs {
		select {
		case sub.Ch <- event:
		default:
			// Bounded buffer full; client reconciles state via REST polling/reconnect.
		}
	}
	h.mu.RUnlock()
}

// ActiveConnections reports the current number of subscribed clients.
func (h *Hub) ActiveConnections() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.totalConns
}

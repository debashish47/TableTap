package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/coder/websocket"

	"github.com/tabletap/backend/internal/identity"
	"github.com/tabletap/backend/internal/platform/httpx"
	"github.com/tabletap/backend/internal/staff"
)

const (
	pingInterval = 25 * time.Second
	writeTimeout = 5 * time.Second
	readLimit    = 1024
)

// Handler serves authenticated WebSocket streams for staff and customers.
type Handler struct {
	hub            *Hub
	allowedOrigins map[string]struct{}
	log            *slog.Logger
}

// NewHandler constructs a realtime Handler with strict Origin allowlist enforcement.
func NewHandler(hub *Hub, allowedOrigins []string, log *slog.Logger) *Handler {
	allowed := make(map[string]struct{}, len(allowedOrigins))
	for _, o := range allowedOrigins {
		allowed[o] = struct{}{}
	}
	return &Handler{
		hub:            hub,
		allowedOrigins: allowed,
		log:            log,
	}
}

// StaffStream serves GET /api/v1/staff/ws scoped strictly to the authenticated staff restaurant.
func (h *Handler) StaffStream(w http.ResponseWriter, r *http.Request) {
	p, ok := staff.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.", nil)
		return
	}
	h.serveTopic(w, r, RestaurantTopic(p.RestaurantID))
}

// CustomerStream serves GET /api/v1/customer/ws scoped strictly to the authenticated customer.
func (h *Handler) CustomerStream(w http.ResponseWriter, r *http.Request) {
	c, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.", nil)
		return
	}
	h.serveTopic(w, r, CustomerTopic(c.CustomerID))
}

func (h *Handler) isOriginAllowed(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		// Same-origin non-browser clients or proxies without Origin header are allowed when cookie auth passed.
		return true
	}
	// Exact allowlist match prevents CSWSH.
	if _, ok := h.allowedOrigins[origin]; ok {
		return true
	}
	// Also allow exact host match for same-origin browser upgrades behind Vite dev proxy.
	return origin == "http://"+r.Host || origin == "https://"+r.Host
}

func (h *Handler) serveTopic(w http.ResponseWriter, r *http.Request, topic string) {
	if !h.isOriginAllowed(r) {
		httpx.WriteError(w, http.StatusForbidden, "CORS_ORIGIN_DENIED", "Origin is not allowed.", nil)
		return
	}

	sub, err := h.hub.Subscribe(topic)
	if err != nil {
		if errors.Is(err, ErrConnectionLimit) {
			httpx.WriteError(w, http.StatusServiceUnavailable, "CAPACITY_EXCEEDED", "Live updates temporarily unavailable.", nil)
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An unexpected error occurred.", nil)
		return
	}
	defer h.hub.Unsubscribe(sub)

	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		InsecureSkipVerify: true, // Origin explicitly verified above via isOriginAllowed.
	})
	if err != nil {
		return
	}
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "") }()

	conn.SetReadLimit(readLimit)

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	// Drain/ignore arbitrary incoming messages; exit when the client disconnects.
	go func() {
		defer cancel()
		for {
			if _, _, err := conn.Read(ctx); err != nil {
				return
			}
		}
	}()

	ticker := time.NewTicker(pingInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case event, ok := <-sub.Ch:
			if !ok {
				return
			}
			payload, err := json.Marshal(event)
			if err != nil {
				continue
			}
			wCtx, wCancel := context.WithTimeout(ctx, writeTimeout)
			err = conn.Write(wCtx, websocket.MessageText, payload)
			wCancel()
			if err != nil {
				return
			}
		case <-ticker.C:
			pCtx, pCancel := context.WithTimeout(ctx, writeTimeout)
			err := conn.Ping(pCtx)
			pCancel()
			if err != nil {
				return
			}
		}
	}
}

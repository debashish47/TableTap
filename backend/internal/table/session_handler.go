package table

import (
	"errors"
	"net"
	"net/http"
	"time"

	"github.com/tabletap/backend/internal/identity"
	"github.com/tabletap/backend/internal/platform/httpx"
	"github.com/tabletap/backend/internal/platform/security"
	"github.com/tabletap/backend/internal/realtime"
	"github.com/tabletap/backend/internal/staff"
)

// SessionHandler exposes staff table-activation/closure and guest join/current-session endpoints.
type SessionHandler struct {
	svc             *SessionService
	pub             realtime.Publisher
	joinIPLimiter   *security.RateLimiter
	joinUserLimiter *security.RateLimiter
}

// NewSessionHandler constructs a SessionHandler.
func NewSessionHandler(svc *SessionService, pub realtime.Publisher) *SessionHandler {
	return &SessionHandler{
		svc:             svc,
		pub:             pub,
		joinIPLimiter:   security.NewRateLimiter(20, time.Minute),
		joinUserLimiter: security.NewRateLimiter(10, 5*time.Minute),
	}
}

type activateTableRequest struct {
	ActivationKeyTTLSeconds int `json:"activation_key_ttl_seconds"`
}

// StaffActivate handles POST /api/v1/staff/tables/{id}/activate.
func (h *SessionHandler) StaffActivate(w http.ResponseWriter, r *http.Request) {
	p, ok := staff.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.", nil)
		return
	}
	tableID := r.PathValue("id")
	if !isSafeID(tableID) {
		httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "Table was not found.", nil)
		return
	}

	var req activateTableRequest
	if r.ContentLength > 0 {
		if err := httpx.DecodeJSON(r, &req); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "The request body is invalid.", nil)
			return
		}
	}

	res, err := h.svc.ActivateTable(r.Context(), p, tableID, req.ActivationKeyTTLSeconds, httpx.RequestIDFromContext(r.Context()))
	if err != nil {
		if errors.Is(err, ErrTableUnavailable) {
			httpx.WriteError(w, http.StatusConflict, "TABLE_UNAVAILABLE", "This table is disabled and cannot be activated.", nil)
			return
		}
		writeServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res, nil)
}

// StaffCloseSession handles POST /api/v1/staff/table-sessions/{session_id}/close.
func (h *SessionHandler) StaffCloseSession(w http.ResponseWriter, r *http.Request) {
	p, ok := staff.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.", nil)
		return
	}
	sessionID := r.PathValue("session_id")
	if !isSafeID(sessionID) {
		httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "Table session was not found.", nil)
		return
	}

	if err := h.svc.CloseSession(r.Context(), p, sessionID, httpx.RequestIDFromContext(r.Context())); err != nil {
		if errors.Is(err, ErrOutstandingOrders) {
			httpx.WriteError(w, http.StatusConflict, "OUTSTANDING_ORDERS", "Complete or reject active orders before closing this table.", nil)
			return
		}
		writeServiceError(w, err)
		return
	}
	if h.pub != nil {
		h.pub.Publish(realtime.RestaurantTopic(p.RestaurantID), realtime.NewEvent(realtime.EventTableSessionClosed, map[string]any{
			"table_session_id": sessionID,
		}))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": SessionStatusClosed}, nil)
}

type guestActivateRequest struct {
	QRToken       string `json:"qr_token"`
	ActivationKey string `json:"activation_key"`
}

// GuestActivate handles POST /api/v1/table-sessions/activate.
func (h *SessionHandler) GuestActivate(w http.ResponseWriter, r *http.Request) {
	cust, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.", nil)
		return
	}

	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if !h.joinIPLimiter.Allow(host) || !h.joinUserLimiter.Allow(cust.CustomerID) {
		httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Too many activation attempts. Please ask your waiter for assistance.", nil)
		return
	}

	var req guestActivateRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "The request body is invalid.", nil)
		return
	}

	view, err := h.svc.JoinTable(r.Context(), cust, req.QRToken, req.ActivationKey, httpx.RequestIDFromContext(r.Context()))
	if err != nil {
		if errors.Is(err, ErrInvalidActivationKey) {
			httpx.WriteError(w, http.StatusUnauthorized, "INVALID_ACTIVATION_KEY", "The activation key is invalid or expired.", nil)
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An unexpected error occurred.", nil)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, view, nil)
}

// GuestCurrent handles GET /api/v1/table-sessions/current.
func (h *SessionHandler) GuestCurrent(w http.ResponseWriter, r *http.Request) {
	cust, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.", nil)
		return
	}
	view, err := h.svc.GetCurrentSession(r.Context(), cust)
	if err != nil {
		if errors.Is(err, ErrNoActiveSession) {
			httpx.WriteJSON(w, http.StatusOK, nil, nil)
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An unexpected error occurred.", nil)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, view, nil)
}

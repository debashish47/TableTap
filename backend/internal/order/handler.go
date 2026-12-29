package order

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/tabletap/backend/internal/identity"
	"github.com/tabletap/backend/internal/platform/httpx"
	"github.com/tabletap/backend/internal/realtime"
	"github.com/tabletap/backend/internal/staff"
)

// Handler exposes guest order creation, retrieval, and history endpoints.
type Handler struct {
	svc *Service
	pub realtime.Publisher
}

// NewHandler constructs an order Handler.
func NewHandler(svc *Service, pub realtime.Publisher) *Handler {
	return &Handler{svc: svc, pub: pub}
}

type placeOrderRequest struct {
	TableSessionID      string                `json:"table_session_id"`
	SpecialInstructions string                `json:"special_instructions"`
	Items               []PlaceOrderItemInput `json:"items"`
}

// PlaceOrder handles POST /api/v1/orders with mandatory Idempotency-Key header.
func (h *Handler) PlaceOrder(w http.ResponseWriter, r *http.Request) {
	cust, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.", nil)
		return
	}

	var req placeOrderRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "The request body is invalid.", nil)
		return
	}

	ord, replayed, err := h.svc.PlaceOrder(r.Context(), cust, PlaceOrderInput{
		TableSessionID:      req.TableSessionID,
		IdempotencyKey:      r.Header.Get("Idempotency-Key"),
		SpecialInstructions: req.SpecialInstructions,
		Items:               req.Items,
		RequestID:           httpx.RequestIDFromContext(r.Context()),
	})
	if err != nil {
		writeOrderError(w, err)
		return
	}

	status := http.StatusCreated
	if replayed {
		status = http.StatusOK
	} else if h.pub != nil {
		// Publish only AFTER the database transaction has committed and never on idempotent replay.
		ev := realtime.NewEvent(realtime.EventOrderCreated, map[string]any{
			"order_id":         ord.ID,
			"order_number":     ord.OrderNumber,
			"status":           ord.Status,
			"table_session_id": ord.TableSessionID,
		})
		h.pub.Publish(realtime.RestaurantTopic(ord.RestaurantID), ev)
		h.pub.Publish(realtime.CustomerTopic(cust.CustomerID), ev)
	}
	httpx.WriteJSON(w, status, ord, map[string]bool{"idempotent_replay": replayed})
}

// GetOrder handles GET /api/v1/orders/{order_id} scoped to the ordering customer.
func (h *Handler) GetOrder(w http.ResponseWriter, r *http.Request) {
	cust, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.", nil)
		return
	}
	ord, err := h.svc.GetOrderForCustomer(r.Context(), cust, r.PathValue("order_id"))
	if err != nil {
		writeOrderError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, ord, nil)
}

// ListMyOrders handles GET /api/v1/customers/me/orders.
func (h *Handler) ListMyOrders(w http.ResponseWriter, r *http.Request) {
	cust, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.", nil)
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	orders, err := h.svc.ListCustomerOrders(r.Context(), cust, limit)
	if err != nil {
		writeOrderError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, orders, nil)
}

// ListStaffOrders handles GET /api/v1/staff/orders scoped to the authenticated staff restaurant.
func (h *Handler) ListStaffOrders(w http.ResponseWriter, r *http.Request) {
	p, ok := staff.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.", nil)
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	orders, err := h.svc.ListStaffOrders(
		r.Context(),
		p,
		r.URL.Query().Get("status"),
		r.URL.Query().Get("table_session_id"),
		limit,
	)
	if err != nil {
		writeOrderError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, orders, nil)
}

type updateOrderStatusRequest struct {
	Status string `json:"status"`
	Reason string `json:"reason"`
}

// UpdateOrderStatus handles PATCH /api/v1/staff/orders/{id}/status.
func (h *Handler) UpdateOrderStatus(w http.ResponseWriter, r *http.Request) {
	p, ok := staff.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.", nil)
		return
	}
	var req updateOrderStatusRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "The request body is invalid.", nil)
		return
	}
	ord, err := h.svc.TransitionOrderStatus(r.Context(), p, r.PathValue("id"), req.Status, req.Reason, httpx.RequestIDFromContext(r.Context()))
	if err != nil {
		writeOrderError(w, err)
		return
	}
	h.publishStatusChanged(ord)
	ord.CustomerID = ""
	httpx.WriteJSON(w, http.StatusOK, ord, nil)
}

// MarkServed handles PATCH /api/v1/staff/orders/{id}/served.
func (h *Handler) MarkServed(w http.ResponseWriter, r *http.Request) {
	p, ok := staff.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.", nil)
		return
	}
	ord, err := h.svc.TransitionOrderStatus(r.Context(), p, r.PathValue("id"), StatusServed, "", httpx.RequestIDFromContext(r.Context()))
	if err != nil {
		writeOrderError(w, err)
		return
	}
	h.publishStatusChanged(ord)
	ord.CustomerID = ""
	httpx.WriteJSON(w, http.StatusOK, ord, nil)
}

func (h *Handler) publishStatusChanged(ord Order) {
	if h.pub == nil {
		return
	}
	ev := realtime.NewEvent(realtime.EventOrderStatusChanged, map[string]any{
		"order_id":         ord.ID,
		"order_number":     ord.OrderNumber,
		"status":           ord.Status,
		"table_session_id": ord.TableSessionID,
	})
	h.pub.Publish(realtime.RestaurantTopic(ord.RestaurantID), ev)
	if ord.CustomerID != "" {
		h.pub.Publish(realtime.CustomerTopic(ord.CustomerID), ev)
	}
}

func writeOrderError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrValidation):
		httpx.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Please check your order and try again.", []httpx.ErrorDetail{
			{Message: strings.TrimPrefix(err.Error(), ErrValidation.Error()+": ")},
		})
	case errors.Is(err, ErrSessionInactive):
		httpx.WriteError(w, http.StatusConflict, "TABLE_SESSION_CLOSED", "Your table session is closed or inactive. Please ask your waiter for assistance.", nil)
	case errors.Is(err, ErrItemUnavailable):
		httpx.WriteError(w, http.StatusConflict, "ITEM_UNAVAILABLE", "One or more items in your order are no longer available.", nil)
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "Order was not found.", nil)
	case errors.Is(err, ErrForbidden):
		httpx.WriteError(w, http.StatusForbidden, "FORBIDDEN", "You do not have permission to perform this action.", nil)
	case errors.Is(err, ErrInvalidStatus):
		httpx.WriteError(w, http.StatusConflict, "INVALID_STATUS_TRANSITION", "That order status change is not allowed.", nil)
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An unexpected error occurred.", nil)
	}
}

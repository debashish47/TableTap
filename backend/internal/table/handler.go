package table

import (
	"errors"
	"net/http"
	"strings"

	"github.com/tabletap/backend/internal/platform/httpx"
	"github.com/tabletap/backend/internal/staff"
)

// Handler exposes staff table-management and public QR discovery endpoints.
type Handler struct {
	svc *Service
}

// NewHandler constructs a table Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// List returns dining tables for the authenticated staff member's restaurant.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	p, ok := staff.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.", nil)
		return
	}

	tables, err := h.svc.List(r.Context(), p)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, tables, nil)
}

type createTableRequest struct {
	TableNumber string `json:"table_number"`
	DisplayName string `json:"display_name"`
}

// Create adds a dining table and returns its opaque QR token once.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	p, ok := staff.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.", nil)
		return
	}

	var req createTableRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "The request body is invalid.", nil)
		return
	}

	res, err := h.svc.Create(r.Context(), p, CreateInput{
		TableNumber: req.TableNumber,
		DisplayName: req.DisplayName,
		RequestID:   httpx.RequestIDFromContext(r.Context()),
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, res, nil)
}

type updateTableRequest struct {
	TableNumber *string `json:"table_number"`
	DisplayName *string `json:"display_name"`
	IsActive    *bool   `json:"is_active"`
}

// Update edits an existing dining table scoped to the admin's restaurant.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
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

	var req updateTableRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "The request body is invalid.", nil)
		return
	}

	updated, err := h.svc.Update(r.Context(), p, UpdateInput{
		TableID:     tableID,
		TableNumber: req.TableNumber,
		DisplayName: req.DisplayName,
		IsActive:    req.IsActive,
		RequestID:   httpx.RequestIDFromContext(r.Context()),
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, updated, nil)
}

// RegenerateQR rotates a table's QR token and returns the new token once.
func (h *Handler) RegenerateQR(w http.ResponseWriter, r *http.Request) {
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

	res, err := h.svc.RegenerateQR(r.Context(), p, tableID, httpx.RequestIDFromContext(r.Context()))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res, nil)
}

// LookupPublicQR resolves an opaque QR token for the guest landing screen.
func (h *Handler) LookupPublicQR(w http.ResponseWriter, r *http.Request) {
	qrToken := r.PathValue("qr_token")
	ctxInfo, err := h.svc.LookupPublicQR(r.Context(), qrToken)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "QR_NOT_FOUND", "This QR code is invalid or unavailable.", nil)
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An unexpected error occurred.", nil)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, ctxInfo, nil)
}

func writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrForbidden):
		httpx.WriteError(w, http.StatusForbidden, "FORBIDDEN", "You do not have permission to perform this action.", nil)
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "Table was not found.", nil)
	case errors.Is(err, ErrConflict):
		httpx.WriteError(w, http.StatusConflict, "CONFLICT", "A table with that number already exists.", nil)
	case errors.Is(err, ErrValidation):
		httpx.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Please check the table details and try again.", []httpx.ErrorDetail{
			{Message: strings.TrimPrefix(err.Error(), ErrValidation.Error()+": ")},
		})
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An unexpected error occurred.", nil)
	}
}

func isSafeID(id string) bool {
	if len(id) == 0 || len(id) > 64 {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isHex && c != '-' {
			return false
		}
	}
	return true
}

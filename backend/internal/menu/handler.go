package menu

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/tabletap/backend/internal/identity"
	"github.com/tabletap/backend/internal/platform/httpx"
	"github.com/tabletap/backend/internal/staff"
)

// ActiveRestaurantResolver resolves the restaurant ID from the authenticated guest's active table session.
type ActiveRestaurantResolver func(ctx context.Context, customerID string) (restaurantID string, err error)

// Handler exposes admin menu CRUD and guest menu browsing endpoints.
type Handler struct {
	svc              *Service
	resolveActiveRes ActiveRestaurantResolver
}

// NewHandler constructs a menu Handler.
func NewHandler(svc *Service, resolver ActiveRestaurantResolver) *Handler {
	return &Handler{svc: svc, resolveActiveRes: resolver}
}

func (h *Handler) ListAdminCategories(w http.ResponseWriter, r *http.Request) {
	p, ok := staff.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.", nil)
		return
	}
	cats, err := h.svc.ListAdminCategories(r.Context(), p)
	if err != nil {
		writeMenuError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, cats, nil)
}

type createCategoryRequest struct {
	Name         string `json:"name"`
	DisplayOrder int    `json:"display_order"`
}

func (h *Handler) CreateCategory(w http.ResponseWriter, r *http.Request) {
	p, ok := staff.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.", nil)
		return
	}
	var req createCategoryRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "The request body is invalid.", nil)
		return
	}
	cat, err := h.svc.CreateCategory(r.Context(), p, req.Name, req.DisplayOrder, httpx.RequestIDFromContext(r.Context()))
	if err != nil {
		writeMenuError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, cat, nil)
}

type updateCategoryRequest struct {
	Name         *string `json:"name"`
	DisplayOrder *int    `json:"display_order"`
	IsActive     *bool   `json:"is_active"`
}

func (h *Handler) UpdateCategory(w http.ResponseWriter, r *http.Request) {
	p, ok := staff.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.", nil)
		return
	}
	id := r.PathValue("id")
	if !isUUIDLike(id) {
		httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "Category was not found.", nil)
		return
	}
	var req updateCategoryRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "The request body is invalid.", nil)
		return
	}
	cat, err := h.svc.UpdateCategory(r.Context(), p, id, req.Name, req.DisplayOrder, req.IsActive, httpx.RequestIDFromContext(r.Context()))
	if err != nil {
		writeMenuError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, cat, nil)
}

func (h *Handler) ListAdminItems(w http.ResponseWriter, r *http.Request) {
	p, ok := staff.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.", nil)
		return
	}
	items, err := h.svc.ListAdminItems(r.Context(), p)
	if err != nil {
		writeMenuError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, items, nil)
}

type createItemRequest struct {
	CategoryID   string `json:"category_id"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	PriceMinor   int64  `json:"price_minor"`
	ImageURL     string `json:"image_url"`
	DisplayOrder int    `json:"display_order"`
}

func (h *Handler) CreateItem(w http.ResponseWriter, r *http.Request) {
	p, ok := staff.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.", nil)
		return
	}
	var req createItemRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "The request body is invalid.", nil)
		return
	}
	if !isUUIDLike(req.CategoryID) {
		httpx.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid category_id.", nil)
		return
	}
	item, err := h.svc.CreateItem(r.Context(), p, CreateItemInput{
		CategoryID:   req.CategoryID,
		Name:         req.Name,
		Description:  req.Description,
		PriceMinor:   req.PriceMinor,
		ImageURL:     req.ImageURL,
		DisplayOrder: req.DisplayOrder,
		RequestID:    httpx.RequestIDFromContext(r.Context()),
	})
	if err != nil {
		writeMenuError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, item, nil)
}

type updateItemRequest struct {
	CategoryID   *string `json:"category_id"`
	Name         *string `json:"name"`
	Description  *string `json:"description"`
	PriceMinor   *int64  `json:"price_minor"`
	ImageURL     *string `json:"image_url"`
	DisplayOrder *int    `json:"display_order"`
}

func (h *Handler) UpdateItem(w http.ResponseWriter, r *http.Request) {
	p, ok := staff.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.", nil)
		return
	}
	id := r.PathValue("id")
	if !isUUIDLike(id) {
		httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "Menu item was not found.", nil)
		return
	}
	var req updateItemRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "The request body is invalid.", nil)
		return
	}
	item, err := h.svc.UpdateItem(r.Context(), p, UpdateItemInput{
		ItemID:       id,
		CategoryID:   req.CategoryID,
		Name:         req.Name,
		Description:  req.Description,
		PriceMinor:   req.PriceMinor,
		ImageURL:     req.ImageURL,
		DisplayOrder: req.DisplayOrder,
		RequestID:    httpx.RequestIDFromContext(r.Context()),
	})
	if err != nil {
		writeMenuError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item, nil)
}

type availabilityRequest struct {
	IsAvailable bool `json:"is_available"`
}

func (h *Handler) SetItemAvailability(w http.ResponseWriter, r *http.Request) {
	p, ok := staff.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.", nil)
		return
	}
	id := r.PathValue("id")
	if !isUUIDLike(id) {
		httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "Menu item was not found.", nil)
		return
	}
	var req availabilityRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "The request body is invalid.", nil)
		return
	}
	item, err := h.svc.SetItemAvailability(r.Context(), p, id, req.IsAvailable, httpx.RequestIDFromContext(r.Context()))
	if err != nil {
		writeMenuError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item, nil)
}

type createGroupRequest struct {
	Name          string `json:"name"`
	SelectionType string `json:"selection_type"`
	MinSelect     int    `json:"min_select"`
	MaxSelect     int    `json:"max_select"`
	Required      bool   `json:"required"`
	DisplayOrder  int    `json:"display_order"`
}

func (h *Handler) CreateCustomizationGroup(w http.ResponseWriter, r *http.Request) {
	p, ok := staff.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.", nil)
		return
	}
	itemID := r.PathValue("id")
	if !isUUIDLike(itemID) {
		httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "Menu item was not found.", nil)
		return
	}
	var req createGroupRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "The request body is invalid.", nil)
		return
	}
	g, err := h.svc.CreateCustomizationGroup(r.Context(), p, CreateGroupInput{
		ItemID:        itemID,
		Name:          req.Name,
		SelectionType: req.SelectionType,
		MinSelect:     req.MinSelect,
		MaxSelect:     req.MaxSelect,
		IsRequired:    req.Required,
		DisplayOrder:  req.DisplayOrder,
		RequestID:     httpx.RequestIDFromContext(r.Context()),
	})
	if err != nil {
		writeMenuError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, g, nil)
}

type createOptionRequest struct {
	Name            string `json:"name"`
	PriceDeltaMinor int64  `json:"price_delta_minor"`
	IsAvailable     *bool  `json:"is_available"`
	DisplayOrder    int    `json:"display_order"`
}

func (h *Handler) CreateCustomizationOption(w http.ResponseWriter, r *http.Request) {
	p, ok := staff.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.", nil)
		return
	}
	groupID := r.PathValue("id")
	if !isUUIDLike(groupID) {
		httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "Customization group was not found.", nil)
		return
	}
	var req createOptionRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "The request body is invalid.", nil)
		return
	}
	avail := true
	if req.IsAvailable != nil {
		avail = *req.IsAvailable
	}
	o, err := h.svc.CreateCustomizationOption(r.Context(), p, CreateOptionInput{
		GroupID:         groupID,
		Name:            req.Name,
		PriceDeltaMinor: req.PriceDeltaMinor,
		IsAvailable:     avail,
		DisplayOrder:    req.DisplayOrder,
		RequestID:       httpx.RequestIDFromContext(r.Context()),
	})
	if err != nil {
		writeMenuError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, o, nil)
}

// GetGuestMenu serves GET /api/v1/restaurants/{restaurant_id}/menu strictly scoped to the guest's active table session.
func (h *Handler) GetGuestMenu(w http.ResponseWriter, r *http.Request) {
	cust, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.", nil)
		return
	}
	activeRestID, err := h.resolveActiveRes(r.Context(), cust.CustomerID)
	if err != nil {
		httpx.WriteError(w, http.StatusForbidden, "TABLE_SESSION_REQUIRED", "Please activate a table before browsing the menu.", nil)
		return
	}
	requestedRestID := r.PathValue("restaurant_id")
	if !isUUIDLike(requestedRestID) || requestedRestID != activeRestID {
		httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "Menu was not found.", nil)
		return
	}

	view, err := h.svc.GetGuestMenu(r.Context(), activeRestID, r.URL.Query().Get("category_id"), r.URL.Query().Get("search"))
	if err != nil {
		writeMenuError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, view, nil)
}

// GetGuestItemDetail serves GET /api/v1/menu/items/{item_id} scoped to the guest's active table session.
func (h *Handler) GetGuestItemDetail(w http.ResponseWriter, r *http.Request) {
	cust, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.", nil)
		return
	}
	activeRestID, err := h.resolveActiveRes(r.Context(), cust.CustomerID)
	if err != nil {
		httpx.WriteError(w, http.StatusForbidden, "TABLE_SESSION_REQUIRED", "Please activate a table before viewing menu items.", nil)
		return
	}
	itemID := r.PathValue("item_id")
	if !isUUIDLike(itemID) {
		httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "Menu item was not found.", nil)
		return
	}

	item, err := h.svc.GetGuestItemDetail(r.Context(), activeRestID, itemID)
	if err != nil {
		writeMenuError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item, nil)
}

func writeMenuError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrForbidden):
		httpx.WriteError(w, http.StatusForbidden, "FORBIDDEN", "You do not have permission to perform this action.", nil)
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "Menu resource was not found.", nil)
	case errors.Is(err, ErrConflict):
		httpx.WriteError(w, http.StatusConflict, "CONFLICT", "A menu resource with that name already exists.", nil)
	case errors.Is(err, ErrValidation):
		httpx.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Please check the menu details and try again.", []httpx.ErrorDetail{
			{Message: strings.TrimPrefix(err.Error(), ErrValidation.Error()+": ")},
		})
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An unexpected error occurred.", nil)
	}
}

func isUUIDLike(id string) bool {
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

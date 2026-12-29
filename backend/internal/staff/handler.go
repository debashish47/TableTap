package staff

import (
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/tabletap/backend/internal/platform/httpx"
	"github.com/tabletap/backend/internal/platform/security"
)

// Handler exposes staff auth and admin staff-management HTTP endpoints.
type Handler struct {
	svc               *Service
	sessionCookieName string
	csrfCookieName    string
	secureCookies     bool
	loginIPLimiter    *security.RateLimiter
	loginKeyLimiter   *security.RateLimiter
}

// HandlerConfig groups HTTP-layer cookie and throttling settings.
type HandlerConfig struct {
	SessionCookieName    string
	CSRFCookieName       string
	SecureCookies        bool
	LoginRateLimitPerMin int
}

// NewHandler constructs a staff Handler.
func NewHandler(svc *Service, cfg HandlerConfig) *Handler {
	limit := cfg.LoginRateLimitPerMin
	if limit <= 0 {
		limit = 10
	}
	return &Handler{
		svc:               svc,
		sessionCookieName: cfg.SessionCookieName,
		csrfCookieName:    cfg.CSRFCookieName,
		secureCookies:     cfg.SecureCookies,
		loginIPLimiter:    security.NewRateLimiter(limit*3, time.Minute),
		loginKeyLimiter:   security.NewRateLimiter(limit, time.Minute),
	}
}

type loginRequest struct {
	RestaurantSlug string `json:"restaurant_slug"`
	PhoneNumber    string `json:"phone_number"`
	Password       string `json:"password"`
}

// Login authenticates a staff user and sets HttpOnly session + readable CSRF cookies.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "The request body is invalid.", nil)
		return
	}

	ip := clientIP(r)
	accountKey := ip + "|" + strings.ToLower(strings.TrimSpace(req.RestaurantSlug)) + "|" + strings.TrimSpace(req.PhoneNumber)
	if !h.loginIPLimiter.Allow(ip) || !h.loginKeyLimiter.Allow(accountKey) {
		httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Too many login attempts. Please try again later.", nil)
		return
	}

	result, err := h.svc.Login(r.Context(), LoginInput{
		RestaurantSlug: req.RestaurantSlug,
		PhoneNumber:    req.PhoneNumber,
		Password:       req.Password,
		RequestID:      httpx.RequestIDFromContext(r.Context()),
	})
	if err != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			httpx.WriteError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Invalid credentials.", nil)
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An unexpected error occurred.", nil)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     h.sessionCookieName,
		Value:    result.SessionToken,
		Path:     "/",
		Expires:  result.ExpiresAt,
		HttpOnly: true,
		Secure:   h.secureCookies,
		SameSite: http.SameSiteLaxMode,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     h.csrfCookieName,
		Value:    result.CSRFToken,
		Path:     "/",
		Expires:  result.ExpiresAt,
		HttpOnly: false,
		Secure:   h.secureCookies,
		SameSite: http.SameSiteLaxMode,
	})

	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"staff": map[string]any{
			"id":              result.Principal.StaffUserID,
			"restaurant_id":   result.Principal.RestaurantID,
			"restaurant_slug": result.Principal.RestaurantSlug,
			"name":            result.Principal.Name,
			"role":            result.Principal.Role,
		},
		"csrf_token": result.CSRFToken,
	}, nil)
}

// Logout revokes the active session and clears auth cookies.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	p, ok := PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.", nil)
		return
	}

	if err := h.svc.Logout(r.Context(), p, httpx.RequestIDFromContext(r.Context())); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An unexpected error occurred.", nil)
		return
	}

	h.clearCookie(w, h.sessionCookieName, true)
	h.clearCookie(w, h.csrfCookieName, false)
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{"logged_out": true}, nil)
}

// Me returns the authenticated staff identity without sensitive fields.
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	p, ok := PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.", nil)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"id":              p.StaffUserID,
		"restaurant_id":   p.RestaurantID,
		"restaurant_slug": p.RestaurantSlug,
		"name":            p.Name,
		"role":            p.Role,
	}, nil)
}

// ListStaff returns staff accounts for the authenticated admin's restaurant.
func (h *Handler) ListStaff(w http.ResponseWriter, r *http.Request) {
	p, ok := PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.", nil)
		return
	}

	users, err := h.svc.ListStaff(r.Context(), p)
	if err != nil {
		if errors.Is(err, ErrForbidden) {
			httpx.WriteError(w, http.StatusForbidden, "FORBIDDEN", "You do not have permission to perform this action.", nil)
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An unexpected error occurred.", nil)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, users, nil)
}

type createStaffRequest struct {
	Name        string `json:"name"`
	PhoneNumber string `json:"phone_number"`
	Role        string `json:"role"`
	Password    string `json:"password"`
}

// CreateStaff creates a staff account inside the authenticated admin's restaurant.
func (h *Handler) CreateStaff(w http.ResponseWriter, r *http.Request) {
	p, ok := PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.", nil)
		return
	}

	var req createStaffRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "The request body is invalid.", nil)
		return
	}

	created, err := h.svc.CreateStaff(r.Context(), p, CreateStaffInput{
		Name:        req.Name,
		PhoneNumber: req.PhoneNumber,
		Role:        Role(strings.ToUpper(strings.TrimSpace(req.Role))),
		Password:    req.Password,
		RequestID:   httpx.RequestIDFromContext(r.Context()),
	})
	if err != nil {
		switch {
		case errors.Is(err, ErrForbidden):
			httpx.WriteError(w, http.StatusForbidden, "FORBIDDEN", "You do not have permission to perform this action.", nil)
		case errors.Is(err, ErrValidation):
			httpx.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Please check the staff details and try again.", []httpx.ErrorDetail{
				{Message: strings.TrimPrefix(err.Error(), ErrValidation.Error()+": ")},
			})
		case errors.Is(err, ErrConflict):
			httpx.WriteError(w, http.StatusConflict, "CONFLICT", "A staff account with that phone number already exists.", nil)
		default:
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An unexpected error occurred.", nil)
		}
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, created, nil)
}

func (h *Handler) clearCookie(w http.ResponseWriter, name string, httpOnly bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
		HttpOnly: httpOnly,
		Secure:   h.secureCookies,
		SameSite: http.SameSiteLaxMode,
	})
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

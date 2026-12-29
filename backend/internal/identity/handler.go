package identity

import (
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/tabletap/backend/internal/platform/httpx"
	"github.com/tabletap/backend/internal/platform/security"
)

// Handler exposes customer registration, OTP verification, session, and profile endpoints.
type Handler struct {
	svc               *Service
	sessionCookieName string
	csrfCookieName    string
	secureCookies     bool
	otpIPLimiter      *security.RateLimiter
	otpPhoneLimiter   *security.RateLimiter
	verifyIPLimiter   *security.RateLimiter
}

// HandlerConfig configures cookie names and rate-limit thresholds.
type HandlerConfig struct {
	SessionCookieName string
	CSRFCookieName    string
	SecureCookies     bool
}

// NewHandler constructs an identity Handler.
func NewHandler(svc *Service, cfg HandlerConfig) *Handler {
	return &Handler{
		svc:               svc,
		sessionCookieName: cfg.SessionCookieName,
		csrfCookieName:    cfg.CSRFCookieName,
		secureCookies:     cfg.SecureCookies,
		otpIPLimiter:      security.NewRateLimiter(15, time.Minute),
		otpPhoneLimiter:   security.NewRateLimiter(5, 10*time.Minute),
		verifyIPLimiter:   security.NewRateLimiter(20, time.Minute),
	}
}

type registerRequest struct {
	Name        string `json:"name"`
	PhoneNumber string `json:"phone_number"`
	DateOfBirth string `json:"date_of_birth"`
}

// Register handles POST /api/v1/auth/register.
func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "The request body is invalid.", nil)
		return
	}

	if !h.allowOTPSend(r, req.PhoneNumber) {
		httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Too many verification requests. Please wait before trying again.", nil)
		return
	}

	res, err := h.svc.Register(r.Context(), RegisterInput{
		Name:        req.Name,
		PhoneNumber: req.PhoneNumber,
		DateOfBirth: req.DateOfBirth,
		RequestID:   httpx.RequestIDFromContext(r.Context()),
	})
	if err != nil {
		writeIdentityError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res, nil)
}

type sendOTPRequest struct {
	PhoneNumber string `json:"phone_number"`
	Purpose     string `json:"purpose"`
}

// SendOTP handles POST /api/v1/auth/send-otp for returning login or resend.
func (h *Handler) SendOTP(w http.ResponseWriter, r *http.Request) {
	var req sendOTPRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "The request body is invalid.", nil)
		return
	}

	if !h.allowOTPSend(r, req.PhoneNumber) {
		httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Too many verification requests. Please wait before trying again.", nil)
		return
	}

	res, err := h.svc.SendLoginOTP(r.Context(), req.PhoneNumber, httpx.RequestIDFromContext(r.Context()))
	if err != nil {
		writeIdentityError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res, nil)
}

type verifyOTPRequest struct {
	VerificationID string `json:"verification_id"`
	OTP            string `json:"otp"`
}

// VerifyOTP handles POST /api/v1/auth/verify-otp and sets HttpOnly session + CSRF cookies.
func (h *Handler) VerifyOTP(w http.ResponseWriter, r *http.Request) {
	if !h.verifyIPLimiter.Allow(clientIP(r)) {
		httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Too many verification attempts. Please try again later.", nil)
		return
	}

	var req verifyOTPRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "The request body is invalid.", nil)
		return
	}

	res, err := h.svc.VerifyOTP(r.Context(), req.VerificationID, req.OTP, httpx.RequestIDFromContext(r.Context()))
	if err != nil {
		writeIdentityError(w, err)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     h.sessionCookieName,
		Value:    res.SessionToken,
		Path:     "/",
		Expires:  res.ExpiresAt,
		HttpOnly: true,
		Secure:   h.secureCookies,
		SameSite: http.SameSiteLaxMode,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     h.csrfCookieName,
		Value:    res.CSRFToken,
		Path:     "/",
		Expires:  res.ExpiresAt,
		HttpOnly: false,
		Secure:   h.secureCookies,
		SameSite: http.SameSiteLaxMode,
	})

	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"customer":      res.Customer,
		"authenticated": true,
		"csrf_token":    res.CSRFToken,
	}, nil)
}

// Logout handles POST /api/v1/auth/logout.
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

// Me handles GET /api/v1/customers/me.
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	p, ok := PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.", nil)
		return
	}
	profile, err := h.svc.GetProfile(r.Context(), p)
	if err != nil {
		writeIdentityError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, profile, nil)
}

type updateProfileRequest struct {
	Name string `json:"name"`
}

// UpdateMe handles PATCH /api/v1/customers/me.
func (h *Handler) UpdateMe(w http.ResponseWriter, r *http.Request) {
	p, ok := PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.", nil)
		return
	}
	var req updateProfileRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "The request body is invalid.", nil)
		return
	}
	profile, err := h.svc.UpdateProfile(r.Context(), p, req.Name, httpx.RequestIDFromContext(r.Context()))
	if err != nil {
		writeIdentityError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, profile, nil)
}

func (h *Handler) allowOTPSend(r *http.Request, rawPhone string) bool {
	ip := clientIP(r)
	if !h.otpIPLimiter.Allow(ip) {
		return false
	}
	if norm, err := security.NormalizeE164(rawPhone); err == nil {
		return h.otpPhoneLimiter.Allow(norm)
	}
	return true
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

func writeIdentityError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrValidation):
		httpx.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Please check your details and try again.", []httpx.ErrorDetail{
			{Message: strings.TrimPrefix(err.Error(), ErrValidation.Error()+": ")},
		})
	case errors.Is(err, ErrRateLimited):
		httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Please wait before requesting another verification code.", nil)
	case errors.Is(err, ErrInvalidOTP):
		httpx.WriteError(w, http.StatusUnauthorized, "INVALID_OTP", "The verification code is invalid or expired.", nil)
	case errors.Is(err, ErrOTPDelivery):
		httpx.WriteError(w, http.StatusServiceUnavailable, "OTP_UNAVAILABLE", "Unable to send verification code right now. Please try again.", nil)
	case errors.Is(err, ErrUnauth):
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.", nil)
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An unexpected error occurred.", nil)
	}
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

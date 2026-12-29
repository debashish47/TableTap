package identity

import (
	"context"
	"net/http"

	"github.com/tabletap/backend/internal/platform/httpx"
	"github.com/tabletap/backend/internal/platform/security"
)

type ctxKey string

const (
	principalKey   ctxKey = "customer_principal"
	CSRFHeaderName        = "X-CSRF-Token"
)

// PrincipalFromContext returns the authenticated customer Principal if present.
func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey).(Principal)
	return p, ok
}

// RequireAuth validates the customer session cookie and attaches Principal to the request context.
func RequireAuth(svc *Service, cookieName string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie(cookieName)
			if err != nil || cookie.Value == "" {
				httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.", nil)
				return
			}
			principal, err := svc.Authenticate(r.Context(), cookie.Value)
			if err != nil {
				httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.", nil)
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey, principal)))
		})
	}
}

// RequireCSRF enforces session-bound CSRF validation on cookie-authenticated customer mutations.
func RequireCSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := PrincipalFromContext(r.Context())
		if !ok {
			httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.", nil)
			return
		}
		rawToken := r.Header.Get(CSRFHeaderName)
		if rawToken == "" || !security.ConstantTimeEqualHash(security.HashToken(rawToken), p.CSRFTokenHash) {
			httpx.WriteError(w, http.StatusForbidden, "CSRF_INVALID", "Invalid or missing CSRF token.", nil)
			return
		}
		next.ServeHTTP(w, r)
	})
}

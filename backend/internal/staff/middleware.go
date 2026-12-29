package staff

import (
	"context"
	"net/http"

	"github.com/tabletap/backend/internal/platform/httpx"
	"github.com/tabletap/backend/internal/platform/security"
)

type ctxKey string

const (
	principalKey   ctxKey = "staff_principal"
	CSRFHeaderName        = "X-CSRF-Token"
)

// PrincipalFromContext returns the authenticated staff Principal if present.
func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey).(Principal)
	return p, ok
}

// RequireAuth validates the staff session cookie and attaches Principal to the request context.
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

			ctx := context.WithValue(r.Context(), principalKey, principal)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireRoles allows only authenticated staff holding one of the permitted roles.
func RequireRoles(roles ...Role) func(http.Handler) http.Handler {
	allowed := make(map[Role]struct{}, len(roles))
	for _, r := range roles {
		allowed[r] = struct{}{}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := PrincipalFromContext(r.Context())
			if !ok {
				httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.", nil)
				return
			}
			if _, ok := allowed[p.Role]; !ok {
				httpx.WriteError(w, http.StatusForbidden, "FORBIDDEN", "You do not have permission to perform this action.", nil)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireCSRF enforces session-bound CSRF token verification on cookie-authenticated mutations.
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

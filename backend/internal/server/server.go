package server

import (
	"log/slog"
	"net/http"

	"github.com/tabletap/backend/internal/platform/config"
	"github.com/tabletap/backend/internal/platform/health"
	"github.com/tabletap/backend/internal/platform/httpx"
	"github.com/tabletap/backend/internal/staff"
	"github.com/tabletap/backend/internal/table"
)

// Dependencies groups domain services and handlers wired into the HTTP server.
type Dependencies struct {
	Pinger       health.Pinger
	StaffService *staff.Service
	StaffHandler *staff.Handler
	TableHandler *table.Handler
}

// New constructs the configured HTTP handler and server timeouts.
func New(cfg config.Config, log *slog.Logger, deps Dependencies) *http.Server {
	mux := http.NewServeMux()

	healthHandler := health.NewHandler(deps.Pinger, log)
	mux.HandleFunc("GET /health/live", healthHandler.Live)
	mux.HandleFunc("GET /health/ready", healthHandler.Ready)

	if deps.StaffService != nil && deps.StaffHandler != nil {
		requireAuth := staff.RequireAuth(deps.StaffService, cfg.StaffCookieName)
		requireAdmin := staff.RequireRoles(staff.RoleAdmin)

		mux.HandleFunc("POST /api/v1/staff/auth/login", deps.StaffHandler.Login)
		mux.Handle("POST /api/v1/staff/auth/logout", chain(http.HandlerFunc(deps.StaffHandler.Logout), requireAuth, staff.RequireCSRF))
		mux.Handle("GET /api/v1/staff/auth/me", chain(http.HandlerFunc(deps.StaffHandler.Me), requireAuth))

		mux.Handle("GET /api/v1/admin/staff", chain(http.HandlerFunc(deps.StaffHandler.ListStaff), requireAuth, requireAdmin))
		mux.Handle("POST /api/v1/admin/staff", chain(http.HandlerFunc(deps.StaffHandler.CreateStaff), requireAuth, staff.RequireCSRF, requireAdmin))

		if deps.TableHandler != nil {
			requireAnyStaff := staff.RequireRoles(staff.RoleAdmin, staff.RoleWaiter, staff.RoleKitchen)
			mux.Handle("GET /api/v1/staff/tables", chain(http.HandlerFunc(deps.TableHandler.List), requireAuth, requireAnyStaff))
			mux.Handle("POST /api/v1/staff/tables", chain(http.HandlerFunc(deps.TableHandler.Create), requireAuth, staff.RequireCSRF, requireAdmin))
			mux.Handle("PATCH /api/v1/staff/tables/{id}", chain(http.HandlerFunc(deps.TableHandler.Update), requireAuth, staff.RequireCSRF, requireAdmin))
			mux.Handle("POST /api/v1/staff/tables/{id}/qr/regenerate", chain(http.HandlerFunc(deps.TableHandler.RegenerateQR), requireAuth, staff.RequireCSRF, requireAdmin))
		}
	}

	if deps.TableHandler != nil {
		mux.HandleFunc("GET /api/v1/public/qr/{qr_token}", deps.TableHandler.LookupPublicQR)
	}

	// Return consistent JSON envelopes for unmatched routes.
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "The requested resource was not found.", nil)
	})

	handler := chain(
		mux,
		httpx.Recover(log),
		httpx.RequestID,
		httpx.SecurityHeaders(cfg.IsProduction()),
		httpx.CORS(cfg.AllowedOrigins),
		httpx.AccessLog(log),
		httpx.MaxBodyBytes(cfg.MaxRequestBodyBytes),
	)

	return &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: cfg.ReadTimeout,
		ReadTimeout:       cfg.ReadTimeout,
		WriteTimeout:      cfg.WriteTimeout,
		IdleTimeout:       cfg.IdleTimeout,
		MaxHeaderBytes:    1 << 20, // 1 MiB
	}
}

func chain(h http.Handler, middlewares ...func(http.Handler) http.Handler) http.Handler {
	for i := len(middlewares) - 1; i >= 0; i-- {
		h = middlewares[i](h)
	}
	return h
}

package server

import (
	"log/slog"
	"net/http"

	"github.com/tabletap/backend/internal/identity"
	"github.com/tabletap/backend/internal/menu"
	"github.com/tabletap/backend/internal/order"
	"github.com/tabletap/backend/internal/platform/config"
	"github.com/tabletap/backend/internal/platform/health"
	"github.com/tabletap/backend/internal/platform/httpx"
	"github.com/tabletap/backend/internal/realtime"
	"github.com/tabletap/backend/internal/staff"
	"github.com/tabletap/backend/internal/table"
)

// Dependencies groups domain services and handlers wired into the HTTP server.
type Dependencies struct {
	Pinger          health.Pinger
	StaffService    *staff.Service
	StaffHandler    *staff.Handler
	IdentityService *identity.Service
	IdentityHandler *identity.Handler
	TableHandler    *table.Handler
	SessionHandler  *table.SessionHandler
	MenuHandler     *menu.Handler
	OrderHandler    *order.Handler
	RealtimeHandler *realtime.Handler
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

		if deps.SessionHandler != nil {
			requireFloorStaff := staff.RequireRoles(staff.RoleWaiter, staff.RoleAdmin)
			mux.Handle("POST /api/v1/staff/tables/{id}/activate", chain(http.HandlerFunc(deps.SessionHandler.StaffActivate), requireAuth, staff.RequireCSRF, requireFloorStaff))
			mux.Handle("POST /api/v1/staff/table-sessions/{session_id}/close", chain(http.HandlerFunc(deps.SessionHandler.StaffCloseSession), requireAuth, staff.RequireCSRF, requireFloorStaff))
		}

		if deps.OrderHandler != nil {
			requireAnyStaff := staff.RequireRoles(staff.RoleAdmin, staff.RoleWaiter, staff.RoleKitchen)
			requireFloorStaff := staff.RequireRoles(staff.RoleWaiter, staff.RoleAdmin)
			mux.Handle("GET /api/v1/staff/orders", chain(http.HandlerFunc(deps.OrderHandler.ListStaffOrders), requireAuth, requireAnyStaff))
			mux.Handle("PATCH /api/v1/staff/orders/{id}/status", chain(http.HandlerFunc(deps.OrderHandler.UpdateOrderStatus), requireAuth, staff.RequireCSRF, requireAnyStaff))
			mux.Handle("PATCH /api/v1/staff/orders/{id}/served", chain(http.HandlerFunc(deps.OrderHandler.MarkServed), requireAuth, staff.RequireCSRF, requireFloorStaff))
		}

		if deps.MenuHandler != nil {
			mux.Handle("GET /api/v1/admin/menu/categories", chain(http.HandlerFunc(deps.MenuHandler.ListAdminCategories), requireAuth, requireAdmin))
			mux.Handle("POST /api/v1/admin/menu/categories", chain(http.HandlerFunc(deps.MenuHandler.CreateCategory), requireAuth, staff.RequireCSRF, requireAdmin))
			mux.Handle("PATCH /api/v1/admin/menu/categories/{id}", chain(http.HandlerFunc(deps.MenuHandler.UpdateCategory), requireAuth, staff.RequireCSRF, requireAdmin))
			mux.Handle("GET /api/v1/admin/menu/items", chain(http.HandlerFunc(deps.MenuHandler.ListAdminItems), requireAuth, requireAdmin))
			mux.Handle("POST /api/v1/admin/menu/items", chain(http.HandlerFunc(deps.MenuHandler.CreateItem), requireAuth, staff.RequireCSRF, requireAdmin))
			mux.Handle("PATCH /api/v1/admin/menu/items/{id}", chain(http.HandlerFunc(deps.MenuHandler.UpdateItem), requireAuth, staff.RequireCSRF, requireAdmin))
			mux.Handle("PATCH /api/v1/admin/menu/items/{id}/availability", chain(http.HandlerFunc(deps.MenuHandler.SetItemAvailability), requireAuth, staff.RequireCSRF, requireAdmin))
			mux.Handle("POST /api/v1/admin/menu/items/{id}/customization-groups", chain(http.HandlerFunc(deps.MenuHandler.CreateCustomizationGroup), requireAuth, staff.RequireCSRF, requireAdmin))
			mux.Handle("POST /api/v1/admin/customization-groups/{id}/options", chain(http.HandlerFunc(deps.MenuHandler.CreateCustomizationOption), requireAuth, staff.RequireCSRF, requireAdmin))
		}

		if deps.RealtimeHandler != nil {
			mux.Handle("GET /api/v1/staff/ws", chain(http.HandlerFunc(deps.RealtimeHandler.StaffStream), requireAuth))
		}
	}

	if deps.IdentityService != nil && deps.IdentityHandler != nil {
		requireCustomer := identity.RequireAuth(deps.IdentityService, cfg.CustomerCookieName)
		mux.HandleFunc("POST /api/v1/auth/register", deps.IdentityHandler.Register)
		mux.HandleFunc("POST /api/v1/auth/send-otp", deps.IdentityHandler.SendOTP)
		mux.HandleFunc("POST /api/v1/auth/verify-otp", deps.IdentityHandler.VerifyOTP)
		mux.Handle("POST /api/v1/auth/logout", chain(http.HandlerFunc(deps.IdentityHandler.Logout), requireCustomer, identity.RequireCSRF))
		mux.Handle("GET /api/v1/customers/me", chain(http.HandlerFunc(deps.IdentityHandler.Me), requireCustomer))
		mux.Handle("PATCH /api/v1/customers/me", chain(http.HandlerFunc(deps.IdentityHandler.UpdateMe), requireCustomer, identity.RequireCSRF))

		if deps.SessionHandler != nil {
			mux.Handle("POST /api/v1/table-sessions/activate", chain(http.HandlerFunc(deps.SessionHandler.GuestActivate), requireCustomer, identity.RequireCSRF))
			mux.Handle("GET /api/v1/table-sessions/current", chain(http.HandlerFunc(deps.SessionHandler.GuestCurrent), requireCustomer))
		}

		if deps.MenuHandler != nil {
			mux.Handle("GET /api/v1/restaurants/{restaurant_id}/menu", chain(http.HandlerFunc(deps.MenuHandler.GetGuestMenu), requireCustomer))
			mux.Handle("GET /api/v1/menu/items/{item_id}", chain(http.HandlerFunc(deps.MenuHandler.GetGuestItemDetail), requireCustomer))
		}

		if deps.OrderHandler != nil {
			mux.Handle("POST /api/v1/orders", chain(http.HandlerFunc(deps.OrderHandler.PlaceOrder), requireCustomer, identity.RequireCSRF))
			mux.Handle("GET /api/v1/orders/{order_id}", chain(http.HandlerFunc(deps.OrderHandler.GetOrder), requireCustomer))
			mux.Handle("GET /api/v1/customers/me/orders", chain(http.HandlerFunc(deps.OrderHandler.ListMyOrders), requireCustomer))
		}

		if deps.RealtimeHandler != nil {
			mux.Handle("GET /api/v1/customer/ws", chain(http.HandlerFunc(deps.RealtimeHandler.CustomerStream), requireCustomer))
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

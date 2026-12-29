package health

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/tabletap/backend/internal/platform/httpx"
)

// Pinger abstracts database readiness checks for unit testing.
type Pinger interface {
	PingContext(ctx context.Context) error
}

// Handler serves /health/live and /health/ready without exposing internal details.
type Handler struct {
	pinger Pinger
	log    *slog.Logger
}

// NewHandler constructs a health Handler.
func NewHandler(pinger Pinger, log *slog.Logger) *Handler {
	return &Handler{
		pinger: pinger,
		log:    log,
	}
}

// Live reports whether the HTTP server process is running.
func (h *Handler) Live(w http.ResponseWriter, _ *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]string{
		"status": "ok",
	}, nil)
}

// Ready reports whether required dependencies (PostgreSQL) are reachable.
func (h *Handler) Ready(w http.ResponseWriter, r *http.Request) {
	if h.pinger == nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "Service is temporarily unavailable.", nil)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	if err := h.pinger.PingContext(ctx); err != nil {
		if h.log != nil {
			h.log.Warn("readiness check failed",
				slog.String("request_id", httpx.RequestIDFromContext(r.Context())),
				slog.String("dependency", "postgres"),
				slog.String("error", err.Error()),
			)
		}
		httpx.WriteError(w, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "Service is temporarily unavailable.", nil)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]string{
		"status": "ready",
	}, nil)
}

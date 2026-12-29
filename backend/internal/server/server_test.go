package server

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tabletap/backend/internal/platform/config"
)

type okPinger struct{}

func (okPinger) PingContext(context.Context) error { return nil }

func testConfig() config.Config {
	return config.Config{
		AppEnv:                  config.EnvTest,
		HTTPAddr:                ":0",
		LogLevel:                "info",
		ReadTimeout:             5 * time.Second,
		WriteTimeout:            5 * time.Second,
		IdleTimeout:             30 * time.Second,
		ShutdownTimeout:         5 * time.Second,
		MaxRequestBodyBytes:     1024,
		AllowedOrigins:          []string{"http://localhost:5173"},
		StaffSessionTTL:         time.Hour,
		StaffCookieName:         "tabletap_staff_session",
		CSRFCookieName:          "tabletap_csrf",
		LoginRateLimitPerMin:    10,
		OTPProvider:             "local",
		OTPTTL:                  5 * time.Minute,
		OTPResendCooldown:       30 * time.Second,
		OTPMaxAttempts:          5,
		CustomerSessionTTL:      24 * time.Hour,
		CustomerCookieName:      "tabletap_customer_session",
		CustomerCSRFCookieName:  "tabletap_customer_csrf",
		ActivationKeyTTL:        5 * time.Minute,
		ActivationKeyMaxAttempt: 5,
	}
}

func TestServerRoutesHealthAndNotFound(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	srv := New(testConfig(), log, Dependencies{Pinger: okPinger{}})

	// Liveness
	req := httptest.NewRequest(http.MethodGet, "/health/live", nil)
	rec := httptest.NewRecorder()
	srv.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /health/live, got %d", rec.Code)
	}
	if rec.Header().Get("X-Request-Id") == "" {
		t.Fatalf("expected X-Request-Id header")
	}

	// Readiness
	req2 := httptest.NewRequest(http.MethodGet, "/health/ready", nil)
	rec2 := httptest.NewRecorder()
	srv.Handler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 on /health/ready, got %d", rec2.Code)
	}

	// Unknown route
	req3 := httptest.NewRequest(http.MethodGet, "/api/v1/does-not-exist", nil)
	rec3 := httptest.NewRecorder()
	srv.Handler.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on unknown route, got %d", rec3.Code)
	}
}

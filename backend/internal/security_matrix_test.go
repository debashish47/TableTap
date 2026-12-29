package internal_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/tabletap/backend/internal/identity"
	"github.com/tabletap/backend/internal/menu"
	"github.com/tabletap/backend/internal/order"
	"github.com/tabletap/backend/internal/platform/audit"
	"github.com/tabletap/backend/internal/platform/config"
	"github.com/tabletap/backend/internal/platform/migrate"
	"github.com/tabletap/backend/internal/platform/security"
	"github.com/tabletap/backend/internal/realtime"
	"github.com/tabletap/backend/internal/restaurant"
	"github.com/tabletap/backend/internal/server"
	"github.com/tabletap/backend/internal/staff"
	"github.com/tabletap/backend/internal/table"
	"github.com/tabletap/backend/migrations"
)

func TestHTTPSecurityMatrixAndCrossTenantIDOR(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping HTTP security matrix test")
	}

	ctx := context.Background()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	if _, err := db.ExecContext(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
		t.Fatalf("reset schema: %v", err)
	}
	if _, err := migrate.Up(ctx, db, migrations.FS); err != nil {
		t.Fatalf("migrate up: %v", err)
	}

	log := slog.New(slog.NewJSONHandler(io.Discard, nil))
	hmacSecret := []byte("security-matrix-test-secret-012345")
	cfg := config.Config{
		AppEnv:                  config.EnvTest,
		HTTPAddr:                ":0",
		LogLevel:                "info",
		ReadTimeout:             5 * time.Second,
		WriteTimeout:            5 * time.Second,
		IdleTimeout:             30 * time.Second,
		ShutdownTimeout:         5 * time.Second,
		MaxRequestBodyBytes:     1 << 20,
		AllowedOrigins:          []string{"https://app.example.com"},
		StaffSessionTTL:         time.Hour,
		StaffCookieName:         "tabletap_staff_session",
		CSRFCookieName:          "tabletap_csrf",
		LoginRateLimitPerMin:    30,
		OTPHMACSecret:           hmacSecret,
		OTPProvider:             "local",
		OTPTTL:                  5 * time.Minute,
		OTPResendCooldown:       0,
		OTPMaxAttempts:          5,
		CustomerSessionTTL:      time.Hour,
		CustomerCookieName:      "tabletap_customer_session",
		CustomerCSRFCookieName:  "tabletap_customer_csrf",
		ActivationKeyTTL:        5 * time.Minute,
		ActivationKeyMaxAttempt: 5,
	}

	auditor := audit.NewPostgresRecorder(db, log)
	restRepo := restaurant.NewPostgresRepository(db)
	staffRepo := staff.NewPostgresRepository(db)
	staffSvc := staff.NewService(staffRepo, restRepo, auditor, cfg.StaffSessionTTL)
	staffHandler := staff.NewHandler(staffSvc, staff.HandlerConfig{
		SessionCookieName:    cfg.StaffCookieName,
		CSRFCookieName:       cfg.CSRFCookieName,
		SecureCookies:        false,
		LoginRateLimitPerMin: cfg.LoginRateLimitPerMin,
	})
	otpSender := &testOTPSender{}
	idRepo := identity.NewPostgresRepository(db)
	idSvc := identity.NewService(idRepo, otpSender, auditor, identity.ServiceConfig{
		HMACSecret: hmacSecret, OTPTTL: 5 * time.Minute, MaxAttempts: 5, SessionTTL: time.Hour,
	})
	idHandler := identity.NewHandler(idSvc, identity.HandlerConfig{
		SessionCookieName: cfg.CustomerCookieName, CSRFCookieName: cfg.CustomerCSRFCookieName,
	})
	hub := realtime.NewHub(50)
	rtHandler := realtime.NewHandler(hub, cfg.AllowedOrigins, log)
	tableRepo := table.NewPostgresRepository(db)
	tableSvc := table.NewService(tableRepo, auditor)
	tableHandler := table.NewHandler(tableSvc)
	sessRepo := table.NewPostgresSessionRepository(db)
	sessSvc := table.NewSessionService(sessRepo, auditor, table.SessionServiceConfig{
		HMACSecret: hmacSecret, KeyTTL: 5 * time.Minute, MaxAttempts: 5,
	})
	sessHandler := table.NewSessionHandler(sessSvc, hub)
	menuRepo := menu.NewPostgresRepository(db)
	menuSvc := menu.NewService(menuRepo, auditor)
	menuHandler := menu.NewHandler(menuSvc, func(ctx context.Context, custID string) (string, error) {
		v, err := sessRepo.GetCurrentGuestSession(ctx, custID)
		if err != nil {
			return "", err
		}
		return v.RestaurantID, nil
	})
	orderRepo := order.NewPostgresRepository(db)
	orderSvc := order.NewService(orderRepo, auditor, order.DefaultTaxBPS)
	orderHandler := order.NewHandler(orderSvc, hub)

	srv := server.New(cfg, log, server.Dependencies{
		Pinger:          db,
		StaffService:    staffSvc,
		StaffHandler:    staffHandler,
		IdentityService: idSvc,
		IdentityHandler: idHandler,
		TableHandler:    tableHandler,
		SessionHandler:  sessHandler,
		MenuHandler:     menuHandler,
		OrderHandler:    orderHandler,
		RealtimeHandler: rtHandler,
	})
	ts := httptest.NewServer(srv.Handler)
	defer ts.Close()

	// Seed two restaurants + staff + waiter + kitchen.
	r1, _ := restRepo.Create(ctx, "Rest One", "rest-one", "INR", "Asia/Kolkata")
	r2, _ := restRepo.Create(ctx, "Rest Two", "rest-two", "INR", "Asia/Kolkata")
	pwHash, _ := security.HashPassword("StrongPassword1!")
	_, _ = staffRepo.CreateUser(ctx, r1.ID, "Admin1", "+919000000001", staff.RoleAdmin, pwHash)
	_, _ = staffRepo.CreateUser(ctx, r1.ID, "Waiter1", "+919000000002", staff.RoleWaiter, pwHash)
	_, _ = staffRepo.CreateUser(ctx, r1.ID, "Chef1", "+919000000003", staff.RoleKitchen, pwHash)
	_, _ = staffRepo.CreateUser(ctx, r2.ID, "Admin2", "+919000000001", staff.RoleAdmin, pwHash)

	loginStaff := func(slug, phone string) (*http.Cookie, string) {
		body, _ := json.Marshal(map[string]string{"restaurant_slug": slug, "phone_number": phone, "password": "StrongPassword1!"})
		resp, err := http.Post(ts.URL+"/api/v1/staff/auth/login", "application/json", bytes.NewReader(body))
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("staff login %s/%s failed: err=%v status=%d", slug, phone, err, resp.StatusCode)
		}
		defer resp.Body.Close()
		var sc *http.Cookie
		for _, c := range resp.Cookies() {
			if c.Name == cfg.StaffCookieName {
				sc = c
			}
		}
		var env struct {
			Data struct {
				CSRFToken string `json:"csrf_token"`
			} `json:"data"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&env)
		return sc, env.Data.CSRFToken
	}

	do := func(method, path, body string, cookie *http.Cookie, csrf, origin string, extra map[string]string) *http.Response {
		var r io.Reader
		if body != "" {
			r = strings.NewReader(body)
		}
		req, _ := http.NewRequest(method, ts.URL+path, r)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		if csrf != "" {
			req.Header.Set("X-CSRF-Token", csrf)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		for k, v := range extra {
			req.Header.Set(k, v)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s failed: %v", method, path, err)
		}
		return resp
	}

	// 1. Unauthenticated requests rejected (401) + baseline security headers present.
	for _, ep := range [][2]string{
		{"GET", "/api/v1/staff/auth/me"},
		{"GET", "/api/v1/staff/tables"},
		{"GET", "/api/v1/staff/orders"},
		{"GET", "/api/v1/admin/staff"},
		{"GET", "/api/v1/admin/menu/categories"},
		{"GET", "/api/v1/customers/me"},
		{"GET", "/api/v1/customers/me/orders"},
		{"GET", "/api/v1/table-sessions/current"},
		{"GET", "/api/v1/staff/ws"},
		{"GET", "/api/v1/customer/ws"},
	} {
		resp := do(ep[0], ep[1], "", nil, "", "", nil)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected 401 for unauth %s %s, got %d", ep[0], ep[1], resp.StatusCode)
		}
		if resp.Header.Get("X-Content-Type-Options") != "nosniff" || resp.Header.Get("X-Request-Id") == "" {
			t.Fatalf("missing security headers on %s %s", ep[0], ep[1])
		}
	}

	admin1C, admin1CSRF := loginStaff("rest-one", "+919000000001")
	waiter1C, waiter1CSRF := loginStaff("rest-one", "+919000000002")
	chef1C, chef1CSRF := loginStaff("rest-one", "+919000000003")
	admin2C, admin2CSRF := loginStaff("rest-two", "+919000000001")

	// 2. Missing CSRF rejected (403) on mutation.
	rNoCSRF := do("POST", "/api/v1/staff/tables", `{"table_number":"1"}`, admin1C, "", "", nil)
	_ = rNoCSRF.Body.Close()
	if rNoCSRF.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 missing CSRF, got %d", rNoCSRF.StatusCode)
	}

	// 3. Role matrix: Waiter and Kitchen blocked from admin endpoints (403).
	for _, tc := range []struct {
		name   string
		cookie *http.Cookie
		csrf   string
	}{
		{"waiter", waiter1C, waiter1CSRF},
		{"kitchen", chef1C, chef1CSRF},
	} {
		for _, ep := range [][3]string{
			{"GET", "/api/v1/admin/staff", ""},
			{"POST", "/api/v1/staff/tables", `{"table_number":"9"}`},
			{"GET", "/api/v1/admin/menu/categories", ""},
			{"POST", "/api/v1/admin/menu/categories", `{"name":"Hack","display_order":1}`},
		} {
			resp := do(ep[0], ep[1], ep[2], tc.cookie, tc.csrf, "", nil)
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusForbidden {
				t.Fatalf("expected 403 for %s on %s %s, got %d", tc.name, ep[0], ep[1], resp.StatusCode)
			}
		}
	}

	// 4. Kitchen cannot activate tables (403).
	respT := do("POST", "/api/v1/staff/tables", `{"table_number":"1"}`, admin1C, admin1CSRF, "", nil)
	var tEnv struct {
		Data struct {
			Table struct {
				ID string `json:"id"`
			} `json:"table"`
		} `json:"data"`
	}
	_ = json.NewDecoder(respT.Body).Decode(&tEnv)
	_ = respT.Body.Close()
	table1ID := tEnv.Data.Table.ID

	rChefAct := do("POST", "/api/v1/staff/tables/"+table1ID+"/activate", `{}`, chef1C, chef1CSRF, "", nil)
	_ = rChefAct.Body.Close()
	if rChefAct.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 kitchen activate table, got %d", rChefAct.StatusCode)
	}

	// 5. Cross-restaurant IDOR: Admin2 cannot mutate/regenerate Admin1's table (404).
	rIDOR := do("PATCH", "/api/v1/staff/tables/"+table1ID, `{"display_name":"Hijacked"}`, admin2C, admin2CSRF, "", nil)
	_ = rIDOR.Body.Close()
	if rIDOR.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 cross-tenant table patch, got %d", rIDOR.StatusCode)
	}
	rIDORQR := do("POST", "/api/v1/staff/tables/"+table1ID+"/qr/regenerate", ``, admin2C, admin2CSRF, "", nil)
	_ = rIDORQR.Body.Close()
	if rIDORQR.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 cross-tenant qr regenerate, got %d", rIDORQR.StatusCode)
	}

	// 6. Disallowed WebSocket Origin rejected (403 CSWSH protection).
	rWS := do("GET", "/api/v1/staff/ws", "", admin1C, "", "https://evil.attacker.example", nil)
	_ = rWS.Body.Close()
	if rWS.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 disallowed WS origin, got %d", rWS.StatusCode)
	}

	// 7. Customer order rejects client-supplied price/total/status injection (400).
	regA, err := idSvc.Register(ctx, identity.RegisterInput{Name: "GuestA", PhoneNumber: "+919800000001", DateOfBirth: "1995-05-05"})
	if err != nil {
		t.Fatalf("register guest A: %v", err)
	}
	rVer := do("POST", "/api/v1/auth/verify-otp", `{"verification_id":"`+regA.VerificationID+`","otp":"`+otpSender.lastCode()+`"}`, nil, "", "", nil)
	var custCookie *http.Cookie
	for _, c := range rVer.Cookies() {
		if c.Name == cfg.CustomerCookieName {
			custCookie = c
		}
	}
	var cEnv struct {
		Data struct {
			CSRFToken string `json:"csrf_token"`
		} `json:"data"`
	}
	_ = json.NewDecoder(rVer.Body).Decode(&cEnv)
	_ = rVer.Body.Close()

	rSpoof := do("POST", "/api/v1/orders", `{"table_session_id":"00000000-0000-0000-0000-000000000001","total_minor":1,"items":[{"menu_item_id":"00000000-0000-0000-0000-000000000002","quantity":1}]}`, custCookie, cEnv.Data.CSRFToken, "", map[string]string{"Idempotency-Key": "spoof-attempt-0001"})
	_ = rSpoof.Body.Close()
	if rSpoof.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 rejecting spoofed total_minor, got %d", rSpoof.StatusCode)
	}

	// 8. Customer cookie cannot access staff routes (401).
	rCustStaff := do("GET", "/api/v1/staff/orders", "", custCookie, "", "", nil)
	_ = rCustStaff.Body.Close()
	if rCustStaff.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 customer calling staff endpoint, got %d", rCustStaff.StatusCode)
	}

	// 9. Public invalid QR returns 404.
	rBadQR := do("GET", "/api/v1/public/qr/nonexistent-qr-token-123456", "", nil, "", "", nil)
	_ = rBadQR.Body.Close()
	if rBadQR.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 invalid QR, got %d", rBadQR.StatusCode)
	}
}

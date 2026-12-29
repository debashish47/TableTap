package staff

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tabletap/backend/internal/platform/audit"
	"github.com/tabletap/backend/internal/platform/security"
	"github.com/tabletap/backend/internal/restaurant"
)

type memRestaurantRepo struct {
	bySlug map[string]restaurant.Restaurant
}

func (m *memRestaurantRepo) GetBySlug(_ context.Context, slug string) (restaurant.Restaurant, error) {
	r, ok := m.bySlug[slug]
	if !ok {
		return restaurant.Restaurant{}, restaurant.ErrNotFound
	}
	return r, nil
}
func (m *memRestaurantRepo) GetByID(_ context.Context, id string) (restaurant.Restaurant, error) {
	for _, r := range m.bySlug {
		if r.ID == id {
			return r, nil
		}
	}
	return restaurant.Restaurant{}, restaurant.ErrNotFound
}
func (m *memRestaurantRepo) Create(_ context.Context, name, slug, currency, timezone string) (restaurant.Restaurant, error) {
	return restaurant.Restaurant{Name: name, Slug: slug, Currency: currency, Timezone: timezone, IsActive: true}, nil
}

type memStaffRepo struct {
	users    map[string]User
	sessions map[string]Session
	seq      int
}

func newMemStaffRepo() *memStaffRepo {
	return &memStaffRepo{
		users:    make(map[string]User),
		sessions: make(map[string]Session),
	}
}

func (m *memStaffRepo) GetUserByRestaurantAndPhone(_ context.Context, restaurantID, phoneE164 string) (User, error) {
	for _, u := range m.users {
		if u.RestaurantID == restaurantID && u.PhoneE164 == phoneE164 {
			return u, nil
		}
	}
	return User{}, ErrNotFound
}

func (m *memStaffRepo) CreateUser(_ context.Context, restaurantID, name, phoneE164 string, role Role, passwordHash string) (User, error) {
	for _, u := range m.users {
		if u.RestaurantID == restaurantID && u.PhoneE164 == phoneE164 {
			return User{}, ErrConflict
		}
	}
	m.seq++
	id := "staff-" + string(rune('0'+m.seq))
	u := User{
		ID:           id,
		RestaurantID: restaurantID,
		Name:         name,
		PhoneE164:    phoneE164,
		Role:         role,
		PasswordHash: passwordHash,
		IsActive:     true,
		CreatedAt:    time.Now(),
	}
	m.users[id] = u
	return u, nil
}

func (m *memStaffRepo) ListUsersByRestaurant(_ context.Context, restaurantID string) ([]User, error) {
	out := make([]User, 0)
	for _, u := range m.users {
		if u.RestaurantID == restaurantID {
			out = append(out, u)
		}
	}
	return out, nil
}

func (m *memStaffRepo) CreateSession(_ context.Context, userID, restaurantID string, tokenHash, csrfTokenHash []byte, expiresAt time.Time) (Session, error) {
	m.seq++
	id := "sess-" + string(rune('0'+m.seq))
	s := Session{
		ID:            id,
		StaffUserID:   userID,
		RestaurantID:  restaurantID,
		TokenHash:     tokenHash,
		CSRFTokenHash: csrfTokenHash,
		ExpiresAt:     expiresAt,
	}
	m.sessions[id] = s
	return s, nil
}

func (m *memStaffRepo) GetActivePrincipalByTokenHash(_ context.Context, tokenHash []byte, now time.Time) (Principal, error) {
	for _, s := range m.sessions {
		if security.ConstantTimeEqualHash(s.TokenHash, tokenHash) && s.RevokedAt == nil && now.Before(s.ExpiresAt) {
			u := m.users[s.StaffUserID]
			if !u.IsActive {
				return Principal{}, ErrUnauthenticated
			}
			return Principal{
				SessionID:      s.ID,
				StaffUserID:    u.ID,
				RestaurantID:   s.RestaurantID,
				RestaurantSlug: "bistro",
				Name:           u.Name,
				Role:           u.Role,
				CSRFTokenHash:  s.CSRFTokenHash,
			}, nil
		}
	}
	return Principal{}, ErrUnauthenticated
}

func (m *memStaffRepo) RevokeSession(_ context.Context, sessionID, restaurantID string, now time.Time) error {
	s, ok := m.sessions[sessionID]
	if ok && s.RestaurantID == restaurantID {
		s.RevokedAt = &now
		m.sessions[sessionID] = s
	}
	return nil
}

type memAudit struct {
	events []audit.Event
}

func (a *memAudit) Record(_ context.Context, event audit.Event) {
	a.events = append(a.events, event)
}

func setupTestEnv(t *testing.T) (*Handler, *memStaffRepo, *memAudit) {
	t.Helper()
	restRepo := &memRestaurantRepo{
		bySlug: map[string]restaurant.Restaurant{
			"bistro": {ID: "rest-1", Name: "Bistro", Slug: "bistro", IsActive: true},
			"other":  {ID: "rest-2", Name: "Other", Slug: "other", IsActive: true},
		},
	}
	staffRepo := newMemStaffRepo()
	adminHash, err := security.HashPassword("AdminSecretPass1!")
	if err != nil {
		t.Fatalf("hash admin password: %v", err)
	}
	waiterHash, err := security.HashPassword("WaiterSecretPass1!")
	if err != nil {
		t.Fatalf("hash waiter password: %v", err)
	}
	staffRepo.users["u-admin"] = User{ID: "u-admin", RestaurantID: "rest-1", Name: "Ada", PhoneE164: "+919999900001", Role: RoleAdmin, PasswordHash: adminHash, IsActive: true}
	staffRepo.users["u-waiter"] = User{ID: "u-waiter", RestaurantID: "rest-1", Name: "Ben", PhoneE164: "+919999900002", Role: RoleWaiter, PasswordHash: waiterHash, IsActive: true}
	staffRepo.users["u-other"] = User{ID: "u-other", RestaurantID: "rest-2", Name: "Eve", PhoneE164: "+919999900003", Role: RoleAdmin, PasswordHash: adminHash, IsActive: true}

	auditor := &memAudit{}
	svc := NewService(staffRepo, restRepo, auditor, time.Hour)
	handler := NewHandler(svc, HandlerConfig{
		SessionCookieName:    "tabletap_staff_session",
		CSRFCookieName:       "tabletap_csrf",
		SecureCookies:        false,
		LoginRateLimitPerMin: 5,
	})
	return handler, staffRepo, auditor
}

func doLogin(t *testing.T, h *Handler, slug, phone, password string) (*httptest.ResponseRecorder, *http.Cookie, string) {
	t.Helper()
	body, _ := json.Marshal(map[string]string{
		"restaurant_slug": slug,
		"phone_number":    phone,
		"password":        password,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/staff/auth/login", bytes.NewReader(body))
	req.RemoteAddr = "127.0.0.1:12345"
	rec := httptest.NewRecorder()
	h.Login(rec, req)

	var sessCookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == "tabletap_staff_session" {
			sessCookie = c
		}
	}
	var env struct {
		Data struct {
			CSRFToken string `json:"csrf_token"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	return rec, sessCookie, env.Data.CSRFToken
}

func TestLoginSuccessAndLogoutRevokesSession(t *testing.T) {
	h, _, auditor := setupTestEnv(t)
	rec, sessCookie, csrfToken := doLogin(t, h, "bistro", "+919999900001", "AdminSecretPass1!")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 login, got %d: %s", rec.Code, rec.Body.String())
	}
	if sessCookie == nil || !sessCookie.HttpOnly || sessCookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("expected HttpOnly SameSite=Lax session cookie")
	}
	if csrfToken == "" {
		t.Fatalf("expected csrf_token in login response")
	}
	if strings.Contains(rec.Body.String(), "AdminSecretPass1!") {
		t.Fatalf("password leaked in login response")
	}

	// Logout requires CSRF header.
	logoutChain := RequireAuth(h.svc, "tabletap_staff_session")(RequireCSRF(http.HandlerFunc(h.Logout)))

	reqNoCSRF := httptest.NewRequest(http.MethodPost, "/api/v1/staff/auth/logout", nil)
	reqNoCSRF.AddCookie(sessCookie)
	recNoCSRF := httptest.NewRecorder()
	logoutChain.ServeHTTP(recNoCSRF, reqNoCSRF)
	if recNoCSRF.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without CSRF token, got %d", recNoCSRF.Code)
	}

	reqOK := httptest.NewRequest(http.MethodPost, "/api/v1/staff/auth/logout", nil)
	reqOK.AddCookie(sessCookie)
	reqOK.Header.Set(CSRFHeaderName, csrfToken)
	recOK := httptest.NewRecorder()
	logoutChain.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("expected 200 logout, got %d", recOK.Code)
	}

	// Reusing the revoked cookie must fail.
	meChain := RequireAuth(h.svc, "tabletap_staff_session")(http.HandlerFunc(h.Me))
	reqMe := httptest.NewRequest(http.MethodGet, "/api/v1/staff/auth/me", nil)
	reqMe.AddCookie(sessCookie)
	recMe := httptest.NewRecorder()
	meChain.ServeHTTP(recMe, reqMe)
	if recMe.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after logout, got %d", recMe.Code)
	}

	if len(auditor.events) < 2 {
		t.Fatalf("expected audit events for login and logout")
	}
}

func TestLoginFailuresAreGenericAndRateLimited(t *testing.T) {
	h, _, _ := setupTestEnv(t)

	rec1, _, _ := doLogin(t, h, "bistro", "+919999900001", "WrongPassword123")
	rec2, _, _ := doLogin(t, h, "unknown-rest", "+919999900001", "WrongPassword123")
	if rec1.Code != http.StatusUnauthorized || rec2.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for invalid logins, got %d and %d", rec1.Code, rec2.Code)
	}
	if rec1.Body.String() != rec2.Body.String() {
		t.Fatalf("expected identical generic error response, got %s vs %s", rec1.Body.String(), rec2.Body.String())
	}

	for i := 0; i < 4; i++ {
		_, _, _ = doLogin(t, h, "bistro", "+919999900001", "WrongPassword123")
	}
	recLimited, _, _ := doLogin(t, h, "bistro", "+919999900001", "WrongPassword123")
	if recLimited.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 rate limit, got %d", recLimited.Code)
	}
}

func TestAdminStaffRBACAndTenantIsolation(t *testing.T) {
	h, _, _ := setupTestEnv(t)

	// Waiter cannot list staff.
	_, waiterCookie, _ := doLogin(t, h, "bistro", "+919999900002", "WaiterSecretPass1!")
	listChain := RequireAuth(h.svc, "tabletap_staff_session")(RequireRoles(RoleAdmin)(http.HandlerFunc(h.ListStaff)))

	reqWaiter := httptest.NewRequest(http.MethodGet, "/api/v1/admin/staff", nil)
	reqWaiter.AddCookie(waiterCookie)
	recWaiter := httptest.NewRecorder()
	listChain.ServeHTTP(recWaiter, reqWaiter)
	if recWaiter.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for waiter on admin endpoint, got %d", recWaiter.Code)
	}

	// Admin sees ONLY their own restaurant's staff, never rest-2.
	_, adminCookie, adminCSRF := doLogin(t, h, "bistro", "+919999900001", "AdminSecretPass1!")
	reqAdmin := httptest.NewRequest(http.MethodGet, "/api/v1/admin/staff", nil)
	reqAdmin.AddCookie(adminCookie)
	recAdmin := httptest.NewRecorder()
	listChain.ServeHTTP(recAdmin, reqAdmin)
	if recAdmin.Code != http.StatusOK {
		t.Fatalf("expected 200 for admin list, got %d", recAdmin.Code)
	}
	if strings.Contains(recAdmin.Body.String(), "Eve") || strings.Contains(recAdmin.Body.String(), "rest-2") {
		t.Fatalf("cross-tenant staff leaked: %s", recAdmin.Body.String())
	}
	if strings.Contains(recAdmin.Body.String(), "+919999900001") {
		t.Fatalf("full phone number leaked instead of masked phone: %s", recAdmin.Body.String())
	}

	// CreateStaff succeeds with CSRF and rejects unknown restaurant_id injection.
	createChain := RequireAuth(h.svc, "tabletap_staff_session")(RequireCSRF(RequireRoles(RoleAdmin)(http.HandlerFunc(h.CreateStaff))))
	badBody := `{"name":"Mallory","phone_number":"+919999900099","role":"WAITER","password":"StrongPassword1!","restaurant_id":"rest-2"}`
	reqInject := httptest.NewRequest(http.MethodPost, "/api/v1/admin/staff", strings.NewReader(badBody))
	reqInject.AddCookie(adminCookie)
	reqInject.Header.Set(CSRFHeaderName, adminCSRF)
	recInject := httptest.NewRecorder()
	createChain.ServeHTTP(recInject, reqInject)
	if recInject.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 rejecting unknown restaurant_id field, got %d", recInject.Code)
	}

	goodBody := `{"name":"Clara","phone_number":"+91 99999-00088","role":"KITCHEN","password":"StrongPassword1!"}`
	reqCreate := httptest.NewRequest(http.MethodPost, "/api/v1/admin/staff", strings.NewReader(goodBody))
	reqCreate.AddCookie(adminCookie)
	reqCreate.Header.Set(CSRFHeaderName, adminCSRF)
	recCreate := httptest.NewRecorder()
	createChain.ServeHTTP(recCreate, reqCreate)
	if recCreate.Code != http.StatusCreated {
		t.Fatalf("expected 201 create staff, got %d: %s", recCreate.Code, recCreate.Body.String())
	}
	if !strings.Contains(recCreate.Body.String(), `"restaurant_id":"rest-1"`) {
		t.Fatalf("expected created staff scoped to rest-1, got %s", recCreate.Body.String())
	}
}

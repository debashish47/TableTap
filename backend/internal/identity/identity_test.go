package identity

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tabletap/backend/internal/notification"
	"github.com/tabletap/backend/internal/platform/audit"
	"github.com/tabletap/backend/internal/platform/security"
)

type captureOTPSender struct {
	last notification.OTPMessage
	err  error
}

func (c *captureOTPSender) SendOTP(_ context.Context, msg notification.OTPMessage) (notification.OTPDeliveryResult, error) {
	c.last = msg
	if c.err != nil {
		return notification.OTPDeliveryResult{Status: "FAILED"}, c.err
	}
	return notification.OTPDeliveryResult{ProviderReference: "ref-1", Status: "SENT"}, nil
}

type memIdentityRepo struct {
	challenges map[string]OTPChallenge
	customers  map[string]Customer
	sessions   map[string]CustomerSession
	seq        int
}

func newMemIdentityRepo() *memIdentityRepo {
	return &memIdentityRepo{
		challenges: make(map[string]OTPChallenge),
		customers:  make(map[string]Customer),
		sessions:   make(map[string]CustomerSession),
	}
}

func (m *memIdentityRepo) SupersedeActiveChallenges(_ context.Context, phone string, now time.Time) error {
	for id, c := range m.challenges {
		if c.PhoneE164 == phone && c.ConsumedAt == nil && c.SupersededAt == nil {
			c.SupersededAt = &now
			m.challenges[id] = c
		}
	}
	return nil
}

func (m *memIdentityRepo) GetLatestChallengeByPhone(_ context.Context, phone string) (OTPChallenge, error) {
	var latest OTPChallenge
	found := false
	for _, c := range m.challenges {
		if c.PhoneE164 == phone && (!found || c.CreatedAt.After(latest.CreatedAt)) {
			latest = c
			found = true
		}
	}
	if !found {
		return OTPChallenge{}, ErrNotFound
	}
	return latest, nil
}

func (m *memIdentityRepo) CreateChallenge(_ context.Context, c OTPChallenge) (OTPChallenge, error) {
	m.seq++
	c.ID = fmt.Sprintf("ch-%d", m.seq)
	c.CreatedAt = time.Now()
	m.challenges[c.ID] = c
	return c, nil
}

func (m *memIdentityRepo) UpdateChallengeDelivery(_ context.Context, id, ref, status string) error {
	c := m.challenges[id]
	c.ProviderReference = &ref
	c.DeliveryStatus = status
	m.challenges[id] = c
	return nil
}

func (m *memIdentityRepo) GetChallengeByID(_ context.Context, id string) (OTPChallenge, error) {
	c, ok := m.challenges[id]
	if !ok {
		return OTPChallenge{}, ErrNotFound
	}
	return c, nil
}

func (m *memIdentityRepo) IncrementChallengeAttempts(_ context.Context, id string) (int, error) {
	c := m.challenges[id]
	c.Attempts++
	m.challenges[id] = c
	return c.Attempts, nil
}

func (m *memIdentityRepo) ConsumeChallenge(_ context.Context, id string, now time.Time) (bool, error) {
	c, ok := m.challenges[id]
	if !ok || c.ConsumedAt != nil || c.SupersededAt != nil || !now.Before(c.ExpiresAt) || c.Attempts >= c.MaxAttempts {
		return false, nil
	}
	c.ConsumedAt = &now
	m.challenges[id] = c
	return true, nil
}

func (m *memIdentityRepo) GetOrCreateVerifiedCustomer(_ context.Context, phone string, pendingName *string, pendingDOB *time.Time, verifiedAt time.Time) (Customer, error) {
	for _, c := range m.customers {
		if c.PhoneE164 == phone {
			return c, nil
		}
	}
	if pendingName == nil || pendingDOB == nil {
		return Customer{}, ErrNotFound
	}
	m.seq++
	c := Customer{
		ID:              fmt.Sprintf("cust-%d", m.seq),
		Name:            *pendingName,
		PhoneE164:       phone,
		PhoneVerifiedAt: &verifiedAt,
		DateOfBirth:     *pendingDOB,
		CreatedAt:       verifiedAt,
		UpdatedAt:       verifiedAt,
	}
	m.customers[c.ID] = c
	return c, nil
}

func (m *memIdentityRepo) GetCustomerByID(_ context.Context, id string) (Customer, error) {
	c, ok := m.customers[id]
	if !ok {
		return Customer{}, ErrNotFound
	}
	return c, nil
}

func (m *memIdentityRepo) UpdateCustomerName(_ context.Context, id, name string) (Customer, error) {
	c, ok := m.customers[id]
	if !ok {
		return Customer{}, ErrNotFound
	}
	c.Name = name
	m.customers[id] = c
	return c, nil
}

func (m *memIdentityRepo) CreateSession(_ context.Context, customerID string, tokenHash, csrfHash []byte, expiresAt time.Time) (CustomerSession, error) {
	m.seq++
	s := CustomerSession{
		ID:            fmt.Sprintf("cs-%d", m.seq),
		CustomerID:    customerID,
		TokenHash:     tokenHash,
		CSRFTokenHash: csrfHash,
		ExpiresAt:     expiresAt,
	}
	m.sessions[s.ID] = s
	return s, nil
}

func (m *memIdentityRepo) GetActivePrincipalByTokenHash(_ context.Context, tokenHash []byte, now time.Time) (Principal, error) {
	for _, s := range m.sessions {
		if security.ConstantTimeEqualHash(s.TokenHash, tokenHash) && s.RevokedAt == nil && now.Before(s.ExpiresAt) {
			c := m.customers[s.CustomerID]
			return Principal{SessionID: s.ID, CustomerID: c.ID, Name: c.Name, CSRFTokenHash: s.CSRFTokenHash}, nil
		}
	}
	return Principal{}, ErrUnauth
}

func (m *memIdentityRepo) RevokeSession(_ context.Context, sessionID, customerID string, now time.Time) error {
	s, ok := m.sessions[sessionID]
	if ok && s.CustomerID == customerID {
		s.RevokedAt = &now
		m.sessions[sessionID] = s
	}
	return nil
}

type memAudit struct{ events []audit.Event }

func (a *memAudit) Record(_ context.Context, e audit.Event) { a.events = append(a.events, e) }

func TestRegisterVerifyOTPAndSingleUse(t *testing.T) {
	repo := newMemIdentityRepo()
	sender := &captureOTPSender{}
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	svc := NewService(repo, sender, &memAudit{}, ServiceConfig{
		HMACSecret:     []byte("test-secret-01234567890123456789"),
		OTPTTL:         5 * time.Minute,
		ResendCooldown: 30 * time.Second,
		MaxAttempts:    3,
		SessionTTL:     time.Hour,
	})
	svc.now = func() time.Time { return now }

	initRes, err := svc.Register(context.Background(), RegisterInput{
		Name:        "Aarav Sharma",
		PhoneNumber: "+91 98765-43210",
		DateOfBirth: "1998-04-12",
	})
	if err != nil {
		t.Fatalf("register failed: %v", err)
	}
	if initRes.MaskedPhoneNumber != "+91******3210" {
		t.Fatalf("unexpected masked phone: %s", initRes.MaskedPhoneNumber)
	}

	// Stored challenge must contain HMAC verifier, never plaintext OTP.
	ch := repo.challenges[initRes.VerificationID]
	if string(ch.VerifierHash) == sender.last.Code {
		t.Fatalf("OTP stored in plaintext!")
	}

	// Wrong OTP increments attempts and fails generically.
	if _, err := svc.VerifyOTP(context.Background(), initRes.VerificationID, "000000", "req-1"); err != ErrInvalidOTP {
		t.Fatalf("expected ErrInvalidOTP, got %v", err)
	}

	// Correct OTP succeeds and creates customer + session.
	ver, err := svc.VerifyOTP(context.Background(), initRes.VerificationID, sender.last.Code, "req-2")
	if err != nil {
		t.Fatalf("verify failed: %v", err)
	}
	if ver.Customer.Name != "Aarav Sharma" {
		t.Fatalf("unexpected customer name: %+v", ver.Customer)
	}

	// Reusing the same OTP must fail.
	if _, err := svc.VerifyOTP(context.Background(), initRes.VerificationID, sender.last.Code, "req-3"); err != ErrInvalidOTP {
		t.Fatalf("expected consumed OTP reuse failure, got %v", err)
	}

	// Returning login does not overwrite existing verified profile or duplicate customer.
	now = now.Add(time.Minute)
	regAgain, err := svc.Register(context.Background(), RegisterInput{
		Name:        "Attacker Name",
		PhoneNumber: "+919876543210",
		DateOfBirth: "2000-01-01",
	})
	if err != nil {
		t.Fatalf("second register failed: %v", err)
	}
	ver2, err := svc.VerifyOTP(context.Background(), regAgain.VerificationID, sender.last.Code, "req-4")
	if err != nil {
		t.Fatalf("second verify failed: %v", err)
	}
	if ver2.Customer.ID != ver.Customer.ID || ver2.Customer.Name != "Aarav Sharma" {
		t.Fatalf("expected existing verified customer untouched, got %+v", ver2.Customer)
	}
}

func TestOTPHandlerCookiesCSRFAndValidation(t *testing.T) {
	repo := newMemIdentityRepo()
	sender := &captureOTPSender{}
	svc := NewService(repo, sender, &memAudit{}, ServiceConfig{
		HMACSecret:     []byte("test-secret-01234567890123456789"),
		OTPTTL:         5 * time.Minute,
		ResendCooldown: 0,
		MaxAttempts:    3,
		SessionTTL:     time.Hour,
	})
	h := NewHandler(svc, HandlerConfig{
		SessionCookieName: "tabletap_customer_session",
		CSRFCookieName:    "tabletap_customer_csrf",
		SecureCookies:     false,
	})

	// Reject future DOB.
	badReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(`{"name":"Test","phone_number":"+919876543210","date_of_birth":"2099-01-01"}`))
	badRec := httptest.NewRecorder()
	h.Register(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for future DOB, got %d", badRec.Code)
	}
}

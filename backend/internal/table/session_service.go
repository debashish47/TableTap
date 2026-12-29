package table

import (
	"context"
	"strings"
	"time"

	"github.com/tabletap/backend/internal/identity"
	"github.com/tabletap/backend/internal/platform/audit"
	"github.com/tabletap/backend/internal/platform/security"
	"github.com/tabletap/backend/internal/staff"
)

// SessionServiceConfig configures activation key lifetimes and lockout thresholds.
type SessionServiceConfig struct {
	HMACSecret  []byte
	KeyTTL      time.Duration
	MaxAttempts int
}

// SessionService manages waiter-controlled table sessions and atomic single-use activation keys.
type SessionService struct {
	repo  SessionRepository
	audit audit.Recorder
	cfg   SessionServiceConfig
	now   func() time.Time
}

// NewSessionService constructs a SessionService.
func NewSessionService(repo SessionRepository, auditor audit.Recorder, cfg SessionServiceConfig) *SessionService {
	return &SessionService{
		repo:  repo,
		audit: auditor,
		cfg:   cfg,
		now:   time.Now,
	}
}

// ActivateTable creates or reuses an active table session and mints a short-lived single-use activation key.
func (s *SessionService) ActivateTable(ctx context.Context, principal staff.Principal, tableID string, ttlSeconds int, requestID string) (StaffActivateResult, error) {
	if principal.Role != staff.RoleWaiter && principal.Role != staff.RoleAdmin {
		return StaffActivateResult{}, ErrForbidden
	}

	ttl := s.cfg.KeyTTL
	if ttlSeconds > 0 {
		if ttlSeconds < 60 || ttlSeconds > 900 {
			return StaffActivateResult{}, ErrValidation
		}
		ttl = time.Duration(ttlSeconds) * time.Second
	}

	sessCtx, err := s.repo.GetOrCreateActiveSession(ctx, principal.RestaurantID, tableID, principal.StaffUserID)
	if err != nil {
		return StaffActivateResult{}, err
	}

	rawKey, err := security.GenerateNumericCode(6)
	if err != nil {
		return StaffActivateResult{}, err
	}
	keyHash := ComputeActivationKeyVerifier(s.cfg.HMACSecret, sessCtx.RestaurantID, sessCtx.TableID, sessCtx.SessionID, rawKey)
	expiresAt := s.now().Add(ttl)

	if err := s.repo.CreateActivationKey(ctx, sessCtx.SessionID, keyHash, expiresAt, s.cfg.MaxAttempts, principal.StaffUserID); err != nil {
		return StaffActivateResult{}, err
	}

	s.recordStaffAudit(ctx, principal, "table_session.key_issued", sessCtx.SessionID, requestID, audit.OutcomeSuccess, map[string]any{
		"table_id": sessCtx.TableID,
	})

	return StaffActivateResult{
		TableSessionID: sessCtx.SessionID,
		ActivationKey:  rawKey,
		ExpiresAt:      expiresAt,
	}, nil
}

// JoinTable atomically validates and consumes an activation key bound to the scanned QR token.
func (s *SessionService) JoinTable(ctx context.Context, customer identity.Principal, rawQRToken, rawKey, requestID string) (GuestSessionView, error) {
	qr := strings.TrimSpace(rawQRToken)
	key := strings.TrimSpace(rawKey)
	if len(qr) < 16 || len(qr) > 128 || len(key) != 6 || !isDigits(key) {
		return GuestSessionView{}, ErrInvalidActivationKey
	}

	qrHash := security.HashToken(qr)
	view, err := s.repo.ConsumeKeyAndJoin(ctx, qrHash, customer.CustomerID, s.now(), func(rec ActiveKeyRecord) bool {
		expected := ComputeActivationKeyVerifier(s.cfg.HMACSecret, rec.RestaurantID, rec.TableID, rec.TableSessionID, key)
		return security.ConstantTimeEqualHash(expected, rec.KeyHash)
	})
	if err != nil {
		s.recordCustomerAudit(ctx, customer.CustomerID, "table_session.join_failed", nil, requestID, audit.OutcomeFailure)
		return GuestSessionView{}, err
	}

	s.recordCustomerAudit(ctx, customer.CustomerID, "table_session.joined", &view.TableSessionID, requestID, audit.OutcomeSuccess)
	return view, nil
}

// GetCurrentSession returns the guest's current active table membership, if any.
func (s *SessionService) GetCurrentSession(ctx context.Context, customer identity.Principal) (GuestSessionView, error) {
	return s.repo.GetCurrentGuestSession(ctx, customer.CustomerID)
}

// CloseSession closes an active table session and revokes all memberships and unconsumed keys.
func (s *SessionService) CloseSession(ctx context.Context, principal staff.Principal, sessionID, requestID string) error {
	if principal.Role != staff.RoleWaiter && principal.Role != staff.RoleAdmin {
		return ErrForbidden
	}
	if err := s.repo.CloseSession(ctx, principal.RestaurantID, sessionID, principal.StaffUserID, s.now()); err != nil {
		return err
	}
	s.recordStaffAudit(ctx, principal, "table_session.closed", sessionID, requestID, audit.OutcomeSuccess, nil)
	return nil
}

func (s *SessionService) recordStaffAudit(ctx context.Context, p staff.Principal, action, targetID, requestID, outcome string, meta map[string]any) {
	if s.audit == nil {
		return
	}
	t := "table_session"
	s.audit.Record(ctx, audit.Event{
		RestaurantID: &p.RestaurantID,
		ActorType:    audit.ActorStaff,
		ActorID:      &p.StaffUserID,
		Action:       action,
		TargetType:   &t,
		TargetID:     &targetID,
		RequestID:    requestID,
		Outcome:      outcome,
		Metadata:     meta,
	})
}

func (s *SessionService) recordCustomerAudit(ctx context.Context, customerID, action string, targetID *string, requestID, outcome string) {
	if s.audit == nil {
		return
	}
	var t *string
	if targetID != nil {
		tt := "table_session"
		t = &tt
	}
	s.audit.Record(ctx, audit.Event{
		ActorType:  audit.ActorCustomer,
		ActorID:    &customerID,
		Action:     action,
		TargetType: t,
		TargetID:   targetID,
		RequestID:  requestID,
		Outcome:    outcome,
	})
}

func isDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

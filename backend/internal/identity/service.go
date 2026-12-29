package identity

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/tabletap/backend/internal/notification"
	"github.com/tabletap/backend/internal/platform/audit"
	"github.com/tabletap/backend/internal/platform/security"
)

const otpVerifierDomain = "tabletap:otp:v1"

// ServiceConfig groups tunable OTP and customer session parameters.
type ServiceConfig struct {
	HMACSecret     []byte
	OTPTTL         time.Duration
	ResendCooldown time.Duration
	MaxAttempts    int
	SessionTTL     time.Duration
}

// Service handles customer registration, OTP lifecycle, and customer sessions.
type Service struct {
	repo   Repository
	sender notification.OTPSender
	audit  audit.Recorder
	cfg    ServiceConfig
	now    func() time.Time
}

// NewService constructs an identity Service.
func NewService(repo Repository, sender notification.OTPSender, auditor audit.Recorder, cfg ServiceConfig) *Service {
	return &Service{
		repo:   repo,
		sender: sender,
		audit:  auditor,
		cfg:    cfg,
		now:    time.Now,
	}
}

// OTPInitiatedResult returns generic verification metadata without exposing OTP secrets or account existence.
type OTPInitiatedResult struct {
	VerificationID    string    `json:"verification_id"`
	MaskedPhoneNumber string    `json:"masked_phone_number"`
	OTPExpiresAt      time.Time `json:"otp_expires_at"`
	ResendAvailableAt time.Time `json:"resend_available_at"`
}

// RegisterInput captures first-time registration details before OTP verification.
type RegisterInput struct {
	Name        string
	PhoneNumber string
	DateOfBirth string
	RequestID   string
}

// Register validates registration fields and initiates an OTP challenge without overwriting verified profiles.
func (s *Service) Register(ctx context.Context, in RegisterInput) (OTPInitiatedResult, error) {
	name, err := sanitizeCustomerName(in.Name)
	if err != nil {
		return OTPInitiatedResult{}, fmt.Errorf("%w: %s", ErrValidation, err.Error())
	}
	phone, err := security.NormalizeE164(in.PhoneNumber)
	if err != nil {
		return OTPInitiatedResult{}, fmt.Errorf("%w: %s", ErrValidation, err.Error())
	}
	dob, err := parseDOB(in.DateOfBirth, s.now())
	if err != nil {
		return OTPInitiatedResult{}, fmt.Errorf("%w: %s", ErrValidation, err.Error())
	}

	return s.initiateOTP(ctx, phone, PurposeRegister, &name, &dob, in.RequestID)
}

// SendLoginOTP initiates an OTP challenge for returning customer login or resend.
func (s *Service) SendLoginOTP(ctx context.Context, rawPhone, requestID string) (OTPInitiatedResult, error) {
	phone, err := security.NormalizeE164(rawPhone)
	if err != nil {
		return OTPInitiatedResult{}, fmt.Errorf("%w: %s", ErrValidation, err.Error())
	}
	return s.initiateOTP(ctx, phone, PurposeLogin, nil, nil, requestID)
}

func (s *Service) initiateOTP(ctx context.Context, phone, purpose string, pendingName *string, pendingDOB *time.Time, requestID string) (OTPInitiatedResult, error) {
	now := s.now()

	if latest, err := s.repo.GetLatestChallengeByPhone(ctx, phone); err == nil {
		if s.cfg.ResendCooldown > 0 && now.Before(latest.CreatedAt.Add(s.cfg.ResendCooldown)) {
			return OTPInitiatedResult{}, ErrRateLimited
		}
	}

	if err := s.repo.SupersedeActiveChallenges(ctx, phone, now); err != nil {
		return OTPInitiatedResult{}, err
	}

	code, err := security.GenerateNumericCode(6)
	if err != nil {
		return OTPInitiatedResult{}, err
	}
	verifier := security.ComputeKeyedVerifier(s.cfg.HMACSecret, otpVerifierDomain, code)
	expiresAt := now.Add(s.cfg.OTPTTL)

	challenge, err := s.repo.CreateChallenge(ctx, OTPChallenge{
		PhoneE164:      phone,
		Purpose:        purpose,
		VerifierHash:   verifier,
		ExpiresAt:      expiresAt,
		MaxAttempts:    s.cfg.MaxAttempts,
		PendingName:    pendingName,
		PendingDOB:     pendingDOB,
		DeliveryStatus: "PENDING",
	})
	if err != nil {
		return OTPInitiatedResult{}, err
	}

	delivery, err := s.sender.SendOTP(ctx, notification.OTPMessage{
		ChallengeID: challenge.ID,
		PhoneE164:   phone,
		Code:        code,
		Purpose:     purpose,
	})
	if err != nil {
		_ = s.repo.UpdateChallengeDelivery(ctx, challenge.ID, delivery.ProviderReference, "FAILED")
		s.recordAudit(ctx, nil, "customer.otp_send", &challenge.ID, requestID, audit.OutcomeFailure, map[string]any{"purpose": purpose})
		return OTPInitiatedResult{}, ErrOTPDelivery
	}

	_ = s.repo.UpdateChallengeDelivery(ctx, challenge.ID, delivery.ProviderReference, delivery.Status)
	s.recordAudit(ctx, nil, "customer.otp_send", &challenge.ID, requestID, audit.OutcomeSuccess, map[string]any{"purpose": purpose})

	return OTPInitiatedResult{
		VerificationID:    challenge.ID,
		MaskedPhoneNumber: MaskPhone(phone),
		OTPExpiresAt:      expiresAt,
		ResendAvailableAt: now.Add(s.cfg.ResendCooldown),
	}, nil
}

// VerifyResult returns the authenticated customer profile and newly minted session/CSRF tokens.
type VerifyResult struct {
	Customer     CustomerProfile
	Principal    Principal
	SessionToken string
	CSRFToken    string
	ExpiresAt    time.Time
}

// VerifyOTP verifies an OTP challenge atomically and issues a revocable customer session.
func (s *Service) VerifyOTP(ctx context.Context, verificationID, rawOTP, requestID string) (VerifyResult, error) {
	otp := strings.TrimSpace(rawOTP)
	if strings.TrimSpace(verificationID) == "" || len(otp) != 6 || !isAllDigits(otp) {
		return VerifyResult{}, ErrInvalidOTP
	}

	challenge, err := s.repo.GetChallengeByID(ctx, verificationID)
	if err != nil {
		return VerifyResult{}, ErrInvalidOTP
	}

	now := s.now()
	if challenge.ConsumedAt != nil || challenge.SupersededAt != nil || !now.Before(challenge.ExpiresAt) || challenge.Attempts >= challenge.MaxAttempts {
		s.recordAudit(ctx, nil, "customer.otp_verify", &challenge.ID, requestID, audit.OutcomeFailure, map[string]any{"reason": "challenge_inactive"})
		return VerifyResult{}, ErrInvalidOTP
	}

	if !security.VerifyKeyedVerifier(s.cfg.HMACSecret, otpVerifierDomain, otp, challenge.VerifierHash) {
		_, _ = s.repo.IncrementChallengeAttempts(ctx, challenge.ID)
		s.recordAudit(ctx, nil, "customer.otp_verify", &challenge.ID, requestID, audit.OutcomeFailure, map[string]any{"reason": "mismatch"})
		return VerifyResult{}, ErrInvalidOTP
	}

	consumed, err := s.repo.ConsumeChallenge(ctx, challenge.ID, now)
	if err != nil || !consumed {
		return VerifyResult{}, ErrInvalidOTP
	}

	customer, err := s.repo.GetOrCreateVerifiedCustomer(ctx, challenge.PhoneE164, challenge.PendingName, challenge.PendingDOB, now)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			// Generic error avoids disclosing whether a phone number already has an account.
			return VerifyResult{}, ErrInvalidOTP
		}
		return VerifyResult{}, err
	}

	rawSession, sessionHash, err := security.GenerateOpaqueToken(32)
	if err != nil {
		return VerifyResult{}, err
	}
	rawCSRF, csrfHash, err := security.GenerateOpaqueToken(32)
	if err != nil {
		return VerifyResult{}, err
	}

	expiresAt := now.Add(s.cfg.SessionTTL)
	sess, err := s.repo.CreateSession(ctx, customer.ID, sessionHash, csrfHash, expiresAt)
	if err != nil {
		return VerifyResult{}, err
	}

	s.recordAudit(ctx, &customer.ID, "customer.otp_verify", &sess.ID, requestID, audit.OutcomeSuccess, map[string]any{"purpose": challenge.Purpose})

	return VerifyResult{
		Customer: customer.ToProfile(),
		Principal: Principal{
			SessionID:     sess.ID,
			CustomerID:    customer.ID,
			Name:          customer.Name,
			CSRFTokenHash: csrfHash,
		},
		SessionToken: rawSession,
		CSRFToken:    rawCSRF,
		ExpiresAt:    expiresAt,
	}, nil
}

// Authenticate resolves a raw customer session token into an active Principal.
func (s *Service) Authenticate(ctx context.Context, rawToken string) (Principal, error) {
	if strings.TrimSpace(rawToken) == "" {
		return Principal{}, ErrUnauth
	}
	return s.repo.GetActivePrincipalByTokenHash(ctx, security.HashToken(rawToken), s.now())
}

// Logout revokes the caller's customer session.
func (s *Service) Logout(ctx context.Context, p Principal, requestID string) error {
	if err := s.repo.RevokeSession(ctx, p.SessionID, p.CustomerID, s.now()); err != nil {
		return err
	}
	s.recordAudit(ctx, &p.CustomerID, "customer.logout", &p.SessionID, requestID, audit.OutcomeSuccess, nil)
	return nil
}

// GetProfile returns the authenticated customer's safe profile DTO.
func (s *Service) GetProfile(ctx context.Context, p Principal) (CustomerProfile, error) {
	c, err := s.repo.GetCustomerByID(ctx, p.CustomerID)
	if err != nil {
		return CustomerProfile{}, err
	}
	return c.ToProfile(), nil
}

// UpdateProfile updates the authenticated customer's display name.
// Phone changes require re-verification and are intentionally excluded here.
func (s *Service) UpdateProfile(ctx context.Context, p Principal, rawName, requestID string) (CustomerProfile, error) {
	name, err := sanitizeCustomerName(rawName)
	if err != nil {
		return CustomerProfile{}, fmt.Errorf("%w: %s", ErrValidation, err.Error())
	}
	c, err := s.repo.UpdateCustomerName(ctx, p.CustomerID, name)
	if err != nil {
		return CustomerProfile{}, err
	}
	s.recordAudit(ctx, &p.CustomerID, "customer.profile_updated", &p.CustomerID, requestID, audit.OutcomeSuccess, nil)
	return c.ToProfile(), nil
}

func (s *Service) recordAudit(ctx context.Context, actorID *string, action string, targetID *string, requestID, outcome string, meta map[string]any) {
	if s.audit == nil {
		return
	}
	var targetType *string
	if targetID != nil {
		t := "customer"
		targetType = &t
	}
	s.audit.Record(ctx, audit.Event{
		ActorType:  audit.ActorCustomer,
		ActorID:    actorID,
		Action:     action,
		TargetType: targetType,
		TargetID:   targetID,
		RequestID:  requestID,
		Outcome:    outcome,
		Metadata:   meta,
	})
}

func sanitizeCustomerName(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 120 {
		return "", errors.New("name is required and must be at most 120 characters")
	}
	for _, r := range trimmed {
		if unicode.IsControl(r) {
			return "", errors.New("name must not contain control characters")
		}
	}
	return trimmed, nil
}

func parseDOB(raw string, now time.Time) (time.Time, error) {
	trimmed := strings.TrimSpace(raw)
	dob, err := time.Parse("2006-01-02", trimmed)
	if err != nil {
		return time.Time{}, errors.New("date_of_birth must be in YYYY-MM-DD format")
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	if dob.After(today) {
		return time.Time{}, errors.New("date_of_birth cannot be in the future")
	}
	if today.Year()-dob.Year() > 120 {
		return time.Time{}, errors.New("date_of_birth is not plausible")
	}
	return dob, nil
}

func isAllDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

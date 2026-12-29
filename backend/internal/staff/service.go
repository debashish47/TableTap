package staff

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/tabletap/backend/internal/platform/audit"
	"github.com/tabletap/backend/internal/platform/security"
	"github.com/tabletap/backend/internal/restaurant"
)

// Service encapsulates staff authentication, sessions, and tenant-scoped staff management.
type Service struct {
	repo        Repository
	restaurants restaurant.Repository
	audit       audit.Recorder
	sessionTTL  time.Duration
	now         func() time.Time
	dummyHash   string
}

// NewService constructs a staff Service.
func NewService(repo Repository, restaurants restaurant.Repository, auditor audit.Recorder, sessionTTL time.Duration) *Service {
	// Precompute a valid Argon2id hash once so failed lookups spend comparable CPU time.
	dummy, _ := security.HashPassword("dummy-constant-time-check-value")
	return &Service{
		repo:        repo,
		restaurants: restaurants,
		audit:       auditor,
		sessionTTL:  sessionTTL,
		now:         time.Now,
		dummyHash:   dummy,
	}
}

// LoginResult returns the authenticated principal plus newly minted raw tokens (never stored raw).
type LoginResult struct {
	Principal    Principal
	SessionToken string
	CSRFToken    string
	ExpiresAt    time.Time
}

// LoginInput carries credentials for staff login scoped by restaurant slug.
type LoginInput struct {
	RestaurantSlug string
	PhoneNumber    string
	Password       string
	RequestID      string
}

// Login validates credentials and creates an opaque revocable staff session.
func (s *Service) Login(ctx context.Context, in LoginInput) (LoginResult, error) {
	slug := strings.ToLower(strings.TrimSpace(in.RestaurantSlug))
	phone, err := security.NormalizeE164(in.PhoneNumber)
	if !restaurant.IsValidSlug(slug) || err != nil || in.Password == "" || len(in.Password) > security.MaxPasswordLength {
		s.recordAudit(ctx, nil, nil, "staff.login", nil, in.RequestID, audit.OutcomeFailure, map[string]any{"reason": "invalid_input"})
		return LoginResult{}, ErrInvalidCredentials
	}

	rest, err := s.restaurants.GetBySlug(ctx, slug)
	if err != nil || !rest.IsActive {
		_, _ = security.VerifyPassword(in.Password, s.dummyHash)
		var restID *string
		if rest.ID != "" {
			restID = &rest.ID
		}
		s.recordAudit(ctx, restID, nil, "staff.login", nil, in.RequestID, audit.OutcomeFailure, map[string]any{"reason": "invalid_credentials"})
		return LoginResult{}, ErrInvalidCredentials
	}

	user, err := s.repo.GetUserByRestaurantAndPhone(ctx, rest.ID, phone)
	if err != nil || !user.IsActive {
		_, _ = security.VerifyPassword(in.Password, s.dummyHash)
		s.recordAudit(ctx, &rest.ID, nil, "staff.login", nil, in.RequestID, audit.OutcomeFailure, map[string]any{"reason": "invalid_credentials"})
		return LoginResult{}, ErrInvalidCredentials
	}

	ok, err := security.VerifyPassword(in.Password, user.PasswordHash)
	if err != nil || !ok {
		s.recordAudit(ctx, &rest.ID, &user.ID, "staff.login", &user.ID, in.RequestID, audit.OutcomeFailure, map[string]any{"reason": "invalid_credentials"})
		return LoginResult{}, ErrInvalidCredentials
	}

	rawSession, sessionHash, err := security.GenerateOpaqueToken(32)
	if err != nil {
		return LoginResult{}, err
	}
	rawCSRF, csrfHash, err := security.GenerateOpaqueToken(32)
	if err != nil {
		return LoginResult{}, err
	}

	expiresAt := s.now().Add(s.sessionTTL)
	sess, err := s.repo.CreateSession(ctx, user.ID, rest.ID, sessionHash, csrfHash, expiresAt)
	if err != nil {
		return LoginResult{}, err
	}

	s.recordAudit(ctx, &rest.ID, &user.ID, "staff.login", &sess.ID, in.RequestID, audit.OutcomeSuccess, map[string]any{
		"role": string(user.Role),
	})

	return LoginResult{
		Principal: Principal{
			SessionID:      sess.ID,
			StaffUserID:    user.ID,
			RestaurantID:   rest.ID,
			RestaurantSlug: rest.Slug,
			Name:           user.Name,
			Role:           user.Role,
			CSRFTokenHash:  csrfHash,
		},
		SessionToken: rawSession,
		CSRFToken:    rawCSRF,
		ExpiresAt:    expiresAt,
	}, nil
}

// Authenticate resolves a raw session cookie token into an active Principal.
func (s *Service) Authenticate(ctx context.Context, rawSessionToken string) (Principal, error) {
	if strings.TrimSpace(rawSessionToken) == "" {
		return Principal{}, ErrUnauthenticated
	}
	tokenHash := security.HashToken(rawSessionToken)
	return s.repo.GetActivePrincipalByTokenHash(ctx, tokenHash, s.now())
}

// Logout revokes the caller's active session.
func (s *Service) Logout(ctx context.Context, principal Principal, requestID string) error {
	if err := s.repo.RevokeSession(ctx, principal.SessionID, principal.RestaurantID, s.now()); err != nil {
		return err
	}
	s.recordAudit(ctx, &principal.RestaurantID, &principal.StaffUserID, "staff.logout", &principal.SessionID, requestID, audit.OutcomeSuccess, nil)
	return nil
}

// ListStaff returns staff accounts strictly scoped to the caller's restaurant.
func (s *Service) ListStaff(ctx context.Context, principal Principal) ([]PublicUser, error) {
	if principal.Role != RoleAdmin {
		return nil, ErrForbidden
	}
	users, err := s.repo.ListUsersByRestaurant(ctx, principal.RestaurantID)
	if err != nil {
		return nil, err
	}
	out := make([]PublicUser, 0, len(users))
	for _, u := range users {
		out = append(out, u.ToPublic())
	}
	return out, nil
}

// CreateStaffInput carries admin-supplied attributes for creating a staff user inside their restaurant.
type CreateStaffInput struct {
	Name        string
	PhoneNumber string
	Role        Role
	Password    string
	RequestID   string
}

// CreateStaff creates a staff account strictly inside principal.RestaurantID.
func (s *Service) CreateStaff(ctx context.Context, principal Principal, in CreateStaffInput) (PublicUser, error) {
	if principal.Role != RoleAdmin {
		return PublicUser{}, ErrForbidden
	}

	name, err := sanitizeName(in.Name, 120)
	if err != nil {
		return PublicUser{}, fmt.Errorf("%w: %s", ErrValidation, err.Error())
	}
	phone, err := security.NormalizeE164(in.PhoneNumber)
	if err != nil {
		return PublicUser{}, fmt.Errorf("%w: %s", ErrValidation, err.Error())
	}
	if !in.Role.IsValid() {
		return PublicUser{}, fmt.Errorf("%w: role must be ADMIN, WAITER, or KITCHEN", ErrValidation)
	}
	if err := security.ValidatePasswordPolicy(in.Password); err != nil {
		return PublicUser{}, fmt.Errorf("%w: %s", ErrValidation, err.Error())
	}

	passwordHash, err := security.HashPassword(in.Password)
	if err != nil {
		return PublicUser{}, err
	}

	created, err := s.repo.CreateUser(ctx, principal.RestaurantID, name, phone, in.Role, passwordHash)
	if err != nil {
		if errors.Is(err, ErrConflict) {
			return PublicUser{}, ErrConflict
		}
		return PublicUser{}, err
	}

	s.recordAudit(ctx, &principal.RestaurantID, &principal.StaffUserID, "staff.created", &created.ID, in.RequestID, audit.OutcomeSuccess, map[string]any{
		"role": string(created.Role),
	})

	return created.ToPublic(), nil
}

func (s *Service) recordAudit(ctx context.Context, restID, actorID *string, action string, targetID *string, requestID, outcome string, meta map[string]any) {
	if s.audit == nil {
		return
	}
	var targetType *string
	if targetID != nil {
		t := "staff"
		targetType = &t
	}
	s.audit.Record(ctx, audit.Event{
		RestaurantID: restID,
		ActorType:    audit.ActorStaff,
		ActorID:      actorID,
		Action:       action,
		TargetType:   targetType,
		TargetID:     targetID,
		RequestID:    requestID,
		Outcome:      outcome,
		Metadata:     meta,
	})
}

func sanitizeName(raw string, maxLen int) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > maxLen {
		return "", fmt.Errorf("name is required and must be at most %d characters", maxLen)
	}
	for _, r := range trimmed {
		if unicode.IsControl(r) {
			return "", errors.New("name must not contain control characters")
		}
	}
	return trimmed, nil
}

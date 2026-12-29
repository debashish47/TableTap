package identity

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Repository abstracts customer, OTP challenge, and session persistence.
type Repository interface {
	SupersedeActiveChallenges(ctx context.Context, phoneE164 string, now time.Time) error
	GetLatestChallengeByPhone(ctx context.Context, phoneE164 string) (OTPChallenge, error)
	CreateChallenge(ctx context.Context, c OTPChallenge) (OTPChallenge, error)
	UpdateChallengeDelivery(ctx context.Context, id, providerRef, status string) error
	GetChallengeByID(ctx context.Context, id string) (OTPChallenge, error)
	IncrementChallengeAttempts(ctx context.Context, id string) (int, error)
	ConsumeChallenge(ctx context.Context, id string, now time.Time) (bool, error)

	GetOrCreateVerifiedCustomer(ctx context.Context, phoneE164 string, pendingName *string, pendingDOB *time.Time, verifiedAt time.Time) (Customer, error)
	GetCustomerByID(ctx context.Context, id string) (Customer, error)
	UpdateCustomerName(ctx context.Context, id, name string) (Customer, error)

	CreateSession(ctx context.Context, customerID string, tokenHash, csrfHash []byte, expiresAt time.Time) (CustomerSession, error)
	GetActivePrincipalByTokenHash(ctx context.Context, tokenHash []byte, now time.Time) (Principal, error)
	RevokeSession(ctx context.Context, sessionID, customerID string, now time.Time) error
}

// PostgresRepository persists customer identity data in PostgreSQL.
type PostgresRepository struct {
	db *sql.DB
}

// NewPostgresRepository constructs a PostgresRepository.
func NewPostgresRepository(db *sql.DB) *PostgresRepository {
	return &PostgresRepository{db: db}
}

func (r *PostgresRepository) SupersedeActiveChallenges(ctx context.Context, phoneE164 string, now time.Time) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE otp_challenges
		SET superseded_at = $2
		WHERE phone_e164 = $1 AND consumed_at IS NULL AND superseded_at IS NULL
	`, phoneE164, now)
	if err != nil {
		return fmt.Errorf("supersede otp challenges: %w", err)
	}
	return nil
}

func (r *PostgresRepository) GetLatestChallengeByPhone(ctx context.Context, phoneE164 string) (OTPChallenge, error) {
	var c OTPChallenge
	err := r.db.QueryRowContext(ctx, `
		SELECT id, phone_e164, purpose, verifier_hash, expires_at, attempts, max_attempts,
		       consumed_at, superseded_at, pending_name, pending_dob, provider_reference, delivery_status, created_at
		FROM otp_challenges
		WHERE phone_e164 = $1
		ORDER BY created_at DESC
		LIMIT 1
	`, phoneE164).Scan(
		&c.ID, &c.PhoneE164, &c.Purpose, &c.VerifierHash, &c.ExpiresAt, &c.Attempts, &c.MaxAttempts,
		&c.ConsumedAt, &c.SupersededAt, &c.PendingName, &c.PendingDOB, &c.ProviderReference, &c.DeliveryStatus, &c.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return OTPChallenge{}, ErrNotFound
	}
	if err != nil {
		return OTPChallenge{}, fmt.Errorf("get latest otp challenge: %w", err)
	}
	return c, nil
}

func (r *PostgresRepository) CreateChallenge(ctx context.Context, c OTPChallenge) (OTPChallenge, error) {
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO otp_challenges (
			phone_e164, purpose, verifier_hash, expires_at, max_attempts, pending_name, pending_dob, delivery_status
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, created_at
	`,
		c.PhoneE164, c.Purpose, c.VerifierHash, c.ExpiresAt, c.MaxAttempts, c.PendingName, c.PendingDOB, c.DeliveryStatus,
	).Scan(&c.ID, &c.CreatedAt)
	if err != nil {
		return OTPChallenge{}, fmt.Errorf("create otp challenge: %w", err)
	}
	return c, nil
}

func (r *PostgresRepository) UpdateChallengeDelivery(ctx context.Context, id, providerRef, status string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE otp_challenges
		SET provider_reference = $2, delivery_status = $3
		WHERE id = $1
	`, id, providerRef, status)
	if err != nil {
		return fmt.Errorf("update otp delivery status: %w", err)
	}
	return nil
}

func (r *PostgresRepository) GetChallengeByID(ctx context.Context, id string) (OTPChallenge, error) {
	var c OTPChallenge
	err := r.db.QueryRowContext(ctx, `
		SELECT id, phone_e164, purpose, verifier_hash, expires_at, attempts, max_attempts,
		       consumed_at, superseded_at, pending_name, pending_dob, provider_reference, delivery_status, created_at
		FROM otp_challenges
		WHERE id = $1
	`, id).Scan(
		&c.ID, &c.PhoneE164, &c.Purpose, &c.VerifierHash, &c.ExpiresAt, &c.Attempts, &c.MaxAttempts,
		&c.ConsumedAt, &c.SupersededAt, &c.PendingName, &c.PendingDOB, &c.ProviderReference, &c.DeliveryStatus, &c.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return OTPChallenge{}, ErrNotFound
	}
	if err != nil {
		return OTPChallenge{}, fmt.Errorf("get otp challenge: %w", err)
	}
	return c, nil
}

func (r *PostgresRepository) IncrementChallengeAttempts(ctx context.Context, id string) (int, error) {
	var attempts int
	err := r.db.QueryRowContext(ctx, `
		UPDATE otp_challenges
		SET attempts = attempts + 1
		WHERE id = $1
		RETURNING attempts
	`, id).Scan(&attempts)
	if err != nil {
		return 0, fmt.Errorf("increment otp attempts: %w", err)
	}
	return attempts, nil
}

func (r *PostgresRepository) ConsumeChallenge(ctx context.Context, id string, now time.Time) (bool, error) {
	res, err := r.db.ExecContext(ctx, `
		UPDATE otp_challenges
		SET consumed_at = $2
		WHERE id = $1
		  AND consumed_at IS NULL
		  AND superseded_at IS NULL
		  AND expires_at > $2
		  AND attempts < max_attempts
	`, id, now)
	if err != nil {
		return false, fmt.Errorf("consume otp challenge: %w", err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return rows == 1, nil
}

func (r *PostgresRepository) GetOrCreateVerifiedCustomer(ctx context.Context, phoneE164 string, pendingName *string, pendingDOB *time.Time, verifiedAt time.Time) (Customer, error) {
	// Never overwrite an existing verified customer's name or DOB on repeat login/registration.
	name := ""
	if pendingName != nil {
		name = *pendingName
	}
	dob := time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)
	hasPendingDOB := pendingDOB != nil && !pendingDOB.IsZero()
	if hasPendingDOB {
		dob = *pendingDOB
	}

	if name != "" && hasPendingDOB {
		if _, err := r.db.ExecContext(ctx, `
			INSERT INTO customers (name, phone_e164, phone_verified_at, date_of_birth)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (phone_e164) DO NOTHING
		`, name, phoneE164, verifiedAt, dob); err != nil {
			return Customer{}, fmt.Errorf("insert verified customer: %w", err)
		}
	}

	var c Customer
	err := r.db.QueryRowContext(ctx, `
		SELECT id, name, phone_e164, phone_verified_at, date_of_birth, created_at, updated_at
		FROM customers
		WHERE phone_e164 = $1 AND deleted_at IS NULL
	`, phoneE164).Scan(&c.ID, &c.Name, &c.PhoneE164, &c.PhoneVerifiedAt, &c.DateOfBirth, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Customer{}, ErrNotFound
	}
	if err != nil {
		return Customer{}, fmt.Errorf("get verified customer: %w", err)
	}
	return c, nil
}

func (r *PostgresRepository) GetCustomerByID(ctx context.Context, id string) (Customer, error) {
	var c Customer
	err := r.db.QueryRowContext(ctx, `
		SELECT id, name, phone_e164, phone_verified_at, date_of_birth, created_at, updated_at
		FROM customers
		WHERE id = $1 AND deleted_at IS NULL
	`, id).Scan(&c.ID, &c.Name, &c.PhoneE164, &c.PhoneVerifiedAt, &c.DateOfBirth, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Customer{}, ErrNotFound
	}
	if err != nil {
		return Customer{}, fmt.Errorf("get customer by id: %w", err)
	}
	return c, nil
}

func (r *PostgresRepository) UpdateCustomerName(ctx context.Context, id, name string) (Customer, error) {
	var c Customer
	err := r.db.QueryRowContext(ctx, `
		UPDATE customers
		SET name = $2, updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NULL
		RETURNING id, name, phone_e164, phone_verified_at, date_of_birth, created_at, updated_at
	`, id, name).Scan(&c.ID, &c.Name, &c.PhoneE164, &c.PhoneVerifiedAt, &c.DateOfBirth, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Customer{}, ErrNotFound
	}
	if err != nil {
		return Customer{}, fmt.Errorf("update customer name: %w", err)
	}
	return c, nil
}

func (r *PostgresRepository) CreateSession(ctx context.Context, customerID string, tokenHash, csrfHash []byte, expiresAt time.Time) (CustomerSession, error) {
	var s CustomerSession
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO customer_sessions (customer_id, token_hash, csrf_token_hash, expires_at)
		VALUES ($1, $2, $3, $4)
		RETURNING id, customer_id, token_hash, csrf_token_hash, expires_at, revoked_at, created_at
	`, customerID, tokenHash, csrfHash, expiresAt).Scan(
		&s.ID, &s.CustomerID, &s.TokenHash, &s.CSRFTokenHash, &s.ExpiresAt, &s.RevokedAt, &s.CreatedAt,
	)
	if err != nil {
		return CustomerSession{}, fmt.Errorf("create customer session: %w", err)
	}
	return s, nil
}

func (r *PostgresRepository) GetActivePrincipalByTokenHash(ctx context.Context, tokenHash []byte, now time.Time) (Principal, error) {
	var p Principal
	err := r.db.QueryRowContext(ctx, `
		SELECT s.id, c.id, c.name, s.csrf_token_hash
		FROM customer_sessions s
		JOIN customers c ON c.id = s.customer_id
		WHERE s.token_hash = $1
		  AND s.revoked_at IS NULL
		  AND s.expires_at > $2
		  AND c.deleted_at IS NULL
	`, tokenHash, now).Scan(&p.SessionID, &p.CustomerID, &p.Name, &p.CSRFTokenHash)
	if errors.Is(err, sql.ErrNoRows) {
		return Principal{}, ErrUnauth
	}
	if err != nil {
		return Principal{}, fmt.Errorf("get active customer session: %w", err)
	}
	return p, nil
}

func (r *PostgresRepository) RevokeSession(ctx context.Context, sessionID, customerID string, now time.Time) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE customer_sessions
		SET revoked_at = $3
		WHERE id = $1 AND customer_id = $2 AND revoked_at IS NULL
	`, sessionID, customerID, now)
	if err != nil {
		return fmt.Errorf("revoke customer session: %w", err)
	}
	return nil
}

package table

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/tabletap/backend/internal/platform/security"
)

// SessionContext identifies a table and active session used to bind HMAC activation keys.
type SessionContext struct {
	SessionID    string
	RestaurantID string
	TableID      string
}

// ActiveKeyRecord holds the locked activation key row for atomic verification.
type ActiveKeyRecord struct {
	ID             string
	TableSessionID string
	RestaurantID   string
	TableID        string
	KeyHash        []byte
	ExpiresAt      time.Time
	FailedAttempts int
	MaxAttempts    int
}

// SessionRepository abstracts transactional table-session and activation-key persistence.
type SessionRepository interface {
	GetOrCreateActiveSession(ctx context.Context, restaurantID, tableID, staffID string) (SessionContext, error)
	CreateActivationKey(ctx context.Context, sessionID string, keyHash []byte, expiresAt time.Time, maxAttempts int, staffID string) error
	ConsumeKeyAndJoin(ctx context.Context, qrTokenHash []byte, customerID string, now time.Time, verifyFn func(rec ActiveKeyRecord) bool) (GuestSessionView, error)
	GetCurrentGuestSession(ctx context.Context, customerID string) (GuestSessionView, error)
	CloseSession(ctx context.Context, restaurantID, sessionID, staffID string, now time.Time) error
}

// PostgresSessionRepository persists table sessions and memberships in PostgreSQL.
type PostgresSessionRepository struct {
	db *sql.DB
}

// NewPostgresSessionRepository constructs a PostgresSessionRepository.
func NewPostgresSessionRepository(db *sql.DB) *PostgresSessionRepository {
	return &PostgresSessionRepository{db: db}
}

func (r *PostgresSessionRepository) GetOrCreateActiveSession(ctx context.Context, restaurantID, tableID, staffID string) (SessionContext, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return SessionContext{}, fmt.Errorf("begin activate table tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Lock the table row and enforce restaurant ownership + active status.
	var isActive bool
	err = tx.QueryRowContext(ctx, `
		SELECT is_active FROM dining_tables
		WHERE id = $1 AND restaurant_id = $2
		FOR UPDATE
	`, tableID, restaurantID).Scan(&isActive)
	if errors.Is(err, sql.ErrNoRows) {
		return SessionContext{}, ErrNotFound
	}
	if err != nil {
		return SessionContext{}, fmt.Errorf("lock table: %w", err)
	}
	if !isActive {
		return SessionContext{}, ErrTableUnavailable
	}

	var sessionID string
	err = tx.QueryRowContext(ctx, `
		SELECT id FROM table_sessions
		WHERE table_id = $1 AND restaurant_id = $2 AND status = 'ACTIVE'
		FOR UPDATE
	`, tableID, restaurantID).Scan(&sessionID)
	if errors.Is(err, sql.ErrNoRows) {
		err = tx.QueryRowContext(ctx, `
			INSERT INTO table_sessions (restaurant_id, table_id, status, activated_by_staff_id)
			VALUES ($1, $2, 'ACTIVE', $3)
			RETURNING id
		`, restaurantID, tableID, staffID).Scan(&sessionID)
		if err != nil {
			return SessionContext{}, fmt.Errorf("create table session: %w", err)
		}
	} else if err != nil {
		return SessionContext{}, fmt.Errorf("query active table session: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return SessionContext{}, fmt.Errorf("commit activate table tx: %w", err)
	}
	return SessionContext{
		SessionID:    sessionID,
		RestaurantID: restaurantID,
		TableID:      tableID,
	}, nil
}

func (r *PostgresSessionRepository) CreateActivationKey(ctx context.Context, sessionID string, keyHash []byte, expiresAt time.Time, maxAttempts int, staffID string) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO table_activation_keys (table_session_id, key_hash, expires_at, max_attempts, created_by_staff_id)
		VALUES ($1, $2, $3, $4, $5)
	`, sessionID, keyHash, expiresAt, maxAttempts, staffID)
	if err != nil {
		return fmt.Errorf("create activation key: %w", err)
	}
	return nil
}

func (r *PostgresSessionRepository) ConsumeKeyAndJoin(ctx context.Context, qrTokenHash []byte, customerID string, now time.Time, verifyFn func(rec ActiveKeyRecord) bool) (GuestSessionView, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return GuestSessionView{}, fmt.Errorf("begin join table tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var restID, restName, tableID, tableDisplay string
	err = tx.QueryRowContext(ctx, `
		SELECT r.id, r.name, t.id, COALESCE(t.display_name, 'Table ' || t.table_number)
		FROM dining_tables t
		JOIN restaurants r ON r.id = t.restaurant_id
		WHERE t.qr_token_hash = $1 AND t.is_active = TRUE AND r.is_active = TRUE
	`, qrTokenHash).Scan(&restID, &restName, &tableID, &tableDisplay)
	if errors.Is(err, sql.ErrNoRows) {
		return GuestSessionView{}, ErrInvalidActivationKey
	}
	if err != nil {
		return GuestSessionView{}, fmt.Errorf("resolve qr token: %w", err)
	}

	var sessionID string
	err = tx.QueryRowContext(ctx, `
		SELECT id FROM table_sessions
		WHERE table_id = $1 AND restaurant_id = $2 AND status = 'ACTIVE'
		FOR UPDATE
	`, tableID, restID).Scan(&sessionID)
	if errors.Is(err, sql.ErrNoRows) {
		return GuestSessionView{}, ErrInvalidActivationKey
	}
	if err != nil {
		return GuestSessionView{}, fmt.Errorf("lock active session: %w", err)
	}

	// Lock all unconsumed, unrevoked candidate keys for this active session.
	rows, err := tx.QueryContext(ctx, `
		SELECT id, key_hash, expires_at, failed_attempts, max_attempts
		FROM table_activation_keys
		WHERE table_session_id = $1
		  AND consumed_at IS NULL
		  AND revoked_at IS NULL
		  AND expires_at > $2
		  AND failed_attempts < max_attempts
		ORDER BY created_at DESC
		FOR UPDATE
	`, sessionID, now)
	if err != nil {
		return GuestSessionView{}, fmt.Errorf("query activation keys: %w", err)
	}

	var candidates []ActiveKeyRecord
	for rows.Next() {
		var rec ActiveKeyRecord
		rec.TableSessionID = sessionID
		rec.RestaurantID = restID
		rec.TableID = tableID
		if err := rows.Scan(&rec.ID, &rec.KeyHash, &rec.ExpiresAt, &rec.FailedAttempts, &rec.MaxAttempts); err != nil {
			_ = rows.Close()
			return GuestSessionView{}, fmt.Errorf("scan activation key: %w", err)
		}
		candidates = append(candidates, rec)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return GuestSessionView{}, err
	}
	_ = rows.Close()

	if len(candidates) == 0 {
		return GuestSessionView{}, ErrInvalidActivationKey
	}

	var matchedID string
	for _, rec := range candidates {
		if verifyFn(rec) {
			matchedID = rec.ID
			break
		}
	}

	if matchedID == "" {
		// Increment failed attempts across active keys so brute-force guesses lock out quickly.
		if _, err := tx.ExecContext(ctx, `
			UPDATE table_activation_keys
			SET failed_attempts = failed_attempts + 1
			WHERE table_session_id = $1 AND consumed_at IS NULL AND revoked_at IS NULL
		`, sessionID); err != nil {
			return GuestSessionView{}, fmt.Errorf("increment key failures: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return GuestSessionView{}, err
		}
		return GuestSessionView{}, ErrInvalidActivationKey
	}

	res, err := tx.ExecContext(ctx, `
		UPDATE table_activation_keys
		SET consumed_at = $2
		WHERE id = $1 AND consumed_at IS NULL AND revoked_at IS NULL AND expires_at > $2
	`, matchedID, now)
	if err != nil {
		return GuestSessionView{}, fmt.Errorf("consume activation key: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil || affected != 1 {
		return GuestSessionView{}, ErrInvalidActivationKey
	}

	var membershipID string
	err = tx.QueryRowContext(ctx, `
		SELECT id FROM table_session_members
		WHERE table_session_id = $1 AND customer_id = $2 AND revoked_at IS NULL
	`, sessionID, customerID).Scan(&membershipID)
	if errors.Is(err, sql.ErrNoRows) {
		err = tx.QueryRowContext(ctx, `
			INSERT INTO table_session_members (table_session_id, customer_id)
			VALUES ($1, $2)
			RETURNING id
		`, sessionID, customerID).Scan(&membershipID)
	}
	if err != nil {
		return GuestSessionView{}, fmt.Errorf("upsert table membership: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return GuestSessionView{}, fmt.Errorf("commit join tx: %w", err)
	}

	return GuestSessionView{
		TableSessionID: sessionID,
		RestaurantID:   restID,
		RestaurantName: restName,
		Table:          PublicTable{ID: tableID, DisplayName: tableDisplay},
		Status:         SessionStatusActive,
		MembershipID:   membershipID,
	}, nil
}

func (r *PostgresSessionRepository) GetCurrentGuestSession(ctx context.Context, customerID string) (GuestSessionView, error) {
	var out GuestSessionView
	err := r.db.QueryRowContext(ctx, `
		SELECT ts.id, ts.restaurant_id, r.name, t.id, COALESCE(t.display_name, 'Table ' || t.table_number), ts.status, m.id
		FROM table_session_members m
		JOIN table_sessions ts ON ts.id = m.table_session_id
		JOIN dining_tables t ON t.id = ts.table_id
		JOIN restaurants r ON r.id = ts.restaurant_id
		WHERE m.customer_id = $1
		  AND m.revoked_at IS NULL
		  AND ts.status = 'ACTIVE'
		ORDER BY m.joined_at DESC
		LIMIT 1
	`, customerID).Scan(
		&out.TableSessionID, &out.RestaurantID, &out.RestaurantName,
		&out.Table.ID, &out.Table.DisplayName, &out.Status, &out.MembershipID,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return GuestSessionView{}, ErrNoActiveSession
	}
	if err != nil {
		return GuestSessionView{}, fmt.Errorf("get current guest session: %w", err)
	}
	return out, nil
}

func (r *PostgresSessionRepository) CloseSession(ctx context.Context, restaurantID, sessionID, staffID string, now time.Time) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin close session tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Lock the active session before checking outstanding orders.
	var currentStatus string
	err = tx.QueryRowContext(ctx, `
		SELECT status FROM table_sessions
		WHERE id = $1 AND restaurant_id = $2
		FOR UPDATE
	`, sessionID, restaurantID).Scan(&currentStatus)
	if errors.Is(err, sql.ErrNoRows) || currentStatus != SessionStatusActive {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("lock table session: %w", err)
	}

	// Refuse closing while non-terminal orders remain active.
	var outstanding int
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM orders
		WHERE table_session_id = $1
		  AND restaurant_id = $2
		  AND status IN ('PLACED', 'ACCEPTED', 'PREPARING', 'READY')
	`, sessionID, restaurantID).Scan(&outstanding); err != nil {
		return fmt.Errorf("count outstanding orders: %w", err)
	}
	if outstanding > 0 {
		return ErrOutstandingOrders
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE table_sessions
		SET status = 'CLOSED', closed_at = $3, closed_by_staff_id = $4
		WHERE id = $1 AND restaurant_id = $2 AND status = 'ACTIVE'
	`, sessionID, restaurantID, now, staffID); err != nil {
		return fmt.Errorf("close table session: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE table_session_members
		SET revoked_at = $2
		WHERE table_session_id = $1 AND revoked_at IS NULL
	`, sessionID, now); err != nil {
		return fmt.Errorf("revoke memberships: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE table_activation_keys
		SET revoked_at = $2
		WHERE table_session_id = $1 AND consumed_at IS NULL AND revoked_at IS NULL
	`, sessionID, now); err != nil {
		return fmt.Errorf("revoke activation keys: %w", err)
	}

	return tx.Commit()
}

// ComputeActivationKeyVerifier binds the 6-digit key cryptographically to one restaurant, table, and session.
func ComputeActivationKeyVerifier(secret []byte, restaurantID, tableID, sessionID, rawKey string) []byte {
	domain := "tabletap:activation:v1:" + restaurantID + ":" + tableID + ":" + sessionID
	return security.ComputeKeyedVerifier(secret, domain, rawKey)
}

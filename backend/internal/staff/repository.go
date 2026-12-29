package staff

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// Repository abstracts tenant-scoped staff user and session persistence.
type Repository interface {
	GetUserByRestaurantAndPhone(ctx context.Context, restaurantID, phoneE164 string) (User, error)
	CreateUser(ctx context.Context, restaurantID, name, phoneE164 string, role Role, passwordHash string) (User, error)
	ListUsersByRestaurant(ctx context.Context, restaurantID string) ([]User, error)

	CreateSession(ctx context.Context, userID, restaurantID string, tokenHash, csrfTokenHash []byte, expiresAt time.Time) (Session, error)
	GetActivePrincipalByTokenHash(ctx context.Context, tokenHash []byte, now time.Time) (Principal, error)
	RevokeSession(ctx context.Context, sessionID, restaurantID string, now time.Time) error
}

// PostgresRepository persists staff users and sessions in PostgreSQL.
type PostgresRepository struct {
	db *sql.DB
}

// NewPostgresRepository constructs a PostgresRepository.
func NewPostgresRepository(db *sql.DB) *PostgresRepository {
	return &PostgresRepository{db: db}
}

func (r *PostgresRepository) GetUserByRestaurantAndPhone(ctx context.Context, restaurantID, phoneE164 string) (User, error) {
	var u User
	var role string
	err := r.db.QueryRowContext(ctx, `
		SELECT id, restaurant_id, name, phone_e164, role, password_hash, is_active, created_at, updated_at
		FROM staff_users
		WHERE restaurant_id = $1 AND phone_e164 = $2
	`, restaurantID, phoneE164).Scan(
		&u.ID, &u.RestaurantID, &u.Name, &u.PhoneE164, &role,
		&u.PasswordHash, &u.IsActive, &u.CreatedAt, &u.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("get staff user: %w", err)
	}
	u.Role = Role(role)
	return u, nil
}

func (r *PostgresRepository) CreateUser(ctx context.Context, restaurantID, name, phoneE164 string, role Role, passwordHash string) (User, error) {
	var u User
	var roleOut string
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO staff_users (restaurant_id, name, phone_e164, role, password_hash)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, restaurant_id, name, phone_e164, role, password_hash, is_active, created_at, updated_at
	`, restaurantID, name, phoneE164, string(role), passwordHash).Scan(
		&u.ID, &u.RestaurantID, &u.Name, &u.PhoneE164, &roleOut,
		&u.PasswordHash, &u.IsActive, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return User{}, ErrConflict
		}
		return User{}, fmt.Errorf("create staff user: %w", err)
	}
	u.Role = Role(roleOut)
	return u, nil
}

func (r *PostgresRepository) ListUsersByRestaurant(ctx context.Context, restaurantID string) ([]User, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, restaurant_id, name, phone_e164, role, is_active, created_at, updated_at
		FROM staff_users
		WHERE restaurant_id = $1
		ORDER BY created_at ASC
	`, restaurantID)
	if err != nil {
		return nil, fmt.Errorf("list staff users: %w", err)
	}
	defer rows.Close()

	users := make([]User, 0)
	for rows.Next() {
		var u User
		var role string
		if err := rows.Scan(&u.ID, &u.RestaurantID, &u.Name, &u.PhoneE164, &role, &u.IsActive, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan staff user: %w", err)
		}
		u.Role = Role(role)
		users = append(users, u)
	}
	return users, rows.Err()
}

func (r *PostgresRepository) CreateSession(ctx context.Context, userID, restaurantID string, tokenHash, csrfTokenHash []byte, expiresAt time.Time) (Session, error) {
	var s Session
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO staff_sessions (staff_user_id, restaurant_id, token_hash, csrf_token_hash, expires_at)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, staff_user_id, restaurant_id, token_hash, csrf_token_hash, expires_at, revoked_at, last_seen_at, created_at
	`, userID, restaurantID, tokenHash, csrfTokenHash, expiresAt).Scan(
		&s.ID, &s.StaffUserID, &s.RestaurantID, &s.TokenHash, &s.CSRFTokenHash,
		&s.ExpiresAt, &s.RevokedAt, &s.LastSeenAt, &s.CreatedAt,
	)
	if err != nil {
		return Session{}, fmt.Errorf("create staff session: %w", err)
	}
	return s, nil
}

func (r *PostgresRepository) GetActivePrincipalByTokenHash(ctx context.Context, tokenHash []byte, now time.Time) (Principal, error) {
	var p Principal
	var role string
	err := r.db.QueryRowContext(ctx, `
		SELECT s.id, u.id, u.restaurant_id, r.slug, u.name, u.role, s.csrf_token_hash
		FROM staff_sessions s
		JOIN staff_users u ON u.id = s.staff_user_id AND u.restaurant_id = s.restaurant_id
		JOIN restaurants r ON r.id = s.restaurant_id
		WHERE s.token_hash = $1
		  AND s.revoked_at IS NULL
		  AND s.expires_at > $2
		  AND u.is_active = TRUE
		  AND r.is_active = TRUE
	`, tokenHash, now).Scan(
		&p.SessionID, &p.StaffUserID, &p.RestaurantID, &p.RestaurantSlug,
		&p.Name, &role, &p.CSRFTokenHash,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Principal{}, ErrUnauthenticated
	}
	if err != nil {
		return Principal{}, fmt.Errorf("get active staff session: %w", err)
	}
	p.Role = Role(role)
	return p, nil
}

func (r *PostgresRepository) RevokeSession(ctx context.Context, sessionID, restaurantID string, now time.Time) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE staff_sessions
		SET revoked_at = $3
		WHERE id = $1 AND restaurant_id = $2 AND revoked_at IS NULL
	`, sessionID, restaurantID, now)
	if err != nil {
		return fmt.Errorf("revoke staff session: %w", err)
	}
	return nil
}

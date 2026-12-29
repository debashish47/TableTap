package restaurant

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

// Repository abstracts restaurant persistence.
type Repository interface {
	GetBySlug(ctx context.Context, slug string) (Restaurant, error)
	GetByID(ctx context.Context, id string) (Restaurant, error)
	Create(ctx context.Context, name, slug, currency, timezone string) (Restaurant, error)
}

// PostgresRepository stores restaurants in PostgreSQL.
type PostgresRepository struct {
	db *sql.DB
}

// NewPostgresRepository constructs a PostgresRepository.
func NewPostgresRepository(db *sql.DB) *PostgresRepository {
	return &PostgresRepository{db: db}
}

func (r *PostgresRepository) GetBySlug(ctx context.Context, slug string) (Restaurant, error) {
	var rest Restaurant
	err := r.db.QueryRowContext(ctx, `
		SELECT id, name, slug, phone, address, currency, timezone, is_active, created_at, updated_at
		FROM restaurants
		WHERE slug = $1
	`, strings.ToLower(strings.TrimSpace(slug))).Scan(
		&rest.ID, &rest.Name, &rest.Slug, &rest.Phone, &rest.Address,
		&rest.Currency, &rest.Timezone, &rest.IsActive, &rest.CreatedAt, &rest.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Restaurant{}, ErrNotFound
	}
	if err != nil {
		return Restaurant{}, fmt.Errorf("get restaurant by slug: %w", err)
	}
	return rest, nil
}

func (r *PostgresRepository) GetByID(ctx context.Context, id string) (Restaurant, error) {
	var rest Restaurant
	err := r.db.QueryRowContext(ctx, `
		SELECT id, name, slug, phone, address, currency, timezone, is_active, created_at, updated_at
		FROM restaurants
		WHERE id = $1
	`, id).Scan(
		&rest.ID, &rest.Name, &rest.Slug, &rest.Phone, &rest.Address,
		&rest.Currency, &rest.Timezone, &rest.IsActive, &rest.CreatedAt, &rest.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Restaurant{}, ErrNotFound
	}
	if err != nil {
		return Restaurant{}, fmt.Errorf("get restaurant by id: %w", err)
	}
	return rest, nil
}

func (r *PostgresRepository) Create(ctx context.Context, name, slug, currency, timezone string) (Restaurant, error) {
	var rest Restaurant
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO restaurants (name, slug, currency, timezone)
		VALUES ($1, $2, $3, $4)
		RETURNING id, name, slug, phone, address, currency, timezone, is_active, created_at, updated_at
	`, name, slug, currency, timezone).Scan(
		&rest.ID, &rest.Name, &rest.Slug, &rest.Phone, &rest.Address,
		&rest.Currency, &rest.Timezone, &rest.IsActive, &rest.CreatedAt, &rest.UpdatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return Restaurant{}, ErrConflict
		}
		return Restaurant{}, fmt.Errorf("create restaurant: %w", err)
	}
	return rest, nil
}

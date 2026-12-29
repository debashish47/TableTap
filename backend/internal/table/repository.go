package table

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
)

// Repository abstracts tenant-scoped dining table persistence.
type Repository interface {
	ListByRestaurant(ctx context.Context, restaurantID string) ([]Table, error)
	Create(ctx context.Context, restaurantID, tableNumber, displayName string, qrTokenHash []byte) (Table, error)
	Update(ctx context.Context, restaurantID, tableID string, tableNumber, displayName *string, isActive *bool) (Table, error)
	RegenerateQR(ctx context.Context, restaurantID, tableID string, qrTokenHash []byte) (Table, error)
	LookupPublicQR(ctx context.Context, qrTokenHash []byte) (PublicQRContext, error)
}

// PostgresRepository stores dining tables in PostgreSQL.
type PostgresRepository struct {
	db *sql.DB
}

// NewPostgresRepository constructs a PostgresRepository.
func NewPostgresRepository(db *sql.DB) *PostgresRepository {
	return &PostgresRepository{db: db}
}

func (r *PostgresRepository) ListByRestaurant(ctx context.Context, restaurantID string) ([]Table, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, restaurant_id, table_number, COALESCE(display_name, 'Table ' || table_number), is_active, created_at, updated_at
		FROM dining_tables
		WHERE restaurant_id = $1
		ORDER BY table_number ASC, created_at ASC
	`, restaurantID)
	if err != nil {
		return nil, fmt.Errorf("list tables: %w", err)
	}
	defer rows.Close()

	out := make([]Table, 0)
	for rows.Next() {
		var t Table
		if err := rows.Scan(&t.ID, &t.RestaurantID, &t.TableNumber, &t.DisplayName, &t.IsActive, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan table: %w", err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) Create(ctx context.Context, restaurantID, tableNumber, displayName string, qrTokenHash []byte) (Table, error) {
	var t Table
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO dining_tables (restaurant_id, table_number, display_name, qr_token_hash)
		VALUES ($1, $2, $3, $4)
		RETURNING id, restaurant_id, table_number, COALESCE(display_name, 'Table ' || table_number), is_active, created_at, updated_at
	`, restaurantID, tableNumber, displayName, qrTokenHash).Scan(
		&t.ID, &t.RestaurantID, &t.TableNumber, &t.DisplayName, &t.IsActive, &t.CreatedAt, &t.UpdatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return Table{}, ErrConflict
		}
		return Table{}, fmt.Errorf("create table: %w", err)
	}
	return t, nil
}

func (r *PostgresRepository) Update(ctx context.Context, restaurantID, tableID string, tableNumber, displayName *string, isActive *bool) (Table, error) {
	var t Table
	err := r.db.QueryRowContext(ctx, `
		UPDATE dining_tables
		SET table_number = COALESCE($3, table_number),
		    display_name = COALESCE($4, display_name),
		    is_active = COALESCE($5, is_active),
		    updated_at = NOW()
		WHERE id = $1 AND restaurant_id = $2
		RETURNING id, restaurant_id, table_number, COALESCE(display_name, 'Table ' || table_number), is_active, created_at, updated_at
	`, tableID, restaurantID, tableNumber, displayName, isActive).Scan(
		&t.ID, &t.RestaurantID, &t.TableNumber, &t.DisplayName, &t.IsActive, &t.CreatedAt, &t.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Table{}, ErrNotFound
	}
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return Table{}, ErrConflict
		}
		return Table{}, fmt.Errorf("update table: %w", err)
	}
	return t, nil
}

func (r *PostgresRepository) RegenerateQR(ctx context.Context, restaurantID, tableID string, qrTokenHash []byte) (Table, error) {
	var t Table
	err := r.db.QueryRowContext(ctx, `
		UPDATE dining_tables
		SET qr_token_hash = $3,
		    updated_at = NOW()
		WHERE id = $1 AND restaurant_id = $2
		RETURNING id, restaurant_id, table_number, COALESCE(display_name, 'Table ' || table_number), is_active, created_at, updated_at
	`, tableID, restaurantID, qrTokenHash).Scan(
		&t.ID, &t.RestaurantID, &t.TableNumber, &t.DisplayName, &t.IsActive, &t.CreatedAt, &t.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Table{}, ErrNotFound
	}
	if err != nil {
		return Table{}, fmt.Errorf("regenerate table qr: %w", err)
	}
	return t, nil
}

func (r *PostgresRepository) LookupPublicQR(ctx context.Context, qrTokenHash []byte) (PublicQRContext, error) {
	var out PublicQRContext
	err := r.db.QueryRowContext(ctx, `
		SELECT r.id, r.name, t.id, COALESCE(t.display_name, 'Table ' || t.table_number)
		FROM dining_tables t
		JOIN restaurants r ON r.id = t.restaurant_id
		WHERE t.qr_token_hash = $1
		  AND t.is_active = TRUE
		  AND r.is_active = TRUE
	`, qrTokenHash).Scan(
		&out.Restaurant.ID,
		&out.Restaurant.Name,
		&out.Table.ID,
		&out.Table.DisplayName,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return PublicQRContext{}, ErrNotFound
	}
	if err != nil {
		return PublicQRContext{}, fmt.Errorf("lookup public qr: %w", err)
	}
	out.OrderingAvailable = true
	return out, nil
}

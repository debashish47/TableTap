package menu

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
)

// Repository abstracts restaurant-scoped menu persistence.
type Repository interface {
	ListCategories(ctx context.Context, restaurantID string, activeOnly bool) ([]Category, error)
	CreateCategory(ctx context.Context, restaurantID, name string, displayOrder int) (Category, error)
	UpdateCategory(ctx context.Context, restaurantID, categoryID string, name *string, displayOrder *int, isActive *bool) (Category, error)

	ListItems(ctx context.Context, restaurantID string, includeUnavailable bool) ([]Item, error)
	CreateItem(ctx context.Context, restaurantID, categoryID, name, description string, priceMinor int64, currency string, imageURL *string, displayOrder int) (Item, error)
	UpdateItem(ctx context.Context, restaurantID, itemID string, categoryID, name, description *string, priceMinor *int64, imageURL *string, clearImage bool, displayOrder *int) (Item, error)
	SetItemAvailability(ctx context.Context, restaurantID, itemID string, isAvailable bool) (Item, error)
	GetItemDetail(ctx context.Context, restaurantID, itemID string, availableOnly bool) (Item, error)

	CreateCustomizationGroup(ctx context.Context, restaurantID, itemID, name, selectionType string, minSelect, maxSelect int, isRequired bool, displayOrder int) (CustomizationGroup, error)
	CreateCustomizationOption(ctx context.Context, restaurantID, groupID, name string, priceDeltaMinor int64, isAvailable bool, displayOrder int) (CustomizationOption, error)
	GetRestaurantCurrency(ctx context.Context, restaurantID string) (string, error)
}

// PostgresRepository stores menu data in PostgreSQL with strict tenant scoping on every query.
type PostgresRepository struct {
	db *sql.DB
}

// NewPostgresRepository constructs a PostgresRepository.
func NewPostgresRepository(db *sql.DB) *PostgresRepository {
	return &PostgresRepository{db: db}
}

func (r *PostgresRepository) GetRestaurantCurrency(ctx context.Context, restaurantID string) (string, error) {
	var currency string
	err := r.db.QueryRowContext(ctx, `SELECT currency FROM restaurants WHERE id = $1`, restaurantID).Scan(&currency)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("get restaurant currency: %w", err)
	}
	return currency, nil
}

func (r *PostgresRepository) ListCategories(ctx context.Context, restaurantID string, activeOnly bool) ([]Category, error) {
	query := `
		SELECT id, restaurant_id, name, display_order, is_active, created_at, updated_at
		FROM menu_categories
		WHERE restaurant_id = $1
	`
	if activeOnly {
		query += ` AND is_active = TRUE`
	}
	query += ` ORDER BY display_order ASC, name ASC`

	rows, err := r.db.QueryContext(ctx, query, restaurantID)
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	defer rows.Close()

	out := make([]Category, 0)
	for rows.Next() {
		var c Category
		if err := rows.Scan(&c.ID, &c.RestaurantID, &c.Name, &c.DisplayOrder, &c.IsActive, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan category: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) CreateCategory(ctx context.Context, restaurantID, name string, displayOrder int) (Category, error) {
	var c Category
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO menu_categories (restaurant_id, name, display_order)
		VALUES ($1, $2, $3)
		RETURNING id, restaurant_id, name, display_order, is_active, created_at, updated_at
	`, restaurantID, name, displayOrder).Scan(
		&c.ID, &c.RestaurantID, &c.Name, &c.DisplayOrder, &c.IsActive, &c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return Category{}, ErrConflict
		}
		return Category{}, fmt.Errorf("create category: %w", err)
	}
	return c, nil
}

func (r *PostgresRepository) UpdateCategory(ctx context.Context, restaurantID, categoryID string, name *string, displayOrder *int, isActive *bool) (Category, error) {
	var c Category
	err := r.db.QueryRowContext(ctx, `
		UPDATE menu_categories
		SET name = COALESCE($3, name),
		    display_order = COALESCE($4, display_order),
		    is_active = COALESCE($5, is_active),
		    updated_at = NOW()
		WHERE id = $1 AND restaurant_id = $2
		RETURNING id, restaurant_id, name, display_order, is_active, created_at, updated_at
	`, categoryID, restaurantID, name, displayOrder, isActive).Scan(
		&c.ID, &c.RestaurantID, &c.Name, &c.DisplayOrder, &c.IsActive, &c.CreatedAt, &c.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Category{}, ErrNotFound
	}
	if err != nil {
		if isUniqueViolation(err) {
			return Category{}, ErrConflict
		}
		return Category{}, fmt.Errorf("update category: %w", err)
	}
	return c, nil
}

func (r *PostgresRepository) ListItems(ctx context.Context, restaurantID string, includeUnavailable bool) ([]Item, error) {
	query := `
		SELECT id, restaurant_id, category_id, name, COALESCE(description, ''), base_price_minor, currency,
		       image_url, is_available, display_order, created_at, updated_at, archived_at
		FROM menu_items
		WHERE restaurant_id = $1 AND archived_at IS NULL
	`
	if !includeUnavailable {
		query += ` AND is_available = TRUE`
	}
	query += ` ORDER BY display_order ASC, name ASC`

	rows, err := r.db.QueryContext(ctx, query, restaurantID)
	if err != nil {
		return nil, fmt.Errorf("list menu items: %w", err)
	}
	defer rows.Close()

	out := make([]Item, 0)
	for rows.Next() {
		var it Item
		if err := rows.Scan(
			&it.ID, &it.RestaurantID, &it.CategoryID, &it.Name, &it.Description,
			&it.BasePriceMinor, &it.Currency, &it.ImageURL, &it.IsAvailable,
			&it.DisplayOrder, &it.CreatedAt, &it.UpdatedAt, &it.ArchivedAt,
		); err != nil {
			return nil, fmt.Errorf("scan menu item: %w", err)
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) CreateItem(ctx context.Context, restaurantID, categoryID, name, description string, priceMinor int64, currency string, imageURL *string, displayOrder int) (Item, error) {
	// Ensure category belongs to the authenticated restaurant.
	var exists bool
	if err := r.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM menu_categories WHERE id = $1 AND restaurant_id = $2)`, categoryID, restaurantID).Scan(&exists); err != nil {
		return Item{}, fmt.Errorf("verify category ownership: %w", err)
	}
	if !exists {
		return Item{}, ErrNotFound
	}

	var it Item
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO menu_items (restaurant_id, category_id, name, description, base_price_minor, currency, image_url, display_order)
		VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6, $7, $8)
		RETURNING id, restaurant_id, category_id, name, COALESCE(description, ''), base_price_minor, currency,
		          image_url, is_available, display_order, created_at, updated_at, archived_at
	`, restaurantID, categoryID, name, description, priceMinor, currency, imageURL, displayOrder).Scan(
		&it.ID, &it.RestaurantID, &it.CategoryID, &it.Name, &it.Description,
		&it.BasePriceMinor, &it.Currency, &it.ImageURL, &it.IsAvailable,
		&it.DisplayOrder, &it.CreatedAt, &it.UpdatedAt, &it.ArchivedAt,
	)
	if err != nil {
		return Item{}, fmt.Errorf("create menu item: %w", err)
	}
	return it, nil
}

func (r *PostgresRepository) UpdateItem(ctx context.Context, restaurantID, itemID string, categoryID, name, description *string, priceMinor *int64, imageURL *string, clearImage bool, displayOrder *int) (Item, error) {
	if categoryID != nil {
		var exists bool
		if err := r.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM menu_categories WHERE id = $1 AND restaurant_id = $2)`, *categoryID, restaurantID).Scan(&exists); err != nil {
			return Item{}, fmt.Errorf("verify category ownership: %w", err)
		}
		if !exists {
			return Item{}, ErrNotFound
		}
	}

	var it Item
	err := r.db.QueryRowContext(ctx, `
		UPDATE menu_items
		SET category_id = COALESCE($3, category_id),
		    name = COALESCE($4, name),
		    description = COALESCE(NULLIF($5, ''), description),
		    base_price_minor = COALESCE($6, base_price_minor),
		    image_url = CASE WHEN $8 THEN NULL ELSE COALESCE($7, image_url) END,
		    display_order = COALESCE($9, display_order),
		    updated_at = NOW()
		WHERE id = $1 AND restaurant_id = $2 AND archived_at IS NULL
		RETURNING id, restaurant_id, category_id, name, COALESCE(description, ''), base_price_minor, currency,
		          image_url, is_available, display_order, created_at, updated_at, archived_at
	`, itemID, restaurantID, categoryID, name, description, priceMinor, imageURL, clearImage, displayOrder).Scan(
		&it.ID, &it.RestaurantID, &it.CategoryID, &it.Name, &it.Description,
		&it.BasePriceMinor, &it.Currency, &it.ImageURL, &it.IsAvailable,
		&it.DisplayOrder, &it.CreatedAt, &it.UpdatedAt, &it.ArchivedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Item{}, ErrNotFound
	}
	if err != nil {
		return Item{}, fmt.Errorf("update menu item: %w", err)
	}
	return it, nil
}

func (r *PostgresRepository) SetItemAvailability(ctx context.Context, restaurantID, itemID string, isAvailable bool) (Item, error) {
	var it Item
	err := r.db.QueryRowContext(ctx, `
		UPDATE menu_items
		SET is_available = $3, updated_at = NOW()
		WHERE id = $1 AND restaurant_id = $2 AND archived_at IS NULL
		RETURNING id, restaurant_id, category_id, name, COALESCE(description, ''), base_price_minor, currency,
		          image_url, is_available, display_order, created_at, updated_at, archived_at
	`, itemID, restaurantID, isAvailable).Scan(
		&it.ID, &it.RestaurantID, &it.CategoryID, &it.Name, &it.Description,
		&it.BasePriceMinor, &it.Currency, &it.ImageURL, &it.IsAvailable,
		&it.DisplayOrder, &it.CreatedAt, &it.UpdatedAt, &it.ArchivedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Item{}, ErrNotFound
	}
	if err != nil {
		return Item{}, fmt.Errorf("set item availability: %w", err)
	}
	return it, nil
}

func (r *PostgresRepository) GetItemDetail(ctx context.Context, restaurantID, itemID string, availableOnly bool) (Item, error) {
	query := `
		SELECT id, restaurant_id, category_id, name, COALESCE(description, ''), base_price_minor, currency,
		       image_url, is_available, display_order, created_at, updated_at, archived_at
		FROM menu_items
		WHERE id = $1 AND restaurant_id = $2 AND archived_at IS NULL
	`
	if availableOnly {
		query += ` AND is_available = TRUE`
	}

	var it Item
	err := r.db.QueryRowContext(ctx, query, itemID, restaurantID).Scan(
		&it.ID, &it.RestaurantID, &it.CategoryID, &it.Name, &it.Description,
		&it.BasePriceMinor, &it.Currency, &it.ImageURL, &it.IsAvailable,
		&it.DisplayOrder, &it.CreatedAt, &it.UpdatedAt, &it.ArchivedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Item{}, ErrNotFound
	}
	if err != nil {
		return Item{}, fmt.Errorf("get item detail: %w", err)
	}

	groupRows, err := r.db.QueryContext(ctx, `
		SELECT id, menu_item_id, name, selection_type, min_select, max_select, is_required, display_order
		FROM customization_groups
		WHERE menu_item_id = $1 AND restaurant_id = $2
		ORDER BY display_order ASC, name ASC
	`, itemID, restaurantID)
	if err != nil {
		return Item{}, fmt.Errorf("list customization groups: %w", err)
	}
	defer groupRows.Close()

	groups := make([]CustomizationGroup, 0)
	groupPos := make(map[string]int)
	for groupRows.Next() {
		var g CustomizationGroup
		if err := groupRows.Scan(&g.ID, &g.MenuItemID, &g.Name, &g.SelectionType, &g.MinSelect, &g.MaxSelect, &g.IsRequired, &g.DisplayOrder); err != nil {
			return Item{}, fmt.Errorf("scan customization group: %w", err)
		}
		g.Options = make([]CustomizationOption, 0)
		groupPos[g.ID] = len(groups)
		groups = append(groups, g)
	}
	if err := groupRows.Err(); err != nil {
		return Item{}, err
	}

	if len(groups) > 0 {
		optQuery := `
			SELECT o.id, o.group_id, o.name, o.price_delta_minor, o.is_available, o.display_order
			FROM customization_options o
			JOIN customization_groups g ON g.id = o.group_id
			WHERE g.menu_item_id = $1 AND o.restaurant_id = $2
		`
		if availableOnly {
			optQuery += ` AND o.is_available = TRUE`
		}
		optQuery += ` ORDER BY o.display_order ASC, o.name ASC`

		optRows, err := r.db.QueryContext(ctx, optQuery, itemID, restaurantID)
		if err != nil {
			return Item{}, fmt.Errorf("list customization options: %w", err)
		}
		defer optRows.Close()

		for optRows.Next() {
			var o CustomizationOption
			if err := optRows.Scan(&o.ID, &o.GroupID, &o.Name, &o.PriceDeltaMinor, &o.IsAvailable, &o.DisplayOrder); err != nil {
				return Item{}, fmt.Errorf("scan customization option: %w", err)
			}
			if idx, ok := groupPos[o.GroupID]; ok {
				groups[idx].Options = append(groups[idx].Options, o)
			}
		}
		if err := optRows.Err(); err != nil {
			return Item{}, err
		}
	}

	it.CustomizationGroups = groups
	return it, nil
}

func (r *PostgresRepository) CreateCustomizationGroup(ctx context.Context, restaurantID, itemID, name, selectionType string, minSelect, maxSelect int, isRequired bool, displayOrder int) (CustomizationGroup, error) {
	var exists bool
	if err := r.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM menu_items WHERE id = $1 AND restaurant_id = $2 AND archived_at IS NULL)`, itemID, restaurantID).Scan(&exists); err != nil {
		return CustomizationGroup{}, fmt.Errorf("verify item ownership: %w", err)
	}
	if !exists {
		return CustomizationGroup{}, ErrNotFound
	}

	var g CustomizationGroup
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO customization_groups (restaurant_id, menu_item_id, name, selection_type, min_select, max_select, is_required, display_order)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, restaurant_id, menu_item_id, name, selection_type, min_select, max_select, is_required, display_order
	`, restaurantID, itemID, name, selectionType, minSelect, maxSelect, isRequired, displayOrder).Scan(
		&g.ID, &g.RestaurantID, &g.MenuItemID, &g.Name, &g.SelectionType, &g.MinSelect, &g.MaxSelect, &g.IsRequired, &g.DisplayOrder,
	)
	if err != nil {
		return CustomizationGroup{}, fmt.Errorf("create customization group: %w", err)
	}
	g.Options = make([]CustomizationOption, 0)
	return g, nil
}

func (r *PostgresRepository) CreateCustomizationOption(ctx context.Context, restaurantID, groupID, name string, priceDeltaMinor int64, isAvailable bool, displayOrder int) (CustomizationOption, error) {
	var exists bool
	if err := r.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM customization_groups WHERE id = $1 AND restaurant_id = $2)`, groupID, restaurantID).Scan(&exists); err != nil {
		return CustomizationOption{}, fmt.Errorf("verify group ownership: %w", err)
	}
	if !exists {
		return CustomizationOption{}, ErrNotFound
	}

	var o CustomizationOption
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO customization_options (restaurant_id, group_id, name, price_delta_minor, is_available, display_order)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, restaurant_id, group_id, name, price_delta_minor, is_available, display_order
	`, restaurantID, groupID, name, priceDeltaMinor, isAvailable, displayOrder).Scan(
		&o.ID, &o.RestaurantID, &o.GroupID, &o.Name, &o.PriceDeltaMinor, &o.IsAvailable, &o.DisplayOrder,
	)
	if err != nil {
		return CustomizationOption{}, fmt.Errorf("create customization option: %w", err)
	}
	return o, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

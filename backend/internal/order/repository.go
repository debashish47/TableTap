package order

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/tabletap/backend/internal/menu"
	"github.com/tabletap/backend/internal/staff"
)

// Repository abstracts transactional order persistence.
type Repository interface {
	PlaceOrderTx(ctx context.Context, customerID string, in PlaceOrderInput, taxBPS int64) (Order, bool, error)
	GetByIDForCustomer(ctx context.Context, customerID, orderID string) (Order, error)
	ListByCustomer(ctx context.Context, customerID string, limit int) ([]Order, error)
	ListForStaff(ctx context.Context, restaurantID, statusFilter, tableSessionID string, limit int) ([]Order, error)
	TransitionStatusTx(ctx context.Context, p staff.Principal, orderID, toStatus, reason string) (Order, string, error)
}

// PostgresRepository persists orders, snapshots, and status history in PostgreSQL.
type PostgresRepository struct {
	db *sql.DB
}

// NewPostgresRepository constructs a PostgresRepository.
func NewPostgresRepository(db *sql.DB) *PostgresRepository {
	return &PostgresRepository{db: db}
}

func (r *PostgresRepository) PlaceOrderTx(ctx context.Context, customerID string, in PlaceOrderInput, taxBPS int64) (Order, bool, error) {
	// Fast path replay if the same customer already submitted this idempotency key.
	if existing, err := r.getByIdempotencyKey(ctx, customerID, in.IdempotencyKey); err == nil {
		return existing, true, nil
	} else if !errors.Is(err, ErrNotFound) {
		return Order{}, false, err
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Order{}, false, fmt.Errorf("begin place order tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Verify active table session and active customer membership inside the transaction.
	var restID, currency, tableDisplay string
	err = tx.QueryRowContext(ctx, `
		SELECT ts.restaurant_id, r.currency, COALESCE(t.display_name, 'Table ' || t.table_number)
		FROM table_sessions ts
		JOIN table_session_members m ON m.table_session_id = ts.id
		JOIN dining_tables t ON t.id = ts.table_id
		JOIN restaurants r ON r.id = ts.restaurant_id
		WHERE ts.id = $1
		  AND m.customer_id = $2
		  AND m.revoked_at IS NULL
		  AND ts.status = 'ACTIVE'
		  AND r.is_active = TRUE
		FOR UPDATE OF ts
	`, in.TableSessionID, customerID).Scan(&restID, &currency, &tableDisplay)
	if errors.Is(err, sql.ErrNoRows) {
		return Order{}, false, ErrSessionInactive
	}
	if err != nil {
		return Order{}, false, fmt.Errorf("verify table session membership: %w", err)
	}

	type preparedItem struct {
		menuItemID string
		name       string
		quantity   int
		baseMinor  int64
		deltaMinor int64
		finalUnit  int64
		lineTotal  int64
		note       string
		options    []menu.SelectedOption
	}

	prepared := make([]preparedItem, 0, len(in.Items))
	lineTotals := make([]int64, 0, len(in.Items))

	for _, reqItem := range in.Items {
		var name string
		var basePrice int64
		var isAvailable bool
		err := tx.QueryRowContext(ctx, `
			SELECT name, base_price_minor, is_available
			FROM menu_items
			WHERE id = $1 AND restaurant_id = $2 AND archived_at IS NULL
			FOR SHARE
		`, reqItem.MenuItemID, restID).Scan(&name, &basePrice, &isAvailable)
		if errors.Is(err, sql.ErrNoRows) {
			return Order{}, false, ErrItemUnavailable
		}
		if err != nil {
			return Order{}, false, fmt.Errorf("load menu item: %w", err)
		}
		if !isAvailable {
			return Order{}, false, ErrItemUnavailable
		}

		groups, err := loadItemGroupsTx(ctx, tx, restID, reqItem.MenuItemID)
		if err != nil {
			return Order{}, false, err
		}

		selectedOpts, deltaSum, err := menu.ValidateCustomizationSelections(groups, reqItem.SelectedOptionIDs)
		if err != nil {
			return Order{}, false, fmt.Errorf("%w: %s", ErrValidation, err.Error())
		}

		finalUnit := basePrice + deltaSum
		lineTotal := finalUnit * int64(reqItem.Quantity)
		lineTotals = append(lineTotals, lineTotal)
		prepared = append(prepared, preparedItem{
			menuItemID: reqItem.MenuItemID,
			name:       name,
			quantity:   reqItem.Quantity,
			baseMinor:  basePrice,
			deltaMinor: deltaSum,
			finalUnit:  finalUnit,
			lineTotal:  lineTotal,
			note:       reqItem.SpecialInstructions,
			options:    selectedOpts,
		})
	}

	totals := ComputeTotals(lineTotals, taxBPS)

	var orderNumber int64
	err = tx.QueryRowContext(ctx, `
		INSERT INTO restaurant_order_counters (restaurant_id, last_order_number)
		VALUES ($1, 1001)
		ON CONFLICT (restaurant_id)
		DO UPDATE SET last_order_number = restaurant_order_counters.last_order_number + 1
		RETURNING last_order_number
	`, restID).Scan(&orderNumber)
	if err != nil {
		return Order{}, false, fmt.Errorf("allocate order number: %w", err)
	}

	var ord Order
	err = tx.QueryRowContext(ctx, `
		INSERT INTO orders (
			restaurant_id, table_session_id, customer_id, order_number, status, currency,
			subtotal_minor, tax_minor, service_charge_minor, discount_minor, total_minor,
			idempotency_key, special_instructions
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 0, 0, $9, $10, NULLIF($11, ''))
		ON CONFLICT (customer_id, idempotency_key) DO NOTHING
		RETURNING id, restaurant_id, table_session_id, customer_id, order_number, status, currency,
		          subtotal_minor, tax_minor, service_charge_minor, discount_minor, total_minor,
		          COALESCE(special_instructions, ''), created_at, updated_at
	`,
		restID, in.TableSessionID, customerID, orderNumber, StatusPlaced, currency,
		totals.SubtotalMinor, totals.TaxMinor, totals.TotalMinor,
		in.IdempotencyKey, in.SpecialInstructions,
	).Scan(
		&ord.ID, &ord.RestaurantID, &ord.TableSessionID, &ord.CustomerID, &ord.OrderNumber, &ord.Status, &ord.Currency,
		&ord.SubtotalMinor, &ord.TaxMinor, &ord.ServiceChargeMinor, &ord.DiscountMinor, &ord.TotalMinor,
		&ord.SpecialInstructions, &ord.CreatedAt, &ord.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		// Concurrent duplicate won the unique constraint — rollback counter bump and return original order.
		_ = tx.Rollback()
		existing, fetchErr := r.getByIdempotencyKey(ctx, customerID, in.IdempotencyKey)
		if fetchErr != nil {
			return Order{}, false, fetchErr
		}
		return existing, true, nil
	}
	if err != nil {
		return Order{}, false, fmt.Errorf("insert order: %w", err)
	}
	ord.TableDisplayName = tableDisplay
	ord.Items = make([]OrderItem, 0, len(prepared))

	for _, pItem := range prepared {
		var oi OrderItem
		menuItemID := pItem.menuItemID
		oi.MenuItemID = &menuItemID
		err := tx.QueryRowContext(ctx, `
			INSERT INTO order_items (
				order_id, menu_item_id, item_name_snapshot, quantity,
				base_unit_price_minor, customization_total_minor, final_unit_price_minor, line_total_minor,
				special_instructions
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NULLIF($9, ''))
			RETURNING id
		`, ord.ID, pItem.menuItemID, pItem.name, pItem.quantity,
			pItem.baseMinor, pItem.deltaMinor, pItem.finalUnit, pItem.lineTotal, pItem.note,
		).Scan(&oi.ID)
		if err != nil {
			return Order{}, false, fmt.Errorf("insert order item: %w", err)
		}
		oi.ItemNameSnapshot = pItem.name
		oi.Quantity = pItem.quantity
		oi.BaseUnitPriceMinor = pItem.baseMinor
		oi.CustomizationTotalMinor = pItem.deltaMinor
		oi.FinalUnitPriceMinor = pItem.finalUnit
		oi.LineTotalMinor = pItem.lineTotal
		oi.SpecialInstructions = pItem.note
		oi.Options = make([]OrderItemOption, 0, len(pItem.options))

		for _, opt := range pItem.options {
			var oio OrderItemOption
			optID := opt.Option.ID
			oio.OptionID = &optID
			if err := tx.QueryRowContext(ctx, `
				INSERT INTO order_item_options (
					order_item_id, option_id, group_name_snapshot, option_name_snapshot, price_delta_minor_snapshot
				) VALUES ($1, $2, $3, $4, $5)
				RETURNING id
			`, oi.ID, optID, opt.GroupName, opt.Option.Name, opt.Option.PriceDeltaMinor).Scan(&oio.ID); err != nil {
				return Order{}, false, fmt.Errorf("insert order item option: %w", err)
			}
			oio.GroupNameSnapshot = opt.GroupName
			oio.OptionNameSnapshot = opt.Option.Name
			oio.PriceDeltaMinorSnapshot = opt.Option.PriceDeltaMinor
			oi.Options = append(oi.Options, oio)
		}

		ord.Items = append(ord.Items, oi)
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO order_status_history (order_id, from_status, to_status, changed_by_customer_id)
		VALUES ($1, NULL, $2, $3)
	`, ord.ID, StatusPlaced, customerID); err != nil {
		return Order{}, false, fmt.Errorf("insert initial order status history: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return Order{}, false, fmt.Errorf("commit place order tx: %w", err)
	}
	return ord, false, nil
}

func (r *PostgresRepository) GetByIDForCustomer(ctx context.Context, customerID, orderID string) (Order, error) {
	var ord Order
	err := r.db.QueryRowContext(ctx, `
		SELECT o.id, o.restaurant_id, o.table_session_id, COALESCE(t.display_name, 'Table ' || t.table_number),
		       o.order_number, o.status, o.currency,
		       o.subtotal_minor, o.tax_minor, o.service_charge_minor, o.discount_minor, o.total_minor,
		       COALESCE(o.special_instructions, ''), COALESCE(o.rejection_reason, ''), o.created_at, o.updated_at
		FROM orders o
		JOIN table_sessions ts ON ts.id = o.table_session_id
		JOIN dining_tables t ON t.id = ts.table_id
		WHERE o.id = $1 AND o.customer_id = $2
	`, orderID, customerID).Scan(
		&ord.ID, &ord.RestaurantID, &ord.TableSessionID, &ord.TableDisplayName,
		&ord.OrderNumber, &ord.Status, &ord.Currency,
		&ord.SubtotalMinor, &ord.TaxMinor, &ord.ServiceChargeMinor, &ord.DiscountMinor, &ord.TotalMinor,
		&ord.SpecialInstructions, &ord.RejectionReason, &ord.CreatedAt, &ord.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Order{}, ErrNotFound
	}
	if err != nil {
		return Order{}, fmt.Errorf("get order: %w", err)
	}
	items, err := r.loadOrderItems(ctx, ord.ID)
	if err != nil {
		return Order{}, err
	}
	ord.Items = items
	return ord, nil
}

func (r *PostgresRepository) ListByCustomer(ctx context.Context, customerID string, limit int) ([]Order, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT o.id, o.restaurant_id, o.table_session_id, COALESCE(t.display_name, 'Table ' || t.table_number),
		       o.order_number, o.status, o.currency,
		       o.subtotal_minor, o.tax_minor, o.service_charge_minor, o.discount_minor, o.total_minor,
		       COALESCE(o.special_instructions, ''), COALESCE(o.rejection_reason, ''), o.created_at, o.updated_at
		FROM orders o
		JOIN table_sessions ts ON ts.id = o.table_session_id
		JOIN dining_tables t ON t.id = ts.table_id
		WHERE o.customer_id = $1
		ORDER BY o.created_at DESC
		LIMIT $2
	`, customerID, limit)
	if err != nil {
		return nil, fmt.Errorf("list customer orders: %w", err)
	}
	defer rows.Close()

	orders := make([]Order, 0)
	for rows.Next() {
		var ord Order
		if err := rows.Scan(
			&ord.ID, &ord.RestaurantID, &ord.TableSessionID, &ord.TableDisplayName,
			&ord.OrderNumber, &ord.Status, &ord.Currency,
			&ord.SubtotalMinor, &ord.TaxMinor, &ord.ServiceChargeMinor, &ord.DiscountMinor, &ord.TotalMinor,
			&ord.SpecialInstructions, &ord.RejectionReason, &ord.CreatedAt, &ord.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan customer order: %w", err)
		}
		orders = append(orders, ord)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range orders {
		items, err := r.loadOrderItems(ctx, orders[i].ID)
		if err != nil {
			return nil, err
		}
		orders[i].Items = items
	}
	return orders, nil
}

// ListForStaff returns tenant-scoped orders without customer DOB or raw phone numbers.
func (r *PostgresRepository) ListForStaff(ctx context.Context, restaurantID, statusFilter, tableSessionID string, limit int) ([]Order, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}

	args := []any{restaurantID}
	query := `
		SELECT o.id, o.restaurant_id, o.table_session_id, COALESCE(t.display_name, 'Table ' || t.table_number),
		       o.order_number, o.status, o.currency,
		       o.subtotal_minor, o.tax_minor, o.service_charge_minor, o.discount_minor, o.total_minor,
		       COALESCE(o.special_instructions, ''), COALESCE(o.rejection_reason, ''), o.created_at, o.updated_at
		FROM orders o
		JOIN table_sessions ts ON ts.id = o.table_session_id
		JOIN dining_tables t ON t.id = ts.table_id
		WHERE o.restaurant_id = $1
	`
	if statusFilter != "" {
		args = append(args, statusFilter)
		query += fmt.Sprintf(" AND o.status = $%d", len(args))
	}
	if tableSessionID != "" {
		args = append(args, tableSessionID)
		query += fmt.Sprintf(" AND o.table_session_id = $%d", len(args))
	}
	args = append(args, limit)
	query += fmt.Sprintf(" ORDER BY o.created_at ASC LIMIT $%d", len(args))

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list staff orders: %w", err)
	}
	defer rows.Close()

	orders := make([]Order, 0)
	for rows.Next() {
		var ord Order
		if err := rows.Scan(
			&ord.ID, &ord.RestaurantID, &ord.TableSessionID, &ord.TableDisplayName,
			&ord.OrderNumber, &ord.Status, &ord.Currency,
			&ord.SubtotalMinor, &ord.TaxMinor, &ord.ServiceChargeMinor, &ord.DiscountMinor, &ord.TotalMinor,
			&ord.SpecialInstructions, &ord.RejectionReason, &ord.CreatedAt, &ord.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan staff order: %w", err)
		}
		orders = append(orders, ord)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range orders {
		items, err := r.loadOrderItems(ctx, orders[i].ID)
		if err != nil {
			return nil, err
		}
		orders[i].Items = items
	}
	return orders, nil
}

// TransitionStatusTx locks the order row, validates the transition and role, persists the update,
// and appends an order_status_history entry atomically.
func (r *PostgresRepository) TransitionStatusTx(ctx context.Context, p staff.Principal, orderID, toStatus, reason string) (Order, string, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Order{}, "", fmt.Errorf("begin status transition tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var currentStatus string
	err = tx.QueryRowContext(ctx, `
		SELECT status FROM orders
		WHERE id = $1 AND restaurant_id = $2
		FOR UPDATE
	`, orderID, p.RestaurantID).Scan(&currentStatus)
	if errors.Is(err, sql.ErrNoRows) {
		return Order{}, "", ErrNotFound
	}
	if err != nil {
		return Order{}, "", fmt.Errorf("lock order: %w", err)
	}

	if err := ValidateTransition(p.Role, currentStatus, toStatus, reason); err != nil {
		return Order{}, "", err
	}

	trimmedReason := strings.TrimSpace(reason)
	var rejectionPtr *string
	if toStatus == StatusRejected && trimmedReason != "" {
		rejectionPtr = &trimmedReason
	}
	var ord Order
	err = tx.QueryRowContext(ctx, `
		UPDATE orders
		SET status = $3,
		    rejection_reason = COALESCE($4, rejection_reason),
		    updated_at = NOW()
		WHERE id = $1 AND restaurant_id = $2
		RETURNING id, restaurant_id, table_session_id, customer_id, order_number, status, currency,
		          subtotal_minor, tax_minor, service_charge_minor, discount_minor, total_minor,
		          COALESCE(special_instructions, ''), COALESCE(rejection_reason, ''), created_at, updated_at
	`, orderID, p.RestaurantID, toStatus, rejectionPtr).Scan(
		&ord.ID, &ord.RestaurantID, &ord.TableSessionID, &ord.CustomerID, &ord.OrderNumber, &ord.Status, &ord.Currency,
		&ord.SubtotalMinor, &ord.TaxMinor, &ord.ServiceChargeMinor, &ord.DiscountMinor, &ord.TotalMinor,
		&ord.SpecialInstructions, &ord.RejectionReason, &ord.CreatedAt, &ord.UpdatedAt,
	)
	if err != nil {
		return Order{}, "", fmt.Errorf("update order status: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO order_status_history (order_id, from_status, to_status, changed_by_staff_id, reason)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''))
	`, ord.ID, currentStatus, toStatus, p.StaffUserID, trimmedReason); err != nil {
		return Order{}, "", fmt.Errorf("insert order status history: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return Order{}, "", fmt.Errorf("commit status transition tx: %w", err)
	}

	items, err := r.loadOrderItems(ctx, ord.ID)
	if err != nil {
		return Order{}, "", err
	}
	ord.Items = items
	return ord, currentStatus, nil
}

func (r *PostgresRepository) getByIdempotencyKey(ctx context.Context, customerID, key string) (Order, error) {
	var orderID string
	err := r.db.QueryRowContext(ctx, `
		SELECT id FROM orders WHERE customer_id = $1 AND idempotency_key = $2
	`, customerID, key).Scan(&orderID)
	if errors.Is(err, sql.ErrNoRows) {
		return Order{}, ErrNotFound
	}
	if err != nil {
		return Order{}, fmt.Errorf("lookup idempotent order: %w", err)
	}
	return r.GetByIDForCustomer(ctx, customerID, orderID)
}

func (r *PostgresRepository) loadOrderItems(ctx context.Context, orderID string) ([]OrderItem, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, menu_item_id, item_name_snapshot, quantity,
		       base_unit_price_minor, customization_total_minor, final_unit_price_minor, line_total_minor,
		       COALESCE(special_instructions, '')
		FROM order_items
		WHERE order_id = $1
		ORDER BY id ASC
	`, orderID)
	if err != nil {
		return nil, fmt.Errorf("load order items: %w", err)
	}
	defer rows.Close()

	items := make([]OrderItem, 0)
	pos := make(map[string]int)
	for rows.Next() {
		var oi OrderItem
		if err := rows.Scan(
			&oi.ID, &oi.MenuItemID, &oi.ItemNameSnapshot, &oi.Quantity,
			&oi.BaseUnitPriceMinor, &oi.CustomizationTotalMinor, &oi.FinalUnitPriceMinor, &oi.LineTotalMinor,
			&oi.SpecialInstructions,
		); err != nil {
			return nil, fmt.Errorf("scan order item: %w", err)
		}
		oi.Options = make([]OrderItemOption, 0)
		pos[oi.ID] = len(items)
		items = append(items, oi)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(items) == 0 {
		return items, nil
	}

	optRows, err := r.db.QueryContext(ctx, `
		SELECT oio.id, oio.order_item_id, oio.option_id, oio.group_name_snapshot, oio.option_name_snapshot, oio.price_delta_minor_snapshot
		FROM order_item_options oio
		JOIN order_items oi ON oi.id = oio.order_item_id
		WHERE oi.order_id = $1
		ORDER BY oio.id ASC
	`, orderID)
	if err != nil {
		return nil, fmt.Errorf("load order item options: %w", err)
	}
	defer optRows.Close()

	for optRows.Next() {
		var oio OrderItemOption
		var itemID string
		if err := optRows.Scan(&oio.ID, &itemID, &oio.OptionID, &oio.GroupNameSnapshot, &oio.OptionNameSnapshot, &oio.PriceDeltaMinorSnapshot); err != nil {
			return nil, fmt.Errorf("scan order item option: %w", err)
		}
		if idx, ok := pos[itemID]; ok {
			items[idx].Options = append(items[idx].Options, oio)
		}
	}
	return items, optRows.Err()
}

func loadItemGroupsTx(ctx context.Context, tx *sql.Tx, restaurantID, itemID string) ([]menu.CustomizationGroup, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT id, menu_item_id, name, selection_type, min_select, max_select, is_required, display_order
		FROM customization_groups
		WHERE menu_item_id = $1 AND restaurant_id = $2
		ORDER BY display_order ASC
	`, itemID, restaurantID)
	if err != nil {
		return nil, fmt.Errorf("load item customization groups: %w", err)
	}
	defer rows.Close()

	groups := make([]menu.CustomizationGroup, 0)
	pos := make(map[string]int)
	for rows.Next() {
		var g menu.CustomizationGroup
		if err := rows.Scan(&g.ID, &g.MenuItemID, &g.Name, &g.SelectionType, &g.MinSelect, &g.MaxSelect, &g.IsRequired, &g.DisplayOrder); err != nil {
			return nil, err
		}
		g.Options = make([]menu.CustomizationOption, 0)
		pos[g.ID] = len(groups)
		groups = append(groups, g)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(groups) == 0 {
		return groups, nil
	}

	optRows, err := tx.QueryContext(ctx, `
		SELECT o.id, o.group_id, o.name, o.price_delta_minor, o.is_available, o.display_order
		FROM customization_options o
		JOIN customization_groups g ON g.id = o.group_id
		WHERE g.menu_item_id = $1 AND o.restaurant_id = $2
		ORDER BY o.display_order ASC
		FOR SHARE OF o
	`, itemID, restaurantID)
	if err != nil {
		return nil, fmt.Errorf("load item customization options: %w", err)
	}
	defer optRows.Close()

	for optRows.Next() {
		var o menu.CustomizationOption
		if err := optRows.Scan(&o.ID, &o.GroupID, &o.Name, &o.PriceDeltaMinor, &o.IsAvailable, &o.DisplayOrder); err != nil {
			return nil, err
		}
		if idx, ok := pos[o.GroupID]; ok {
			groups[idx].Options = append(groups[idx].Options, o)
		}
	}
	return groups, optRows.Err()
}

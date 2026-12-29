package order

import (
	"context"
	"fmt"
	"strings"
	"unicode"

	"github.com/tabletap/backend/internal/identity"
	"github.com/tabletap/backend/internal/platform/audit"
	"github.com/tabletap/backend/internal/staff"
)

// Service enforces validation, idempotency, ownership, and server-side pricing for orders.
type Service struct {
	repo   Repository
	audit  audit.Recorder
	taxBPS int64
}

// NewService constructs an order Service using integer basis points for tax (default 500 = 5%).
func NewService(repo Repository, auditor audit.Recorder, taxBPS int64) *Service {
	if taxBPS < 0 {
		taxBPS = DefaultTaxBPS
	}
	return &Service{
		repo:   repo,
		audit:  auditor,
		taxBPS: taxBPS,
	}
}

func (s *Service) PlaceOrder(ctx context.Context, cust identity.Principal, in PlaceOrderInput) (Order, bool, error) {
	if !isSafeUUID(in.TableSessionID) {
		return Order{}, false, fmt.Errorf("%w: invalid table_session_id", ErrValidation)
	}
	key := strings.TrimSpace(in.IdempotencyKey)
	if len(key) < 8 || len(key) > 100 || !isSafeIdempotencyKey(key) {
		return Order{}, false, fmt.Errorf("%w: Idempotency-Key header must be 8-100 safe ASCII characters", ErrValidation)
	}
	if len(in.Items) == 0 || len(in.Items) > MaxItemsPerOrder {
		return Order{}, false, fmt.Errorf("%w: order must contain between 1 and %d items", ErrValidation, MaxItemsPerOrder)
	}

	note, err := sanitizeNote(in.SpecialInstructions, MaxNoteLength)
	if err != nil {
		return Order{}, false, fmt.Errorf("%w: %s", ErrValidation, err.Error())
	}
	in.IdempotencyKey = key
	in.SpecialInstructions = note

	cleaned := make([]PlaceOrderItemInput, len(in.Items))
	for i, it := range in.Items {
		if !isSafeUUID(it.MenuItemID) {
			return Order{}, false, fmt.Errorf("%w: invalid menu_item_id", ErrValidation)
		}
		if it.Quantity <= 0 || it.Quantity > MaxQuantityPerRow {
			return Order{}, false, fmt.Errorf("%w: quantity must be between 1 and %d", ErrValidation, MaxQuantityPerRow)
		}
		itemNote, err := sanitizeNote(it.SpecialInstructions, MaxNoteLength)
		if err != nil {
			return Order{}, false, fmt.Errorf("%w: %s", ErrValidation, err.Error())
		}
		for _, optID := range it.SelectedOptionIDs {
			if !isSafeUUID(optID) {
				return Order{}, false, fmt.Errorf("%w: invalid selected option id", ErrValidation)
			}
		}
		cleaned[i] = PlaceOrderItemInput{
			MenuItemID:          it.MenuItemID,
			Quantity:            it.Quantity,
			SelectedOptionIDs:   it.SelectedOptionIDs,
			SpecialInstructions: itemNote,
		}
	}
	in.Items = cleaned

	ord, replayed, err := s.repo.PlaceOrderTx(ctx, cust.CustomerID, in, s.taxBPS)
	if err != nil {
		return Order{}, false, err
	}

	if !replayed && s.audit != nil {
		targetType := "order"
		s.audit.Record(ctx, audit.Event{
			RestaurantID: &ord.RestaurantID,
			ActorType:    audit.ActorCustomer,
			ActorID:      &cust.CustomerID,
			Action:       "order.placed",
			TargetType:   &targetType,
			TargetID:     &ord.ID,
			RequestID:    in.RequestID,
			Outcome:      audit.OutcomeSuccess,
			Metadata: map[string]any{
				"order_number": ord.OrderNumber,
				"total_minor":  ord.TotalMinor,
			},
		})
	}
	return ord, replayed, nil
}

func (s *Service) GetOrderForCustomer(ctx context.Context, cust identity.Principal, orderID string) (Order, error) {
	if !isSafeUUID(orderID) {
		return Order{}, ErrNotFound
	}
	return s.repo.GetByIDForCustomer(ctx, cust.CustomerID, orderID)
}

func (s *Service) ListCustomerOrders(ctx context.Context, cust identity.Principal, limit int) ([]Order, error) {
	return s.repo.ListByCustomer(ctx, cust.CustomerID, limit)
}

func (s *Service) ListStaffOrders(ctx context.Context, p staff.Principal, statusFilter, tableSessionID string, limit int) ([]Order, error) {
	if !p.Role.IsValid() {
		return nil, ErrForbidden
	}
	status := strings.ToUpper(strings.TrimSpace(statusFilter))
	if status != "" {
		switch status {
		case StatusPlaced, StatusAccepted, StatusPreparing, StatusReady, StatusServed, StatusRejected, StatusCancelled:
		default:
			return nil, fmt.Errorf("%w: unknown status filter", ErrValidation)
		}
	}
	sessionID := strings.TrimSpace(tableSessionID)
	if sessionID != "" && !isSafeUUID(sessionID) {
		return nil, fmt.Errorf("%w: invalid table_session_id", ErrValidation)
	}
	return s.repo.ListForStaff(ctx, p.RestaurantID, status, sessionID, limit)
}

func (s *Service) TransitionOrderStatus(ctx context.Context, p staff.Principal, orderID, toStatus, reason, requestID string) (Order, error) {
	if !isSafeUUID(orderID) {
		return Order{}, ErrNotFound
	}
	target := strings.ToUpper(strings.TrimSpace(toStatus))
	trimmedReason, err := sanitizeNote(reason, MaxNoteLength)
	if err != nil {
		return Order{}, fmt.Errorf("%w: %s", ErrValidation, err.Error())
	}

	ord, fromStatus, err := s.repo.TransitionStatusTx(ctx, p, orderID, target, trimmedReason)
	if err != nil {
		return Order{}, err
	}

	if s.audit != nil {
		targetType := "order"
		s.audit.Record(ctx, audit.Event{
			RestaurantID: &p.RestaurantID,
			ActorType:    audit.ActorStaff,
			ActorID:      &p.StaffUserID,
			Action:       "order.status_changed",
			TargetType:   &targetType,
			TargetID:     &ord.ID,
			RequestID:    requestID,
			Outcome:      audit.OutcomeSuccess,
			Metadata: map[string]any{
				"from_status":  fromStatus,
				"to_status":    target,
				"order_number": ord.OrderNumber,
			},
		})
	}
	return ord, nil
}

func sanitizeNote(raw string, maxLen int) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) > maxLen {
		return "", fmt.Errorf("special instructions must be at most %d characters", maxLen)
	}
	for _, r := range trimmed {
		if unicode.IsControl(r) && r != '\n' {
			return "", fmt.Errorf("special instructions must not contain control characters")
		}
	}
	return trimmed, nil
}

func isSafeIdempotencyKey(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == ':'
		if !ok {
			return false
		}
	}
	return true
}

func isSafeUUID(id string) bool {
	if len(id) == 0 || len(id) > 64 {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isHex && c != '-' {
			return false
		}
	}
	return true
}

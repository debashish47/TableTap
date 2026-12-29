package table

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/tabletap/backend/internal/platform/audit"
	"github.com/tabletap/backend/internal/platform/security"
	"github.com/tabletap/backend/internal/staff"
)

// Service encapsulates dining table CRUD and opaque QR token management.
type Service struct {
	repo  Repository
	audit audit.Recorder
}

// NewService constructs a table Service.
func NewService(repo Repository, auditor audit.Recorder) *Service {
	return &Service{
		repo:  repo,
		audit: auditor,
	}
}

// List returns dining tables strictly scoped to the caller's restaurant.
func (s *Service) List(ctx context.Context, principal staff.Principal) ([]Table, error) {
	if !principal.Role.IsValid() {
		return nil, ErrForbidden
	}
	return s.repo.ListByRestaurant(ctx, principal.RestaurantID)
}

// CreateInput carries attributes for creating a new dining table.
type CreateInput struct {
	TableNumber string
	DisplayName string
	RequestID   string
}

// Create creates a dining table inside principal.RestaurantID and mints a one-time opaque QR token.
func (s *Service) Create(ctx context.Context, principal staff.Principal, in CreateInput) (QRGeneratedResult, error) {
	if principal.Role != staff.RoleAdmin {
		return QRGeneratedResult{}, ErrForbidden
	}

	tableNumber, err := sanitizeLabel(in.TableNumber, 30, "table_number")
	if err != nil {
		return QRGeneratedResult{}, fmt.Errorf("%w: %s", ErrValidation, err.Error())
	}

	displayName := strings.TrimSpace(in.DisplayName)
	if displayName == "" {
		displayName = "Table " + tableNumber
	} else {
		displayName, err = sanitizeLabel(displayName, 60, "display_name")
		if err != nil {
			return QRGeneratedResult{}, fmt.Errorf("%w: %s", ErrValidation, err.Error())
		}
	}

	rawQR, qrHash, err := security.GenerateOpaqueToken(32)
	if err != nil {
		return QRGeneratedResult{}, err
	}

	created, err := s.repo.Create(ctx, principal.RestaurantID, tableNumber, displayName, qrHash)
	if err != nil {
		return QRGeneratedResult{}, err
	}

	s.recordAudit(ctx, principal, "table.created", created.ID, in.RequestID, map[string]any{
		"table_number": created.TableNumber,
	})

	return QRGeneratedResult{
		Table:   created,
		QRToken: rawQR,
	}, nil
}

// UpdateInput carries mutable table attributes.
type UpdateInput struct {
	TableID     string
	TableNumber *string
	DisplayName *string
	IsActive    *bool
	RequestID   string
}

// Update edits a dining table strictly scoped to principal.RestaurantID.
func (s *Service) Update(ctx context.Context, principal staff.Principal, in UpdateInput) (Table, error) {
	if principal.Role != staff.RoleAdmin {
		return Table{}, ErrForbidden
	}
	if strings.TrimSpace(in.TableID) == "" {
		return Table{}, fmt.Errorf("%w: table id is required", ErrValidation)
	}
	if in.TableNumber == nil && in.DisplayName == nil && in.IsActive == nil {
		return Table{}, fmt.Errorf("%w: at least one field must be provided", ErrValidation)
	}

	var numberPtr, displayPtr *string
	if in.TableNumber != nil {
		v, err := sanitizeLabel(*in.TableNumber, 30, "table_number")
		if err != nil {
			return Table{}, fmt.Errorf("%w: %s", ErrValidation, err.Error())
		}
		numberPtr = &v
	}
	if in.DisplayName != nil {
		v, err := sanitizeLabel(*in.DisplayName, 60, "display_name")
		if err != nil {
			return Table{}, fmt.Errorf("%w: %s", ErrValidation, err.Error())
		}
		displayPtr = &v
	}

	updated, err := s.repo.Update(ctx, principal.RestaurantID, in.TableID, numberPtr, displayPtr, in.IsActive)
	if err != nil {
		return Table{}, err
	}

	meta := map[string]any{"table_number": updated.TableNumber}
	if in.IsActive != nil {
		meta["is_active"] = *in.IsActive
	}
	s.recordAudit(ctx, principal, "table.updated", updated.ID, in.RequestID, meta)
	return updated, nil
}

// RegenerateQR replaces a table's QR token hash, immediately invalidating the previous QR code.
func (s *Service) RegenerateQR(ctx context.Context, principal staff.Principal, tableID, requestID string) (QRGeneratedResult, error) {
	if principal.Role != staff.RoleAdmin {
		return QRGeneratedResult{}, ErrForbidden
	}
	if strings.TrimSpace(tableID) == "" {
		return QRGeneratedResult{}, fmt.Errorf("%w: table id is required", ErrValidation)
	}

	rawQR, qrHash, err := security.GenerateOpaqueToken(32)
	if err != nil {
		return QRGeneratedResult{}, err
	}

	updated, err := s.repo.RegenerateQR(ctx, principal.RestaurantID, tableID, qrHash)
	if err != nil {
		return QRGeneratedResult{}, err
	}

	s.recordAudit(ctx, principal, "table.qr_regenerated", updated.ID, requestID, map[string]any{
		"table_number": updated.TableNumber,
	})

	return QRGeneratedResult{
		Table:   updated,
		QRToken: rawQR,
	}, nil
}

// LookupPublicQR resolves an opaque QR token to safe restaurant/table display info.
func (s *Service) LookupPublicQR(ctx context.Context, rawToken string) (PublicQRContext, error) {
	trimmed := strings.TrimSpace(rawToken)
	if len(trimmed) < 16 || len(trimmed) > 128 {
		return PublicQRContext{}, ErrNotFound
	}
	return s.repo.LookupPublicQR(ctx, security.HashToken(trimmed))
}

func (s *Service) recordAudit(ctx context.Context, principal staff.Principal, action, targetID, requestID string, meta map[string]any) {
	if s.audit == nil {
		return
	}
	targetType := "dining_table"
	s.audit.Record(ctx, audit.Event{
		RestaurantID: &principal.RestaurantID,
		ActorType:    audit.ActorStaff,
		ActorID:      &principal.StaffUserID,
		Action:       action,
		TargetType:   &targetType,
		TargetID:     &targetID,
		RequestID:    requestID,
		Outcome:      audit.OutcomeSuccess,
		Metadata:     meta,
	})
}

func sanitizeLabel(raw string, maxLen int, field string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > maxLen {
		return "", fmt.Errorf("%s is required and must be at most %d characters", field, maxLen)
	}
	for _, r := range trimmed {
		if unicode.IsControl(r) {
			return "", errors.New(field + " must not contain control characters")
		}
	}
	return trimmed, nil
}

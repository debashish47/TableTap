package order

import (
	"errors"
	"testing"

	"github.com/tabletap/backend/internal/staff"
)

func TestValidateTransitionMatrix(t *testing.T) {
	// Valid happy path
	if err := ValidateTransition(staff.RoleKitchen, StatusPlaced, StatusAccepted, ""); err != nil {
		t.Fatalf("expected PLACED->ACCEPTED allowed for kitchen, got %v", err)
	}
	if err := ValidateTransition(staff.RoleKitchen, StatusAccepted, StatusPreparing, ""); err != nil {
		t.Fatalf("expected ACCEPTED->PREPARING allowed for kitchen, got %v", err)
	}
	if err := ValidateTransition(staff.RoleKitchen, StatusPreparing, StatusReady, ""); err != nil {
		t.Fatalf("expected PREPARING->READY allowed for kitchen, got %v", err)
	}
	if err := ValidateTransition(staff.RoleWaiter, StatusReady, StatusServed, ""); err != nil {
		t.Fatalf("expected READY->SERVED allowed for waiter, got %v", err)
	}

	// Rejection requires reason
	if err := ValidateTransition(staff.RoleKitchen, StatusPlaced, StatusRejected, "   "); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected rejection without reason to return ErrValidation, got %v", err)
	}
	if err := ValidateTransition(staff.RoleKitchen, StatusPlaced, StatusRejected, "Out of buns"); err != nil {
		t.Fatalf("expected rejection with reason allowed, got %v", err)
	}

	// Role restrictions
	if err := ValidateTransition(staff.RoleWaiter, StatusPlaced, StatusAccepted, ""); err != ErrForbidden {
		t.Fatalf("expected waiter blocked from accepting, got %v", err)
	}
	if err := ValidateTransition(staff.RoleKitchen, StatusReady, StatusServed, ""); err != ErrForbidden {
		t.Fatalf("expected kitchen blocked from marking served, got %v", err)
	}

	// Disallowed jumps and terminal states
	if err := ValidateTransition(staff.RoleKitchen, StatusPlaced, StatusReady, ""); err != ErrInvalidStatus {
		t.Fatalf("expected PLACED->READY blocked, got %v", err)
	}
	if err := ValidateTransition(staff.RoleWaiter, StatusServed, StatusReady, ""); err != ErrForbidden && err != ErrInvalidStatus {
		t.Fatalf("expected SERVED transition blocked, got %v", err)
	}
}

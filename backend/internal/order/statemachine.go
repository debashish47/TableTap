package order

import (
	"fmt"
	"strings"

	"github.com/tabletap/backend/internal/staff"
)

// ValidateTransition enforces the allowed order lifecycle and role authorization matrix.
func ValidateTransition(role staff.Role, fromStatus, toStatus, reason string) error {
	from := strings.ToUpper(strings.TrimSpace(fromStatus))
	to := strings.ToUpper(strings.TrimSpace(toStatus))
	trimmedReason := strings.TrimSpace(reason)

	if role == staff.RoleAdmin {
		// Admin may execute both kitchen and waiter lifecycle transitions.
	} else {
		switch to {
		case StatusAccepted, StatusPreparing, StatusReady, StatusRejected:
			if role != staff.RoleKitchen {
				return ErrForbidden
			}
		case StatusServed:
			if role != staff.RoleWaiter {
				return ErrForbidden
			}
		default:
			return ErrInvalidStatus
		}
	}

	switch from {
	case StatusPlaced:
		if to == StatusAccepted {
			return nil
		}
		if to == StatusRejected {
			if trimmedReason == "" {
				return fmt.Errorf("%w: rejection reason is required", ErrValidation)
			}
			return nil
		}
	case StatusAccepted:
		if to == StatusPreparing {
			return nil
		}
		if to == StatusRejected {
			if trimmedReason == "" {
				return fmt.Errorf("%w: rejection reason is required", ErrValidation)
			}
			return nil
		}
	case StatusPreparing:
		if to == StatusReady {
			return nil
		}
	case StatusReady:
		if to == StatusServed {
			return nil
		}
	}

	return ErrInvalidStatus
}

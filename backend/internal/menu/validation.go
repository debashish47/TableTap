package menu

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode"
)

const MaxPriceMinor int64 = 100_000_000 // ₹10,00,000.00 safety upper bound

// SanitizeLabel trims and rejects empty, oversized, or control-character strings.
func SanitizeLabel(raw string, maxLen int, field string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > maxLen {
		return "", fmt.Errorf("%s is required and must be at most %d characters", field, maxLen)
	}
	for _, r := range trimmed {
		if unicode.IsControl(r) {
			return "", fmt.Errorf("%s must not contain control characters", field)
		}
	}
	return trimmed, nil
}

// SanitizeDescription trims optional text and enforces length bounds.
func SanitizeDescription(raw string, maxLen int) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) > maxLen {
		return "", fmt.Errorf("description must be at most %d characters", maxLen)
	}
	for _, r := range trimmed {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return "", errors.New("description must not contain control characters")
		}
	}
	return trimmed, nil
}

// ValidateImageURL allows only empty or safe http/https URLs without embedded credentials.
func ValidateImageURL(raw string) (*string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	if len(trimmed) > 2048 {
		return nil, errors.New("image_url is too long")
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, errors.New("image_url must be a valid http or https URL")
	}
	if u.User != nil {
		return nil, errors.New("image_url must not contain credentials")
	}
	return &trimmed, nil
}

// ValidateSelectionRules enforces consistent single/multiple min/max/required configuration.
func ValidateSelectionRules(selectionType string, minSelect, maxSelect int, isRequired bool) error {
	switch selectionType {
	case SelectionSingle, SelectionMultiple:
	default:
		return errors.New("selection_type must be SINGLE or MULTIPLE")
	}
	if minSelect < 0 {
		return errors.New("min_select must be non-negative")
	}
	if maxSelect < 1 || maxSelect < minSelect {
		return errors.New("max_select must be at least 1 and >= min_select")
	}
	if selectionType == SelectionSingle && maxSelect != 1 {
		return errors.New("SINGLE selection groups must have max_select equal to 1")
	}
	if isRequired != (minSelect > 0) {
		return errors.New("required must match whether min_select is greater than 0")
	}
	return nil
}

// SelectedOption captures a validated option together with its parent group name for snapshotting.
type SelectedOption struct {
	Option    CustomizationOption
	GroupName string
}

// ValidateCustomizationSelections verifies selected option IDs against active groups/options
// and returns validated options plus their integer minor-unit price delta sum.
func ValidateCustomizationSelections(groups []CustomizationGroup, selectedIDs []string) ([]SelectedOption, int64, error) {
	seen := make(map[string]struct{}, len(selectedIDs))
	optionIndex := make(map[string]struct {
		group  CustomizationGroup
		option CustomizationOption
	})
	for _, g := range groups {
		for _, opt := range g.Options {
			optionIndex[opt.ID] = struct {
				group  CustomizationGroup
				option CustomizationOption
			}{group: g, option: opt}
		}
	}

	countByGroup := make(map[string]int, len(groups))
	validated := make([]SelectedOption, 0, len(selectedIDs))
	var deltaSum int64

	for _, id := range selectedIDs {
		if _, dup := seen[id]; dup {
			return nil, 0, fmt.Errorf("%w: duplicate customization option selected", ErrValidation)
		}
		seen[id] = struct{}{}

		entry, ok := optionIndex[id]
		if !ok {
			return nil, 0, fmt.Errorf("%w: invalid customization option selected", ErrValidation)
		}
		if !entry.option.IsAvailable {
			return nil, 0, fmt.Errorf("%w: selected option %q is unavailable", ErrValidation, entry.option.Name)
		}
		countByGroup[entry.group.ID]++
		deltaSum += entry.option.PriceDeltaMinor
		validated = append(validated, SelectedOption{
			Option:    entry.option,
			GroupName: entry.group.Name,
		})
	}

	for _, g := range groups {
		count := countByGroup[g.ID]
		if count < g.MinSelect {
			return nil, 0, fmt.Errorf("%w: group %q requires at least %d selection(s)", ErrValidation, g.Name, g.MinSelect)
		}
		if count > g.MaxSelect {
			return nil, 0, fmt.Errorf("%w: group %q allows at most %d selection(s)", ErrValidation, g.Name, g.MaxSelect)
		}
	}

	return validated, deltaSum, nil
}

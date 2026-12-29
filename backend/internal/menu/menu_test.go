package menu

import (
	"errors"
	"testing"
)

func TestValidateImageURL(t *testing.T) {
	if u, err := ValidateImageURL(""); err != nil || u != nil {
		t.Fatalf("expected empty URL allowed, got %v %v", u, err)
	}
	if u, err := ValidateImageURL("https://cdn.example.com/burger.jpg"); err != nil || u == nil {
		t.Fatalf("expected https URL allowed, got %v %v", u, err)
	}
	for _, bad := range []string{
		"javascript:alert(1)",
		"data:text/html,<script>",
		"https://user:pass@cdn.example.com/a.jpg",
		"ftp://cdn.example.com/a.jpg",
	} {
		if _, err := ValidateImageURL(bad); err == nil {
			t.Fatalf("expected error for image URL %q", bad)
		}
	}
}

func TestValidateSelectionRules(t *testing.T) {
	if err := ValidateSelectionRules(SelectionSingle, 1, 1, true); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := ValidateSelectionRules(SelectionMultiple, 0, 3, false); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := ValidateSelectionRules(SelectionSingle, 1, 2, true); err == nil {
		t.Fatalf("expected SINGLE with max_select=2 rejected")
	}
	if err := ValidateSelectionRules(SelectionMultiple, 1, 3, false); err == nil {
		t.Fatalf("expected min_select=1 with required=false rejected")
	}
	if err := ValidateSelectionRules(SelectionMultiple, 3, 2, true); err == nil {
		t.Fatalf("expected max < min rejected")
	}
}

func TestValidateCustomizationSelections(t *testing.T) {
	groups := []CustomizationGroup{
		{
			ID:            "g-size",
			Name:          "Size",
			SelectionType: SelectionSingle,
			MinSelect:     1,
			MaxSelect:     1,
			IsRequired:    true,
			Options: []CustomizationOption{
				{ID: "o-reg", GroupID: "g-size", Name: "Regular", PriceDeltaMinor: 0, IsAvailable: true},
				{ID: "o-lg", GroupID: "g-size", Name: "Large", PriceDeltaMinor: 5000, IsAvailable: true},
			},
		},
		{
			ID:            "g-top",
			Name:          "Toppings",
			SelectionType: SelectionMultiple,
			MinSelect:     0,
			MaxSelect:     2,
			IsRequired:    false,
			Options: []CustomizationOption{
				{ID: "o-cheese", GroupID: "g-top", Name: "Extra Cheese", PriceDeltaMinor: 3000, IsAvailable: true},
				{ID: "o-jalap", GroupID: "g-top", Name: "Jalapeno", PriceDeltaMinor: 2000, IsAvailable: true},
				{ID: "o-truf", GroupID: "g-top", Name: "Truffle Oil", PriceDeltaMinor: 9000, IsAvailable: false},
			},
		},
	}

	// Valid selection sums deltas cleanly in integer minor units.
	sel, delta, err := ValidateCustomizationSelections(groups, []string{"o-lg", "o-cheese"})
	if err != nil || len(sel) != 2 || delta != 8000 {
		t.Fatalf("expected 2 options and 8000 delta, got len=%d delta=%d err=%v", len(sel), delta, err)
	}

	// Missing required group rejected.
	if _, _, err := ValidateCustomizationSelections(groups, []string{"o-cheese"}); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected required group error, got %v", err)
	}

	// Unavailable option rejected.
	if _, _, err := ValidateCustomizationSelections(groups, []string{"o-reg", "o-truf"}); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected unavailable option error, got %v", err)
	}

	// Duplicate option rejected.
	if _, _, err := ValidateCustomizationSelections(groups, []string{"o-reg", "o-reg"}); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected duplicate option error, got %v", err)
	}
}

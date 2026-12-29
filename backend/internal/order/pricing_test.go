package order

import "testing"

func TestComputeTaxAndTotalsIntegerMath(t *testing.T) {
	// 5% of ₹460.00 (46000 paise) = ₹23.00 (2300 paise)
	totals := ComputeTotals([]int64{46000}, 500)
	if totals.SubtotalMinor != 46000 || totals.TaxMinor != 2300 || totals.TotalMinor != 48300 {
		t.Fatalf("unexpected totals: %+v", totals)
	}

	// Half-up rounding: 5% of 11 paise = 0.55 -> 1 paisa
	if got := ComputeTaxMinor(11, 500); got != 1 {
		t.Fatalf("expected rounded tax 1, got %d", got)
	}
	// 5% of 9 paise = 0.45 -> 0 paise
	if got := ComputeTaxMinor(9, 500); got != 0 {
		t.Fatalf("expected rounded tax 0, got %d", got)
	}
}

func TestIdempotencyKeyValidation(t *testing.T) {
	if !isSafeIdempotencyKey("order-uuid-12345_abc:1") {
		t.Fatalf("expected valid key accepted")
	}
	if isSafeIdempotencyKey("bad key with spaces") || isSafeIdempotencyKey("bad\nkey") {
		t.Fatalf("expected unsafe key rejected")
	}
}

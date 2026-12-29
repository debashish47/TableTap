package order

// Totals holds server-calculated integer minor-unit order totals.
type Totals struct {
	SubtotalMinor      int64
	TaxMinor           int64
	ServiceChargeMinor int64
	DiscountMinor      int64
	TotalMinor         int64
}

// ComputeTaxMinor calculates tax using integer basis points (e.g. 500 bps = 5.00%)
// with half-up rounding and zero floating-point arithmetic.
func ComputeTaxMinor(subtotalMinor int64, taxBPS int64) int64 {
	if subtotalMinor <= 0 || taxBPS <= 0 {
		return 0
	}
	return (subtotalMinor*taxBPS + 5000) / 10000
}

// ComputeTotals computes subtotal, tax, and final total strictly from integer minor units.
func ComputeTotals(lineTotals []int64, taxBPS int64) Totals {
	var subtotal int64
	for _, lt := range lineTotals {
		subtotal += lt
	}
	tax := ComputeTaxMinor(subtotal, taxBPS)
	return Totals{
		SubtotalMinor: subtotal,
		TaxMinor:      tax,
		TotalMinor:    subtotal + tax,
	}
}

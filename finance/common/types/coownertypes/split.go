package coownertypes

import "github.com/shopspring/decimal"

// Split returns each co-owner's part of amount, in the order of shares, to
// precision decimals. The person's part is what is left.
//
// The running total of the shares is rounded half-even, not each part on its
// own, and each part is the step between two running totals. The parts then
// add up to the co-owners' total share of amount, rounded once, which is never
// more than amount: rounded one by one, three parts of 0.0066 would each
// become 0.01, and take 0.03 out of 0.02.
func Split(amount decimal.Decimal, precision int32, shares []decimal.Decimal) []decimal.Decimal {
	parts := make([]decimal.Decimal, len(shares))
	cumulative, allocated := decimal.Zero, decimal.Zero
	for i, share := range shares {
		cumulative = cumulative.Add(share)
		through := amount.Mul(cumulative).RoundBank(precision)
		parts[i] = through.Sub(allocated)
		allocated = through
	}
	return parts
}

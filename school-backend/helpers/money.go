package helpers

import "math"

// NairaToKobo converts an amount in naira to the integer kobo that Paystack's
// API deals in.
//
// WHY THIS IS A SHARED FUNCTION AND NOT TWO INLINE CONVERSIONS. Two places
// convert money here and their results are compared to each other:
//
//	InitializePayment charges NairaToKobo(outstanding) kobo.
//	VerifyPayment   accepts the payment only if Paystack reports exactly
//	                NairaToKobo(amount_paid) kobo back.
//
// If those two conversions ever disagreed -- one truncating 2.55 to 254 kobo
// while the other rounded it to 255 -- then the school would charge one
// amount, expect another, and mark every such payment failed. The student has
// paid; the record says the payment failed. Keeping a single implementation
// makes that class of bug impossible rather than merely unlikely.
//
// Rounding, not truncation, is the correct conversion. Amounts arrive as
// NUMERIC(12,2) scanned into a float64, and binary floating point cannot hold
// every two-decimal value exactly: 2.55 * 100 evaluates to 254.99999999999997,
// and truncating that gives 254 -- a real, systematic one-kobo undercharge.
// (Not every amount is affected -- 1234.56 * 100 lands exactly on 123456 -- so
// this is the kind of bug that shows up on some invoices and not others, which
// is what makes it worth a shared function rather than a careful habit.)
func NairaToKobo(naira float64) int64 {
	return int64(math.Round(naira * 100))
}

package helpers

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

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

// NairaSign is the symbol money is labelled with.
//
// Escaped rather than written literally so the file survives being saved,
// diffed or re-encoded as ASCII anywhere in the toolchain.
const NairaSign = "₦"

// FormatNaira renders an amount the way every other money figure in this
// application is rendered: the naira sign, thousands grouped in threes, and
// exactly two decimal places.
//
//	FormatNaira(37500)  == "₦37,500.00"
//	FormatNaira(0)      == "₦0.00"
//	FormatNaira(1234.5) == "₦1,234.50"
//
// WHY IT IS NOT SIMPLY fmt.Sprintf("%s%.2f", NairaSign, amount). That prints
// 37500.00. Every money figure a user reads today is formatted in the browser
// by the same three-line function, copy-pasted into the admin fees page, the
// student payment page and the payment history page:
//
//	"₦" + Number(amount).toLocaleString("en-NG",
//	    {minimumFractionDigits: 2, maximumFractionDigits: 2})
//
// The admin dashboard's Total Amount Paid is rendered on the server, because
// the figure it shows is a single school-wide aggregate and there is no list
// on that page to sum. Two renderings of the same money that disagree about
// grouping read as two different amounts, so this reproduces en-NG's output --
// comma every three digits, point before two decimals, sign in front -- rather
// than picking a second convention and leaving the dashboard as the one screen
// that looks different.
//
// The two-decimal rounding is done on the whole value, before the digits are
// split, not on the fraction alone. Rounding the fraction by itself would let
// 0.006 carry into a third decimal and print "0.01" for a value whose kobo
// count says otherwise; the amounts here are NUMERIC(12,2) and have no third
// decimal to lose, so this only guards a total that was computed rather than
// stored, such as a sum.
func FormatNaira(amount float64) string {
	kobo := int64(math.Round(amount * 100))

	sign := NairaSign
	if kobo < 0 {
		sign = "-" + NairaSign
		kobo = -kobo
	}

	whole := strconv.FormatInt(kobo/100, 10)

	// Grouped from the left off the length of the digit string rather than by
	// counting backwards through it, so the first separator lands after
	// len%3 digits instead of after a fixed three.
	var grouped strings.Builder
	grouped.Grow(len(whole) + len(whole)/3)
	for i := 0; i < len(whole); i++ {
		if i > 0 && (len(whole)-i)%3 == 0 {
			grouped.WriteByte(',')
		}
		grouped.WriteByte(whole[i])
	}

	return fmt.Sprintf("%s%s.%02d", sign, grouped.String(), kobo%100)
}

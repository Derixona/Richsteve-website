package helpers

import "testing"

// decimalAmounts are naira amounts with two decimal places, as they arrive
// from a NUMERIC(12,2) column scanned into a float64.
//
// Several of them are the reason NairaToKobo rounds instead of truncating:
// binary floating point cannot hold the value exactly, so naira * 100 lands
// a hair BELOW the true integer. 2.55 * 100 is 254.99999999999997, and
// truncating that yields 254 -- one kobo short of what the school charges.
//
// Not every amount behaves that way, which is worth knowing when reading this
// table: 1234.56 * 100 lands exactly on 123456, and 999.99 on 99999, so those
// entries pass under either implementation. Only the cases that do not are
// evidence, which is what TestNairaToKoboCasesExerciseRounding checks for.
//
// One entry documents the opposite trap: 1.005 is stored as
// 1.00499999999999989..., so it is genuinely below the midpoint and 100 kobo
// is the correct answer, not 101. Writing an expectation from decimal
// intuition rather than from the stored float value is how this test first
// failed.
var decimalAmounts = []struct {
	naira float64
	want  int64
}{
	{1234.56, 123456},
	{2.55, 255},
	{8.29, 829},
	{1.005, 100},
	{30.09, 3009},
	{999.99, 99999},
	{45000.55, 4500055},
	{0.01, 1},
	{0.99, 99},
	{75.10, 7510},
}

// TestNairaToKobo covers the conversion InitializePayment and VerifyPayment
// both depend on.
func TestNairaToKobo(t *testing.T) {
	whole := []struct {
		naira float64
		want  int64
	}{
		{0, 0},
		{1, 100},
		{5000, 500000},
		{15000, 1500000},
		{0.5, 50},
	}

	for _, tc := range append(whole, decimalAmounts...) {
		if got := NairaToKobo(tc.naira); got != tc.want {
			t.Errorf("NairaToKobo(%v) = %d, want %d", tc.naira, got, tc.want)
		}
	}
}

// TestNairaToKoboCasesExerciseRounding guards the guard.
//
// The decimal cases above only prove something if some of them would genuinely
// fail against a truncating implementation. If every one happened to land
// exactly on the integer, the table would still pass while testing nothing but
// integer multiplication, and the rounding this function exists to perform
// would go unexercised.
//
// So this asserts the opposite direction: at least one case must differ between
// truncation and the real implementation. It reads the same slice the value
// test uses, so the two cannot drift apart.
func TestNairaToKoboCasesExerciseRounding(t *testing.T) {
	var distinguishing []float64
	for _, tc := range decimalAmounts {
		truncated := int64(tc.naira * 100) // what the previous implementation did
		if truncated == NairaToKobo(tc.naira) {
			continue
		}
		distinguishing = append(distinguishing, tc.naira)
		if got, want := NairaToKobo(tc.naira), truncated+1; got != want {
			t.Errorf("NairaToKobo(%v) = %d; rounding must yield exactly one kobo more "+
				"than the truncated %d", tc.naira, got, truncated)
		}
	}

	if len(distinguishing) == 0 {
		t.Error("no decimal case distinguishes rounding from truncation, so " +
			"TestNairaToKobo no longer tests the behaviour it was written for -- " +
			"either the conversion changed or the cases need replacing")
	}
	t.Logf("rounding is exercised by %d of %d cases: %v",
		len(distinguishing), len(decimalAmounts), distinguishing)
}

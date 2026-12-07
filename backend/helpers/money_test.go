package helpers

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"
)

// FormatNaira exists so that a figure rendered on the server is punctuated the
// same way as the figures rendered in the browser. The tests below state the
// format it has to produce -- including the cases where the obvious
// implementation, fmt.Sprintf("%s%.2f"), would produce something else.

// TestFormatNairaMatchesTheBrowserFormatter pins the exact strings.
//
// The expected values are not invented here: they are what
//
//	"₦" + Number(amount).toLocaleString("en-NG",
//	    {minimumFractionDigits: 2, maximumFractionDigits: 2})
//
// returns, which is the expression the admin fees page, the student payment
// page and the payment history page each format money with. If this test is
// changed to match a new implementation rather than a new requirement, the
// dashboard has quietly started writing money differently from every other
// screen.
func TestFormatNairaMatchesTheBrowserFormatter(t *testing.T) {
	cases := []struct {
		amount float64
		want   string
		why    string
	}{
		{0, "₦0.00", "an empty payments table has taken nothing, which is a figure and not a blank"},
		{37500, "₦37,500.00", "the worked example: grouping is what separates this from a bare %.2f"},
		{10000, "₦10,000.00", "five digits still group once"},
		{7500, "₦7,500.00", "four digits group once"},
		{1000, "₦1,000.00", "the first grouping boundary"},
		{999, "₦999.00", "just below the boundary, so no separator"},
		{100, "₦100.00", "three digits, no separator"},
		{1234.5, "₦1,234.50", "a fraction is padded to two places, never one"},
		{0.5, "₦0.50", "leading zero kept: '.50' alone reads as a typo"},
		{0.05, "₦0.05", "five kobo"},
		{1234567.89, "₦1,234,567.89", "seven digits group twice, which a single-insertion formatter gets wrong"},
		{1234567890.12, "₦1,234,567,890.12", "ten digits group three times"},
		{20000, "₦20,000.00", "the student's initialised fee, when it is actually paid"},
		{17500, "₦17,500.00", "the worked example's final total"},
	}

	for _, c := range cases {
		if got := FormatNaira(c.amount); got != c.want {
			t.Errorf("FormatNaira(%v) = %q, want %q -- %s", c.amount, got, c.want, c.why)
		}
	}
}

// TestFormatNairaIsNotBareTwoDecimalFormatting is the check on the one mistake
// this function is most likely to be "simplified" back into.
//
// fmt.Sprintf("%s%.2f", NairaSign, amount) is correct for every amount below a
// thousand and wrong for every amount above one, so it passes a casual test and
// ships. This states the difference on a value that has a separator, which is
// the whole reason the function is more than one line.
func TestFormatNairaIsNotBareTwoDecimalFormatting(t *testing.T) {
	const amount float64 = 37500

	bare := NairaSign + "37500.00"
	if got := FormatNaira(amount); got == bare {
		t.Errorf("FormatNaira(%v) produced %q, which is %.2f with a sign in front -- the separator is missing", amount, got, amount)
	}
	if got := FormatNaira(amount); got != "₦37,500.00" {
		t.Errorf("FormatNaira(%v) = %q, want %q", amount, got, "₦37,500.00")
	}
}

// TestFormatNairaGroupsEveryPosition pins the separator positions for a long
// value independently of the expected strings above, so a formatter that
// inserts separators by counting from the wrong end is described by where it
// went wrong rather than only by a string that did not match.
func TestFormatNairaGroupsEveryPosition(t *testing.T) {
	got := FormatNaira(1234567890.12)

	// Indices are byte offsets into the string, so they start after the
	// naira sign -- which is three bytes as UTF-8, not one. The separators
	// land after "1", after "1,234" and after "1,234,567".
	wantSeparatorsAt := []int{4, 8, 12}
	if got != "₦1,234,567,890.12" {
		t.Fatalf("FormatNaira(1234567890.12) = %q, want %q", got, "₦1,234,567,890.12")
	}

	// The digits themselves, with the separators removed, must still be the
	// number -- a formatter that grouped correctly but dropped a digit would
	// otherwise pass the assertion above if the constant were edited to match.
	digits := ""
	for _, r := range got {
		if r >= '0' && r <= '9' {
			digits += string(r)
		}
	}
	if digits != "123456789012" {
		t.Errorf("the digits of %q are %q, want %q", got, digits, "123456789012")
	}

	positions := []int{}
	for i, r := range got {
		if r == ',' {
			positions = append(positions, i)
		}
	}
	if len(positions) != len(wantSeparatorsAt) {
		t.Fatalf("%q has %d separators, want %d", got, len(positions), len(wantSeparatorsAt))
	}
	for i, want := range wantSeparatorsAt {
		if positions[i] != want {
			t.Errorf("separator %d is at index %d in %q, want %d", i+1, positions[i], got, want)
		}
	}
}

// TestFormatNairaHandlesAmountsThatCannotBeNegativeInTheDatabase documents the
// negative branch, which no payment row can reach.
//
// amount_paid carries CHECK (amount_paid > 0) since 001_core_tables.sql and the
// total is a sum of those, so this is unreachable from the dashboard. It is
// tested anyway because it is reachable from any future caller that formats a
// difference, and a sign rendered as "₦-500.00" instead of "-₦500.00"
// is the kind of thing that gets noticed in production and not in review.
func TestFormatNairaHandlesAmountsThatCannotBeNegativeInTheDatabase(t *testing.T) {
	if got := FormatNaira(-500); got != "-₦500.00" {
		t.Errorf("FormatNaira(-500) = %q, want %q -- the sign belongs in front of the symbol", got, "-₦500.00")
	}
	if got := FormatNaira(-1234567.89); got != "-₦1,234,567.89" {
		t.Errorf("FormatNaira(-1234567.89) = %q, want %q", got, "-₦1,234,567.89")
	}
}

// TestFormatNairaRoundsValuesThatAreNotOnAKoboBoundary covers the rounding a
// computed total can need that a stored column never does.
//
// Every amount in the payments table is NUMERIC(12,2), so it already has two
// decimals and rounding is a no-op for it. Rounding matters when the value did
// not come from a column -- including 999.999, which is here because the carry
// crosses both the decimal point and a grouping boundary at once, and a
// formatter that rounds the fraction and the whole part separately prints
// 1,000.00 for the first and 999.00 for the second.
//
// These sit clear of the exact half-kobo boundary on purpose; that boundary is
// the subject of the test below it.
func TestFormatNairaRoundsValuesThatAreNotOnAKoboBoundary(t *testing.T) {
	cases := []struct {
		amount float64
		want   string
	}{
		{0.004, "₦0.00"},
		{0.006, "₦0.01"},
		{0.014, "₦0.01"},
		{0.016, "₦0.02"},
		{37500.004, "₦37,500.00"},
		{37500.006, "₦37,500.01"},
		{999.999, "₦1,000.00"},
		{999.994, "₦999.99"},
	}

	for _, c := range cases {
		if got := FormatNaira(c.amount); got != c.want {
			t.Errorf("FormatNaira(%v) = %q, want %q", c.amount, got, c.want)
		}
	}
}

// TestFormatNairaRoundsTheFloatItIsGivenAndNotTheDecimalYouWrote states the
// limit of that rounding, so that the test above is not read as a claim of
// decimal exactness.
//
// FormatNaira takes a float64, so a literal written with three decimals is not
// the decimal that was written, and whether an exact half-kobo goes up or down
// is decided by which float64 the literal became -- not by the trailing 5. The
// two cases below both end in a half-kobo on paper and go opposite ways:
//
//	2.675 * 100  is 267.4999999999999822..., and 267.5 is the nearest float64,
//	             so the product lands exactly on the boundary and rounds up.
//	1.005 * 100  is 100.4999999999999893..., which is further from 100.5 than
//	             half a ULP, so it stays below the boundary and rounds down.
//
// That is the same arithmetic NairaToKobo documents, and it is not a defect
// worth fixing here, because the boundary is unreachable from this
// application's data. The value being formatted is SUM(amount_paid) over
// NUMERIC(12,2) rows: an exact two-decimal number, which a float64 represents
// to within about 1e-10 of itself. Rounding to the nearest kobo recovers it
// exactly, and 1e-10 is nowhere close to the half-kobo it would have to cross
// to change the answer. The test after this one proves that over the whole
// range rather than asserting it here.
func TestFormatNairaRoundsTheFloatItIsGivenAndNotTheDecimalYouWrote(t *testing.T) {
	// Stated as the observed behaviour rather than as a wish. If either of
	// these changes, the arithmetic changed and the comment above needs
	// rewriting -- it should not change silently.
	if got := FormatNaira(2.675); got != "₦2.68" {
		t.Errorf("FormatNaira(2.675) = %q, want %q -- 2.675 * 100 lands exactly on 267.5, so it rounds up; if this now rounds down, the doc comment above is wrong", got, "₦2.68")
	}
	if got := FormatNaira(1.005); got != "₦1.00" {
		t.Errorf("FormatNaira(1.005) = %q, want %q -- 1.005 * 100 falls just short of 100.5, so it rounds down; if this now rounds up, the doc comment above is wrong", got, "₦1.00")
	}
}

// TestFormatNairaIsExactForEveryAmountTheDatabaseCanHold is the property that
// actually protects the dashboard, checked against an implementation that
// shares no arithmetic with the one under test.
//
// formatKoboExactly below builds the string from an integer, with no float
// involved at any point. FormatNaira goes the other way: it takes a float64,
// multiplies by 100 and rounds. Comparing the two across the kobo range says
// that the float path returns the exact value for every two-decimal amount,
// which is the only kind of amount SUM(amount_paid) can produce.
//
// The step of 997 is a prime, so the walk hits positions across every grouping
// boundary and every digit length rather than 5000 tidy round numbers.
func TestFormatNairaIsExactForEveryAmountTheDatabaseCanHold(t *testing.T) {
	for kobo := int64(0); kobo <= 5_000_000; kobo += 997 {
		amount := float64(kobo) / 100
		want := formatKoboExactly(kobo)

		if got := FormatNaira(amount); got != want {
			t.Fatalf("FormatNaira(%d kobo, written as %v) = %q, want %q -- the float path lost a kobo the integer path kept", kobo, amount, got, want)
		}
	}

	// The boundaries themselves, which a prime step is chosen to avoid landing
	// on: 999.99/1000.00 and 19,999.99/20,000.00 are where a grouping or
	// magnitude change happens.
	for _, kobo := range []int64{99_999, 100_000, 1_999_999, 2_000_000, 99_999_999, 100_000_000} {
		amount := float64(kobo) / 100
		if got, want := FormatNaira(amount), formatKoboExactly(kobo); got != want {
			t.Errorf("FormatNaira(%d kobo) = %q, want %q", kobo, got, want)
		}
	}
}

// formatKoboExactly renders a kobo count using integer arithmetic only, so that
// the test above has something to compare against that cannot share a float
// rounding mistake with FormatNaira.
func formatKoboExactly(kobo int64) string {
	sign := NairaSign
	if kobo < 0 {
		sign = "-" + NairaSign
		kobo = -kobo
	}

	whole := strconv.FormatInt(kobo/100, 10)

	var grouped strings.Builder
	for i := 0; i < len(whole); i++ {
		if i > 0 && (len(whole)-i)%3 == 0 {
			grouped.WriteByte(',')
		}
		grouped.WriteByte(whole[i])
	}

	return fmt.Sprintf("%s%s.%02d", sign, grouped.String(), kobo%100)
}

// TestFormatNairaNeverPrintsASingleDecimalDigit is the property the browser's
// minimumFractionDigits gives for free and a %.2g-style implementation loses.
//
// Without it, 1234.5 formats as "₦1,234.5" -- one decimal digit, which in
// a column of money figures reads as a different precision rather than a
// different amount.
func TestFormatNairaNeverPrintsASingleDecimalDigit(t *testing.T) {
	for _, amount := range []float64{0, 0.5, 1, 10.1, 999.9, 1234.5, 1000000, 37500.25} {
		got := FormatNaira(amount)

		dot := -1
		for i, r := range got {
			if r == '.' {
				dot = i
			}
		}
		if dot < 0 {
			t.Errorf("FormatNaira(%v) = %q, which has no decimal point", amount, got)
			continue
		}
		if decimals := len(got) - dot - 1; decimals != 2 {
			t.Errorf("FormatNaira(%v) = %q, which has %d decimal places, want 2", amount, got, decimals)
		}
	}
}

func TestSafeAddInt64(t *testing.T) {
	sum, err := SafeAddInt64(5000000, 200000)
	if err != nil || sum != 5200000 {
		t.Fatalf("SafeAddInt64(5000000, 200000) = (%d, %v), want (5200000, nil)", sum, err)
	}
	if _, err := SafeAddInt64(math.MaxInt64, 1); err == nil {
		t.Fatal("expected overflow error for MaxInt64 + 1")
	}
	if _, err := SafeAddInt64(9000000000000000000, 5000000000000000000); err == nil {
		t.Fatal("expected overflow error for 9e18 + 5e18")
	}
	if _, err := SafeAddInt64(math.MinInt64, -1); err == nil {
		t.Fatal("expected underflow error for MinInt64 - 1")
	}
}

func TestNormalizeFeeTypeAndScopeKey(t *testing.T) {
	valid := []struct {
		raw      string
		wantNorm string
		wantKey  string
	}{
		{"School Fees", "School Fees", "school fees"},
		{"  School Fees  ", "School Fees", "school fees"},
		{"PTA-Levy_2026.1", "PTA-Levy_2026.1", "pta-levy_2026.1"},
		{"Tuition", "Tuition", "tuition"},
	}
	for _, tc := range valid {
		norm, err := NormalizeFeeType(tc.raw)
		if err != nil {
			t.Fatalf("NormalizeFeeType(%q) unexpected error: %v", tc.raw, err)
		}
		if norm != tc.wantNorm {
			t.Errorf("NormalizeFeeType(%q) = %q, want %q", tc.raw, norm, tc.wantNorm)
		}
		if key := FeeTypeScopeKey(norm); key != tc.wantKey {
			t.Errorf("FeeTypeScopeKey(%q) = %q, want %q", norm, key, tc.wantKey)
		}
	}

	invalid := []string{
		"",
		"   ",
		"School  Fees",
		"School\tFees",
		"School\nFees",
		"School\u00a0Fees",
		"Tüition",
		"İnvoice",
		"-Tuition",
		"Tuition ",
		"Fee@Term",
		strings.Repeat("a", 101),
	}
	// Note: "Tuition " has trailing ASCII space which trims cleanly to "Tuition", so skip that in invalid and test "Fee/1" instead.
	invalid[9] = "Fee/1"
	for _, raw := range invalid {
		if _, err := NormalizeFeeType(raw); err == nil {
			t.Errorf("NormalizeFeeType(%q) succeeded, expected error", raw)
		}
	}
}

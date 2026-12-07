package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"school-backend/helpers"
)

// The school's payment charge.
//
// The brief for the Paystack popup work was explicit that the school
// deliberately adds its own charge to what a family pays, that this is NOT
// Paystack's processing fee, and that nothing was to quietly remove or replace
// it. This file pins the charge's configuration point and the arithmetic around
// it, so that changing what the school charges is a one-line edit and changing
// it WRONGLY is not possible without a test failing.
//
// WHAT WAS ACTUALLY FOUND, before any of this was written. The charge does not
// exist in this codebase. It was searched for exhaustively -- a percentage
// constant, a flat surcharge, a `* 1.x`, a "processing" or "convenience" fee
// type in the seeded fee structures, a markup anywhere on the path from
// fee_structures to the amount sent to Paystack. There is none. What a student
// pays today is exactly `fee_structures.amount - successful payments`, and that
// is all. So the zero below is not a charge that was removed; it is the
// behaviour the application already had, now written down and named.
//
// That distinction matters for how these tests read. They do not assert that
// the school is charging nothing as a matter of policy -- they assert that the
// SINGLE place the two amounts are combined is payableTotal, that the handler
// goes through it, and that raising the percentage moves the customer's amount
// by the right arithmetic and only once.

// TestPaymentChargePercentDefaultsToZeroAndReadsTheEnvironment states the
// configuration contract: unset means no charge (the behaviour the school had
// before the charge existed), a set value is used as-is, and an invalid value
// (non-numeric, negative, over 100) reads as 0 here while deployment
// validation refuses to start a deployed service on it. Changing the charge
// is therefore a configuration decision, recorded in PAYMENT_CHARGE_PERCENT,
// not a code change.
func TestPaymentChargePercentDefaultsToZeroAndReadsTheEnvironment(t *testing.T) {
	cases := []struct {
		name string
		env  string
		want float64
	}{
		{name: "unset reads as empty", env: "", want: 0},
		{name: "zero means no charge", env: "0", want: 0},
		{name: "two and a half percent", env: "2.5", want: 2.5},
		{name: "one percent", env: "1", want: 1},
		{name: "not a number falls back to no charge", env: "abc", want: 0},
		{name: "negative falls back to no charge", env: "-1", want: 0},
		{name: "over one hundred falls back to no charge", env: "101", want: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("PAYMENT_CHARGE_PERCENT", tc.env)
			if got := paymentChargePercent(); got != tc.want {
				t.Errorf("paymentChargePercent() with PAYMENT_CHARGE_PERCENT=%q = %v, want %v", tc.env, got, tc.want)
			}
		})
	}
}

// TestRaisingTheSchoolChargeRaisesWhatTheFamilyPays is the arithmetic the
// configurable percentage rests on.
//
// It drives chargeOn/payableTotal with a percentage passed IN rather than read
// from the constant, because the constant is zero and always will be in this
// test: "raising the charge changes the amount correctly" is otherwise
// impossible to ask without editing the source and rebuilding.
func TestRaisingTheSchoolChargeRaisesWhatTheFamilyPays(t *testing.T) {
	cases := []struct {
		name    string
		base    float64
		percent float64
		wantFee float64
		wantPay float64
	}{
		{
			name: "no charge configured", base: 25000, percent: 0,
			wantFee: 0, wantPay: 25000,
		},
		{
			name: "two and a half percent", base: 25000, percent: 2.5,
			wantFee: 625, wantPay: 25625,
		},
		{
			name: "one percent on a part payment", base: 15000, percent: 1,
			wantFee: 150, wantPay: 15150,
		},
		{
			// The percentage is of what is OUTSTANDING, not of the term's whole
			// fee: a family paying the last instalment is charged on the
			// instalment. Anything else would make the charge grow as the
			// balance fell.
			name: "a rounding half-kobo rounds to the nearest kobo", base: 3333.33, percent: 2.5,
			wantFee: 83.33, wantPay: 3416.66,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := chargeOn(tc.base, tc.percent); got != tc.wantFee {
				t.Errorf("chargeOn(%v, %v) = %v, want %v", tc.base, tc.percent, got, tc.wantFee)
			}
			if got := payableTotal(tc.base, tc.percent); got != tc.wantPay {
				t.Errorf("payableTotal(%v, %v) = %v, want %v -- the family is asked to pay "+
					"the outstanding fee plus the school's charge", tc.base, tc.percent,
					got, tc.wantPay)
			}
		})
	}
}

// TestTheChargeIsNeverAppliedToANegativeOrZeroBalance guards the direction the
// arithmetic must not move in.
//
// A fee that is fully paid has an outstanding of zero, and a refunded or
// mis-keyed one can read as negative. A charge computed on either would ask a
// family to pay money they do not owe -- and on a negative balance it would ask
// for LESS than nothing, which is a credit the school never agreed to.
func TestTheChargeIsNeverAppliedToANegativeOrZeroBalance(t *testing.T) {
	if got := chargeOn(0, 2.5); got != 0 {
		t.Errorf("chargeOn(0, 2.5) = %v, want 0: a family that owes nothing is charged "+
			"nothing", got)
	}
	if got := chargeOn(-5000, 2.5); got != 0 {
		t.Errorf("chargeOn(-5000, 2.5) = %v, want 0: the charge must not be computed on a "+
			"negative balance, which would reduce what is owed", got)
	}
	if got := payableTotal(-5000, 2.5); got != -5000 {
		t.Errorf("payableTotal(-5000, 2.5) = %v, want -5000 unchanged", got)
	}
}

// TestPayNowChargesExactlyWhatConfiguredChargeSays is the wiring: the handler
// must reach the customer amount through payableTotal and not by some second
// route of its own.
//
// The expected figure is computed here by calling payableTotal with the SAME
// configured percentage the handler uses, so this test keeps its meaning when
// the percentage is raised: it asks "does the amount Paystack is asked for equal
// base + configured charge", not "does it equal 25000". A handler that bypassed
// the charge function would diverge the moment the constant stopped being zero.
func TestPayNowChargesExactlyWhatConfiguredChargeSays(t *testing.T) {
	const outstanding = 25000.0
	want := payableTotal(outstanding, paymentChargePercent())

	paystack := &stubPaystack{authorizationURL: "https://checkout.paystack.com/charged"}
	handler, mock := newInitializePaymentHandler(t, paystack)

	expectInitializeLookups(mock, "11", 25000, 0)
	expectPendingAttemptRetired(mock, 11)
	// The pending row records what the attempt is FOR, which is the charged
	// amount -- the same figure Paystack is asked for and the same one
	// reconcilePayment later compares Paystack's answer against.
	expectPendingAttemptInserted(mock, 11, want, outstanding, chargeOn(outstanding, paymentChargePercent()))

	rec := httptest.NewRecorder()
	handler.InitializePayment(rec, payNowRequest(t, "11"))
	if rec.Code != http.StatusOK {
		t.Fatalf("Pay Now was answered %d, want %d: %s",
			rec.Code, http.StatusOK, rec.Body.String())
	}

	// Paystack is asked for the charged amount, in kobo, converted ONCE.
	if wantKobo := helpers.NairaToKobo(want); paystack.initAmountKobo != wantKobo {
		t.Errorf("Paystack was asked for %d kobo, want %d -- the outstanding fee plus the "+
			"school's %v%% charge", paystack.initAmountKobo, wantKobo, paymentChargePercent())
	}

	var response struct {
		Amount     float64 `json:"amount"`
		AmountKobo int64   `json:"amount_kobo"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("the initialize response is not valid JSON: %v (%s)", err, rec.Body.String())
	}
	if response.Amount != want {
		t.Errorf("the page was told the amount is %v, want %v -- the page displays this "+
			"figure and the student will be asked for it", response.Amount, want)
	}
	// The naira and kobo figures must be the same amount, not one of them
	// converted twice.
	if response.AmountKobo != helpers.NairaToKobo(response.Amount) {
		t.Errorf("the response's amount_kobo (%d) is not amount (%v) in kobo -- one of the "+
			"two has been converted twice, which would ask the family for 100x",
			response.AmountKobo, response.Amount)
	}
}

// TestTheSchoolChargeIsNotMultipliedBy100Twice is the specific conversion bug
// the brief called out, asserted against the number Paystack actually receives.
//
// The failure it prevents is silent in the direction that matters: a family
// asked for a hundred times the fee will usually see the wrong figure on the
// Paystack checkout and abandon, which reads as a payment failure rather than a
// pricing bug -- and a family who does not notice is charged it.
func TestTheSchoolChargeIsNotMultipliedBy100Twice(t *testing.T) {
	paystack := &stubPaystack{authorizationURL: "https://checkout.paystack.com/kobo"}
	handler, mock := newInitializePaymentHandler(t, paystack)

	expectInitializeLookups(mock, "11", 25000, 0)
	expectPendingAttemptRetired(mock, 11)
	expectPendingAttemptInserted(mock, 11, payableTotal(25000, paymentChargePercent()), 25000, chargeOn(25000, paymentChargePercent()))

	rec := httptest.NewRecorder()
	handler.InitializePayment(rec, payNowRequest(t, "11"))

	// 25,000 naira is 2,500,000 kobo. The doubled conversion would be
	// 250,000,000 -- which is what "25000 * 100 * 100" produces, and what a
	// helper applied to an already-converted value produces.
	const wantKobo = 2500000
	if paystack.initAmountKobo != wantKobo {
		t.Errorf("Paystack was asked for %d kobo, want %d (25,000 naira). A figure near "+
			"%d means the amount was converted to kobo twice.",
			paystack.initAmountKobo, wantKobo, wantKobo*100)
	}
}

// TestTheAmountSentToPaystackIsOnlyTheFeeAndTheSchoolCharge states what is NOT
// in the figure.
//
// Paystack's own processing fee is deducted by Paystack from what it settles to
// the school, under the school's own agreement with Paystack. This application
// does not model it, does not add it, and must not start: adding an estimate of
// Paystack's fee to the customer's amount would charge the family twice for the
// same thing, and the estimate would be wrong the moment Paystack changed its
// pricing or the transaction hit Paystack's fee cap.
//
// The assertion is an equality rather than a range, and it is stated against the
// school's own charge function, so it keeps its meaning at any percentage the
// school later configures: the amount is the outstanding fee, plus the school's
// charge, and nothing else at all.
func TestTheAmountSentToPaystackIsOnlyTheFeeAndTheSchoolCharge(t *testing.T) {
	const outstanding = 25000.0
	schoolChargeKobo := helpers.NairaToKobo(chargeOn(outstanding, paymentChargePercent()))

	paystack := &stubPaystack{authorizationURL: "https://checkout.paystack.com/nopaystackfee"}
	handler, mock := newInitializePaymentHandler(t, paystack)

	expectInitializeLookups(mock, "11", 25000, 0)
	expectPendingAttemptRetired(mock, 11)
	expectPendingAttemptInserted(mock, 11, payableTotal(outstanding, paymentChargePercent()), outstanding, chargeOn(outstanding, paymentChargePercent()))

	rec := httptest.NewRecorder()
	handler.InitializePayment(rec, payNowRequest(t, "11"))

	base := helpers.NairaToKobo(outstanding)
	want := base + schoolChargeKobo
	if paystack.initAmountKobo != want {
		t.Errorf("Paystack was asked for %d kobo, want %d -- the %d kobo outstanding plus the "+
			"school's %d kobo charge, and nothing else. A figure around %d higher would mean "+
			"Paystack's own processing fee has been added to what the family pays, charging "+
			"them for it twice: Paystack already deducts it from the settlement.",
			paystack.initAmountKobo, want, base, schoolChargeKobo,
			base*15/1000+10000)
	}
}

// TestPayNowAddsTheConfiguredChargeAtCheckout is the end-to-end wiring for a
// non-zero charge: with PAYMENT_CHARGE_PERCENT=2.5, a 25,000 outstanding fee
// must reach Paystack as 25,625 (2,562,500 kobo), the pending row must record
// fee 25,000 + charge 625, and the response must break the total down so the
// page can show the family exactly what they are paying for. This is the
// behaviour the school asked to be able to verify: clicking Pay Now adds the
// charge during checkout, computed by the server, never by the browser.
func TestPayNowAddsTheConfiguredChargeAtCheckout(t *testing.T) {
	t.Setenv("PAYMENT_CHARGE_PERCENT", "2.5")

	paystack := &stubPaystack{authorizationURL: "https://checkout.paystack.com/charged25"}
	handler, mock := newInitializePaymentHandler(t, paystack)

	expectInitializeLookups(mock, "11", 25000, 0)
	expectPendingAttemptRetired(mock, 11)
	expectPendingAttemptInserted(mock, 11, 25625, 25000, 625)

	rec := httptest.NewRecorder()
	handler.InitializePayment(rec, payNowRequest(t, "11"))
	if rec.Code != http.StatusOK {
		t.Fatalf("Pay Now was answered %d, want %d: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if paystack.initAmountKobo != 2562500 {
		t.Errorf("Paystack was asked for %d kobo, want 2562500 (25,000 fee + 625 school charge at 2.5%%)", paystack.initAmountKobo)
	}

	var response struct {
		Amount               float64 `json:"amount"`
		AmountKobo           int64   `json:"amount_kobo"`
		Outstanding          float64 `json:"outstanding"`
		PaymentChargePercent float64 `json:"payment_charge_percent"`
		PaymentCharge        float64 `json:"payment_charge"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("initialize response is not valid JSON: %v (%s)", err, rec.Body.String())
	}
	if response.Outstanding != 25000 || response.PaymentChargePercent != 2.5 || response.PaymentCharge != 625 || response.Amount != 25625 {
		t.Errorf("breakdown = outstanding %v, percent %v, charge %v, amount %v; want 25000, 2.5, 625, 25625",
			response.Outstanding, response.PaymentChargePercent, response.PaymentCharge, response.Amount)
	}
	if response.AmountKobo != 2562500 {
		t.Errorf("amount_kobo = %d, want 2562500 -- the same total as amount, converted once", response.AmountKobo)
	}
}

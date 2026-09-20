package services

import "testing"

// These tests cover the one rule the payment status on every dashboard is made
// of: what a student still owes decides whether they are Paid.
//
// The bug this replaces was a status derived from the EXISTENCE of a payment
// row -- "does this student have a successful payment? then they are Paid". That
// question and "have they paid what they owe" disagree in both directions, and
// the cases below are the disagreements written down: a part payment that the
// old rule called Paid, and a class with no fee structure that the old rule
// would have called Paid on the strength of having been billed nothing.

func TestStatusForTotals(t *testing.T) {
	cases := []struct {
		name        string
		due, paid   float64
		wantStatus  FeeStatus
		wantOwing   float64
		explanation string
	}{
		{
			name: "paid in full", due: 100000, paid: 100000,
			wantStatus: FeeStatusPaid, wantOwing: 0,
			explanation: "the only case that is genuinely Paid",
		},
		{
			name: "part payment stays unpaid", due: 100000, paid: 60000,
			wantStatus: FeeStatusUnpaid, wantOwing: 40000,
			explanation: "a successful payment row exists, but 40,000 is still owed. The old " +
				"existence rule called this Paid",
		},
		{
			name: "nothing paid", due: 100000, paid: 0,
			wantStatus: FeeStatusUnpaid, wantOwing: 100000,
			explanation: "the office has billed and nothing has come in",
		},
		{
			name: "overpayment is paid, not negative", due: 100000, paid: 120000,
			wantStatus: FeeStatusPaid, wantOwing: 0,
			explanation: "a credit balance is still nothing owed, and a negative outstanding " +
				"would propagate into any sum taken over it",
		},
		{
			name: "no fee structure is not paid", due: 0, paid: 0,
			wantStatus: FeeStatusNoFees, wantOwing: 0,
			explanation: "a class the office has not billed has not demonstrated payment; a " +
				"green Paid badge here would hide a misconfigured fee structure",
		},
		{
			name: "no fee structure with a stray payment", due: 0, paid: 5000,
			wantStatus: FeeStatusNoFees, wantOwing: 0,
			explanation: "money received against no configured fee is a reconciliation matter, " +
				"not a paid term",
		},
		{
			name: "kobo-level remainder is still owed", due: 100000.5, paid: 100000,
			wantStatus: FeeStatusUnpaid, wantOwing: 0.5,
			explanation: "rounding must not turn a real half-naira balance into Paid",
		},
		{
			name: "a one-kobo remainder is a balance, not rounding noise", due: 100000, paid: 33333.33 * 3,
			wantStatus: FeeStatusUnpaid, wantOwing: 0.01,
			explanation: "33333.33 three times is 99,999.99 -- a real one-kobo balance that a " +
				"looser comparison would round away into Paid",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, owing := StatusForTotals(tc.due, tc.paid)

			if status != tc.wantStatus {
				t.Errorf("status = %s, want %s (%s)", status, tc.wantStatus, tc.explanation)
			}
			if owing != tc.wantOwing {
				t.Errorf("outstanding = %v, want %v (%s)", owing, tc.wantOwing, tc.explanation)
			}
		})
	}
}

// TestStatusForTotalsNeverReturnsANegativeBalance pins the floor separately from
// the table above, because a negative outstanding is the kind of value that
// looks harmless in one place and is wrong everywhere it is summed.
func TestStatusForTotalsNeverReturnsANegativeBalance(t *testing.T) {
	for _, paid := range []float64{100000, 100000.01, 250000} {
		_, owing := StatusForTotals(100000, paid)
		if owing < 0 {
			t.Errorf("paying %v against a %v fee returned an outstanding of %v; a credit "+
				"balance must floor at zero", paid, 100000.0, owing)
		}
	}
}

// TestFeeStatusLabelMatchesTheStatuses checks every status that can reach a
// dashboard has a real label.
//
// The fallback exists for a status this file has never heard of, so a status
// added to the calculation and forgotten here would render as "Not available"
// on a parent's dashboard -- a failure that reads as an outage rather than as a
// missing string.
//
// FeeStatusUnknown is excluded deliberately: it is the "could not compute"
// state, and "Not available" is exactly the right thing to show for it.
func TestFeeStatusLabelMatchesTheStatuses(t *testing.T) {
	want := map[FeeStatus]string{
		FeeStatusPaid:   "Paid",
		FeeStatusUnpaid: "Unpaid",
		FeeStatusNoFees: "No fees on record",
	}

	for status, label := range want {
		if got := FeeStatusLabel(status); got != label {
			t.Errorf("FeeStatusLabel(%q) = %q, want %q", status, got, label)
		}
	}

	if got := FeeStatusLabel(FeeStatusUnknown); got != "Not available" {
		t.Errorf("FeeStatusLabel(%q) = %q, want %q", FeeStatusUnknown, got, "Not available")
	}

	if got := FeeStatusLabel(FeeStatus("SOMETHING NEW")); got != "Not available" {
		t.Errorf("an unrecognised status rendered as %q; it must fall back rather than print a "+
			"raw enum value to a parent", got)
	}
}

// TestOutstandingForStudentRefusesDegenerateInputs checks the service does not
// query on inputs that cannot name a student, and reports the supported "not set
// up yet" state rather than an error.
//
// A nil database is what a half-configured deployment looks like, and a
// dashboard that 500s because the school year has not been created yet is a
// dashboard nobody can use on the first week of term.
func TestOutstandingForStudentRefusesDegenerateInputs(t *testing.T) {
	for _, id := range []int{0, -1} {
		balance, err := OutstandingForStudent(nil, id)
		if err != nil {
			t.Errorf("student %d: a nil database returned an error: %v", id, err)
		}
		if balance.Status != FeeStatusUnknown {
			t.Errorf("student %d: status = %s, want %s", id, balance.Status, FeeStatusUnknown)
		}
		if balance.Outstanding != 0 {
			t.Errorf("student %d: outstanding = %v, want 0", id, balance.Outstanding)
		}
	}
}

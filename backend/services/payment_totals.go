package services

import (
	"database/sql"
	"fmt"
)

// totalAmountPaidQuery is the single definition of "how much money has the
// school taken", in SQL. TotalAmountPaid is its only caller and the admin
// dashboard's Total Amount Paid card is the only thing built on it.
//
// IT IS ONE QUERY IN ONE PLACE ON PURPOSE. A school-wide money figure invites a
// second copy -- one on the dashboard, one in a report, one in an export -- and
// two copies of a predicate like this drift. When they drift, the two screens
// disagree about the school's takings and there is no way to tell from either
// number which one is right. Adding a screen that needs this total means
// calling TotalAmountPaid, not writing the WHERE clause again.
const totalAmountPaidQuery = `
	SELECT COALESCE(SUM(amount_paid), 0)
	FROM payments
	WHERE payment_status = 'success' AND approval_status = 'approved'`

// TotalAmountPaid returns the total money the school has actually received:
// every payment Paystack settled successfully AND the office explicitly
// approved, summed across the whole school.
//
// BOTH STATES ARE REQUIRED, AND NEITHER ALONE IS THE ANSWER. This application
// keeps two independent status columns on a payment, and they answer two
// different questions (migrations 010 and 022):
//
//	payment_status   what the gateway says happened: pending, success, failed,
//	                 abandoned. "success" means Paystack took the money.
//	approval_status  what the school says about it: pending, approved,
//	                 rejected. "approved" means the office accepted it.
//
// Money is received only when both hold. A payment Paystack settled and the
// office has not yet decided on is real money at the gateway but is not the
// school's to count: it is the review queue, it can still be rejected, and the
// rejection is what refunds or voids it. A payment the office approved that
// Paystack reports as failed, abandoned or still pending is not money at all --
// approval of a payment that never completed does not create the money.
//
// So this excludes, by construction and not by listing them: fee
// initialisation, fee assignment, gateway-pending checkouts, failed payments,
// abandoned checkouts, rejected payments, and successful payments still
// awaiting approval. None of those is a row with both states set.
//
// amount_paid (the TOTAL charged on Paystack, fee + school payment charge)
// is summed here on purpose, and this is the one money total that should NOT
// switch to fee_amount: "money taken" is what families paid in total, and the
// school keeps the charge portion. Fee-settlement sums are the opposite --
// they sum fee_amount (migration 038) so the charge can never settle a fee.
//
// amount_paid IS THE AUTHORITATIVE COLUMN. It is what the family actually paid,
// NUMERIC(12,2) NOT NULL CHECK (amount_paid > 0) since 001_core_tables.sql.
// Nothing here sums an amount from anywhere else, and in particular not
// fee_structures.amount: that is what the school decided to charge, which is a
// different quantity from what it was paid, and summing it would report billing
// as income. A fee the school billed and was never paid for must contribute
// nothing to money received.
//
// NO JOIN TO fee_structures, AND THAT IS THE POINT. OutstandingForStudent in
// fee_service.go deliberately DOES join fee_structures, to scope a student's
// balance to the fees that student was actually billed for. This function is
// the exact opposite question and so takes the exactly opposite decision: a
// school-wide takings total must be every approved payment that exists, with no
// filter on student, class, session, term or fee_type. Joining fee_structures
// here would let a fee structure that has since been deleted -- or one whose
// fee type is simply no longer billed this term -- drop a payment the school
// genuinely received out of its takings. The money did not stop being received
// because the row describing what it was for went away. Both scopes are
// correct; they are not interchangeable, and the two functions sit next to each
// other in this package so the difference is visible.
//
// NO GATEWAY CHARGE IS ADDED OR SUBTRACTED, because none is recorded. Paystack
// deducts its processing fee before settling, and this schema stores no column
// for it anywhere -- there is no charge term to include, and payment.go is
// explicit that nothing in it models or predicts Paystack's fee. The school's
// own charge, when payment.go's chargeOn returns a non-zero percent, is part of
// what the payer was asked to pay and so is already inside amount_paid as money
// the family actually handed over.
func TotalAmountPaid(db *sql.DB) (float64, error) {
	if db == nil {
		return 0, nil
	}

	var total float64
	if err := db.QueryRow(totalAmountPaidQuery).Scan(&total); err != nil {
		return 0, fmt.Errorf("sum approved payments: %w", err)
	}

	// COALESCE means an empty payments table returns 0 rather than NULL, so
	// this is a sum over zero rows and not a missing value: a school with no
	// approved payments has taken nothing, which is a real answer and the one
	// the dashboard should show.
	//
	// The rounding is for the float64 the driver hands back, not for the data.
	// Postgres sums NUMERIC(12,2) exactly and rounds the result to two decimals
	// already; scanning that into a float64 is where a value like 37500 could
	// come back as 37499.999999999996 and print as 37,499.99 on the dashboard.
	return RoundToTwoDecimals(total), nil
}

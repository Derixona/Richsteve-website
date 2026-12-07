package services

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

// These tests cover what a canned row CAN prove about TotalAmountPaid: the
// shape of the statement it runs, the error path, and the nil-database guard.
//
// WHAT THEY DELIBERATELY DO NOT COVER. Which rows the WHERE clause admits is not
// testable here. A mock returns whatever row the test author wrote down, so it
// agrees with the code by construction and cannot fail when the predicate is
// wrong -- and a wrong predicate is the entire risk in this function. That is
// what payment_total_db_test.go is for: real PostgreSQL, real rows, real
// aggregates. See that file's header.

// TestTotalAmountPaidQueryIsASchoolWideSumOfApprovedPayments reads the SQL
// itself and states what it must and must not contain.
//
// Reading a query as text is a weak test on its own, which is why the scenarios
// file exists. It is worth having anyway for the clauses below, because each one
// is a mistake that a row-level scenario can be written to agree with:
//
//   - SUM(amount_paid) and not COUNT(*): the card shows money. A count would
//     render as a plausible-looking small number and pass a test that only
//     checked the dashboard rendered.
//   - no fee_structures and no JOIN: the brief is explicit that a deleted or
//     no-longer-billed fee structure must not remove approved money from this
//     total, and a JOIN is the only way that can happen.
//   - no scoping column: no student_id, class, session, term or fee_type. This
//     is the whole school's takings, not one student's balance.
func TestTotalAmountPaidQueryIsASchoolWideSumOfApprovedPayments(t *testing.T) {
	query := strings.ToLower(strings.Join(strings.Fields(totalAmountPaidQuery), " "))

	must := []struct {
		fragment string
		why      string
	}{
		{"sum(fee_amount)", "the card shows main fees collected, so this is a sum of the fee portion (school charge excluded) and not a count of rows"},
		{"from payments", "the money lives in payments; nothing else in this schema records a payment"},
		{"payment_status = 'success'", "Paystack must have confirmed the money moved"},
		{"approval_status = 'approved'", "the office must have accepted it; without this the pending review queue is counted as income"},
		{"coalesce(", "a school with no approved payments has taken nothing, which is 0 and not NULL"},
	}

	for _, m := range must {
		if !strings.Contains(query, m.fragment) {
			t.Errorf("totalAmountPaidQuery does not contain %q -- %s\nquery: %s", m.fragment, m.why, query)
		}
	}

	mustNot := []struct {
		fragment string
		why      string
	}{
		{"count(", "this figure is an amount of money, not a number of payments"},
		{"fee_structures", "joining fee_structures lets a fee structure that was deleted, or whose fee type is no longer billed, drop approved money out of the school's takings. The money was received regardless of what the row describing it said"},
		{"join", "same reason as fee_structures: with nothing else in the FROM clause there is nothing to join to"},
		{"student_id", "this is the whole school, not one student"},
		{"class", "not scoped to a class"},
		{"session", "not scoped to a session or term; a payment received in a past session is still money the school received"},
		{"fee_type", "not scoped by fee type; the total covers every kind of payment the school accepts"},
		{"amount_due", "what the school billed is not what the school was paid"},
		{"outstanding", "a balance is a different quantity from takings"},
		{"date_paid", "no date window: this is all time, not this term"},
	}

	for _, m := range mustNot {
		if strings.Contains(query, m.fragment) {
			t.Errorf("totalAmountPaidQuery contains %q -- %s\nquery: %s", m.fragment, m.why, query)
		}
	}
}

// TestTotalAmountPaidQueryIsASingleStatement guards the property that lets the
// dashboard call this on every page render without thinking about it, and that
// lets a caller treat it as one round trip.
func TestTotalAmountPaidQueryIsASingleStatement(t *testing.T) {
	trimmed := strings.TrimSpace(totalAmountPaidQuery)

	if strings.Count(trimmed, ";") != 0 {
		t.Errorf("totalAmountPaidQuery contains a semicolon, so it may be more than one statement: %s", trimmed)
	}
	if !strings.HasPrefix(strings.ToUpper(trimmed), "SELECT") {
		t.Errorf("totalAmountPaidQuery does not start with SELECT: %s", trimmed)
	}
	if strings.Contains(strings.ToUpper(trimmed), "DELETE") || strings.Contains(strings.ToUpper(trimmed), "UPDATE") {
		t.Errorf("totalAmountPaidQuery is not read-only: %s", trimmed)
	}
}

// TestTotalAmountPaidRunsTheSharedQuery is the check that the query constant is
// what actually reaches the server, rather than a second copy pasted into the
// function beside it.
func TestTotalAmountPaidRunsTheSharedQuery(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(totalAmountPaidQuery)).
		WillReturnRows(sqlmock.NewRows([]string{"coalesce"}).AddRow(37500.00))

	total, err := TotalAmountPaid(db)
	if err != nil {
		t.Fatalf("TotalAmountPaid: %v", err)
	}
	if total != 37500.00 {
		t.Errorf("TotalAmountPaid = %v, want 37500", total)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the query the function ran is not totalAmountPaidQuery: %v", err)
	}
}

// TestTotalAmountPaidReturnsZeroWhenNothingHasBeenApproved covers the driver's
// answer for a school with no approved payments.
//
// 0 comes back from the COALESCE, and the distinction it draws matters: an empty
// payments table is a school that has taken nothing, which is a figure the
// dashboard should show, not an error and not a blank.
func TestTotalAmountPaidReturnsZeroWhenNothingHasBeenApproved(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(totalAmountPaidQuery)).
		WillReturnRows(sqlmock.NewRows([]string{"coalesce"}).AddRow(0))

	total, err := TotalAmountPaid(db)
	if err != nil {
		t.Fatalf("TotalAmountPaid on an empty payments table: %v", err)
	}
	if total != 0 {
		t.Errorf("TotalAmountPaid = %v, want 0", total)
	}
}

// TestTotalAmountPaidReportsADatabaseFailure instead of returning zero.
//
// This is the difference between "the school has been paid nothing" and "the
// question could not be answered". Swallowing the error would print ₦0.00 on
// the dashboard of a school with millions in approved payments, and ₦0.00 looks
// like a fact.
func TestTotalAmountPaidReportsADatabaseFailure(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	sentinel := errors.New("connection reset by peer")
	mock.ExpectQuery(regexp.QuoteMeta(totalAmountPaidQuery)).WillReturnError(sentinel)

	total, err := TotalAmountPaid(db)
	if err == nil {
		t.Fatalf("TotalAmountPaid returned %v and no error when the query failed", total)
	}
	if !errors.Is(err, sentinel) {
		t.Errorf("TotalAmountPaid error = %v, want it to wrap %v so a caller can inspect it", err, sentinel)
	}
	if total != 0 {
		t.Errorf("TotalAmountPaid = %v alongside an error; a failed total must not be reported as a figure", total)
	}
	if !strings.Contains(err.Error(), "approved payments") {
		t.Errorf("TotalAmountPaid error = %q, which does not say what failed", err)
	}
}

// TestTotalAmountPaidToleratesANilDatabase documents the guard the handler
// relies on, so a dashboard built without a database connection renders a total
// rather than panicking.
func TestTotalAmountPaidToleratesANilDatabase(t *testing.T) {
	total, err := TotalAmountPaid(nil)
	if err != nil {
		t.Errorf("TotalAmountPaid(nil) returned an error: %v", err)
	}
	if total != 0 {
		t.Errorf("TotalAmountPaid(nil) = %v, want 0", total)
	}
}

package services

import (
	"database/sql"
	"errors"
	"fmt"
	"sync/atomic"

	"school-backend/helpers"
)

var migration040Active atomic.Bool

// SetMigration040Active sets whether Migration 040 semantics (normalized fee_type
// matching, is_active filtering, and allocated_principal_kobo accounting) are active.
func SetMigration040Active(active bool) {
	migration040Active.Store(active)
}

// IsMigration040Active reports whether Migration 040 semantics are active.
func IsMigration040Active() bool {
	return migration040Active.Load()
}

// FeeService answers the one question a payment status is made of:
// WHAT DOES THIS STUDENT STILL OWE?
//
// WHY THIS EXISTS AS ITS OWN SERVICE. Payment status was previously derived
// from the EXISTENCE of a payment row -- "does this student have a successful
// payment? then they are Paid". That is a different question from "have they
// paid what they owe", and the two disagree in both directions:
//
//   - A student who paid ₦60,000 of a ₦100,000 fee has a successful payment
//     row, so the old rule called them Paid while ₦40,000 was still owed.
//   - A student whose class has fees configured but who has paid nothing has
//     no successful row, so the same rule called them "not paid" without ever
//     saying how much was missing.
//
// Status is therefore computed from the outstanding BALANCE, not from the
// presence of a record:
//
//	Outstanding == 0  ->  PAID
//	Outstanding  > 0  ->  UNPAID
//
// THE ARITHMETIC IS NOT REIMPLEMENTED HERE. What is owed is read from
// fee_structures -- the school-defined table that students cannot influence --
// and what has been paid is summed from payments that are BOTH
// payment_status = 'success' (Paystack confirmed the money moved) and
// approval_status = 'approved' (the Main Admin accepted the payment). A payment
// that satisfies only the first is money sitting with the school that the school
// has not yet acknowledged, and it does not settle a fee. Both are the same
// sources PaymentHandler.GetOutstandingFees already uses, so the dashboard figure
// and the payment page figure cannot disagree.
//
// A PAYMENT SETTLES THE FEE IT WAS MADE FOR, AND ONLY THAT FEE. The paid total
// is scoped to fee types the school is CURRENTLY billing -- payments are joined
// to fee_structures on fee_type, so money recorded against a fee type that no
// longer has a structure does not reduce the balance on a different one.
//
// That scoping is what actually makes the dashboard and the payment page agree,
// and it was missing. GetOutstandingFees nets per fee type; this function
// summed every approved payment in the session and term regardless of fee type,
// against a TotalDue built only from the structures that still exist. Deleting a
// fee structure -- which the admin fee page does, and which the school will do
// whenever a fee is renamed or re-priced -- therefore left its payments counting
// against whatever was left. Concretely, on the school's live data a student
// billed 20,000 for "School Fees" showed PAID with nothing outstanding on the
// dashboard, because 27,500 of approved payments made for PTA Levy, TextBook,
// DUES and other since-deleted fee types were paying down the School Fees bill,
// while the payment page correctly showed 10,000 still owed for it.
//
// A student cannot pay a "PTA Levy" bill with money they paid towards "School
// Fees", and the reverse is equally true. Payments for a fee type the school has
// stopped billing are not destroyed or hidden by this -- they remain in the
// student's payment history and on their receipts. They simply stop settling a
// different fee. Reconciling that money is an office decision about a fee the
// school no longer raises, not something a balance query should decide silently.

// FeeStatus is the display status derived from a balance.
type FeeStatus string

const (
	// FeeStatusPaid means the student owes nothing for the current term.
	FeeStatusPaid FeeStatus = "PAID"
	// FeeStatusUnpaid means a balance remains.
	FeeStatusUnpaid FeeStatus = "UNPAID"
	// FeeStatusNoFees means the school has not configured any fee for this
	// student's class in the current session/term, so there is nothing to owe.
	//
	// This is deliberately NOT reported as PAID. A student in a class with no
	// fee structure has not demonstrated that they paid anything; calling that
	// "PAID" would put a green badge on an account the office may simply not
	// have billed yet, and would hide a misconfigured fee structure behind a
	// state that looks like success.
	FeeStatusNoFees FeeStatus = "NO FEES"
	// FeeStatusUnknown means the balance could not be computed -- no active
	// session or term is configured, or the lookup failed. It is distinct from
	// UNPAID so that an unconfigured school year does not read as every student
	// owing money.
	FeeStatusUnknown FeeStatus = "UNKNOWN"
)

// FeeBalance is one student's position for the current academic session and
// term.
type FeeBalance struct {
	StudentID   int
	ClassName   string
	SessionID   int
	SessionName string
	TermID      int
	TermName    string
	// TotalDue is the sum of every fee_structures amount for the student's
	// class in this session and term.
	TotalDue float64
	// TotalPaid is the sum of this session and term's approved payments that were
	// made against a fee type the school is currently billing. Money paid towards
	// a fee type with no current fee structure is deliberately excluded: it did
	// not settle any of the fees TotalDue is made of. See the file header.
	TotalPaid float64
	// Outstanding is TotalDue - TotalPaid, floored at zero. A student who has
	// overpaid does not carry a negative balance into the status calculation:
	// "owes nothing" and "is owed money" are both PAID, and a negative number
	// here would otherwise propagate into a sum over several fees.
	Outstanding float64
	Status      FeeStatus
}

// OutstandingForStudent computes a student's balance for the school's current
// active session and term.
//
// It returns a FeeBalance whose Status is FeeStatusUnknown with a nil error
// when the school has no active session or term. That is a real, supported
// state -- a school year that has not been set up yet -- and a dashboard must
// still render in it. An error is returned only when a query failed.
func OutstandingForStudent(db *sql.DB, studentID int) (FeeBalance, error) {
	balance := FeeBalance{StudentID: studentID, Status: FeeStatusUnknown}
	if db == nil || studentID <= 0 {
		return balance, nil
	}

	if err := db.QueryRow("SELECT COALESCE(class, '') FROM students WHERE id = $1", studentID).Scan(&balance.ClassName); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return balance, nil
		}
		return balance, fmt.Errorf("load student class: %w", err)
	}

	// No active session or term is a valid state, not a failure. helpers returns
	// a descriptive error for it; it is swallowed here on purpose, and the
	// caller gets FeeStatusUnknown rather than a 500 on a dashboard.
	sessionID, sessionName, err := helpers.ActiveAcademicSession(db)
	if err != nil {
		return balance, nil
	}
	termID, termName, err := helpers.ActiveTerm(db, sessionID)
	if err != nil {
		return balance, nil
	}
	balance.SessionID, balance.SessionName = sessionID, sessionName
	balance.TermID, balance.TermName = termID, termName

	// What is owed. fee_structures is keyed by class NAME through the classes
	// table, matching how every other fee query in this codebase resolves it.
	var due sql.NullFloat64
	dueQuery := `
		SELECT SUM(fs.amount)
		FROM fee_structures fs
		JOIN classes c ON c.id = fs.class_id
		WHERE c.name = $1 AND fs.session_id = $2 AND fs.term_id = $3
	`
	if IsMigration040Active() {
		dueQuery += ` AND fs.is_active = TRUE`
	}
	if err := db.QueryRow(dueQuery, balance.ClassName, sessionID, termID).Scan(&due); err != nil {
		return balance, fmt.Errorf("sum fee structures: %w", err)
	}
	if due.Valid {
		balance.TotalDue = RoundToTwoDecimals(due.Float64)
	}

	// What has been paid. BOTH conditions are required, and they answer two
	// different questions.
	//
	// payment_status = 'success' is the authoritative server-set state of the
	// PAYSTACK TRANSACTION (migration 010): it is written only by Paystack
	// verification and the webhook, never by the client. It means the gateway
	// confirmed that money moved.
	//
	// approval_status = 'approved' is the SCHOOL'S decision about that
	// transaction (migration 022): it is written only by the Main Admin. It
	// means the office accepted the payment.
	//
	// Only both together settle a fee. A payment Paystack verified that nobody
	// at the school has reviewed is 'success' + 'pending', and counting it here
	// would move a student's balance onto the gateway's word alone -- the
	// dashboard would show PAID the instant the checkout closed, which is
	// exactly the defect this distinction exists to fix. A rejected payment is
	// 'success' + 'rejected' and likewise does not count, so the fee stays
	// outstanding and can be paid again.
	//
	// The JOIN to fee_structures is the third condition, and it is what scopes a
	// payment to the fee it was made for. It reads naturally as "sum the approved
	// payments that were made against a fee this student is actually being billed
	// for", which is the only set TotalDue can be compared against -- see the file
	// header for the defect that made this necessary.
	if IsMigration040Active() {
		if err := db.QueryRow(`
			SELECT COALESCE(SUM(p.allocated_principal_kobo), 0)::NUMERIC / 100.0
			FROM payments p
			JOIN fee_structures fs
			  ON LOWER(BTRIM(fs.fee_type)) = LOWER(BTRIM(p.fee_type))
			 AND fs.session_id = $2
			 AND fs.term_id = $3
			 AND fs.is_active = TRUE
			JOIN classes c
			  ON c.id = fs.class_id
			 AND c.name = $4
			WHERE p.student_id = $1
			  AND p.academic_session_id = $2
			  AND p.term_id = $3
			  AND p.payment_status = 'success'
			  AND p.approval_status = 'approved'
		`, studentID, sessionID, termID, balance.ClassName).Scan(&balance.TotalPaid); err != nil {
			return balance, fmt.Errorf("sum payments: %w", err)
		}
	} else {
		if err := db.QueryRow(`
			SELECT COALESCE(SUM(p.amount_paid), 0)
			FROM payments p
			JOIN fee_structures fs
			  ON fs.fee_type = p.fee_type
			 AND fs.session_id = $2
			 AND fs.term_id = $3
			JOIN classes c
			  ON c.id = fs.class_id
			 AND c.name = $4
			WHERE p.student_id = $1
			  AND p.academic_session_id = $2
			  AND p.term_id = $3
			  AND p.payment_status = 'success'
			  AND p.approval_status = 'approved'
		`, studentID, sessionID, termID, balance.ClassName).Scan(&balance.TotalPaid); err != nil {
			return balance, fmt.Errorf("sum payments: %w", err)
		}
	}
	balance.TotalPaid = RoundToTwoDecimals(balance.TotalPaid)

	switch {
	case balance.TotalDue <= 0:
		balance.Status = FeeStatusNoFees
	default:
		balance.Status, balance.Outstanding = StatusForTotals(balance.TotalDue, balance.TotalPaid)
	}

	return balance, nil
}

// StatusForTotals is the status rule itself: given what a student owes for the
// term and what they have paid, what is their status, and what is left?
//
// It is exported and separate from OutstandingForStudent so that callers who
// already hold the two totals -- the payment page builds them per fee type --
// can reach the same answer without re-querying and without restating the rule.
// Two implementations of "outstanding > 0 means unpaid" is exactly the drift
// this whole service exists to prevent, and it is how the dashboard and the
// payment page could have ended up disagreeing about the same student.
//
// Outstanding is floored at zero: a student who has overpaid owes nothing, and
// a negative number would otherwise propagate into any sum taken over it.
func StatusForTotals(totalDue, totalPaid float64) (FeeStatus, float64) {
	if totalDue <= 0 {
		// Deliberately NOT PAID. See FeeStatusNoFees: a class with no fee
		// structure has not demonstrated payment.
		return FeeStatusNoFees, 0
	}
	outstanding := RoundToTwoDecimals(totalDue - totalPaid)
	if outstanding < 0 {
		outstanding = 0
	}
	if outstanding == 0 {
		return FeeStatusPaid, 0
	}
	return FeeStatusUnpaid, outstanding
}

// FeeStatusLabel renders a balance as the short string a dashboard badge
// shows. Kept beside the calculation so the two cannot drift apart.
func FeeStatusLabel(status FeeStatus) string {
	switch status {
	case FeeStatusPaid:
		return "Paid"
	case FeeStatusUnpaid:
		return "Unpaid"
	case FeeStatusNoFees:
		return "No fees on record"
	default:
		return "Not available"
	}
}

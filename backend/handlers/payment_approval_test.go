package handlers

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"school-backend/middleware"
	"school-backend/models"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gorilla/mux"
)

// This file covers the approval half of the payment state, which is the half a
// gateway cannot have an opinion about.
//
// A Paystack transaction has two independent outcomes and they were previously
// recorded as one. Paystack can tell the school that a card was charged; it
// cannot tell the school whether the office accepts the payment -- a transfer
// from a relative's account, a part payment made against the wrong child, a
// charge the bursar wants reversed before term starts. Collapsing the two meant
// a payment became "Paid" the moment the gateway answered, with nobody at the
// school having seen it, and it put the amount against the student's balance on
// the gateway's word alone.
//
// The state is now two columns. payment_status is Paystack's answer;
// approval_status is the school's. Only success + approved counts toward a
// balance. What follows tests the three things that has to mean in practice:
//
//  1. only the main admin may decide, and the refusal is server-side;
//  2. a decision writes approval_status and nothing else -- it never rewrites
//     what Paystack said;
//  3. a receipt follows a payment into 'approved' exactly once, however many
//     times the transition is asked for.

// approvalRequest builds the PUT the admin payments page makes.
//
// The URL variable is set with mux.SetURLVars rather than by putting the id in
// the path, because the mux router is what populates it in production and a
// test that passed an id some other way would be exercising a request the
// server never produces.
func approvalRequest(t *testing.T, paymentID, userID, role, body string) *http.Request {
	t.Helper()

	req := httptest.NewRequest(http.MethodPut, "/payment/"+paymentID+"/update", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = mux.SetURLVars(req, map[string]string{"id": paymentID})
	return middleware.WithIdentity(req, userID, role)
}

// newApprovalTestHandler wires the payment handler to a mocked database.
//
// No Paystack stub: the decision and the balance are both decided entirely
// inside PostgreSQL. Anything this handler asked a gateway would be a finding,
// and the mock makes it one -- an unexpected query fails the test.
func newApprovalTestHandler(t *testing.T) (*PaymentHandler, sqlmock.Sqlmock) {
	t.Helper()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("could not create the mock database: %v", err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("unmet database expectations: %v", err)
		}
		db.Close()
	})

	return &PaymentHandler{DB: db}, mock
}

// expectApprovalDecision queues the one UPDATE a decision makes, and asserts
// what it says on the way past.
//
// The statement is spelled out in full rather than matched loosely, because
// what it does NOT contain is as much of the requirement as what it does:
//
//   - it sets approval_status, approved_by and approved_at, and nothing else.
//     A version that also wrote payment_status = 'failed' would not match here.
//   - it is restricted to rows Paystack confirmed, so an unpaid attempt cannot
//     be approved into the student's balance.
//   - it is restricted to rows not already at the requested status, which is
//     what makes the receipt fire once per transition while still allowing
//     rejected -> approved.
//
// approved_by is pinned to the main admin's identity. That argument comes from
// the request context, and this expectation is what proves it: a handler that
// took the approver's name from the request body could not produce "admin"
// here unless the body happened to say so, and the body in every test below
// that matters deliberately says something else.
func expectApprovalDecision(mock sqlmock.Sqlmock, decision string, affected int64) {
	expectApprovalDecisionWithReason(mock, decision, "", affected)
}

// expectApprovalDecisionWithReason is the same statement, which also writes the
// decision's history row in the same breath (audit RSA-032).
func expectApprovalDecisionWithReason(mock sqlmock.Sqlmock, decision, reason string, affected int64) {
	mock.ExpectExec(`WITH prior AS \( SELECT id, approval_status FROM payments WHERE id = \$3 AND payment_status = 'success' AND approval_status IS DISTINCT FROM \$1::varchar AND \(approval_status = 'pending' OR \$4 <> ''\) FOR UPDATE \), history AS \( INSERT INTO payment_approval_events \(payment_id, previous_status, new_status, decided_by, reason\) SELECT id, approval_status, \$1::varchar, \$2::varchar, \$4 FROM prior \) UPDATE payments p SET approval_status = \$1::varchar, approved_by = \$2::varchar, approved_at = NOW\(\) FROM prior WHERE p.id = prior.id`).
		WithArgs(decision, testAdminID, testApprovalPaymentID, reason).
		WillReturnResult(sqlmock.NewResult(0, affected))
}

// expectDecisionNotApplied queues the read-back the handler does when the
// UPDATE moved no rows. It is how the handler tells "already decided" apart
// from "never paid", rather than assuming which one happened.
func expectDecisionNotApplied(mock sqlmock.Sqlmock, paymentStatus, approvalStatus string) {
	mock.ExpectQuery(`SELECT payment_status, approval_status FROM payments WHERE id = \$1`).
		WithArgs(testApprovalPaymentID).
		WillReturnRows(sqlmock.NewRows([]string{"payment_status", "approval_status"}).
			AddRow(paymentStatus, approvalStatus))
}

// expectReceiptReadBack queues the read that prepares the receipt after an
// approval. Only an approval makes this query: a rejection is the school
// declining a payment, and there is no good news to send about it.
//
// The column list is pinned, and the columns beyond the amount are the point.
// This row is handed to the mailer, and the receipt a family receives reports
// the payer, the method and the date -- so a read-back that fetched only the
// amount, the fee type and the reference, which is all the message this handler
// used to compose itself needed, would send a receipt with those fields empty.
// sqlmock matches the statement against this expectation, so dropping them from
// the SELECT fails here rather than reaching a family as a blank receipt.
func expectReceiptReadBack(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(`SELECT id, student_id, paid_by, amount_paid, date_paid, payment_succeed, payment_method, fee_type, payment_reference FROM payments WHERE id = \$1`).
		WithArgs(testApprovalPaymentID).
		WillReturnRows(sqlmock.NewRows([]string{"id", "student_id", "paid_by", "amount_paid", "date_paid", "payment_succeed", "payment_method", "fee_type", "payment_reference"}).
			AddRow(testPaymentID, testStudentID, "Ada Okoro", testAmountNaira, testDatePaid, true, "paystack", "Tuition", testReference))
}

// testDatePaid is the payment date the receipt read-back reports. Fixed rather
// than time.Now() so a receipt that printed the wrong row's date, or none at
// all, is visible in the message a test reads back.
var testDatePaid = time.Date(2026, time.March, 14, 9, 30, 0, 0, time.UTC)

// expectReceiptRecipient queues the student lookup the receipt addresses.
func expectReceiptRecipient(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(`SELECT id, full_name, email, reg_number FROM students WHERE id = \$1`).
		WithArgs(testStudentID).
		WillReturnRows(sqlmock.NewRows([]string{"id", "full_name", "email", "reg_number"}).
			AddRow(testStudentID, "Ada Okoro", "ada@example.com", "RCCU/2026/001"))
}

const (
	testApprovalPaymentID = "7"
	// testAdminID is the identity the auth middleware records for the main
	// admin -- a literal, not a row id, because the main admin is a configured
	// account rather than a person in the students/teachers/parents tables.
	testAdminID = "admin"
)

// TestOnlyTheMainAdminCanDecideAPayment is the business rule the whole
// endpoint exists to enforce: approval is the main admin's alone.
//
// EVERY ROLE IS DRIVEN, including the two that are easy to leave out. Admin
// staff are the interesting one -- they run the office day to day and the
// payments page is theirs, so "office staff can see the payment queue" reads
// like "office staff can settle a payment", and it does not. Teacher, student
// and parent are here because the endpoint takes an id from the URL and the
// answer must not depend on which portal the caller came from.
//
// The refusals are asserted to happen BEFORE any database work. No expectation
// is queued for a refused caller, so a handler that looked the payment up first
// -- and only then decided the caller had no business seeing it -- fails this
// test rather than passing it while leaking the row's existence.
//
// Note that this calls the handler directly, with the identity the auth
// middleware would have attached. That is deliberate: it is the request an
// attacker sends by hand, with curl or a script, without ever loading the admin
// page. Hiding the Approve button does nothing about it, and neither does
// anything in the template.
func TestOnlyTheMainAdminCanDecideAPayment(t *testing.T) {
	cases := []struct {
		role     string
		decision string
		allowed  bool
	}{
		{role: "admin", decision: models.PaymentApprovalApproved, allowed: true},
		{role: "admin", decision: models.PaymentApprovalRejected, allowed: true},
		{role: "admin_staff", decision: models.PaymentApprovalApproved, allowed: false},
		{role: "admin_staff", decision: models.PaymentApprovalRejected, allowed: false},
		{role: "teacher", decision: models.PaymentApprovalApproved, allowed: false},
		{role: "student", decision: models.PaymentApprovalApproved, allowed: false},
		{role: "parent", decision: models.PaymentApprovalApproved, allowed: false},
	}

	for _, tc := range cases {
		t.Run(tc.role+" "+tc.decision, func(t *testing.T) {
			sent := sealTestMail(t)
			handler, mock := newApprovalTestHandler(t)

			if tc.allowed {
				expectApprovalDecision(mock, tc.decision, 1)
				if tc.decision == models.PaymentApprovalApproved {
					expectReceiptReadBack(mock)
					expectReceiptRecipient(mock)
				}
			}

			rec := httptest.NewRecorder()
			handler.UpdatePaymentStatus(rec, approvalRequest(t, testApprovalPaymentID, tc.role,
				tc.role, `{"approval_status":"`+tc.decision+`"}`))

			if tc.allowed {
				if rec.Code != http.StatusOK {
					t.Fatalf("the main admin was refused with %d: %s", rec.Code, rec.Body.String())
				}
				return
			}

			if rec.Code != http.StatusForbidden {
				t.Fatalf("a %s request to %s a payment was answered %d, want %d. Only the main "+
					"admin may decide; this must hold for a hand-made HTTP request and not "+
					"only for a hidden button.\nbody: %s",
					tc.role, tc.decision, rec.Code, http.StatusForbidden, rec.Body.String())
			}
			if len(*sent) != 0 {
				t.Errorf("a refused %s decision still notified the family: %q",
					tc.role, firstMailSummary(*sent))
			}
			if strings.Contains(rec.Body.String(), "approved") {
				t.Errorf("the refusal tells the caller what the payment's state is: %s", rec.Body.String())
			}
		})
	}
}

// TestAPaymentCannotBeDecidedWithoutAnIdentity covers the caller who never
// authenticated at all -- no token, so nothing put an identity on the request.
//
// It has to be its own case because the role check above would refuse them
// anyway, and refusing an anonymous caller for the wrong reason is how a
// missing authentication check hides behind an authorization one.
func TestAPaymentCannotBeDecidedWithoutAnIdentity(t *testing.T) {
	handler, _ := newApprovalTestHandler(t)

	req := httptest.NewRequest(http.MethodPut, "/payment/"+testApprovalPaymentID+"/update",
		strings.NewReader(`{"approval_status":"approved"}`))
	req.Header.Set("Content-Type", "application/json")
	req = mux.SetURLVars(req, map[string]string{"id": testApprovalPaymentID})

	rec := httptest.NewRecorder()
	handler.UpdatePaymentStatus(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("an unauthenticated decision was answered %d, want %d: %s",
			rec.Code, http.StatusUnauthorized, rec.Body.String())
	}
}

// TestTheApprovalRouteAdmitsOnlyTheAdminRole repeats the rule at the wiring.
//
// The handler checks the role itself, so this is the second of two locks rather
// than the only one -- but the route is the lock a future edit is most likely
// to widen, by adding "admin_staff" to the list on the reasonable-sounding
// grounds that office staff use the payments page. That edit would be a
// privilege escalation, and this fails on it by name.
func TestTheApprovalRouteAdmitsOnlyTheAdminRole(t *testing.T) {
	source := mainSource(t)
	lineNo, line := routeLine(t, source, "/payment/{id}/update")

	match := roleGuard.FindStringSubmatch(line)
	if match == nil {
		t.Fatalf("main.go:%d registers /payment/{id}/update with no role guard, so any "+
			"authenticated user can approve payments.\n\t%s", lineNo, strings.TrimSpace(line))
	}

	granted := regexp.MustCompile(`"([^"]+)"`).FindAllStringSubmatch(match[1], -1)
	if len(granted) != 1 || granted[0][1] != "admin" {
		t.Errorf("main.go:%d admits %s to /payment/{id}/update, want only \"admin\". "+
			"Approving a payment is the main admin's alone.\n\t%s",
			lineNo, match[1], strings.TrimSpace(line))
	}
	if !strings.Contains(line, `Methods("PUT")`) {
		t.Errorf("main.go:%d does not restrict the approval route to PUT.\n\t%s",
			lineNo, strings.TrimSpace(line))
	}
}

// TestApprovingAPaymentRecordsTheMainAdminAndTellsTheFamily is the happy path,
// and it is where the receipt is now sent from.
//
// Three things are asserted together because they are one event. The row moves
// to approved; approved_by is the authenticated admin rather than anything the
// caller supplied; and the family is told -- which is the message that used to
// go out the moment Paystack answered, before anyone at the school had looked
// at the payment.
func TestApprovingAPaymentRecordsTheMainAdminAndTellsTheFamily(t *testing.T) {
	sent := sealTestMail(t)
	handler, mock := newApprovalTestHandler(t)

	expectApprovalDecision(mock, models.PaymentApprovalApproved, 1)
	expectReceiptReadBack(mock)
	expectReceiptRecipient(mock)

	rec := httptest.NewRecorder()
	handler.UpdatePaymentStatus(rec, approvalRequest(t, testApprovalPaymentID, testAdminID, "admin",
		`{"approval_status":"approved"}`))

	if rec.Code != http.StatusOK {
		t.Fatalf("approving a verified payment returned %d, want %d: %s",
			rec.Code, http.StatusOK, rec.Body.String())
	}
	if len(*sent) != 1 {
		t.Fatalf("approving a payment sent %d notification(s), want exactly 1 -- the receipt "+
			"is the school telling the family the fee is settled, and it is sent here and "+
			"nowhere else.", len(*sent))
	}
	// Addressed from the student's own record, which is what makes the receipt
	// reach the family the payment was for. The wording of the two receipt
	// messages is the email package's and is asserted there;
	// services/notification_service_test.go covers which of them each recipient
	// gets. What this asserts is that the message the school approves carries is
	// the receipt -- and the two tests below are what make "sent on approval" a
	// statement about the transition rather than about this request: a rejection
	// sends none, and a Paystack confirmation sends none.
	if (*sent)[0].To != "ada@example.com" {
		t.Errorf("the receipt was addressed to %q, want the student's own address from their "+
			"record (ada@example.com).", (*sent)[0].To)
	}
}

// TestAMailOutageDoesNotUndoAnApproval is the rule that separates the school's
// decision from telling anyone about it.
//
// The approval is written to PostgreSQL before any mail is attempted, and it
// stays written whatever the mail server does. The alternative -- failing the
// request because a receipt could not be delivered -- would report to the office
// that the payment is still awaiting their decision when they had just made it,
// and the natural response to that message is to approve it again. A mail
// server is the least reliable component this feature depends on and the one
// thing it must not be contingent on.
//
// The assertion is the response: the office is told the payment was approved,
// and sqlmock's met-expectations check confirms the UPDATE that recorded it
// actually ran. The failing mail seam is what makes the two independent.
func TestAMailOutageDoesNotUndoAnApproval(t *testing.T) {
	handler, mock := newApprovalTestHandler(t)

	expectApprovalDecision(mock, models.PaymentApprovalApproved, 1)
	expectReceiptReadBack(mock)
	expectReceiptRecipient(mock)

	// Every delivery fails, as it would with an unreachable or misconfigured
	// mail server.
	previous := notifyPaymentReceipt
	notifyPaymentReceipt = func(_ *sql.DB, _ models.Student, _ models.Payment) error {
		return errors.New("smtp: connection refused")
	}
	t.Cleanup(func() { notifyPaymentReceipt = previous })

	rec := httptest.NewRecorder()
	handler.UpdatePaymentStatus(rec, approvalRequest(t, testApprovalPaymentID, testAdminID, "admin",
		`{"approval_status":"approved"}`))

	if rec.Code != http.StatusOK {
		t.Fatalf("the receipt could not be delivered and the approval was answered %d, want "+
			"%d. The decision is recorded before the mail is attempted and must survive a "+
			"mail outage; reporting a failure here tells the office to approve the same "+
			"payment again.\nbody: %s", rec.Code, http.StatusOK, rec.Body.String())
	}

	var response struct {
		ApprovalStatus string `json:"approval_status"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("the approval response could not be read: %v", err)
	}
	if response.ApprovalStatus != models.PaymentApprovalApproved {
		t.Errorf("the approval was answered with approval_status %q, want %q",
			response.ApprovalStatus, models.PaymentApprovalApproved)
	}
}

// TestRejectingAPaymentDoesNotClaimTheGatewayFailed is the rule that keeps a
// rejected payment from being erased.
//
// Rejection means the school did not accept the payment. It does not mean the
// card was declined, and the row must not be rewritten to say it was. The
// statement expectation is where this bites: the UPDATE it queues sets
// approval_status and nothing else, so a handler that also wrote
// payment_status = 'failed' cannot satisfy it.
//
// The distinction matters beyond bookkeeping. Both 'success' and 'failed' are
// terminal in reconcilePayment, so a rejected payment recorded as 'failed'
// would leave a transaction that really did move money with no record that it
// happened -- and the school's own decision would be indistinguishable from the
// gateway's.
func TestRejectingAPaymentDoesNotClaimTheGatewayFailed(t *testing.T) {
	sent := sealTestMail(t)
	handler, mock := newApprovalTestHandler(t)

	expectApprovalDecision(mock, models.PaymentApprovalRejected, 1)
	// No receipt read-back is queued, and none may happen: there is no good
	// news to send about a payment the school refused.

	rec := httptest.NewRecorder()
	handler.UpdatePaymentStatus(rec, approvalRequest(t, testApprovalPaymentID, testAdminID, "admin",
		`{"approval_status":"rejected"}`))

	if rec.Code != http.StatusOK {
		t.Fatalf("rejecting a verified payment returned %d, want %d: %s",
			rec.Code, http.StatusOK, rec.Body.String())
	}
	if len(*sent) != 0 {
		t.Errorf("rejecting a payment notified the family: %q. A rejected payment is not a "+
			"settled one, and 'your payment was approved' is the last thing to send about it.",
			firstMailSummary(*sent))
	}
}

// TestAnUnverifiedPaymentCannotBeApproved is the guard that stops the balance
// moving without a naira having moved.
//
// A row that Paystack has not confirmed -- a pending attempt, one the student
// abandoned, one that failed -- must not be approvable. Approval is what makes
// the amount count toward the student's balance, so approving an unpaid attempt
// would clear a fee nobody paid for.
func TestAnUnverifiedPaymentCannotBeApproved(t *testing.T) {
	cases := []struct {
		name   string
		status string
	}{
		{name: "an attempt that was never paid", status: models.PaymentStatusPending},
		{name: "an attempt the student abandoned", status: models.PaymentStatusAbandoned},
		{name: "a charge that failed", status: models.PaymentStatusFailed},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sent := sealTestMail(t)
			handler, mock := newApprovalTestHandler(t)

			// The UPDATE matches nothing, because the WHERE clause requires
			// payment_status = 'success'.
			expectApprovalDecision(mock, models.PaymentApprovalApproved, 0)
			expectDecisionNotApplied(mock, tc.status, models.PaymentApprovalPending)

			rec := httptest.NewRecorder()
			handler.UpdatePaymentStatus(rec, approvalRequest(t, testApprovalPaymentID, testAdminID, "admin",
				`{"approval_status":"approved"}`))

			if rec.Code != http.StatusConflict {
				t.Fatalf("approving %s was answered %d, want %d -- an unconfirmed payment must "+
					"not be approvable, or it counts toward the student's balance without the "+
					"money having moved.\nbody: %s",
					tc.name, rec.Code, http.StatusConflict, rec.Body.String())
			}
			if len(*sent) != 0 {
				t.Errorf("refusing the approval still notified the family: %q", firstMailSummary(*sent))
			}
		})
	}
}

// TestARepeatedApprovalChangesNothingAndSendsNoSecondReceipt is receipt
// idempotency, which is the property that decides whether a family is told
// twice about one payment.
//
// The office double-clicks, or reloads the page and clicks again, or two
// administrators have the payments page open at once. None of that is an
// attack, and none of it may produce a second receipt. The guard is in the
// statement -- approval_status IS DISTINCT FROM $1 -- so the second request
// moves no rows and therefore finds nothing to notify about. What the handler
// does with "no rows moved" is checked here too: it re-reads the row and
// reports the request as already satisfied, rather than as an error.
func TestARepeatedApprovalChangesNothingAndSendsNoSecondReceipt(t *testing.T) {
	sent := sealTestMail(t)
	handler, mock := newApprovalTestHandler(t)

	expectApprovalDecision(mock, models.PaymentApprovalApproved, 0)
	expectDecisionNotApplied(mock, models.PaymentStatusSuccess, models.PaymentApprovalApproved)

	rec := httptest.NewRecorder()
	handler.UpdatePaymentStatus(rec, approvalRequest(t, testApprovalPaymentID, testAdminID, "admin",
		`{"approval_status":"approved"}`))

	if rec.Code != http.StatusOK {
		t.Fatalf("re-approving an approved payment returned %d, want %d -- the office asked "+
			"for a state the payment is already in, which is the outcome they wanted.\nbody: %s",
			rec.Code, http.StatusOK, rec.Body.String())
	}
	if len(*sent) != 0 {
		t.Errorf("re-approving one payment sent %d receipt(s), want none beyond the first. "+
			"A family told twice about one payment starts asking whether they were charged twice. "+
			"\nmessage: %q", len(*sent), firstMailSummary(*sent))
	}
}

// TestARejectedPaymentCanStillBeApproved is re-approval: the school declines a
// payment, the parent produces the paperwork, and the office accepts it after
// all.
//
// This is the case the receipt guard has to allow through. The transition runs
// rejected -> approved, which is a change of state, so the UPDATE matches and a
// receipt goes out -- exactly once, for that transition.
func TestARejectedPaymentCanStillBeApproved(t *testing.T) {
	sent := sealTestMail(t)
	handler, mock := newApprovalTestHandler(t)

	// The row was rejected earlier; the office has now decided the other way, and
	// says why, because the history has to explain the reversal.
	expectApprovalDecisionWithReason(mock, models.PaymentApprovalApproved, "bank confirmed the transfer", 1)
	expectReceiptReadBack(mock)
	expectReceiptRecipient(mock)

	rec := httptest.NewRecorder()
	handler.UpdatePaymentStatus(rec, approvalRequest(t, testApprovalPaymentID, testAdminID, "admin",
		`{"approval_status":"approved","reason":"bank confirmed the transfer"}`))

	if rec.Code != http.StatusOK {
		t.Fatalf("approving a previously rejected payment returned %d, want %d: %s",
			rec.Code, http.StatusOK, rec.Body.String())
	}
	if len(*sent) != 1 {
		t.Fatalf("approving a previously rejected payment sent %d notification(s), want "+
			"exactly 1 -- rejected -> approved is a real change of state and the family is "+
			"entitled to hear about it.", len(*sent))
	}
}

// TestOverturningADecisionRequiresAReason: without a reason the statement moves no
// row, nothing is written, and the admin is told what is missing.
func TestOverturningADecisionRequiresAReason(t *testing.T) {
	sent := sealTestMail(t)
	handler, mock := newApprovalTestHandler(t)

	expectApprovalDecision(mock, models.PaymentApprovalRejected, 0)
	expectDecisionNotApplied(mock, models.PaymentStatusSuccess, models.PaymentApprovalApproved)

	rec := httptest.NewRecorder()
	handler.UpdatePaymentStatus(rec, approvalRequest(t, testApprovalPaymentID, testAdminID, "admin",
		`{"approval_status":"rejected"}`))

	if rec.Code != http.StatusConflict {
		t.Fatalf("overturning an approval with no reason returned %d, want %d: %s", rec.Code, http.StatusConflict, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "reason") {
		t.Errorf("the refusal does not say what is missing: %s", rec.Body.String())
	}
	if len(*sent) != 0 {
		t.Errorf("a refused decision sent %d notification(s)", len(*sent))
	}
}

// TestAPaymentCannotBePushedBackIntoTheQueue is the one direction that is
// refused outright.
//
// 'pending' is the state a payment starts in. An endpoint that could set it
// would be a way to take a payment the school has already approved and put it
// back in the queue -- and every redelivered charge.success would be able to do
// the same thing. Nothing in this system moves a payment back to pending.
func TestAPaymentCannotBePushedBackIntoTheQueue(t *testing.T) {
	handler, _ := newApprovalTestHandler(t)

	rec := httptest.NewRecorder()
	handler.UpdatePaymentStatus(rec, approvalRequest(t, testApprovalPaymentID, testAdminID, "admin",
		`{"approval_status":"pending"}`))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("a decision of \"pending\" was answered %d, want %d -- only approved and "+
			"rejected are decisions.\nbody: %s", rec.Code, http.StatusBadRequest, rec.Body.String())
	}
}

// TestTheCallerCannotNameTheirOwnApprover is the difference between recording a
// decision and accepting a claim about one.
//
// approved_by is taken from the authenticated identity and never from the body,
// so the extra fields below are ignored. The expectation pins the second
// statement argument to the admin's own identity: a handler that read the
// approver out of the payload would put "somebody-else" there and fail.
func TestTheCallerCannotNameTheirOwnApprover(t *testing.T) {
	handler, mock := newApprovalTestHandler(t)

	expectApprovalDecision(mock, models.PaymentApprovalApproved, 1)
	expectReceiptReadBack(mock)
	expectReceiptRecipient(mock)

	rec := httptest.NewRecorder()
	handler.UpdatePaymentStatus(rec, approvalRequest(t, testApprovalPaymentID, testAdminID, "admin",
		`{"approval_status":"approved","approved_by":"somebody-else","approved_at":"2001-01-01T00:00:00Z","payment_status":"failed"}`))

	if rec.Code != http.StatusOK {
		t.Fatalf("an approval carrying extra fields was answered %d, want %d: %s",
			rec.Code, http.StatusOK, rec.Body.String())
	}
}

// TestARejectedPaymentStillCountsAsPaidByTheGateway is the other half of
// "rejection is not a gateway failure", and it is checked against the schema
// rather than the handler because a rejection does not touch these columns at
// all.
//
// What it protects is that the school's decision and Paystack's answer stay
// separately readable. The office can see that the money arrived and that the
// school declined it, which is the pair of facts a dispute is settled from. If
// rejection rewrote payment_status, the transaction would simply disappear.
func TestARejectedPaymentStillCountsAsPaidByTheGateway(t *testing.T) {
	updates := paymentsUpdateStatements(t, "UpdatePaymentStatus")
	if len(updates) == 0 {
		t.Fatal("UpdatePaymentStatus no longer updates a payment row")
	}

	for _, statement := range updates {
		setClause, found := setClauseOf(t, statement)
		if !found {
			t.Errorf("an UPDATE in UpdatePaymentStatus has no readable SET clause, so this "+
				"test cannot tell what it writes and neither can a reviewer:\n\t%s", statement)
			continue
		}
		for _, column := range []string{"payment_status", "payment_succeed"} {
			if strings.Contains(setClause, column) {
				t.Errorf("UpdatePaymentStatus assigns %s in a decision.\n\tSET %s\n"+
					"A decision about a payment is not a statement about what the gateway "+
					"did. Rejecting a payment the school does not accept must leave "+
					"payment_status = 'success' standing, so the transaction stays "+
					"identifiable as one Paystack settled -- and approving one must not "+
					"change whether the card was charged either.", column, setClause)
			}
		}
	}
}

// setClauseOf splits an UPDATE into its SET clause, so a check on what a
// statement assigns is not confused by a condition it happens to share a column
// name with. payment_status appears in the WHERE clause of the approval
// statement by design -- only a transaction Paystack confirmed may be decided --
// and reading the whole statement would report that as a write.
//
// A statement with no SET is not silently skipped: the caller is told, because
// "this test could not read the statement" and "this statement is correct" must
// not look the same.
func setClauseOf(t *testing.T, statement string) (string, bool) {
	t.Helper()

	_, after, found := strings.Cut(statement, " SET ")
	if !found {
		return "", false
	}
	setClause, _, _ := strings.Cut(after, " WHERE ")
	return setClause, true
}

// sqlLiteralsIn maps each top-level function in payment.go to the string
// literals its body contains, unquoted.
//
// It works on the syntax tree rather than on lines, and that is not
// over-engineering: the reconciliation statement is a multi-line backtick
// literal, and a line-based scan reads exactly one line of it -- the words
// "UPDATE payments" -- while reporting that it has found the whole statement.
// Every assertion then fails against a fragment, which is how this helper came
// to exist.
func sqlLiteralsIn(t *testing.T) map[string][]string {
	t.Helper()

	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "payment.go", nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("parse payment.go: %v", err)
	}

	literals := map[string][]string{}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			value, err := strconv.Unquote(lit.Value)
			if err != nil {
				// A malformed literal is a parse error, not a test failure; the
				// file would not have compiled.
				return true
			}
			literals[fn.Name.Name] = append(literals[fn.Name.Name], value)
			return true
		})
	}
	return literals
}

// paymentsUpdateStatements returns the statements in one function that run an
// UPDATE against the payments table.
func paymentsUpdateStatements(t *testing.T, function string) []string {
	t.Helper()

	var statements []string
	for _, literal := range sqlLiteralsIn(t)[function] {
		if strings.Contains(literal, "UPDATE payments") {
			statements = append(statements, literal)
		}
	}
	return statements
}

// TestOnlyTheApprovalHandlerWritesTheSchoolsDecision is the structural rule
// behind everything above: approved_by and approved_at are written in exactly
// one function.
//
// It is written as a scan over the file rather than as a list of functions to
// check, because the failure it guards against is a NEW function being added
// that writes them -- a second place that records an approval is a second place
// that can approve a payment, and the Paystack path used to be one. The scan
// finds every top-level function that assigns either column and requires the
// set to be exactly the approval handler.
func TestOnlyTheApprovalHandlerWritesTheSchoolsDecision(t *testing.T) {
	source := paymentCode(t)

	var writers []string
	for name, body := range functionsIn(source) {
		if strings.Contains(body, "approved_by =") || strings.Contains(body, "approved_at =") {
			writers = append(writers, name)
		}
	}
	sort.Strings(writers)

	if len(writers) != 1 || writers[0] != "UpdatePaymentStatus" {
		t.Errorf("payment.go writes approved_by / approved_at in %v, want only "+
			"[UpdatePaymentStatus]. These two columns record a person at the school "+
			"accepting a payment. A gateway confirming that a card was charged is not that, "+
			"and a second writer is a second way for a payment to become approved without "+
			"the main admin deciding.", writers)
	}
}

// TestTheReconcileStatementTypesItsParameters is the regression test for the
// SQLSTATE 42P08 outage, and it is a source assertion because the property it
// guards cannot be observed from a mocked database.
//
// WHAT WENT WRONG. The reconciliation statement uses $1 twice: once as the
// value assigned to payment_status, and once inside the approval CASE, as
// "WHEN $1 = 'success'". PostgreSQL deduces a parameter's type from every
// context it appears in, and those two contexts disagree:
//
//	SET payment_status = $1  ->  deduced from the assignment target.
//	                             payments.payment_status is VARCHAR(20),
//	                             so $1 is character varying.
//	WHEN $1 = 'success'      ->  both sides unknown, so the = is resolved
//	                             through the text operator and $1 is text.
//
// A parameter has exactly one type, so the server rejects the statement before
// executing it:
//
//	ERROR: inconsistent types deduced for parameter $1 (SQLSTATE 42P08)
//	DETAIL: text versus character varying
//
// Nothing was written, reconcilePayment returned an error, VerifyPayment
// answered 500, and the payment page told the student their payment could not
// be confirmed -- for a charge Paystack had already settled. The webhook failed
// the same way, so the school would not have learned about the payment either.
//
// THE FIX is $1::varchar on the second occurrence, which pins it to the type
// the column and the Go argument already are. The test below requires the cast
// AND requires the preservation branch to survive it, because those two things
// sit in the same expression and a fix for one must not cost the other.
//
// WHY THIS IS NOT A LIVE DATABASE TEST. Reproducing a 42P08 needs a real
// PostgreSQL, and this suite has none: sqlmock is a driver stub that never
// parses SQL. A version that connected to a server would skip itself in CI --
// and, worse, would have to CREATE and ALTER the payments table, which is not
// something a test should be able to do to a database it was pointed at. The
// statement is therefore pinned as text, and the live server run that confirmed
// this diagnosis and this fix is recorded in the change report, not here.
func TestTheReconcileStatementTypesItsParameters(t *testing.T) {
	updates := paymentsUpdateStatements(t, "reconcilePayment")
	if len(updates) != 1 {
		t.Fatalf("reconcilePayment runs %d UPDATEs against payments, want exactly 1 -- this "+
			"test pins that statement and cannot pin more than one", len(updates))
	}
	statement := updates[0]

	// Every placeholder that appears more than once has to be pinned to a type,
	// or PostgreSQL is free to deduce two different ones and refuse the
	// statement. $1 is the one that did.
	for _, placeholder := range repeatedPlaceholders(statement) {
		if !strings.Contains(statement, placeholder+"::") {
			t.Errorf("reconcilePayment's UPDATE uses %s in more than one context with no "+
				"explicit cast anywhere, so PostgreSQL deduces its type twice and they may "+
				"disagree:\n\tSQLSTATE 42P08: inconsistent types deduced for parameter %s\n"+
				"The failure is not a bad row, it is no row: the statement is rejected before "+
				"it runs, the callback answers 500, and a student who really paid is told "+
				"their payment could not be confirmed.\n\t%s",
				placeholder, placeholder, statement)
		}
	}

	// The cast has to be on the comparison, not somewhere that merely satisfies
	// a text search: "$1::varchar = 'success'" is what makes the CASE's own use
	// of $1 agree with the SET target's.
	if !strings.Contains(statement, "$1::varchar = 'success'") {
		t.Errorf("reconcilePayment's UPDATE does not compare $1::varchar to 'success'. "+
			"Casting is only a fix where the ambiguous use is:\n\t%s", statement)
	}

	// And the reason the cast exists must not be lost with it -- an
	// already-approved payment has to come out of reconciliation still
	// approved, or a duplicate charge.success silently un-approves a payment
	// the school has accepted.
	if !strings.Contains(statement, "WHEN approval_status = 'approved' THEN 'approved'") {
		t.Errorf("reconcilePayment's UPDATE no longer preserves an existing approval. "+
			"Paystack redelivers charge.success for days; a delivery arriving after the "+
			"main admin approved the payment must not push it back into the queue.\n\t%s",
			statement)
	}
	if !strings.Contains(statement, "THEN 'pending'") {
		t.Errorf("reconcilePayment's UPDATE no longer puts a verified payment into the "+
			"admin queue, so a successful payment would never be offered for approval."+
			"\n\t%s", statement)
	}
}

// repeatedPlaceholders returns the placeholders a statement uses more than once,
// in order. A placeholder used once has one context and therefore one deduced
// type; one used twice may have two, which is the shape of the 42P08 bug.
func repeatedPlaceholders(statement string) []string {
	seen := map[string]int{}
	var order []string
	for _, m := range regexp.MustCompile(`\$\d+`).FindAllString(statement, -1) {
		if seen[m] == 0 {
			order = append(order, m)
		}
		seen[m]++
	}

	var repeated []string
	for _, p := range order {
		if seen[p] > 1 {
			repeated = append(repeated, p)
		}
	}
	return repeated
}

// TestReconciliationNeverApprovesAPayment checks the Paystack path for the same
// columns, from the other side.
//
// expectReconcileUpdate in the webhook tests already pins the statement's
// arguments, which is what caught the six-argument version. What that cannot
// express is the absence of a column, so it is asserted here against the source:
// the reconciliation statement moves payment_status, payment_succeed,
// verified_at, gateway_response and approval_status -- and touches neither
// approved_by nor approved_at.
func TestReconciliationNeverApprovesAPayment(t *testing.T) {
	body, ok := functionsIn(paymentCode(t))["reconcilePayment"]
	if !ok {
		t.Fatal("payment.go no longer defines reconcilePayment")
	}
	for _, column := range []string{"approved_by", "approved_at"} {
		if strings.Contains(body, column) {
			t.Errorf("reconcilePayment mentions %s. Reconciliation establishes what Paystack "+
				"did -- it may verify a payment and it may not undo a school approval -- but "+
				"it never records a decision. Approving from here is what made a gateway "+
				"confirmation indistinguishable from the school accepting the payment.", column)
		}
	}

	// And the positive half: the statement has to actively refuse to undo an
	// approval. Paystack redelivers charge.success for days, so this is not a
	// theoretical ordering.
	if !strings.Contains(body, "WHEN approval_status = 'approved' THEN 'approved'") {
		t.Error("the reconciliation UPDATE does not preserve an existing approval. A " +
			"duplicate charge.success arriving after the main admin approved the payment " +
			"must not push it back into the queue.")
	}
}

// TestADuplicateWebhookCannotUndoAnApproval drives the ordering the rule above
// is about, on the path that actually produces it.
//
// Paystack redelivers charge.success, and it does so for days. By the time a
// late delivery arrives the main admin has usually approved the payment, and
// the duplicate must leave that alone. The row is terminal by then, so
// reconcilePayment stops at the short-circuit before it reaches any UPDATE --
// no write, and no second receipt.
func TestADuplicateWebhookCannotUndoAnApproval(t *testing.T) {
	sent := sealTestMail(t)
	paystack := successfulCharge()
	handler, mock := newWebhookTestHandler(t, paystack)

	// The row as the approval left it. The status is what reconcilePayment
	// reads first, and 'success' is terminal -- so only the lookup is queued.
	// Any UPDATE would be an unmet expectation and would fail this test.
	mock.ExpectQuery(`FROM payments WHERE payment_reference = \$1`).
		WithArgs(testReference).
		WillReturnRows(paymentRowColumns().AddRow(
			testPaymentID, testStudentID, "RCCU/2026/001", "JSS 1A", "Ada Okoro",
			"Ada Okoro", testAmountNaira, testNow(), true, "paystack",
			testReference, models.PaymentStatusSuccess, "Tuition",
		))

	rec := httptest.NewRecorder()
	handler.PaystackWebhook(rec, signedWebhook(t, webhookPayload("charge.success", testReference)))

	if rec.Code != http.StatusOK {
		t.Fatalf("a duplicate webhook for an approved payment was answered %d, want %d -- "+
			"Paystack would retry it indefinitely.\nbody: %s",
			rec.Code, http.StatusOK, rec.Body.String())
	}
	if paystack.verifyCalls != 0 {
		t.Errorf("a duplicate webhook re-verified a settled transaction %d time(s); the "+
			"stored terminal status should have short-circuited it", paystack.verifyCalls)
	}
	if len(*sent) != 0 {
		t.Errorf("a duplicate webhook sent %d receipt(s), want none: %q",
			len(*sent), firstMailSummary(*sent))
	}
}

// TestAFeeAwaitingApprovalIsStillOwed is the balance rule, stated as the three
// combinations the two columns can be in.
//
// This is the whole reason the columns are separate. A payment Paystack
// confirmed that the school has not decided about is money in the school's
// account and not a settled fee: the parent may have paid against the wrong
// child, or the office may not have reconciled it yet. Moving the balance on
// the gateway's word is the bug, and a rejected payment is the same statement
// with the decision made.
func TestAFeeAwaitingApprovalIsStillOwed(t *testing.T) {
	const feeAmount = 50000.0

	cases := []struct {
		name            string
		approvedPaid    float64
		pendingApproval float64
		wantPaid        float64
		wantOutstanding float64
		wantStatus      string
	}{
		{
			name:            "nothing paid at all",
			wantOutstanding: feeAmount,
			wantStatus:      "UNPAID",
		},
		{
			name:            "Paystack confirmed it and the school has not decided",
			pendingApproval: feeAmount,
			wantOutstanding: feeAmount,
			wantStatus:      "UNPAID",
		},
		{
			name:         "the school approved it",
			approvedPaid: feeAmount,
			wantPaid:     feeAmount,
			wantStatus:   "PAID",
		},
		{
			// The rejected payment is absent from both sums: it is not
			// approved, so it does not count, and the school has decided, so it
			// is not pending either. The fee simply stays due and can be paid
			// again.
			name:            "the school rejected it",
			wantOutstanding: feeAmount,
			wantStatus:      "UNPAID",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			handler, mock := newApprovalTestHandler(t)
			expectOutstandingLookups(mock, feeAmount, tc.approvedPaid, tc.pendingApproval)

			req := middleware.WithIdentity(
				httptest.NewRequest(http.MethodGet, "/payment/outstanding", nil), "11", "student")
			rec := httptest.NewRecorder()
			handler.GetOutstandingFees(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("the fee list was answered %d, want %d: %s",
					rec.Code, http.StatusOK, rec.Body.String())
			}

			var response struct {
				Status               string  `json:"status"`
				TotalPaid            float64 `json:"total_paid"`
				TotalPendingApproval float64 `json:"total_pending_approval"`
				Outstanding          float64 `json:"outstanding"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
				t.Fatalf("the fee list is not valid JSON: %v (%s)", err, rec.Body.String())
			}

			if response.TotalPaid != tc.wantPaid {
				t.Errorf("total_paid = %.2f, want %.2f. Only a payment that is both "+
					"payment_status = 'success' and approval_status = 'approved' has settled "+
					"a fee; anything else is money the school has not accepted.",
					response.TotalPaid, tc.wantPaid)
			}
			if response.Outstanding != tc.wantOutstanding {
				t.Errorf("outstanding = %.2f, want %.2f", response.Outstanding, tc.wantOutstanding)
			}
			if response.Status != tc.wantStatus {
				t.Errorf("status = %q, want %q", response.Status, tc.wantStatus)
			}

			// Money awaiting a decision is reported, but never as payment. It
			// explains why a fee the student has just paid still shows as owed
			// without pretending the payment settled.
			if response.TotalPendingApproval != tc.pendingApproval {
				t.Errorf("total_pending_approval = %.2f, want %.2f",
					response.TotalPendingApproval, tc.pendingApproval)
			}
			if tc.pendingApproval > 0 && response.TotalPaid != 0 {
				t.Errorf("a payment awaiting approval was counted as paid: total_paid = %.2f",
					response.TotalPaid)
			}
		})
	}
}

// expectOutstandingLookups queues the reads GetOutstandingFees makes: the
// student, the active session and term, the fee structure for the class, and
// the two payment sums.
//
// The two sums are queued with distinct patterns because their difference is
// the rule under test -- one counts approved payments, the other reports
// payments awaiting a decision, and a handler that swapped them would move the
// balance on the gateway's word.
func expectOutstandingLookups(mock sqlmock.Sqlmock, amountDue, approvedPaid, pendingApproval float64) {
	mock.ExpectQuery(`FROM students WHERE id = \$1 AND status = 'active'`).
		WithArgs("11").
		WillReturnRows(sqlmock.NewRows([]string{"id", "class"}).AddRow(11, "JSS 1"))
	mock.ExpectQuery(`FROM academic_sessions WHERE status = 'active'`).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).AddRow(1, "2025/2026"))
	mock.ExpectQuery(`FROM terms WHERE session_id = \$1 AND status = 'active'`).
		WithArgs(1).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).AddRow(2, "First Term"))
	mock.ExpectQuery(`FROM fee_structures fs`).
		WithArgs("JSS 1", 1, 2).
		WillReturnRows(sqlmock.NewRows([]string{"fee_type", "amount"}).AddRow("Tuition", amountDue))
	mock.ExpectQuery(`approval_status = 'approved'`).
		WithArgs(11, 1, 2, "Tuition").
		WillReturnRows(sqlmock.NewRows([]string{"coalesce"}).AddRow(approvedPaid))
	mock.ExpectQuery(`approval_status = 'pending'`).
		WithArgs(11, 1, 2, "Tuition").
		WillReturnRows(sqlmock.NewRows([]string{"coalesce"}).AddRow(pendingApproval))
}

// TestANewPaymentStartsUnpaidAndUndecided pins the state a payment is created
// in.
//
// approval_status is written explicitly as 'pending' rather than left to the
// column's DEFAULT, and that is not a style choice. The default is 'approved',
// which is what keeps every payment that existed before this change counting --
// and a new attempt inheriting it would be born approved, counting toward the
// student's balance before they had paid anything.
func TestANewPaymentStartsUnpaidAndUndecided(t *testing.T) {
	source := paymentCode(t)

	// The INSERT is read from the handler's source because the literal is in the
	// statement, not in a parameter: there is no argument a caller could supply
	// that reaches these columns.
	const insert = "INSERT INTO payments ("
	start := strings.Index(source, insert)
	if start < 0 {
		t.Fatal("payment.go no longer inserts a payment row")
	}
	statement := source[start:]
	if end := strings.Index(statement, "\n"); end >= 0 {
		statement = statement[:end]
	}

	if !strings.Contains(statement, "'pending', 'pending'") {
		t.Errorf("a new payment row is not created as payment_status = 'pending', "+
			"approval_status = 'pending'.\n\t%s", strings.TrimSpace(statement))
	}
	if strings.Contains(statement, "'approved'") {
		t.Errorf("a new payment row is created approved. approval_status must start at "+
			"'pending'; the only thing that may ever write 'approved' is the main admin "+
			"deciding.\n\t%s", strings.TrimSpace(statement))
	}
}

// TestAStudentCannotReachTheApprovalColumns is the closing check on the
// student-facing surface.
//
// A student has three ways to touch a payment: start one, verify one, and read
// their balance. None of them may carry an approval. The InitializePayment body
// is the one that takes input at all, and the state it creates is fixed in the
// statement above; the request struct has no field for it, so a body naming
// approval_status has nowhere to land.
func TestAStudentCannotReachTheApprovalColumns(t *testing.T) {
	source := paymentCode(t)

	body, ok := functionsIn(source)["InitializePayment"]
	if !ok {
		t.Fatal("payment.go no longer defines InitializePayment")
	}

	// The request the student sends. If a field is ever added here, this fails
	// and someone has to decide whether a browser should be naming an approval.
	const requestStruct = "var req struct {"
	start := strings.Index(body, requestStruct)
	if start < 0 {
		t.Fatalf("InitializePayment no longer declares a request struct, so what a student " +
			"may send can no longer be read here")
	}
	declaration := body[start:]
	if end := strings.Index(declaration, "}"); end >= 0 {
		declaration = declaration[:end]
	}
	for _, field := range []string{"approval", "approved", "status", "amount"} {
		if strings.Contains(strings.ToLower(declaration), field) {
			t.Errorf("InitializePayment's request accepts a %q field. The amount is computed "+
				"server-side from the fee structure and the approval is the main admin's; "+
				"neither may be named by the browser.\n\t%s",
				field, strings.TrimSpace(declaration))
		}
	}
}

// TestTheApprovalMigrationIsAdditiveAndKeepsExistingPaymentsCounting covers the
// schema change, which cannot be seen from the handler tests above.
//
// Migrations here run automatically on server start, inside one transaction,
// against the production database, with no dry run. The properties that has to
// make non-negotiable are that it only adds, that it is safe to run twice, and
// that it does not rewrite a single existing payment. The DEFAULT is the whole
// of the backward-compatibility story: every payment that existed before this
// change keeps counting toward a balance without anything being backfilled.
func TestTheApprovalMigrationIsAdditiveAndKeepsExistingPaymentsCounting(t *testing.T) {
	body, err := os.ReadFile(approvalMigrationPath)
	if err != nil {
		t.Fatalf("read migration: %v", err)
	}
	sql := string(body)
	upper := strings.ToUpper(sql)
	statements := stripSQLComments(upper)

	for _, banned := range []string{"DROP TABLE", "DROP COLUMN", "TRUNCATE", "DELETE FROM", "ALTER COLUMN"} {
		if strings.Contains(statements, banned) {
			t.Errorf("the approval migration contains %q. It runs automatically against the "+
				"production database on server start and must only add.", banned)
		}
	}
	// An UPDATE would be a backfill, and a backfill is a rewrite of payment
	// records the brief rules out entirely. The DEFAULT does the same job
	// without touching a row.
	if strings.Contains(statements, "UPDATE ") {
		t.Error("the approval migration contains an UPDATE. Existing payments are kept " +
			"counting by the column's DEFAULT, not by rewriting them; the migration must " +
			"not modify historical payment data.")
	}

	if !strings.Contains(sql, "ADD COLUMN IF NOT EXISTS approval_status") {
		t.Error("the migration does not add approval_status with IF NOT EXISTS, so a second " +
			"run against an already-migrated database aborts the shared startup transaction.")
	}
	if !strings.Contains(sql, "DEFAULT 'approved'") {
		t.Error("approval_status does not default to 'approved'. Every payment made before " +
			"this change was treated as settled and must stay that way; a default of " +
			"'pending' would silently un-settle the school's entire payment history.")
	}
	if !strings.Contains(sql, "CHECK (approval_status IN ('pending', 'approved', 'rejected'))") {
		t.Error("approval_status has no CHECK constraint, so a typo in a future writer " +
			"becomes a state nothing can interpret.")
	}
	if !strings.Contains(sql, "IF NOT EXISTS") || !strings.Contains(upper, "CREATE INDEX IF NOT EXISTS") {
		t.Error("the index is not created with IF NOT EXISTS, so a second run fails")
	}
}

// TestTheApprovalMigrationIsTheNextVersion checks the approval migration will
// actually run, and that every migration beside it will too.
//
// An applied migration is never re-run, and the runner orders by the numeric
// prefix, so a number already in use would either be skipped forever or
// applied out of order. Both leave the column missing while looking, from the
// outside, like a deployment that succeeded.
//
// The test used to assert that this migration WAS the highest-numbered one,
// which was a proxy for the invariant rather than the invariant itself: it held
// only until the next migration was legitimately added, and then failed for a
// reason that had nothing to do with a defect. It now checks the property that
// actually matters -- unique numbers, and an applied migration that keeps its
// own -- so adding 023_sms_notifications.sql on top of 022 is correctly an
// everyday event rather than a test failure.
func TestTheApprovalMigrationIsTheNextVersion(t *testing.T) {
	prefix := func(path string) int {
		t.Helper()
		name := filepath.Base(path)
		head, _, found := strings.Cut(name, "_")
		if !found {
			t.Fatalf("migration %q has no numeric prefix, so its order is undefined", name)
		}
		n := 0
		for _, r := range head {
			if r < '0' || r > '9' {
				t.Fatalf("migration %q has a non-numeric prefix %q", name, head)
			}
			n = n*10 + int(r-'0')
		}
		return n
	}

	paths, err := filepath.Glob(filepath.Join("..", "migrations", "*.sql"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("could not list the migrations directory: %v", err)
	}

	// NO TWO MIGRATIONS MAY SHARE A NUMBER. That is the invariant worth holding,
	// and it is the one this test was originally written to protect: the runner
	// records a migration by its number, so two files sharing one means the
	// second is never applied at all -- and it fails silently, because the runner
	// sees a number it has already recorded and moves on.
	byNumber := make(map[int][]string)
	highest := 0
	for _, path := range paths {
		v := prefix(path)
		byNumber[v] = append(byNumber[v], filepath.Base(path))
		if v > highest {
			highest = v
		}
	}
	for number, names := range byNumber {
		if len(names) > 1 {
			t.Errorf("migration number %d is claimed by %d files (%s). The runner records "+
				"migrations by number, so all but one of these would never be applied, and it "+
				"would fail silently.", number, len(names), strings.Join(names, ", "))
		}
	}

	// The approval migration must keep its own number. Renumbering an applied
	// migration is the other half of the same hazard, in the opposite direction:
	// the runner would treat it as new and run it a second time, or -- if the
	// number was reused -- skip whatever took its place.
	if filepath.Base(approvalMigrationPath) != "022_add_payment_approval_status.sql" {
		t.Errorf("the payment-approval migration has been renumbered to %s. An applied "+
			"migration must never be renumbered: the runner identifies it by number, so a "+
			"change means it is either run again or silently skipped.",
			filepath.Base(approvalMigrationPath))
	}

	// And the newest migration must still be a real file with a real number, which
	// is what the loop above would fail to notice if the directory were emptied.
	if highest < 22 {
		t.Errorf("the highest migration number is %d, below the payment-approval migration's "+
			"022; migrations appear to have been removed", highest)
	}
}

// approvalMigrationPath is the migration under test.
const approvalMigrationPath = "../migrations/022_add_payment_approval_status.sql"

// stripSQLComments removes -- comments so a banned word inside an explanatory
// sentence is not read as a statement. This migration is heavily commented on
// purpose -- the DEFAULT needs explaining to whoever applies it -- and the
// comments say things like "the migration must not modify historical payment
// data", which contains the word UPDATE often enough to matter.
func stripSQLComments(sql string) string {
	var kept []string
	for _, line := range strings.Split(sql, "\n") {
		if idx := strings.Index(line, "--"); idx >= 0 {
			line = line[:idx]
		}
		if strings.TrimSpace(line) != "" {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}

// paymentCode reads the payment handler's source with its comments removed.
//
// Four tests here assert about statements rather than about behaviour: that a
// column is absent from a write, and that only one function assigns it. Neither
// is expressible as a call expectation -- an expectation can require an argument
// to be present, not to be missing -- so they are read from the file.
//
// THE COMMENTS HAVE TO GO FIRST, and this is not fastidiousness. This file
// documents what was removed as carefully as what is there: reconcilePayment's
// own doc comment explains that it "used to set approved_by = 'paystack' and
// approved_at = NOW()", and a scan over the raw text finds those and reports
// the bug as still present. Parsing without parser.ParseComments drops every
// comment from the tree, so what is left is exactly the code, and a string
// literal -- which is where the SQL lives -- survives untouched.
func paymentCode(t *testing.T) string {
	t.Helper()

	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "payment.go", nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("parse payment.go: %v", err)
	}

	var buf bytes.Buffer
	if err := printer.Fprint(&buf, fset, file); err != nil {
		t.Fatalf("print payment.go: %v", err)
	}
	return buf.String()
}

// funcDecl matches a top-level function declaration and captures its name.
var funcDecl = regexp.MustCompile(`(?m)^func (?:\([^)]*\) )?(\w+)`)

// functionsIn splits a Go source file into its top-level functions.
//
// Nested literals are not separated out: a closure inside a function stays part
// of it, which is what the callers here want -- "nothing in this function, and
// nothing it calls inline, writes these columns".
func functionsIn(source string) map[string]string {
	matches := funcDecl.FindAllStringSubmatchIndex(source, -1)
	bodies := make(map[string]string, len(matches))

	for i, m := range matches {
		end := len(source)
		if i+1 < len(matches) {
			end = matches[i+1][0]
		}
		bodies[source[m[2]:m[3]]] = source[m[0]:end]
	}
	return bodies
}

// testNow is the timestamp the mocked payment rows carry as their date.
func testNow() time.Time {
	return time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
}

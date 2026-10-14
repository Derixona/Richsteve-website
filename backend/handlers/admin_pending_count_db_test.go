package handlers

import (
	"database/sql"
	"os"
	"strings"
	"testing"

	"school-backend/models"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// This file checks the "Pending Payments" count against a REAL PostgreSQL
// server, over rows written in every payment state the application can store.
//
// WHY A REAL DATABASE AND NOT A MOCK. The rest of this package's payment tests
// use go-sqlmock, and for the questions they ask a canned row is the right
// instrument. This is not one of those questions. The defect was that the count
// ran `WHERE payment_status = 'pending'` instead of
// `WHERE payment_status = 'success' AND approval_status = 'pending'` -- a claim
// about which rows a WHERE clause admits. A mock returns whatever rows the test
// author wrote down, so it cannot distinguish the two predicates, and it cannot
// fail when the wrong one is reintroduced. Only a server evaluating the clause
// against real rows can.
//
// IT IS OPT-IN AND SKIPS BY DEFAULT. Set PENDING_TEST_DATABASE_URL to a
// THROWAWAY database -- a scratch Neon branch, or a local Postgres:
//
//	PENDING_TEST_DATABASE_URL='postgres://user:pass@host/db?sslmode=require' \
//	    go test ./handlers/ -run TestPendingApprovalCount -v
//
// It is a separate variable from services' FEE_TEST_DATABASE_URL on purpose:
// these scenarios write their own temp tables and have nothing to do with the
// fee balance ones, so one variable should not switch both on. Like
// REGNUMBER_TEST_DATABASE_URL in package helpers, neither is wired to
// DATABASE_URL, so pointing one at the school's live database takes a deliberate
// act rather than an accident of environment.
//
// USE A DIRECT CONNECTION, NOT A POOLED ONE. Neon's "-pooler" endpoint -- and
// PgBouncer in transaction mode generally -- gives each transaction whichever
// backend server is free, so a temp table created in one transaction is absent
// in the next. Drop "-pooler" from the host to get the direct endpoint; the URL
// in backend/.env is the pooled one.
//
// WHAT IT TOUCHES: everything below is a TEMP table. A temp table lives in
// pg_temp, shadows a same-named permanent table for this session only, and is
// dropped by the server when the connection closes -- so even pointed at the
// live database these scenarios would write nothing that outlives them. That is
// a belt-and-braces property, not a licence to point it at the school's data,
// and the skip-by-default gate above stays.

// pendingTestDB opens the scratch database, or skips.
func pendingTestDB(t *testing.T) *sql.DB {
	t.Helper()

	dsn := strings.TrimSpace(os.Getenv("PENDING_TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("set PENDING_TEST_DATABASE_URL to a throwaway database to run the pending-count scenarios")
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open scratch database: %v", err)
	}
	// ONE connection, for the temp-table reason in the file header. Idle and
	// lifetime are pinned too, so the pool cannot retire the connection that owns
	// the temp tables between the seed and the count.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)
	db.SetConnMaxIdleTime(0)
	t.Cleanup(func() { db.Close() })

	if err := db.Ping(); err != nil {
		db.Close()
		t.Fatalf("NOT VERIFIED - scratch database unavailable: %v", err)
	}
	return db
}

// pendingSchema creates a temp `payments` table on the connection.
//
// The two status columns carry the REAL defaults and NOT NULL constraints
// (migrations 010 and 022), because they are load-bearing rather than
// decoration: approval_status defaults to 'approved' for backward compatibility,
// which is exactly the trap migration 022 documents. A schema using a different
// default would let a row inserted without an approval_status pass as decided
// when the real database would have called it decided too -- for the wrong
// reason, and without the test noticing.
func pendingSchema(t *testing.T, db *sql.DB) {
	t.Helper()

	if _, err := db.Exec(`CREATE TEMP TABLE payments (
		id              INTEGER PRIMARY KEY,
		student_id      INTEGER NOT NULL,
		amount_paid     NUMERIC(12, 2) NOT NULL CHECK (amount_paid > 0),
		payment_status  VARCHAR(20) NOT NULL DEFAULT 'pending',
		approval_status VARCHAR(20) NOT NULL DEFAULT 'approved'
	)`); err != nil {
		t.Fatalf("create temp payments table: %v", err)
	}
}

// seedPayment writes one payment row in a named state.
func seedPayment(t *testing.T, db *sql.DB, id int, amount float64, paymentStatus, approvalStatus string) {
	t.Helper()

	if _, err := db.Exec(
		`INSERT INTO payments (id, student_id, amount_paid, payment_status, approval_status)
		 VALUES ($1, 1, $2, $3, $4)`,
		id, amount, paymentStatus, approvalStatus,
	); err != nil {
		t.Fatalf("seed payment %d (%s/%s): %v", id, paymentStatus, approvalStatus, err)
	}
}

// paymentStates is every combination this application can store, each written
// out with the meaning the office attaches to it. It is the same six states the
// unit tests walk in admin_dashboard_pending_test.go; they are restated here
// because this file's question is which of them the SQL predicate admits, not
// which of them the Go row predicate reports.
//
// The failure text names the consequence for each state, so a regression reads
// as the office being sent the wrong queue rather than as an off-by-one.
var paymentStates = []struct {
	name             string
	paymentStatus    string
	approvalStatus   string
	inReviewQueue    bool
	consequenceIfNot string
}{
	{
		"a checkout the student has not finished",
		models.PaymentStatusPending, models.PaymentApprovalPending, false,
		"the card would report checkouts in flight, which carry no Approve or Reject button, as work waiting on the office",
	},
	{
		"settled and undecided",
		models.PaymentStatusSuccess, models.PaymentApprovalPending, true,
		"the card would under-report the office's queue, and Review Payments would open more rows than it announced",
	},
	{
		"settled and already approved",
		models.PaymentStatusSuccess, models.PaymentApprovalApproved, false,
		"the card would re-count work the office has already finished",
	},
	{
		"settled and already rejected",
		models.PaymentStatusSuccess, models.PaymentApprovalRejected, false,
		"the card would re-count work the office has already finished",
	},
	{
		"refused by the gateway",
		models.PaymentStatusFailed, models.PaymentApprovalPending, false,
		"the card would ask the office to review a payment that never became money",
	},
	{
		"an attempt the student walked away from",
		models.PaymentStatusAbandoned, models.PaymentApprovalPending, false,
		"the card would ask the office to review an abandoned checkout",
	},
}

// TestPendingApprovalCountCountsOnlyTheReviewQueue seeds one row in every state
// and requires the count to be exactly the review queue.
//
// This is the scenario the bug was reported as: with all six states present the
// old query returned the one gateway-pending row and none of the genuinely
// waiting ones. Seeding every state at once, rather than the two involved, is
// what makes the assertion a statement about the predicate rather than about a
// fixture.
func TestPendingApprovalCountCountsOnlyTheReviewQueue(t *testing.T) {
	db := pendingTestDB(t)
	pendingSchema(t, db)

	want := 0
	for i, state := range paymentStates {
		seedPayment(t, db, i+1, 10000, state.paymentStatus, state.approvalStatus)
		if state.inReviewQueue {
			want++
		}
	}

	// A SECOND unfinished checkout, and the reason it is here rather than left to
	// the state list is worth stating: with one row per state the queue holds 1
	// payment and the gateway-pending rows number 1 as well, so the old predicate
	// -- `payment_status = 'pending'` -- would return exactly the expected value
	// and this test would pass on the very defect it exists to catch. Giving the
	// two populations different sizes is what makes the assertion discriminate
	// between them.
	seedPayment(t, db, len(paymentStates)+1, 10000, models.PaymentStatusPending, models.PaymentApprovalPending)

	got, err := countPaymentsAwaitingApproval(db)
	if err != nil {
		t.Fatalf("countPaymentsAwaitingApproval: %v", err)
	}
	if got != want {
		t.Errorf("countPaymentsAwaitingApproval = %d, want %d -- the queue is the settled-but-undecided rows and nothing else", got, want)
		for _, state := range paymentStates {
			t.Logf("  %s: payment_status=%q approval_status=%q in review queue=%v -- %s",
				state.name, state.paymentStatus, state.approvalStatus, state.inReviewQueue, state.consequenceIfNot)
		}
	}
}

// TestPendingApprovalCountIgnoresGatewayPending is the original defect, stated
// as the count it produced.
//
// A dashboard full of checkouts nobody has finished is a dashboard with no work
// on it. The old predicate reported every one of these as a pending payment,
// which is why the card and the review page it links to disagreed.
func TestPendingApprovalCountIgnoresGatewayPending(t *testing.T) {
	db := pendingTestDB(t)
	pendingSchema(t, db)

	for i := 0; i < 5; i++ {
		seedPayment(t, db, i+1, 10000, models.PaymentStatusPending, models.PaymentApprovalPending)
	}

	got, err := countPaymentsAwaitingApproval(db)
	if err != nil {
		t.Fatalf("countPaymentsAwaitingApproval: %v", err)
	}
	if got != 0 {
		t.Errorf("countPaymentsAwaitingApproval = %d with five unfinished checkouts and nothing else, want 0 -- a transaction Paystack has not processed is not a payment the office can review", got)
	}
}

// TestPendingApprovalCountIsACountNotAnAmount holds the figure to being a number
// of payments. The card's label promises a count; two payments summing to
// 12000 must read as 2.
func TestPendingApprovalCountIsACountNotAnAmount(t *testing.T) {
	db := pendingTestDB(t)
	pendingSchema(t, db)

	seedPayment(t, db, 1, 5000, models.PaymentStatusSuccess, models.PaymentApprovalPending)
	seedPayment(t, db, 2, 7000, models.PaymentStatusSuccess, models.PaymentApprovalPending)

	got, err := countPaymentsAwaitingApproval(db)
	if err != nil {
		t.Fatalf("countPaymentsAwaitingApproval: %v", err)
	}
	if got != 2 {
		t.Errorf("countPaymentsAwaitingApproval = %d for two payments totalling 12000, want 2 -- this figure is a number of payments, not an amount", got)
	}
}

// TestPendingApprovalCountAgreesWithTheRowPredicate is the divergence guard at
// the data level.
//
// adminPaymentRow.AwaitingApproval is the rule that decides which rows get
// Approve and Reject buttons, so it is the rule that decides what the review
// page shows. The count is written in SQL and the rule in Go; if the two ever
// select different rows, the card announces a queue the page does not open.
//
// It compares them over the same rows rather than against a fixed number, so it
// keeps holding as states are added: a new state that the SQL admits and the Go
// rule does not -- or the reverse -- fails here with both answers named.
func TestPendingApprovalCountAgreesWithTheRowPredicate(t *testing.T) {
	db := pendingTestDB(t)
	pendingSchema(t, db)

	for i, state := range paymentStates {
		seedPayment(t, db, i+1, 10000, state.paymentStatus, state.approvalStatus)
	}
	// A second row in the queue, so the two techniques cannot agree by both
	// reporting a count of one.
	seedPayment(t, db, 99, 2500, models.PaymentStatusSuccess, models.PaymentApprovalPending)

	counted, err := countPaymentsAwaitingApproval(db)
	if err != nil {
		t.Fatalf("countPaymentsAwaitingApproval: %v", err)
	}

	rows, err := db.Query("SELECT id, amount_paid, payment_status, approval_status FROM payments ORDER BY id")
	if err != nil {
		t.Fatalf("read the rows back: %v", err)
	}
	defer rows.Close()

	offered := 0
	for rows.Next() {
		var row adminPaymentRow
		if err := rows.Scan(&row.ID, &row.AmountPaid, &row.PaymentStatus, &row.ApprovalStatus); err != nil {
			t.Fatalf("scan payment row: %v", err)
		}
		if row.AwaitingApproval() {
			offered++
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read the rows back: %v", err)
	}

	if counted != offered {
		t.Errorf("the card counts %d payments awaiting approval but the review page offers Approve/Reject on %d -- the card announces a queue the page does not open", counted, offered)
	}
	if offered != 2 {
		t.Fatalf("the fixture offers %d rows with a decision, want 2 -- the comparison above is only meaningful if the queue is neither empty nor everything", offered)
	}
}

// TestPendingApprovalCountScenariosRunOnlyWhenAsked documents the gate, so the
// skip is visible as a decision rather than mistaken for a passing suite.
func TestPendingApprovalCountScenariosRunOnlyWhenAsked(t *testing.T) {
	if strings.TrimSpace(os.Getenv("PENDING_TEST_DATABASE_URL")) == "" {
		t.Skip("PENDING_TEST_DATABASE_URL is unset, so the pending-count scenarios above did not run against a real server")
	}
	t.Log("PENDING_TEST_DATABASE_URL is set, so the pending-count scenarios do run")
}

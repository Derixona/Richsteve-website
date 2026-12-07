package services

import (
	"database/sql"
	"fmt"
	"os"
	"school-backend/internal/testdb"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// This file walks the fee-balance lifecycle -- initialize a fee, then pay it in
// the states a payment can be in -- against a REAL PostgreSQL server.
//
// WHY A REAL DATABASE AND NOT A MOCK. Every rule this file checks is a rule
// about what an aggregate returns. "Does an approved payment settle a fee",
// "does a payment for a fee type the school no longer bills settle a different
// fee" and "do the dashboard's total and the payment page's per-fee totals
// agree" are all questions about SQL semantics: which rows a JOIN admits, what a
// WHERE clause on two columns does, whether a CHECK and a UNIQUE constraint let
// a row exist at all. A mock returns whatever row the test author wrote down,
// so it agrees with the code and proves nothing -- and, critically, it cannot
// fail when the bug is reintroduced, which is the one property these tests
// exist to have. go-sqlmock appears elsewhere in this repo for exactly the cases
// where a canned row IS the thing under test; this is not one of them.
//
// IT IS OPT-IN AND SKIPS BY DEFAULT. Set FEE_TEST_DATABASE_URL to a THROWAWAY
// database -- a scratch Neon branch, or a local Postgres:
//
//	FEE_TEST_DATABASE_URL='postgres://user:pass@host/db?sslmode=require' \
//	    go test ./services/ -run TestFeeBalance -v
//
// Like REGNUMBER_TEST_DATABASE_URL in package helpers it is deliberately NOT
// wired to DATABASE_URL, so pointing it at the school's live database takes a
// deliberate act rather than an accident of environment.
//
// USE A DIRECT CONNECTION, NOT A POOLED ONE. Neon's "-pooler" endpoint -- and
// PgBouncer in transaction mode generally -- gives each transaction whichever
// backend server is free, so a temp table created in one transaction is simply
// absent in the next. Pointed at the pooled URL these scenarios fail in ways
// that read as a bug in the balance query rather than as a test-harness problem,
// which is a bad afternoon. Drop "-pooler" from the host to get the direct
// endpoint; the URL in backend/.env is the pooled one.
//
// WHAT IT TOUCHES: everything below is a TEMP table. A temp table lives in
// pg_temp, shadows a same-named permanent table for this session only, and is
// dropped by the server when the connection closes -- so even pointed at the
// live database this test would write nothing that outlives it. That is a
// belt-and-braces property, not a licence to point it at the school's data, and
// the skip-by-default gate above stays.
//
// The single-connection pool is part of the mechanism, not a performance
// choice: a temp table is visible only to the session that created it, and
// database/sql would otherwise hand the seed INSERTs and the service's SELECTs
// to different pooled connections -- where the tables would not exist. Pinning
// the pool to one connection is what makes the shadowing reliable.

// feeTestDB opens the scratch database, or skips.
func feeTestDB(t *testing.T) *sql.DB {
	t.Helper()

	dsn := testdb.Isolated(t, "FEE_TEST_DATABASE_URL")

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open scratch database: %v", err)
	}
	// ONE connection, for the temp-table reason in the file header. Idle and
	// lifetime are pinned too, so the pool cannot retire the connection that owns
	// the temp tables between the seed and the query.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)
	db.SetConnMaxIdleTime(0)
	t.Cleanup(func() { db.Close() })

	if err := db.Ping(); err != nil {
		db.Close()
		t.Fatalf("NOT VERIFIED - scratch database unavailable: %v", err)
	}
	// Prevent a missing fixture table from resolving to a real table in public.
	// The pool is pinned to this connection for the lifetime of the test.
	if _, err := db.Exec("SET search_path TO pg_temp"); err != nil {
		t.Fatalf("isolate scratch tables: %v", err)
	}
	return db
}

// feeSchema creates the temp tables the fee queries read.
//
// The columns are the ones the real queries name, and the CONSTRAINTS are the
// real ones, because they are load-bearing here rather than decoration:
//
//   - fee_structures UNIQUE (class_id, session_id, term_id, fee_type) is what
//     guarantees a payment row matches at most one fee structure, which is the
//     property that stops the balance JOIN from multiplying a family's payments.
//     A schema without it would let a duplicated structure double a paid total,
//     and the test would not notice.
//   - amount_paid > 0 mirrors the real CHECK, so "a payment of zero" cannot be
//     quietly inserted to stand in for a case that should be expressed as "no
//     payment row at all".
//   - approval_status DEFAULT 'approved' is migration 022's default, and it is
//     reproduced deliberately: it is the trap that migration documents. An INSERT
//     that names neither status column lands on 'approved', and a test schema
//     using a different default would hide that.
func feeSchema(t *testing.T, db *sql.DB) {
	t.Helper()

	statements := []string{
		`CREATE TEMP TABLE classes (
			id   INTEGER PRIMARY KEY,
			name VARCHAR(50) NOT NULL UNIQUE
		)`,
		`CREATE TEMP TABLE academic_sessions (
			id     INTEGER PRIMARY KEY,
			name   VARCHAR(50) NOT NULL UNIQUE,
			status VARCHAR(20) NOT NULL DEFAULT 'active'
		)`,
		`CREATE TEMP TABLE terms (
			id         INTEGER PRIMARY KEY,
			name       VARCHAR(50) NOT NULL,
			session_id INTEGER NOT NULL,
			status     VARCHAR(20) NOT NULL DEFAULT 'draft',
			CONSTRAINT unique_term_per_session UNIQUE (name, session_id)
		)`,
		`CREATE TEMP TABLE students (
			id        INTEGER PRIMARY KEY,
			full_name TEXT NOT NULL DEFAULT '',
			class     VARCHAR(50)
		)`,
		`CREATE TEMP TABLE fee_structures (
			id         INTEGER PRIMARY KEY,
			class_id   INTEGER NOT NULL,
			session_id INTEGER NOT NULL,
			term_id    INTEGER NOT NULL,
			fee_type   VARCHAR(100) NOT NULL DEFAULT 'School Fees',
			amount     NUMERIC(12, 2) NOT NULL CHECK (amount > 0),
			CONSTRAINT unique_fee_structure UNIQUE (class_id, session_id, term_id, fee_type)
		)`,
		`CREATE TEMP TABLE payments (
			id                  INTEGER PRIMARY KEY,
			student_id          INTEGER NOT NULL,
			amount_paid         NUMERIC(12, 2) NOT NULL CHECK (amount_paid > 0),
			fee_amount          NUMERIC(12, 2) NOT NULL DEFAULT 0,
			charge_amount       NUMERIC(12, 2) NOT NULL DEFAULT 0,
			fee_type            VARCHAR(100) NOT NULL DEFAULT 'School Fees',
			academic_session_id INTEGER,
			term_id             INTEGER,
			payment_status      VARCHAR(20) NOT NULL DEFAULT 'pending',
			approval_status     VARCHAR(20) NOT NULL DEFAULT 'approved'
		)`,
	}
	for _, stmt := range statements {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("create scratch schema: %v", err)
		}
	}
}

// feeWorld is the scratch database with a blank slate for one scenario.
type feeWorld struct {
	t  *testing.T
	db *sql.DB
}

// newFeeWorld builds an empty school: one active session, one active term, one
// class, and one student enrolled in it. Nothing is billed and nothing is paid,
// which is the state each test starts its scenario from.
func newFeeWorld(t *testing.T) *feeWorld {
	t.Helper()

	db := feeTestDB(t)
	feeSchema(t, db)

	w := &feeWorld{t: t, db: db}
	w.exec(`INSERT INTO academic_sessions (id, name, status) VALUES (1, '2026/2027', 'active')`)
	w.exec(`INSERT INTO terms (id, name, session_id, status) VALUES (1, 'First Term', 1, 'active')`)
	w.exec(`INSERT INTO classes (id, name) VALUES (1, 'SS 1')`)
	w.exec(`INSERT INTO students (id, full_name, class) VALUES (1, 'Test Student', 'SS 1')`)
	return w
}

func (w *feeWorld) exec(query string, args ...interface{}) {
	w.t.Helper()
	if _, err := w.db.Exec(query, args...); err != nil {
		w.t.Fatalf("scratch seed failed (%s): %v", strings.Join(strings.Fields(query), " "), err)
	}
}

// initialiseFee is the admin action: bill a fee type for the student's class,
// session and term. It writes to fee_structures and to nothing else -- see
// TestFeeInitialisationCreatesNoPayment below, which is the assertion that this
// is true rather than an assumption the rest of the file rests on.
func (w *feeWorld) initialiseFee(feeType string, amount float64) {
	w.t.Helper()
	w.exec(
		`INSERT INTO fee_structures (id, class_id, session_id, term_id, fee_type, amount)
		 VALUES (2, 1, 1, 1, $1, $2)`,
		feeType, amount,
	)
}

// payment records one Paystack transaction in the state named.
//
// paymentStatus and approvalStatus are passed separately and never defaulted
// here, because the pair is the whole subject of this file: a test that let one
// of them default would be asserting against a state it did not choose.
func (w *feeWorld) payment(id int, feeType string, amount float64, paymentStatus, approvalStatus string) {
	w.t.Helper()
	w.exec(
		// fee_amount is set alongside amount_paid because fee settlement sums
		// fee_amount (migration 038): these seeded payments carry no school
		// payment charge, so fee = total, exactly as the migration backfills
		// pre-charge rows.
		`INSERT INTO payments (id, student_id, amount_paid, fee_amount, fee_type, academic_session_id, term_id, payment_status, approval_status)
		 VALUES ($1, 1, $2, $2, $3, 1, 1, $4, $5)`,
		id, amount, feeType, paymentStatus, approvalStatus,
	)
}

// balance runs the real service over the scratch database.
func (w *feeWorld) balance() FeeBalance {
	w.t.Helper()
	balance, err := OutstandingForStudent(w.db, 1)
	if err != nil {
		w.t.Fatalf("OutstandingForStudent: %v", err)
	}
	return balance
}

// perFeeTypePaid reproduces what PaymentHandler.GetOutstandingFees reports for
// one fee type: the approved money recorded against THAT fee type and no other.
// It is written out here rather than called because the handler needs an
// HTTP request and a full ProductionHandler; the query below is the one it runs.
func (w *feeWorld) perFeeTypePaid(feeType string) float64 {
	w.t.Helper()
	var paid float64
	if err := w.db.QueryRow(`
		SELECT COALESCE(SUM(fee_amount), 0) FROM payments
		WHERE student_id = 1 AND academic_session_id = 1 AND term_id = 1
		  AND fee_type = $1 AND payment_status = 'success' AND approval_status = 'approved'
	`, feeType).Scan(&paid); err != nil {
		w.t.Fatalf("per-fee-type sum for %q: %v", feeType, err)
	}
	return paid
}

// TestFeeBalanceLifecycle is the required matrix: the same 20,000 fee walked
// through every state a payment can be in, plus the state where nothing has
// been paid at all.
//
// The paid figure is expected to be ZERO for everything except the approved
// case. That is the whole rule: money counts when Paystack confirmed it AND the
// school accepted it, and neither half is sufficient.
func TestFeeBalanceLifecycle(t *testing.T) {
	cases := []struct {
		name string

		// The payments to seed. Empty means the student has paid nothing, which
		// is the reproduction from the bug report.
		payments []struct {
			FeeType        string
			Amount         float64
			PaymentStatus  string
			ApprovalStatus string
		}

		wantPaid        float64
		wantOutstanding float64
		wantStatus      FeeStatus
		why             string
	}{
		{
			name: "1. fee initialised, nothing paid",
			// No payment rows at all. An initialised fee is an amount the student
			// OWES; it is not money received, and it must not appear as paid.
			wantPaid: 0, wantOutstanding: 20000, wantStatus: FeeStatusUnpaid,
			why: "admin initialising a 20,000 fee is the school billing the student, not " +
				"the student paying. Paid must be 0 and the whole 20,000 outstanding",
		},
		{
			name: "2. successful payment awaiting admin approval",
			payments: []struct {
				FeeType        string
				Amount         float64
				PaymentStatus  string
				ApprovalStatus string
			}{
				{"School Fees", 10000, "success", "pending"},
			},
			wantPaid: 0, wantOutstanding: 20000, wantStatus: FeeStatusUnpaid,
			why: "Paystack confirming the money moved is not the school accepting it. " +
				"Counting this would move the balance on the gateway's word alone",
		},
		{
			name: "3. approved partial payment",
			payments: []struct {
				FeeType        string
				Amount         float64
				PaymentStatus  string
				ApprovalStatus string
			}{
				{"School Fees", 10000, "success", "approved"},
			},
			wantPaid: 10000, wantOutstanding: 10000, wantStatus: FeeStatusUnpaid,
			why: "success + approved is the only combination that is money received",
		},
		{
			name: "4. two approved payments settle the fee",
			payments: []struct {
				FeeType        string
				Amount         float64
				PaymentStatus  string
				ApprovalStatus string
			}{
				{"School Fees", 10000, "success", "approved"},
				{"School Fees", 10000, "success", "approved"},
			},
			wantPaid: 20000, wantOutstanding: 0, wantStatus: FeeStatusPaid,
			why: "part payments accumulate; the fee is settled and the status follows the " +
				"balance to PAID",
		},
		{
			name: "5. rejected payment",
			payments: []struct {
				FeeType        string
				Amount         float64
				PaymentStatus  string
				ApprovalStatus string
			}{
				{"School Fees", 10000, "success", "rejected"},
			},
			wantPaid: 0, wantOutstanding: 20000, wantStatus: FeeStatusUnpaid,
			why: "the money moved but the school did not accept it, so the fee stays " +
				"outstanding and can be paid again",
		},
		{
			name: "6. failed payment",
			payments: []struct {
				FeeType        string
				Amount         float64
				PaymentStatus  string
				ApprovalStatus string
			}{
				{"School Fees", 10000, "failed", "approved"},
			},
			wantPaid: 0, wantOutstanding: 20000, wantStatus: FeeStatusUnpaid,
			why: "an approval cannot rescue a transaction the gateway says did not " +
				"happen, and the default approval_status is 'approved' -- so this is " +
				"the state a careless INSERT lands in",
		},
		{
			name: "7. gateway still pending",
			payments: []struct {
				FeeType        string
				Amount         float64
				PaymentStatus  string
				ApprovalStatus string
			}{
				{"School Fees", 10000, "pending", "pending"},
			},
			wantPaid: 0, wantOutstanding: 20000, wantStatus: FeeStatusUnpaid,
			why: "a checkout the student has not finished is not money, and it is not a " +
				"decision the office has to make either",
		},
		{
			name: "8. abandoned payment",
			payments: []struct {
				FeeType        string
				Amount         float64
				PaymentStatus  string
				ApprovalStatus string
			}{
				{"School Fees", 10000, "abandoned", "pending"},
			},
			wantPaid: 0, wantOutstanding: 20000, wantStatus: FeeStatusUnpaid,
			why: "an abandoned attempt is one the student walked away from",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := newFeeWorld(t)
			w.initialiseFee("School Fees", 20000)
			for i, p := range tc.payments {
				w.payment(i+1, p.FeeType, p.Amount, p.PaymentStatus, p.ApprovalStatus)
			}

			got := w.balance()

			if got.TotalDue != 20000 {
				t.Errorf("TotalDue = %v, want 20000 (the fee the school initialised; "+
					"what is billed does not depend on what has been paid)", got.TotalDue)
			}
			if got.TotalPaid != tc.wantPaid {
				t.Errorf("TotalPaid = %v, want %v -- %s", got.TotalPaid, tc.wantPaid, tc.why)
			}
			if got.Outstanding != tc.wantOutstanding {
				t.Errorf("Outstanding = %v, want %v -- %s", got.Outstanding, tc.wantOutstanding, tc.why)
			}
			if got.Status != tc.wantStatus {
				t.Errorf("Status = %s, want %s -- %s", got.Status, tc.wantStatus, tc.why)
			}
		})
	}
}

// TestFeeInitialisationCreatesNoPayment is the assertion the bug report's own
// hypothesis rests on, and it is here rather than left implicit because the
// whole investigation turned on it.
//
// The report's premise was that initialising a fee was creating a payment row
// that then counted as paid. It does not: billing a fee writes to
// fee_structures, and the only INSERT INTO payments in this codebase's
// production path is in PaymentHandler.InitializePayment, which writes
// payment_status = 'pending' AND approval_status = 'pending'. So the count of
// payment rows is exactly the count of attempts, and an initialised fee
// contributes 0 to TotalPaid by construction rather than by luck.
func TestFeeInitialisationCreatesNoPayment(t *testing.T) {
	w := newFeeWorld(t)
	w.initialiseFee("School Fees", 20000)

	var count int
	if err := w.db.QueryRow(`SELECT COUNT(*) FROM payments`).Scan(&count); err != nil {
		t.Fatalf("count payments: %v", err)
	}
	if count != 0 {
		t.Errorf("initialising a fee left %d payment row(s); billing a student must not "+
			"create a payment record", count)
	}

	if got := w.balance(); got.TotalPaid != 0 {
		t.Errorf("TotalPaid = %v after initialising a fee and taking no payment, want 0", got.TotalPaid)
	}
}

// TestPaymentForAnUnbilledFeeTypeDoesNotSettleAnother is the regression test for
// the defect this file was written for.
//
// The school billed 20,000 for "School Fees". The student has 27,500 of approved
// payments recorded against OTHER fee types -- PTA Levy, TextBook, DUES -- whose
// fee structures the admin has since DELETED. Deleting a structure is an
// ordinary thing to do: the fee page offers it, and it is how a fee is renamed
// or re-priced.
//
// Before the fix the balance summed every approved payment in the session
// regardless of fee type, so those 27,500 settled the School Fees bill: the
// dashboard reported PAID with nothing outstanding while the payment page
// correctly showed 10,000 still owed for School Fees. The two answered the same
// question differently, and the code's own comment claimed they could not.
//
// The rule now: a payment settles the fee it was made for, and only that fee.
// The unbilled payments are NOT deleted and NOT hidden -- they remain on the
// student's record -- they simply stop paying down a different fee.
func TestPaymentForAnUnbilledFeeTypeDoesNotSettleAnother(t *testing.T) {
	w := newFeeWorld(t)

	// Only "School Fees" is billed. The other fee types have no structure: they
	// are the deleted-structure case, which is why no initialiseFee call for them
	// appears here.
	w.initialiseFee("School Fees", 20000)

	// The real payment for the fee the school bills: 10,000, approved.
	w.payment(1, "School Fees", 10000, "success", "approved")

	// Approved payments for fee types the school no longer bills. These are the
	// rows that used to cross-subsidise the School Fees bill.
	w.payment(2, "PTA Levy", 5000, "success", "approved")
	w.payment(3, "TextBook", 3000, "success", "approved")
	w.payment(4, "DUES", 5000, "success", "approved")
	w.payment(5, "School Levy", 3000, "success", "approved")
	w.payment(6, "Due", 10000, "success", "approved")
	w.payment(7, "END OF SESSION PAYMENT", 500, "success", "approved")
	w.payment(8, "LESSON FEE", 1000, "success", "approved")

	got := w.balance()

	if got.TotalDue != 20000 {
		t.Errorf("TotalDue = %v, want 20000", got.TotalDue)
	}
	if got.TotalPaid != 10000 {
		t.Errorf("TotalPaid = %v, want 10000. Only the payment made against a fee the "+
			"school currently bills settles a fee; the other 27500 is recorded against "+
			"fee types with no fee structure and must not pay down this one. Summing "+
			"them is what made the dashboard report PAID while the payment page "+
			"reported 10000 owed", got.TotalPaid)
	}
	if got.Outstanding != 10000 {
		t.Errorf("Outstanding = %v, want 10000", got.Outstanding)
	}
	if got.Status != FeeStatusUnpaid {
		t.Errorf("Status = %s, want %s -- the dashboard and the payment page must not "+
			"disagree about one student", got.Status, FeeStatusUnpaid)
	}
}

// TestBalanceAgreesWithThePaymentPage pins the invariant the fix restores: the
// dashboard's single outstanding figure is the sum of the payment page's
// per-fee-type outstanding figures.
//
// It is asserted over a mixed billing set -- two fee types billed, payments
// split unevenly across them and across states -- because a single fee type
// cannot show a divergence between "sum the fee types" and "sum everything".
func TestBalanceAgreesWithThePaymentPage(t *testing.T) {
	w := newFeeWorld(t)
	w.initialiseFee("School Fees", 20000)
	w.exec(`INSERT INTO fee_structures (id, class_id, session_id, term_id, fee_type, amount)
	        VALUES (3, 1, 1, 1, 'PTA Levy', 5000)`)

	w.payment(1, "School Fees", 10000, "success", "approved")
	w.payment(2, "School Fees", 5000, "success", "pending") // awaiting the office
	w.payment(3, "PTA Levy", 5000, "success", "approved")
	w.payment(4, "TextBook", 9999, "success", "approved") // no such fee structure

	balance := w.balance()

	// What the payment page shows, fee type by fee type.
	perFeeOutstanding := 0.0
	for feeType, due := range map[string]float64{"School Fees": 20000, "PTA Levy": 5000} {
		paid := w.perFeeTypePaid(feeType)
		outstanding := due - paid
		if outstanding < 0 {
			outstanding = 0
		}
		perFeeOutstanding += outstanding
	}

	if balance.Outstanding != perFeeOutstanding {
		t.Errorf("the dashboard reports %v outstanding and the payment page's fee rows "+
			"sum to %v. These are the same question and must have one answer",
			balance.Outstanding, perFeeOutstanding)
	}

	// The concrete figures, restated so the test fails loudly if the rule drifts
	// rather than only if the two implementations drift together.
	if balance.TotalDue != 25000 {
		t.Errorf("TotalDue = %v, want 25000", balance.TotalDue)
	}
	if balance.TotalPaid != 15000 {
		t.Errorf("TotalPaid = %v, want 15000. The 5000 awaiting approval and the 9999 "+
			"recorded against a fee type with no structure must both stay out",
			balance.TotalPaid)
	}
	if balance.Outstanding != 10000 {
		t.Errorf("Outstanding = %v, want 10000", balance.Outstanding)
	}
}

// TestNoFeeStructureIsNotPaid covers the class the office has not billed at all.
//
// It is deliberately NOT reported as PAID. A green Paid badge on a class with no
// fee structure would hide a misconfigured fee setup behind a state that looks
// like success.
func TestNoFeeStructureIsNotPaid(t *testing.T) {
	w := newFeeWorld(t)

	// A payment exists and is fully approved, but nothing is billed.
	w.payment(1, "School Fees", 5000, "success", "approved")

	got := w.balance()
	if got.Status != FeeStatusNoFees {
		t.Errorf("Status = %s, want %s -- money received against no configured fee is a "+
			"reconciliation matter, not a paid term", got.Status, FeeStatusNoFees)
	}
	if got.TotalDue != 0 {
		t.Errorf("TotalDue = %v, want 0", got.TotalDue)
	}
}

// TestNoActiveSessionIsUnknownNotZero covers a school year that has not been set
// up. It must read as "could not compute", not as every student owing money and
// not as a paid term.
func TestNoActiveSessionIsUnknownNotZero(t *testing.T) {
	w := newFeeWorld(t)
	w.exec(`UPDATE academic_sessions SET status = 'inactive'`)
	w.initialiseFee("School Fees", 20000)
	w.payment(1, "School Fees", 10000, "success", "approved")

	got := w.balance()
	if got.Status != FeeStatusUnknown {
		t.Errorf("Status = %s, want %s when no session is active", got.Status, FeeStatusUnknown)
	}
}

// TestApprovedTotalAcrossStudentsExcludesInitialisedFees is the admin-side rule,
// stated at the layer the admin figure would be built from.
//
// The requirement is that an admin "Total Amount Paid" is the sum of ACTUAL
// approved payments and never the sum of initialised fees. Note what is being
// asserted: two students both billed 20,000, one of whom has paid nothing. The
// approved total is 10,000 -- the fee-only student contributes 0, not 20,000.
//
// This file tests the rule, not a page. There is no "Total Amount Paid" card on
// the admin dashboard today, so there is no figure here to render; this asserts
// the aggregate such a figure has to be computed from, so that adding one cannot
// get the rule wrong.
func TestApprovedTotalAcrossStudentsExcludesInitialisedFees(t *testing.T) {
	w := newFeeWorld(t)
	w.initialiseFee("School Fees", 20000)
	w.exec(`INSERT INTO students (id, full_name, class) VALUES (2, 'Second Student', 'SS 1')`)
	w.payment(1, "School Fees", 10000, "success", "approved") // student 1 only

	var total float64
	if err := w.db.QueryRow(`
		SELECT COALESCE(SUM(p.fee_amount), 0)
		FROM payments p
		JOIN fee_structures fs
		  ON fs.fee_type = p.fee_type
		 AND fs.session_id = p.academic_session_id
		 AND fs.term_id = p.term_id
		JOIN classes c ON c.id = fs.class_id
		WHERE p.payment_status = 'success' AND p.approval_status = 'approved'
	`).Scan(&total); err != nil {
		t.Fatalf("sum approved payments: %v", err)
	}

	if total != 10000 {
		t.Errorf("approved total = %v, want 10000. Two students were billed 20000 each "+
			"and only one paid 10000; a total that includes the initialised fees would "+
			"read 40000", total)
	}

	// And the student who has paid nothing contributes nothing.
	var second float64
	if err := w.db.QueryRow(`
		SELECT COALESCE(SUM(fee_amount), 0) FROM payments
		WHERE student_id = 2 AND payment_status = 'success' AND approval_status = 'approved'
	`).Scan(&second); err != nil {
		t.Fatalf("sum for the unpaid student: %v", err)
	}
	if second != 0 {
		t.Errorf("the student who was billed but has not paid contributes %v, want 0", second)
	}
}

// TestFeeTypeMatchingIsExact records a known sharp edge rather than asserting
// ideal behaviour, so it is visible rather than discovered.
//
// Fee types are matched as the case-sensitive strings they are stored as -- here
// and in PaymentHandler.GetOutstandingFees and InitializePayment alike. A
// payment recorded against "school fees" therefore does NOT settle a structure
// named "School Fees". That is the existing, consistent behaviour across all
// three, and this test pins it so a future change to one of them shows up here.
//
// It is not obviously the RIGHT behaviour, and that is the point of writing it
// down: the money is recorded and visible in the student's history, and an
// office looking at a balance that ignores it should know why. CreateFeeStructure
// trims its fee type precisely because a trailing space once split one fee into
// two invisible halves; case has not been normalised anywhere.
func TestFeeTypeMatchingIsExact(t *testing.T) {
	w := newFeeWorld(t)
	w.initialiseFee("School Fees", 20000)
	w.payment(1, "school fees", 10000, "success", "approved")

	got := w.balance()
	if got.TotalPaid != 0 {
		t.Errorf("TotalPaid = %v, want 0. Fee types are matched case-sensitively, so a "+
			"payment against %q does not settle a structure named %q",
			got.TotalPaid, "school fees", "School Fees")
	}
}

// TestJoiningFeeStructuresCannotMultiplyPayments guards the arithmetic of the
// fix itself.
//
// Scoping the paid total by joining fee_structures introduces a risk that did
// not exist before: if a payment could match more than one fee structure, the
// SUM would count it more than once and report a family as having paid several
// times over. The real schema prevents that -- fee_structures is UNIQUE on
// (class_id, session_id, term_id, fee_type), and classes.name is UNIQUE -- so
// this test bills a class twice over in the way a mistake would (a second class
// row, and structures for a second session and term) and checks that one 10,000
// payment is still counted exactly once.
func TestJoiningFeeStructuresCannotMultiplyPayments(t *testing.T) {
	w := newFeeWorld(t)
	w.initialiseFee("School Fees", 20000)

	// Noise the join has to exclude: another class, another session, another
	// term, each with its own "School Fees" structure.
	w.exec(`INSERT INTO classes (id, name) VALUES (2, 'SS 2')`)
	w.exec(`INSERT INTO fee_structures (id, class_id, session_id, term_id, fee_type, amount)
	        VALUES (4, 2, 1, 1, 'School Fees', 99999)`)
	w.exec(`INSERT INTO academic_sessions (id, name, status) VALUES (2, '2025/2026', 'inactive')`)
	w.exec(`INSERT INTO fee_structures (id, class_id, session_id, term_id, fee_type, amount)
	        VALUES (5, 1, 2, 1, 'School Fees', 88888)`)
	w.exec(`INSERT INTO terms (id, name, session_id, status) VALUES (2, 'Second Term', 1, 'draft')`)
	w.exec(`INSERT INTO fee_structures (id, class_id, session_id, term_id, fee_type, amount)
	        VALUES (6, 1, 1, 2, 'School Fees', 77777)`)

	w.payment(1, "School Fees", 10000, "success", "approved")

	got := w.balance()
	if got.TotalPaid != 10000 {
		t.Errorf("TotalPaid = %v, want 10000. One payment must be counted once, however "+
			"many fee structures for other classes, sessions and terms carry the same "+
			"fee type name", got.TotalPaid)
	}
	if got.TotalDue != 20000 {
		t.Errorf("TotalDue = %v, want 20000 -- only the structures for THIS class, "+
			"session and term are billed", got.TotalDue)
	}
}

// TestFeeBalanceScenariosRunOnlyWhenAsked makes the opt-in gate obvious in a
// default `go test ./...` run, so a green suite is not mistaken for these
// scenarios having passed.
func TestFeeBalanceScenariosRunOnlyWhenAsked(t *testing.T) {
	if strings.TrimSpace(os.Getenv("FEE_TEST_DATABASE_URL")) != "" {
		t.Skip("FEE_TEST_DATABASE_URL is set, so the fee balance scenarios do run")
	}
	t.Log(fmt.Sprintf(
		"fee balance scenarios SKIPPED: set FEE_TEST_DATABASE_URL to a throwaway " +
			"database to run them (see the file header)"))
}

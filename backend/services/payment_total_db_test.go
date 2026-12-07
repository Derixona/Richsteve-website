package services

import (
	"database/sql"
	"math"
	"os"
	"strings"
	"testing"
)

// This file walks TotalAmountPaid through every state a payment can be in,
// against a REAL PostgreSQL server with REAL rows.
//
// WHY A REAL DATABASE AND NOT A MOCK. The whole risk in this function is which
// rows its WHERE clause admits. A mock returns whatever row the test author
// wrote down, so a mock-based test agrees with the code by construction: change
// the predicate from `success AND approved` to `success` and the mock still
// returns 37,500.00 and the test still passes. These tests seed rows in each
// state and ask the real function for the real aggregate, so the predicate is
// the thing under test. (payment_totals_test.go uses go-sqlmock for the parts a
// canned row CAN prove: the statement's shape, the error path, the nil guard.)
//
// IT IS OPT-IN AND SKIPS BY DEFAULT. Set FEE_TEST_DATABASE_URL to a THROWAWAY
// database -- a scratch Neon branch, or a local Postgres:
//
//	FEE_TEST_DATABASE_URL='postgres://user:pass@host/db?sslmode=require' \
//	    go test ./services/ -run TestTotalAmountPaid -v
//
// It shares that variable, and the feeTestDB/feeSchema helpers, with
// fee_balance_db_test.go. The same two warnings apply and are not repeated in
// full there: use a DIRECT connection and not Neon's "-pooler" endpoint, whose
// transaction pooling breaks temp tables; and everything written below is a
// TEMP table, which the server drops when the connection closes.
//
// These tests also happen to be the proof that this total and the fee-scoped
// balance are two different quantities computed two different ways, which is
// the point of having them in the same package as OutstandingForStudent.

// paymentTotalWorld is the scratch database with a blank slate for one
// scenario: an active session, an active term, a class, and no students, no
// bills and no payments.
type paymentTotalWorld struct {
	t  *testing.T
	db *sql.DB

	nextStudent int
	nextPayment int
	nextFee     int
}

func newPaymentTotalWorld(t *testing.T) *paymentTotalWorld {
	t.Helper()

	db := feeTestDB(t)
	feeSchema(t, db)

	w := &paymentTotalWorld{t: t, db: db}
	w.exec(`INSERT INTO academic_sessions (id, name, status) VALUES (1, '2026/2027', 'active')`)
	w.exec(`INSERT INTO terms (id, name, session_id, status) VALUES (1, 'First Term', 1, 'active')`)
	w.exec(`INSERT INTO classes (id, name) VALUES (1, 'SS 1')`)
	return w
}

func (w *paymentTotalWorld) exec(query string, args ...interface{}) {
	w.t.Helper()
	if _, err := w.db.Exec(query, args...); err != nil {
		w.t.Fatalf("scratch seed failed (%s): %v", strings.Join(strings.Fields(query), " "), err)
	}
}

// student enrols one student and returns the id to attach payments to.
func (w *paymentTotalWorld) student(name string) int {
	w.t.Helper()
	w.nextStudent++
	w.exec(`INSERT INTO students (id, full_name, class) VALUES ($1, $2, 'SS 1')`, w.nextStudent, name)
	return w.nextStudent
}

// bill is the admin action: a fee the school has decided to charge. It writes
// to fee_structures, which is a statement about what is owed and not about what
// has been received.
func (w *paymentTotalWorld) bill(feeType string, amount float64) {
	w.t.Helper()
	w.nextFee++
	w.exec(
		`INSERT INTO fee_structures (id, class_id, session_id, term_id, fee_type, amount)
		 VALUES ($1, 1, 1, 1, $2, $3)`,
		w.nextFee, feeType, amount,
	)
}

// payment records one Paystack transaction in the state named.
//
// The two statuses are always passed explicitly and never defaulted, because
// the pair is the entire subject of this file: a test that let one of them fall
// to the schema default would be asserting against a state it did not choose.
// Migration 022's default is 'approved', which is exactly the trap that would
// hide a mistake here.
func (w *paymentTotalWorld) payment(studentID int, feeType string, amount float64, paymentStatus, approvalStatus string) {
	w.t.Helper()
	w.nextPayment++
	w.exec(
		`INSERT INTO payments (id, student_id, amount_paid, fee_amount, charge_amount, fee_type, academic_session_id, term_id, payment_status, approval_status)
		 VALUES ($1, $2, $3, $3, 0, $4, 1, 1, $5, $6)`,
		w.nextPayment, studentID, amount, feeType, paymentStatus, approvalStatus,
	)
}

// total runs the real service over the scratch database.
func (w *paymentTotalWorld) total() float64 {
	w.t.Helper()
	total, err := TotalAmountPaid(w.db)
	if err != nil {
		w.t.Fatalf("TotalAmountPaid: %v", err)
	}
	return total
}

// billedTotal is what the school asked for, summed straight from
// fee_structures. It is here so tests can show the two figures are not the same
// number, which is the mistake this whole helper exists to make impossible.
func (w *paymentTotalWorld) billedTotal() float64 {
	w.t.Helper()
	var billed float64
	if err := w.db.QueryRow(`SELECT COALESCE(SUM(amount), 0) FROM fee_structures`).Scan(&billed); err != nil {
		w.t.Fatalf("sum fee_structures.amount: %v", err)
	}
	return billed
}

// recordedTotal is every amount_paid in the table with NO status filter, summed
// independently of the function under test. It is the ceiling: whatever
// TotalAmountPaid returns must be at most this, and the gap is exactly the
// payments that are not settled-and-approved.
func (w *paymentTotalWorld) recordedTotal() float64 {
	w.t.Helper()
	var recorded float64
	if err := w.db.QueryRow(`SELECT COALESCE(SUM(amount_paid), 0) FROM payments`).Scan(&recorded); err != nil {
		w.t.Fatalf("sum payments.amount_paid: %v", err)
	}
	return recorded
}

// wantsMoney compares two naira amounts to the nearest kobo.
//
// The values compared are sums of NUMERIC(12,2) scanned into float64, so an
// exact == would be comparing two binary approximations of the same
// two-decimal number. Half a kobo is far below anything a real total can
// differ by and far above float64 scan noise, so it separates "different
// amounts" from "the same amount, represented twice".
func wantsMoney(got, want float64) bool {
	return math.Abs(got-want) < 0.005
}

// TestTotalAmountPaidScenarios is the required matrix: every state a payment
// can be in, alone and in combination, plus the states that are not payments at
// all.
//
// The expected value is ZERO for everything except a payment that is BOTH
// payment_status = 'success' AND approval_status = 'approved'. That is the
// whole rule, and each case below carries the reason it lands where it does, so
// a case added later has to state its own.
func TestTotalAmountPaidScenarios(t *testing.T) {
	type payment struct {
		// Student is a 1-based index into the students the case creates.
		Student        int
		FeeType        string
		Amount         float64
		PaymentStatus  string
		ApprovalStatus string
	}

	cases := []struct {
		name     string
		students []string
		bills    []struct {
			FeeType string
			Amount  float64
		}
		payments []payment
		want     float64
		why      string
	}{
		{
			name:     "1. no payments at all",
			students: []string{"Student A"},
			bills: []struct {
				FeeType string
				Amount  float64
			}{{"School Fees", 20000}},
			want: 0,
			why: "nothing has been received. The 20,000 exists only as an amount owed, " +
				"and the total is a statement about money in the school's hands",
		},
		{
			name:     "2. successful payment still awaiting admin approval",
			students: []string{"Student A"},
			bills: []struct {
				FeeType string
				Amount  float64
			}{{"School Fees", 20000}},
			payments: []payment{{1, "School Fees", 10000, "success", "pending"}},
			want:     0,
			why: "Paystack has moved the money, but the office has not accepted it and can " +
				"still reject it. Counting it would make the school's takings depend on a " +
				"decision nobody has made yet",
		},
		{
			name:     "3. successful and approved",
			students: []string{"Student A"},
			bills: []struct {
				FeeType string
				Amount  float64
			}{{"School Fees", 20000}},
			payments: []payment{{1, "School Fees", 10000, "success", "approved"}},
			want:     10000,
			why:      "this is the only state that is money received: confirmed by the gateway AND accepted by the school",
		},
		{
			name:     "4. successful but rejected by the office",
			students: []string{"Student A"},
			bills: []struct {
				FeeType string
				Amount  float64
			}{{"School Fees", 20000}},
			payments: []payment{{1, "School Fees", 10000, "success", "rejected"}},
			want:     0,
			why: "a rejection is the school refusing the payment -- it is reversed or refunded, " +
				"so it is not takings. Note the gateway still reports success, which is why " +
				"payment_status alone cannot answer this question",
		},
		{
			name:     "5. failed payment",
			students: []string{"Student A"},
			bills: []struct {
				FeeType string
				Amount  float64
			}{{"School Fees", 20000}},
			// approved, deliberately: migration 022 defaults approval_status to
			// 'approved', so this is the shape a failed row really has in the
			// live table. It is the case that proves the two columns are both
			// required rather than one being redundant.
			payments: []payment{{1, "School Fees", 10000, "failed", "approved"}},
			want:     0,
			why: "no money moved, so there is nothing to approve. Approval of a payment that " +
				"never completed does not create the money",
		},
		{
			name:     "6. abandoned checkout",
			students: []string{"Student A"},
			bills: []struct {
				FeeType string
				Amount  float64
			}{{"School Fees", 20000}},
			payments: []payment{{1, "School Fees", 10000, "abandoned", "approved"}},
			want:     0,
			why:      "the student left the checkout without completing it, so the school received nothing",
		},
		{
			name:     "7. several approved payments from one student",
			students: []string{"Student A"},
			bills: []struct {
				FeeType string
				Amount  float64
			}{{"School Fees", 20000}},
			payments: []payment{
				{1, "School Fees", 7500, "success", "approved"},
				{1, "School Fees", 10000, "success", "approved"},
				{1, "School Fees", 2500, "success", "approved"},
			},
			want: 20000,
			why:  "a family paying in instalments is several payments, and the total is the sum of them",
		},
		{
			name:     "8. approved payments from several students",
			students: []string{"Student A", "Student B", "Student C"},
			bills: []struct {
				FeeType string
				Amount  float64
			}{{"School Fees", 20000}},
			payments: []payment{
				{1, "School Fees", 10000, "success", "approved"},
				{2, "School Fees", 7500, "success", "approved"},
				{3, "School Fees", 2000, "success", "approved"},
			},
			want: 19500,
			why:  "the card is school-wide, so it aggregates every student's approved payments and not one class or one student's",
		},
		{
			name:     "9. fee initialised and never paid",
			students: []string{"Student A"},
			bills: []struct {
				FeeType string
				Amount  float64
			}{{"School Fees", 20000}},
			want: 0,
			why: "initialising a fee is the school saying what it will charge. No payment row " +
				"is created by it, which is asserted directly in fee_balance_db_test.go, so " +
				"there is nothing here for the total to find",
		},
		{
			name:     "10. approved payment alongside one still pending approval",
			students: []string{"Student A"},
			bills: []struct {
				FeeType string
				Amount  float64
			}{{"School Fees", 20000}},
			payments: []payment{
				{1, "School Fees", 10000, "success", "pending"},
				{1, "School Fees", 7500, "success", "approved"},
			},
			want: 7500,
			why: "the two populations must not be conflated: only the approved one is income, " +
				"and the pending one is the review queue the Pending Payments card counts",
		},
		{
			name:     "11. approved payment for a fee type the school no longer bills",
			students: []string{"Student A"},
			bills: []struct {
				FeeType string
				Amount  float64
			}{{"School Fees", 20000}},
			// The school bills only School Fees now. This payment is for an
			// Excursion Levy that has no fee structure at all any more.
			payments: []payment{{1, "Excursion Levy", 7500, "success", "approved"}},
			want:     7500,
			why: "the money was received and kept. The row describing what it was for is gone, " +
				"which does not un-receive it -- and this is the case a JOIN to fee_structures " +
				"would silently drop to zero",
		},
		{
			name:     "12. everything at once, which is the shape of a real term",
			students: []string{"Student A", "Student B", "Student C"},
			bills: []struct {
				FeeType string
				Amount  float64
			}{{"School Fees", 20000}},
			payments: []payment{
				{1, "School Fees", 20000, "success", "approved"},
				{2, "School Fees", 10000, "success", "pending"},
				{2, "School Fees", 5000, "success", "approved"},
				{3, "School Fees", 20000, "success", "rejected"},
				{3, "School Fees", 8000, "failed", "approved"},
				{3, "School Fees", 12000, "abandoned", "approved"},
				{1, "Excursion Levy", 3000, "success", "approved"},
			},
			want: 20000 + 5000 + 3000,
			why: "one of each state in the same table: only the three settled-and-approved rows " +
				"are income, and the total is their sum and nothing else",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newPaymentTotalWorld(t)

			ids := make([]int, 0, len(c.students))
			for _, name := range c.students {
				ids = append(ids, w.student(name))
			}
			for _, b := range c.bills {
				w.bill(b.FeeType, b.Amount)
			}
			for _, p := range c.payments {
				if p.Student < 1 || p.Student > len(ids) {
					t.Fatalf("case seeds a payment for student %d but creates %d students", p.Student, len(ids))
				}
				w.payment(ids[p.Student-1], p.FeeType, p.Amount, p.PaymentStatus, p.ApprovalStatus)
			}

			if got := w.total(); !wantsMoney(got, c.want) {
				t.Errorf("TotalAmountPaid = %v, want %v -- %s", got, c.want, c.why)
			}

			// The total can never exceed every amount_paid on record with no
			// filter: it is a narrowing of that set and never an addition to
			// it. This catches a total that added something from outside the
			// payments table.
			if got, ceiling := w.total(), w.recordedTotal(); got > ceiling+0.005 {
				t.Errorf("TotalAmountPaid = %v but only %v was ever recorded as paid -- the total is not a subset of the payments table", got, ceiling)
			}

			// These fixtures have no overpayment and receipts stay below the
			// roster's combined current bills. fee_structures stores a price
			// PER STUDENT, so comparing school-wide receipts to one copy of
			// that price incorrectly rejects the three-student fixture.
			// This is fixture-specific, not a universal cap on historic income.
			if got, billed := w.total(), w.billedTotal()*float64(len(ids)); got > billed+0.005 {
				t.Errorf("TotalAmountPaid = %v but the school only billed %v -- approved payments cannot exceed what was charged for them", got, billed)
			}
		})
	}
}

// TestTotalAmountPaidWorkedExample is the scenario from the brief, walked step
// by step rather than asserted all at once, because the interesting part is
// that the first three steps are all zero and only the fourth is not.
//
//	Student A is billed 20,000 and pays nothing          ->    0
//	Student B pays 10,000 successfully, awaiting review  ->    0
//	A second student pays 7,500 successfully, approved   -> 7,500
//	Student B's payment is approved                      -> 17,500
func TestTotalAmountPaidWorkedExample(t *testing.T) {
	w := newPaymentTotalWorld(t)

	studentA := w.student("Student A")
	studentB := w.student("Student B")
	other := w.student("Another Student")

	w.bill("School Fees", 20000)

	// Step 1: the fee is initialised and Student A has paid nothing.
	if got := w.total(); !wantsMoney(got, 0) {
		t.Fatalf("after initialising a 20,000 fee, TotalAmountPaid = %v, want 0 -- billing is not income", got)
	}

	// Step 2: Student B pays 10,000 and Paystack confirms it, but the office
	// has not decided yet. It is still not the school's money.
	w.payment(studentB, "School Fees", 10000, "success", "pending")
	if got := w.total(); !wantsMoney(got, 0) {
		t.Fatalf("after a 10,000 payment awaiting approval, TotalAmountPaid = %v, want 0 -- the office has not accepted it", got)
	}

	// Step 3: a different student's 7,500 is approved. Only this one counts.
	w.payment(other, "School Fees", 7500, "success", "approved")
	if got := w.total(); !wantsMoney(got, 7500) {
		t.Fatalf("after approving a 7,500 payment, TotalAmountPaid = %v, want 7500", got)
	}

	// Step 4: the office approves Student B's payment. Now both count.
	w.exec(
		`UPDATE payments SET approval_status = 'approved' WHERE student_id = $1 AND payment_status = 'success'`,
		studentB,
	)
	if got := w.total(); !wantsMoney(got, 17500) {
		t.Fatalf("after approving the 10,000 payment, TotalAmountPaid = %v, want 17500", got)
	}

	// Student A never paid anything, and their 20,000 bill contributed to no
	// step above. Stated so that a passing run does not leave it ambiguous
	// whether they were simply forgotten.
	if got := w.total(); !wantsMoney(got, 17500) {
		t.Errorf("TotalAmountPaid = %v, want 17500 -- Student A's unpaid 20,000 bill must contribute nothing", got)
	}
	_ = studentA
}

// TestTotalAmountPaidIsNeverTheSumOfWhatWasBilled is the direct test of the
// column the brief rules out.
//
// fee_structures.amount is what the school decided to charge. It is the correct
// column for a student's balance, where the question is what is owed, and the
// wrong column here, where the question is what was received. This seeds a
// school that has billed a great deal and been paid a little, so the two
// figures are far apart and the assertion cannot pass by coincidence.
func TestTotalAmountPaidIsNeverTheSumOfWhatWasBilled(t *testing.T) {
	w := newPaymentTotalWorld(t)

	a := w.student("Student A")
	b := w.student("Student B")
	c := w.student("Student C")

	w.bill("School Fees", 20000)
	w.bill("Excursion Levy", 5000)
	w.bill("Uniform", 12000)

	if billed := w.billedTotal(); !wantsMoney(billed, 37000) {
		t.Fatalf("the scratch school billed %v, want 37000 -- the fixture is wrong, not the function", billed)
	}

	w.payment(a, "School Fees", 10000, "success", "approved")

	if got := w.total(); !wantsMoney(got, 10000) {
		t.Errorf("TotalAmountPaid = %v, want 10000 -- 37,000 was BILLED across three students and only 10,000 was received; a total that read fee_structures.amount would say 37,000", got)
	}

	// The other two students have bills and no payments. Their bills must not
	// appear as income.
	if got := w.total(); !wantsMoney(got, 10000) {
		t.Errorf("TotalAmountPaid = %v, want 10000 -- two students' unpaid bills are not money the school received", got)
	}
	_ = b
	_ = c
}

// TestDeletingAFeeStructureDoesNotRemoveApprovedMoney is the deleted-structure
// half of scenario 11, and the reason this function takes no JOIN.
//
// The brief is explicit: a historical or deleted fee structure must not remove
// legitimate approved payment money from the school-wide total. This pays a fee
// and then deletes the structure it was paid against, which is what the school
// does at the end of a session, and asserts the money is still counted.
func TestDeletingAFeeStructureDoesNotRemoveApprovedMoney(t *testing.T) {
	w := newPaymentTotalWorld(t)

	student := w.student("Student A")
	w.bill("School Fees", 20000)
	w.payment(student, "School Fees", 12500, "success", "approved")

	if got := w.total(); !wantsMoney(got, 12500) {
		t.Fatalf("TotalAmountPaid = %v before the structure was deleted, want 12500", got)
	}

	w.exec(`DELETE FROM fee_structures WHERE fee_type = 'School Fees'`)

	if n := w.billedTotal(); !wantsMoney(n, 0) {
		t.Fatalf("the scratch school still bills %v after the delete -- the fixture did not do what it says", n)
	}
	if got := w.total(); !wantsMoney(got, 12500) {
		t.Errorf("TotalAmountPaid = %v after the fee structure was deleted, want 12500 -- the school was paid that money and deleting the row describing what it was for does not give it back. This is the case a JOIN to fee_structures turns into zero", got)
	}
}

// TestTotalAmountPaidNeedsNoTableOtherThanPayments is the structural proof of
// the no-join decision, and it is stronger than reading the query text.
//
// The scratch schema here is a payments table and NOTHING else -- no
// fee_structures, no students, no classes, no sessions, no terms, no teachers.
// If TotalAmountPaid joined anything, PostgreSQL would refuse the statement
// with "relation does not exist" and this test would fail. It passes, which
// means the function reads one table.
//
// That is worth its own test because the join is not a hypothetical mistake: it
// is the nearest thing in the package to copy from, since OutstandingForStudent
// twenty lines away does exactly that -- correctly, for the opposite question.
func TestTotalAmountPaidNeedsNoTableOtherThanPayments(t *testing.T) {
	db := feeTestDB(t)

	if _, err := db.Exec(`CREATE TEMP TABLE payments (
		id              INTEGER PRIMARY KEY,
		student_id      INTEGER NOT NULL,
		amount_paid     NUMERIC(12, 2) NOT NULL CHECK (amount_paid > 0),
		fee_amount      NUMERIC(12, 2) NOT NULL DEFAULT 0,
		charge_amount   NUMERIC(12, 2) NOT NULL DEFAULT 0,
		fee_type        VARCHAR(100) NOT NULL DEFAULT 'School Fees',
		payment_status  VARCHAR(20) NOT NULL DEFAULT 'pending',
		approval_status VARCHAR(20) NOT NULL DEFAULT 'approved'
	)`); err != nil {
		t.Fatalf("create the payments-only scratch schema: %v", err)
	}

	// Deliberately referenced: if a future version of the query ever grows a
	// dependency on one of these, this test is where it should surface.
	for _, table := range []string{"fee_structures", "students", "classes", "academic_sessions", "terms"} {
		var exists bool
		if err := db.QueryRow(`SELECT to_regclass($1) IS NOT NULL`, table).Scan(&exists); err != nil {
			t.Fatalf("check for a %s table: %v", table, err)
		}
		if exists {
			t.Fatalf("the scratch schema has a %s table, so this test cannot prove the total ignores it", table)
		}
	}

	if _, err := db.Exec(`INSERT INTO payments (id, student_id, amount_paid, fee_amount, fee_type, payment_status, approval_status)
		VALUES (1, 1, 20000, 20000, 'School Fees', 'success', 'approved')`); err != nil {
		t.Fatalf("seed an approved payment: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO payments (id, student_id, amount_paid, fee_amount, fee_type, payment_status, approval_status)
		VALUES (2, 1, 10000, 10000, 'School Fees', 'success', 'pending')`); err != nil {
		t.Fatalf("seed a pending payment: %v", err)
	}

	total, err := TotalAmountPaid(db)
	if err != nil {
		t.Fatalf("TotalAmountPaid against a schema with no fee_structures table: %v -- the query reads a table it should not", err)
	}
	if !wantsMoney(total, 20000) {
		t.Errorf("TotalAmountPaid = %v, want 20000", total)
	}
}

// TestTotalAmountPaidAddsNoGatewayCharge covers the processing fee.
//
// Paystack deducts its own charge before settling -- 1.5% plus 100, capped at
// 2,000, for a local card in Nigeria -- and this schema stores no column for
// it. The school's record of what it received is amount_paid, so the total must
// be exactly that: not the payer's amount plus the charge, and not the
// settlement minus it.
//
// The assertion is written as an equality against amount_paid AND an
// inequality against both adjusted figures, so a total that grew a charge term
// in either direction fails.
func TestTotalAmountPaidAddsNoGatewayCharge(t *testing.T) {
	w := newPaymentTotalWorld(t)

	student := w.student("Student A")
	w.payment(student, "School Fees", 10000, "success", "approved")

	// Paystack's published local-card pricing, worked out here rather than
	// hard-coded so the test says where the number comes from.
	const percent, flat, cap = 0.015, 100.0, 2000.0
	charge := 10000*percent + flat
	if charge > cap {
		charge = cap
	}
	if !wantsMoney(charge, 250) {
		t.Fatalf("the worked gateway charge is %v, want 250 -- the fixture is wrong", charge)
	}

	got := w.total()
	if !wantsMoney(got, 10000) {
		t.Errorf("TotalAmountPaid = %v, want 10000 -- the school's record of what it was paid is amount_paid", got)
	}
	if wantsMoney(got, 10000+charge) {
		t.Errorf("TotalAmountPaid = %v, which is the payment PLUS the gateway's %v charge -- the charge is taken out of the school's settlement, so adding it overstates the takings", got, charge)
	}
	if wantsMoney(got, 10000-charge) {
		t.Errorf("TotalAmountPaid = %v, which is the payment MINUS the gateway's %v charge -- nothing in the schema records that charge, so a total that subtracted one made the number up", got, charge)
	}
}

// TestTotalAmountPaidExcludesTheSchoolCharge pins the fees-only rule: a
// payment of 25,625 made of a 25,000 fee plus the school's 625 charge (2.5%)
// contributes exactly 25,000 to the total the admin dashboard shows.
func TestTotalAmountPaidExcludesTheSchoolCharge(t *testing.T) {
	w := newPaymentTotalWorld(t)
	student := w.student("Student A")
	w.exec(`INSERT INTO payments (id, student_id, amount_paid, fee_amount, charge_amount, fee_type, academic_session_id, term_id, payment_status, approval_status)
		VALUES (1, $1, 25625, 25000, 625, 'School Fees', 1, 1, 'success', 'approved')`, student)

	got := w.total()
	if !wantsMoney(got, 25000) {
		t.Errorf("TotalAmountPaid = %v, want 25000 -- the dashboard shows main fees only, excluding the school charge", got)
	}
}

// TestTotalAmountPaidAgreesWithAnIndependentApprovedSum is the cross-check.
//
// It sums the approved rows with a statement written out here, independently of
// totalAmountPaidQuery, over a school with one payment in every state. Two
// independently written queries agreeing on the same rows is what makes the
// figure on the dashboard trustworthy: a single query can be wrong, and a
// single query checked against itself cannot be caught.
func TestTotalAmountPaidAgreesWithAnIndependentApprovedSum(t *testing.T) {
	w := newPaymentTotalWorld(t)

	a := w.student("Student A")
	b := w.student("Student B")
	c := w.student("Student C")

	states := []struct {
		student        int
		amount         float64
		paymentStatus  string
		approvalStatus string
	}{
		{a, 10000, "success", "approved"},
		{b, 7500, "success", "approved"},
		{a, 2500, "success", "approved"},
		{c, 20000, "success", "pending"},
		{c, 4000, "success", "rejected"},
		{b, 6000, "failed", "approved"},
		{b, 3000, "abandoned", "approved"},
		{a, 1000, "pending", "pending"},
	}
	for _, s := range states {
		w.payment(s.student, "School Fees", s.amount, s.paymentStatus, s.approvalStatus)
	}

	var independent float64
	if err := w.db.QueryRow(`
		SELECT COALESCE(SUM(fee_amount), 0) FROM payments
		WHERE payment_status = 'success' AND approval_status = 'approved'
	`).Scan(&independent); err != nil {
		t.Fatalf("independent approved sum: %v", err)
	}

	// The two agreed sums have to be a meaningful number: if the fixture were
	// all-zero this test would pass while proving nothing.
	if !wantsMoney(independent, 20000) {
		t.Fatalf("the independent sum is %v, want 20000 -- the fixture does not exercise enough states", independent)
	}

	if got := w.total(); !wantsMoney(got, independent) {
		t.Errorf("TotalAmountPaid = %v but an independent sum of the approved rows is %v -- the dashboard figure and the payments table disagree", got, independent)
	}
}

// TestTotalAmountPaidScenariosRunOnlyWhenAsked states the gate, so that a run
// which skipped all of the above reports the skip rather than looking green.
//
// Without a test that always runs, `go test ./services/` with no
// FEE_TEST_DATABASE_URL set prints "ok" and nothing else, and a reader has no
// way to tell from that whether the money rules above ran or were skipped. This
// one always executes and names what did not.
func TestTotalAmountPaidScenariosRunOnlyWhenAsked(t *testing.T) {
	if strings.TrimSpace(os.Getenv("FEE_TEST_DATABASE_URL")) != "" {
		t.Skip("FEE_TEST_DATABASE_URL is set, so the TotalAmountPaid scenarios do run")
	}
	t.Log("TotalAmountPaid scenarios SKIPPED: set FEE_TEST_DATABASE_URL to a throwaway database to run them (see the file header) -- the money rules above are unverified in this run")
}

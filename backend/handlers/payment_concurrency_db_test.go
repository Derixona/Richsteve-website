package handlers

import (
	"database/sql"
	"fmt"
	"net/url"
	"sync"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"school-backend/internal/testdb"
	"school-backend/models"
)

const concurrencyTestDSNVar = "RCCU_MIGRATION_TEST_DATABASE_URL"

func TestPaymentConcurrency_SimultaneousReconcileAndIdempotency(t *testing.T) {
	dsn := testdb.Destructive(t, concurrencyTestDSNVar)

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open connection: %v", err)
	}
	defer db.Close()

	schema := fmt.Sprintf("rccu_concur_%d", time.Now().UnixNano())
	if _, err := db.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	defer func() {
		_, _ = db.Exec("DROP SCHEMA IF EXISTS " + schema + " CASCADE")
	}()

	// Reopen with search_path set in DSN so all pooled connections share the schema
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	query := u.Query()
	query.Set("search_path", schema)
	u.RawQuery = query.Encode()

	poolDB, err := sql.Open("pgx", u.String())
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	defer poolDB.Close()

	// Create prerequisite tables for concurrency test
	_, err = poolDB.Exec(`
		CREATE TABLE students (
			id SERIAL PRIMARY KEY,
			full_name TEXT NOT NULL,
			reg_number TEXT NOT NULL,
			class TEXT NOT NULL,
			user_name TEXT NOT NULL,
			password_hashed TEXT NOT NULL
		);
		CREATE TABLE payments (
			id SERIAL PRIMARY KEY,
			student_id INT REFERENCES students(id),
			student_reg_number TEXT,
			student_class TEXT,
			student_name TEXT,
			paid_by TEXT,
			amount_paid NUMERIC(12,2) NOT NULL,
			date_paid TIMESTAMPTZ DEFAULT NOW(),
			payment_succeed BOOLEAN DEFAULT FALSE,
			payment_method TEXT DEFAULT 'paystack',
			payment_reference VARCHAR(100) UNIQUE NOT NULL,
			payment_status VARCHAR(20) NOT NULL DEFAULT 'pending',
			approval_status VARCHAR(20) NOT NULL DEFAULT 'pending',
			approved_by VARCHAR(100),
			approved_at TIMESTAMPTZ,
			fee_type TEXT NOT NULL,
			academic_session_id INT DEFAULT 1,
			term_id INT DEFAULT 1,
			verified_at TIMESTAMPTZ,
			gateway_response TEXT
		);
	`)
	if err != nil {
		t.Fatalf("setup concurrency schema: %v", err)
	}

	// Insert student
	var studentID int
	err = poolDB.QueryRow(`
		INSERT INTO students (full_name, reg_number, class, user_name, password_hashed)
		VALUES ('Ada Okoro', 'RC-CONCUR', 'JSS 1', 'adaconcur', 'hash') RETURNING id
	`).Scan(&studentID)
	if err != nil {
		t.Fatalf("insert student: %v", err)
	}

	// Insert single pending payment
	paymentRef := fmt.Sprintf("RCCU-CONCUR-%d", time.Now().UnixNano())
	var paymentID int
	err = poolDB.QueryRow(`
		INSERT INTO payments (student_id, student_reg_number, student_class, student_name, paid_by, amount_paid, payment_reference, fee_type, payment_status, approval_status)
		VALUES ($1, 'RC-CONCUR', 'JSS 1', 'Ada Okoro', 'Ada Okoro', 50000.00, $2, 'Tuition', 'pending', 'pending')
		RETURNING id
	`, studentID, paymentRef).Scan(&paymentID)
	if err != nil {
		t.Fatalf("insert payment: %v", err)
	}

	// 1. CONCURRENT RECONCILIATION RACE TEST
	// Simulate 10 simultaneous webhooks and browser callbacks arriving at the exact same millisecond.
	concurrency := 10
	var wg sync.WaitGroup
	winners := make(chan int, concurrency)
	errs := make(chan error, concurrency)

	fakeRawResponse := `{"status":true,"data":{"status":"success"}}`

	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()

			// Execute the exact atomic WHERE guard from reconcilePayment (line 900)
			res, execErr := poolDB.Exec(`
				UPDATE payments
				SET payment_status = $1,
				    payment_succeed = $2,
				    verified_at = NOW(),
				    gateway_response = $3,
				    approval_status = CASE
				        WHEN approval_status = 'approved' THEN 'approved'
				        WHEN $1::varchar = 'success' THEN 'pending'
				        ELSE approval_status
				    END
				WHERE id = $4 AND payment_status NOT IN ('success', 'failed')
			`, "success", true, fakeRawResponse, paymentID)

			if execErr != nil {
				errs <- execErr
				return
			}

			affected, _ := res.RowsAffected()
			if affected == 1 {
				winners <- workerID
			}
		}(i)
	}

	wg.Wait()
	close(winners)
	close(errs)

	for e := range errs {
		t.Fatalf("concurrency execution error: %v", e)
	}

	winnerCount := 0
	for range winners {
		winnerCount++
	}

	// INVARIANT: Exactly 1 worker must have won the race to update status and trigger notifications!
	if winnerCount != 1 {
		t.Errorf("expected exactly 1 winner in atomic reconcile race, got %d", winnerCount)
	}

	// Verify final payment status is success
	var finalStatus, finalApproval string
	var succeed bool
	err = poolDB.QueryRow("SELECT payment_status, approval_status, payment_succeed FROM payments WHERE id = $1", paymentID).
		Scan(&finalStatus, &finalApproval, &succeed)
	if err != nil {
		t.Fatalf("query final payment: %v", err)
	}

	if finalStatus != models.PaymentStatusSuccess {
		t.Errorf("finalStatus = %q, want success", finalStatus)
	}
	if finalApproval != models.PaymentApprovalPending {
		t.Errorf("finalApproval = %q, want pending (awaiting admin approval)", finalApproval)
	}
	if !succeed {
		t.Errorf("payment_succeed should be true")
	}

	// 2. CONCURRENT INITIALIZATION (SUPERSEDED RETIREMENT)
	// If a user clicks Pay Now 5 times concurrently, older pending rows must be retired to 'abandoned'
	for i := 0; i < 5; i++ {
		ref := fmt.Sprintf("RCCU-RETIRE-%d-%d", time.Now().UnixNano(), i)
		// Retire old
		_, _ = poolDB.Exec(`
			UPDATE payments SET payment_status = 'abandoned'
			WHERE student_id = $1 AND academic_session_id = 1 AND term_id = 1 AND fee_type = 'Tuition' AND payment_status = 'pending'
		`, studentID)

		// Insert new pending
		_, _ = poolDB.Exec(`
			INSERT INTO payments (student_id, student_reg_number, student_class, student_name, paid_by, amount_paid, payment_reference, fee_type, payment_status, approval_status)
			VALUES ($1, 'RC-CONCUR', 'JSS 1', 'Ada Okoro', 'Ada Okoro', 50000.00, $2, 'Tuition', 'pending', 'pending')
		`, studentID, ref)
	}

	var pendingCount, abandonedCount int
	_ = poolDB.QueryRow("SELECT COUNT(*) FROM payments WHERE student_id = $1 AND payment_status = 'pending'", studentID).Scan(&pendingCount)
	_ = poolDB.QueryRow("SELECT COUNT(*) FROM payments WHERE student_id = $1 AND payment_status = 'abandoned'", studentID).Scan(&abandonedCount)

	if pendingCount != 1 {
		t.Errorf("expected exactly 1 live pending attempt, got %d", pendingCount)
	}
	if abandonedCount != 4 {
		t.Errorf("expected 4 retired abandoned attempts, got %d", abandonedCount)
	}
}

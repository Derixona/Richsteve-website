package handlers

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"school-backend/config"
	"school-backend/internal/testdb"
	"school-backend/migrations"
	"school-backend/models"
)

// TestPaymentSafety_PostgreSQLIntegration verifies migration 038 constraints,
// triggers, settlement retirement, Paystack failure cleanup CTE, unique payment_id
// lookups/updates, and pre-038 legacy reconciliation against a disposable local
// PostgreSQL database. It skips unless both RCCU_MIGRATION_TEST_DATABASE_URL and
// RCCU_ALLOW_DESTRUCTIVE_DB_TESTS=1 are explicitly provided.
func TestPaymentSafety_PostgreSQLIntegration(t *testing.T) {
	dsn := testdb.Destructive(t, concurrencyTestDSNVar)

	control, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open control connection: %v", err)
	}
	t.Cleanup(func() { control.Close() })

	schema := fmt.Sprintf("rccu_safety_%d", time.Now().UnixNano())
	if _, err := control.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatalf("create isolated schema: %v", err)
	}
	t.Cleanup(func() {
		if _, err := control.Exec("DROP SCHEMA IF EXISTS " + schema + " CASCADE"); err != nil {
			t.Logf("drop isolated schema: %v", err)
		}
	})

	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("parse DSN: %v", err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()

	poolDB, err := sql.Open("pgx", u.String())
	if err != nil {
		t.Fatalf("open isolated pool: %v", err)
	}
	t.Cleanup(func() { poolDB.Close() })

	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		t.Fatalf("read embedded migrations: %v", err)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })

	var mig038Body string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		raw, readErr := migrations.FS.ReadFile(entry.Name())
		if readErr != nil {
			t.Fatalf("read migration %s: %v", entry.Name(), readErr)
		}
		prefix := strings.SplitN(entry.Name(), "_", 2)[0]
		if prefix == "038" {
			mig038Body = string(raw)
			continue
		}
		if prefix > "038" {
			continue
		}
		if _, execErr := poolDB.Exec(string(raw)); execErr != nil {
			t.Fatalf("apply baseline migration %s: %v", entry.Name(), execErr)
		}
	}
	if mig038Body == "" {
		t.Fatal("migration 038 SQL not found")
	}

	// Deactivate any migration-seeded active sessions inside this throwaway schema
	// so ActiveAcademicSession deterministically selects the synthetic test session.
	if _, err := poolDB.Exec(`UPDATE academic_sessions SET status = 'inactive' WHERE status = 'active'`); err != nil {
		t.Fatalf("deactivate seeded active sessions: %v", err)
	}

	suffix := time.Now().UnixNano()
	sessionName := fmt.Sprintf("TestSession-%d", suffix)
	className := fmt.Sprintf("TestClass-%d", suffix)

	var sessionID, termID, classID, studentID int
	if err := poolDB.QueryRow(`INSERT INTO academic_sessions (name, status) VALUES ($1, 'active') RETURNING id`, sessionName).Scan(&sessionID); err != nil {
		t.Fatalf("seed session: %v", err)
	}
	if err := poolDB.QueryRow(`INSERT INTO terms (name, session_id, status) VALUES ('First Term', $1, 'active') RETURNING id`, sessionID).Scan(&termID); err != nil {
		t.Fatalf("seed term: %v", err)
	}
	if err := poolDB.QueryRow(`INSERT INTO classes (name) VALUES ($1) RETURNING id`, className).Scan(&classID); err != nil {
		t.Fatalf("seed class: %v", err)
	}
	if err := poolDB.QueryRow(`
		INSERT INTO fee_structures (class_id, session_id, term_id, fee_type, amount)
		VALUES ($1, $2, $3, 'tuition', 50000.00)
		RETURNING id
	`, classID, sessionID, termID).Scan(new(int)); err != nil {
		t.Fatalf("seed fee structure: %v", err)
	}
	if err := poolDB.QueryRow(`
		INSERT INTO students (full_name, email, class, reg_number, user_name, password_hashed)
		VALUES ('Ada Okoro', 'ada-pg@example.com', $1, 'RC-PG-001', 'adapg001', 'hash')
		RETURNING id
	`, className).Scan(&studentID); err != nil {
		t.Fatalf("seed student: %v", err)
	}

	// Insert a pre-038 legacy pending payment before applying migration 038.
	var legacyPaymentID int
	if err := poolDB.QueryRow(`
		INSERT INTO payments (
			student_id, student_reg_number, student_class, student_name, paid_by,
			amount_paid, payment_succeed, payment_method, payment_reference,
			payment_status, approval_status, fee_type, academic_session_id, term_id, gateway
		) VALUES (
			$1, 'RC-PG-001', $2, 'Ada Okoro', 'Ada Okoro',
			50000.00, FALSE, 'paystack', 'RCCU-PG-LEGACY-1',
			'pending', 'pending', 'tuition', $3, $4, 'paystack'
		) RETURNING id
	`, studentID, className, sessionID, termID).Scan(&legacyPaymentID); err != nil {
		t.Fatalf("seed pre-038 payment: %v", err)
	}

	if _, err := poolDB.Exec(mig038Body); err != nil {
		t.Fatalf("apply migration 038: %v", err)
	}

	SetMigration038Active(true)
	t.Cleanup(func() { SetMigration038Active(false) })

	t.Setenv("APP_BASE_URL", "http://localhost:8080")
	t.Setenv("PAYSTACK_PUBLIC_KEY", "pk_test_12345")
	t.Setenv("PAYMENT_SPLIT_ENABLED", "true")
	t.Setenv("PAYSTACK_CHARGES_SUBACCOUNT", "ACCT_PG_CHARGES_001")

	origConfig := config.ActivePaymentConfig
	t.Cleanup(func() { config.ActivePaymentConfig = origConfig })
	config.ActivePaymentConfig = config.PaymentConfiguration{
		Version:          "pg-split-v1",
		GlobalEnabled:    true,
		DefaultBearer:    config.BearerChargesSubaccount,
		ZeroChargePolicy: config.ZeroChargeRejectOnlinePayment,
		GlobalCharges: []config.AdditionalChargeRule{
			{
				ID:        "tech_fee",
				Name:      "Tech Fee",
				Enabled:   true,
				Mode:      config.ChargeModeFixed,
				FixedKobo: 200000,
			},
		},
	}

	// 1. Verify legacy payment reconciles without a payment_settlements row.
	legacyHandler := &PaymentHandler{
		DB: poolDB,
		PaystackService: &stubPaystack{
			status:   "success",
			amount:   5000000,
			currency: "NGN",
			raw:      `{"status":true,"data":{"status":"success","amount":5000000,"currency":"NGN","fees":75000}}`,
		},
	}
	legacyStatus, err := legacyHandler.reconcilePayment(context.Background(), models.Payment{
		ID:               legacyPaymentID,
		AmountPaid:       50000,
		PaymentReference: "RCCU-PG-LEGACY-1",
		PaymentStatus:    models.PaymentStatusPending,
	})
	if err != nil {
		t.Fatalf("legacy reconcilePayment failed: %v", err)
	}
	if legacyStatus != models.PaymentStatusSuccess {
		t.Fatalf("legacy status = %q, want success", legacyStatus)
	}

	// Reset legacy row to rejected so tuition remains owed for split initialization tests.
	if _, err := poolDB.Exec(`UPDATE payments SET approval_status = 'rejected' WHERE id = $1`, legacyPaymentID); err != nil {
		t.Fatalf("reject legacy row: %v", err)
	}

	// 2. Initialize first split attempt and enforce unique payment_id constraint.
	ps1 := &stubPaystack{authorizationURL: "https://checkout.paystack.com/pg-1"}
	h1 := &PaymentHandler{DB: poolDB, PaystackService: ps1}
	rec1 := httptest.NewRecorder()
	h1.InitializePayment(rec1, payNowRequest(t, strconv.Itoa(studentID)))
	if rec1.Code != http.StatusOK {
		t.Fatalf("first InitializePayment = %d, want 200: %s", rec1.Code, rec1.Body.String())
	}

	var firstPaymentID int
	if err := poolDB.QueryRow(`SELECT id FROM payments WHERE payment_reference = $1`, ps1.initReference).Scan(&firstPaymentID); err != nil {
		t.Fatalf("lookup first payment id: %v", err)
	}

	if _, err := poolDB.Exec(`
		INSERT INTO payment_settlements (
			payment_id, payment_reference, provider, split_enabled,
			main_account_share_kobo, subaccount_share_kobo, subaccount_code, fee_bearer, settlement_status
		) VALUES ($1, 'DUP-REF', 'paystack', true, 5000000, 200000, 'ACCT_PG_CHARGES_001', 'subaccount', 'pending')
	`, firstPaymentID); err == nil {
		t.Fatal("expected unique payment_id violation on duplicate settlement row")
	}

	// 3. Second Pay Now retires first payment to 'abandoned' and settlement to 'failed'.
	ps2 := &stubPaystack{authorizationURL: "https://checkout.paystack.com/pg-2"}
	h2 := &PaymentHandler{DB: poolDB, PaystackService: ps2}
	rec2 := httptest.NewRecorder()
	h2.InitializePayment(rec2, payNowRequest(t, strconv.Itoa(studentID)))
	if rec2.Code != http.StatusOK {
		t.Fatalf("second InitializePayment = %d, want 200: %s", rec2.Code, rec2.Body.String())
	}

	var firstPayStatus, firstSettleStatus string
	if err := poolDB.QueryRow(`SELECT payment_status FROM payments WHERE id = $1`, firstPaymentID).Scan(&firstPayStatus); err != nil {
		t.Fatalf("query first payment status: %v", err)
	}
	if err := poolDB.QueryRow(`SELECT settlement_status FROM payment_settlements WHERE payment_id = $1`, firstPaymentID).Scan(&firstSettleStatus); err != nil {
		t.Fatalf("query first settlement status: %v", err)
	}
	if firstPayStatus != models.PaymentStatusAbandoned || firstSettleStatus != "failed" {
		t.Fatalf("retired first attempt state = (%q, %q), want (abandoned, failed)", firstPayStatus, firstSettleStatus)
	}

	// 4. Failed Paystack init runs cleanup CTE marking payment 'abandoned' and settlement 'failed'.
	psFail := &stubPaystack{initErr: errors.New("gateway timeout")}
	hFail := &PaymentHandler{DB: poolDB, PaystackService: psFail}
	recFail := httptest.NewRecorder()
	hFail.InitializePayment(recFail, payNowRequest(t, strconv.Itoa(studentID)))
	if recFail.Code != http.StatusBadGateway {
		t.Fatalf("failed Paystack InitializePayment = %d, want 502: %s", recFail.Code, recFail.Body.String())
	}

	var failedPayStatus, failedSettleStatus string
	if err := poolDB.QueryRow(`
		SELECT p.payment_status, ps.settlement_status
		FROM payments p
		JOIN payment_settlements ps ON ps.payment_id = p.id
		WHERE p.payment_reference = $1
	`, psFail.initReference).Scan(&failedPayStatus, &failedSettleStatus); err != nil {
		t.Fatalf("query cleaned up failed attempt: %v", err)
	}
	if failedPayStatus != models.PaymentStatusAbandoned || failedSettleStatus != "failed" {
		t.Fatalf("Paystack failure cleanup state = (%q, %q), want (abandoned, failed)", failedPayStatus, failedSettleStatus)
	}

	// 5. Reconcile second attempt via payment_id and verify settled net figures.
	var secondPaymentID int
	if err := poolDB.QueryRow(`SELECT id FROM payments WHERE payment_reference = $1`, ps2.initReference).Scan(&secondPaymentID); err != nil {
		t.Fatalf("lookup second payment id: %v", err)
	}
	hReconcile := &PaymentHandler{
		DB: poolDB,
		PaystackService: &stubPaystack{
			status:   "success",
			amount:   5200000,
			currency: "NGN",
			raw:      `{"status":true,"data":{"status":"success","amount":5200000,"currency":"NGN","fees":85000}}`,
		},
	}
	recStatus, err := hReconcile.reconcilePayment(context.Background(), models.Payment{
		ID:               secondPaymentID,
		AmountPaid:       52000,
		PaymentReference: ps2.initReference,
		PaymentStatus:    models.PaymentStatusPending,
	})
	if err != nil {
		t.Fatalf("reconcile second payment: %v", err)
	}
	if recStatus != models.PaymentStatusSuccess {
		t.Fatalf("reconcile status = %q, want success", recStatus)
	}

	var settleStatus string
	var actualFee, actualMain, actualSub int64
	if err := poolDB.QueryRow(`
		SELECT settlement_status, actual_gateway_fee_kobo, actual_main_settled_kobo, actual_sub_settled_kobo
		FROM payment_settlements WHERE payment_id = $1
	`, secondPaymentID).Scan(&settleStatus, &actualFee, &actualMain, &actualSub); err != nil {
		t.Fatalf("query settled payment_settlements: %v", err)
	}
	if settleStatus != "settled" || actualFee != 85000 || actualMain != 5000000 || actualSub != 115000 {
		t.Fatalf("unexpected settlement ledger values: status=%q fee=%d main=%d sub=%d", settleStatus, actualFee, actualMain, actualSub)
	}
}

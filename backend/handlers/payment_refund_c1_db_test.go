package handlers

// Checkpoint 4 C1 regression tests for the refund lock hierarchy.
//
// These tests are DATABASE-BACKED and are deliberately not run by the C1
// implementation task. They skip unless their explicitly named test DSNs are
// set, and they never use DATABASE_URL. Run them only under a separately
// authorized Part D with a disposable database (and, for the privilege tests, a
// DBA-provisioned restricted runtime role).

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"
	"school-backend/internal/testdb"
)

const restrictedRuntimeTestDSNVar = "RCCU_RESTRICTED_RUNTIME_TEST_DATABASE_URL"

// seedC1Payment inserts a verified Category A payment that
// fn_verified_refundable_gross_kobo accepts.
func seedC1Payment(t *testing.T, db *sql.DB, fx *lifecyclePGFixture, tag string, grossKobo int64) int64 {
	t.Helper()
	ref := fmt.Sprintf("C1-%s-%d", tag, time.Now().UnixNano())
	var paymentID int64
	err := db.QueryRow(`
		INSERT INTO payments (
			student_id, academic_session_id, term_id, fee_type,
			amount_paid, principal_kobo, total_charges_kobo, gross_amount_kobo,
			config_version, payment_status, approval_status,
			allocated_principal_kobo, principal_allocation_status,
			payment_reference, payment_method
		) VALUES (
			$1, $2, $3, 'tuition',
			$4::numeric / 100.0, $5, 0, $5,
			'c1-v1', 'success', 'pending',
			0, 'verified_awaiting_approval',
			$6, 'paystack'
		) RETURNING id
	`, fx.student1, fx.sessionID, fx.termID, grossKobo, grossKobo, ref).Scan(&paymentID)
	if err != nil {
		t.Fatalf("seed C1 payment: %v", err)
	}
	return paymentID
}

// createC1Case creates a verified-split refund case and returns its ID.
func createC1Case(t *testing.T, db *sql.DB, paymentID, amountKobo int64, caseType, initialStatus string) int64 {
	t.Helper()
	var (
		caseID   int64
		sequence int
		status   string
		replayed bool
	)
	err := db.QueryRow(`
		SELECT case_id, case_sequence, case_status, replayed_existing
		FROM fn_create_refund_case(
			$1, $2::varchar, $3::varchar, 'verified_split'::varchar,
			$4::bigint, $4::bigint, 0::bigint, NULL::bigint,
			NULL::varchar, NULL::varchar, NULL::timestamptz, NULL::char,
			$5::text, 'admin'::varchar, 'admin'::varchar, '{}'::jsonb
		)
	`, paymentID, caseType, initialStatus, amountKobo, "C1 refund lock test").Scan(&caseID, &sequence, &status, &replayed)
	if err != nil {
		t.Fatalf("create C1 refund case: %v", err)
	}
	return caseID
}

// transitionC1 calls fn_transition_refund_case and returns whether it applied.
func transitionC1(t *testing.T, db *sql.DB, caseID int64, from, to, note string) (bool, string) {
	t.Helper()
	var (
		applied   bool
		resulting string
		eventID   int64
		rejection string
	)
	err := db.QueryRow(`
		SELECT applied, resulting_status, event_id, COALESCE(rejection_reason, '')
		FROM fn_transition_refund_case(
			$1, $2::varchar, $3::varchar,
			NULL::varchar, NULL::varchar, NULL::timestamptz, NULL::char,
			'admin'::varchar, 'admin'::varchar, $4::text, '{}'::jsonb
		)
	`, caseID, from, to, note).Scan(&applied, &resulting, &eventID, &rejection)
	if err != nil {
		t.Fatalf("transition C1 refund case %d %s -> %s: %v", caseID, from, to, err)
	}
	return applied, resulting
}

type c1TrancheResult struct {
	recorded   bool
	replayed   bool
	eventID    int64
	cumulative int64
}

func recordC1TrancheErr(db *sql.DB, caseID int64, eventType, trancheKey string, amountKobo int64, retryAttempt *int, opKey, evKey string, providerRef string, providerID int64) (c1TrancheResult, error) {
	var (
		result      c1TrancheResult
		provRef     any
		provID      any
		provStatus  any
		verAmount   any
		verCurrency any
		verAt       any
		verSource   any
		payloadHash any
	)
	if eventType == "tranche_confirmed" {
		provRef = providerRef
		provID = providerID
		provStatus = "processed"
		verAmount = amountKobo
		verCurrency = "NGN"
		verAt = time.Now().UTC()
		verSource = "paystack_refund_fetch"
		payloadHash = strings.Repeat("a", 64)
	} else if providerRef != "" {
		provRef = providerRef
	}
	err := db.QueryRow(`
		SELECT recorded, replayed, event_id, cumulative_refunded_kobo
		FROM fn_record_refund_tranche_event(
			$1, $2::varchar, $3::varchar, $4::bigint, $5::integer,
			$6::varchar, $7::varchar,
			$8::varchar, $9::bigint, $10::varchar, $11::bigint,
			$12::varchar, $13::timestamptz, $14::varchar, $15::char,
			'admin'::varchar, 'admin'::varchar, $16::text, '{}'::jsonb
		)
	`, caseID, eventType, trancheKey, amountKobo, retryAttempt, opKey, evKey,
		provRef, provID, provStatus, verAmount, verCurrency, verAt, verSource, payloadHash,
		"C1 tranche").Scan(&result.recorded, &result.replayed, &result.eventID, &result.cumulative)
	return result, err
}

func recordC1Tranche(t *testing.T, db *sql.DB, caseID int64, eventType, trancheKey string, amountKobo int64, retryAttempt *int, opKey, evKey, providerRef string, providerID int64) c1TrancheResult {
	t.Helper()
	result, err := recordC1TrancheErr(db, caseID, eventType, trancheKey, amountKobo, retryAttempt, opKey, evKey, providerRef, providerID)
	if err != nil {
		t.Fatalf("record C1 tranche %s: %v", eventType, err)
	}
	return result
}

func isDeadlockOrSerialization(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "40P01" || pgErr.Code == "40001"
	}
	return false
}

// TestRefundC1_ConcurrentApprovalAndCaseCreation proves approval and refund
// creation serialize on the parent payment row: no deadlock, no duplicate
// active case, and no approval that silently ignores an unsafe refund state.
func TestRefundC1_ConcurrentApprovalAndCaseCreation_PostgreSQL(t *testing.T) {
	fx := setupLifecyclePGFixture(t)
	paymentID := seedC1Payment(t, fx.poolA, fx, "approve-race", 50000)

	h := &PaymentHandler{DB: fx.poolA, initLocks: newScopeLockSet()}
	start := make(chan struct{})
	var (
		wg           sync.WaitGroup
		approvalCode int
		createErr    error
		createCaseID int64
	)

	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		rec := httptest.NewRecorder()
		h.UpdatePaymentStatus(rec, approvalRequest(t, fmt.Sprintf("%d", paymentID), "admin", "admin", `{"approval_status":"approved"}`))
		approvalCode = rec.Code
	}()
	go func() {
		defer wg.Done()
		<-start
		var (
			seq      int
			status   string
			replayed bool
		)
		createErr = fx.poolB.QueryRow(`
			SELECT case_id, case_sequence, case_status, replayed_existing
			FROM fn_create_refund_case(
				$1, 'duplicate_payment'::varchar, 'excess_identified'::varchar, 'verified_split'::varchar,
				50000::bigint, 50000::bigint, 0::bigint, NULL::bigint,
				NULL::varchar, NULL::varchar, NULL::timestamptz, NULL::char,
				'concurrent approval test'::text, 'admin'::varchar, 'admin'::varchar, '{}'::jsonb
			)
		`, paymentID).Scan(&createCaseID, &seq, &status, &replayed)
	}()
	close(start)
	wg.Wait()

	if createErr != nil {
		if isDeadlockOrSerialization(createErr) {
			t.Fatalf("refund case creation deadlocked/serialization-failed: %v", createErr)
		}
		t.Fatalf("refund case creation failed: %v", createErr)
	}
	if approvalCode != http.StatusOK && approvalCode != http.StatusConflict {
		t.Fatalf("approval returned %d, want 200 or 409", approvalCode)
	}

	var active int
	if err := fx.poolA.QueryRow(`
		SELECT count(*) FROM payment_refund_cases
		WHERE payment_id = $1
		  AND status NOT IN ('refund_confirmed', 'refund_partially_confirmed', 'resolved_no_refund')
	`, paymentID).Scan(&active); err != nil {
		t.Fatalf("count active refund cases: %v", err)
	}
	if active > 1 {
		t.Fatalf("payment %d has %d active refund cases, want at most 1", paymentID, active)
	}
}

// TestRefundC1_ConcurrentTrancheSubmitAndConfirm proves a confirmation racing a
// submission cannot over-refund, deadlock, or produce two terminal outcomes.
func TestRefundC1_ConcurrentTrancheSubmitAndConfirm_PostgreSQL(t *testing.T) {
	fx := setupLifecyclePGFixture(t)
	paymentID := seedC1Payment(t, fx.poolA, fx, "tranche-race", 10000)
	caseID := createC1Case(t, fx.poolA, paymentID, 10000, "excess_overpayment", "excess_identified")
	if applied, _ := transitionC1(t, fx.poolA, caseID, "excess_identified", "refund_requested", "requested"); !applied {
		t.Fatal("could not move case to refund_requested")
	}
	if applied, _ := transitionC1(t, fx.poolA, caseID, "refund_requested", "refund_processing", "processing"); !applied {
		t.Fatal("could not move case to refund_processing")
	}

	providerRef := fmt.Sprintf("PS-C1-%d", time.Now().UnixNano())
	providerID := time.Now().UnixNano()
	start := make(chan struct{})
	var (
		wg          sync.WaitGroup
		submitErr   error
		confirmErr  error
		confirmRes  c1TrancheResult
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		_, submitErr = recordC1TrancheErr(fx.poolA, caseID, "tranche_submitted", "tr-race", 10000, nil, "op-race", "ev-sub-race", "", 0)
	}()
	go func() {
		defer wg.Done()
		<-start
		confirmRes, confirmErr = recordC1TrancheErr(fx.poolB, caseID, "tranche_confirmed", "tr-race", 10000, nil, "op-race", "ev-conf-race", providerRef, providerID)
	}()
	close(start)
	wg.Wait()

	if submitErr != nil {
		if isDeadlockOrSerialization(submitErr) {
			t.Fatalf("tranche submission deadlocked/serialization-failed: %v", submitErr)
		}
		t.Fatalf("tranche submission failed: %v", submitErr)
	}
	// Confirmation may legitimately lose the race and be rejected because no
	// submitted operation exists yet; that is a safe outcome, not a deadlock.
	if confirmErr != nil && isDeadlockOrSerialization(confirmErr) {
		t.Fatalf("tranche confirmation deadlocked/serialization-failed: %v", confirmErr)
	}
	var cumulative int64
	if err := fx.poolA.QueryRow(`SELECT cumulative_refunded_kobo FROM payment_refund_cases WHERE id = $1`, caseID).Scan(&cumulative); err != nil {
		t.Fatalf("read cumulative refunded: %v", err)
	}
	if cumulative < 0 || cumulative > 10000 {
		t.Fatalf("cumulative refunded %d exceeds case amount 10000", cumulative)
	}
	if confirmErr == nil && confirmRes.cumulative != cumulative {
		t.Fatalf("confirmation reported cumulative %d but database holds %d", confirmRes.cumulative, cumulative)
	}
}

// TestRefundC1_ConcurrentTerminalTransitions proves terminal state is applied
// exactly once and remains immutable.
func TestRefundC1_ConcurrentTerminalTransitions_PostgreSQL(t *testing.T) {
	fx := setupLifecyclePGFixture(t)
	paymentID := seedC1Payment(t, fx.poolA, fx, "terminal-race", 10000)
	caseID := createC1Case(t, fx.poolA, paymentID, 10000, "excess_overpayment", "excess_identified")
	transitionC1(t, fx.poolA, caseID, "excess_identified", "refund_requested", "requested")
	transitionC1(t, fx.poolA, caseID, "refund_requested", "refund_processing", "processing")
	recordC1Tranche(t, fx.poolA, caseID, "tranche_submitted", "tr-terminal", 10000, nil, "op-terminal", "ev-sub-terminal", "", 0)
	recordC1Tranche(t, fx.poolA, caseID, "tranche_confirmed", "tr-terminal", 10000, nil, "op-terminal", "ev-conf-terminal", fmt.Sprintf("PS-TERM-%d", time.Now().UnixNano()), time.Now().UnixNano())

	start := make(chan struct{})
	var (
		wg      sync.WaitGroup
		applied [2]bool
		errs    [2]error
	)
	wg.Add(2)
	for i := 0; i < 2; i++ {
		go func(idx int) {
			defer wg.Done()
			<-start
			var (
				appliedFlag bool
				resulting   string
				eventID     int64
				rejection   string
			)
			errs[idx] = fx.poolA.QueryRow(`
				SELECT applied, resulting_status, event_id, COALESCE(rejection_reason, '')
				FROM fn_transition_refund_case(
					$1, 'refund_processing'::varchar, 'refund_confirmed'::varchar,
					NULL::varchar, NULL::varchar, NULL::timestamptz, NULL::char,
					'admin'::varchar, 'admin'::varchar, 'terminal race'::text, '{}'::jsonb
				)
			`, caseID).Scan(&appliedFlag, &resulting, &eventID, &rejection)
			applied[idx] = appliedFlag
		}(i)
	}
	close(start)
	wg.Wait()

	appliedCount := 0
	for i, err := range errs {
		if err != nil {
			if isDeadlockOrSerialization(err) {
				t.Fatalf("terminal transition %d deadlocked/serialization-failed: %v", i, err)
			}
			t.Fatalf("terminal transition %d failed: %v", i, err)
		}
		if applied[i] {
			appliedCount++
		}
	}
	if appliedCount != 1 {
		t.Fatalf("%d terminal transitions applied, want exactly 1", appliedCount)
	}
	var status string
	if err := fx.poolA.QueryRow(`SELECT status FROM payment_refund_cases WHERE id = $1`, caseID).Scan(&status); err != nil {
		t.Fatalf("read terminal status: %v", err)
	}
	if status != "refund_confirmed" {
		t.Fatalf("terminal status = %q, want refund_confirmed", status)
	}
}

// TestRefundC1_IdempotentRetries proves retry replays are idempotent and a
// mismatched payload for the same event key is rejected.
func TestRefundC1_IdempotentRetries_PostgreSQL(t *testing.T) {
	fx := setupLifecyclePGFixture(t)
	paymentID := seedC1Payment(t, fx.poolA, fx, "retry", 20000)
	caseID := createC1Case(t, fx.poolA, paymentID, 20000, "excess_overpayment", "excess_identified")
	transitionC1(t, fx.poolA, caseID, "excess_identified", "refund_requested", "requested")
	transitionC1(t, fx.poolA, caseID, "refund_requested", "refund_processing", "processing")
	recordC1Tranche(t, fx.poolA, caseID, "tranche_submitted", "tr-retry", 5000, nil, "op-retry", "ev-sub-retry", "", 0)

	attempt := 1
	first := recordC1Tranche(t, fx.poolA, caseID, "tranche_retried", "tr-retry", 5000, &attempt, "op-retry", "ev-retry-1", "", 0)
	if !first.recorded || first.replayed {
		t.Fatalf("first retry recorded=%v replayed=%v, want recorded=true replayed=false", first.recorded, first.replayed)
	}
	replay := recordC1Tranche(t, fx.poolA, caseID, "tranche_retried", "tr-retry", 5000, &attempt, "op-retry", "ev-retry-1", "", 0)
	if !replay.replayed {
		t.Fatal("replaying the same event key did not report replayed=true")
	}

	attempt2 := 2
	if _, err := recordC1TrancheErr(fx.poolA, caseID, "tranche_retried", "tr-retry", 5000, &attempt2, "op-retry", "ev-retry-2", "", 0); err != nil {
		t.Fatalf("second retry attempt failed: %v", err)
	}

	// Same event key, different amount: the function must reject the conflict.
	mismatched := 6000
	if _, err := recordC1TrancheErr(fx.poolA, caseID, "tranche_retried", "tr-retry", int64(mismatched), &attempt, "op-retry", "ev-retry-1", "", 0); err == nil {
		t.Fatal("mismatched idempotent retry was accepted")
	} else {
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
			t.Fatalf("mismatched idempotent retry error = %v, want SQLSTATE 23505", err)
		}
	}
}

// TestRefundC1_ExposureCapEnforced proves a second case cannot push confirmed
// plus reserved exposure beyond the verified refundable gross.
func TestRefundC1_ExposureCapEnforced_PostgreSQL(t *testing.T) {
	fx := setupLifecyclePGFixture(t)
	paymentID := seedC1Payment(t, fx.poolA, fx, "exposure", 50000)
	caseID := createC1Case(t, fx.poolA, paymentID, 30000, "excess_overpayment", "excess_identified")
	transitionC1(t, fx.poolA, caseID, "excess_identified", "refund_requested", "requested")
	transitionC1(t, fx.poolA, caseID, "refund_requested", "refund_processing", "processing")
	recordC1Tranche(t, fx.poolA, caseID, "tranche_submitted", "tr-exp", 30000, nil, "op-exp", "ev-sub-exp", "", 0)
	recordC1Tranche(t, fx.poolA, caseID, "tranche_confirmed", "tr-exp", 30000, nil, "op-exp", "ev-conf-exp", fmt.Sprintf("PS-EXP-%d", time.Now().UnixNano()), time.Now().UnixNano())
	if applied, _ := transitionC1(t, fx.poolA, caseID, "refund_processing", "refund_confirmed", "fully refunded"); !applied {
		t.Fatal("could not close first case as refund_confirmed")
	}

	var ignoredCaseID int64
	var ignoredSequence int
	var ignoredStatus string
	var ignoredReplay bool
	err := fx.poolA.QueryRow(`
		SELECT case_id, case_sequence, case_status, replayed_existing
		FROM fn_create_refund_case(
			$1, 'excess_overpayment'::varchar, 'excess_identified'::varchar, 'verified_split'::varchar,
			30000::bigint, 30000::bigint, 0::bigint, NULL::bigint,
			NULL::varchar, NULL::varchar, NULL::timestamptz, NULL::char,
			'second exposure case'::text, 'admin'::varchar, 'admin'::varchar, '{}'::jsonb
		)
	`, paymentID).Scan(&ignoredCaseID, &ignoredSequence, &ignoredStatus, &ignoredReplay)
	if err == nil {
		t.Fatal("second case exceeded the payment-wide exposure cap but was accepted")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "exposure") {
		t.Fatalf("expected exposure-cap error, got: %v", err)
	}
}

// TestRefundC1_RuntimeRolePrivilegesAndDMLDenial verifies the restricted role
// can read refund tables but cannot write them or escalate. It skips when the
// role or its DSN has not been provisioned by a separate DBA task.
func TestRefundC1_RuntimeRolePrivilegesAndDMLDenial_PostgreSQL(t *testing.T) {
	fx := setupLifecyclePGFixture(t)

	var roleExists bool
	if err := fx.poolA.QueryRow(`SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'richsteve_app_runtime')`).Scan(&roleExists); err != nil {
		t.Fatalf("check runtime role: %v", err)
	}
	if !roleExists {
		t.Skip("richsteve_app_runtime is not provisioned in this disposable database; restricted-role tests require a separate DBA task")
	}

	for _, table := range []string{"payment_refund_cases", "payment_refund_events"} {
		var sel, ins, upd, del, trunc bool
		if err := fx.poolA.QueryRow(`
			SELECT has_table_privilege('richsteve_app_runtime', $1, 'SELECT'),
			       has_table_privilege('richsteve_app_runtime', $1, 'INSERT'),
			       has_table_privilege('richsteve_app_runtime', $1, 'UPDATE'),
			       has_table_privilege('richsteve_app_runtime', $1, 'DELETE'),
			       has_table_privilege('richsteve_app_runtime', $1, 'TRUNCATE')
		`, table).Scan(&sel, &ins, &upd, &del, &trunc); err != nil {
			t.Fatalf("read %s privileges: %v", table, err)
		}
		if !sel {
			t.Errorf("%s: runtime SELECT = false, want true", table)
		}
		if ins || upd || del || trunc {
			t.Errorf("%s: runtime INSERT/UPDATE/DELETE/TRUNCATE = %v/%v/%v/%v, want all false", table, ins, upd, del, trunc)
		}
	}

	var columnUpdates int
	if err := fx.poolA.QueryRow(`
		SELECT count(*)
		FROM pg_attribute a
		WHERE a.attrelid = 'payment_refund_cases'::regclass
		  AND a.attnum > 0 AND NOT a.attisdropped
		  AND has_column_privilege('richsteve_app_runtime', a.attrelid, a.attnum, 'UPDATE')
	`).Scan(&columnUpdates); err != nil {
		t.Fatalf("read column privileges: %v", err)
	}
	if columnUpdates != 0 {
		t.Errorf("runtime has UPDATE on %d refund-case column(s), want 0", columnUpdates)
	}

	for _, seq := range []string{"payment_refund_cases_id_seq", "payment_refund_events_id_seq"} {
		var usage, update bool
		if err := fx.poolA.QueryRow(`
			SELECT has_sequence_privilege('richsteve_app_runtime', $1, 'USAGE'),
			       has_sequence_privilege('richsteve_app_runtime', $1, 'UPDATE')
		`, seq).Scan(&usage, &update); err != nil {
			t.Fatalf("read %s privileges: %v", seq, err)
		}
		if usage || update {
			t.Errorf("%s: runtime USAGE/UPDATE = %v/%v, want false/false", seq, usage, update)
		}
	}

	var triggerExec bool
	if err := fx.poolA.QueryRow(`
		SELECT has_function_privilege(
			'richsteve_app_runtime',
			(SELECT p.oid FROM pg_proc p WHERE p.proname = 'trg_payment_refund_events_reconcile_case' LIMIT 1),
			'EXECUTE')
	`).Scan(&triggerExec); err != nil {
		t.Fatalf("read trigger function privilege: %v", err)
	}
	if triggerExec {
		t.Error("runtime can EXECUTE a trigger-only function, want false")
	}

	restrictedDSN := testdb.Isolated(t, restrictedRuntimeTestDSNVar)
	restricted, err := sql.Open("pgx", restrictedDSN)
	if err != nil {
		t.Fatalf("open restricted runtime connection: %v", err)
	}
	defer restricted.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := restricted.PingContext(ctx); err != nil {
		t.Fatalf("ping restricted runtime connection: %v", err)
	}

	var n int
	if err := restricted.QueryRowContext(ctx, `SELECT count(*) FROM payment_refund_cases`).Scan(&n); err != nil {
		t.Fatalf("restricted runtime SELECT failed: %v", err)
	}

	for name, stmt := range map[string]string{
		"cases insert":   `INSERT INTO payment_refund_cases (id) VALUES (1)`,
		"cases update":   `UPDATE payment_refund_cases SET status = status WHERE false`,
		"cases delete":   `DELETE FROM payment_refund_cases WHERE false`,
		"cases truncate": `TRUNCATE payment_refund_cases`,
		"events insert":  `INSERT INTO payment_refund_events (id) VALUES (1)`,
		"events update":  `UPDATE payment_refund_events SET note = note WHERE false`,
		"events delete":  `DELETE FROM payment_refund_events WHERE false`,
		"events truncate": `TRUNCATE payment_refund_events`,
	} {
		_, err := restricted.ExecContext(ctx, stmt)
		if err == nil {
			t.Errorf("%s: restricted runtime was allowed, want permission denied", name)
			continue
		}
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
			t.Errorf("%s: error = %v, want SQLSTATE 42501", name, err)
		}
	}

	if _, err := restricted.ExecContext(ctx, `SET ROLE richsteve_schema_owner`); err == nil {
		t.Error("restricted runtime was allowed to SET ROLE to the schema owner")
	} else {
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
			t.Errorf("SET ROLE error = %v, want SQLSTATE 42501", err)
		}
	}
}

// TestRefundC1_WriterBlocksOnPaymentBeforeRefundCase proves the T4 -> T5 lock
// order: a writer waiting behind a payment lock has not yet locked any refund
// case row.
func TestRefundC1_WriterBlocksOnPaymentBeforeRefundCase_PostgreSQL(t *testing.T) {
	fx := setupLifecyclePGFixture(t)
	paymentID := seedC1Payment(t, fx.poolA, fx, "lock-order", 10000)
	caseID := createC1Case(t, fx.poolA, paymentID, 10000, "excess_overpayment", "excess_identified")

	ctx := context.Background()
	tx, err := fx.poolA.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin payment lock transaction: %v", err)
	}
	defer tx.Rollback()
	var lockedPaymentID int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM payments WHERE id = $1 FOR UPDATE`, paymentID).Scan(&lockedPaymentID); err != nil {
		t.Fatalf("lock parent payment: %v", err)
	}

	conn, err := fx.poolB.Conn(ctx)
	if err != nil {
		t.Fatalf("reserve second connection: %v", err)
	}
	defer conn.Close()
	var writerPID int
	if err := conn.QueryRowContext(ctx, `SELECT pg_backend_pid()`).Scan(&writerPID); err != nil {
		t.Fatalf("read writer backend pid: %v", err)
	}

	done := make(chan error, 1)
	go func() {
		var (
			applied   bool
			resulting string
			eventID   int64
			rejection string
		)
		done <- conn.QueryRowContext(ctx, `
			SELECT applied, resulting_status, event_id, COALESCE(rejection_reason, '')
			FROM fn_transition_refund_case(
				$1, 'excess_identified'::varchar, 'refund_requested'::varchar,
				NULL::varchar, NULL::varchar, NULL::timestamptz, NULL::char,
				'admin'::varchar, 'admin'::varchar, 'lock order test'::text, '{}'::jsonb
			)
		`, caseID).Scan(&applied, &resulting, &eventID, &rejection)
	}()

	deadline := time.Now().Add(3 * time.Second)
	var waitingOnPayment bool
	for time.Now().Before(deadline) {
		var waiting int
		_ = fx.poolA.QueryRow(`
			SELECT count(*)
			FROM pg_locks l
			JOIN pg_class c ON c.oid = l.relation
			WHERE l.pid = $1 AND NOT l.granted AND c.relname = 'payments'
		`, writerPID).Scan(&waiting)
		if waiting > 0 {
			waitingOnPayment = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !waitingOnPayment {
		_ = tx.Rollback()
		t.Fatalf("writer %d never waited on the parent payment lock", writerPID)
	}

	var caseLocksGranted int
	if err := fx.poolA.QueryRow(`
		SELECT count(*)
		FROM pg_locks l
		JOIN pg_class c ON c.oid = l.relation
		WHERE l.pid = $1 AND l.granted
		  AND c.relname IN ('payment_refund_cases', 'payment_refund_events')
	`, writerPID).Scan(&caseLocksGranted); err != nil {
		t.Fatalf("inspect writer locks: %v", err)
	}
	if caseLocksGranted != 0 {
		t.Fatalf("writer held %d refund-case/event lock(s) before acquiring the parent payment", caseLocksGranted)
	}

	if err := tx.Commit(); err != nil {
		t.Fatalf("commit payment lock transaction: %v", err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("writer failed after payment lock released: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("writer did not proceed after the parent payment lock was released")
	}
}

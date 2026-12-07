package handlers

import (
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/gorilla/mux"
	"school-backend/config"
	"school-backend/internal/testdb"
	"school-backend/middleware"
	"school-backend/migrations"
	"school-backend/models"
	"school-backend/services"
)

type lifecyclePaystackStub struct {
	mu          sync.Mutex
	initCalls   int
	verifyCalls int

	// Optional synchronization gate for simulating in-flight Paystack HTTP calls.
	blockEmail   string
	initStarted  chan struct{}
	initRelease  chan struct{}
	initOnce     sync.Once
	initCallback func(ref string) (authURL, accessCode string, err error)

	initErr  error
	authURL  string
	accCode  string
	lastRef  string
	initRefs []string

	verifyStatuses map[string]struct {
		status string
		amount int64
		err    error
	}
}

func (s *lifecyclePaystackStub) InitializeTransaction(email string, amountKobo int64, reference string, callbackURL string, metadata map[string]interface{}) (string, string, error) {
	return s.InitializeSplitTransaction(email, amountKobo, reference, callbackURL, "", 0, "", metadata)
}

func (s *lifecyclePaystackStub) InitializeSplitTransaction(email string, amountKobo int64, reference string, callbackURL string, subaccount string, transactionChargeKobo int64, bearer string, metadata map[string]interface{}) (string, string, error) {
	s.mu.Lock()
	s.initCalls++
	s.lastRef = reference
	s.initRefs = append(s.initRefs, reference)
	block := s.blockEmail != "" && email == s.blockEmail
	cb := s.initCallback
	initErr := s.initErr
	authURL := s.authURL
	accCode := s.accCode
	s.mu.Unlock()

	if block && s.initStarted != nil {
		s.initOnce.Do(func() { close(s.initStarted) })
		if s.initRelease != nil {
			<-s.initRelease
		}
	}
	if cb != nil {
		return cb(reference)
	}
	if initErr != nil {
		return "", "", initErr
	}
	if authURL == "" {
		authURL = "https://checkout.paystack.com/" + reference
	}
	if accCode == "" {
		accCode = "acc_" + reference
	}
	return authURL, accCode, nil
}

func (s *lifecyclePaystackStub) VerifyTransaction(reference string) (string, int64, string, string, error) {
	s.mu.Lock()
	s.verifyCalls++
	entry, ok := s.verifyStatuses[reference]
	s.mu.Unlock()

	if ok {
		if entry.err != nil {
			return "", 0, "", "", entry.err
		}
		amt := entry.amount
		if amt == 0 {
			amt = 5200000
		}
		raw := fmt.Sprintf(`{"status":true,"data":{"status":%q,"amount":%d,"currency":"NGN","fees":85000}}`, entry.status, amt)
		return entry.status, amt, "NGN", raw, nil
	}
	return "abandoned", 5200000, "NGN", `{"status":true,"data":{"status":"abandoned","amount":5200000,"currency":"NGN"}}`, nil
}

type lifecyclePGFixture struct {
	poolA     *sql.DB
	poolB     *sql.DB
	sessionID int
	termID    int
	student1  int
	student2  int
}

func setupLifecyclePGFixture(t *testing.T) *lifecyclePGFixture {
	t.Helper()
	dsn := testdb.Destructive(t, concurrencyTestDSNVar)

	control, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open control connection: %v", err)
	}
	t.Cleanup(func() { control.Close() })

	schema := fmt.Sprintf("rccu_init_life_%d", time.Now().UnixNano())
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
	scopedDSN := u.String()

	poolA, err := sql.Open("pgx", scopedDSN)
	if err != nil {
		t.Fatalf("open poolA: %v", err)
	}
	t.Cleanup(func() { poolA.Close() })

	poolB, err := sql.Open("pgx", scopedDSN)
	if err != nil {
		t.Fatalf("open poolB: %v", err)
	}
	t.Cleanup(func() { poolB.Close() })

	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		t.Fatalf("read migrations: %v", err)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		raw, readErr := migrations.FS.ReadFile(entry.Name())
		if readErr != nil {
			t.Fatalf("read migration %s: %v", entry.Name(), readErr)
		}
		if _, execErr := poolA.Exec(string(raw)); execErr != nil {
			t.Fatalf("apply migration %s: %v", entry.Name(), execErr)
		}
	}

	if _, err := poolA.Exec(`UPDATE academic_sessions SET status = 'inactive' WHERE status = 'active'`); err != nil {
		t.Fatalf("deactivate active sessions: %v", err)
	}
	suffix := time.Now().UnixNano()
	var sessionID, termID, classID, student1, student2 int
	if err := poolA.QueryRow(`INSERT INTO academic_sessions (name, status) VALUES ($1, 'active') RETURNING id`, fmt.Sprintf("Sess-%d", suffix)).Scan(&sessionID); err != nil {
		t.Fatalf("seed session: %v", err)
	}
	if err := poolA.QueryRow(`INSERT INTO terms (name, session_id, status) VALUES ('First Term', $1, 'active') RETURNING id`, sessionID).Scan(&termID); err != nil {
		t.Fatalf("seed term: %v", err)
	}
	className := fmt.Sprintf("Class-%d", suffix)
	if err := poolA.QueryRow(`INSERT INTO classes (name) VALUES ($1) RETURNING id`, className).Scan(&classID); err != nil {
		t.Fatalf("seed class: %v", err)
	}
	if err := poolA.QueryRow(`
		INSERT INTO fee_structures (class_id, session_id, term_id, fee_type, amount)
		VALUES ($1, $2, $3, 'tuition', 50000.00) RETURNING id
	`, classID, sessionID, termID).Scan(new(int)); err != nil {
		t.Fatalf("seed fee structure: %v", err)
	}
	if err := poolA.QueryRow(`
		INSERT INTO students (full_name, email, class, reg_number, user_name, password_hashed)
		VALUES ('Ada Okoro', 'ada-life@example.com', $1, 'RC-LIFE-1', 'adalife1', 'hash') RETURNING id
	`, className).Scan(&student1); err != nil {
		t.Fatalf("seed student1: %v", err)
	}
	if err := poolA.QueryRow(`
		INSERT INTO students (full_name, email, class, reg_number, user_name, password_hashed)
		VALUES ('Bisi Ade', 'bisi-life@example.com', $1, 'RC-LIFE-2', 'bisilife2', 'hash') RETURNING id
	`, className).Scan(&student2); err != nil {
		t.Fatalf("seed student2: %v", err)
	}

	SetMigration038Active(true)
	SetMigration039Active(true)
	SetMigration040Active(true)
	t.Cleanup(func() {
		SetMigration040Active(false)
		SetMigration039Active(false)
		SetMigration038Active(false)
	})

	t.Setenv("APP_BASE_URL", "http://localhost:8080")
	t.Setenv("PAYSTACK_SECRET_KEY", "sk_test_lifecycle_pg")
	t.Setenv("PAYSTACK_PUBLIC_KEY", "pk_test_lifecycle_pg")
	t.Setenv("PAYMENT_SPLIT_ENABLED", "true")
	t.Setenv("PAYSTACK_CHARGES_SUBACCOUNT", "ACCT_PG_LIFE_001")

	origCfg := config.ActivePaymentConfig
	t.Cleanup(func() { config.ActivePaymentConfig = origCfg })
	config.ActivePaymentConfig = config.PaymentConfiguration{
		Version:          "pg-life-v1",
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

	return &lifecyclePGFixture{
		poolA:     poolA,
		poolB:     poolB,
		sessionID: sessionID,
		termID:    termID,
		student1:  student1,
		student2:  student2,
	}
}

func makeInitRequest(studentID int, feeType, idemKey string) *http.Request {
	body := fmt.Sprintf(`{"fee_type":%q}`, feeType)
	req := httptest.NewRequest(http.MethodPost, "/payment/initialize", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if idemKey != "" {
		req.Header.Set("Idempotency-Key", idemKey)
	}
	return middleware.WithIdentity(req, strconv.Itoa(studentID), "student")
}

func TestInitializePayment_CrossInstanceConcurrencyAndReplay_PostgreSQL(t *testing.T) {
	fx := setupLifecyclePGFixture(t)

	ps := &lifecyclePaystackStub{
		blockEmail:  "ada-life@example.com",
		initStarted: make(chan struct{}),
		initRelease: make(chan struct{}),
	}

	// Two separate PaymentHandler instances with independent DB pools and
	// completely isolated in-process lock maps, simulating two backend pods.
	hA := &PaymentHandler{DB: fx.poolA, PaystackService: ps, initLocks: newScopeLockSet()}
	hB := &PaymentHandler{DB: fx.poolB, PaystackService: ps, initLocks: newScopeLockSet()}

	recA := httptest.NewRecorder()
	doneA := make(chan struct{})
	go func() {
		defer close(doneA)
		hA.InitializePayment(recA, makeInitRequest(fx.student1, "tuition", "idem-s1-first"))
	}()

	select {
	case <-ps.initStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for Instance A to reach Paystack HTTP call")
	}

	// Verify DB persists an active 'initializing' lease while Paystack is in-flight.
	var dbInitState string
	var leaseActive bool
	if err := fx.poolB.QueryRow(`
		SELECT init_state, (init_lease_expires_at IS NOT NULL AND init_lease_expires_at > NOW())
		FROM payments WHERE student_id = $1 AND fee_type = 'tuition'
	`, fx.student1).Scan(&dbInitState, &leaseActive); err != nil {
		close(ps.initRelease)
		<-doneA
		t.Fatalf("inspect in-flight lease: %v", err)
	}
	if dbInitState != models.PaymentInitInitializing || !leaseActive {
		close(ps.initRelease)
		<-doneA
		t.Fatalf("unexpected in-flight DB state: init_state=%q leaseActive=%v", dbInitState, leaseActive)
	}

	// Instance B receives competing request with a DIFFERENT Idempotency-Key while A is in-flight.
	recBConflict := httptest.NewRecorder()
	hB.InitializePayment(recBConflict, makeInitRequest(fx.student1, "Tuition", "idem-s1-second"))
	if recBConflict.Code != http.StatusConflict {
		close(ps.initRelease)
		<-doneA
		t.Fatalf("Instance B competing request status = %d, want 409 Conflict: %s", recBConflict.Code, recBConflict.Body.String())
	}

	// Unrelated Student 2 initializes concurrently on Instance B using the SAME Idempotency-Key string without collision.
	recS2 := httptest.NewRecorder()
	hB.InitializePayment(recS2, makeInitRequest(fx.student2, "tuition", "idem-s1-first"))
	if recS2.Code != http.StatusOK {
		close(ps.initRelease)
		<-doneA
		t.Fatalf("Student 2 concurrent initialization status = %d, want 200 OK: %s", recS2.Code, recS2.Body.String())
	}

	// Allow Instance A's Paystack call to complete and persist ready checkout.
	close(ps.initRelease)
	<-doneA
	if recA.Code != http.StatusOK {
		t.Fatalf("Instance A status = %d, want 200 OK: %s", recA.Code, recA.Body.String())
	}

	var respA map[string]interface{}
	if err := json.Unmarshal(recA.Body.Bytes(), &respA); err != nil {
		t.Fatalf("decode Instance A response: %v", err)
	}
	refA, _ := respA["reference"].(string)
	urlA, _ := respA["authorization_url"].(string)
	accA, _ := respA["access_code"].(string)
	if refA == "" || urlA == "" || accA == "" {
		t.Fatalf("incomplete checkout response from Instance A: %v", respA)
	}

	ps.mu.Lock()
	callsAfterFirst := ps.initCalls
	ps.mu.Unlock()
	if callsAfterFirst != 2 {
		t.Fatalf("Paystack initCalls = %d, want 2 (1 for student1 + 1 for student2)", callsAfterFirst)
	}

	// Retry on Instance B with the SAME Idempotency-Key replays the persisted checkout without calling Paystack.
	recReplaySameKey := httptest.NewRecorder()
	hB.InitializePayment(recReplaySameKey, makeInitRequest(fx.student1, "tuition", "idem-s1-first"))
	if recReplaySameKey.Code != http.StatusOK {
		t.Fatalf("same-key replay status = %d, want 200 OK: %s", recReplaySameKey.Code, recReplaySameKey.Body.String())
	}
	var respReplay map[string]interface{}
	_ = json.Unmarshal(recReplaySameKey.Body.Bytes(), &respReplay)
	if respReplay["reference"] != refA || respReplay["authorization_url"] != urlA || respReplay["access_code"] != accA {
		t.Fatalf("same-key replay returned %v, want (%s, %s, %s)", respReplay, refA, urlA, accA)
	}

	// Retry on Instance B with a DIFFERENT Idempotency-Key verifies unpaid refA and replays the single persisted checkout (no second checkout created!).
	recReplayDiffKey := httptest.NewRecorder()
	hB.InitializePayment(recReplayDiffKey, makeInitRequest(fx.student1, "tuition", "idem-s1-third"))
	if recReplayDiffKey.Code != http.StatusOK {
		t.Fatalf("different-key replay status = %d, want 200 OK: %s", recReplayDiffKey.Code, recReplayDiffKey.Body.String())
	}
	var respDiffKey map[string]interface{}
	_ = json.Unmarshal(recReplayDiffKey.Body.Bytes(), &respDiffKey)
	if respDiffKey["reference"] != refA || respDiffKey["authorization_url"] != urlA {
		t.Fatalf("different-key request created duplicate checkout %v instead of replaying %s", respDiffKey, refA)
	}

	ps.mu.Lock()
	callsAtEnd := ps.initCalls
	verifiesAtEnd := ps.verifyCalls
	ps.mu.Unlock()
	if callsAtEnd != 2 {
		t.Fatalf("Paystack initCalls = %d, want 2 (no duplicate checkout created on replays)", callsAtEnd)
	}
	if verifiesAtEnd < 1 {
		t.Fatalf("expected VerifyTransaction check before replaying with different idempotency key")
	}
}

func TestInitializePayment_CrashRecoveryAndFailures_PostgreSQL(t *testing.T) {
	fx := setupLifecyclePGFixture(t)

	// 1. Confirmed Paystack rejection marks failed / init_failed and settlement failed.
	psReject := &lifecyclePaystackStub{
		initErr: &services.PaystackInitError{
			ConfirmedRejection: true,
			StatusCode:         http.StatusBadRequest,
			Err:                errors.New("Paystack initialize failed: Invalid Subaccount"),
		},
	}
	hReject := &PaymentHandler{DB: fx.poolA, PaystackService: psReject, initLocks: newScopeLockSet()}
	recRej := httptest.NewRecorder()
	hReject.InitializePayment(recRej, makeInitRequest(fx.student1, "tuition", "idem-rej-1"))
	if recRej.Code != http.StatusBadGateway {
		t.Fatalf("confirmed rejection status = %d, want 502", recRej.Code)
	}
	var payStatus, initState, settleStatus string
	if err := fx.poolA.QueryRow(`
		SELECT p.payment_status, p.init_state, ps.settlement_status
		FROM payments p JOIN payment_settlements ps ON ps.payment_id = p.id
		WHERE p.payment_reference = $1
	`, psReject.lastRef).Scan(&payStatus, &initState, &settleStatus); err != nil {
		t.Fatalf("query rejected row: %v", err)
	}
	if payStatus != models.PaymentStatusFailed || initState != models.PaymentInitFailed || settleStatus != "failed" {
		t.Fatalf("confirmed rejection state = (%q, %q, %q), want (failed, init_failed, failed)", payStatus, initState, settleStatus)
	}

	// 2. Ambiguous timeout marks abandoned / init_uncertain; verify failure fails closed; verify unpaid recovers safely.
	psTimeout := &lifecyclePaystackStub{
		initErr: errors.New("context deadline exceeded"),
		verifyStatuses: map[string]struct {
			status string
			amount int64
			err    error
		}{},
	}
	hTimeout := &PaymentHandler{DB: fx.poolB, PaystackService: psTimeout, initLocks: newScopeLockSet()}
	recTmo := httptest.NewRecorder()
	hTimeout.InitializePayment(recTmo, makeInitRequest(fx.student1, "tuition", "idem-tmo-1"))
	if recTmo.Code != http.StatusBadGateway {
		t.Fatalf("timeout status = %d, want 502", recTmo.Code)
	}
	uncertainRef := psTimeout.lastRef
	if err := fx.poolA.QueryRow(`
		SELECT p.payment_status, p.init_state, ps.settlement_status
		FROM payments p JOIN payment_settlements ps ON ps.payment_id = p.id
		WHERE p.payment_reference = $1
	`, uncertainRef).Scan(&payStatus, &initState, &settleStatus); err != nil {
		t.Fatalf("query uncertain row: %v", err)
	}
	if payStatus != models.PaymentStatusAbandoned || initState != models.PaymentInitUncertain || settleStatus != "pending" {
		t.Fatalf("timeout state = (%q, %q, %q), want (abandoned, init_uncertain, pending)", payStatus, initState, settleStatus)
	}

	// While Paystack verify also fails, retry MUST fail closed without retiring uncertainRef.
	psTimeout.verifyStatuses[uncertainRef] = struct {
		status string
		amount int64
		err    error
	}{err: errors.New("verify gateway timeout")}
	recVerifyFail := httptest.NewRecorder()
	hTimeout.InitializePayment(recVerifyFail, makeInitRequest(fx.student1, "tuition", "idem-tmo-2"))
	if recVerifyFail.Code != http.StatusBadGateway {
		t.Fatalf("retry when verify fails = %d, want 502", recVerifyFail.Code)
	}
	if err := fx.poolA.QueryRow(`SELECT init_state FROM payments WHERE payment_reference = $1`, uncertainRef).Scan(&initState); err != nil || initState != models.PaymentInitUncertain {
		t.Fatalf("uncertain row mutated without verification: init_state=%q err=%v", initState, err)
	}

	// Under Migration 040, Paystack ReferenceNotFound MUST NOT be treated as proof that
	// an uncertain checkout URL is void; it moves to manual_review_required and blocks scope (409).
	psTimeout.verifyStatuses[uncertainRef] = struct {
		status string
		amount int64
		err    error
	}{err: &services.PaystackVerifyError{ReferenceNotFound: true, StatusCode: http.StatusNotFound, Err: errors.New("not found")}}
	psTimeout.initErr = nil
	recManualReview := httptest.NewRecorder()
	hTimeout.InitializePayment(recManualReview, makeInitRequest(fx.student1, "tuition", "idem-tmo-1"))
	if recManualReview.Code != http.StatusConflict {
		t.Fatalf("ReferenceNotFound uncertain recovery status = %d, want 409 Conflict: %s", recManualReview.Code, recManualReview.Body.String())
	}
	if err := fx.poolA.QueryRow(`SELECT payment_status, init_state FROM payments WHERE payment_reference = $1`, uncertainRef).Scan(&payStatus, &initState); err != nil {
		t.Fatalf("query manual review row: %v", err)
	}
	if payStatus != models.PaymentStatusAbandoned || initState != models.PaymentInitManualReview {
		t.Fatalf("ReferenceNotFound state = (%q, %q), want (abandoned, manual_review_required)", payStatus, initState)
	}

	// Only an authoritative terminal Paystack failure ("failed"/"reversed") unlocks the scope.
	psTimeout.verifyStatuses[uncertainRef] = struct {
		status string
		amount int64
		err    error
	}{status: "failed", amount: 5200000}
	recRecover := httptest.NewRecorder()
	hTimeout.InitializePayment(recRecover, makeInitRequest(fx.student1, "tuition", "idem-tmo-3"))
	if recRecover.Code != http.StatusOK {
		t.Fatalf("recovery after verified failed uncertain ref = %d, want 200: %s", recRecover.Code, recRecover.Body.String())
	}

	// 3. Simulated application crash after Paystack succeeded before checkout URL persisted (Student 2).
	// Seed Student 2 with an expired 'initializing' row where authorization_url IS NULL, matching a crash right before TX2.
	var crashedID int64
	crashedRef := "RCCU-CRASH-EXPIRED-1"
	if err := fx.poolA.QueryRow(`
		INSERT INTO payments (
			student_id, student_reg_number, student_class, student_name, paid_by,
			amount_paid, date_paid, payment_succeed, payment_method, payment_reference,
			payment_status, approval_status, fee_type, academic_session_id, term_id, gateway,
			principal_kobo, total_charges_kobo, gross_amount_kobo, currency, config_version, settlement_mode,
			init_state, init_lease_expires_at, idempotency_key
		) VALUES (
			$1, 'RC-LIFE-2', 'Class', 'Bisi Ade', 'Bisi Ade',
			52000.00, NOW(), FALSE, 'paystack', $2,
			'pending', 'pending', 'tuition', $3, $4, 'paystack',
			5000000, 200000, 5200000, 'NGN', 'pg-life-v1', 'split',
			'initializing', NOW() - interval '10 seconds', 'idem-crash-s2'
		) RETURNING id
	`, fx.student2, crashedRef, fx.sessionID, fx.termID).Scan(&crashedID); err != nil {
		t.Fatalf("seed crashed initializing row: %v", err)
	}
	if _, err := fx.poolA.Exec(`
		INSERT INTO payment_settlements (
			payment_id, payment_reference, provider, split_enabled,
			main_account_share_kobo, subaccount_share_kobo, subaccount_code, fee_bearer,
			estimated_gateway_fee_kobo, settlement_status
		) VALUES ($1, $2, 'paystack', true, 5000000, 200000, 'ACCT_PG_LIFE_001', 'subaccount', 88000, 'pending')
	`, crashedID, crashedRef); err != nil {
		t.Fatalf("seed crashed settlement row: %v", err)
	}

	// First check: if Paystack reports 'abandoned' on a row with missing URL, 040 preserves it as manual_review_required (409).
	psCrashRecover := &lifecyclePaystackStub{
		verifyStatuses: map[string]struct {
			status string
			amount int64
			err    error
		}{
			crashedRef: {status: "abandoned", amount: 5200000},
		},
	}
	hCrash := &PaymentHandler{DB: fx.poolB, PaystackService: psCrashRecover, initLocks: newScopeLockSet()}
	recCrashBlocked := httptest.NewRecorder()
	hCrash.InitializePayment(recCrashBlocked, makeInitRequest(fx.student2, "tuition", "idem-crash-s2"))
	if recCrashBlocked.Code != http.StatusConflict {
		t.Fatalf("expired lease abandoned-without-URL status = %d, want 409: %s", recCrashBlocked.Code, recCrashBlocked.Body.String())
	}
	if err := fx.poolA.QueryRow(`SELECT payment_status, init_state FROM payments WHERE id = $1`, crashedID).Scan(&payStatus, &initState); err != nil {
		t.Fatalf("query manual review crashed row: %v", err)
	}
	if payStatus != models.PaymentStatusAbandoned || initState != models.PaymentInitManualReview {
		t.Fatalf("crashed abandoned row state = (%q, %q), want (abandoned, manual_review_required)", payStatus, initState)
	}

	// Once Paystack confirms terminal 'failed', recovery clears scope and creates a new attempt.
	psCrashRecover.verifyStatuses[crashedRef] = struct {
		status string
		amount int64
		err    error
	}{status: "failed", amount: 5200000}
	recCrash := httptest.NewRecorder()
	hCrash.InitializePayment(recCrash, makeInitRequest(fx.student2, "tuition", "idem-crash-s2-retry"))
	if recCrash.Code != http.StatusOK {
		t.Fatalf("expired lease failed recovery status = %d, want 200: %s", recCrash.Code, recCrash.Body.String())
	}
	if err := fx.poolA.QueryRow(`SELECT payment_status, init_state FROM payments WHERE id = $1`, crashedID).Scan(&payStatus, &initState); err != nil {
		t.Fatalf("query recovered row: %v", err)
	}
	if payStatus != models.PaymentStatusFailed || initState != models.PaymentInitFailed {
		t.Fatalf("recovered row state = (%q, %q), want (failed, init_failed)", payStatus, initState)
	}

	// Second check: expire the newly created row to 'initializing' (null auth URL) and confirm that when Paystack says 'success', NO new checkout is created!
	recoveredRef := psCrashRecover.lastRef
	if _, err := fx.poolA.Exec(`
		UPDATE payments
		SET init_state = 'initializing',
		    authorization_url = NULL,
		    access_code = NULL,
		    init_lease_expires_at = NOW() - interval '10 seconds'
		WHERE payment_reference = $1
	`, recoveredRef); err != nil {
		t.Fatalf("re-expire row for paid-recovery check: %v", err)
	}
	psCrashRecover.verifyStatuses[recoveredRef] = struct {
		status string
		amount int64
		err    error
	}{status: "success", amount: 5200000}
	initCallsBefore := psCrashRecover.initCalls
	recPaidStop := httptest.NewRecorder()
	hCrash.InitializePayment(recPaidStop, makeInitRequest(fx.student2, "tuition", "idem-crash-s2-new"))
	if recPaidStop.Code != http.StatusConflict {
		t.Fatalf("paid expired-lease check status = %d, want 409 Conflict: %s", recPaidStop.Code, recPaidStop.Body.String())
	}
	if psCrashRecover.initCalls != initCallsBefore {
		t.Fatalf("Paystack initCalls increased from %d to %d even though old reference succeeded", initCallsBefore, psCrashRecover.initCalls)
	}
	if err := fx.poolA.QueryRow(`
		SELECT p.payment_status, p.approval_status, ps.settlement_status
		FROM payments p JOIN payment_settlements ps ON ps.payment_id = p.id
		WHERE p.payment_reference = $1
	`, recoveredRef).Scan(&payStatus, &initState, &settleStatus); err != nil {
		t.Fatalf("query reconciled paid row: %v", err)
	}
	if payStatus != models.PaymentStatusSuccess || initState != models.PaymentApprovalPending || settleStatus != "settled" {
		t.Fatalf("reconciled paid state = (%q, %q, %q), want (success, pending, settled)", payStatus, initState, settleStatus)
	}
}

func TestInitializePayment_StaleResponseCannotOverwriteNewer_PostgreSQL(t *testing.T) {
	fx := setupLifecyclePGFixture(t)

	ps := &lifecyclePaystackStub{
		blockEmail:  "ada-life@example.com",
		initStarted: make(chan struct{}),
		initRelease: make(chan struct{}),
		authURL:     "https://checkout.paystack.com/stale-A",
		accCode:     "acc_stale_A",
	}
	hA := &PaymentHandler{DB: fx.poolA, PaystackService: ps, initLocks: newScopeLockSet()}

	recA := httptest.NewRecorder()
	doneA := make(chan struct{})
	go func() {
		defer close(doneA)
		hA.InitializePayment(recA, makeInitRequest(fx.student1, "tuition", "idem-stale-A"))
	}()

	select {
	case <-ps.initStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for Instance A")
	}

	ps.mu.Lock()
	refA := ps.lastRef
	ps.mu.Unlock()

	// Simulate Instance A stalling past its lease while Instance B recovers and creates row B.
	if _, err := fx.poolA.Exec(`
		UPDATE payments SET init_lease_expires_at = NOW() - interval '5 seconds' WHERE payment_reference = $1
	`, refA); err != nil {
		close(ps.initRelease)
		<-doneA
		t.Fatalf("expire Instance A lease: %v", err)
	}

	psB := &lifecyclePaystackStub{
		authURL: "https://checkout.paystack.com/newer-B",
		accCode: "acc_newer_B",
		verifyStatuses: map[string]struct {
			status string
			amount int64
			err    error
		}{
			refA: {status: "failed", amount: 5200000},
		},
	}
	hB := &PaymentHandler{DB: fx.poolB, PaystackService: psB, initLocks: newScopeLockSet()}
	recB := httptest.NewRecorder()
	hB.InitializePayment(recB, makeInitRequest(fx.student1, "tuition", "idem-newer-B"))
	if recB.Code != http.StatusOK {
		close(ps.initRelease)
		<-doneA
		t.Fatalf("Instance B recovery status = %d, want 200 OK: %s", recB.Code, recB.Body.String())
	}

	// Instance A wakes up and attempts to persist its stale checkout URL.
	close(ps.initRelease)
	<-doneA
	if recA.Code != http.StatusConflict {
		t.Fatalf("stale Instance A completion status = %d, want 409 Conflict: %s", recA.Code, recA.Body.String())
	}

	// Verify row A stays init_failed with NULL URL while row B stays ready with newer-B.
	var stateA, urlA sql.NullString
	if err := fx.poolA.QueryRow(`SELECT init_state, authorization_url FROM payments WHERE payment_reference = $1`, refA).Scan(&stateA, &urlA); err != nil {
		t.Fatalf("query row A: %v", err)
	}
	if stateA.String != models.PaymentInitFailed || urlA.Valid {
		t.Fatalf("row A overwritten: init_state=%v authorization_url=%v", stateA, urlA)
	}

	var stateB, urlB string
	if err := fx.poolA.QueryRow(`SELECT init_state, authorization_url FROM payments WHERE payment_reference = $1`, psB.lastRef).Scan(&stateB, &urlB); err != nil {
		t.Fatalf("query row B: %v", err)
	}
	if stateB != models.PaymentInitReady || urlB != "https://checkout.paystack.com/newer-B" {
		t.Fatalf("row B corrupted: init_state=%q url=%q", stateB, urlB)
	}
}

func TestPaymentWebhook_LateAndDuplicateSupersededReconciliation_PostgreSQL(t *testing.T) {
	fx := setupLifecyclePGFixture(t)

	// Create a superseded attempt (payment_status='abandoned', settlement_status='failed')
	// plus an active newer attempt, then deliver a valid late webhook for the superseded reference.
	var supersededID int64
	supRef := "RCCU-SUPERSEDED-LATE-1"
	if err := fx.poolA.QueryRow(`
		INSERT INTO payments (
			student_id, student_reg_number, student_class, student_name, paid_by,
			amount_paid, date_paid, payment_succeed, payment_method, payment_reference,
			payment_status, approval_status, fee_type, academic_session_id, term_id, gateway,
			principal_kobo, total_charges_kobo, gross_amount_kobo, currency, config_version, settlement_mode,
			init_state
		) VALUES (
			$1, 'RC-LIFE-1', 'Class', 'Ada Okoro', 'Ada Okoro',
			52000.00, NOW(), FALSE, 'paystack', $2,
			'abandoned', 'pending', 'tuition', $3, $4, 'paystack',
			5000000, 200000, 5200000, 'NGN', 'pg-life-v1', 'split',
			'superseded'
		) RETURNING id
	`, fx.student1, supRef, fx.sessionID, fx.termID).Scan(&supersededID); err != nil {
		t.Fatalf("seed superseded payment: %v", err)
	}
	if _, err := fx.poolA.Exec(`
		INSERT INTO payment_settlements (
			payment_id, payment_reference, provider, split_enabled,
			main_account_share_kobo, subaccount_share_kobo, subaccount_code, fee_bearer,
			estimated_gateway_fee_kobo, settlement_status
		) VALUES ($1, $2, 'paystack', true, 5000000, 200000, 'ACCT_PG_LIFE_001', 'subaccount', 88000, 'failed')
	`, supersededID, supRef); err != nil {
		t.Fatalf("seed superseded settlement: %v", err)
	}

	ps := &lifecyclePaystackStub{
		verifyStatuses: map[string]struct {
			status string
			amount int64
			err    error
		}{
			supRef: {status: "success", amount: 5200000},
		},
	}
	h := &PaymentHandler{DB: fx.poolA, PaystackService: ps, initLocks: newScopeLockSet()}

	sendWebhook := func() *httptest.ResponseRecorder {
		body := []byte(fmt.Sprintf(`{"event":"charge.success","data":{"reference":%q}}`, supRef))
		mac := hmac.New(sha512.New, []byte("sk_test_lifecycle_pg"))
		mac.Write(body)
		sig := hex.EncodeToString(mac.Sum(nil))
		req := httptest.NewRequest(http.MethodPost, "/api/webhooks/paystack", strings.NewReader(string(body)))
		req.Header.Set("x-paystack-signature", sig)
		rec := httptest.NewRecorder()
		h.PaystackWebhook(rec, req)
		return rec
	}

	rec1 := sendWebhook()
	if rec1.Code != http.StatusOK {
		t.Fatalf("late webhook status = %d, want 200 OK: %s", rec1.Code, rec1.Body.String())
	}

	var payStatus, approvalStatus, initState, settleStatus string
	var actualSub int64
	if err := fx.poolA.QueryRow(`
		SELECT p.payment_status, p.approval_status, p.init_state, ps.settlement_status, ps.actual_sub_settled_kobo
		FROM payments p JOIN payment_settlements ps ON ps.payment_id = p.id
		WHERE p.id = $1
	`, supersededID).Scan(&payStatus, &approvalStatus, &initState, &settleStatus, &actualSub); err != nil {
		t.Fatalf("query reconciled superseded row: %v", err)
	}
	if payStatus != models.PaymentStatusSuccess || approvalStatus != models.PaymentApprovalPending || initState != models.PaymentInitSuperseded || settleStatus != "settled" || actualSub != 115000 {
		t.Fatalf("unexpected late webhook result: (%q, %q, %q, %q, sub=%d)", payStatus, approvalStatus, initState, settleStatus, actualSub)
	}

	// Duplicate webhook + concurrent reconcilePayment must remain idempotent and never call VerifyTransaction twice once already settled.
	verifyCallsAfterFirst := ps.verifyCalls
	rec2 := sendWebhook()
	if rec2.Code != http.StatusOK {
		t.Fatalf("duplicate webhook status = %d, want 200 OK", rec2.Code)
	}
	if ps.verifyCalls != verifyCallsAfterFirst {
		t.Fatalf("duplicate webhook called VerifyTransaction again (%d -> %d)", verifyCallsAfterFirst, ps.verifyCalls)
	}

	// Also exercise concurrent reconcilePayment calls racing directly on another non-terminal abandoned row.
	var raceID int64
	raceRef := "RCCU-RACE-CONC-2"
	if err := fx.poolA.QueryRow(`
		INSERT INTO payments (
			student_id, student_reg_number, student_class, student_name, paid_by,
			amount_paid, date_paid, payment_succeed, payment_method, payment_reference,
			payment_status, approval_status, fee_type, academic_session_id, term_id, gateway,
			principal_kobo, total_charges_kobo, gross_amount_kobo, currency, config_version, settlement_mode,
			init_state
		) VALUES (
			$1, 'RC-LIFE-2', 'Class', 'Bisi Ade', 'Bisi Ade',
			52000.00, NOW(), FALSE, 'paystack', $2,
			'abandoned', 'pending', 'tuition', $3, $4, 'paystack',
			5000000, 200000, 5200000, 'NGN', 'pg-life-v1', 'split',
			'init_uncertain'
		) RETURNING id
	`, fx.student2, raceRef, fx.sessionID, fx.termID).Scan(&raceID); err != nil {
		t.Fatalf("seed race row: %v", err)
	}
	if _, err := fx.poolA.Exec(`
		INSERT INTO payment_settlements (
			payment_id, payment_reference, provider, split_enabled,
			main_account_share_kobo, subaccount_share_kobo, subaccount_code, fee_bearer,
			estimated_gateway_fee_kobo, settlement_status
		) VALUES ($1, $2, 'paystack', true, 5000000, 200000, 'ACCT_PG_LIFE_001', 'subaccount', 88000, 'pending')
	`, raceID, raceRef); err != nil {
		t.Fatalf("seed race settlement: %v", err)
	}
	ps.verifyStatuses[raceRef] = struct {
		status string
		amount int64
		err    error
	}{status: "success", amount: 5200000}

	var okCount atomic.Int32
	var wg sync.WaitGroup
	for _, pool := range []*sql.DB{fx.poolA, fx.poolB} {
		wg.Add(1)
		go func(db *sql.DB) {
			defer wg.Done()
			st, recErr := (&PaymentHandler{DB: db, PaystackService: ps}).reconcilePayment(context.Background(), models.Payment{
				ID:               int(raceID),
				AmountPaid:       52000,
				PaymentReference: raceRef,
				PaymentStatus:    models.PaymentStatusAbandoned,
			})
			if recErr == nil && st == models.PaymentStatusSuccess {
				okCount.Add(1)
			}
		}(pool)
	}
	wg.Wait()
	if okCount.Load() != 2 {
		t.Fatalf("concurrent reconcile okCount = %d, want 2", okCount.Load())
	}
}

func TestInitializePayment_VerifyLeaseTimeoutFencedByToken_PostgreSQL(t *testing.T) {
	fx := setupLifecyclePGFixture(t)

	// Seed a 'ready' row that needs verification when retried with a different idempotency key.
	var rowID int
	ref := "RCCU-FENCE-VERIFY-1"
	if err := fx.poolA.QueryRow(`
		INSERT INTO payments (
			student_id, student_reg_number, student_class, student_name, paid_by,
			amount_paid, date_paid, payment_succeed, payment_method, payment_reference,
			payment_status, approval_status, fee_type, academic_session_id, term_id, gateway,
			principal_kobo, total_charges_kobo, gross_amount_kobo, currency, config_version, settlement_mode,
			init_state, authorization_url, access_code, idempotency_key
		) VALUES (
			$1, 'RC-LIFE-1', 'Class', 'Ada Okoro', 'Ada Okoro',
			52000.00, NOW(), FALSE, 'paystack', $2,
			'pending', 'pending', 'tuition', $3, $4, 'paystack',
			5000000, 200000, 5200000, 'NGN', 'pg-life-v1', 'split',
			'ready', 'https://checkout.paystack.com/fence-1', 'acc-fence-1', 'idem-fence-orig'
		) RETURNING id
	`, fx.student1, ref, fx.sessionID, fx.termID).Scan(&rowID); err != nil {
		t.Fatalf("seed ready row: %v", err)
	}

	// Worker B claims verification token T1 via prepareInitOrVerifyClaim.
	hB := &PaymentHandler{DB: fx.poolB, PaystackService: &lifecyclePaystackStub{}, initLocks: newScopeLockSet()}
	pB := paymentInitParams{
		studentDBID:        fx.student1,
		sessionID:          fx.sessionID,
		termID:             fx.termID,
		feeType:            "tuition",
		scopeKey:           fmt.Sprintf("pay_init:%d:%d:%d:tuition", fx.student1, fx.sessionID, fx.termID),
		idempotencyKey:     "idem-fence-worker-b",
		migration038Active: true,
		migration040Active: true,
	}
	recB := httptest.NewRecorder()
	_, targetB, _, _, _, handledB := hB.prepareInitOrVerifyClaim(context.Background(), recB, pB)
	if handledB || targetB == nil || targetB.leaseToken == "" {
		t.Fatalf("worker B failed to claim verify token: handled=%v target=%v code=%d body=%s", handledB, targetB, recB.Code, recB.Body.String())
	}
	tokenB := targetB.leaseToken

	// Expire Worker B's verify lease (simulating >35s stall), then Worker C claims token T2.
	if _, err := fx.poolA.Exec(`UPDATE payments SET init_lease_expires_at = NOW() - interval '2 seconds' WHERE id = $1`, rowID); err != nil {
		t.Fatalf("expire worker B claim: %v", err)
	}
	hC := &PaymentHandler{DB: fx.poolA, PaystackService: &lifecyclePaystackStub{}, initLocks: newScopeLockSet()}
	pC := pB
	pC.idempotencyKey = "idem-fence-worker-c"
	recC := httptest.NewRecorder()
	_, targetC, _, _, _, handledC := hC.prepareInitOrVerifyClaim(context.Background(), recC, pC)
	if handledC || targetC == nil || targetC.leaseToken == "" || targetC.leaseToken == tokenB {
		t.Fatalf("worker C failed to claim distinct verify token: handled=%v target=%v", handledC, targetC)
	}
	tokenC := targetC.leaseToken

	// Worker B wakes up and calls releaseVerifyClaim with stale token T1; Worker C's T2 lease MUST remain untouched.
	hB.releaseVerifyClaim(context.Background(), *targetB)

	var currentToken sql.NullString
	var leaseActive bool
	if err := fx.poolA.QueryRow(`
		SELECT init_lease_token, (init_lease_expires_at IS NOT NULL AND init_lease_expires_at > NOW())
		FROM payments WHERE id = $1
	`, rowID).Scan(&currentToken, &leaseActive); err != nil {
		t.Fatalf("inspect lease after stale release: %v", err)
	}
	if !currentToken.Valid || currentToken.String != tokenC || !leaseActive {
		t.Fatalf("stale release clobbered Worker C lease: token=%v (want %s), active=%v", currentToken, tokenC, leaseActive)
	}
}

func TestInitializePayment_PartialPaymentRecalculationInTX1_PostgreSQL(t *testing.T) {
	fx := setupLifecyclePGFixture(t)

	// Seed an approved partial Category A payment of ₦20,000 principal (2,000,000 kobo) out of ₦50,000 fee.
	if _, err := fx.poolA.Exec(`
		INSERT INTO payments (
			student_id, student_reg_number, student_class, student_name, paid_by,
			amount_paid, date_paid, payment_succeed, payment_method, payment_reference,
			payment_status, approval_status, fee_type, academic_session_id, term_id, gateway,
			principal_kobo, total_charges_kobo, gross_amount_kobo, allocated_principal_kobo,
			principal_allocation_status, currency, config_version, settlement_mode
		) VALUES (
			$1, 'RC-LIFE-1', 'Class', 'Ada Okoro', 'Ada Okoro',
			22000.00, NOW(), TRUE, 'paystack', 'RCCU-PART-20K',
			'success', 'approved', 'Tuition', $2, $3, 'paystack',
			2000000, 200000, 2200000, 2000000,
			'allocated_verified', 'NGN', 'pg-life-v1', 'split'
		)
	`, fx.student1, fx.sessionID, fx.termID); err != nil {
		t.Fatalf("seed partial approved payment: %v", err)
	}

	ps := &lifecyclePaystackStub{}
	h := &PaymentHandler{DB: fx.poolA, PaystackService: ps, initLocks: newScopeLockSet()}

	// Request initialization using lowercase/spaced fee_type (" tuition "); TX1 must canonicalize to "tuition"
	// and recalculate principal = ₦30,000 (3,000,000 kobo) + ₦2,000 fee = ₦32,000 (3,200,000 kobo).
	rec := httptest.NewRecorder()
	h.InitializePayment(rec, makeInitRequest(fx.student1, " tuition ", "idem-part-recalc"))
	if rec.Code != http.StatusOK {
		t.Fatalf("partial init status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		PrincipalKobo int64 `json:"principal_kobo"`
		AmountKobo    int64 `json:"amount_kobo"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.PrincipalKobo != 3000000 || resp.AmountKobo != 3200000 {
		t.Fatalf("recalculated (principal=%d, gross=%d), want (3000000, 3200000)", resp.PrincipalKobo, resp.AmountKobo)
	}
}

func TestInitializePayment_ManualReviewAgeDoesNotReleaseScope_PostgreSQL(t *testing.T) {
	fx := setupLifecyclePGFixture(t)

	// Seed an aged (>72h old) manual_review_required row.
	ref := "RCCU-AGED-MR-1"
	if _, err := fx.poolA.Exec(`
		INSERT INTO payments (
			student_id, student_reg_number, student_class, student_name, paid_by,
			amount_paid, date_paid, payment_succeed, payment_method, payment_reference,
			payment_status, approval_status, fee_type, academic_session_id, term_id, gateway,
			principal_kobo, total_charges_kobo, gross_amount_kobo, currency, config_version, settlement_mode,
			init_state, manual_review_reason
		) VALUES (
			$1, 'RC-LIFE-1', 'Class', 'Ada Okoro', 'Ada Okoro',
			52000.00, NOW() - interval '72 hours', FALSE, 'paystack', $2,
			'abandoned', 'pending', 'tuition', $3, $4, 'paystack',
			5000000, 200000, 5200000, 'NGN', 'pg-life-v1', 'split',
			'manual_review_required', 'abandoned_checkout_unvoidable'
		)
	`, fx.student1, ref, fx.sessionID, fx.termID); err != nil {
		t.Fatalf("seed aged manual_review_required row: %v", err)
	}

	ps := &lifecyclePaystackStub{
		verifyStatuses: map[string]struct {
			status string
			amount int64
			err    error
		}{
			ref: {status: "abandoned", amount: 5200000},
		},
	}
	h := &PaymentHandler{DB: fx.poolA, PaystackService: ps, initLocks: newScopeLockSet()}

	// Re-verifying as "abandoned" or 404 MUST keep scope blocked (409) and never issue a replacement.
	recAb := httptest.NewRecorder()
	h.InitializePayment(recAb, makeInitRequest(fx.student1, "tuition", "idem-mr-ab"))
	if recAb.Code != http.StatusConflict || ps.initCalls != 0 {
		t.Fatalf("aged manual_review_required on abandoned: code=%d initCalls=%d (want 409, 0)", recAb.Code, ps.initCalls)
	}

	ps.verifyStatuses[ref] = struct {
		status string
		amount int64
		err    error
	}{err: &services.PaystackVerifyError{ReferenceNotFound: true, StatusCode: 404, Err: errors.New("not found")}}
	recNF := httptest.NewRecorder()
	h.InitializePayment(recNF, makeInitRequest(fx.student1, "tuition", "idem-mr-nf"))
	if recNF.Code != http.StatusConflict || ps.initCalls != 0 {
		t.Fatalf("aged manual_review_required on 404: code=%d initCalls=%d (want 409, 0)", recNF.Code, ps.initCalls)
	}

	// Only authoritative Paystack terminal "failed" unlocks scope.
	ps.verifyStatuses[ref] = struct {
		status string
		amount int64
		err    error
	}{status: "failed", amount: 5200000}
	recOK := httptest.NewRecorder()
	h.InitializePayment(recOK, makeInitRequest(fx.student1, "tuition", "idem-mr-ok"))
	if recOK.Code != http.StatusOK || ps.initCalls != 1 {
		t.Fatalf("unlock after Paystack failed: code=%d initCalls=%d body=%s", recOK.Code, ps.initCalls, recOK.Body.String())
	}
}

func TestInitializePayment_IdempotencyKeyConfigMismatchDoesNotDestroyReady_PostgreSQL(t *testing.T) {
	fx := setupLifecyclePGFixture(t)

	ps := &lifecyclePaystackStub{authURL: "https://checkout.paystack.com/cfg-v1", accCode: "acc_v1"}
	h := &PaymentHandler{DB: fx.poolA, PaystackService: ps, initLocks: newScopeLockSet()}

	rec1 := httptest.NewRecorder()
	h.InitializePayment(rec1, makeInitRequest(fx.student1, "tuition", "idem-cfg-1"))
	if rec1.Code != http.StatusOK {
		t.Fatalf("initial v1 init = %d, want 200: %s", rec1.Code, rec1.Body.String())
	}
	refV1 := ps.lastRef

	// Change config version while reusing the exact same Idempotency-Key.
	config.ActivePaymentConfig.Version = "pg-life-v2"
	rec2 := httptest.NewRecorder()
	h.InitializePayment(rec2, makeInitRequest(fx.student1, "tuition", "idem-cfg-1"))
	if rec2.Code != http.StatusConflict {
		t.Fatalf("config mismatch same-key retry = %d, want 409: %s", rec2.Code, rec2.Body.String())
	}

	// Existing 'ready' checkout must remain intact!
	var initState, payStatus, authURL string
	if err := fx.poolA.QueryRow(`
		SELECT init_state, payment_status, authorization_url
		FROM payments WHERE payment_reference = $1
	`, refV1).Scan(&initState, &payStatus, &authURL); err != nil {
		t.Fatalf("query v1 row: %v", err)
	}
	if initState != models.PaymentInitReady || payStatus != models.PaymentStatusPending || authURL != "https://checkout.paystack.com/cfg-v1" {
		t.Fatalf("ready checkout corrupted on config mismatch: (%q, %q, %q)", initState, payStatus, authURL)
	}
}

func TestUpdatePaymentStatus040_ExcessRefusalRefundCasesAndOverturns_PostgreSQL(t *testing.T) {
	fx := setupLifecyclePGFixture(t)
	_ = sealTestMail(t)

	h := &PaymentHandler{DB: fx.poolA, initLocks: newScopeLockSet()}

	// 1. Seed a Category A partial payment (₦30,000 principal + ₦2,000 charges) and a second full-fee payment (₦50,000 + ₦2,000).
	var partID, fullID int64
	if err := fx.poolA.QueryRow(`
		INSERT INTO payments (
			student_id, student_reg_number, student_class, student_name, paid_by,
			amount_paid, date_paid, payment_succeed, payment_method, payment_reference,
			payment_status, approval_status, fee_type, academic_session_id, term_id, gateway,
			principal_kobo, total_charges_kobo, gross_amount_kobo, allocated_principal_kobo,
			principal_allocation_status, currency, config_version, settlement_mode
		) VALUES (
			$1, 'RC-LIFE-1', 'Class', 'Ada Okoro', 'Ada Okoro',
			32000.00, NOW(), TRUE, 'paystack', 'RCCU-D-PART-1',
			'success', 'pending', 'tuition', $2, $3, 'paystack',
			3000000, 200000, 3200000, 0,
			'verified_awaiting_approval', 'NGN', 'pg-life-v1', 'split'
		) RETURNING id
	`, fx.student1, fx.sessionID, fx.termID).Scan(&partID); err != nil {
		t.Fatalf("seed partial payment: %v", err)
	}
	if err := fx.poolA.QueryRow(`
		INSERT INTO payments (
			student_id, student_reg_number, student_class, student_name, paid_by,
			amount_paid, date_paid, payment_succeed, payment_method, payment_reference,
			payment_status, approval_status, fee_type, academic_session_id, term_id, gateway,
			principal_kobo, total_charges_kobo, gross_amount_kobo, allocated_principal_kobo,
			principal_allocation_status, currency, config_version, settlement_mode
		) VALUES (
			$1, 'RC-LIFE-1', 'Class', 'Ada Okoro', 'Ada Okoro',
			52000.00, NOW(), TRUE, 'paystack', 'RCCU-D-FULL-2',
			'success', 'pending', 'tuition', $2, $3, 'paystack',
			5000000, 200000, 5200000, 0,
			'verified_awaiting_approval', 'NGN', 'pg-life-v1', 'split'
		) RETURNING id
	`, fx.student1, fx.sessionID, fx.termID).Scan(&fullID); err != nil {
		t.Fatalf("seed full payment: %v", err)
	}

	// Approve the ₦30,000 partial payment -> succeeds, allocated_principal_kobo = 3000000.
	recPart := httptest.NewRecorder()
	h.UpdatePaymentStatus(recPart, approvalRequest(t, strconv.FormatInt(partID, 10), "admin", "admin", `{"approval_status":"approved"}`))
	if recPart.Code != http.StatusOK {
		t.Fatalf("approve partial = %d, want 200: %s", recPart.Code, recPart.Body.String())
	}

	// Idempotent replay of approved partial payment returns 200 OK without duplicating events.
	recReplay := httptest.NewRecorder()
	h.UpdatePaymentStatus(recReplay, approvalRequest(t, strconv.FormatInt(partID, 10), "admin", "admin", `{"approval_status":"approved"}`))
	if recReplay.Code != http.StatusOK {
		t.Fatalf("replay approved partial = %d, want 200: %s", recReplay.Code, recReplay.Body.String())
	}
	var eventCount int
	if err := fx.poolA.QueryRow(`SELECT COUNT(*) FROM payment_approval_events WHERE payment_id = $1`, partID).Scan(&eventCount); err != nil || eventCount != 1 {
		t.Fatalf("approval event count after replay = %d (err=%v), want 1", eventCount, err)
	}

	// Attempting to approve the ₦50,000 payment (remaining capacity = ₦20,000) MUST fail 409,
	// leave allocated_principal_kobo = 0 (no partial allocation), set excess_amount_kobo = 3000000,
	// and atomically create an excess_overpayment refund case in excess_identified.
	recExcess := httptest.NewRecorder()
	h.UpdatePaymentStatus(recExcess, approvalRequest(t, strconv.FormatInt(fullID, 10), "admin", "admin", `{"approval_status":"approved"}`))
	if recExcess.Code != http.StatusConflict {
		t.Fatalf("excess approval = %d, want 409: %s", recExcess.Code, recExcess.Body.String())
	}
	var allocKobo, excessKobo int64
	var appStatus, allocStatus string
	if err := fx.poolA.QueryRow(`
		SELECT allocated_principal_kobo, excess_amount_kobo, approval_status, principal_allocation_status
		FROM payments WHERE id = $1
	`, fullID).Scan(&allocKobo, &excessKobo, &appStatus, &allocStatus); err != nil {
		t.Fatalf("query refused excess payment: %v", err)
	}
	if allocKobo != 0 || excessKobo != 3000000 || appStatus != "pending" || allocStatus != models.PrincipalAllocVerifiedAwaitingApproval {
		t.Fatalf("excess payment mutated unexpectedly: alloc=%d excess=%d app=%q allocStatus=%q", allocKobo, excessKobo, appStatus, allocStatus)
	}

	var rcID int64
	var rcType, rcStatus, splitClass string
	var rcAmt, rcPrin, rcChg int64
	if err := fx.poolA.QueryRow(`
		SELECT id, case_type, status, split_classification, refund_amount_kobo, principal_refund_kobo, charges_refund_kobo
		FROM payment_refund_cases WHERE payment_id = $1
	`, fullID).Scan(&rcID, &rcType, &rcStatus, &splitClass, &rcAmt, &rcPrin, &rcChg); err != nil {
		t.Fatalf("query refund case for excess payment: %v", err)
	}
	if rcType != "excess_overpayment" || rcStatus != "excess_identified" || splitClass != "verified_split" || rcAmt != 5200000 || rcPrin != 5000000 || rcChg != 200000 {
		t.Fatalf("unexpected refund case: type=%q status=%q split=%q amt=%d prin=%d chg=%d", rcType, rcStatus, splitClass, rcAmt, rcPrin, rcChg)
	}

	// Re-trying approval replays the same active refund case idempotently (still 1 case!).
	recExcess2 := httptest.NewRecorder()
	h.UpdatePaymentStatus(recExcess2, approvalRequest(t, strconv.FormatInt(fullID, 10), "admin", "admin", `{"approval_status":"approved"}`))
	if recExcess2.Code != http.StatusConflict {
		t.Fatalf("excess retry = %d, want 409", recExcess2.Code)
	}
	var caseCount int
	if err := fx.poolA.QueryRow(`SELECT COUNT(*) FROM payment_refund_cases WHERE payment_id = $1`, fullID).Scan(&caseCount); err != nil || caseCount != 1 {
		t.Fatalf("refund case count = %d (err=%v), want 1", caseCount, err)
	}

	// 2. Category C legacy payment: blocked from approval (409), and rejecting it creates unclassified_legacy refund case with NULL split!
	var catCID int64
	if err := fx.poolA.QueryRow(`
		INSERT INTO payments (
			student_id, student_reg_number, student_class, student_name, paid_by,
			amount_paid, date_paid, payment_succeed, payment_method, payment_reference,
			payment_status, approval_status, fee_type, academic_session_id, term_id, gateway,
			principal_kobo, total_charges_kobo, gross_amount_kobo, allocated_principal_kobo,
			principal_allocation_status, currency, config_version, manual_review_reason
		) VALUES (
			$1, 'RC-LIFE-2', 'Class', 'Bisi Ade', 'Bisi Ade',
			20000.00, NOW(), TRUE, 'paystack', 'RCCU-D-CATC-1',
			'success', 'pending', 'tuition', $2, $3, 'paystack',
			2000000, 0, 2000000, 0,
			'manual_reconciliation_required', 'NGN', 'legacy', 'legacy_gross_without_principal_breakdown'
		) RETURNING id
	`, fx.student2, fx.sessionID, fx.termID).Scan(&catCID); err != nil {
		t.Fatalf("seed Category C payment: %v", err)
	}
	recCatCApp := httptest.NewRecorder()
	h.UpdatePaymentStatus(recCatCApp, approvalRequest(t, strconv.FormatInt(catCID, 10), "admin", "admin", `{"approval_status":"approved"}`))
	if recCatCApp.Code != http.StatusConflict {
		t.Fatalf("Category C approval = %d, want 409: %s", recCatCApp.Code, recCatCApp.Body.String())
	}

	recCatCRej := httptest.NewRecorder()
	h.UpdatePaymentStatus(recCatCRej, approvalRequest(t, strconv.FormatInt(catCID, 10), "admin", "admin", `{"approval_status":"rejected","reason":"unverified legacy"}`))
	if recCatCRej.Code != http.StatusOK {
		t.Fatalf("Category C rejection = %d, want 200: %s", recCatCRej.Code, recCatCRej.Body.String())
	}
	var cSplit, cStatus, cType string
	var cPrin, cChg, cUnclass sql.NullInt64
	if err := fx.poolA.QueryRow(`
		SELECT case_type, status, split_classification, principal_refund_kobo, charges_refund_kobo, unclassified_refund_kobo
		FROM payment_refund_cases WHERE payment_id = $1
	`, catCID).Scan(&cType, &cStatus, &cSplit, &cPrin, &cChg, &cUnclass); err != nil {
		t.Fatalf("query Category C refund case: %v", err)
	}
	if cType != "rejected_settled_payment" || cStatus != "manual_review_required" || cSplit != "unclassified_legacy" ||
		cPrin.Valid || cChg.Valid || !cUnclass.Valid || cUnclass.Int64 != 2000000 {
		t.Fatalf("Category C refund case fabricated split or wrong amounts: type=%q status=%q split=%q prin=%v chg=%v unclass=%v",
			cType, cStatus, cSplit, cPrin, cChg, cUnclass)
	}

	// 3. Rejected Category A payment on Student 2: rejected -> approved overturn is BLOCKED while refund case is active (409),
	// and permitted once refund case is closed as resolved_no_refund!
	var rejAID int64
	if err := fx.poolA.QueryRow(`
		INSERT INTO payments (
			student_id, student_reg_number, student_class, student_name, paid_by,
			amount_paid, date_paid, payment_succeed, payment_method, payment_reference,
			payment_status, approval_status, fee_type, academic_session_id, term_id, gateway,
			principal_kobo, total_charges_kobo, gross_amount_kobo, allocated_principal_kobo,
			principal_allocation_status, currency, config_version, settlement_mode
		) VALUES (
			$1, 'RC-LIFE-2', 'Class', 'Bisi Ade', 'Bisi Ade',
			52000.00, NOW(), TRUE, 'paystack', 'RCCU-D-REJA-1',
			'success', 'pending', 'tuition', $2, $3, 'paystack',
			5000000, 200000, 5200000, 0,
			'verified_awaiting_approval', 'NGN', 'pg-life-v1', 'split'
		) RETURNING id
	`, fx.student2, fx.sessionID, fx.termID).Scan(&rejAID); err != nil {
		t.Fatalf("seed Category A payment for reject/overturn: %v", err)
	}
	recRejA := httptest.NewRecorder()
	h.UpdatePaymentStatus(recRejA, approvalRequest(t, strconv.FormatInt(rejAID, 10), "admin", "admin", `{"approval_status":"rejected","reason":"check bank"}`))
	if recRejA.Code != http.StatusOK {
		t.Fatalf("reject Category A = %d, want 200: %s", recRejA.Code, recRejA.Body.String())
	}

	// Overturn while manual_review_required refund case is active MUST fail 409!
	recOverturnBlocked := httptest.NewRecorder()
	h.UpdatePaymentStatus(recOverturnBlocked, approvalRequest(t, strconv.FormatInt(rejAID, 10), "admin", "admin", `{"approval_status":"approved","reason":"bank confirmed"}`))
	if recOverturnBlocked.Code != http.StatusConflict {
		t.Fatalf("overturn with active refund case = %d, want 409: %s", recOverturnBlocked.Code, recOverturnBlocked.Body.String())
	}

	// Close the refund case via fn_transition_refund_case to resolved_no_refund, then overturn succeeds cleanly!
	var rejCaseID int64
	if err := fx.poolA.QueryRow(`SELECT id FROM payment_refund_cases WHERE payment_id = $1`, rejAID).Scan(&rejCaseID); err != nil {
		t.Fatalf("lookup rejCaseID: %v", err)
	}
	var applied bool
	if err := fx.poolA.QueryRow(`
		SELECT applied FROM fn_transition_refund_case($1, 'manual_review_required', 'resolved_no_refund', NULL, NULL, NULL, NULL, 'admin', 'admin', 'bank verified no refund needed', '{}'::jsonb)
	`, rejCaseID).Scan(&applied); err != nil || !applied {
		t.Fatalf("close refund case as resolved_no_refund failed: applied=%v err=%v", applied, err)
	}

	recOverturnOK := httptest.NewRecorder()
	h.UpdatePaymentStatus(recOverturnOK, approvalRequest(t, strconv.FormatInt(rejAID, 10), "admin", "admin", `{"approval_status":"approved","reason":"bank confirmed"}`))
	if recOverturnOK.Code != http.StatusOK {
		t.Fatalf("overturn after resolved_no_refund = %d, want 200: %s", recOverturnOK.Code, recOverturnOK.Body.String())
	}
}

func TestUpdatePaymentStatus040_ConcurrentApprovalAndOpenCheckoutNonRetirement_PostgreSQL(t *testing.T) {
	fx := setupLifecyclePGFixture(t)
	_ = sealTestMail(t)

	// Seed 2 pending-approval payments of ₦40,000 each (fee is ₦50,000) and an open 'ready' checkout refOpen.
	var p1, p2, pOpen int64
	for idx, spec := range []struct {
		ref      string
		payStat  string
		appStat  string
		initStat string
		allocSt  string
		amt      float64
		prinKobo int64
		gross    int64
		dst      *int64
	}{
		{"RCCU-CONC-P1", "success", "pending", "ready", "verified_awaiting_approval", 42000, 4000000, 4200000, &p1},
		{"RCCU-CONC-P2", "success", "pending", "ready", "verified_awaiting_approval", 42000, 4000000, 4200000, &p2},
		{"RCCU-CONC-OPEN", "pending", "pending", "ready", "unallocated", 52000, 5000000, 5200000, &pOpen},
	} {
		_ = idx
		if err := fx.poolA.QueryRow(`
			INSERT INTO payments (
				student_id, student_reg_number, student_class, student_name, paid_by,
				amount_paid, date_paid, payment_succeed, payment_method, payment_reference,
				payment_status, approval_status, fee_type, academic_session_id, term_id, gateway,
				principal_kobo, total_charges_kobo, gross_amount_kobo, allocated_principal_kobo,
				principal_allocation_status, init_state, authorization_url, currency, config_version, settlement_mode
			) VALUES (
				$1, 'RC-LIFE-1', 'Class', 'Ada Okoro', 'Ada Okoro',
				$2, NOW(), ($3 = 'success'), 'paystack', $4,
				$3, $5, 'tuition', $6, $7, 'paystack',
				$8, 200000, $9, 0,
				$10, $11, 'https://checkout.paystack.com/open', 'NGN', 'pg-life-v1', 'split'
			) RETURNING id
		`, fx.student1, spec.amt, spec.payStat, spec.ref, spec.appStat, fx.sessionID, fx.termID, spec.prinKobo, spec.gross, spec.allocSt, spec.initStat).Scan(spec.dst); err != nil {
			t.Fatalf("seed concurrent payment %s: %v", spec.ref, err)
		}
	}

	hA := &PaymentHandler{DB: fx.poolA, initLocks: newScopeLockSet()}
	hB := &PaymentHandler{DB: fx.poolB, initLocks: newScopeLockSet()}

	var wg sync.WaitGroup
	var okCount, conflictCount atomic.Int32
	for _, pair := range []struct {
		h  *PaymentHandler
		id int64
	}{{hA, p1}, {hB, p2}} {
		wg.Add(1)
		go func(handler *PaymentHandler, id int64) {
			defer wg.Done()
			rec := httptest.NewRecorder()
			handler.UpdatePaymentStatus(rec, approvalRequest(t, strconv.FormatInt(id, 10), "admin", "admin", `{"approval_status":"approved"}`))
			switch rec.Code {
			case http.StatusOK:
				okCount.Add(1)
			case http.StatusConflict:
				conflictCount.Add(1)
			default:
				t.Errorf("unexpected status %d for id %d: %s", rec.Code, id, rec.Body.String())
			}
		}(pair.h, pair.id)
	}
	wg.Wait()

	if okCount.Load() != 1 || conflictCount.Load() != 1 {
		t.Fatalf("concurrent approval counts: ok=%d conflict=%d, want (1, 1)", okCount.Load(), conflictCount.Load())
	}

	// Open 'ready' checkout must NOT be retired to 'superseded' by approval.
	var openInitState, openPayStatus string
	if err := fx.poolA.QueryRow(`SELECT init_state, payment_status FROM payments WHERE id = $1`, pOpen).Scan(&openInitState, &openPayStatus); err != nil {
		t.Fatalf("query open checkout: %v", err)
	}
	if openInitState != models.PaymentInitReady || openPayStatus != models.PaymentStatusPending {
		t.Fatalf("open checkout retired unexpectedly: init_state=%q payment_status=%q", openInitState, openPayStatus)
	}
}

func TestFeeStructureLifecycle_UpdateArchiveDeleteAndConcurrency_PostgreSQL(t *testing.T) {
	fx := setupLifecyclePGFixture(t)
	fsH := NewFeeStructureHandler(fx.poolA)
	payH := &PaymentHandler{DB: fx.poolB, PaystackService: &lifecyclePaystackStub{}, initLocks: newScopeLockSet()}

	var classID, tuitionID int64
	if err := fx.poolA.QueryRow(`SELECT id, class_id FROM fee_structures WHERE session_id = $1 AND term_id = $2 AND LOWER(BTRIM(fee_type)) = 'tuition'`,
		fx.sessionID, fx.termID).Scan(&tuitionID, &classID); err != nil {
		t.Fatalf("lookup seeded tuition fee structure: %v", err)
	}

	// 1. Create normalized duplicate (" tuition ") -> 409 Conflict.
	recDup := httptest.NewRecorder()
	reqDup := middleware.WithIdentity(httptest.NewRequest(http.MethodPost, "/fees",
		strings.NewReader(fmt.Sprintf(`{"class_id":%d,"session_id":%d,"term_id":%d,"fee_type":" Tuition ","amount":45000}`, classID, fx.sessionID, fx.termID))),
		"1", "admin")
	fsH.CreateFeeStructure(recDup, reqDup)
	if recDup.Code != http.StatusConflict {
		t.Fatalf("normalized duplicate CreateFeeStructure = %d, want 409: %s", recDup.Code, recDup.Body.String())
	}

	// 2. Create a clean "PTA Levy" fee structure, verify DeleteFeeStructure works when 0 payments reference it,
	// and blocks (409) when ANY payment exists (even 'failed' or 'abandoned').
	recPTA := httptest.NewRecorder()
	reqPTA := middleware.WithIdentity(httptest.NewRequest(http.MethodPost, "/fees",
		strings.NewReader(fmt.Sprintf(`{"class_id":%d,"session_id":%d,"term_id":%d,"fee_type":"PTA Levy","amount":10000}`, classID, fx.sessionID, fx.termID))),
		"1", "admin")
	fsH.CreateFeeStructure(recPTA, reqPTA)
	if recPTA.Code != http.StatusCreated {
		t.Fatalf("CreateFeeStructure PTA Levy = %d, want 201: %s", recPTA.Code, recPTA.Body.String())
	}
	var ptaResp struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(recPTA.Body.Bytes(), &ptaResp)

	// Delete unreferenced PTA Levy succeeds.
	recDelOK := httptest.NewRecorder()
	reqDelOK := mux.SetURLVars(middleware.WithIdentity(httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/fees/%d", ptaResp.ID), nil), "1", "admin"),
		map[string]string{"id": strconv.FormatInt(ptaResp.ID, 10)})
	fsH.DeleteFeeStructure(recDelOK, reqDelOK)
	if recDelOK.Code != http.StatusOK {
		t.Fatalf("DeleteFeeStructure unreferenced = %d, want 200: %s", recDelOK.Code, recDelOK.Body.String())
	}

	// Recreate PTA Levy, insert a 'failed' payment referencing it, and verify DeleteFeeStructure returns 409!
	recPTA2 := httptest.NewRecorder()
	reqPTA2 := middleware.WithIdentity(httptest.NewRequest(http.MethodPost, "/fees",
		strings.NewReader(fmt.Sprintf(`{"class_id":%d,"session_id":%d,"term_id":%d,"fee_type":"PTA Levy","amount":10000}`, classID, fx.sessionID, fx.termID))),
		"1", "admin")
	fsH.CreateFeeStructure(recPTA2, reqPTA2)
	if recPTA2.Code != http.StatusCreated {
		t.Fatalf("recreate PTA Levy = %d, want 201", recPTA2.Code)
	}
	_ = json.Unmarshal(recPTA2.Body.Bytes(), &ptaResp)

	if _, err := fx.poolA.Exec(`
		INSERT INTO payments (
			student_id, student_reg_number, student_class, student_name, paid_by,
			amount_paid, date_paid, payment_succeed, payment_method, payment_reference,
			payment_status, approval_status, fee_type, academic_session_id, term_id, gateway,
			init_state
		) VALUES (
			$1, 'RC-LIFE-1', 'Class', 'Ada Okoro', 'Ada Okoro',
			10000.00, NOW(), FALSE, 'paystack', 'RCCU-DEL-BLOCK-1',
			'failed', 'pending', ' pta levy ', $2, $3, 'paystack',
			'init_failed'
		)
	`, fx.student1, fx.sessionID, fx.termID); err != nil {
		t.Fatalf("seed failed referencing payment: %v", err)
	}
	recDelBlocked := httptest.NewRecorder()
	reqDelBlocked := mux.SetURLVars(middleware.WithIdentity(httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/fees/%d", ptaResp.ID), nil), "1", "admin"),
		map[string]string{"id": strconv.FormatInt(ptaResp.ID, 10)})
	fsH.DeleteFeeStructure(recDelBlocked, reqDelBlocked)
	if recDelBlocked.Code != http.StatusConflict {
		t.Fatalf("DeleteFeeStructure with failed referencing payment = %d, want 409: %s", recDelBlocked.Code, recDelBlocked.Body.String())
	}

	// 3. Per-student cumulative allocated_principal_kobo reduction check on Tuition (currently ₦50,000):
	// Student 1 has ₦20,000 + ₦15,000 = ₦35,000 approved; Student 2 has ₦10,000 approved.
	for _, p := range []struct {
		sid  int
		ref  string
		amt  float64
		kobo int64
	}{
		{fx.student1, "RCCU-RED-S1-1", 20000, 2000000},
		{fx.student1, "RCCU-RED-S1-2", 15000, 1500000},
		{fx.student2, "RCCU-RED-S2-1", 10000, 1000000},
	} {
		if _, err := fx.poolA.Exec(`
			INSERT INTO payments (
				student_id, student_reg_number, student_class, student_name, paid_by,
				amount_paid, date_paid, payment_succeed, payment_method, payment_reference,
				payment_status, approval_status, fee_type, academic_session_id, term_id, gateway,
				principal_kobo, total_charges_kobo, gross_amount_kobo, allocated_principal_kobo,
				principal_allocation_status, currency, config_version
			) VALUES (
				$1, 'RC-LIFE', 'Class', 'Student', 'Student',
				$2, NOW(), TRUE, 'paystack', $3,
				'success', 'approved', 'Tuition', $4, $5, 'paystack',
				$6, 0, $6, $6,
				'allocated_verified', 'NGN', 'pg-life-v1'
			)
		`, p.sid, p.amt, p.ref, fx.sessionID, fx.termID, p.kobo); err != nil {
			t.Fatalf("seed approved partial %s: %v", p.ref, err)
		}
	}

	// Reducing Tuition to ₦30,000 (< ₦35,000 max student total) MUST fail 409!
	recRedFail := httptest.NewRecorder()
	reqRedFail := mux.SetURLVars(middleware.WithIdentity(httptest.NewRequest(http.MethodPut, fmt.Sprintf("/fees/%d", tuitionID),
		strings.NewReader(`{"amount":30000}`)), "1", "admin"), map[string]string{"id": strconv.FormatInt(tuitionID, 10)})
	fsH.UpdateFeeStructure(recRedFail, reqRedFail)
	if recRedFail.Code != http.StatusConflict {
		t.Fatalf("UpdateFeeStructure below student cumulative total = %d, want 409: %s", recRedFail.Code, recRedFail.Body.String())
	}

	// Reducing Tuition to ₦35,000 (== max student total) succeeds!
	recRedOK := httptest.NewRecorder()
	reqRedOK := mux.SetURLVars(middleware.WithIdentity(httptest.NewRequest(http.MethodPut, fmt.Sprintf("/fees/%d", tuitionID),
		strings.NewReader(`{"amount":35000}`)), "1", "admin"), map[string]string{"id": strconv.FormatInt(tuitionID, 10)})
	fsH.UpdateFeeStructure(recRedOK, reqRedOK)
	if recRedOK.Code != http.StatusOK {
		t.Fatalf("UpdateFeeStructure to exact max student total = %d, want 200: %s", recRedOK.Code, recRedOK.Body.String())
	}

	// Concurrent UpdateFeeStructure vs InitializePayment (Student 2 still owes ₦25k) completes with zero deadlocks.
	var wg sync.WaitGroup
	wg.Add(2)
	var upCode, initCode int
	go func() {
		defer wg.Done()
		rec := httptest.NewRecorder()
		req := mux.SetURLVars(middleware.WithIdentity(httptest.NewRequest(http.MethodPut, fmt.Sprintf("/fees/%d", tuitionID),
			strings.NewReader(`{"amount":40000}`)), "1", "admin"), map[string]string{"id": strconv.FormatInt(tuitionID, 10)})
		fsH.UpdateFeeStructure(rec, req)
		upCode = rec.Code
	}()
	go func() {
		defer wg.Done()
		rec := httptest.NewRecorder()
		payH.InitializePayment(rec, makeInitRequest(fx.student2, "tuition", "idem-conc-fee-upd"))
		initCode = rec.Code
	}()
	wg.Wait()
	if upCode != http.StatusOK || (initCode != http.StatusOK && initCode != http.StatusConflict) {
		t.Fatalf("concurrent UpdateFeeStructure/InitializePayment unexpected status codes: update=%d init=%d", upCode, initCode)
	}

	// 4. Archive PTA Levy (is_active = FALSE): blocks new InitializePayment, allows creating new active PTA Levy!
	recArch := httptest.NewRecorder()
	reqArch := mux.SetURLVars(middleware.WithIdentity(httptest.NewRequest(http.MethodPost, fmt.Sprintf("/fees/%d/archive", ptaResp.ID), nil), "1", "admin"),
		map[string]string{"id": strconv.FormatInt(ptaResp.ID, 10)})
	fsH.ArchiveFeeStructure(recArch, reqArch)
	if recArch.Code != http.StatusOK {
		t.Fatalf("ArchiveFeeStructure = %d, want 200: %s", recArch.Code, recArch.Body.String())
	}

	recInitArchived := httptest.NewRecorder()
	payH.InitializePayment(recInitArchived, makeInitRequest(fx.student2, "PTA Levy", "idem-archived-pta"))
	if recInitArchived.Code != http.StatusBadRequest {
		t.Fatalf("InitializePayment against archived fee = %d, want 400: %s", recInitArchived.Code, recInitArchived.Body.String())
	}

	// Replacement active PTA Levy can be created cleanly after archiving the old one!
	recPTA3 := httptest.NewRecorder()
	reqPTA3 := middleware.WithIdentity(httptest.NewRequest(http.MethodPost, "/fees",
		strings.NewReader(fmt.Sprintf(`{"class_id":%d,"session_id":%d,"term_id":%d,"fee_type":"PTA Levy","amount":12000}`, classID, fx.sessionID, fx.termID))),
		"1", "admin")
	fsH.CreateFeeStructure(recPTA3, reqPTA3)
	if recPTA3.Code != http.StatusCreated {
		t.Fatalf("create replacement active PTA Levy after archive = %d, want 201: %s", recPTA3.Code, recPTA3.Body.String())
	}
}

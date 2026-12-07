package handlers

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"school-backend/config"
	"school-backend/middleware"
	"school-backend/models"
	"school-backend/services"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestInitializePayment_SplitSettlementIntegration(t *testing.T) {
	t.Setenv("APP_BASE_URL", "http://localhost:8080")
	t.Setenv("PAYSTACK_PUBLIC_KEY", "pk_test_12345")
	t.Setenv("PAYMENT_SPLIT_ENABLED", "true")
	t.Setenv("PAYSTACK_CHARGES_SUBACCOUNT", "ACCT_DEV_CHARGES_001")

	// Configure payment config with active compound charge
	origConfig := config.ActivePaymentConfig
	defer func() { config.ActivePaymentConfig = origConfig }()

	config.ActivePaymentConfig = config.PaymentConfiguration{
		Version:            "test-split-v1",
		GlobalEnabled:      true,
		DefaultBearer:      config.BearerChargesSubaccount,
		ZeroChargePolicy:   config.ZeroChargeRejectOnlinePayment,
		AllowPartialCharge: true,
		GlobalCharges: []config.AdditionalChargeRule{
			{
				ID:          "tech_fee",
				Name:        "Tech Fee",
				Enabled:     true,
				Mode:        config.ChargeModeFixed,
				FixedKobo:   200000, // ₦2,000.00
				BasisPoints: 0,
			},
		},
	}

	paystack := &stubPaystack{
		authorizationURL: "https://checkout.paystack.com/split-test",
		accessCode:       "split-access-code",
	}

	handler, mock := newInitializePaymentHandler(t, paystack)

	// Outstanding fee: ₦50,000.00
	expectInitializeLookups(mock, "11", 50000, 0)
	expectPendingAttemptRetired(mock, 11)

	// Expected gross payable: ₦50,000 + ₦2,000 = ₦52,000
	capturedRef := expectPendingAttemptInserted(mock, 11, 52000)

	req := payNowRequest(t, "11")

	rec := httptest.NewRecorder()
	handler.InitializePayment(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("InitializePayment status = %d, want 200. Body: %s", rec.Code, rec.Body.String())
	}

	var resp map[string]interface{}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	// Verify Paystack single-subaccount split call parameters
	if paystack.splitCalls != 1 {
		t.Fatalf("expected 1 split call to Paystack, got %d", paystack.splitCalls)
	}
	if paystack.lastSubaccount != "ACCT_DEV_CHARGES_001" {
		t.Errorf("lastSubaccount = %q, want ACCT_DEV_CHARGES_001", paystack.lastSubaccount)
	}
	// INVARIANT: transaction_charge MUST equal principal (5,000,000 kobo / ₦50,000)
	if paystack.lastTransactionCharge != 5000000 {
		t.Errorf("lastTransactionCharge = %d, want 5000000 (principal allocated to school)", paystack.lastTransactionCharge)
	}
	// INVARIANT: bearer MUST be "subaccount" to shield school principal
	if paystack.lastBearer != "subaccount" {
		t.Errorf("lastBearer = %q, want subaccount", paystack.lastBearer)
	}

	// Verify JSON response breakdown
	if amount, _ := resp["amount"].(float64); amount != 52000 {
		t.Errorf("response amount = %v, want 52000", amount)
	}
	if principal, _ := resp["principal_amount"].(float64); principal != 50000 {
		t.Errorf("response principal_amount = %v, want 50000", principal)
	}
	if charges, _ := resp["total_charges"].(float64); charges != 2000 {
		t.Errorf("response total_charges = %v, want 2000", charges)
	}
	if split, _ := resp["split_enabled"].(bool); !split {
		t.Errorf("response split_enabled = %v, want true", split)
	}

	if *capturedRef == "" {
		t.Errorf("expected reference to be captured")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet sqlmock expectations: %v", err)
	}
}

func TestInitializePayment_ZeroChargeRejectionGuard(t *testing.T) {
	t.Setenv("APP_BASE_URL", "http://localhost:8080")
	t.Setenv("PAYMENT_SPLIT_ENABLED", "true")
	t.Setenv("PAYSTACK_CHARGES_SUBACCOUNT", "ACCT_TEST_CHARGES")

	// Ensure ActivePaymentConfig is in its default state (charges disabled, REJECT_ONLINE_PAYMENT)
	origConfig := config.ActivePaymentConfig
	defer func() { config.ActivePaymentConfig = origConfig }()

	config.ActivePaymentConfig = config.PaymentConfiguration{
		Version:          "test-zero-v1",
		GlobalEnabled:    false,
		ZeroChargePolicy: config.ZeroChargeRejectOnlinePayment,
	}

	paystack := &stubPaystack{}
	handler, mock := newInitializePaymentHandler(t, paystack)

	expectInitializeLookups(mock, "11", 50000, 0)

	req := payNowRequest(t, "11")

	rec := httptest.NewRecorder()
	handler.InitializePayment(rec, req)

	// Must be rejected with HTTP 400 Bad Request
	if rec.Code != http.StatusBadRequest {
		t.Errorf("InitializePayment status = %d, want 400 Bad Request under ZeroChargeRejectOnlinePayment", rec.Code)
	}

	var resp map[string]string
	json.NewDecoder(rec.Body).Decode(&resp)
	if !strings.Contains(resp["error"], "requires additional charges") {
		t.Errorf("error = %q, expected ZeroChargeRejectOnlinePayment explanation (not subaccount guard)", resp["error"])
	}

	// No transaction must have been initialized with Paystack
	if paystack.initCalls != 0 || paystack.splitCalls != 0 {
		t.Errorf("Paystack was called (init=%d split=%d); expected 0 calls for rejected payment", paystack.initCalls, paystack.splitCalls)
	}
}

func TestReconcilePayment_SettlementLedgerRecording(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	// Enable migration 038 simulation for this test
	SetMigration038Active(true)
	defer SetMigration038Active(false)

	rawResponse := `{"status":true,"data":{"status":"success","amount":5200000,"currency":"NGN","fees":85000}}`

	paystack := &stubPaystack{
		status:   "success",
		amount:   5200000, // ₦52,000.00
		currency: "NGN",
		raw:      rawResponse,
	}

	handler := &PaymentHandler{
		DB:              db,
		PaystackService: paystack,
	}

	payment := models.Payment{
		ID:               101,
		AmountPaid:       52000,
		PaymentReference: "RCCU-TEST-101",
		PaymentStatus:    models.PaymentStatusPending,
	}

	// 0. Begin transaction
	mock.ExpectBegin()

	// 1. UPDATE payments
	mock.ExpectExec(`UPDATE payments\s+SET payment_status = \$1`).
		WithArgs("success", true, rawResponse, 101).
		WillReturnResult(sqlmock.NewResult(1, 1))

	// 2. Query payment_settlements
	mock.ExpectQuery(`SELECT split_enabled, main_account_share_kobo, subaccount_share_kobo, fee_bearer FROM payment_settlements WHERE payment_id = \$1`).
		WithArgs(101).
		WillReturnRows(sqlmock.NewRows([]string{"split_enabled", "main_account_share_kobo", "subaccount_share_kobo", "fee_bearer"}).
			AddRow(true, int64(5000000), int64(200000), "subaccount"))

	// 3. Update payment_settlements with net allocations:
	// actualFee = 85,000 kobo (₦850)
	// actualMainSettled = 5,000,000 kobo (₦50,000 - 100% of principal)
	// actualSubSettled = 200,000 - 85,000 = 115,000 kobo (₦1,150)
	mock.ExpectExec(`UPDATE payment_settlements\s+SET actual_gateway_fee_kobo = \$1,\s+actual_main_settled_kobo = \$2,\s+actual_sub_settled_kobo = \$3,\s+settlement_status = 'settled',\s+settled_at = NOW\(\),\s+updated_at = NOW\(\)\s+WHERE payment_id = \$4`).
		WithArgs(int64(85000), int64(5000000), int64(115000), 101).
		WillReturnResult(sqlmock.NewResult(1, 1))

	// 4. Commit transaction
	mock.ExpectCommit()

	status, err := handler.reconcilePayment(context.Background(), payment)
	if err != nil {
		t.Fatalf("reconcilePayment error: %v", err)
	}

	if status != "success" {
		t.Errorf("status = %q, want success", status)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet sqlmock expectations: %v", err)
	}
}

func setupTestSplitConfig(t *testing.T) {
	t.Helper()
	t.Setenv("APP_BASE_URL", "http://localhost:8080")
	t.Setenv("PAYSTACK_PUBLIC_KEY", "pk_test_12345")
	t.Setenv("PAYMENT_SPLIT_ENABLED", "true")
	t.Setenv("PAYSTACK_CHARGES_SUBACCOUNT", "ACCT_DEV_CHARGES_001")

	origConfig := config.ActivePaymentConfig
	t.Cleanup(func() { config.ActivePaymentConfig = origConfig })

	config.ActivePaymentConfig = config.PaymentConfiguration{
		Version:            "test-split-v1",
		GlobalEnabled:      true,
		DefaultBearer:      config.BearerChargesSubaccount,
		ZeroChargePolicy:   config.ZeroChargeRejectOnlinePayment,
		AllowPartialCharge: true,
		GlobalCharges: []config.AdditionalChargeRule{
			{
				ID:          "tech_fee",
				Name:        "Tech Fee",
				Enabled:     true,
				Mode:        config.ChargeModeFixed,
				FixedKobo:   200000, // ₦2,000.00
				BasisPoints: 0,
			},
		},
	}
}

func TestInitializePayment_Migration038SingleInsertAndSettlementTx(t *testing.T) {
	setupTestSplitConfig(t)
	SetMigration038Active(true)
	t.Cleanup(func() { SetMigration038Active(false) })

	paystack := &stubPaystack{
		authorizationURL: "https://checkout.paystack.com/split-tx",
		accessCode:       "split-tx-access",
	}
	handler, mock := newInitializePaymentHandler(t, paystack)

	expectInitializeLookups(mock, "11", 50000, 0)
	expectPendingAttemptRetired(mock, 11)
	expectPendingSettlementRetired(mock, 11)

	capturedRef := new(string)
	mock.ExpectQuery(`INSERT INTO payments .*RETURNING id`).
		WithArgs(
			11, "RC-011", "JSS 1", "Ada Okoro", "Ada Okoro", float64(52000),
			captureString{into: capturedRef}, "tuition", 1, 2,
			int64(5000000), int64(200000), int64(5200000), "test-split-v1", sqlmock.AnyArg(), "split",
		).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(901)))

	mock.ExpectExec(`INSERT INTO payment_settlements`).
		WithArgs(
			int64(901), sqlmock.AnyArg(), true,
			int64(5000000), int64(200000), "ACCT_DEV_CHARGES_001",
			"subaccount", sqlmock.AnyArg(),
		).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	rec := httptest.NewRecorder()
	handler.InitializePayment(rec, payNowRequest(t, "11"))

	if rec.Code != http.StatusOK {
		t.Fatalf("InitializePayment status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if paystack.splitCalls != 1 {
		t.Errorf("paystack.splitCalls = %d, want 1", paystack.splitCalls)
	}
	if *capturedRef == "" || *capturedRef != paystack.initReference {
		t.Errorf("capturedRef = %q, paystack.initReference = %q", *capturedRef, paystack.initReference)
	}
}

func TestInitializePayment_SnapshotMarshalErrorAbortsBeforeDBOrPaystack(t *testing.T) {
	setupTestSplitConfig(t)
	SetMigration038Active(true)
	t.Cleanup(func() { SetMigration038Active(false) })

	origMarshal := marshalPaymentSnapshot
	marshalPaymentSnapshot = func(*services.PaymentCalculationResult) (string, error) {
		return "", errors.New("marshal failure")
	}
	t.Cleanup(func() { marshalPaymentSnapshot = origMarshal })

	paystack := &stubPaystack{authorizationURL: "https://checkout.paystack.com/should-not-run"}
	handler, mock := newInitializePaymentHandler(t, paystack)

	expectInitializeLookups(mock, "11", 50000, 0)

	rec := httptest.NewRecorder()
	handler.InitializePayment(rec, payNowRequest(t, "11"))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500: %s", rec.Code, rec.Body.String())
	}
	if paystack.initCalls != 0 || paystack.splitCalls != 0 {
		t.Errorf("Paystack called unexpectedly: initCalls=%d splitCalls=%d", paystack.initCalls, paystack.splitCalls)
	}
}

func TestInitializePayment_PaymentsInsertErrorRollsBackAndSkipsPaystack(t *testing.T) {
	setupTestSplitConfig(t)
	SetMigration038Active(true)
	t.Cleanup(func() { SetMigration038Active(false) })

	paystack := &stubPaystack{authorizationURL: "https://checkout.paystack.com/should-not-run"}
	handler, mock := newInitializePaymentHandler(t, paystack)

	expectInitializeLookups(mock, "11", 50000, 0)
	expectPendingAttemptRetired(mock, 11)
	expectPendingSettlementRetired(mock, 11)
	mock.ExpectQuery(`INSERT INTO payments .*RETURNING id`).
		WillReturnError(errors.New("payments insert failed"))
	mock.ExpectRollback()

	rec := httptest.NewRecorder()
	handler.InitializePayment(rec, payNowRequest(t, "11"))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500: %s", rec.Code, rec.Body.String())
	}
	if paystack.initCalls != 0 || paystack.splitCalls != 0 {
		t.Errorf("Paystack called unexpectedly: initCalls=%d splitCalls=%d", paystack.initCalls, paystack.splitCalls)
	}
}

func TestInitializePayment_SettlementInsertErrorRollsBackAndSkipsPaystack(t *testing.T) {
	setupTestSplitConfig(t)
	SetMigration038Active(true)
	t.Cleanup(func() { SetMigration038Active(false) })

	paystack := &stubPaystack{authorizationURL: "https://checkout.paystack.com/should-not-run"}
	handler, mock := newInitializePaymentHandler(t, paystack)

	expectInitializeLookups(mock, "11", 50000, 0)
	expectPendingAttemptRetired(mock, 11)
	expectPendingSettlementRetired(mock, 11)
	mock.ExpectQuery(`INSERT INTO payments .*RETURNING id`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(902)))
	mock.ExpectExec(`INSERT INTO payment_settlements`).
		WillReturnError(errors.New("settlement insert failed"))
	mock.ExpectRollback()

	rec := httptest.NewRecorder()
	handler.InitializePayment(rec, payNowRequest(t, "11"))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500: %s", rec.Code, rec.Body.String())
	}
	if paystack.initCalls != 0 || paystack.splitCalls != 0 {
		t.Errorf("Paystack called unexpectedly: initCalls=%d splitCalls=%d", paystack.initCalls, paystack.splitCalls)
	}
}

func TestInitializePayment_RejectsMissingOrMalformedSubaccount(t *testing.T) {
	cases := []struct {
		name       string
		subaccount string
	}{
		{name: "missing subaccount", subaccount: ""},
		{name: "malformed subaccount", subaccount: "NOT_AN_ACCT_CODE"},
		{name: "prefix only subaccount", subaccount: "ACCT_"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setupTestSplitConfig(t)
			t.Setenv("PAYSTACK_CHARGES_SUBACCOUNT", tc.subaccount)

			paystack := &stubPaystack{authorizationURL: "https://checkout.paystack.com/should-not-run"}
			handler, mock := newInitializePaymentHandler(t, paystack)
			expectInitializeLookups(mock, "11", 50000, 0)

			rec := httptest.NewRecorder()
			handler.InitializePayment(rec, payNowRequest(t, "11"))

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
			}
			if paystack.initCalls != 0 || paystack.splitCalls != 0 {
				t.Errorf("Paystack called unexpectedly: initCalls=%d splitCalls=%d", paystack.initCalls, paystack.splitCalls)
			}
		})
	}
}

func TestReconcilePayment_InvalidVerifyFeesRollsBackAndErrors(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	SetMigration038Active(true)
	defer SetMigration038Active(false)

	rawResponse := `{invalid-json`
	handler := &PaymentHandler{DB: db, PaystackService: &stubPaystack{
		status:   "success",
		amount:   5200000,
		currency: "NGN",
		raw:      rawResponse,
	}}
	payment := models.Payment{
		ID:               102,
		AmountPaid:       52000,
		PaymentReference: "RCCU-TEST-102",
		PaymentStatus:    models.PaymentStatusPending,
	}

	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE payments\s+SET payment_status = \$1`).
		WithArgs("success", true, rawResponse, 102).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectRollback()

	if _, err := handler.reconcilePayment(context.Background(), payment); err == nil {
		t.Fatal("expected error for invalid verify fees JSON, got nil")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet sqlmock expectations: %v", err)
	}
}

func TestReconcilePayment_MissingSettlementRowRollsBackAndErrors(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	SetMigration038Active(true)
	defer SetMigration038Active(false)

	rawResponse := `{"status":true,"data":{"status":"success","amount":5200000,"currency":"NGN","fees":85000}}`
	handler := &PaymentHandler{DB: db, PaystackService: &stubPaystack{
		status:   "success",
		amount:   5200000,
		currency: "NGN",
		raw:      rawResponse,
	}}
	payment := models.Payment{
		ID:               103,
		AmountPaid:       52000,
		PaymentReference: "RCCU-TEST-103",
		PaymentStatus:    models.PaymentStatusPending,
	}

	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE payments\s+SET payment_status = \$1`).
		WithArgs("success", true, rawResponse, 103).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectQuery(`SELECT split_enabled, main_account_share_kobo, subaccount_share_kobo, fee_bearer FROM payment_settlements WHERE payment_id = \$1`).
		WithArgs(103).
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(`SELECT config_version FROM payments WHERE id = \$1`).
		WithArgs(103).
		WillReturnRows(sqlmock.NewRows([]string{"config_version"}).AddRow("test-split-v1"))
	mock.ExpectRollback()

	if _, err := handler.reconcilePayment(context.Background(), payment); err == nil {
		t.Fatal("expected error when settlement row is missing, got nil")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet sqlmock expectations: %v", err)
	}
}

func TestReconcilePayment_SettlementUpdateErrorRollsBackAndErrors(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	SetMigration038Active(true)
	defer SetMigration038Active(false)

	rawResponse := `{"status":true,"data":{"status":"success","amount":5200000,"currency":"NGN","fees":85000}}`
	handler := &PaymentHandler{DB: db, PaystackService: &stubPaystack{
		status:   "success",
		amount:   5200000,
		currency: "NGN",
		raw:      rawResponse,
	}}
	payment := models.Payment{
		ID:               104,
		AmountPaid:       52000,
		PaymentReference: "RCCU-TEST-104",
		PaymentStatus:    models.PaymentStatusPending,
	}

	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE payments\s+SET payment_status = \$1`).
		WithArgs("success", true, rawResponse, 104).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectQuery(`SELECT split_enabled, main_account_share_kobo, subaccount_share_kobo, fee_bearer FROM payment_settlements WHERE payment_id = \$1`).
		WithArgs(104).
		WillReturnRows(sqlmock.NewRows([]string{"split_enabled", "main_account_share_kobo", "subaccount_share_kobo", "fee_bearer"}).
			AddRow(true, int64(5000000), int64(200000), "subaccount"))
	mock.ExpectExec(`UPDATE payment_settlements`).
		WillReturnError(errors.New("settlement update failed"))
	mock.ExpectRollback()

	if _, err := handler.reconcilePayment(context.Background(), payment); err == nil {
		t.Fatal("expected error when settlement update fails, got nil")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet sqlmock expectations: %v", err)
	}
}

type matchCapturedString struct{ target *string }

func (m matchCapturedString) Match(v driver.Value) bool {
	s, ok := v.(string)
	return ok && m.target != nil && *m.target != "" && s == *m.target
}

func expectPendingSettlementRetired(mock sqlmock.Sqlmock, studentID int) {
	mock.ExpectExec(`UPDATE payment_settlements ps\s+SET settlement_status = 'failed'`).
		WithArgs(studentID, 1, 2, "tuition").
		WillReturnResult(sqlmock.NewResult(0, 0))
}

func TestInitializePayment_BeginTxErrorSkipsPaystack(t *testing.T) {
	setupTestSplitConfig(t)
	SetMigration038Active(true)
	t.Cleanup(func() { SetMigration038Active(false) })

	paystack := &stubPaystack{authorizationURL: "https://checkout.paystack.com/should-not-run"}
	handler, mock := newInitializePaymentHandler(t, paystack)

	expectInitializeLookups(mock, "11", 50000, 0)
	mock.ExpectBegin().WillReturnError(errors.New("begin tx failed"))

	rec := httptest.NewRecorder()
	handler.InitializePayment(rec, payNowRequest(t, "11"))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500: %s", rec.Code, rec.Body.String())
	}
	if paystack.initCalls != 0 || paystack.splitCalls != 0 {
		t.Errorf("Paystack called unexpectedly: initCalls=%d splitCalls=%d", paystack.initCalls, paystack.splitCalls)
	}
}

func TestInitializePayment_RetireUpdateErrorRollsBackAndSkipsPaystack(t *testing.T) {
	setupTestSplitConfig(t)
	SetMigration038Active(true)
	t.Cleanup(func() { SetMigration038Active(false) })

	paystack := &stubPaystack{authorizationURL: "https://checkout.paystack.com/should-not-run"}
	handler, mock := newInitializePaymentHandler(t, paystack)

	expectInitializeLookups(mock, "11", 50000, 0)
	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_advisory_xact_lock\(hashtextextended\(\$1, 0\)\)`).
		WithArgs("pay_init:11:1:2:tuition").
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(`UPDATE payments SET payment_status = 'abandoned'`).
		WithArgs(11, 1, 2, "tuition").
		WillReturnError(errors.New("retire failed"))
	mock.ExpectRollback()

	rec := httptest.NewRecorder()
	handler.InitializePayment(rec, payNowRequest(t, "11"))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500: %s", rec.Code, rec.Body.String())
	}
	if paystack.initCalls != 0 || paystack.splitCalls != 0 {
		t.Errorf("Paystack called unexpectedly: initCalls=%d splitCalls=%d", paystack.initCalls, paystack.splitCalls)
	}
}

func TestInitializePayment_RetireSettlementErrorRollsBackAndSkipsPaystack(t *testing.T) {
	setupTestSplitConfig(t)
	SetMigration038Active(true)
	t.Cleanup(func() { SetMigration038Active(false) })

	paystack := &stubPaystack{authorizationURL: "https://checkout.paystack.com/should-not-run"}
	handler, mock := newInitializePaymentHandler(t, paystack)

	expectInitializeLookups(mock, "11", 50000, 0)
	expectPendingAttemptRetired(mock, 11)
	mock.ExpectExec(`UPDATE payment_settlements ps\s+SET settlement_status = 'failed'`).
		WithArgs(11, 1, 2, "tuition").
		WillReturnError(errors.New("retire settlement failed"))
	mock.ExpectRollback()

	rec := httptest.NewRecorder()
	handler.InitializePayment(rec, payNowRequest(t, "11"))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500: %s", rec.Code, rec.Body.String())
	}
	if paystack.initCalls != 0 || paystack.splitCalls != 0 {
		t.Errorf("Paystack called unexpectedly: initCalls=%d splitCalls=%d", paystack.initCalls, paystack.splitCalls)
	}
}

func TestInitializePayment_CommitErrorSkipsPaystack(t *testing.T) {
	setupTestSplitConfig(t)
	SetMigration038Active(true)
	t.Cleanup(func() { SetMigration038Active(false) })

	paystack := &stubPaystack{authorizationURL: "https://checkout.paystack.com/should-not-run"}
	handler, mock := newInitializePaymentHandler(t, paystack)

	expectInitializeLookups(mock, "11", 50000, 0)
	expectPendingAttemptRetired(mock, 11)
	expectPendingSettlementRetired(mock, 11)
	mock.ExpectQuery(`INSERT INTO payments .*RETURNING id`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(903)))
	mock.ExpectExec(`INSERT INTO payment_settlements`).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit().WillReturnError(errors.New("commit failed"))

	rec := httptest.NewRecorder()
	handler.InitializePayment(rec, payNowRequest(t, "11"))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500: %s", rec.Code, rec.Body.String())
	}
	if paystack.initCalls != 0 || paystack.splitCalls != 0 {
		t.Errorf("Paystack called unexpectedly after commit failure: initCalls=%d splitCalls=%d", paystack.initCalls, paystack.splitCalls)
	}
}

func TestInitializePayment_LegacyInsertErrorRollsBackAndSkipsPaystack(t *testing.T) {
	t.Setenv("PAYMENT_SPLIT_ENABLED", "false")
	t.Setenv("PAYSTACK_CHARGES_SUBACCOUNT", "")
	SetMigration038Active(false)

	origConfig := config.ActivePaymentConfig
	t.Cleanup(func() { config.ActivePaymentConfig = origConfig })
	config.ActivePaymentConfig = config.PaymentConfiguration{
		Version:          "legacy-test",
		GlobalEnabled:    false,
		DefaultBearer:    config.BearerChargesSubaccount,
		ZeroChargePolicy: config.ZeroChargeRejectOnlinePayment,
	}

	paystack := &stubPaystack{authorizationURL: "https://checkout.paystack.com/should-not-run"}
	handler, mock := newInitializePaymentHandler(t, paystack)

	expectInitializeLookups(mock, "11", 25000, 0)
	expectPendingAttemptRetired(mock, 11)
	mock.ExpectExec(`INSERT INTO payments`).
		WillReturnError(errors.New("legacy insert failed"))
	mock.ExpectRollback()

	rec := httptest.NewRecorder()
	handler.InitializePayment(rec, payNowRequest(t, "11"))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500: %s", rec.Code, rec.Body.String())
	}
	if paystack.initCalls != 0 || paystack.splitCalls != 0 {
		t.Errorf("Paystack called unexpectedly: initCalls=%d splitCalls=%d", paystack.initCalls, paystack.splitCalls)
	}
}

func TestInitializePayment_NonSplitWithMigration038Active(t *testing.T) {
	t.Setenv("PAYMENT_SPLIT_ENABLED", "false")
	t.Setenv("PAYSTACK_CHARGES_SUBACCOUNT", "")
	SetMigration038Active(true)
	t.Cleanup(func() { SetMigration038Active(false) })

	origConfig := config.ActivePaymentConfig
	t.Cleanup(func() { config.ActivePaymentConfig = origConfig })
	config.ActivePaymentConfig = config.PaymentConfiguration{
		Version:          "2026.11.v1-dev",
		GlobalEnabled:    false,
		DefaultBearer:    config.BearerChargesSubaccount,
		ZeroChargePolicy: config.ZeroChargeRejectOnlinePayment,
	}

	paystack := &stubPaystack{authorizationURL: "https://checkout.paystack.com/standard-038"}
	handler, mock := newInitializePaymentHandler(t, paystack)

	expectInitializeLookups(mock, "11", 25000, 0)
	expectPendingAttemptRetired(mock, 11)
	expectPendingSettlementRetired(mock, 11)

	capturedRef := new(string)
	mock.ExpectQuery(`INSERT INTO payments .*RETURNING id`).
		WithArgs(
			11, "RC-011", "JSS 1", "Ada Okoro", "Ada Okoro", float64(25000),
			captureString{into: capturedRef}, "tuition", 1, 2,
			int64(2500000), int64(0), int64(2500000), "2026.11.v1-dev", sqlmock.AnyArg(), "standard",
		).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(904)))
	mock.ExpectExec(`INSERT INTO payment_settlements`).
		WithArgs(
			int64(904), sqlmock.AnyArg(), false,
			int64(2500000), int64(0), "",
			"account", sqlmock.AnyArg(),
		).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	rec := httptest.NewRecorder()
	handler.InitializePayment(rec, payNowRequest(t, "11"))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if paystack.initCalls != 1 || paystack.splitCalls != 0 {
		t.Errorf("expected standard Paystack init; initCalls=%d splitCalls=%d", paystack.initCalls, paystack.splitCalls)
	}
	if *capturedRef == "" || *capturedRef != paystack.initReference {
		t.Errorf("capturedRef = %q, paystack.initReference = %q", *capturedRef, paystack.initReference)
	}
}

func TestInitializePayment_RetiresOrphanedSettlementsOnRetry(t *testing.T) {
	setupTestSplitConfig(t)
	SetMigration038Active(true)
	t.Cleanup(func() { SetMigration038Active(false) })

	paystack := &stubPaystack{authorizationURL: "https://checkout.paystack.com/retry-split"}
	handler, mock := newInitializePaymentHandler(t, paystack)

	expectInitializeLookups(mock, "11", 50000, 0)
	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_advisory_xact_lock\(hashtextextended\(\$1, 0\)\)`).
		WithArgs("pay_init:11:1:2:tuition").
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(`UPDATE payments SET payment_status = 'abandoned'`).
		WithArgs(11, 1, 2, "tuition").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE payment_settlements ps\s+SET settlement_status = 'failed'`).
		WithArgs(11, 1, 2, "tuition").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`INSERT INTO payments .*RETURNING id`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(905)))
	mock.ExpectExec(`INSERT INTO payment_settlements`).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	rec := httptest.NewRecorder()
	handler.InitializePayment(rec, payNowRequest(t, "11"))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if paystack.splitCalls != 1 {
		t.Errorf("paystack.splitCalls = %d, want 1", paystack.splitCalls)
	}
}

func TestInitializePayment_PaystackFailureAfterCommitMarksSettlementFailed(t *testing.T) {
	setupTestSplitConfig(t)
	SetMigration038Active(true)
	t.Cleanup(func() { SetMigration038Active(false) })

	paystack := &stubPaystack{initErr: errPaystackRefused}
	handler, mock := newInitializePaymentHandler(t, paystack)

	expectInitializeLookups(mock, "11", 50000, 0)
	expectPendingAttemptRetired(mock, 11)
	expectPendingSettlementRetired(mock, 11)

	capturedRef := new(string)
	mock.ExpectQuery(`INSERT INTO payments .*RETURNING id`).
		WithArgs(
			11, "RC-011", "JSS 1", "Ada Okoro", "Ada Okoro", float64(52000),
			captureString{into: capturedRef}, "tuition", 1, 2,
			int64(5000000), int64(200000), int64(5200000), "test-split-v1", sqlmock.AnyArg(), "split",
		).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(906)))
	mock.ExpectExec(`INSERT INTO payment_settlements`).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	mock.ExpectExec(`WITH retired AS \(\s*UPDATE payments\s+SET payment_status = 'abandoned'`).
		WithArgs(matchCapturedString{target: capturedRef}).
		WillReturnResult(sqlmock.NewResult(0, 1))

	rec := httptest.NewRecorder()
	handler.InitializePayment(rec, payNowRequest(t, "11"))

	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502: %s", rec.Code, rec.Body.String())
	}
	if paystack.splitCalls != 1 {
		t.Errorf("expected Paystack split attempt after DB commit, got %d", paystack.splitCalls)
	}
	if *capturedRef == "" || *capturedRef != paystack.initReference {
		t.Errorf("capturedRef = %q, paystack.initReference = %q", *capturedRef, paystack.initReference)
	}
}

func TestInitializePayment_PaystackFailureCleanupCTEErrorAndZeroRowsStillReturn502(t *testing.T) {
	cases := []struct {
		name string
		mock func(mock sqlmock.Sqlmock, capturedRef *string)
	}{
		{
			name: "cleanup CTE returns SQL error",
			mock: func(mock sqlmock.Sqlmock, capturedRef *string) {
				mock.ExpectExec(`WITH retired AS \(\s*UPDATE payments\s+SET payment_status = 'abandoned'`).
					WithArgs(matchCapturedString{target: capturedRef}).
					WillReturnError(errors.New("cleanup failed"))
			},
		},
		{
			name: "cleanup CTE affects zero rows",
			mock: func(mock sqlmock.Sqlmock, capturedRef *string) {
				mock.ExpectExec(`WITH retired AS \(\s*UPDATE payments\s+SET payment_status = 'abandoned'`).
					WithArgs(matchCapturedString{target: capturedRef}).
					WillReturnResult(sqlmock.NewResult(0, 0))
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setupTestSplitConfig(t)
			SetMigration038Active(true)
			t.Cleanup(func() { SetMigration038Active(false) })

			paystack := &stubPaystack{initErr: errPaystackRefused}
			handler, mock := newInitializePaymentHandler(t, paystack)

			expectInitializeLookups(mock, "11", 50000, 0)
			expectPendingAttemptRetired(mock, 11)
			expectPendingSettlementRetired(mock, 11)

			capturedRef := new(string)
			mock.ExpectQuery(`INSERT INTO payments .*RETURNING id`).
				WithArgs(
					11, "RC-011", "JSS 1", "Ada Okoro", "Ada Okoro", float64(52000),
					captureString{into: capturedRef}, "tuition", 1, 2,
					int64(5000000), int64(200000), int64(5200000), "test-split-v1", sqlmock.AnyArg(), "split",
				).
				WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(907)))
			mock.ExpectExec(`INSERT INTO payment_settlements`).
				WillReturnResult(sqlmock.NewResult(1, 1))
			mock.ExpectCommit()
			tc.mock(mock, capturedRef)

			rec := httptest.NewRecorder()
			handler.InitializePayment(rec, payNowRequest(t, "11"))

			if rec.Code != http.StatusBadGateway {
				t.Fatalf("status = %d, want 502: %s", rec.Code, rec.Body.String())
			}
			if *capturedRef == "" || *capturedRef != paystack.initReference {
				t.Errorf("capturedRef = %q, paystack.initReference = %q", *capturedRef, paystack.initReference)
			}
		})
	}
}

func TestReconcilePayment_LegacyPaymentWithoutSettlementSucceeds(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	SetMigration038Active(true)
	defer SetMigration038Active(false)

	rawResponse := `{"status":true,"data":{"status":"success","amount":5000000,"currency":"NGN","fees":75000}}`
	handler := &PaymentHandler{DB: db, PaystackService: &stubPaystack{
		status:   "success",
		amount:   5000000,
		currency: "NGN",
		raw:      rawResponse,
	}}
	payment := models.Payment{
		ID:               105,
		AmountPaid:       50000,
		PaymentReference: "RCCU-LEGACY-105",
		PaymentStatus:    models.PaymentStatusPending,
	}

	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE payments\s+SET payment_status = \$1`).
		WithArgs("success", true, rawResponse, 105).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectQuery(`SELECT split_enabled, main_account_share_kobo, subaccount_share_kobo, fee_bearer FROM payment_settlements WHERE payment_id = \$1`).
		WithArgs(105).
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(`SELECT config_version FROM payments WHERE id = \$1`).
		WithArgs(105).
		WillReturnRows(sqlmock.NewRows([]string{"config_version"}).AddRow("legacy"))
	mock.ExpectCommit()

	status, err := handler.reconcilePayment(context.Background(), payment)
	if err != nil {
		t.Fatalf("expected legacy payment to reconcile without settlement record, got: %v", err)
	}
	if status != "success" {
		t.Errorf("status = %q, want success", status)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet sqlmock expectations: %v", err)
	}
}

func TestReconcilePayment_LegacyConfigVersionQueryErrorRollsBackAndErrors(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	SetMigration038Active(true)
	defer SetMigration038Active(false)

	rawResponse := `{"status":true,"data":{"status":"success","amount":5000000,"currency":"NGN","fees":75000}}`
	handler := &PaymentHandler{DB: db, PaystackService: &stubPaystack{
		status:   "success",
		amount:   5000000,
		currency: "NGN",
		raw:      rawResponse,
	}}
	payment := models.Payment{
		ID:               106,
		AmountPaid:       50000,
		PaymentReference: "RCCU-TEST-106",
		PaymentStatus:    models.PaymentStatusPending,
	}

	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE payments\s+SET payment_status = \$1`).
		WithArgs("success", true, rawResponse, 106).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectQuery(`SELECT split_enabled, main_account_share_kobo, subaccount_share_kobo, fee_bearer FROM payment_settlements WHERE payment_id = \$1`).
		WithArgs(106).
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(`SELECT config_version FROM payments WHERE id = \$1`).
		WithArgs(106).
		WillReturnError(errors.New("config_version query failed"))
	mock.ExpectRollback()

	if _, err := handler.reconcilePayment(context.Background(), payment); err == nil {
		t.Fatal("expected error when config_version lookup fails, got nil")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet sqlmock expectations: %v", err)
	}
}

func TestReconcilePayment_SettlementLookupSQLErrorRollsBackAndErrors(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	SetMigration038Active(true)
	defer SetMigration038Active(false)

	rawResponse := `{"status":true,"data":{"status":"success","amount":5000000,"currency":"NGN","fees":75000}}`
	handler := &PaymentHandler{DB: db, PaystackService: &stubPaystack{
		status:   "success",
		amount:   5000000,
		currency: "NGN",
		raw:      rawResponse,
	}}
	payment := models.Payment{
		ID:               107,
		AmountPaid:       50000,
		PaymentReference: "RCCU-TEST-107",
		PaymentStatus:    models.PaymentStatusPending,
	}

	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE payments\s+SET payment_status = \$1`).
		WithArgs("success", true, rawResponse, 107).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectQuery(`SELECT split_enabled, main_account_share_kobo, subaccount_share_kobo, fee_bearer FROM payment_settlements WHERE payment_id = \$1`).
		WithArgs(107).
		WillReturnError(errors.New("connection reset"))
	mock.ExpectRollback()

	if _, err := handler.reconcilePayment(context.Background(), payment); err == nil {
		t.Fatal("expected error on settlement query SQL failure, got nil")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet sqlmock expectations: %v", err)
	}
}

func TestReconcilePayment_SettlementUpdateZeroRowsRollsBackAndErrors(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	SetMigration038Active(true)
	defer SetMigration038Active(false)

	rawResponse := `{"status":true,"data":{"status":"success","amount":5200000,"currency":"NGN","fees":85000}}`
	handler := &PaymentHandler{DB: db, PaystackService: &stubPaystack{
		status:   "success",
		amount:   5200000,
		currency: "NGN",
		raw:      rawResponse,
	}}
	payment := models.Payment{
		ID:               108,
		AmountPaid:       52000,
		PaymentReference: "RCCU-TEST-108",
		PaymentStatus:    models.PaymentStatusPending,
	}

	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE payments\s+SET payment_status = \$1`).
		WithArgs("success", true, rawResponse, 108).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectQuery(`SELECT split_enabled, main_account_share_kobo, subaccount_share_kobo, fee_bearer FROM payment_settlements WHERE payment_id = \$1`).
		WithArgs(108).
		WillReturnRows(sqlmock.NewRows([]string{"split_enabled", "main_account_share_kobo", "subaccount_share_kobo", "fee_bearer"}).
			AddRow(true, int64(5000000), int64(200000), "subaccount"))
	mock.ExpectExec(`UPDATE payment_settlements`).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectRollback()

	if _, err := handler.reconcilePayment(context.Background(), payment); err == nil {
		t.Fatal("expected error when settlement update affects 0 rows, got nil")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet sqlmock expectations: %v", err)
	}
}

func TestReconcilePayment_BeginError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	rawResponse := `{"status":true,"data":{"status":"success","amount":2500000,"currency":"NGN"}}`
	handler := &PaymentHandler{DB: db, PaystackService: &stubPaystack{
		status:   "success",
		amount:   2500000,
		currency: "NGN",
		raw:      rawResponse,
	}}
	payment := models.Payment{
		ID:               109,
		AmountPaid:       25000,
		PaymentReference: "RCCU-TEST-109",
		PaymentStatus:    models.PaymentStatusPending,
	}

	mock.ExpectBegin().WillReturnError(errors.New("begin failed"))

	if _, err := handler.reconcilePayment(context.Background(), payment); err == nil {
		t.Fatal("expected error when tx begin fails, got nil")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet sqlmock expectations: %v", err)
	}
}

func TestReconcilePayment_CommitError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	SetMigration038Active(true)
	defer SetMigration038Active(false)

	rawResponse := `{"status":true,"data":{"status":"success","amount":5200000,"currency":"NGN","fees":85000}}`
	handler := &PaymentHandler{DB: db, PaystackService: &stubPaystack{
		status:   "success",
		amount:   5200000,
		currency: "NGN",
		raw:      rawResponse,
	}}
	payment := models.Payment{
		ID:               110,
		AmountPaid:       52000,
		PaymentReference: "RCCU-TEST-110",
		PaymentStatus:    models.PaymentStatusPending,
	}

	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE payments\s+SET payment_status = \$1`).
		WithArgs("success", true, rawResponse, 110).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectQuery(`SELECT split_enabled, main_account_share_kobo, subaccount_share_kobo, fee_bearer FROM payment_settlements WHERE payment_id = \$1`).
		WithArgs(110).
		WillReturnRows(sqlmock.NewRows([]string{"split_enabled", "main_account_share_kobo", "subaccount_share_kobo", "fee_bearer"}).
			AddRow(true, int64(5000000), int64(200000), "subaccount"))
	mock.ExpectExec(`UPDATE payment_settlements`).
		WithArgs(int64(85000), int64(5000000), int64(115000), 110).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit().WillReturnError(errors.New("commit failed"))

	if _, err := handler.reconcilePayment(context.Background(), payment); err == nil {
		t.Fatal("expected error when tx commit fails, got nil")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet sqlmock expectations: %v", err)
	}
}

func TestReconcilePayment_NonSplitSettlementLedgerRecording(t *testing.T) {
	cases := []struct {
		name            string
		feeBearer       string
		wantMainSettled int64
	}{
		{
			name:            "school account bears gateway fee",
			feeBearer:       "account",
			wantMainSettled: 4925000, // 5,000,000 - 75,000
		},
		{
			name:            "non-account bearer keeps full main share",
			feeBearer:       "subaccount",
			wantMainSettled: 5000000,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatalf("sqlmock: %v", err)
			}
			defer db.Close()

			SetMigration038Active(true)
			defer SetMigration038Active(false)

			rawResponse := `{"status":true,"data":{"status":"success","amount":5000000,"currency":"NGN","fees":75000}}`
			handler := &PaymentHandler{DB: db, PaystackService: &stubPaystack{
				status:   "success",
				amount:   5000000,
				currency: "NGN",
				raw:      rawResponse,
			}}
			payment := models.Payment{
				ID:               111,
				AmountPaid:       50000,
				PaymentReference: "RCCU-TEST-111",
				PaymentStatus:    models.PaymentStatusPending,
			}

			mock.ExpectBegin()
			mock.ExpectExec(`UPDATE payments\s+SET payment_status = \$1`).
				WithArgs("success", true, rawResponse, 111).
				WillReturnResult(sqlmock.NewResult(1, 1))
			mock.ExpectQuery(`SELECT split_enabled, main_account_share_kobo, subaccount_share_kobo, fee_bearer FROM payment_settlements WHERE payment_id = \$1`).
				WithArgs(111).
				WillReturnRows(sqlmock.NewRows([]string{"split_enabled", "main_account_share_kobo", "subaccount_share_kobo", "fee_bearer"}).
					AddRow(false, int64(5000000), int64(0), tc.feeBearer))
			mock.ExpectExec(`UPDATE payment_settlements`).
				WithArgs(int64(75000), tc.wantMainSettled, int64(0), 111).
				WillReturnResult(sqlmock.NewResult(1, 1))
			mock.ExpectCommit()

			status, err := handler.reconcilePayment(context.Background(), payment)
			if err != nil {
				t.Fatalf("reconcilePayment error: %v", err)
			}
			if status != "success" {
				t.Errorf("status = %q, want success", status)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("unmet sqlmock expectations: %v", err)
			}
		})
	}
}

func TestReconcilePayment_FailedOrAbandonedUpdatesSettlementToFailed(t *testing.T) {
	for _, paystackStatus := range []string{"failed", "abandoned"} {
		t.Run("status="+paystackStatus, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatalf("sqlmock: %v", err)
			}
			defer db.Close()

			SetMigration038Active(true)
			defer SetMigration038Active(false)

			rawResponse := `{"status":"` + paystackStatus + `"}`
			handler := &PaymentHandler{DB: db, PaystackService: &stubPaystack{
				status:   paystackStatus,
				amount:   0,
				currency: "NGN",
				raw:      rawResponse,
			}}
			payment := models.Payment{
				ID:               112,
				AmountPaid:       52000,
				PaymentReference: "RCCU-TEST-112",
				PaymentStatus:    models.PaymentStatusPending,
			}

			mock.ExpectBegin()
			mock.ExpectExec(`UPDATE payments\s+SET payment_status = \$1`).
				WithArgs(paystackStatus, false, rawResponse, 112).
				WillReturnResult(sqlmock.NewResult(1, 1))
			mock.ExpectQuery(`SELECT split_enabled, main_account_share_kobo, subaccount_share_kobo, fee_bearer FROM payment_settlements WHERE payment_id = \$1`).
				WithArgs(112).
				WillReturnRows(sqlmock.NewRows([]string{"split_enabled", "main_account_share_kobo", "subaccount_share_kobo", "fee_bearer"}).
					AddRow(true, int64(5000000), int64(200000), "subaccount"))
			mock.ExpectExec(`UPDATE payment_settlements\s+SET settlement_status = 'failed'.*WHERE payment_id = \$1`).
				WithArgs(112).
				WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectCommit()

			status, err := handler.reconcilePayment(context.Background(), payment)
			if err != nil {
				t.Fatalf("reconcilePayment error: %v", err)
			}
			if status != paystackStatus {
				t.Errorf("status = %q, want %q", status, paystackStatus)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("unmet sqlmock expectations: %v", err)
			}
		})
	}
}

func TestReconcilePayment_WebhookRaceZeroRowsWithMigration038(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	SetMigration038Active(true)
	defer SetMigration038Active(false)

	rawResponse := `{"status":true,"data":{"status":"success","amount":5200000,"currency":"NGN","fees":85000}}`
	handler := &PaymentHandler{DB: db, PaystackService: &stubPaystack{
		status:   "success",
		amount:   5200000,
		currency: "NGN",
		raw:      rawResponse,
	}}
	payment := models.Payment{
		ID:               113,
		AmountPaid:       52000,
		PaymentReference: "RCCU-RACE-113",
		PaymentStatus:    models.PaymentStatusPending,
	}

	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE payments\s+SET payment_status = \$1`).
		WithArgs("success", true, rawResponse, 113).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(`SELECT payment_status FROM payments WHERE id = \$1`).
		WithArgs(113).
		WillReturnRows(sqlmock.NewRows([]string{"payment_status"}).AddRow("success"))
	mock.ExpectRollback()

	status, err := handler.reconcilePayment(context.Background(), payment)
	if err != nil {
		t.Fatalf("reconcilePayment race error: %v", err)
	}
	if status != "success" {
		t.Errorf("status = %q, want success", status)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet sqlmock expectations: %v", err)
	}
}

func TestReconcilePayment_LegacyNonSuccessWithoutSettlementSucceeds(t *testing.T) {
	for _, paystackStatus := range []string{"failed", "abandoned"} {
		t.Run("status="+paystackStatus, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatalf("sqlmock: %v", err)
			}
			defer db.Close()

			SetMigration038Active(true)
			defer SetMigration038Active(false)

			rawResponse := `{"status":"` + paystackStatus + `"}`
			handler := &PaymentHandler{DB: db, PaystackService: &stubPaystack{
				status:   paystackStatus,
				amount:   0,
				currency: "NGN",
				raw:      rawResponse,
			}}
			payment := models.Payment{
				ID:               114,
				AmountPaid:       50000,
				PaymentReference: "RCCU-LEGACY-114",
				PaymentStatus:    models.PaymentStatusPending,
			}

			mock.ExpectBegin()
			mock.ExpectExec(`UPDATE payments\s+SET payment_status = \$1`).
				WithArgs(paystackStatus, false, rawResponse, 114).
				WillReturnResult(sqlmock.NewResult(1, 1))
			mock.ExpectQuery(`SELECT split_enabled, main_account_share_kobo, subaccount_share_kobo, fee_bearer FROM payment_settlements WHERE payment_id = \$1`).
				WithArgs(114).
				WillReturnError(sql.ErrNoRows)
			mock.ExpectQuery(`SELECT config_version FROM payments WHERE id = \$1`).
				WithArgs(114).
				WillReturnRows(sqlmock.NewRows([]string{"config_version"}).AddRow("legacy"))
			mock.ExpectCommit()

			status, err := handler.reconcilePayment(context.Background(), payment)
			if err != nil {
				t.Fatalf("expected legacy %s payment to reconcile without settlement record, got: %v", paystackStatus, err)
			}
			if status != paystackStatus {
				t.Errorf("status = %q, want %q", status, paystackStatus)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("unmet sqlmock expectations: %v", err)
			}
		})
	}
}

func TestReconcilePayment_NonLegacyMissingSettlementNonSuccessRollsBack(t *testing.T) {
	for _, paystackStatus := range []string{"failed", "abandoned"} {
		t.Run("status="+paystackStatus, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatalf("sqlmock: %v", err)
			}
			defer db.Close()

			SetMigration038Active(true)
			defer SetMigration038Active(false)

			rawResponse := `{"status":"` + paystackStatus + `"}`
			handler := &PaymentHandler{DB: db, PaystackService: &stubPaystack{
				status:   paystackStatus,
				amount:   0,
				currency: "NGN",
				raw:      rawResponse,
			}}
			payment := models.Payment{
				ID:               115,
				AmountPaid:       52000,
				PaymentReference: "RCCU-TEST-115",
				PaymentStatus:    models.PaymentStatusPending,
			}

			mock.ExpectBegin()
			mock.ExpectExec(`UPDATE payments\s+SET payment_status = \$1`).
				WithArgs(paystackStatus, false, rawResponse, 115).
				WillReturnResult(sqlmock.NewResult(1, 1))
			mock.ExpectQuery(`SELECT split_enabled, main_account_share_kobo, subaccount_share_kobo, fee_bearer FROM payment_settlements WHERE payment_id = \$1`).
				WithArgs(115).
				WillReturnError(sql.ErrNoRows)
			mock.ExpectQuery(`SELECT config_version FROM payments WHERE id = \$1`).
				WithArgs(115).
				WillReturnRows(sqlmock.NewRows([]string{"config_version"}).AddRow("2026.11.v1-dev"))
			mock.ExpectRollback()

			if _, err := handler.reconcilePayment(context.Background(), payment); err == nil {
				t.Fatalf("expected error for non-legacy %s payment missing settlement row", paystackStatus)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("unmet sqlmock expectations: %v", err)
			}
		})
	}
}

func TestReconcilePayment_MissingSettlementNullOrEmptyConfigVersionFailsClosed(t *testing.T) {
	cases := []struct {
		name  string
		value interface{}
	}{
		{name: "NULL config_version", value: nil},
		{name: "empty config_version", value: ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatalf("sqlmock: %v", err)
			}
			defer db.Close()

			SetMigration038Active(true)
			defer SetMigration038Active(false)

			rawResponse := `{"status":true,"data":{"status":"success","amount":5200000,"currency":"NGN","fees":85000}}`
			handler := &PaymentHandler{DB: db, PaystackService: &stubPaystack{
				status:   "success",
				amount:   5200000,
				currency: "NGN",
				raw:      rawResponse,
			}}
			payment := models.Payment{
				ID:               116,
				AmountPaid:       52000,
				PaymentReference: "RCCU-TEST-116",
				PaymentStatus:    models.PaymentStatusPending,
			}

			mock.ExpectBegin()
			mock.ExpectExec(`UPDATE payments\s+SET payment_status = \$1`).
				WithArgs("success", true, rawResponse, 116).
				WillReturnResult(sqlmock.NewResult(1, 1))
			mock.ExpectQuery(`SELECT split_enabled, main_account_share_kobo, subaccount_share_kobo, fee_bearer FROM payment_settlements WHERE payment_id = \$1`).
				WithArgs(116).
				WillReturnError(sql.ErrNoRows)
			mock.ExpectQuery(`SELECT config_version FROM payments WHERE id = \$1`).
				WithArgs(116).
				WillReturnRows(sqlmock.NewRows([]string{"config_version"}).AddRow(tc.value))
			mock.ExpectRollback()

			if _, err := handler.reconcilePayment(context.Background(), payment); err == nil {
				t.Fatalf("expected missing settlement with %s to fail closed", tc.name)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("unmet sqlmock expectations: %v", err)
			}
		})
	}
}

func TestReconcilePayment_FailedOrAbandonedSettlementUpdateSQLErrorRollsBack(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	SetMigration038Active(true)
	defer SetMigration038Active(false)

	rawResponse := `{"status":"failed"}`
	handler := &PaymentHandler{DB: db, PaystackService: &stubPaystack{
		status:   "failed",
		amount:   0,
		currency: "NGN",
		raw:      rawResponse,
	}}
	payment := models.Payment{
		ID:               117,
		AmountPaid:       52000,
		PaymentReference: "RCCU-TEST-117",
		PaymentStatus:    models.PaymentStatusPending,
	}

	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE payments\s+SET payment_status = \$1`).
		WithArgs("failed", false, rawResponse, 117).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectQuery(`SELECT split_enabled, main_account_share_kobo, subaccount_share_kobo, fee_bearer FROM payment_settlements WHERE payment_id = \$1`).
		WithArgs(117).
		WillReturnRows(sqlmock.NewRows([]string{"split_enabled", "main_account_share_kobo", "subaccount_share_kobo", "fee_bearer"}).
			AddRow(true, int64(5000000), int64(200000), "subaccount"))
	mock.ExpectExec(`UPDATE payment_settlements\s+SET settlement_status = 'failed'`).
		WithArgs(117).
		WillReturnError(errors.New("retire failed"))
	mock.ExpectRollback()

	if _, err := handler.reconcilePayment(context.Background(), payment); err == nil {
		t.Fatal("expected error when retiring failed/abandoned settlement fails")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet sqlmock expectations: %v", err)
	}
}

func TestReconcilePayment_PendingOrProcessingLeavesSettlementPending(t *testing.T) {
	for _, paystackStatus := range []string{"pending", "processing"} {
		t.Run("status="+paystackStatus, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatalf("sqlmock: %v", err)
			}
			defer db.Close()

			SetMigration038Active(true)
			defer SetMigration038Active(false)

			rawResponse := `{"status":"` + paystackStatus + `"}`
			handler := &PaymentHandler{DB: db, PaystackService: &stubPaystack{
				status:   paystackStatus,
				amount:   0,
				currency: "NGN",
				raw:      rawResponse,
			}}
			payment := models.Payment{
				ID:               118,
				AmountPaid:       52000,
				PaymentReference: "RCCU-TEST-118",
				PaymentStatus:    models.PaymentStatusPending,
			}

			mock.ExpectBegin()
			mock.ExpectExec(`UPDATE payments\s+SET payment_status = \$1`).
				WithArgs("pending", false, rawResponse, 118).
				WillReturnResult(sqlmock.NewResult(1, 1))
			mock.ExpectQuery(`SELECT split_enabled, main_account_share_kobo, subaccount_share_kobo, fee_bearer FROM payment_settlements WHERE payment_id = \$1`).
				WithArgs(118).
				WillReturnRows(sqlmock.NewRows([]string{"split_enabled", "main_account_share_kobo", "subaccount_share_kobo", "fee_bearer"}).
					AddRow(true, int64(5000000), int64(200000), "subaccount"))
			mock.ExpectCommit()

			status, err := handler.reconcilePayment(context.Background(), payment)
			if err != nil {
				t.Fatalf("reconcilePayment %s error: %v", paystackStatus, err)
			}
			if status != models.PaymentStatusPending {
				t.Errorf("status = %q, want pending", status)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("unmet sqlmock expectations: %v", err)
			}
		})
	}
}

func TestInitializePayment_ScopeLockErrorRollsBackAndSkipsPaystack(t *testing.T) {
	setupTestSplitConfig(t)
	SetMigration038Active(true)
	t.Cleanup(func() { SetMigration038Active(false) })

	paystack := &stubPaystack{authorizationURL: "https://checkout.paystack.com/should-not-run"}
	handler, mock := newInitializePaymentHandler(t, paystack)

	expectInitializeLookups(mock, "11", 50000, 0)
	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_advisory_xact_lock\(hashtextextended\(\$1, 0\)\)`).
		WithArgs("pay_init:11:1:2:tuition").
		WillReturnError(errors.New("lock failed"))
	mock.ExpectRollback()

	rec := httptest.NewRecorder()
	handler.InitializePayment(rec, payNowRequest(t, "11"))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500: %s", rec.Code, rec.Body.String())
	}
	if paystack.initCalls != 0 || paystack.splitCalls != 0 {
		t.Errorf("Paystack called unexpectedly: initCalls=%d splitCalls=%d", paystack.initCalls, paystack.splitCalls)
	}
}

func TestReconcilePayment_SplitAccountBearerDeductsFromMainAccount(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	SetMigration038Active(true)
	defer SetMigration038Active(false)

	rawResponse := `{"status":true,"data":{"status":"success","amount":5200000,"currency":"NGN","fees":85000}}`
	handler := &PaymentHandler{DB: db, PaystackService: &stubPaystack{
		status:   "success",
		amount:   5200000,
		currency: "NGN",
		raw:      rawResponse,
	}}
	payment := models.Payment{
		ID:               119,
		AmountPaid:       52000,
		PaymentReference: "RCCU-SPLIT-ACCT-119",
		PaymentStatus:    models.PaymentStatusPending,
	}

	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE payments\s+SET payment_status = \$1`).
		WithArgs("success", true, rawResponse, 119).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectQuery(`SELECT split_enabled, main_account_share_kobo, subaccount_share_kobo, fee_bearer FROM payment_settlements WHERE payment_id = \$1`).
		WithArgs(119).
		WillReturnRows(sqlmock.NewRows([]string{"split_enabled", "main_account_share_kobo", "subaccount_share_kobo", "fee_bearer"}).
			AddRow(true, int64(5000000), int64(200000), "account"))
	mock.ExpectExec(`UPDATE payment_settlements`).
		WithArgs(int64(85000), int64(4915000), int64(200000), 119).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	status, err := handler.reconcilePayment(context.Background(), payment)
	if err != nil {
		t.Fatalf("reconcilePayment error: %v", err)
	}
	if status != "success" {
		t.Errorf("status = %q, want success", status)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet sqlmock expectations: %v", err)
	}
}

func TestReconcilePayment_SplitSubaccountFeeExceedsSubShareClampsZero(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	SetMigration038Active(true)
	defer SetMigration038Active(false)

	rawResponse := `{"status":true,"data":{"status":"success","amount":5200000,"currency":"NGN","fees":250000}}`
	handler := &PaymentHandler{DB: db, PaystackService: &stubPaystack{
		status:   "success",
		amount:   5200000,
		currency: "NGN",
		raw:      rawResponse,
	}}
	payment := models.Payment{
		ID:               120,
		AmountPaid:       52000,
		PaymentReference: "RCCU-SPLIT-CLAMP-120",
		PaymentStatus:    models.PaymentStatusPending,
	}

	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE payments\s+SET payment_status = \$1`).
		WithArgs("success", true, rawResponse, 120).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectQuery(`SELECT split_enabled, main_account_share_kobo, subaccount_share_kobo, fee_bearer FROM payment_settlements WHERE payment_id = \$1`).
		WithArgs(120).
		WillReturnRows(sqlmock.NewRows([]string{"split_enabled", "main_account_share_kobo", "subaccount_share_kobo", "fee_bearer"}).
			AddRow(true, int64(5000000), int64(200000), "subaccount"))
	mock.ExpectExec(`UPDATE payment_settlements`).
		WithArgs(int64(250000), int64(5000000), int64(0), 120).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	status, err := handler.reconcilePayment(context.Background(), payment)
	if err != nil {
		t.Fatalf("reconcilePayment error: %v", err)
	}
	if status != "success" {
		t.Errorf("status = %q, want success", status)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet sqlmock expectations: %v", err)
	}
}

func TestGetOutstandingFees_ChargeCalculationErrorFailsClosed(t *testing.T) {
	origConfig := config.ActivePaymentConfig
	t.Cleanup(func() { config.ActivePaymentConfig = origConfig })
	config.ActivePaymentConfig = config.PaymentConfiguration{
		Version:          "bad-mode-test",
		GlobalEnabled:    true,
		DefaultBearer:    config.BearerChargesSubaccount,
		ZeroChargePolicy: config.ZeroChargeRejectOnlinePayment,
		GlobalCharges: []config.AdditionalChargeRule{
			{
				ID:      "broken_rule",
				Name:    "Broken Rule",
				Enabled: true,
				Mode:    config.ChargeCalculationMode("UNSUPPORTED_MODE"),
			},
		},
	}

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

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
		WillReturnRows(sqlmock.NewRows([]string{"fee_type", "amount"}).AddRow("Tuition", 50000.0))
	mock.ExpectQuery(`approval_status = 'approved'`).
		WithArgs(11, 1, 2, "Tuition").
		WillReturnRows(sqlmock.NewRows([]string{"coalesce"}).AddRow(0.0))
	mock.ExpectQuery(`approval_status = 'pending'`).
		WithArgs(11, 1, 2, "Tuition").
		WillReturnRows(sqlmock.NewRows([]string{"coalesce"}).AddRow(0.0))

	req := middleware.WithIdentity(httptest.NewRequest(http.MethodGet, "/payment/outstanding", nil), "11", "student")
	rec := httptest.NewRecorder()
	(&PaymentHandler{DB: db}).GetOutstandingFees(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GetOutstandingFees status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		Fees []struct {
			CanProceedOnline bool   `json:"can_proceed_online"`
			RejectionReason  string `json:"rejection_reason"`
		} `json:"fees"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(resp.Fees) != 1 {
		t.Fatalf("len(fees) = %d, want 1", len(resp.Fees))
	}
	if resp.Fees[0].CanProceedOnline {
		t.Fatal("expected CanProceedOnline=false when CalculatePaymentCharges errors")
	}
	if resp.Fees[0].RejectionReason == "" {
		t.Fatal("expected safe non-empty RejectionReason")
	}
	if strings.Contains(resp.Fees[0].RejectionReason, "UNSUPPORTED_MODE") {
		t.Errorf("RejectionReason exposed internal rule mode: %q", resp.Fees[0].RejectionReason)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet sqlmock expectations: %v", err)
	}
}

type blockingPaystack struct {
	mu      sync.Mutex
	calls   int
	started chan struct{}
	release chan struct{}
	blockOn string
}

func (b *blockingPaystack) InitializeTransaction(email string, amountKobo int64, reference string, callbackURL string, metadata map[string]interface{}) (string, string, error) {
	b.mu.Lock()
	b.calls++
	b.mu.Unlock()
	if email == b.blockOn {
		close(b.started)
		<-b.release
	}
	return "https://checkout.paystack.com/" + reference, "access-" + reference, nil
}

func (b *blockingPaystack) InitializeSplitTransaction(email string, amountKobo int64, reference string, callbackURL string, subaccount string, transactionChargeKobo int64, bearer string, metadata map[string]interface{}) (string, string, error) {
	return b.InitializeTransaction(email, amountKobo, reference, callbackURL, metadata)
}

func (b *blockingPaystack) VerifyTransaction(reference string) (string, int64, string, string, error) {
	return "success", 0, "NGN", `{}`, nil
}

func TestInitializePayment_ConcurrentSameScopeBlockedUnrelatedAllowed(t *testing.T) {
	t.Setenv("APP_BASE_URL", "https://richsteve.example")
	t.Setenv("PAYSTACK_SECRET_KEY", testPaystackSecret)
	t.Setenv("PAYSTACK_PUBLIC_KEY", "pk_test_not_a_real_key")
	t.Setenv("PAYMENT_SPLIT_ENABLED", "false")
	t.Setenv("PAYSTACK_CHARGES_SUBACCOUNT", "")
	SetMigration038Active(false)

	origConfig := config.ActivePaymentConfig
	t.Cleanup(func() { config.ActivePaymentConfig = origConfig })
	config.ActivePaymentConfig = config.PaymentConfiguration{
		Version:          "concurrent-test",
		GlobalEnabled:    false,
		DefaultBearer:    config.BearerChargesSubaccount,
		ZeroChargePolicy: config.ZeroChargeRejectOnlinePayment,
	}

	ps := &blockingPaystack{
		started: make(chan struct{}),
		release: make(chan struct{}),
		blockOn: "ada@example.com",
	}

	// Handler 1 (student 11, tuition) blocks during Paystack init.
	db1, mock1, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock1: %v", err)
	}
	defer db1.Close()
	expectInitializeLookups(mock1, "11", 25000, 0)
	expectPendingAttemptRetired(mock1, 11)
	expectPendingAttemptInserted(mock1, 11, 25000)
	h1 := &PaymentHandler{DB: db1, PaystackService: ps}

	// Duplicate concurrent handler for the same student 11 + tuition (expects student/session/term lookups only before 409).
	dbDup, mockDup, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmockDup: %v", err)
	}
	defer dbDup.Close()
	mockDup.ExpectQuery(`FROM students WHERE id = \$1 AND status = 'active'`).
		WithArgs("11").
		WillReturnRows(sqlmock.NewRows([]string{"id", "full_name", "email", "class", "reg_number"}).
			AddRow(11, "Ada Okoro", "ada@example.com", "JSS 1", "RC-011"))
	mockDup.ExpectQuery(`FROM academic_sessions WHERE status = 'active'`).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).AddRow(1, "2025/2026"))
	mockDup.ExpectQuery(`FROM terms WHERE session_id = \$1 AND status = 'active'`).
		WithArgs(1).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).AddRow(2, "First Term"))
	hDup := &PaymentHandler{DB: dbDup, PaystackService: ps}

	// Unrelated student 12 handler runs concurrently without blocking on student 11.
	db2, mock2, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock2: %v", err)
	}
	defer db2.Close()
	mock2.ExpectQuery(`FROM students WHERE id = \$1 AND status = 'active'`).
		WithArgs("12").
		WillReturnRows(sqlmock.NewRows([]string{"id", "full_name", "email", "class", "reg_number"}).
			AddRow(12, "Bisi Ade", "bisi@example.com", "JSS 1", "RC-012"))
	mock2.ExpectQuery(`FROM academic_sessions WHERE status = 'active'`).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).AddRow(1, "2025/2026"))
	mock2.ExpectQuery(`FROM terms WHERE session_id = \$1 AND status = 'active'`).
		WithArgs(1).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).AddRow(2, "First Term"))
	mock2.ExpectQuery(`FROM fee_structures fs`).
		WithArgs("JSS 1", 1, 2, "tuition").
		WillReturnRows(sqlmock.NewRows([]string{"amount"}).AddRow(25000.0))
	mock2.ExpectQuery(`SELECT COALESCE\(SUM\(amount_paid\), 0\) FROM payments .*approval_status = 'approved'`).
		WithArgs(12, 1, 2, "tuition").
		WillReturnRows(sqlmock.NewRows([]string{"coalesce"}).AddRow(0.0))
	mock2.ExpectQuery(`SELECT COALESCE\(SUM\(amount_paid\), 0\) FROM payments .*approval_status = 'pending'`).
		WithArgs(12, 1, 2, "tuition").
		WillReturnRows(sqlmock.NewRows([]string{"coalesce"}).AddRow(0.0))
	expectPendingAttemptRetired(mock2, 12)
	captured12 := new(string)
	mock2.ExpectExec(`INSERT INTO payments`).
		WithArgs(12, "RC-012", "JSS 1", "Bisi Ade", "Bisi Ade", 25000.0,
			captureString{into: captured12}, "tuition", 1, 2).
		WillReturnResult(sqlmock.NewResult(2, 1))
	mock2.ExpectCommit()
	h2 := &PaymentHandler{DB: db2, PaystackService: ps}

	rec1 := httptest.NewRecorder()
	done1 := make(chan struct{})
	go func() {
		defer close(done1)
		h1.InitializePayment(rec1, payNowRequest(t, "11"))
	}()

	select {
	case <-ps.started:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for first initialization to reach Paystack")
	}

	// Same student + same fee must immediately fail with 409 Conflict.
	recDup := httptest.NewRecorder()
	hDup.InitializePayment(recDup, payNowRequest(t, "11"))
	if recDup.Code != http.StatusConflict {
		close(ps.release)
		<-done1
		t.Fatalf("concurrent duplicate InitializePayment status = %d, want 409 Conflict: %s", recDup.Code, recDup.Body.String())
	}

	// Unrelated student 12 must finish promptly while student 11 is still blocked on Paystack.
	rec2 := httptest.NewRecorder()
	done2 := make(chan struct{})
	go func() {
		defer close(done2)
		h2.InitializePayment(rec2, payNowRequest(t, "12"))
	}()
	select {
	case <-done2:
	case <-time.After(2 * time.Second):
		close(ps.release)
		<-done1
		t.Fatal("unrelated student 12 was unexpectedly blocked by student 11's initialization lock")
	}
	if rec2.Code != http.StatusOK {
		close(ps.release)
		<-done1
		t.Fatalf("unrelated student 12 status = %d, want 200: %s", rec2.Code, rec2.Body.String())
	}

	// Release student 11 and confirm lock cleans up cleanly for subsequent attempts.
	close(ps.release)
	<-done1
	if rec1.Code != http.StatusOK {
		t.Fatalf("first InitializePayment status = %d, want 200: %s", rec1.Code, rec1.Body.String())
	}

	ps.mu.Lock()
	totalPaystackCalls := ps.calls
	ps.mu.Unlock()
	if totalPaystackCalls != 2 {
		t.Errorf("Paystack calls = %d, want 2 (1 for student 11 + 1 for student 12, duplicate rejected)", totalPaystackCalls)
	}

	if err := mock1.ExpectationsWereMet(); err != nil {
		t.Errorf("mock1 unmet expectations: %v", err)
	}
	if err := mockDup.ExpectationsWereMet(); err != nil {
		t.Errorf("mockDup unmet expectations: %v", err)
	}
	if err := mock2.ExpectationsWereMet(); err != nil {
		t.Errorf("mock2 unmet expectations: %v", err)
	}
}

package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"school-backend/config"
	"school-backend/models"
	"testing"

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
	if resp["error"] == "" {
		t.Errorf("expected rejection error explanation")
	}

	// No transaction must have been initialized with Paystack
	if paystack.initCalls != 0 {
		t.Errorf("Paystack was called %d times; expected 0 calls for rejected payment", paystack.initCalls)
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

	// 1. UPDATE payments
	mock.ExpectExec(`UPDATE payments\s+SET payment_status = \$1`).
		WithArgs("success", true, rawResponse, 101).
		WillReturnResult(sqlmock.NewResult(1, 1))

	// 2. Query payment_settlements
	mock.ExpectQuery(`SELECT split_enabled, main_account_share_kobo, subaccount_share_kobo, fee_bearer FROM payment_settlements WHERE payment_reference = \$1`).
		WithArgs("RCCU-TEST-101").
		WillReturnRows(sqlmock.NewRows([]string{"split_enabled", "main_account_share_kobo", "subaccount_share_kobo", "fee_bearer"}).
			AddRow(true, int64(5000000), int64(200000), "subaccount"))

	// 3. Update payment_settlements with net allocations:
	// actualFee = 85,000 kobo (₦850)
	// actualMainSettled = 5,000,000 kobo (₦50,000 - 100% of principal)
	// actualSubSettled = 200,000 - 85,000 = 115,000 kobo (₦1,150)
	mock.ExpectExec(`UPDATE payment_settlements\s+SET actual_gateway_fee_kobo = \$1,\s+actual_main_settled_kobo = \$2,\s+actual_sub_settled_kobo = \$3,\s+settlement_status = 'settled'`).
		WithArgs(int64(85000), int64(5000000), int64(115000), "RCCU-TEST-101").
		WillReturnResult(sqlmock.NewResult(1, 1))

	status, err := handler.reconcilePayment(payment)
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

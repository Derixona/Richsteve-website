package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"school-backend/services"

	"github.com/gorilla/mux"
)

func newRefundTestRouter(h *PaymentHandler) *mux.Router {
	router := mux.NewRouter()
	router.HandleFunc("/admin/payments/refunds", h.ListRefundCases).Methods("GET")
	router.HandleFunc("/admin/payments/refunds", h.CreateRefundCase).Methods("POST")
	router.HandleFunc("/admin/payments/refunds/reconciliation", h.GetRefundReconciliationStatus).Methods("GET")
	router.HandleFunc("/admin/payments/refunds/audit", h.GetRefundAuditHistory).Methods("GET")
	router.HandleFunc("/admin/payments/refunds/{id:[0-9]+}", h.GetRefundCaseDetail).Methods("GET")
	router.HandleFunc("/admin/payments/refunds/{id:[0-9]+}/transition", h.TransitionRefundCase).Methods("POST", "PUT")
	router.HandleFunc("/admin/payments/refunds/{id:[0-9]+}/tranches", h.RecordRefundTranche).Methods("POST")
	router.HandleFunc("/admin/payments/refunds/{id:[0-9]+}/events", h.GetRefundCaseEvents).Methods("GET")
	router.HandleFunc("/admin/payments/refunds/{id:[0-9]+}/tranches", h.GetRefundCaseTranches).Methods("GET")
	router.HandleFunc("/admin/payments/refunds/{id:[0-9]+}/provider-verification", h.GetRefundProviderVerification).Methods("GET")
	return router
}

func doRefundJSON(t *testing.T, router *mux.Router, method, path string, body interface{}) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req := withRoleContext(httptest.NewRequest(method, path, &buf), "main-admin-1", "admin")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestRefundLifecycleAndAudit_PostgreSQL(t *testing.T) {
	orig038 := isMigration038Applied(nil)
	orig039 := isMigration039Applied(nil)
	orig040 := isMigration040Applied(nil)
	SetMigration038Active(true)
	SetMigration039Active(true)
	SetMigration040Active(true)
	t.Cleanup(func() {
		SetMigration038Active(orig038)
		SetMigration039Active(orig039)
		SetMigration040Active(orig040)
	})

	fx := setupLifecyclePGFixture(t)

	// Seed a verified Category A settled payment (50,000 NGN principal + 2,500 NGN charges = 52,500 NGN gross).
	var verifiedPaymentID int64
	if err := fx.poolA.QueryRow(`
		INSERT INTO payments (
			student_id, academic_session_id, term_id, fee_type,
			amount_paid, principal_kobo, total_charges_kobo, gross_amount_kobo,
			config_version, payment_status, approval_status,
			allocated_principal_kobo, principal_allocation_status,
			payment_reference, payment_method
		) VALUES (
			$1, $2, $3, 'tuition',
			525.00, 50000, 2500, 52500,
			'v1', 'success', 'rejected',
			0, 'rejected_no_allocation',
			'RCCU-REFUND-CAT-A', 'paystack'
		) RETURNING id
	`, fx.student1, fx.sessionID, fx.termID).Scan(&verifiedPaymentID); err != nil {
		t.Fatalf("insert Category A payment: %v", err)
	}

	// Seed an unclassified Category C legacy settled payment (300.00 NGN = 30,000 kobo).
	var legacyPaymentID int64
	if err := fx.poolA.QueryRow(`
		INSERT INTO payments (
			student_id, academic_session_id, term_id, fee_type,
			amount_paid, principal_kobo, total_charges_kobo, gross_amount_kobo,
			config_version, payment_status, approval_status,
			allocated_principal_kobo, principal_allocation_status, manual_review_reason,
			payment_reference, payment_method
		) VALUES (
			$1, $2, $3, 'tuition',
			300.00, 0, 0, 30000,
			'legacy', 'success', 'pending',
			0, 'manual_reconciliation_required', 'legacy_gross_without_principal_breakdown',
			'RCCU-REFUND-CAT-C', 'paystack'
		) RETURNING id
	`, fx.student2, fx.sessionID, fx.termID).Scan(&legacyPaymentID); err != nil {
		t.Fatalf("insert Category C payment: %v", err)
	}

	hash1 := strings.Repeat("1", 64)
	hash2 := strings.Repeat("2", 64)
	stub := &stubRefundPaystack{
		refundByID: map[int64]*services.PaystackRefundVerification{
			7001: {
				ProviderRefundID:     7001,
				ProviderRefundRef:    "PS-RF-7001",
				TransactionReference: "RCCU-REFUND-CAT-A",
				Status:               "processed",
				AmountKobo:           30000,
				Currency:             "NGN",
				VerifiedAt:           time.Now().UTC(),
				VerificationSource:   "paystack_refund_fetch",
				PayloadHash:          hash1,
			},
			7002: {
				ProviderRefundID:     7002,
				ProviderRefundRef:    "PS-RF-7002",
				TransactionReference: "RCCU-REFUND-CAT-A",
				Status:               "processed",
				AmountKobo:           22500,
				Currency:             "NGN",
				VerifiedAt:           time.Now().UTC(),
				VerificationSource:   "paystack_refund_fetch",
				PayloadHash:          hash2,
			},
		},
		refundList: []services.PaystackRefundVerification{
			{
				ProviderRefundID:     7001,
				ProviderRefundRef:    "PS-RF-7001",
				TransactionReference: "RCCU-REFUND-CAT-A",
				Status:               "processed",
				AmountKobo:           30000,
				Currency:             "NGN",
				VerifiedAt:           time.Now().UTC(),
				VerificationSource:   "paystack_refund_fetch",
				PayloadHash:          hash1,
			},
		},
	}

	h := &PaymentHandler{DB: fx.poolA, PaystackService: stub}
	router := newRefundTestRouter(h)

	// 1. Category C must reject caller-supplied principal/charges split (never invent split).
	recCatCSplit := doRefundJSON(t, router, "POST", "/admin/payments/refunds", map[string]interface{}{
		"payment_id":            legacyPaymentID,
		"case_type":             "excess_overpayment",
		"refund_amount_kobo":    30000,
		"principal_refund_kobo": 25000,
		"charges_refund_kobo":   5000,
		"reason":                "attempt split on legacy",
	})
	if recCatCSplit.Code != http.StatusConflict {
		t.Fatalf("Category C split should be 409, got %d (%s)", recCatCSplit.Code, recCatCSplit.Body.String())
	}

	// Category C without split creates unclassified_legacy case in manual_review_required.
	recCatC := doRefundJSON(t, router, "POST", "/admin/payments/refunds", map[string]interface{}{
		"payment_id": legacyPaymentID,
		"case_type":  "excess_overpayment",
		"reason":     "legacy excess",
	})
	if recCatC.Code != http.StatusCreated {
		t.Fatalf("Category C create expected 201, got %d (%s)", recCatC.Code, recCatC.Body.String())
	}
	var catCResp map[string]interface{}
	json.Unmarshal(recCatC.Body.Bytes(), &catCResp)
	if catCResp["split_classification"] != "unclassified_legacy" || catCResp["status"] != "manual_review_required" {
		t.Fatalf("unexpected Category C response: %+v", catCResp)
	}

	// 2. Category A create + idempotent replay.
	recCreate := doRefundJSON(t, router, "POST", "/admin/payments/refunds", map[string]interface{}{
		"payment_id": verifiedPaymentID,
		"case_type":  "rejected_settled_payment",
		"reason":     "rejected settled payment refund",
	})
	if recCreate.Code != http.StatusCreated {
		t.Fatalf("Category A create expected 201, got %d (%s)", recCreate.Code, recCreate.Body.String())
	}
	var createResp map[string]interface{}
	json.Unmarshal(recCreate.Body.Bytes(), &createResp)
	caseID := int64(createResp["refund_case_id"].(float64))

	// Replay same active case -> 200 replayed_existing=true.
	recReplay := doRefundJSON(t, router, "POST", "/admin/payments/refunds", map[string]interface{}{
		"payment_id": verifiedPaymentID,
		"case_type":  "rejected_settled_payment",
		"reason":     "rejected settled payment refund",
	})
	if recReplay.Code != http.StatusOK {
		t.Fatalf("expected 200 on replay, got %d (%s)", recReplay.Code, recReplay.Body.String())
	}
	var replayResp map[string]interface{}
	json.Unmarshal(recReplay.Body.Bytes(), &replayResp)
	if replayResp["replayed_existing"] != true || int64(replayResp["refund_case_id"].(float64)) != caseID {
		t.Fatalf("unexpected replay response: %+v", replayResp)
	}

	// 3. Transition: manual_review_required -> refund_requested -> refund_processing.
	recT1 := doRefundJSON(t, router, "POST", fmt.Sprintf("/admin/payments/refunds/%d/transition", caseID), map[string]interface{}{
		"expected_from_status": "manual_review_required",
		"to_status":            "refund_requested",
		"note":                 "approved for refund",
	})
	if recT1.Code != http.StatusOK {
		t.Fatalf("transition to refund_requested failed: %d (%s)", recT1.Code, recT1.Body.String())
	}
	recT2 := doRefundJSON(t, router, "POST", fmt.Sprintf("/admin/payments/refunds/%d/transition", caseID), map[string]interface{}{
		"expected_from_status": "refund_requested",
		"to_status":            "refund_processing",
		"note":                 "processing in Paystack dashboard",
	})
	if recT2.Code != http.StatusOK {
		t.Fatalf("transition to refund_processing failed: %d (%s)", recT2.Code, recT2.Body.String())
	}

	// 4. Partial tranche 1: submit 30,000 kobo, verify terminal closure is blocked while submitted tranche is unresolved.
	recSub1 := doRefundJSON(t, router, "POST", fmt.Sprintf("/admin/payments/refunds/%d/tranches", caseID), map[string]interface{}{
		"event_type":                "tranche_submitted",
		"tranche_key":               "tr-1",
		"tranche_amount_kobo":       30000,
		"operation_idempotency_key": "op-1",
		"event_idempotency_key":     "ev-sub-1",
		"note":                      "submitted tranche 1",
	})
	if recSub1.Code != http.StatusCreated {
		t.Fatalf("tranche_submitted 1 failed: %d (%s)", recSub1.Code, recSub1.Body.String())
	}

	recEarlyClose := doRefundJSON(t, router, "POST", fmt.Sprintf("/admin/payments/refunds/%d/transition", caseID), map[string]interface{}{
		"expected_from_status": "refund_processing",
		"to_status":            "refund_confirmed",
		"note":                 "premature close",
	})
	if recEarlyClose.Code != http.StatusConflict {
		t.Fatalf("expected 409 closing while submitted tranche unresolved, got %d (%s)", recEarlyClose.Code, recEarlyClose.Body.String())
	}

	// Confirm tranche 1 (30,000 kobo) with Paystack verification + idempotent replay.
	conf1Body := map[string]interface{}{
		"event_type":                "tranche_confirmed",
		"tranche_key":               "tr-1",
		"tranche_amount_kobo":       30000,
		"operation_idempotency_key": "op-1",
		"event_idempotency_key":     "ev-conf-1",
		"provider_refund_id":        7001,
		"note":                      "confirmed tranche 1",
	}
	recConf1 := doRefundJSON(t, router, "POST", fmt.Sprintf("/admin/payments/refunds/%d/tranches", caseID), conf1Body)
	if recConf1.Code != http.StatusCreated {
		t.Fatalf("tranche_confirmed 1 failed: %d (%s)", recConf1.Code, recConf1.Body.String())
	}
	recConf1Replay := doRefundJSON(t, router, "POST", fmt.Sprintf("/admin/payments/refunds/%d/tranches", caseID), conf1Body)
	if recConf1Replay.Code != http.StatusOK {
		t.Fatalf("tranche_confirmed 1 replay failed: %d (%s)", recConf1Replay.Code, recConf1Replay.Body.String())
	}
	var conf1ReplayResp map[string]interface{}
	json.Unmarshal(recConf1Replay.Body.Bytes(), &conf1ReplayResp)
	if conf1ReplayResp["replayed"] != true || int64(conf1ReplayResp["cumulative_refunded_kobo"].(float64)) != 30000 {
		t.Fatalf("unexpected tranche_confirmed replay response: %+v", conf1ReplayResp)
	}

	// 5. Partial tranche 2: submit -> retry -> fail (op-2) -> new op-2-b submit -> confirm (22,500 kobo) with auto_confirm_case=true.
	for _, ev := range []map[string]interface{}{
		{
			"event_type":                "tranche_submitted",
			"tranche_key":               "tr-2",
			"tranche_amount_kobo":       22500,
			"operation_idempotency_key": "op-2",
			"event_idempotency_key":     "ev-sub-2",
		},
		{
			"event_type":                "tranche_retried",
			"tranche_key":               "tr-2",
			"tranche_amount_kobo":       22500,
			"retry_attempt":             1,
			"operation_idempotency_key": "op-2",
			"event_idempotency_key":     "ev-retry-2",
		},
		{
			"event_type":                "tranche_failed",
			"tranche_key":               "tr-2",
			"tranche_amount_kobo":       22500,
			"operation_idempotency_key": "op-2",
			"event_idempotency_key":     "ev-fail-2",
			"note":                      "bank timeout",
		},
		{
			"event_type":                "tranche_submitted",
			"tranche_key":               "tr-2",
			"tranche_amount_kobo":       22500,
			"operation_idempotency_key": "op-2-b",
			"event_idempotency_key":     "ev-sub-2-b",
		},
		{
			"event_type":                "tranche_confirmed",
			"tranche_key":               "tr-2",
			"tranche_amount_kobo":       22500,
			"operation_idempotency_key": "op-2-b",
			"event_idempotency_key":     "ev-conf-2",
			"provider_refund_id":        7002,
			"auto_confirm_case":         true,
		},
	} {
		rec := doRefundJSON(t, router, "POST", fmt.Sprintf("/admin/payments/refunds/%d/tranches", caseID), ev)
		if rec.Code != http.StatusCreated {
			t.Fatalf("tranche event %v failed: %d (%s)", ev["event_type"], rec.Code, rec.Body.String())
		}
	}

	// 6. Verify detail, events, tranches, provider-verification (live=true), reconciliation, and audit endpoints.
	for _, path := range []string{
		"/admin/payments/refunds",
		fmt.Sprintf("/admin/payments/refunds/%d", caseID),
		fmt.Sprintf("/admin/payments/refunds/%d/events", caseID),
		fmt.Sprintf("/admin/payments/refunds/%d/tranches", caseID),
		fmt.Sprintf("/admin/payments/refunds/%d/provider-verification?live=true", caseID),
		"/admin/payments/refunds/reconciliation",
		fmt.Sprintf("/admin/payments/refunds/audit?refund_case_id=%d", caseID),
	} {
		rec := doRefundJSON(t, router, "GET", path, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s failed: %d (%s)", path, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "sk_live_") || strings.Contains(rec.Body.String(), "password_hashed") {
			t.Fatalf("GET %s leaked sensitive field", path)
		}
	}

	recDetail := doRefundJSON(t, router, "GET", fmt.Sprintf("/admin/payments/refunds/%d", caseID), nil)
	var detail map[string]interface{}
	json.Unmarshal(recDetail.Body.Bytes(), &detail)
	caseObj := detail["case"].(map[string]interface{})
	if caseObj["status"] != "refund_confirmed" || int64(caseObj["cumulative_refunded_kobo"].(float64)) != 52500 {
		t.Fatalf("expected refund_confirmed with 52500 kobo, got %+v", caseObj)
	}
}

func TestRefundCaseConcurrency_OneActiveCasePerPayment_PostgreSQL(t *testing.T) {
	orig040 := isMigration040Applied(nil)
	SetMigration040Active(true)
	t.Cleanup(func() { SetMigration040Active(orig040) })

	fx := setupLifecyclePGFixture(t)

	var paymentID int64
	if err := fx.poolA.QueryRow(`
		INSERT INTO payments (
			student_id, academic_session_id, term_id, fee_type,
			amount_paid, principal_kobo, total_charges_kobo, gross_amount_kobo,
			config_version, payment_status, approval_status,
			allocated_principal_kobo, principal_allocation_status,
			payment_reference, payment_method
		) VALUES (
			$1, $2, $3, 'tuition',
			500.00, 50000, 0, 50000,
			'v1', 'success', 'approved',
			50000, 'allocated_verified',
			'RCCU-REFUND-CONC-1', 'paystack'
		) RETURNING id
	`, fx.student1, fx.sessionID, fx.termID).Scan(&paymentID); err != nil {
		t.Fatalf("insert payment: %v", err)
	}

	routerA := newRefundTestRouter(&PaymentHandler{DB: fx.poolA, PaystackService: &stubRefundPaystack{}})
	routerB := newRefundTestRouter(&PaymentHandler{DB: fx.poolB, PaystackService: &stubRefundPaystack{}})

	var wg sync.WaitGroup
	codes := make([]int, 2)
	caseIDs := make([]int64, 2)

	start := make(chan struct{})
	for idx, rtr := range []*mux.Router{routerA, routerB} {
		wg.Add(1)
		go func(i int, router *mux.Router) {
			defer wg.Done()
			<-start
			rec := doRefundJSON(t, router, "POST", "/admin/payments/refunds", map[string]interface{}{
				"payment_id": paymentID,
				"case_type":  "duplicate_payment",
				"reason":     "concurrent duplicate",
			})
			codes[i] = rec.Code
			var resp map[string]interface{}
			_ = json.Unmarshal(rec.Body.Bytes(), &resp)
			if id, ok := resp["refund_case_id"].(float64); ok {
				caseIDs[i] = int64(id)
			}
		}(idx, rtr)
	}
	close(start)
	wg.Wait()

	if (codes[0] != http.StatusCreated && codes[0] != http.StatusOK) || (codes[1] != http.StatusCreated && codes[1] != http.StatusOK) {
		t.Fatalf("expected 201/200 from concurrent idempotent case creation, got %v", codes)
	}
	if caseIDs[0] == 0 || caseIDs[0] != caseIDs[1] {
		t.Fatalf("expected both workers to converge on the exact same case ID, got %v", caseIDs)
	}
}

package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"school-backend/middleware"
	"school-backend/services"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gorilla/mux"
)

type stubRefundPaystack struct {
	lifecyclePaystackStub
	refundByID    map[int64]*services.PaystackRefundVerification
	refundByIDErr error
	refundList    []services.PaystackRefundVerification
	refundListErr error
	disputeByID   map[string]*services.PaystackDisputeVerification
	disputeErr    error
}

func (s *stubRefundPaystack) FetchRefundByID(refundID int64) (*services.PaystackRefundVerification, error) {
	if s.refundByIDErr != nil {
		return nil, s.refundByIDErr
	}
	if v, ok := s.refundByID[refundID]; ok {
		return v, nil
	}
	return nil, &services.PaystackVerifyError{ReferenceNotFound: true, StatusCode: 404, Err: errors.New("not found")}
}

func (s *stubRefundPaystack) FindRefundByReference(reference string) ([]services.PaystackRefundVerification, error) {
	if s.refundListErr != nil {
		return nil, s.refundListErr
	}
	return s.refundList, nil
}

func (s *stubRefundPaystack) FetchDisputeByID(disputeID string) (*services.PaystackDisputeVerification, error) {
	if s.disputeErr != nil {
		return nil, s.disputeErr
	}
	if v, ok := s.disputeByID[disputeID]; ok {
		return v, nil
	}
	return nil, &services.PaystackVerifyError{ReferenceNotFound: true, StatusCode: 404, Err: errors.New("not found")}
}

func withRoleContext(req *http.Request, userID, role string) *http.Request {
	return middleware.WithAuthContext(req, userID, role)
}

func TestRefundEndpoints_AuthorizationAndMigration040Gate(t *testing.T) {
	orig040 := isMigration040Applied(nil)
	t.Cleanup(func() { SetMigration040Active(orig040) })

	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	h := &PaymentHandler{DB: db, PaystackService: &stubRefundPaystack{}}
	router := mux.NewRouter()
	router.HandleFunc("/admin/payments/refunds", h.ListRefundCases).Methods("GET")
	router.HandleFunc("/admin/payments/refunds", h.CreateRefundCase).Methods("POST")
	router.HandleFunc("/admin/payments/refunds/reconciliation", h.GetRefundReconciliationStatus).Methods("GET")
	router.HandleFunc("/admin/payments/refunds/audit", h.GetRefundAuditHistory).Methods("GET")
	router.HandleFunc("/admin/payments/refunds/{id:[0-9]+}", h.GetRefundCaseDetail).Methods("GET")
	router.HandleFunc("/admin/payments/refunds/{id:[0-9]+}/transition", h.TransitionRefundCase).Methods("POST")
	router.HandleFunc("/admin/payments/refunds/{id:[0-9]+}/tranches", h.RecordRefundTranche).Methods("POST")
	router.HandleFunc("/admin/payments/refunds/{id:[0-9]+}/events", h.GetRefundCaseEvents).Methods("GET")
	router.HandleFunc("/admin/payments/refunds/{id:[0-9]+}/tranches", h.GetRefundCaseTranches).Methods("GET")
	router.HandleFunc("/admin/payments/refunds/{id:[0-9]+}/provider-verification", h.GetRefundProviderVerification).Methods("GET")

	endpoints := []struct {
		method string
		path   string
		body   string
	}{
		{"GET", "/admin/payments/refunds", ""},
		{"POST", "/admin/payments/refunds", `{}`},
		{"GET", "/admin/payments/refunds/reconciliation", ""},
		{"GET", "/admin/payments/refunds/audit", ""},
		{"GET", "/admin/payments/refunds/1", ""},
		{"POST", "/admin/payments/refunds/1/transition", `{}`},
		{"POST", "/admin/payments/refunds/1/tranches", `{}`},
		{"GET", "/admin/payments/refunds/1/events", ""},
		{"GET", "/admin/payments/refunds/1/tranches", ""},
		{"GET", "/admin/payments/refunds/1/provider-verification", ""},
	}

	SetMigration040Active(true)
	for _, ep := range endpoints {
		// Unauthenticated -> 401
		req := httptest.NewRequest(ep.method, ep.path, strings.NewReader(ep.body))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s unauthenticated: expected 401, got %d (%s)", ep.method, ep.path, rec.Code, rec.Body.String())
		}

		// Non-admin roles -> 403
		for _, role := range []string{"staff", "student", "parent"} {
			req := withRoleContext(httptest.NewRequest(ep.method, ep.path, strings.NewReader(ep.body)), "user-1", role)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("%s %s role=%s: expected 403, got %d (%s)", ep.method, ep.path, role, rec.Code, rec.Body.String())
			}
		}
	}

	// Migration 040 inactive -> 409 for Main Admin
	SetMigration040Active(false)
	for _, ep := range endpoints {
		req := withRoleContext(httptest.NewRequest(ep.method, ep.path, strings.NewReader(ep.body)), "admin-1", "admin")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusConflict {
			t.Fatalf("%s %s migration040=false: expected 409, got %d (%s)", ep.method, ep.path, rec.Code, rec.Body.String())
		}
	}
}

func TestRecordRefundTranche_ProviderEvidenceValidation(t *testing.T) {
	orig040 := isMigration040Applied(nil)
	SetMigration040Active(true)
	t.Cleanup(func() { SetMigration040Active(orig040) })

	validHash := strings.Repeat("a", 64)

	cases := []struct {
		name           string
		reqBody        map[string]interface{}
		paystack       *stubRefundPaystack
		expectedStatus int
		expectedMsg    string
	}{
		{
			name: "rejects caller provider_refund_ref mismatch with Paystack",
			reqBody: map[string]interface{}{
				"event_type":                "tranche_confirmed",
				"tranche_key":               "tranche-1",
				"tranche_amount_kobo":       20000,
				"operation_idempotency_key": "op-1",
				"event_idempotency_key":     "ev-1",
				"provider_refund_id":        9001,
				"provider_refund_ref":       "FORGED_REF",
			},
			paystack: &stubRefundPaystack{
				refundByID: map[int64]*services.PaystackRefundVerification{
					9001: {
						ProviderRefundID:     9001,
						ProviderRefundRef:    "PS_REF_REAL_9001",
						TransactionReference: "RCCU-PAY-1",
						Status:               "processed",
						AmountKobo:           20000,
						Currency:             "NGN",
						VerifiedAt:           time.Now().UTC(),
						VerificationSource:   "paystack_refund_fetch",
						PayloadHash:          validHash,
					},
				},
			},
			expectedStatus: http.StatusConflict,
			expectedMsg:    "does not match authenticated Paystack refund reference",
		},
		{
			name: "rejects non-processed Paystack refund status",
			reqBody: map[string]interface{}{
				"event_type":                "tranche_confirmed",
				"tranche_key":               "tranche-1",
				"tranche_amount_kobo":       20000,
				"operation_idempotency_key": "op-1",
				"event_idempotency_key":     "ev-1",
				"provider_refund_id":        9002,
			},
			paystack: &stubRefundPaystack{
				refundByID: map[int64]*services.PaystackRefundVerification{
					9002: {
						ProviderRefundID:     9002,
						ProviderRefundRef:    "PS_REF_9002",
						TransactionReference: "RCCU-PAY-1",
						Status:               "pending",
						AmountKobo:           20000,
						Currency:             "NGN",
						VerifiedAt:           time.Now().UTC(),
						VerificationSource:   "paystack_refund_fetch",
						PayloadHash:          validHash,
					},
				},
			},
			expectedStatus: http.StatusConflict,
			expectedMsg:    `expected \"processed\"`,
		},
		{
			name: "rejects Paystack amount mismatch",
			reqBody: map[string]interface{}{
				"event_type":                "tranche_confirmed",
				"tranche_key":               "tranche-1",
				"tranche_amount_kobo":       20000,
				"operation_idempotency_key": "op-1",
				"event_idempotency_key":     "ev-1",
				"provider_refund_id":        9003,
			},
			paystack: &stubRefundPaystack{
				refundByID: map[int64]*services.PaystackRefundVerification{
					9003: {
						ProviderRefundID:     9003,
						ProviderRefundRef:    "PS_REF_9003",
						TransactionReference: "RCCU-PAY-1",
						Status:               "processed",
						AmountKobo:           15000,
						Currency:             "NGN",
						VerifiedAt:           time.Now().UTC(),
						VerificationSource:   "paystack_refund_fetch",
						PayloadHash:          validHash,
					},
				},
			},
			expectedStatus: http.StatusConflict,
			expectedMsg:    "does not match tranche amount",
		},
		{
			name: "rejects Paystack refund belonging to another payment reference",
			reqBody: map[string]interface{}{
				"event_type":                "tranche_confirmed",
				"tranche_key":               "tranche-1",
				"tranche_amount_kobo":       20000,
				"operation_idempotency_key": "op-1",
				"event_idempotency_key":     "ev-1",
				"provider_refund_id":        9004,
			},
			paystack: &stubRefundPaystack{
				refundByID: map[int64]*services.PaystackRefundVerification{
					9004: {
						ProviderRefundID:     9004,
						ProviderRefundRef:    "PS_REF_9004",
						TransactionReference: "RCCU-OTHER-PAY",
						Status:               "processed",
						AmountKobo:           20000,
						Currency:             "NGN",
						VerifiedAt:           time.Now().UTC(),
						VerificationSource:   "paystack_refund_fetch",
						PayloadHash:          validHash,
					},
				},
			},
			expectedStatus: http.StatusConflict,
			expectedMsg:    "belongs to a different payment reference",
		},
		{
			name: "rejects non-NGN Paystack refund currency",
			reqBody: map[string]interface{}{
				"event_type":                "tranche_confirmed",
				"tranche_key":               "tranche-1",
				"tranche_amount_kobo":       20000,
				"operation_idempotency_key": "op-1",
				"event_idempotency_key":     "ev-1",
				"provider_refund_id":        9005,
			},
			paystack: &stubRefundPaystack{
				refundByID: map[int64]*services.PaystackRefundVerification{
					9005: {
						ProviderRefundID:     9005,
						ProviderRefundRef:    "PS_REF_9005",
						TransactionReference: "RCCU-PAY-1",
						Status:               "processed",
						AmountKobo:           20000,
						Currency:             "USD",
						VerifiedAt:           time.Now().UTC(),
						VerificationSource:   "paystack_refund_fetch",
						PayloadHash:          validHash,
					},
				},
			},
			expectedStatus: http.StatusConflict,
			expectedMsg:    "does not match NGN",
		},
		{
			name: "maps Paystack gateway outage to 502",
			reqBody: map[string]interface{}{
				"event_type":                "tranche_confirmed",
				"tranche_key":               "tranche-1",
				"tranche_amount_kobo":       20000,
				"operation_idempotency_key": "op-1",
				"event_idempotency_key":     "ev-1",
				"provider_refund_id":        9006,
			},
			paystack: &stubRefundPaystack{
				refundByIDErr: errors.New("upstream 504"),
			},
			expectedStatus: http.StatusBadGateway,
			expectedMsg:    "Could not verify refund with Paystack",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatalf("sqlmock.New: %v", err)
			}
			defer db.Close()

			mock.ExpectQuery(`SELECT payment_id, payment_reference, refund_amount_kobo, status`).
				WithArgs(int64(42)).
				WillReturnRows(sqlmock.NewRows([]string{"payment_id", "payment_reference", "refund_amount_kobo", "status"}).
					AddRow(int64(7), "RCCU-PAY-1", int64(20000), "refund_processing"))

			h := &PaymentHandler{DB: db, PaystackService: tc.paystack}
			router := mux.NewRouter()
			router.HandleFunc("/admin/payments/refunds/{id:[0-9]+}/tranches", h.RecordRefundTranche).Methods("POST")

			raw, _ := json.Marshal(tc.reqBody)
			req := withRoleContext(httptest.NewRequest("POST", "/admin/payments/refunds/42/tranches", bytes.NewReader(raw)), "admin-1", "admin")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != tc.expectedStatus {
				t.Fatalf("expected status %d, got %d (%s)", tc.expectedStatus, rec.Code, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), tc.expectedMsg) {
				t.Fatalf("expected body to contain %q, got %s", tc.expectedMsg, rec.Body.String())
			}
		})
	}
}

func TestRecordRefundTranche_RetryAttemptValidation(t *testing.T) {
	orig040 := isMigration040Applied(nil)
	SetMigration040Active(true)
	t.Cleanup(func() { SetMigration040Active(orig040) })

	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	h := &PaymentHandler{DB: db, PaystackService: &stubRefundPaystack{}}
	router := mux.NewRouter()
	router.HandleFunc("/admin/payments/refunds/{id:[0-9]+}/tranches", h.RecordRefundTranche).Methods("POST")

	// tranche_retried without retry_attempt -> 400
	body1 := `{"event_type":"tranche_retried","tranche_key":"t1","tranche_amount_kobo":1000,"operation_idempotency_key":"op1","event_idempotency_key":"ev1"}`
	req1 := withRoleContext(httptest.NewRequest("POST", "/admin/payments/refunds/1/tranches", strings.NewReader(body1)), "admin-1", "admin")
	rec1 := httptest.NewRecorder()
	router.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when retry_attempt missing on tranche_retried, got %d (%s)", rec1.Code, rec1.Body.String())
	}

	// tranche_submitted with retry_attempt -> 400
	body2 := `{"event_type":"tranche_submitted","tranche_key":"t1","tranche_amount_kobo":1000,"retry_attempt":1,"operation_idempotency_key":"op1","event_idempotency_key":"ev1"}`
	req2 := withRoleContext(httptest.NewRequest("POST", "/admin/payments/refunds/1/tranches", strings.NewReader(body2)), "admin-1", "admin")
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when retry_attempt supplied on tranche_submitted, got %d (%s)", rec2.Code, rec2.Body.String())
	}
}

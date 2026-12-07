package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gorilla/mux"
	"school-backend/middleware"
	"school-backend/models"
	"school-backend/services"
)

func TestInitializePayment_LifecycleIdempotencyValidation(t *testing.T) {
	SetMigration039Active(true)
	t.Cleanup(func() { SetMigration039Active(false) })

	paystack := &stubPaystack{authorizationURL: "https://checkout.paystack.com/unused"}
	handler, _ := newInitializePaymentHandler(t, paystack)

	t.Run("conflicting header and body idempotency keys return 400", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/payment/initialize",
			strings.NewReader(`{"fee_type":"tuition","idempotency_key":"body-key"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "header-key")
		req = middleware.WithIdentity(req, "11", "student")

		rec := httptest.NewRecorder()
		handler.InitializePayment(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
		}
		if paystack.initCalls != 0 {
			t.Fatalf("paystack called %d times, want 0", paystack.initCalls)
		}
	})

	t.Run("oversized idempotency key returns 400", func(t *testing.T) {
		tooLong := strings.Repeat("k", 129)
		req := httptest.NewRequest(http.MethodPost, "/payment/initialize",
			strings.NewReader(`{"fee_type":"tuition"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", tooLong)
		req = middleware.WithIdentity(req, "11", "student")

		rec := httptest.NewRecorder()
		handler.InitializePayment(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
		}
		if paystack.initCalls != 0 {
			t.Fatalf("paystack called %d times, want 0", paystack.initCalls)
		}
	})
}

func TestPersistReadyCheckout_StaleRowsAffectedZeroReturns409(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	h := &PaymentHandler{DB: db}
	p := paymentInitParams{studentDBID: 11}

	mock.ExpectExec(`UPDATE payments\s+SET init_state = 'ready'`).
		WithArgs("https://checkout.paystack.com/stale", "acc-stale", int64(42), "RCCU-STALE-42").
		WillReturnResult(sqlmock.NewResult(0, 0))

	rec := httptest.NewRecorder()
	ok := h.persistReadyCheckout(context.Background(), rec, p, 42, "RCCU-STALE-42", "https://checkout.paystack.com/stale", "acc-stale")
	if ok {
		t.Fatal("expected persistReadyCheckout to return false when 0 rows updated")
	}
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409 Conflict: %s", rec.Code, rec.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestHandlePaystackInitError_ClassificationTransitions(t *testing.T) {
	t.Run("confirmed Paystack rejection transitions to init_failed and settlement failed", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock: %v", err)
		}
		defer db.Close()

		h := &PaymentHandler{DB: db}
		p := paymentInitParams{studentDBID: 11, migration038Active: true}

		mock.ExpectExec(`WITH retired AS \(\s*UPDATE payments\s+SET payment_status = 'failed',\s*init_state = 'init_failed'`).
			WithArgs(int64(51), "RCCU-REJ-51").
			WillReturnResult(sqlmock.NewResult(0, 1))

		rec := httptest.NewRecorder()
		h.handlePaystackInitError(context.Background(), rec, p, 51, "RCCU-REJ-51", &services.PaystackInitError{
			ConfirmedRejection: true,
			StatusCode:         http.StatusBadRequest,
			Err:                errors.New("invalid subaccount"),
		})
		if rec.Code != http.StatusBadGateway {
			t.Fatalf("status = %d, want 502: %s", rec.Code, rec.Body.String())
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet expectations: %v", err)
		}
	})

	t.Run("ambiguous timeout transitions to init_uncertain and preserves non-terminal abandoned", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock: %v", err)
		}
		defer db.Close()

		h := &PaymentHandler{DB: db}
		p := paymentInitParams{studentDBID: 11, migration038Active: true}

		mock.ExpectExec(`UPDATE payments\s+SET payment_status = 'abandoned',\s*init_state = 'init_uncertain'`).
			WithArgs(int64(52), "RCCU-TMO-52").
			WillReturnResult(sqlmock.NewResult(0, 1))

		rec := httptest.NewRecorder()
		h.handlePaystackInitError(context.Background(), rec, p, 52, "RCCU-TMO-52", errors.New("context deadline exceeded"))
		if rec.Code != http.StatusBadGateway {
			t.Fatalf("status = %d, want 502: %s", rec.Code, rec.Body.String())
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet expectations: %v", err)
		}
	})
}

func TestReconcilePayment_Migration039FinalizesLeaseOnSuccessAndFailed(t *testing.T) {
	SetMigration038Active(false)
	SetMigration039Active(true)
	t.Cleanup(func() { SetMigration039Active(false) })

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	rawResp := `{"status":true,"data":{"status":"success","amount":2500000,"currency":"NGN"}}`
	h := &PaymentHandler{
		DB: db,
		PaystackService: &stubPaystack{
			status:   "success",
			amount:   2500000,
			currency: "NGN",
			raw:      rawResp,
		},
	}

	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE payments\s+SET payment_status = \$1`).
		WithArgs("success", true, rawResp, 77).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE payments\s+SET init_lease_expires_at = NULL,\s+init_state = CASE`).
		WithArgs(77, "success").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	status, err := h.reconcilePayment(context.Background(), models.Payment{
		ID:               77,
		AmountPaid:       25000,
		PaymentReference: "RCCU-SUP-77",
		PaymentStatus:    models.PaymentStatusAbandoned,
	})
	if err != nil {
		t.Fatalf("reconcilePayment failed: %v", err)
	}
	if status != models.PaymentStatusSuccess {
		t.Fatalf("status = %q, want success", status)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestGenerateLeaseToken_UniqueAndCryptographic(t *testing.T) {
	seen := make(map[string]struct{}, 100)
	for i := 0; i < 100; i++ {
		tok, err := generateLeaseToken()
		if err != nil {
			t.Fatalf("generateLeaseToken: %v", err)
		}
		if len(tok) != 48 {
			t.Fatalf("token length = %d, want 48", len(tok))
		}
		if _, dup := seen[tok]; dup {
			t.Fatalf("duplicate lease token generated: %s", tok)
		}
		seen[tok] = struct{}{}
	}
}

func TestLeaseFencedMutators_Migration040(t *testing.T) {
	t.Run("persistReadyCheckout fences on init_lease_token", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock: %v", err)
		}
		defer db.Close()

		h := &PaymentHandler{DB: db}
		p := paymentInitParams{studentDBID: 11, migration040Active: true, leaseToken: "tok-1"}
		mock.ExpectExec(`UPDATE payments\s+SET init_state = 'ready'.*init_lease_token = NULL.*AND init_lease_token = \$5`).
			WithArgs("https://checkout.paystack.com/ok", "acc-ok", int64(10), "REF-10", "tok-1").
			WillReturnResult(sqlmock.NewResult(0, 0))

		rec := httptest.NewRecorder()
		if ok := h.persistReadyCheckout(context.Background(), rec, p, 10, "REF-10", "https://checkout.paystack.com/ok", "acc-ok"); ok {
			t.Fatal("expected false when stale lease token affects 0 rows")
		}
		if rec.Code != http.StatusConflict {
			t.Fatalf("status = %d, want 409", rec.Code)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet expectations: %v", err)
		}
	})

	t.Run("handlePaystackInitError fences on init_lease_token", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock: %v", err)
		}
		defer db.Close()

		h := &PaymentHandler{DB: db}
		p := paymentInitParams{studentDBID: 11, migration038Active: true, migration040Active: true, leaseToken: "tok-err"}
		mock.ExpectExec(`WITH retired AS \(.*AND init_lease_token = \$3`).
			WithArgs(int64(20), "REF-20", "tok-err").
			WillReturnResult(sqlmock.NewResult(0, 0))

		rec := httptest.NewRecorder()
		h.handlePaystackInitError(context.Background(), rec, p, 20, "REF-20", &services.PaystackInitError{
			ConfirmedRejection: true,
			StatusCode:         http.StatusBadRequest,
			Err:                errors.New("rejected"),
		})
		if rec.Code != http.StatusBadGateway {
			t.Fatalf("status = %d, want 502", rec.Code)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet expectations: %v", err)
		}
	})

	t.Run("releaseVerifyClaim and releaseVerifyClaimAsFailed fence on init_lease_token", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock: %v", err)
		}
		defer db.Close()

		h := &PaymentHandler{DB: db}
		existing := existingInitAttempt{id: 30, reference: "REF-30", leaseToken: "tok-v"}

		mock.ExpectExec(`UPDATE payments\s+SET init_lease_expires_at = .*init_lease_token = NULL.*AND init_lease_token = \$3`).
			WithArgs(30, "REF-30", "tok-v").
			WillReturnResult(sqlmock.NewResult(0, 0))
		h.releaseVerifyClaim(context.Background(), existing)

		mock.ExpectExec(`UPDATE payments\s+SET init_state = 'init_failed'.*init_lease_token = NULL.*AND init_lease_token = \$3`).
			WithArgs(30, "REF-30", "tok-v").
			WillReturnResult(sqlmock.NewResult(0, 1))
		h.releaseVerifyClaimAsFailed(context.Background(), existing)

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet expectations: %v", err)
		}
	})

	t.Run("transitionVerifiedAttempt checks RowsAffected and fences on init_lease_token", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock: %v", err)
		}
		defer db.Close()

		h := &PaymentHandler{DB: db}
		p := paymentInitParams{scopeKey: "pay_init:11:1:2:tuition", migration040Active: true, migration038Active: true}
		existing := existingInitAttempt{id: 40, reference: "REF-40", leaseToken: "tok-tr", initState: models.PaymentInitReady}

		mock.ExpectBegin()
		mock.ExpectExec(`SELECT pg_advisory_xact_lock`).WithArgs(p.scopeKey).WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectExec(`UPDATE payments.*AND init_lease_token = \$7`).
			WithArgs(models.PaymentStatusAbandoned, models.PaymentInitManualReview, 40, "REF-40", false, "paystack_reference_not_found", "tok-tr").
			WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectRollback()

		if ok := h.transitionVerifiedAttempt(context.Background(), p, existing, models.PaymentStatusAbandoned, models.PaymentInitManualReview, "paystack_reference_not_found"); ok {
			t.Fatal("expected transitionVerifiedAttempt to return false when 0 rows affected")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet expectations: %v", err)
		}
	})
}

func TestVerifyAndResolveExistingAttempt_SingleVerifyAndManualReview(t *testing.T) {
	t.Run("single VerifyTransaction reused when status is success", func(t *testing.T) {
		SetMigration038Active(false)
		SetMigration039Active(true)
		SetMigration040Active(true)
		t.Cleanup(func() {
			SetMigration040Active(false)
			SetMigration039Active(false)
		})

		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock: %v", err)
		}
		defer db.Close()

		rawResp := `{"status":true,"data":{"status":"success","amount":2500000,"currency":"NGN"}}`
		ps := &stubPaystack{status: "success", amount: 2500000, currency: "NGN", raw: rawResp}
		h := &PaymentHandler{DB: db, PaystackService: ps}

		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE payments\s+SET payment_status = \$1`).
			WithArgs("success", true, rawResp, 50).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec(`UPDATE payments\s+SET init_lease_expires_at = NULL,\s*init_lease_token = NULL`).
			WithArgs(50, "success").
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectQuery(`FROM payments p\s+LEFT JOIN payment_settlements ps`).
			WithArgs(50).
			WillReturnRows(sqlmock.NewRows([]string{
				"approval_status", "config_version", "principal_kobo", "total_charges_kobo", "gross_amount_kobo",
				"round", "calculation_snapshot", "id", "main_account_share_kobo", "subaccount_share_kobo",
			}).AddRow("pending", "v1", 2500000, 0, 2500000, 2500000, nil, nil, nil, nil))
		mock.ExpectExec(`UPDATE payments\s+SET allocated_principal_kobo = \$2,\s*principal_allocation_status = \$3`).
			WithArgs(50, int64(0), models.PrincipalAllocVerifiedAwaitingApproval).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		rec := httptest.NewRecorder()
		p := paymentInitParams{migration040Active: true}
		existing := existingInitAttempt{
			id:            50,
			reference:     "REF-50",
			amountPaid:    25000,
			paymentStatus: models.PaymentStatusPending,
			leaseToken:    "tok-50",
		}
		replay, keepGoing := h.verifyAndResolveExistingAttempt(context.Background(), rec, p, existing)
		if replay != nil || keepGoing {
			t.Fatalf("expected (nil, false), got (%v, %v)", replay, keepGoing)
		}
		if rec.Code != http.StatusConflict {
			t.Fatalf("status = %d, want 409: %s", rec.Code, rec.Body.String())
		}
		if ps.verifyCalls != 1 {
			t.Fatalf("verifyCalls = %d, want exactly 1 (single verify reuse)", ps.verifyCalls)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet expectations: %v", err)
		}
	})

	t.Run("ReferenceNotFound and non-replayable abandoned enter manual_review_required and block", func(t *testing.T) {
		for _, tc := range []struct {
			name   string
			ps     *stubPaystack
			reason string
		}{
			{
				name:   "ReferenceNotFound",
				ps:     &stubPaystack{err: &services.PaystackVerifyError{ReferenceNotFound: true, StatusCode: 404, Err: errors.New("not found")}},
				reason: "paystack_reference_not_found",
			},
			{
				name:   "non-replayable abandoned",
				ps:     &stubPaystack{status: "abandoned", amount: 2500000, currency: "NGN"},
				reason: "abandoned_checkout_unvoidable",
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				db, mock, err := sqlmock.New()
				if err != nil {
					t.Fatalf("sqlmock: %v", err)
				}
				defer db.Close()

				h := &PaymentHandler{DB: db, PaystackService: tc.ps}
				p := paymentInitParams{
					scopeKey:           "pay_init:11:1:2:tuition",
					migration040Active: true,
					calcRes:            &services.PaymentCalculationResult{GrossPayableKobo: 2500000, ConfigVersion: "v1"},
				}
				existing := existingInitAttempt{
					id:            60,
					reference:     "REF-60",
					paymentStatus: models.PaymentStatusPending,
					initState:     models.PaymentInitUncertain,
					leaseToken:    "tok-60",
				}

				mock.ExpectBegin()
				mock.ExpectExec(`SELECT pg_advisory_xact_lock`).WithArgs(p.scopeKey).WillReturnResult(sqlmock.NewResult(0, 0))
				mock.ExpectExec(`UPDATE payments\s+SET payment_status = \$1,\s*init_state = \$2.*AND init_lease_token = \$7`).
					WithArgs(models.PaymentStatusAbandoned, models.PaymentInitManualReview, 60, "REF-60", false, tc.reason, "tok-60").
					WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()

				rec := httptest.NewRecorder()
				replay, keepGoing := h.verifyAndResolveExistingAttempt(context.Background(), rec, p, existing)
				if replay != nil || keepGoing {
					t.Fatalf("expected (nil, false), got (%v, %v)", replay, keepGoing)
				}
				if rec.Code != http.StatusConflict {
					t.Fatalf("status = %d, want 409: %s", rec.Code, rec.Body.String())
				}
				if tc.ps.initCalls != 0 {
					t.Fatalf("initCalls = %d, want 0", tc.ps.initCalls)
				}
				if err := mock.ExpectationsWereMet(); err != nil {
					t.Fatalf("unmet expectations: %v", err)
				}
			})
		}
	})
}

func TestUpdatePaymentStatus040_UnitValidation(t *testing.T) {
	SetMigration040Active(true)
	t.Cleanup(func() { SetMigration040Active(false) })

	t.Run("NULL academic session or term returns 409", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock: %v", err)
		}
		defer db.Close()

		h := &PaymentHandler{DB: db}
		mock.ExpectQuery(`SELECT student_id, academic_session_id, term_id, fee_type\s+FROM payments\s+WHERE id = \$1`).
			WithArgs(int64(7)).
			WillReturnRows(sqlmock.NewRows([]string{"student_id", "academic_session_id", "term_id", "fee_type"}).
				AddRow(11, nil, 1, "Tuition"))

		rec := httptest.NewRecorder()
		h.UpdatePaymentStatus(rec, approvalRequest(t, "7", "admin", "admin", `{"approval_status":"approved"}`))
		if rec.Code != http.StatusConflict {
			t.Fatalf("status = %d, want 409: %s", rec.Code, rec.Body.String())
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet expectations: %v", err)
		}
	})

	t.Run("allow-list rejects unallocated and manual_reconciliation_required", func(t *testing.T) {
		for _, status := range []string{
			models.PrincipalAllocUnallocated,
			models.PrincipalAllocManualReconciliationReq,
			models.PrincipalAllocRejectedNoAllocation,
			"unknown_status",
		} {
			if isAllowedApprovalAllocStatus(status) {
				t.Fatalf("expected %q to be rejected by positive approval allow-list", status)
			}
		}
		for _, status := range []string{
			models.PrincipalAllocVerifiedAwaitingApproval,
			models.PrincipalAllocReconstructedAwaitingApp,
			models.PrincipalAllocAllocatedVerified,
			models.PrincipalAllocReconstructedVerified,
		} {
			if !isAllowedApprovalAllocStatus(status) {
				t.Fatalf("expected %q to be permitted by positive approval allow-list", status)
			}
		}
	})
}

func TestFeeStructureLifecycle_UnitValidationAndAuth(t *testing.T) {
	SetMigration040Active(true)
	t.Cleanup(func() { SetMigration040Active(false) })

	t.Run("non-admin roles receive 403 on create update archive delete", func(t *testing.T) {
		db, _, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock: %v", err)
		}
		defer db.Close()
		h := NewFeeStructureHandler(db)

		for _, role := range []string{"staff", "teacher", "student", "parent"} {
			recCreate := httptest.NewRecorder()
			reqCreate := middleware.WithIdentity(httptest.NewRequest(http.MethodPost, "/fees", strings.NewReader(`{"class_id":1,"session_id":1,"term_id":1,"fee_type":"Tuition","amount":1000}`)), "2", role)
			h.CreateFeeStructure(recCreate, reqCreate)
			if recCreate.Code != http.StatusForbidden {
				t.Fatalf("CreateFeeStructure role %s = %d, want 403", role, recCreate.Code)
			}

			recUpd := httptest.NewRecorder()
			reqUpd := mux.SetURLVars(middleware.WithIdentity(httptest.NewRequest(http.MethodPut, "/fees/1", strings.NewReader(`{"amount":1000}`)), "2", role), map[string]string{"id": "1"})
			h.UpdateFeeStructure(recUpd, reqUpd)
			if recUpd.Code != http.StatusForbidden {
				t.Fatalf("UpdateFeeStructure role %s = %d, want 403", role, recUpd.Code)
			}

			recArch := httptest.NewRecorder()
			reqArch := mux.SetURLVars(middleware.WithIdentity(httptest.NewRequest(http.MethodPost, "/fees/1/archive", nil), "2", role), map[string]string{"id": "1"})
			h.ArchiveFeeStructure(recArch, reqArch)
			if recArch.Code != http.StatusForbidden {
				t.Fatalf("ArchiveFeeStructure role %s = %d, want 403", role, recArch.Code)
			}

			recDel := httptest.NewRecorder()
			reqDel := mux.SetURLVars(middleware.WithIdentity(httptest.NewRequest(http.MethodDelete, "/fees/1", nil), "2", role), map[string]string{"id": "1"})
			h.DeleteFeeStructure(recDel, reqDel)
			if recDel.Code != http.StatusForbidden {
				t.Fatalf("DeleteFeeStructure role %s = %d, want 403", role, recDel.Code)
			}
		}
	})

	t.Run("ASCII validation rejects non-ASCII, double spaces, and tabs on create and update", func(t *testing.T) {
		db, _, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock: %v", err)
		}
		defer db.Close()
		h := NewFeeStructureHandler(db)

		for _, bad := range []string{"School  Fees", "Tuition\tFee", "Fée", " Leading$"} {
			reqC := middleware.WithIdentity(httptest.NewRequest(http.MethodPost, "/fees",
				strings.NewReader(`{"class_id":1,"session_id":1,"term_id":1,"fee_type":`+`"`+strings.ReplaceAll(bad, "\t", `\t`)+`"`+`,"amount":1000}`)), "1", "admin")
			recC := httptest.NewRecorder()
			h.CreateFeeStructure(recC, reqC)
			if recC.Code != http.StatusBadRequest {
				t.Fatalf("CreateFeeStructure bad fee_type %q = %d, want 400", bad, recC.Code)
			}

			reqU := mux.SetURLVars(middleware.WithIdentity(httptest.NewRequest(http.MethodPut, "/fees/1",
				strings.NewReader(`{"fee_type":`+`"`+strings.ReplaceAll(bad, "\t", `\t`)+`"`+`}`)), "1", "admin"), map[string]string{"id": "1"})
			recU := httptest.NewRecorder()
			h.UpdateFeeStructure(recU, reqU)
			if recU.Code != http.StatusBadRequest {
				t.Fatalf("UpdateFeeStructure bad fee_type %q = %d, want 400", bad, recU.Code)
			}
		}
	})
}

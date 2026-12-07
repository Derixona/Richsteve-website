package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"school-backend/helpers"
	"school-backend/middleware"
	"school-backend/models"
	"school-backend/services"

	"github.com/gorilla/mux"
	"github.com/jackc/pgx/v5/pgconn"
)

// paystackRefundVerifier is the read-only slice of PaystackService used to
// authenticate refund and dispute status server-side. Refunds are executed
// manually in the Paystack Dashboard; this interface contains zero write/POST methods.
type paystackRefundVerifier interface {
	FetchRefundByID(refundID int64) (*services.PaystackRefundVerification, error)
	FindRefundByReference(reference string) ([]services.PaystackRefundVerification, error)
	FetchDisputeByID(disputeID string) (*services.PaystackDisputeVerification, error)
}

func (h *PaymentHandler) refundVerifier() (paystackRefundVerifier, bool) {
	if h == nil || h.PaystackService == nil {
		return nil, false
	}
	v, ok := h.PaystackService.(paystackRefundVerifier)
	return v, ok
}

func requireRefundMainAdmin(w http.ResponseWriter, r *http.Request) (string, bool) {
	userID, ok := middleware.UserIDFromContext(r)
	if !ok || strings.TrimSpace(userID) == "" {
		writeJSONError(w, http.StatusUnauthorized, "Unauthorized")
		return "", false
	}
	if role, _ := middleware.RoleFromContext(r); role != "admin" {
		writeJSONError(w, http.StatusForbidden, "Forbidden")
		return "", false
	}
	return userID, true
}

func parsePositiveIDVar(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	raw := strings.TrimSpace(mux.Vars(r)[name])
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "Valid "+name+" is required")
		return 0, false
	}
	return id, true
}

func isPgConstraintOrConflictError(err error) bool {
	if err == nil {
		return false
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505", "23514", "P0001":
			return true
		}
	}
	msg := err.Error()
	return strings.Contains(msg, "23505") || strings.Contains(msg, "P0001") ||
		strings.Contains(msg, "exposure cap") || strings.Contains(msg, "not permitted") ||
		strings.Contains(msg, "already confirmed") || strings.Contains(msg, "unresolved")
}

// CreateRefundCase creates a refund case strictly through fn_create_refund_case.
// For provider_dispute cases, dispute evidence is authenticated server-side via PaystackService.FetchDisputeByID.
func (h *PaymentHandler) CreateRefundCase(w http.ResponseWriter, r *http.Request) {
	actor, ok := requireRefundMainAdmin(w, r)
	if !ok {
		return
	}
	if !isMigration040Applied(h.DB) {
		writeJSONError(w, http.StatusConflict, "Refund management requires Migration 040")
		return
	}

	var req struct {
		PaymentID         int64  `json:"payment_id"`
		CaseType          string `json:"case_type"`
		InitialStatus     string `json:"initial_status"`
		RefundAmountKobo  *int64 `json:"refund_amount_kobo"`
		PrincipalRefund   *int64 `json:"principal_refund_kobo"`
		ChargesRefund     *int64 `json:"charges_refund_kobo"`
		ProviderDisputeID string `json:"provider_dispute_id"`
		Reason            string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if req.PaymentID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "Valid payment_id is required")
		return
	}
	req.CaseType = strings.TrimSpace(req.CaseType)
	req.InitialStatus = strings.TrimSpace(req.InitialStatus)
	req.Reason = strings.TrimSpace(req.Reason)
	if len(req.Reason) > 1000 {
		writeJSONError(w, http.StatusBadRequest, "reason must be 1000 characters or fewer")
		return
	}

	switch req.CaseType {
	case "duplicate_payment", "excess_overpayment":
		if req.InitialStatus == "" {
			req.InitialStatus = "excess_identified"
		}
		if req.InitialStatus != "excess_identified" && req.InitialStatus != "manual_review_required" {
			writeJSONError(w, http.StatusBadRequest, "Invalid initial_status for "+req.CaseType)
			return
		}
	case "rejected_settled_payment":
		if req.InitialStatus == "" {
			req.InitialStatus = "manual_review_required"
		}
		if req.InitialStatus != "manual_review_required" {
			writeJSONError(w, http.StatusBadRequest, "rejected_settled_payment requires initial_status manual_review_required")
			return
		}
	case "provider_dispute":
		if req.InitialStatus == "" {
			req.InitialStatus = "disputed"
		}
		if req.InitialStatus != "disputed" && req.InitialStatus != "manual_review_required" {
			writeJSONError(w, http.StatusBadRequest, "Invalid initial_status for provider_dispute")
			return
		}
	default:
		writeJSONError(w, http.StatusBadRequest, "Unsupported case_type")
		return
	}

	ctx := r.Context()

	// Authenticate Paystack dispute evidence BEFORE opening any database transaction.
	var disputeEvidence *services.PaystackDisputeVerification
	if req.CaseType == "provider_dispute" {
		disputeID := strings.TrimSpace(req.ProviderDisputeID)
		if disputeID == "" {
			writeJSONError(w, http.StatusBadRequest, "provider_dispute_id is required for provider_dispute cases")
			return
		}
		verifier, vOK := h.refundVerifier()
		if !vOK {
			writeJSONError(w, http.StatusInternalServerError, "Payment gateway is not configured")
			return
		}
		ev, err := verifier.FetchDisputeByID(disputeID)
		if err != nil {
			log.Printf("Paystack FetchDisputeByID(%q) failed: %v", disputeID, err)
			if services.IsPaystackReferenceNotFound(err) {
				writeJSONError(w, http.StatusConflict, "Paystack dispute ID was not found")
				return
			}
			writeJSONError(w, http.StatusBadGateway, "Could not verify dispute with Paystack")
			return
		}
		disputeEvidence = ev
	}

	tx, err := h.DB.BeginTx(ctx, nil)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to start refund case transaction")
		return
	}
	defer tx.Rollback()

	// Tier 4 lock: payments FOR UPDATE.
	var (
		payRef        string
		payStatus     string
		paidKobo      int64
		principalKobo sql.NullInt64
		chargesKobo   sql.NullInt64
		grossKobo     sql.NullInt64
		allocStatus   string
		configVer     sql.NullString
		snapshotRaw   sql.NullString
	)
	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(payment_reference, ''), payment_status, ROUND(amount_paid * 100)::BIGINT,
		       principal_kobo, total_charges_kobo, gross_amount_kobo,
		       COALESCE(principal_allocation_status, 'unallocated'),
		       config_version, calculation_snapshot::text
		FROM payments
		WHERE id = $1
		FOR UPDATE
	`, req.PaymentID).Scan(
		&payRef, &payStatus, &paidKobo,
		&principalKobo, &chargesKobo, &grossKobo,
		&allocStatus, &configVer, &snapshotRaw,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeJSONError(w, http.StatusNotFound, "Payment not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "Failed to load payment")
		return
	}
	if payStatus != models.PaymentStatusSuccess {
		writeJSONError(w, http.StatusConflict, "Refund cases can only be created for settled (success) payments")
		return
	}

	if disputeEvidence != nil && disputeEvidence.TransactionReference != "" &&
		!strings.EqualFold(disputeEvidence.TransactionReference, payRef) {
		writeJSONError(w, http.StatusConflict, "Authenticated Paystack dispute belongs to a different payment reference")
		return
	}

	var verifiedGross sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT fn_verified_refundable_gross_kobo($1)`, req.PaymentID).Scan(&verifiedGross); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to inspect payment refundable gross")
		return
	}

	var (
		splitClass         string
		refundAmountKobo   int64
		principalArg       *int64
		chargesArg         *int64
		unclassifiedArg    *int64
	)

	if verifiedGross.Valid {
		splitClass = "verified_split"
		refundAmountKobo = verifiedGross.Int64
		if req.RefundAmountKobo != nil {
			if *req.RefundAmountKobo <= 0 || *req.RefundAmountKobo > verifiedGross.Int64 {
				writeJSONError(w, http.StatusConflict, "Requested refund_amount_kobo exceeds verified refundable gross")
				return
			}
			refundAmountKobo = *req.RefundAmountKobo
		}
		if req.PrincipalRefund != nil || req.ChargesRefund != nil {
			if req.PrincipalRefund == nil || req.ChargesRefund == nil || *req.PrincipalRefund < 0 || *req.ChargesRefund < 0 {
				writeJSONError(w, http.StatusBadRequest, "Both non-negative principal_refund_kobo and charges_refund_kobo are required when specifying split")
				return
			}
			splitSum, addErr := helpers.SafeAddInt64(*req.PrincipalRefund, *req.ChargesRefund)
			if addErr != nil || splitSum != refundAmountKobo {
				writeJSONError(w, http.StatusConflict, "principal_refund_kobo + charges_refund_kobo must equal refund_amount_kobo")
				return
			}
			pVal, cVal := *req.PrincipalRefund, *req.ChargesRefund
			principalArg, chargesArg = &pVal, &cVal
		} else if refundAmountKobo == verifiedGross.Int64 && principalKobo.Valid && chargesKobo.Valid {
			pVal, cVal := principalKobo.Int64, chargesKobo.Int64
			principalArg, chargesArg = &pVal, &cVal
		} else {
			writeJSONError(w, http.StatusBadRequest, "Partial verified refund cases must specify principal_refund_kobo and charges_refund_kobo summing to refund_amount_kobo")
			return
		}
	} else {
		// Category C: never invent a principal/charges split.
		if req.PrincipalRefund != nil || req.ChargesRefund != nil {
			writeJSONError(w, http.StatusConflict, "Cannot specify principal/charges split for an unclassified Category C payment")
			return
		}
		if req.CaseType != "provider_dispute" && req.InitialStatus != "manual_review_required" {
			req.InitialStatus = "manual_review_required"
		}
		splitClass = "unclassified_legacy"
		refundAmountKobo = paidKobo
		if req.RefundAmountKobo != nil {
			if *req.RefundAmountKobo <= 0 || *req.RefundAmountKobo > paidKobo {
				writeJSONError(w, http.StatusConflict, "Requested refund_amount_kobo must be between 1 and payment amount")
				return
			}
			refundAmountKobo = *req.RefundAmountKobo
		}
		uVal := refundAmountKobo
		unclassifiedArg = &uVal
	}

	var (
		dispRef  interface{}
		dispSrc  interface{}
		dispAt   interface{}
		dispHash interface{}
	)
	if disputeEvidence != nil {
		dispRef = disputeEvidence.ProviderDisputeRef
		dispSrc = disputeEvidence.VerificationSource
		dispAt = disputeEvidence.VerifiedAt
		dispHash = disputeEvidence.PayloadHash
	}

	metaBytes, _ := json.Marshal(map[string]interface{}{
		"source":     "admin_api",
		"payment_id": req.PaymentID,
	})

	var out createdRefundCaseResult
	if err := tx.QueryRowContext(ctx, `
		SELECT case_id, case_sequence, case_status, replayed_existing
		FROM fn_create_refund_case(
			$1, $2, $3, $4,
			$5, $6, $7, $8,
			$9, $10, $11, $12,
			$13, $14, $15, $16::jsonb
		)
	`,
		req.PaymentID, req.CaseType, req.InitialStatus, splitClass,
		refundAmountKobo, principalArg, chargesArg, unclassifiedArg,
		dispRef, dispSrc, dispAt, dispHash,
		req.Reason, actor, "admin", string(metaBytes),
	).Scan(&out.CaseID, &out.CaseSequence, &out.CaseStatus, &out.ReplayedExisting); err != nil {
		if isPgConstraintOrConflictError(err) {
			writeJSONError(w, http.StatusConflict, err.Error())
			return
		}
		log.Printf("fn_create_refund_case failed for payment %d: %v", req.PaymentID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to create refund case")
		return
	}

	if err := tx.Commit(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to commit refund case")
		return
	}

	statusCode := http.StatusCreated
	if out.ReplayedExisting {
		statusCode = http.StatusOK
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"refund_case_id":       out.CaseID,
		"payment_id":           req.PaymentID,
		"payment_reference":    payRef,
		"case_sequence":        out.CaseSequence,
		"case_type":            req.CaseType,
		"status":               out.CaseStatus,
		"split_classification": splitClass,
		"refund_amount_kobo":   refundAmountKobo,
		"replayed_existing":    out.ReplayedExisting,
	})
}

// TransitionRefundCase transitions a refund case strictly through fn_transition_refund_case.
func (h *PaymentHandler) TransitionRefundCase(w http.ResponseWriter, r *http.Request) {
	actor, ok := requireRefundMainAdmin(w, r)
	if !ok {
		return
	}
	if !isMigration040Applied(h.DB) {
		writeJSONError(w, http.StatusConflict, "Refund management requires Migration 040")
		return
	}
	caseID, ok := parsePositiveIDVar(w, r, "id")
	if !ok {
		return
	}

	var req struct {
		ExpectedFromStatus string `json:"expected_from_status"`
		ToStatus           string `json:"to_status"`
		ProviderDisputeID  string `json:"provider_dispute_id"`
		Note               string `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	req.ExpectedFromStatus = strings.TrimSpace(req.ExpectedFromStatus)
	req.ToStatus = strings.TrimSpace(req.ToStatus)
	req.Note = strings.TrimSpace(req.Note)
	if req.ToStatus == "" {
		writeJSONError(w, http.StatusBadRequest, "to_status is required")
		return
	}
	if len(req.Note) > 1000 {
		writeJSONError(w, http.StatusBadRequest, "note must be 1000 characters or fewer")
		return
	}

	ctx := r.Context()

	// Load payment_reference for dispute parity check before HTTP call.
	var paymentID int64
	var paymentRef string
	if err := h.DB.QueryRowContext(ctx, `
		SELECT payment_id, payment_reference FROM payment_refund_cases WHERE id = $1
	`, caseID).Scan(&paymentID, &paymentRef); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeJSONError(w, http.StatusNotFound, "Refund case not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "Failed to load refund case")
		return
	}

	var disputeEvidence *services.PaystackDisputeVerification
	if req.ToStatus == "disputed" {
		disputeID := strings.TrimSpace(req.ProviderDisputeID)
		if disputeID == "" {
			writeJSONError(w, http.StatusBadRequest, "provider_dispute_id is required when transitioning to disputed")
			return
		}
		verifier, vOK := h.refundVerifier()
		if !vOK {
			writeJSONError(w, http.StatusInternalServerError, "Payment gateway is not configured")
			return
		}
		ev, err := verifier.FetchDisputeByID(disputeID)
		if err != nil {
			log.Printf("Paystack FetchDisputeByID(%q) for case %d failed: %v", disputeID, caseID, err)
			if services.IsPaystackReferenceNotFound(err) {
				writeJSONError(w, http.StatusConflict, "Paystack dispute ID was not found")
				return
			}
			writeJSONError(w, http.StatusBadGateway, "Could not verify dispute with Paystack")
			return
		}
		if ev.TransactionReference != "" && !strings.EqualFold(ev.TransactionReference, paymentRef) {
			writeJSONError(w, http.StatusConflict, "Authenticated Paystack dispute belongs to a different payment reference")
			return
		}
		disputeEvidence = ev
	}

	tx, err := h.DB.BeginTx(ctx, nil)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to begin transition transaction")
		return
	}
	defer tx.Rollback()

	var (
		dispRef  interface{}
		dispSrc  interface{}
		dispAt   interface{}
		dispHash interface{}
	)
	if disputeEvidence != nil {
		dispRef = disputeEvidence.ProviderDisputeRef
		dispSrc = disputeEvidence.VerificationSource
		dispAt = disputeEvidence.VerifiedAt
		dispHash = disputeEvidence.PayloadHash
	}

	metaBytes, _ := json.Marshal(map[string]interface{}{
		"source":     "admin_api",
		"payment_id": paymentID,
	})

	var (
		applied         bool
		resultingStatus string
		eventID         int64
		rejectionReason string
	)
	if err := tx.QueryRowContext(ctx, `
		SELECT applied, resulting_status, event_id, COALESCE(rejection_reason, '')
		FROM fn_transition_refund_case($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11::jsonb)
	`,
		caseID, nullableString(strings.TrimSpace(req.ExpectedFromStatus)), req.ToStatus,
		dispRef, dispSrc, dispAt, dispHash,
		actor, "admin", req.Note, string(metaBytes),
	).Scan(&applied, &resultingStatus, &eventID, &rejectionReason); err != nil {
		if isPgConstraintOrConflictError(err) {
			writeJSONError(w, http.StatusConflict, err.Error())
			return
		}
		log.Printf("fn_transition_refund_case failed for case %d: %v", caseID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to transition refund case")
		return
	}

	// Commit even when applied == false so the forensic 'rejected_transition' audit row is preserved.
	if err := tx.Commit(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to commit refund case transition")
		return
	}

	if !applied {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"error":            rejectionReason,
			"applied":          false,
			"refund_case_id":   caseID,
			"payment_id":       paymentID,
			"resulting_status": resultingStatus,
			"event_id":         eventID,
		})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"applied":          true,
		"refund_case_id":   caseID,
		"payment_id":       paymentID,
		"resulting_status": resultingStatus,
		"event_id":         eventID,
	})
}

// RecordRefundTranche records a tranche lifecycle event strictly via fn_record_refund_tranche_event.
// For tranche_confirmed, provider evidence is obtained exclusively by server-side read-only Paystack GET verification.
func (h *PaymentHandler) RecordRefundTranche(w http.ResponseWriter, r *http.Request) {
	actor, ok := requireRefundMainAdmin(w, r)
	if !ok {
		return
	}
	if !isMigration040Applied(h.DB) {
		writeJSONError(w, http.StatusConflict, "Refund management requires Migration 040")
		return
	}
	caseID, ok := parsePositiveIDVar(w, r, "id")
	if !ok {
		return
	}

	var req struct {
		EventType               string `json:"event_type"`
		TrancheKey              string `json:"tranche_key"`
		TrancheAmountKobo       int64  `json:"tranche_amount_kobo"`
		RetryAttempt            *int   `json:"retry_attempt"`
		OperationIdempotencyKey string `json:"operation_idempotency_key"`
		EventIdempotencyKey     string `json:"event_idempotency_key"`
		ProviderRefundID        int64  `json:"provider_refund_id"`
		ProviderRefundRef       string `json:"provider_refund_ref"`
		Note                    string `json:"note"`
		AutoConfirmCase         bool   `json:"auto_confirm_case"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	req.EventType = strings.TrimSpace(req.EventType)
	req.TrancheKey = strings.TrimSpace(req.TrancheKey)
	req.OperationIdempotencyKey = strings.TrimSpace(req.OperationIdempotencyKey)
	req.EventIdempotencyKey = strings.TrimSpace(req.EventIdempotencyKey)
	if req.EventIdempotencyKey == "" {
		req.EventIdempotencyKey = strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	}
	req.ProviderRefundRef = strings.TrimSpace(req.ProviderRefundRef)
	req.Note = strings.TrimSpace(req.Note)

	switch req.EventType {
	case "tranche_submitted", "tranche_retried", "tranche_confirmed", "tranche_failed":
	default:
		writeJSONError(w, http.StatusBadRequest, "event_type must be tranche_submitted, tranche_retried, tranche_confirmed, or tranche_failed")
		return
	}
	if req.TrancheKey == "" || len(req.TrancheKey) > 80 {
		writeJSONError(w, http.StatusBadRequest, "tranche_key is required (1..80 chars)")
		return
	}
	if req.TrancheAmountKobo <= 0 {
		writeJSONError(w, http.StatusBadRequest, "tranche_amount_kobo must be positive")
		return
	}
	if req.OperationIdempotencyKey == "" || len(req.OperationIdempotencyKey) > 128 {
		writeJSONError(w, http.StatusBadRequest, "operation_idempotency_key is required (1..128 chars)")
		return
	}
	if req.EventIdempotencyKey == "" || len(req.EventIdempotencyKey) > 128 {
		writeJSONError(w, http.StatusBadRequest, "event_idempotency_key (or Idempotency-Key header) is required (1..128 chars)")
		return
	}
	if req.EventType == "tranche_retried" {
		if req.RetryAttempt == nil || *req.RetryAttempt <= 0 {
			writeJSONError(w, http.StatusBadRequest, "positive retry_attempt is required for tranche_retried")
			return
		}
	} else if req.RetryAttempt != nil {
		writeJSONError(w, http.StatusBadRequest, "retry_attempt is only allowed for tranche_retried")
		return
	}

	ctx := r.Context()

	var paymentID, refundAmountKobo int64
	var paymentRef, caseStatus string
	if err := h.DB.QueryRowContext(ctx, `
		SELECT payment_id, payment_reference, refund_amount_kobo, status
		FROM payment_refund_cases
		WHERE id = $1
	`, caseID).Scan(&paymentID, &paymentRef, &refundAmountKobo, &caseStatus); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeJSONError(w, http.StatusNotFound, "Refund case not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "Failed to load refund case")
		return
	}

	// For tranche_confirmed, authenticate provider evidence via read-only Paystack GET BEFORE opening DB TX.
	var verified *services.PaystackRefundVerification
	if req.EventType == "tranche_confirmed" {
		verifier, vOK := h.refundVerifier()
		if !vOK {
			writeJSONError(w, http.StatusInternalServerError, "Payment gateway is not configured")
			return
		}

		if req.ProviderRefundID > 0 {
			ev, err := verifier.FetchRefundByID(req.ProviderRefundID)
			if err != nil {
				log.Printf("Paystack FetchRefundByID(%d) for case %d failed: %v", req.ProviderRefundID, caseID, err)
				if services.IsPaystackReferenceNotFound(err) {
					writeJSONError(w, http.StatusConflict, "Paystack refund ID was not found")
					return
				}
				writeJSONError(w, http.StatusBadGateway, "Could not verify refund with Paystack")
				return
			}
			verified = ev
		} else {
			list, err := verifier.FindRefundByReference(paymentRef)
			if err != nil {
				log.Printf("Paystack FindRefundByReference(%q) for case %d failed: %v", paymentRef, caseID, err)
				if services.IsPaystackReferenceNotFound(err) {
					writeJSONError(w, http.StatusConflict, "No Paystack refunds found for payment reference")
					return
				}
				writeJSONError(w, http.StatusBadGateway, "Could not list refunds from Paystack")
				return
			}
			for i := range list {
				cand := &list[i]
				if cand.TransactionReference != "" && !strings.EqualFold(cand.TransactionReference, paymentRef) {
					continue
				}
				if req.ProviderRefundRef != "" {
					if strings.EqualFold(cand.ProviderRefundRef, req.ProviderRefundRef) {
						verified = cand
						break
					}
					continue
				}
				if cand.Status == "processed" && cand.AmountKobo == req.TrancheAmountKobo {
					verified = cand
					break
				}
			}
			if verified == nil {
				writeJSONError(w, http.StatusConflict, "No matching processed Paystack refund found for this tranche")
				return
			}
		}

		if verified.Status != "processed" {
			writeJSONError(w, http.StatusConflict, fmt.Sprintf("Paystack refund status is %q, expected \"processed\"", verified.Status))
			return
		}
		if !strings.EqualFold(verified.Currency, "NGN") {
			writeJSONError(w, http.StatusConflict, fmt.Sprintf("Paystack refund currency %q does not match NGN", verified.Currency))
			return
		}
		if verified.AmountKobo != req.TrancheAmountKobo {
			writeJSONError(w, http.StatusConflict, fmt.Sprintf("Paystack refund amount (%d kobo) does not match tranche amount (%d kobo)", verified.AmountKobo, req.TrancheAmountKobo))
			return
		}
		if verified.TransactionReference != "" && !strings.EqualFold(verified.TransactionReference, paymentRef) {
			writeJSONError(w, http.StatusConflict, "Authenticated Paystack refund belongs to a different payment reference")
			return
		}
		if req.ProviderRefundRef != "" && !strings.EqualFold(req.ProviderRefundRef, verified.ProviderRefundRef) {
			writeJSONError(w, http.StatusConflict, "Caller provider_refund_ref does not match authenticated Paystack refund reference")
			return
		}
		if verified.ProviderRefundID <= 0 || verified.ProviderRefundRef == "" || len(verified.PayloadHash) != 64 {
			writeJSONError(w, http.StatusBadGateway, "Incomplete Paystack refund verification metadata")
			return
		}

		// Prevent attaching a provider_refund_ref already confirmed on another refund case.
		var existingCaseID int64
		dupErr := h.DB.QueryRowContext(ctx, `
			SELECT refund_case_id
			FROM payment_refund_events
			WHERE event_type = 'tranche_confirmed'
			  AND provider_refund_ref = $1
			  AND refund_case_id <> $2
			LIMIT 1
		`, verified.ProviderRefundRef, caseID).Scan(&existingCaseID)
		if dupErr == nil {
			writeJSONError(w, http.StatusConflict, fmt.Sprintf("Paystack refund reference %s is already confirmed on refund case %d", verified.ProviderRefundRef, existingCaseID))
			return
		}
		if !errors.Is(dupErr, sql.ErrNoRows) {
			writeJSONError(w, http.StatusInternalServerError, "Failed to validate provider refund reference uniqueness")
			return
		}
	}

	tx, err := h.DB.BeginTx(ctx, nil)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to begin tranche event transaction")
		return
	}
	defer tx.Rollback()

	var (
		provRef      interface{}
		provID       interface{}
		provStatus   interface{}
		verAmount    interface{}
		verCurrency  interface{}
		verAt        interface{}
		verSource    interface{}
		payloadHash  interface{}
	)
	if verified != nil {
		provRef = verified.ProviderRefundRef
		provID = verified.ProviderRefundID
		provStatus = verified.Status
		verAmount = verified.AmountKobo
		verCurrency = verified.Currency
		verAt = verified.VerifiedAt
		verSource = verified.VerificationSource
		payloadHash = verified.PayloadHash
	} else if req.ProviderRefundRef != "" && (req.EventType == "tranche_submitted" || req.EventType == "tranche_retried" || req.EventType == "tranche_failed") {
		provRef = req.ProviderRefundRef
	}

	metaBytes, _ := json.Marshal(map[string]interface{}{
		"source":     "admin_api",
		"payment_id": paymentID,
	})

	var (
		recorded       bool
		replayed       bool
		eventID        int64
		cumRefunded    int64
	)
	if err := tx.QueryRowContext(ctx, `
		SELECT recorded, replayed, event_id, cumulative_refunded_kobo
		FROM fn_record_refund_tranche_event(
			$1, $2, $3, $4, $5, $6, $7,
			$8, $9, $10, $11, $12, $13, $14, $15,
			$16, $17, $18, $19::jsonb
		)
	`,
		caseID, req.EventType, req.TrancheKey, req.TrancheAmountKobo, req.RetryAttempt,
		req.OperationIdempotencyKey, req.EventIdempotencyKey,
		provRef, provID, provStatus, verAmount, verCurrency, verAt, verSource, payloadHash,
		actor, "admin", req.Note, string(metaBytes),
	).Scan(&recorded, &replayed, &eventID, &cumRefunded); err != nil {
		if isPgConstraintOrConflictError(err) {
			writeJSONError(w, http.StatusConflict, err.Error())
			return
		}
		log.Printf("fn_record_refund_tranche_event failed for case %d: %v", caseID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to record tranche event")
		return
	}

	resultingStatus := caseStatus
	if req.EventType == "tranche_confirmed" && req.AutoConfirmCase && cumRefunded == refundAmountKobo &&
		caseStatus != "refund_confirmed" && caseStatus != "refund_partially_confirmed" && caseStatus != "resolved_no_refund" {
		var applied bool
		var nextStatus string
		var rejReason string
		if trErr := tx.QueryRowContext(ctx, `
			SELECT applied, resulting_status, COALESCE(rejection_reason, '')
			FROM fn_transition_refund_case($1, $2, 'refund_confirmed', NULL, NULL, NULL, NULL, $3, 'admin', $4, $5::jsonb)
		`, caseID, caseStatus, actor, "Confirmed full refund payout via Paystack verification", string(metaBytes)).Scan(&applied, &nextStatus, &rejReason); trErr != nil {
			if isPgConstraintOrConflictError(trErr) {
				writeJSONError(w, http.StatusConflict, trErr.Error())
				return
			}
			writeJSONError(w, http.StatusInternalServerError, "Failed to finalize refund case status")
			return
		}
		if applied {
			resultingStatus = nextStatus
		}
	}

	if err := tx.Commit(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to commit tranche event")
		return
	}

	code := http.StatusCreated
	if replayed {
		code = http.StatusOK
	}
	resp := map[string]interface{}{
		"recorded":                 recorded,
		"replayed":                 replayed,
		"event_id":                 eventID,
		"refund_case_id":           caseID,
		"payment_id":               paymentID,
		"event_type":               req.EventType,
		"tranche_key":              req.TrancheKey,
		"tranche_amount_kobo":      req.TrancheAmountKobo,
		"cumulative_refunded_kobo": cumRefunded,
		"refund_amount_kobo":       refundAmountKobo,
		"case_status":              resultingStatus,
	}
	if verified != nil {
		resp["provider_verification"] = map[string]interface{}{
			"provider_refund_id":   verified.ProviderRefundID,
			"provider_refund_ref":  verified.ProviderRefundRef,
			"provider_status":      verified.Status,
			"verified_amount_kobo": verified.AmountKobo,
			"verified_currency":    verified.Currency,
			"verification_source":  verified.VerificationSource,
			"provider_verified_at": verified.VerifiedAt,
			"provider_payload_hash": verified.PayloadHash,
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(resp)
}

// ============================================================================
// Part G — Refund History, Provider Verification, Reconciliation & Audit APIs
// ============================================================================

type refundCaseDTO struct {
	ID                       int64      `json:"id"`
	PaymentID                int64      `json:"payment_id"`
	CaseSequence             int        `json:"case_sequence"`
	PaymentReference         string     `json:"payment_reference"`
	StudentID                int64      `json:"student_id"`
	FeeType                  string     `json:"fee_type"`
	CaseType                 string     `json:"case_type"`
	Status                   string     `json:"status"`
	SplitClassification      string     `json:"split_classification"`
	RefundAmountKobo         int64      `json:"refund_amount_kobo"`
	CumulativeRefundedKobo   int64      `json:"cumulative_refunded_kobo"`
	PrincipalRefundKobo      *int64     `json:"principal_refund_kobo,omitempty"`
	ChargesRefundKobo        *int64     `json:"charges_refund_kobo,omitempty"`
	UnclassifiedRefundKobo   *int64     `json:"unclassified_refund_kobo,omitempty"`
	ProviderRefundRef        *string    `json:"provider_refund_ref,omitempty"`
	ProviderDisputeRef       *string    `json:"provider_dispute_ref,omitempty"`
	DisputeVerificationSrc   *string    `json:"dispute_verification_source,omitempty"`
	DisputeVerifiedAt        *time.Time `json:"dispute_verified_at,omitempty"`
	DisputePayloadHash       *string    `json:"dispute_payload_hash,omitempty"`
	Reason                   string     `json:"reason"`
	CreatedBy                string     `json:"created_by"`
	UpdatedBy                string     `json:"updated_by"`
	CreatedAt                time.Time  `json:"created_at"`
	UpdatedAt                time.Time  `json:"updated_at"`
	PaymentStatus            string     `json:"payment_status"`
	ApprovalStatus           string     `json:"approval_status"`
	PrincipalAllocationState string     `json:"principal_allocation_status"`
	AllocatedPrincipalKobo   int64      `json:"allocated_principal_kobo"`
	ExcessAmountKobo         int64      `json:"excess_amount_kobo"`
	SettlementStatus         *string    `json:"settlement_status,omitempty"`
}

type refundEventDTO struct {
	ID                     int64           `json:"id"`
	RefundCaseID           int64           `json:"refund_case_id"`
	PaymentID              int64           `json:"payment_id"`
	PaymentReference       string          `json:"payment_reference"`
	EventType              string          `json:"event_type"`
	PreviousStatus         *string         `json:"previous_status,omitempty"`
	NewStatus              string          `json:"new_status"`
	TrancheKey             *string         `json:"tranche_key,omitempty"`
	TrancheAmountKobo      *int64          `json:"tranche_amount_kobo,omitempty"`
	RetryAttempt           *int            `json:"retry_attempt,omitempty"`
	ProviderRefundRef      *string         `json:"provider_refund_ref,omitempty"`
	ProviderRefundID       *int64          `json:"provider_refund_id,omitempty"`
	ProviderStatus         *string         `json:"provider_status,omitempty"`
	VerifiedAmountKobo     *int64          `json:"verified_amount_kobo,omitempty"`
	VerifiedCurrency       *string         `json:"verified_currency,omitempty"`
	ProviderVerifiedAt     *time.Time      `json:"provider_verified_at,omitempty"`
	VerificationSource     *string         `json:"verification_source,omitempty"`
	ProviderPayloadHash    *string         `json:"provider_payload_hash,omitempty"`
	OperationIdempotency   *string         `json:"operation_idempotency_key,omitempty"`
	EventIdempotency       *string         `json:"event_idempotency_key,omitempty"`
	Actor                  string          `json:"actor"`
	ActorRole              string          `json:"actor_role"`
	Note                   string          `json:"note"`
	Metadata               json.RawMessage `json:"metadata"`
	CreatedAt              time.Time       `json:"created_at"`
}

type refundTrancheSummaryDTO struct {
	RefundCaseID            int64      `json:"refund_case_id"`
	PaymentID               int64      `json:"payment_id"`
	PaymentReference        string     `json:"payment_reference"`
	TrancheKey              string     `json:"tranche_key"`
	OperationIdempotencyKey string     `json:"operation_idempotency_key"`
	TrancheAmountKobo       int64      `json:"tranche_amount_kobo"`
	CurrentState            string     `json:"current_state"`
	RetryCount              int        `json:"retry_count"`
	ProviderRefundRef       *string    `json:"provider_refund_ref,omitempty"`
	ProviderRefundID        *int64     `json:"provider_refund_id,omitempty"`
	ProviderStatus          *string    `json:"provider_status,omitempty"`
	VerifiedAmountKobo      *int64     `json:"verified_amount_kobo,omitempty"`
	VerifiedCurrency        *string    `json:"verified_currency,omitempty"`
	ProviderVerifiedAt      *time.Time `json:"provider_verified_at,omitempty"`
	VerificationSource      *string    `json:"verification_source,omitempty"`
	ProviderPayloadHash     *string    `json:"provider_payload_hash,omitempty"`
	LastEventAt             time.Time  `json:"last_event_at"`
}

func scanRefundCaseRow(scanner interface{ Scan(...interface{}) error }) (refundCaseDTO, error) {
	var (
		c          refundCaseDTO
		prin       sql.NullInt64
		chg        sql.NullInt64
		unclass    sql.NullInt64
		provRef    sql.NullString
		dispRef    sql.NullString
		dispSrc    sql.NullString
		dispAt     sql.NullTime
		dispHash   sql.NullString
		settleStat sql.NullString
	)
	err := scanner.Scan(
		&c.ID, &c.PaymentID, &c.CaseSequence, &c.PaymentReference,
		&c.StudentID, &c.FeeType,
		&c.CaseType, &c.Status, &c.SplitClassification,
		&c.RefundAmountKobo, &c.CumulativeRefundedKobo,
		&prin, &chg, &unclass,
		&provRef, &dispRef, &dispSrc, &dispAt, &dispHash,
		&c.Reason, &c.CreatedBy, &c.UpdatedBy, &c.CreatedAt, &c.UpdatedAt,
		&c.PaymentStatus, &c.ApprovalStatus, &c.PrincipalAllocationState,
		&c.AllocatedPrincipalKobo, &c.ExcessAmountKobo, &settleStat,
	)
	if err != nil {
		return c, err
	}
	if prin.Valid {
		v := prin.Int64
		c.PrincipalRefundKobo = &v
	}
	if chg.Valid {
		v := chg.Int64
		c.ChargesRefundKobo = &v
	}
	if unclass.Valid {
		v := unclass.Int64
		c.UnclassifiedRefundKobo = &v
	}
	if provRef.Valid {
		v := provRef.String
		c.ProviderRefundRef = &v
	}
	if dispRef.Valid {
		v := dispRef.String
		c.ProviderDisputeRef = &v
	}
	if dispSrc.Valid {
		v := dispSrc.String
		c.DisputeVerificationSrc = &v
	}
	if dispAt.Valid {
		v := dispAt.Time
		c.DisputeVerifiedAt = &v
	}
	if dispHash.Valid {
		v := dispHash.String
		c.DisputePayloadHash = &v
	}
	if settleStat.Valid {
		v := settleStat.String
		c.SettlementStatus = &v
	}
	return c, nil
}

const selectRefundCasesBase = `
	SELECT c.id, c.payment_id, c.case_sequence, c.payment_reference,
	       p.student_id, p.fee_type,
	       c.case_type, c.status, c.split_classification,
	       c.refund_amount_kobo, c.cumulative_refunded_kobo,
	       c.principal_refund_kobo, c.charges_refund_kobo, c.unclassified_refund_kobo,
	       c.provider_refund_ref, c.provider_dispute_ref, c.dispute_verification_source,
	       c.dispute_verified_at, c.dispute_payload_hash,
	       c.reason, c.created_by, c.updated_by, c.created_at, c.updated_at,
	       p.payment_status, COALESCE(p.approval_status, ''), p.principal_allocation_status,
	       p.allocated_principal_kobo, p.excess_amount_kobo, ps.settlement_status
	FROM payment_refund_cases c
	JOIN payments p ON p.id = c.payment_id
	LEFT JOIN payment_settlements ps ON ps.payment_id = p.id
`

func (h *PaymentHandler) queryRefundEvents(ctx context.Context, caseID int64) ([]refundEventDTO, error) {
	rows, err := h.DB.QueryContext(ctx, `
		SELECT e.id, e.refund_case_id, c.payment_id, c.payment_reference,
		       e.event_type, e.previous_status, e.new_status,
		       e.tranche_key, e.tranche_amount_kobo, e.retry_attempt,
		       e.provider_refund_ref, e.provider_refund_id, e.provider_status,
		       e.verified_amount_kobo, e.verified_currency, e.provider_verified_at,
		       e.verification_source, e.provider_payload_hash,
		       e.operation_idempotency_key, e.event_idempotency_key,
		       e.actor, e.actor_role, e.note, e.metadata::text, e.created_at
		FROM payment_refund_events e
		JOIN payment_refund_cases c ON c.id = e.refund_case_id
		WHERE e.refund_case_id = $1
		ORDER BY e.id ASC
	`, caseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	events := make([]refundEventDTO, 0)
	for rows.Next() {
		var (
			ev       refundEventDTO
			prev     sql.NullString
			tKey     sql.NullString
			tAmt     sql.NullInt64
			retryAtt sql.NullInt32
			pRef     sql.NullString
			pID      sql.NullInt64
			pStat    sql.NullString
			vAmt     sql.NullInt64
			vCur     sql.NullString
			vAt      sql.NullTime
			vSrc     sql.NullString
			pHash    sql.NullString
			opIdem   sql.NullString
			evIdem   sql.NullString
			metaRaw  string
		)
		if err := rows.Scan(
			&ev.ID, &ev.RefundCaseID, &ev.PaymentID, &ev.PaymentReference,
			&ev.EventType, &prev, &ev.NewStatus,
			&tKey, &tAmt, &retryAtt,
			&pRef, &pID, &pStat,
			&vAmt, &vCur, &vAt,
			&vSrc, &pHash,
			&opIdem, &evIdem,
			&ev.Actor, &ev.ActorRole, &ev.Note, &metaRaw, &ev.CreatedAt,
		); err != nil {
			return nil, err
		}
		if prev.Valid {
			v := prev.String
			ev.PreviousStatus = &v
		}
		if tKey.Valid {
			v := tKey.String
			ev.TrancheKey = &v
		}
		if tAmt.Valid {
			v := tAmt.Int64
			ev.TrancheAmountKobo = &v
		}
		if retryAtt.Valid {
			v := int(retryAtt.Int32)
			ev.RetryAttempt = &v
		}
		if pRef.Valid {
			v := pRef.String
			ev.ProviderRefundRef = &v
		}
		if pID.Valid {
			v := pID.Int64
			ev.ProviderRefundID = &v
		}
		if pStat.Valid {
			v := pStat.String
			ev.ProviderStatus = &v
		}
		if vAmt.Valid {
			v := vAmt.Int64
			ev.VerifiedAmountKobo = &v
		}
		if vCur.Valid {
			v := vCur.String
			ev.VerifiedCurrency = &v
		}
		if vAt.Valid {
			v := vAt.Time
			ev.ProviderVerifiedAt = &v
		}
		if vSrc.Valid {
			v := vSrc.String
			ev.VerificationSource = &v
		}
		if pHash.Valid {
			v := pHash.String
			ev.ProviderPayloadHash = &v
		}
		if opIdem.Valid {
			v := opIdem.String
			ev.OperationIdempotency = &v
		}
		if evIdem.Valid {
			v := evIdem.String
			ev.EventIdempotency = &v
		}
		if strings.TrimSpace(metaRaw) == "" {
			metaRaw = "{}"
		}
		ev.Metadata = json.RawMessage(metaRaw)
		events = append(events, ev)
	}
	return events, rows.Err()
}

func summarizeTranchesFromEvents(events []refundEventDTO) []refundTrancheSummaryDTO {
	byOp := make(map[string]*refundTrancheSummaryDTO)
	var order []string
	for _, ev := range events {
		if ev.OperationIdempotency == nil || ev.TrancheKey == nil || ev.TrancheAmountKobo == nil {
			continue
		}
		op := *ev.OperationIdempotency
		sum, ok := byOp[op]
		if !ok {
			sum = &refundTrancheSummaryDTO{
				RefundCaseID:            ev.RefundCaseID,
				PaymentID:               ev.PaymentID,
				PaymentReference:        ev.PaymentReference,
				TrancheKey:              *ev.TrancheKey,
				OperationIdempotencyKey: op,
				TrancheAmountKobo:       *ev.TrancheAmountKobo,
				CurrentState:            ev.EventType,
				LastEventAt:             ev.CreatedAt,
			}
			byOp[op] = sum
			order = append(order, op)
		}
		sum.CurrentState = ev.EventType
		sum.LastEventAt = ev.CreatedAt
		if ev.EventType == "tranche_retried" {
			sum.RetryCount++
		}
		if ev.ProviderRefundRef != nil {
			sum.ProviderRefundRef = ev.ProviderRefundRef
		}
		if ev.ProviderRefundID != nil {
			sum.ProviderRefundID = ev.ProviderRefundID
		}
		if ev.ProviderStatus != nil {
			sum.ProviderStatus = ev.ProviderStatus
		}
		if ev.VerifiedAmountKobo != nil {
			sum.VerifiedAmountKobo = ev.VerifiedAmountKobo
		}
		if ev.VerifiedCurrency != nil {
			sum.VerifiedCurrency = ev.VerifiedCurrency
		}
		if ev.ProviderVerifiedAt != nil {
			sum.ProviderVerifiedAt = ev.ProviderVerifiedAt
		}
		if ev.VerificationSource != nil {
			sum.VerificationSource = ev.VerificationSource
		}
		if ev.ProviderPayloadHash != nil {
			sum.ProviderPayloadHash = ev.ProviderPayloadHash
		}
	}
	out := make([]refundTrancheSummaryDTO, 0, len(order))
	for _, op := range order {
		out = append(out, *byOp[op])
	}
	return out
}

// ListRefundCases returns refund cases filtered by status, case_type, payment_id, or payment_reference.
func (h *PaymentHandler) ListRefundCases(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireRefundMainAdmin(w, r); !ok {
		return
	}
	if !isMigration040Applied(h.DB) {
		writeJSONError(w, http.StatusConflict, "Refund management requires Migration 040")
		return
	}

	query := selectRefundCasesBase + " WHERE 1=1"
	var args []interface{}
	argN := 1

	if st := strings.TrimSpace(r.URL.Query().Get("status")); st != "" {
		query += " AND c.status = $" + strconv.Itoa(argN)
		args = append(args, st)
		argN++
	}
	if ct := strings.TrimSpace(r.URL.Query().Get("case_type")); ct != "" {
		query += " AND c.case_type = $" + strconv.Itoa(argN)
		args = append(args, ct)
		argN++
	}
	if pidStr := strings.TrimSpace(r.URL.Query().Get("payment_id")); pidStr != "" {
		pid, err := strconv.ParseInt(pidStr, 10, 64)
		if err != nil || pid <= 0 {
			writeJSONError(w, http.StatusBadRequest, "Invalid payment_id filter")
			return
		}
		query += " AND c.payment_id = $" + strconv.Itoa(argN)
		args = append(args, pid)
		argN++
	}
	if pref := strings.TrimSpace(r.URL.Query().Get("payment_reference")); pref != "" {
		query += " AND c.payment_reference = $" + strconv.Itoa(argN)
		args = append(args, pref)
		argN++
	}
	query += " ORDER BY c.updated_at DESC, c.id DESC LIMIT 200"

	rows, err := h.DB.QueryContext(r.Context(), query, args...)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to list refund cases")
		return
	}
	defer rows.Close()

	cases := make([]refundCaseDTO, 0)
	for rows.Next() {
		item, scanErr := scanRefundCaseRow(rows)
		if scanErr != nil {
			writeJSONError(w, http.StatusInternalServerError, "Failed to scan refund case")
			return
		}
		cases = append(cases, item)
	}
	if err := rows.Err(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to read refund cases")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"cases": cases,
		"count": len(cases),
	})
}

// GetRefundCaseDetail returns full refund case details, exposure summary, tranche summary, and event history.
func (h *PaymentHandler) GetRefundCaseDetail(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireRefundMainAdmin(w, r); !ok {
		return
	}
	if !isMigration040Applied(h.DB) {
		writeJSONError(w, http.StatusConflict, "Refund management requires Migration 040")
		return
	}
	caseID, ok := parsePositiveIDVar(w, r, "id")
	if !ok {
		return
	}
	ctx := r.Context()

	c, err := scanRefundCaseRow(h.DB.QueryRowContext(ctx, selectRefundCasesBase+" WHERE c.id = $1", caseID))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeJSONError(w, http.StatusNotFound, "Refund case not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "Failed to load refund case")
		return
	}

	events, err := h.queryRefundEvents(ctx, caseID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to load refund event history")
		return
	}
	tranches := summarizeTranchesFromEvents(events)

	var (
		verifiedGross sql.NullInt64
		confirmedSum  int64
		activeResSum  int64
	)
	if err := h.DB.QueryRowContext(ctx, `
		SELECT fn_verified_refundable_gross_kobo($1),
		       COALESCE(SUM(cumulative_refunded_kobo), 0)::BIGINT,
		       COALESCE(SUM(
		           CASE WHEN status NOT IN ('refund_confirmed', 'refund_partially_confirmed', 'resolved_no_refund')
		                THEN refund_amount_kobo - cumulative_refunded_kobo
		                ELSE 0 END
		       ), 0)::BIGINT
		FROM payment_refund_cases
		WHERE payment_id = $1
	`, c.PaymentID).Scan(&verifiedGross, &confirmedSum, &activeResSum); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to compute payment refund exposure")
		return
	}

	totalExposure, _ := helpers.SafeAddInt64(confirmedSum, activeResSum)
	var verifiedGrossPtr *int64
	var remainingExposurePtr *int64
	if verifiedGross.Valid {
		v := verifiedGross.Int64
		verifiedGrossPtr = &v
		rem := v - totalExposure
		if rem < 0 {
			rem = 0
		}
		remainingExposurePtr = &rem
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"case":     c,
		"events":   events,
		"tranches": tranches,
		"exposure": map[string]interface{}{
			"payment_id":                     c.PaymentID,
			"payment_reference":              c.PaymentReference,
			"confirmed_refunded_kobo":        confirmedSum,
			"active_reserved_kobo":           activeResSum,
			"total_exposure_kobo":            totalExposure,
			"verified_refundable_gross_kobo": verifiedGrossPtr,
			"remaining_exposure_kobo":        remainingExposurePtr,
		},
	})
}

// GetRefundCaseEvents returns the append-only audit event stream for a refund case.
func (h *PaymentHandler) GetRefundCaseEvents(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireRefundMainAdmin(w, r); !ok {
		return
	}
	if !isMigration040Applied(h.DB) {
		writeJSONError(w, http.StatusConflict, "Refund management requires Migration 040")
		return
	}
	caseID, ok := parsePositiveIDVar(w, r, "id")
	if !ok {
		return
	}
	ctx := r.Context()

	var paymentID int64
	var paymentRef string
	if err := h.DB.QueryRowContext(ctx, `SELECT payment_id, payment_reference FROM payment_refund_cases WHERE id = $1`, caseID).Scan(&paymentID, &paymentRef); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeJSONError(w, http.StatusNotFound, "Refund case not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "Failed to load refund case")
		return
	}

	events, err := h.queryRefundEvents(ctx, caseID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to load refund events")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"refund_case_id":    caseID,
		"payment_id":        paymentID,
		"payment_reference": paymentRef,
		"events":            events,
		"count":             len(events),
	})
}

// GetRefundCaseTranches returns the tranche summary and underlying tranche events for a refund case.
func (h *PaymentHandler) GetRefundCaseTranches(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireRefundMainAdmin(w, r); !ok {
		return
	}
	if !isMigration040Applied(h.DB) {
		writeJSONError(w, http.StatusConflict, "Refund management requires Migration 040")
		return
	}
	caseID, ok := parsePositiveIDVar(w, r, "id")
	if !ok {
		return
	}
	ctx := r.Context()

	var paymentID int64
	var paymentRef string
	var refundAmountKobo, cumRefundedKobo int64
	if err := h.DB.QueryRowContext(ctx, `
		SELECT payment_id, payment_reference, refund_amount_kobo, cumulative_refunded_kobo
		FROM payment_refund_cases WHERE id = $1
	`, caseID).Scan(&paymentID, &paymentRef, &refundAmountKobo, &cumRefundedKobo); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeJSONError(w, http.StatusNotFound, "Refund case not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "Failed to load refund case")
		return
	}

	events, err := h.queryRefundEvents(ctx, caseID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to load tranche events")
		return
	}
	tranches := summarizeTranchesFromEvents(events)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"refund_case_id":           caseID,
		"payment_id":               paymentID,
		"payment_reference":        paymentRef,
		"refund_amount_kobo":       refundAmountKobo,
		"cumulative_refunded_kobo": cumRefundedKobo,
		"tranches":                 tranches,
		"count":                    len(tranches),
	})
}

// GetRefundProviderVerification returns recorded Paystack dispute/refund verification evidence
// for a refund case, and optionally runs a read-only Paystack GET lookup when ?live=true.
func (h *PaymentHandler) GetRefundProviderVerification(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireRefundMainAdmin(w, r); !ok {
		return
	}
	if !isMigration040Applied(h.DB) {
		writeJSONError(w, http.StatusConflict, "Refund management requires Migration 040")
		return
	}
	caseID, ok := parsePositiveIDVar(w, r, "id")
	if !ok {
		return
	}
	ctx := r.Context()

	c, err := scanRefundCaseRow(h.DB.QueryRowContext(ctx, selectRefundCasesBase+" WHERE c.id = $1", caseID))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeJSONError(w, http.StatusNotFound, "Refund case not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "Failed to load refund case")
		return
	}

	events, err := h.queryRefundEvents(ctx, caseID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to load refund events")
		return
	}

	var confirmedEvidences []map[string]interface{}
	for _, ev := range events {
		if ev.EventType == "tranche_confirmed" {
			confirmedEvidences = append(confirmedEvidences, map[string]interface{}{
				"event_id":              ev.ID,
				"tranche_key":           ev.TrancheKey,
				"provider_refund_id":    ev.ProviderRefundID,
				"provider_refund_ref":   ev.ProviderRefundRef,
				"provider_status":       ev.ProviderStatus,
				"verified_amount_kobo":  ev.VerifiedAmountKobo,
				"verified_currency":     ev.VerifiedCurrency,
				"provider_verified_at":  ev.ProviderVerifiedAt,
				"verification_source":   ev.VerificationSource,
				"provider_payload_hash": ev.ProviderPayloadHash,
			})
		}
	}
	if confirmedEvidences == nil {
		confirmedEvidences = []map[string]interface{}{}
	}

	var disputeVerification interface{}
	if c.ProviderDisputeRef != nil {
		disputeVerification = map[string]interface{}{
			"provider_dispute_ref":        c.ProviderDisputeRef,
			"dispute_verification_source": c.DisputeVerificationSrc,
			"dispute_verified_at":         c.DisputeVerifiedAt,
			"dispute_payload_hash":        c.DisputePayloadHash,
		}
	}

	var liveCheck interface{}
	if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("live")), "true") {
		verifier, vOK := h.refundVerifier()
		if !vOK {
			writeJSONError(w, http.StatusInternalServerError, "Payment gateway is not configured")
			return
		}
		liveMap := map[string]interface{}{}
		if refunds, rErr := verifier.FindRefundByReference(c.PaymentReference); rErr == nil {
			liveMap["refunds"] = refunds
		} else {
			liveMap["refund_lookup_error"] = rErr.Error()
		}
		if c.ProviderDisputeRef != nil && strings.TrimSpace(*c.ProviderDisputeRef) != "" {
			if disp, dErr := verifier.FetchDisputeByID(*c.ProviderDisputeRef); dErr == nil {
				liveMap["dispute"] = disp
			} else {
				liveMap["dispute_lookup_error"] = dErr.Error()
			}
		}
		liveCheck = liveMap
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"refund_case_id":         caseID,
		"payment_id":             c.PaymentID,
		"payment_reference":      c.PaymentReference,
		"case_status":            c.Status,
		"dispute_verification":   disputeVerification,
		"confirmed_tranches":     confirmedEvidences,
		"live_provider_snapshot": liveCheck,
	})
}

// GetRefundReconciliationStatus returns reconciliation status across payments needing
// manual reconciliation/review and open refund cases or unresolved submitted tranches.
func (h *PaymentHandler) GetRefundReconciliationStatus(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireRefundMainAdmin(w, r); !ok {
		return
	}
	if !isMigration040Applied(h.DB) {
		writeJSONError(w, http.StatusConflict, "Refund management requires Migration 040")
		return
	}
	ctx := r.Context()

	type paymentReconItem struct {
		PaymentID          int64   `json:"payment_id"`
		PaymentReference   string  `json:"payment_reference"`
		StudentID          int64   `json:"student_id"`
		FeeType            string  `json:"fee_type"`
		PaymentStatus      string  `json:"payment_status"`
		ApprovalStatus     string  `json:"approval_status"`
		InitState          *string `json:"init_state,omitempty"`
		AllocStatus        string  `json:"principal_allocation_status"`
		ManualReviewReason *string `json:"manual_review_reason,omitempty"`
		ExcessAmountKobo   int64   `json:"excess_amount_kobo"`
	}

	pRows, err := h.DB.QueryContext(ctx, `
		SELECT id, COALESCE(payment_reference, ''), student_id, fee_type,
		       payment_status, COALESCE(approval_status, ''), init_state,
		       principal_allocation_status, manual_review_reason, excess_amount_kobo
		FROM payments
		WHERE init_state IN ('init_uncertain', 'manual_review_required')
		   OR principal_allocation_status = 'manual_reconciliation_required'
		   OR excess_amount_kobo > 0
		ORDER BY id DESC
		LIMIT 200
	`)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to query payment reconciliation status")
		return
	}
	defer pRows.Close()

	flaggedPayments := make([]paymentReconItem, 0)
	for pRows.Next() {
		var item paymentReconItem
		var initSt, reason sql.NullString
		if scanErr := pRows.Scan(
			&item.PaymentID, &item.PaymentReference, &item.StudentID, &item.FeeType,
			&item.PaymentStatus, &item.ApprovalStatus, &initSt,
			&item.AllocStatus, &reason, &item.ExcessAmountKobo,
		); scanErr != nil {
			writeJSONError(w, http.StatusInternalServerError, "Failed to scan payment reconciliation item")
			return
		}
		if initSt.Valid {
			v := initSt.String
			item.InitState = &v
		}
		if reason.Valid {
			v := reason.String
			item.ManualReviewReason = &v
		}
		flaggedPayments = append(flaggedPayments, item)
	}
	if err := pRows.Err(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to iterate payment reconciliation items")
		return
	}

	rcRows, err := h.DB.QueryContext(ctx, selectRefundCasesBase+`
		WHERE c.status NOT IN ('refund_confirmed', 'refund_partially_confirmed', 'resolved_no_refund')
		ORDER BY c.updated_at DESC, c.id DESC
		LIMIT 200
	`)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to query active refund cases")
		return
	}
	defer rcRows.Close()

	activeCases := make([]refundCaseDTO, 0)
	for rcRows.Next() {
		item, scanErr := scanRefundCaseRow(rcRows)
		if scanErr != nil {
			writeJSONError(w, http.StatusInternalServerError, "Failed to scan active refund case")
			return
		}
		activeCases = append(activeCases, item)
	}
	if err := rcRows.Err(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to iterate active refund cases")
		return
	}

	var unresolvedTranches int
	if err := h.DB.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM payment_refund_events sub
		WHERE sub.event_type = 'tranche_submitted'
		  AND NOT EXISTS (
		      SELECT 1
		      FROM payment_refund_events term
		      WHERE term.refund_case_id = sub.refund_case_id
		        AND term.operation_idempotency_key = sub.operation_idempotency_key
		        AND term.event_type IN ('tranche_confirmed', 'tranche_failed')
		  )
	`).Scan(&unresolvedTranches); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to count unresolved refund tranches")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"flagged_payments":           flaggedPayments,
		"flagged_payment_count":      len(flaggedPayments),
		"active_refund_cases":        activeCases,
		"active_refund_case_count":   len(activeCases),
		"unresolved_tranche_count":   unresolvedTranches,
	})
}

// GetRefundAuditHistory returns traceable administrative audit records across
// payment_refund_events and payment_approval_events without exposing secrets or PII.
func (h *PaymentHandler) GetRefundAuditHistory(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireRefundMainAdmin(w, r); !ok {
		return
	}
	if !isMigration040Applied(h.DB) {
		writeJSONError(w, http.StatusConflict, "Refund audit history requires Migration 040")
		return
	}
	ctx := r.Context()

	limit := 100
	if limStr := strings.TrimSpace(r.URL.Query().Get("limit")); limStr != "" {
		if parsed, err := strconv.Atoi(limStr); err == nil && parsed > 0 && parsed <= 500 {
			limit = parsed
		}
	}

	var filterPaymentID *int64
	if pidStr := strings.TrimSpace(r.URL.Query().Get("payment_id")); pidStr != "" {
		pid, err := strconv.ParseInt(pidStr, 10, 64)
		if err != nil || pid <= 0 {
			writeJSONError(w, http.StatusBadRequest, "Invalid payment_id filter")
			return
		}
		filterPaymentID = &pid
	}

	var filterCaseID *int64
	if cidStr := strings.TrimSpace(r.URL.Query().Get("refund_case_id")); cidStr != "" {
		cid, err := strconv.ParseInt(cidStr, 10, 64)
		if err != nil || cid <= 0 {
			writeJSONError(w, http.StatusBadRequest, "Invalid refund_case_id filter")
			return
		}
		filterCaseID = &cid
	}
	filterActor := strings.TrimSpace(r.URL.Query().Get("actor"))
	filterEventType := strings.TrimSpace(r.URL.Query().Get("event_type"))

	refundQuery := `
		SELECT e.id, e.refund_case_id, c.payment_id, c.payment_reference,
		       e.event_type, e.previous_status, e.new_status,
		       e.tranche_key, e.tranche_amount_kobo, e.retry_attempt,
		       e.provider_refund_ref, e.provider_refund_id, e.provider_status,
		       e.verified_amount_kobo, e.verified_currency, e.provider_verified_at,
		       e.verification_source, e.provider_payload_hash,
		       e.operation_idempotency_key, e.event_idempotency_key,
		       e.actor, e.actor_role, e.note, e.metadata::text, e.created_at
		FROM payment_refund_events e
		JOIN payment_refund_cases c ON c.id = e.refund_case_id
		WHERE 1=1
	`
	var args []interface{}
	argN := 1
	if filterPaymentID != nil {
		refundQuery += " AND c.payment_id = $" + strconv.Itoa(argN)
		args = append(args, *filterPaymentID)
		argN++
	}
	if filterCaseID != nil {
		refundQuery += " AND e.refund_case_id = $" + strconv.Itoa(argN)
		args = append(args, *filterCaseID)
		argN++
	}
	if filterActor != "" {
		refundQuery += " AND e.actor = $" + strconv.Itoa(argN)
		args = append(args, filterActor)
		argN++
	}
	if filterEventType != "" {
		refundQuery += " AND e.event_type = $" + strconv.Itoa(argN)
		args = append(args, filterEventType)
		argN++
	}
	refundQuery += " ORDER BY e.id DESC LIMIT $" + strconv.Itoa(argN)
	args = append(args, limit)

	rows, err := h.DB.QueryContext(ctx, refundQuery, args...)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to query refund audit history")
		return
	}
	defer rows.Close()

	refundEvents := make([]refundEventDTO, 0)
	for rows.Next() {
		var (
			ev       refundEventDTO
			prev     sql.NullString
			tKey     sql.NullString
			tAmt     sql.NullInt64
			retryAtt sql.NullInt32
			pRef     sql.NullString
			pID      sql.NullInt64
			pStat    sql.NullString
			vAmt     sql.NullInt64
			vCur     sql.NullString
			vAt      sql.NullTime
			vSrc     sql.NullString
			pHash    sql.NullString
			opIdem   sql.NullString
			evIdem   sql.NullString
			metaRaw  string
		)
		if scanErr := rows.Scan(
			&ev.ID, &ev.RefundCaseID, &ev.PaymentID, &ev.PaymentReference,
			&ev.EventType, &prev, &ev.NewStatus,
			&tKey, &tAmt, &retryAtt,
			&pRef, &pID, &pStat,
			&vAmt, &vCur, &vAt,
			&vSrc, &pHash,
			&opIdem, &evIdem,
			&ev.Actor, &ev.ActorRole, &ev.Note, &metaRaw, &ev.CreatedAt,
		); scanErr != nil {
			writeJSONError(w, http.StatusInternalServerError, "Failed to scan refund audit event")
			return
		}
		if prev.Valid {
			v := prev.String
			ev.PreviousStatus = &v
		}
		if tKey.Valid {
			v := tKey.String
			ev.TrancheKey = &v
		}
		if tAmt.Valid {
			v := tAmt.Int64
			ev.TrancheAmountKobo = &v
		}
		if retryAtt.Valid {
			v := int(retryAtt.Int32)
			ev.RetryAttempt = &v
		}
		if pRef.Valid {
			v := pRef.String
			ev.ProviderRefundRef = &v
		}
		if pID.Valid {
			v := pID.Int64
			ev.ProviderRefundID = &v
		}
		if pStat.Valid {
			v := pStat.String
			ev.ProviderStatus = &v
		}
		if vAmt.Valid {
			v := vAmt.Int64
			ev.VerifiedAmountKobo = &v
		}
		if vCur.Valid {
			v := vCur.String
			ev.VerifiedCurrency = &v
		}
		if vAt.Valid {
			v := vAt.Time
			ev.ProviderVerifiedAt = &v
		}
		if vSrc.Valid {
			v := vSrc.String
			ev.VerificationSource = &v
		}
		if pHash.Valid {
			v := pHash.String
			ev.ProviderPayloadHash = &v
		}
		if opIdem.Valid {
			v := opIdem.String
			ev.OperationIdempotency = &v
		}
		if evIdem.Valid {
			v := evIdem.String
			ev.EventIdempotency = &v
		}
		if strings.TrimSpace(metaRaw) == "" {
			metaRaw = "{}"
		}
		ev.Metadata = json.RawMessage(metaRaw)
		refundEvents = append(refundEvents, ev)
	}
	if err := rows.Err(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to iterate refund audit events")
		return
	}

	type approvalAuditItem struct {
		ID               int64     `json:"id"`
		PaymentID        int64     `json:"payment_id"`
		PaymentReference string    `json:"payment_reference"`
		PreviousStatus   string    `json:"previous_status"`
		NewStatus        string    `json:"new_status"`
		DecidedBy        string    `json:"decided_by"`
		Reason           string    `json:"reason"`
		CreatedAt        time.Time `json:"created_at"`
	}

	approvalEvents := make([]approvalAuditItem, 0)
	if filterCaseID == nil {
		appQuery := `
			SELECT e.id, e.payment_id, COALESCE(p.payment_reference, ''),
			       e.previous_status, e.new_status, e.decided_by, e.reason, e.created_at
			FROM payment_approval_events e
			JOIN payments p ON p.id = e.payment_id
			WHERE 1=1
		`
		var appArgs []interface{}
		appArgN := 1
		if filterPaymentID != nil {
			appQuery += " AND e.payment_id = $" + strconv.Itoa(appArgN)
			appArgs = append(appArgs, *filterPaymentID)
			appArgN++
		}
		if filterActor != "" {
			appQuery += " AND e.decided_by = $" + strconv.Itoa(appArgN)
			appArgs = append(appArgs, filterActor)
			appArgN++
		}
		appQuery += " ORDER BY e.id DESC LIMIT $" + strconv.Itoa(appArgN)
		appArgs = append(appArgs, limit)

		appRows, err := h.DB.QueryContext(ctx, appQuery, appArgs...)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Failed to query approval audit history")
			return
		}
		defer appRows.Close()
		for appRows.Next() {
			var item approvalAuditItem
			if scanErr := appRows.Scan(
				&item.ID, &item.PaymentID, &item.PaymentReference,
				&item.PreviousStatus, &item.NewStatus, &item.DecidedBy, &item.Reason, &item.CreatedAt,
			); scanErr != nil {
				writeJSONError(w, http.StatusInternalServerError, "Failed to scan approval audit event")
				return
			}
			approvalEvents = append(approvalEvents, item)
		}
		if err := appRows.Err(); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Failed to iterate approval audit events")
			return
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"refund_events":   refundEvents,
		"approval_events": approvalEvents,
	})
}

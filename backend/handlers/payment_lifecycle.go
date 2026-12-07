package handlers

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"

	"school-backend/config"
	"school-backend/helpers"
	"school-backend/models"
	"school-backend/services"

	"github.com/jackc/pgx/v5/pgconn"
)

type paymentInitParams struct {
	studentDBID        int
	studentName        string
	studentEmail       string
	studentClass       string
	studentRegNumber   string
	sessionID          int
	termID             int
	feeType            string
	amountDue          float64
	scopeKey           string
	callbackURL        string
	idempotencyKey     string
	leaseToken         string
	total              float64
	amountKobo         int64
	calcRes            *services.PaymentCalculationResult
	migration038Active bool
	migration040Active bool
	snapshotJSON       string
}

type existingInitAttempt struct {
	id               int
	reference        string
	amountPaid       float64
	grossAmountKobo  int64
	configVersion    string
	settlementMode   string
	feeType          string
	sessionID        int
	termID           int
	paymentStatus    string
	initState        string
	leaseActive      bool
	leaseToken       string
	authorizationURL string
	accessCode       string
	idempotencyKey   string
}

func generateLeaseToken() (string, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func (a *existingInitAttempt) isReplayableFor(p paymentInitParams, settlementMode string) bool {
	return a.initState == models.PaymentInitReady &&
		a.paymentStatus == models.PaymentStatusPending &&
		a.authorizationURL != "" &&
		a.grossAmountKobo == p.calcRes.GrossPayableKobo &&
		a.configVersion == p.calcRes.ConfigVersion &&
		a.settlementMode == settlementMode
}

func (a *existingInitAttempt) asModel() models.Payment {
	return models.Payment{
		ID:               a.id,
		StudentID:        0,
		AmountPaid:       a.amountPaid,
		PaymentReference: a.reference,
		PaymentStatus:    a.paymentStatus,
		FeeType:          a.feeType,
	}
}

func (p paymentInitParams) settlementMode() string {
	if p.calcRes != nil && p.calcRes.SplitEnabled {
		return "split"
	}
	return "standard"
}

// initializePaymentWithLifecycle coordinates cross-instance payment
// initialization using an in-database lease, scope-locked pre-checks,
// pre-supersede Paystack verification, idempotent replay, and conditional
// state transitions without holding any database transaction across HTTP I/O.
func (h *PaymentHandler) initializePaymentWithLifecycle(w http.ResponseWriter, r *http.Request, p paymentInitParams) {
	ctx := r.Context()

	var (
		paymentID int64
		reference string
	)

	// Allow one recovery pass when an existing expired/uncertain/supersedable
	// attempt must be verified with Paystack before issuing a fresh reference.
	for attempt := 0; attempt < 2; attempt++ {
		replay, verifyTarget, updatedP, createdID, createdRef, handled := h.prepareInitOrVerifyClaim(ctx, w, p)
		p = updatedP
		if handled {
			return
		}
		if replay != nil {
			h.writePaymentInitResponse(w, replay.reference, replay.authorizationURL, replay.accessCode, p)
			return
		}
		if verifyTarget != nil {
			replayed, keepGoing := h.verifyAndResolveExistingAttempt(ctx, w, p, *verifyTarget)
			if replayed != nil {
				h.writePaymentInitResponse(w, replayed.reference, replayed.authorizationURL, replayed.accessCode, p)
				return
			}
			if !keepGoing {
				return
			}
			continue
		}
		paymentID = createdID
		reference = createdRef
		break
	}

	if paymentID == 0 || reference == "" {
		writeJSONError(w, http.StatusConflict, "Unable to acquire an exclusive payment initialization slot. Please try again.")
		return
	}

	metadata := map[string]interface{}{
		"student_id":     p.studentDBID,
		"reg_number":     p.studentRegNumber,
		"fee_type":       p.feeType,
		"session_id":     p.sessionID,
		"term_id":        p.termID,
		"principal_kobo": p.calcRes.PrincipalKobo,
		"charges_kobo":   p.calcRes.TotalChargesKobo,
	}

	var authorizationURL, accessCode string
	var err error
	if p.calcRes.SplitEnabled {
		authorizationURL, accessCode, err = h.PaystackService.InitializeSplitTransaction(
			p.studentEmail, p.amountKobo, reference, p.callbackURL,
			p.calcRes.ChargesSubaccount, p.calcRes.TransactionChargeKobo, string(p.calcRes.FeeBearer), metadata,
		)
	} else {
		authorizationURL, accessCode, err = h.PaystackService.InitializeTransaction(
			p.studentEmail, p.amountKobo, reference, p.callbackURL, metadata,
		)
	}
	if err != nil {
		h.handlePaystackInitError(ctx, w, p, paymentID, reference, err)
		return
	}

	if ok := h.persistReadyCheckout(ctx, w, p, paymentID, reference, authorizationURL, accessCode); !ok {
		return
	}

	h.writePaymentInitResponse(w, reference, authorizationURL, accessCode, p)
}

func (h *PaymentHandler) prepareInitOrVerifyClaim(
	ctx context.Context,
	w http.ResponseWriter,
	p paymentInitParams,
) (replay *existingInitAttempt, verifyTarget *existingInitAttempt, updatedP paymentInitParams, createdID int64, createdRef string, handled bool) {
	updatedP = p
	tx, err := h.DB.BeginTx(ctx, nil)
	if err != nil {
		log.Printf("failed to begin payment initialization transaction for student %d: %v", p.studentDBID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to start payment")
		return nil, nil, updatedP, 0, "", true
	}
	defer tx.Rollback()

	// Tier 1: Transaction-scoped advisory lock on normalized scope key.
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", p.scopeKey); err != nil {
		log.Printf("failed to acquire payment transaction lock for student %d: %v", p.studentDBID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to start payment")
		return nil, nil, updatedP, 0, "", true
	}

	if p.migration040Active {
		return h.prepareInitOrVerifyClaim040(ctx, tx, w, updatedP)
	}

	var alreadyPaid float64
	if err := tx.QueryRowContext(ctx,
		"SELECT COALESCE(SUM(amount_paid), 0) FROM payments WHERE student_id = $1 AND academic_session_id = $2 AND term_id = $3 AND LOWER(fee_type) = LOWER($4) AND payment_status = 'success' AND approval_status = 'approved'",
		p.studentDBID, p.sessionID, p.termID, p.feeType,
	).Scan(&alreadyPaid); err != nil {
		log.Printf("failed to recheck paid balance inside lock for student %d: %v", p.studentDBID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to check existing payments")
		return nil, nil, updatedP, 0, "", true
	}
	if p.amountDue-alreadyPaid <= 0 {
		writeJSONError(w, http.StatusBadRequest, "There is nothing outstanding for this fee")
		return nil, nil, updatedP, 0, "", true
	}

	var awaitingApproval float64
	if err := tx.QueryRowContext(ctx,
		"SELECT COALESCE(SUM(amount_paid), 0) FROM payments WHERE student_id = $1 AND academic_session_id = $2 AND term_id = $3 AND LOWER(fee_type) = LOWER($4) AND payment_status = 'success' AND approval_status = 'pending'",
		p.studentDBID, p.sessionID, p.termID, p.feeType,
	).Scan(&awaitingApproval); err != nil {
		log.Printf("failed to recheck awaiting-approval balance inside lock for student %d: %v", p.studentDBID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to check existing payments")
		return nil, nil, updatedP, 0, "", true
	}
	if awaitingApproval > 0 {
		writeJSONError(w, http.StatusConflict,
			"A payment for this fee has been received and is waiting for the school to approve it. "+
				"Your balance will update once it is approved. Please contact the school office if you have any questions.")
		return nil, nil, updatedP, 0, "", true
	}

	if p.idempotencyKey != "" {
		var idem existingInitAttempt
		err := tx.QueryRowContext(ctx, `
			SELECT id, COALESCE(payment_reference, ''), amount_paid,
			       COALESCE(gross_amount_kobo, ROUND(amount_paid * 100)::BIGINT),
			       COALESCE(config_version, ''), COALESCE(settlement_mode, ''),
			       fee_type, COALESCE(academic_session_id, 0), COALESCE(term_id, 0),
			       payment_status, COALESCE(init_state, ''),
			       (init_lease_expires_at IS NOT NULL AND init_lease_expires_at > NOW()) AS lease_active,
			       COALESCE(authorization_url, ''), COALESCE(access_code, ''),
			       COALESCE(idempotency_key, '')
			FROM payments
			WHERE student_id = $1 AND idempotency_key = $2
			FOR UPDATE
		`, p.studentDBID, p.idempotencyKey).Scan(
			&idem.id, &idem.reference, &idem.amountPaid, &idem.grossAmountKobo,
			&idem.configVersion, &idem.settlementMode,
			&idem.feeType, &idem.sessionID, &idem.termID,
			&idem.paymentStatus, &idem.initState, &idem.leaseActive,
			&idem.authorizationURL, &idem.accessCode, &idem.idempotencyKey,
		)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			log.Printf("failed to inspect idempotency key for student %d: %v", p.studentDBID, err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to start payment")
			return nil, nil, updatedP, 0, "", true
		}
		if err == nil {
			if idem.sessionID != p.sessionID || idem.termID != p.termID || !strings.EqualFold(idem.feeType, p.feeType) ||
				idem.grossAmountKobo != p.calcRes.GrossPayableKobo || idem.configVersion != p.calcRes.ConfigVersion || idem.settlementMode != p.settlementMode() {
				writeJSONError(w, http.StatusConflict, "This idempotency key has already been used for a different payment request.")
				return nil, nil, updatedP, 0, "", true
			}
			if idem.paymentStatus == models.PaymentStatusSuccess {
				writeJSONError(w, http.StatusConflict,
					"A payment for this fee has already been received and is awaiting school approval.")
				return nil, nil, updatedP, 0, "", true
			}
			if idem.leaseActive {
				writeJSONError(w, http.StatusConflict, "A payment initialization for this fee is already in progress. Please wait a moment and try again.")
				return nil, nil, updatedP, 0, "", true
			}
			if idem.isReplayableFor(p, p.settlementMode()) {
				return &idem, nil, updatedP, 0, "", false
			}
			if idem.initState == models.PaymentInitFailed || idem.initState == models.PaymentInitSuperseded || idem.paymentStatus == models.PaymentStatusFailed {
				writeJSONError(w, http.StatusConflict, "This payment initialization attempt can no longer be retried. Please start a new payment attempt.")
				return nil, nil, updatedP, 0, "", true
			}
		}
	}

	var existing existingInitAttempt
	scopeErr := tx.QueryRowContext(ctx, `
		SELECT id, COALESCE(payment_reference, ''), amount_paid,
		       COALESCE(gross_amount_kobo, ROUND(amount_paid * 100)::BIGINT),
		       COALESCE(config_version, ''), COALESCE(settlement_mode, ''),
		       fee_type, payment_status, COALESCE(init_state, ''),
		       (init_lease_expires_at IS NOT NULL AND init_lease_expires_at > NOW()) AS lease_active,
		       COALESCE(authorization_url, ''), COALESCE(access_code, ''),
		       COALESCE(idempotency_key, '')
		FROM payments
		WHERE student_id = $1
		  AND academic_session_id = $2
		  AND term_id = $3
		  AND LOWER(fee_type) = LOWER($4)
		  AND (
		      (init_state IN ('initializing', 'ready', 'init_uncertain') AND payment_status IN ('pending', 'abandoned'))
		      OR (init_state IS NULL AND payment_status = 'pending')
		  )
		ORDER BY id DESC
		LIMIT 1
		FOR UPDATE
	`, p.studentDBID, p.sessionID, p.termID, p.feeType).Scan(
		&existing.id, &existing.reference, &existing.amountPaid, &existing.grossAmountKobo,
		&existing.configVersion, &existing.settlementMode,
		&existing.feeType, &existing.paymentStatus, &existing.initState, &existing.leaseActive,
		&existing.authorizationURL, &existing.accessCode, &existing.idempotencyKey,
	)
	if scopeErr != nil && !errors.Is(scopeErr, sql.ErrNoRows) {
		log.Printf("failed to inspect active payment scope for student %d: %v", p.studentDBID, scopeErr)
		writeJSONError(w, http.StatusInternalServerError, "Failed to start payment")
		return nil, nil, updatedP, 0, "", true
	}

	if scopeErr == nil {
		if existing.leaseActive {
			writeJSONError(w, http.StatusConflict, "A payment initialization for this fee is already in progress. Please wait a moment and try again.")
			return nil, nil, updatedP, 0, "", true
		}

		if _, err := tx.ExecContext(ctx, `
			UPDATE payments
			SET init_lease_expires_at = NOW() + ($2 * interval '1 second')
			WHERE id = $1
		`, existing.id, int(paymentVerifyClaimDuration.Seconds())); err != nil {
			log.Printf("failed to claim verification lease for payment %d: %v", existing.id, err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to verify previous payment attempt")
			return nil, nil, updatedP, 0, "", true
		}
		if err := tx.Commit(); err != nil {
			log.Printf("failed to commit verification lease for payment %d: %v", existing.id, err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to verify previous payment attempt")
			return nil, nil, updatedP, 0, "", true
		}
		existing.sessionID = p.sessionID
		existing.termID = p.termID
		return nil, &existing, updatedP, 0, "", false
	}

	createdID, createdRef, err = h.insertInitializingPayment(ctx, tx, p)
	if err != nil {
		if isPgUniqueViolation(err) {
			writeJSONError(w, http.StatusConflict, "A payment initialization for this fee is already in progress. Please wait a moment and try again.")
			return nil, nil, updatedP, 0, "", true
		}
		writeJSONError(w, http.StatusInternalServerError, "Failed to start payment")
		return nil, nil, updatedP, 0, "", true
	}

	if err := tx.Commit(); err != nil {
		log.Printf("failed to commit payment initialization lease for student %d (%s): %v", p.studentDBID, createdRef, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to start payment")
		return nil, nil, updatedP, 0, "", true
	}
	return nil, nil, updatedP, createdID, createdRef, false
}

func (h *PaymentHandler) prepareInitOrVerifyClaim040(
	ctx context.Context,
	tx *sql.Tx,
	w http.ResponseWriter,
	p paymentInitParams,
) (replay *existingInitAttempt, verifyTarget *existingInitAttempt, updatedP paymentInitParams, createdID int64, createdRef string, handled bool) {
	updatedP = p
	scopeFeeKey := helpers.FeeTypeScopeKey(p.feeType)

	// Tier 2: Lock active student row FOR SHARE to revalidate class/email.
	var studentName, studentEmail, studentClass, studentRegNumber string
	if err := tx.QueryRowContext(ctx, `
		SELECT full_name, email, class, reg_number
		FROM students
		WHERE id = $1 AND status = 'active'
		FOR SHARE
	`, p.studentDBID).Scan(&studentName, &studentEmail, &studentClass, &studentRegNumber); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeJSONError(w, http.StatusNotFound, "Student not found")
			return nil, nil, updatedP, 0, "", true
		}
		log.Printf("failed to lock student %d inside TX1: %v", p.studentDBID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to start payment")
		return nil, nil, updatedP, 0, "", true
	}
	if strings.TrimSpace(studentEmail) == "" {
		writeJSONError(w, http.StatusBadRequest, "Your account has no email on file; contact the school office")
		return nil, nil, updatedP, 0, "", true
	}
	updatedP.studentName = studentName
	updatedP.studentEmail = studentEmail
	updatedP.studentClass = studentClass
	updatedP.studentRegNumber = studentRegNumber

	// Tier 3: Lock active fee_structure FOR SHARE OF fs and obtain canonical fee_type + kobo amount.
	var canonicalFeeType string
	var amountDue float64
	var feeDueKobo int64
	if err := tx.QueryRowContext(ctx, `
		SELECT fs.fee_type, fs.amount, ROUND(fs.amount * 100)::BIGINT
		FROM fee_structures fs
		JOIN classes c ON c.id = fs.class_id
		WHERE c.name = $1
		  AND fs.session_id = $2
		  AND fs.term_id = $3
		  AND LOWER(BTRIM(fs.fee_type)) = $4
		  AND fs.is_active = TRUE
		FOR SHARE OF fs
	`, studentClass, p.sessionID, p.termID, scopeFeeKey).Scan(&canonicalFeeType, &amountDue, &feeDueKobo); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeJSONError(w, http.StatusBadRequest, "No active fee has been configured for your class this term")
			return nil, nil, updatedP, 0, "", true
		}
		log.Printf("failed to lock fee_structure inside TX1 for student %d: %v", p.studentDBID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to check fee structure")
		return nil, nil, updatedP, 0, "", true
	}
	updatedP.feeType = canonicalFeeType
	updatedP.amountDue = amountDue

	// Tier 4: Lock all qualifying payments rows in deterministic ascending ID order.
	rows, err := tx.QueryContext(ctx, `
		SELECT id, COALESCE(payment_reference, ''), amount_paid,
		       COALESCE(gross_amount_kobo, ROUND(amount_paid * 100)::BIGINT),
		       COALESCE(allocated_principal_kobo, 0),
		       COALESCE(principal_allocation_status, 'unallocated'),
		       COALESCE(config_version, ''), COALESCE(settlement_mode, ''),
		       fee_type, payment_status, COALESCE(approval_status, ''), COALESCE(init_state, ''),
		       (init_lease_expires_at IS NOT NULL AND init_lease_expires_at > NOW()) AS lease_active,
		       COALESCE(init_lease_token, ''),
		       COALESCE(authorization_url, ''), COALESCE(access_code, ''),
		       COALESCE(idempotency_key, '')
		FROM payments
		WHERE student_id = $1
		  AND academic_session_id = $2
		  AND term_id = $3
		  AND LOWER(BTRIM(fee_type)) = $4
		ORDER BY id ASC
		FOR UPDATE
	`, p.studentDBID, p.sessionID, p.termID, scopeFeeKey)
	if err != nil {
		log.Printf("failed to lock payments in scope for student %d: %v", p.studentDBID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to check existing payments")
		return nil, nil, updatedP, 0, "", true
	}

	type lockedScopePayment struct {
		attempt               existingInitAttempt
		allocatedPrincipalKobo int64
		allocStatus           string
		approvalStatus        string
	}
	var lockedSlice []lockedScopePayment
	for rows.Next() {
		var item lockedScopePayment
		if scanErr := rows.Scan(
			&item.attempt.id, &item.attempt.reference, &item.attempt.amountPaid,
			&item.attempt.grossAmountKobo, &item.allocatedPrincipalKobo, &item.allocStatus,
			&item.attempt.configVersion, &item.attempt.settlementMode,
			&item.attempt.feeType, &item.attempt.paymentStatus, &item.approvalStatus, &item.attempt.initState,
			&item.attempt.leaseActive, &item.attempt.leaseToken,
			&item.attempt.authorizationURL, &item.attempt.accessCode, &item.attempt.idempotencyKey,
		); scanErr != nil {
			rows.Close()
			log.Printf("failed to scan locked payment for student %d: %v", p.studentDBID, scanErr)
			writeJSONError(w, http.StatusInternalServerError, "Failed to check existing payments")
			return nil, nil, updatedP, 0, "", true
		}
		item.attempt.sessionID = p.sessionID
		item.attempt.termID = p.termID
		lockedSlice = append(lockedSlice, item)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		rows.Close()
		log.Printf("failed iterating locked payments for student %d: %v", p.studentDBID, rowsErr)
		writeJSONError(w, http.StatusInternalServerError, "Failed to check existing payments")
		return nil, nil, updatedP, 0, "", true
	}
	rows.Close()

	// Step 4b: Compute authoritative allocated principal using SafeAddInt64 (never amount_paid).
	var alreadyPaidKobo int64
	awaitingApprovalCount := 0
	var activeAttempt *existingInitAttempt
	for i := range lockedSlice {
		item := &lockedSlice[i]
		if item.attempt.paymentStatus == models.PaymentStatusSuccess {
			if item.approvalStatus == models.PaymentApprovalApproved {
				if item.allocStatus == models.PrincipalAllocManualReconciliationReq {
					writeJSONError(w, http.StatusConflict,
						"This fee scope has a historical payment requiring manual principal reconciliation before a new payment can be started.")
					return nil, nil, updatedP, 0, "", true
				}
				var addErr error
				alreadyPaidKobo, addErr = helpers.SafeAddInt64(alreadyPaidKobo, item.allocatedPrincipalKobo)
				if addErr != nil {
					log.Printf("overflow summing allocated principal for student %d: %v", p.studentDBID, addErr)
					writeJSONError(w, http.StatusConflict, "Payment principal sum overflow; contact the school office.")
					return nil, nil, updatedP, 0, "", true
				}
			} else if item.approvalStatus == models.PaymentApprovalPending {
				awaitingApprovalCount++
			} else if item.approvalStatus != models.PaymentApprovalRejected && item.allocStatus == models.PrincipalAllocManualReconciliationReq {
				writeJSONError(w, http.StatusConflict,
					"This fee scope has a settled payment with inconsistent approval metadata requiring manual reconciliation before starting a new payment.")
				return nil, nil, updatedP, 0, "", true
			}
		}

		// Track highest-ID active/unresolved attempt in scope.
		isActiveScope := ((item.attempt.initState == models.PaymentInitInitializing ||
			item.attempt.initState == models.PaymentInitReady ||
			item.attempt.initState == models.PaymentInitUncertain ||
			item.attempt.initState == models.PaymentInitManualReview) &&
			(item.attempt.paymentStatus == models.PaymentStatusPending || item.attempt.paymentStatus == models.PaymentStatusAbandoned)) ||
			(item.attempt.initState == "" && item.attempt.paymentStatus == models.PaymentStatusPending)
		if isActiveScope {
			activeAttempt = &item.attempt
		}
	}

	outstandingKobo := feeDueKobo - alreadyPaidKobo
	if outstandingKobo <= 0 {
		writeJSONError(w, http.StatusBadRequest, "There is nothing outstanding for this fee")
		return nil, nil, updatedP, 0, "", true
	}
	if awaitingApprovalCount > 0 {
		writeJSONError(w, http.StatusConflict,
			"A payment for this fee has been received and is waiting for the school to approve it. "+
				"Your balance will update once it is approved. Please contact the school office if you have any questions.")
		return nil, nil, updatedP, 0, "", true
	}

	// Authoritative in-TX charge & snapshot calculation.
	calcRes, err := services.CalculatePaymentCharges(config.ActivePaymentConfig, canonicalFeeType, outstandingKobo)
	if err != nil {
		log.Printf("failed to calculate payment charges inside TX1 for student %d: %v", p.studentDBID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to calculate payment charges")
		return nil, nil, updatedP, 0, "", true
	}
	if !calcRes.CanProceedOnline {
		writeJSONError(w, http.StatusBadRequest, calcRes.RejectionReason)
		return nil, nil, updatedP, 0, "", true
	}
	if _, err := helpers.SafeAddInt64(calcRes.PrincipalKobo, calcRes.TotalChargesKobo); err != nil {
		writeJSONError(w, http.StatusConflict, "Payment calculation overflow; contact the school office.")
		return nil, nil, updatedP, 0, "", true
	}
	if calcRes.GrossPayableKobo <= 0 {
		writeJSONError(w, http.StatusBadRequest, "There is nothing outstanding for this fee")
		return nil, nil, updatedP, 0, "", true
	}

	var snapshotJSON string
	if updatedP.migration038Active {
		snapshotJSON, err = marshalPaymentSnapshot(calcRes)
		if err != nil {
			log.Printf("failed to marshal payment snapshot inside TX1 for student %d: %v", p.studentDBID, err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to start payment")
			return nil, nil, updatedP, 0, "", true
		}
	}
	updatedP.calcRes = calcRes
	updatedP.amountKobo = calcRes.GrossPayableKobo
	updatedP.total = calcRes.GrossPayableNaira
	updatedP.snapshotJSON = snapshotJSON

	if updatedP.idempotencyKey != "" {
		var idem existingInitAttempt
		err := tx.QueryRowContext(ctx, `
			SELECT id, COALESCE(payment_reference, ''), amount_paid,
			       COALESCE(gross_amount_kobo, ROUND(amount_paid * 100)::BIGINT),
			       COALESCE(config_version, ''), COALESCE(settlement_mode, ''),
			       fee_type, COALESCE(academic_session_id, 0), COALESCE(term_id, 0),
			       payment_status, COALESCE(init_state, ''),
			       (init_lease_expires_at IS NOT NULL AND init_lease_expires_at > NOW()) AS lease_active,
			       COALESCE(init_lease_token, ''),
			       COALESCE(authorization_url, ''), COALESCE(access_code, ''),
			       COALESCE(idempotency_key, '')
			FROM payments
			WHERE student_id = $1 AND idempotency_key = $2
			FOR UPDATE
		`, updatedP.studentDBID, updatedP.idempotencyKey).Scan(
			&idem.id, &idem.reference, &idem.amountPaid, &idem.grossAmountKobo,
			&idem.configVersion, &idem.settlementMode,
			&idem.feeType, &idem.sessionID, &idem.termID,
			&idem.paymentStatus, &idem.initState, &idem.leaseActive, &idem.leaseToken,
			&idem.authorizationURL, &idem.accessCode, &idem.idempotencyKey,
		)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			log.Printf("failed to inspect idempotency key for student %d: %v", updatedP.studentDBID, err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to start payment")
			return nil, nil, updatedP, 0, "", true
		}
		if err == nil {
			if idem.sessionID != updatedP.sessionID ||
				idem.termID != updatedP.termID ||
				helpers.FeeTypeScopeKey(idem.feeType) != scopeFeeKey ||
				idem.grossAmountKobo != updatedP.calcRes.GrossPayableKobo ||
				idem.configVersion != updatedP.calcRes.ConfigVersion ||
				idem.settlementMode != updatedP.settlementMode() {
				writeJSONError(w, http.StatusConflict, "This idempotency key has already been used for a different payment request.")
				return nil, nil, updatedP, 0, "", true
			}
			if idem.paymentStatus == models.PaymentStatusSuccess {
				writeJSONError(w, http.StatusConflict,
					"A payment for this fee has already been received and is awaiting school approval.")
				return nil, nil, updatedP, 0, "", true
			}
			// Check leaseActive BEFORE replay so in-flight verifications or updates are respected.
			if idem.leaseActive {
				writeJSONError(w, http.StatusConflict, "A payment initialization for this fee is already in progress. Please wait a moment and try again.")
				return nil, nil, updatedP, 0, "", true
			}
			if idem.isReplayableFor(updatedP, updatedP.settlementMode()) {
				return &idem, nil, updatedP, 0, "", false
			}
			if idem.initState == models.PaymentInitFailed ||
				idem.initState == models.PaymentInitSuperseded ||
				idem.initState == models.PaymentInitManualReview ||
				idem.paymentStatus == models.PaymentStatusFailed {
				writeJSONError(w, http.StatusConflict, "This payment initialization attempt can no longer be retried. Please start a new payment attempt.")
				return nil, nil, updatedP, 0, "", true
			}
		}
	}

	if activeAttempt != nil {
		if activeAttempt.leaseActive {
			writeJSONError(w, http.StatusConflict, "A payment initialization for this fee is already in progress. Please wait a moment and try again.")
			return nil, nil, updatedP, 0, "", true
		}

		verifyToken, tokErr := generateLeaseToken()
		if tokErr != nil {
			log.Printf("failed to generate verify lease token for payment %d: %v", activeAttempt.id, tokErr)
			writeJSONError(w, http.StatusInternalServerError, "Failed to verify previous payment attempt")
			return nil, nil, updatedP, 0, "", true
		}

		if _, err := tx.ExecContext(ctx, `
			UPDATE payments
			SET init_lease_expires_at = NOW() + ($2 * interval '1 second'),
			    init_lease_token = $3
			WHERE id = $1
		`, activeAttempt.id, int(paymentVerifyClaimDuration.Seconds()), verifyToken); err != nil {
			log.Printf("failed to claim verification lease for payment %d: %v", activeAttempt.id, err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to verify previous payment attempt")
			return nil, nil, updatedP, 0, "", true
		}
		if err := tx.Commit(); err != nil {
			log.Printf("failed to commit verification lease for payment %d: %v", activeAttempt.id, err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to verify previous payment attempt")
			return nil, nil, updatedP, 0, "", true
		}
		activeAttempt.leaseToken = verifyToken
		return nil, activeAttempt, updatedP, 0, "", false
	}

	initToken, tokErr := generateLeaseToken()
	if tokErr != nil {
		log.Printf("failed to generate initialization lease token for student %d: %v", updatedP.studentDBID, tokErr)
		writeJSONError(w, http.StatusInternalServerError, "Failed to start payment")
		return nil, nil, updatedP, 0, "", true
	}
	updatedP.leaseToken = initToken

	createdID, createdRef, err = h.insertInitializingPayment(ctx, tx, updatedP)
	if err != nil {
		if isPgUniqueViolation(err) {
			writeJSONError(w, http.StatusConflict, "A payment initialization for this fee is already in progress. Please wait a moment and try again.")
			return nil, nil, updatedP, 0, "", true
		}
		writeJSONError(w, http.StatusInternalServerError, "Failed to start payment")
		return nil, nil, updatedP, 0, "", true
	}

	if err := tx.Commit(); err != nil {
		log.Printf("failed to commit payment initialization lease for student %d (%s): %v", updatedP.studentDBID, createdRef, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to start payment")
		return nil, nil, updatedP, 0, "", true
	}
	return nil, nil, updatedP, createdID, createdRef, false
}

func (h *PaymentHandler) insertInitializingPayment(ctx context.Context, tx *sql.Tx, p paymentInitParams) (int64, string, error) {
	reference := newPaymentReference(p.studentDBID)
	var idempotencyArg interface{}
	if p.idempotencyKey != "" {
		idempotencyArg = p.idempotencyKey
	}

	var paymentID int64
	var err error
	if p.migration040Active {
		err = tx.QueryRowContext(ctx, `
			INSERT INTO payments (
				student_id, student_reg_number, student_class, student_name, paid_by,
				amount_paid, date_paid, payment_succeed, payment_method, payment_reference,
				payment_status, approval_status, fee_type, academic_session_id, term_id, gateway,
				principal_kobo, total_charges_kobo, gross_amount_kobo, currency,
				config_version, calculation_snapshot, settlement_mode,
				init_state, init_lease_expires_at, init_lease_token, idempotency_key,
				allocated_principal_kobo, excess_amount_kobo, principal_allocation_status
			) VALUES (
				$1, $2, $3, $4, $5,
				$6, NOW(), FALSE, 'paystack', $7,
				'pending', 'pending', $8, $9, $10, 'paystack',
				$11, $12, $13, 'NGN',
				$14, $15::jsonb, $16,
				$17, NOW() + ($18 * interval '1 second'), $19, $20,
				0, 0, 'unallocated'
			) RETURNING id
		`, p.studentDBID, p.studentRegNumber, p.studentClass, p.studentName, p.studentName,
			p.total, reference, p.feeType, p.sessionID, p.termID,
			p.calcRes.PrincipalKobo, p.calcRes.TotalChargesKobo, p.calcRes.GrossPayableKobo,
			p.calcRes.ConfigVersion, nullableSnapshot(p.snapshotJSON), p.settlementMode(),
			models.PaymentInitInitializing, int(paymentInitLeaseDuration.Seconds()), p.leaseToken, idempotencyArg,
		).Scan(&paymentID)
	} else {
		err = tx.QueryRowContext(ctx, `
			INSERT INTO payments (
				student_id, student_reg_number, student_class, student_name, paid_by,
				amount_paid, date_paid, payment_succeed, payment_method, payment_reference,
				payment_status, approval_status, fee_type, academic_session_id, term_id, gateway,
				principal_kobo, total_charges_kobo, gross_amount_kobo, currency,
				config_version, calculation_snapshot, settlement_mode,
				init_state, init_lease_expires_at, idempotency_key
			) VALUES (
				$1, $2, $3, $4, $5,
				$6, NOW(), FALSE, 'paystack', $7,
				'pending', 'pending', $8, $9, $10, 'paystack',
				$11, $12, $13, 'NGN',
				$14, $15::jsonb, $16,
				$17, NOW() + ($18 * interval '1 second'), $19
			) RETURNING id
		`, p.studentDBID, p.studentRegNumber, p.studentClass, p.studentName, p.studentName,
			p.total, reference, p.feeType, p.sessionID, p.termID,
			p.calcRes.PrincipalKobo, p.calcRes.TotalChargesKobo, p.calcRes.GrossPayableKobo,
			p.calcRes.ConfigVersion, nullableSnapshot(p.snapshotJSON), p.settlementMode(),
			models.PaymentInitInitializing, int(paymentInitLeaseDuration.Seconds()), idempotencyArg,
		).Scan(&paymentID)
	}
	if err != nil {
		if !isPgUniqueViolation(err) {
			log.Printf("failed to insert initializing payment for student %d: %v", p.studentDBID, err)
		}
		return 0, "", err
	}

	if p.migration038Active {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO payment_settlements (
				payment_id, payment_reference, provider, split_enabled,
				main_account_share_kobo, subaccount_share_kobo, subaccount_code, fee_bearer,
				estimated_gateway_fee_kobo, settlement_status
			) VALUES ($1, $2, 'paystack', $3, $4, $5, $6, $7, $8, 'pending')
		`, paymentID, reference, p.calcRes.SplitEnabled,
			p.calcRes.TransactionChargeKobo, p.calcRes.TotalChargesKobo, p.calcRes.ChargesSubaccount,
			string(p.calcRes.FeeBearer), p.calcRes.EstimatedPaystackFeeKobo,
		); err != nil {
			log.Printf("failed to create payment settlement record for student %d (%s): %v", p.studentDBID, reference, err)
			return 0, "", err
		}
	}

	return paymentID, reference, nil
}

func nullableSnapshot(s string) interface{} {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}

func (h *PaymentHandler) verifyAndResolveExistingAttempt(
	ctx context.Context,
	w http.ResponseWriter,
	p paymentInitParams,
	existing existingInitAttempt,
) (replay *existingInitAttempt, keepGoing bool) {
	if strings.TrimSpace(existing.reference) == "" {
		if p.migration040Active {
			h.transitionVerifiedAttempt(ctx, p, existing, models.PaymentStatusAbandoned, models.PaymentInitManualReview, "missing_payment_reference")
			writeJSONError(w, http.StatusConflict, "A previous payment attempt requires manual review before starting a new payment.")
			return nil, false
		}
		if !h.transitionVerifiedAttempt(ctx, p, existing, models.PaymentStatusFailed, models.PaymentInitFailed, "") {
			writeJSONError(w, http.StatusInternalServerError, "Failed to recover previous payment attempt")
			return nil, false
		}
		return nil, true
	}

	status, amountKobo, currency, rawResponse, err := h.PaystackService.VerifyTransaction(existing.reference)
	if err != nil {
		if services.IsPaystackReferenceNotFound(err) {
			if p.migration040Active {
				// Part C: Do not treat Paystack ReferenceNotFound as proof that an existing checkout URL is void.
				if !h.transitionVerifiedAttempt(ctx, p, existing, models.PaymentStatusAbandoned, models.PaymentInitManualReview, "paystack_reference_not_found") {
					writeJSONError(w, http.StatusConflict, "Payment state changed concurrently; please refresh and check your payment status.")
					return nil, false
				}
				writeJSONError(w, http.StatusConflict, "A previous payment attempt could not be confirmed as void and requires manual review before starting a new payment.")
				return nil, false
			}
			if !h.transitionVerifiedAttempt(ctx, p, existing, models.PaymentStatusFailed, models.PaymentInitFailed, "") {
				writeJSONError(w, http.StatusInternalServerError, "Failed to recover uncreated payment attempt")
				return nil, false
			}
			return nil, true
		}

		// Fail closed on network/gateway ambiguity: never retire an uncertain or
		// active reference without a definitive Paystack verification response.
		h.releaseVerifyClaim(ctx, existing)
		log.Printf("Paystack verify check failed for existing attempt %s: %v", existing.reference, err)
		writeJSONError(w, http.StatusBadGateway, "Could not verify your previous payment attempt with Paystack. Please try again in a moment.")
		return nil, false
	}

	switch status {
	case "success":
		// Reuse the single Paystack verification payload instead of issuing a second HTTP verify call.
		reconciledStatus, recErr := h.reconcilePaymentWithVerificationResult(ctx, existing.asModel(), status, amountKobo, currency, rawResponse)
		if recErr != nil {
			h.releaseVerifyClaim(ctx, existing)
			log.Printf("failed to reconcile paid attempt %s before initialize: %v", existing.reference, recErr)
			writeJSONError(w, http.StatusBadGateway, "Could not confirm your previous payment attempt with Paystack. Please try again in a moment.")
			return nil, false
		}
		if reconciledStatus == models.PaymentStatusSuccess {
			writeJSONError(w, http.StatusConflict,
				"A payment for this fee has been received and is waiting for the school to approve it. "+
					"Your balance will update once it is approved. Please contact the school office if you have any questions.")
			return nil, false
		}
		if reconciledStatus == models.PaymentStatusFailed {
			// Amount or currency mismatch during reconcilePayment moved payment_status to 'failed';
			// normalize init_state/lease so the prior mismatched attempt stays out of active scope.
			h.releaseVerifyClaimAsFailed(ctx, existing)
			writeJSONError(w, http.StatusConflict, "A previous payment verification did not match the expected amount. Please contact the school office before retrying.")
			return nil, false
		}
		h.releaseVerifyClaim(ctx, existing)
		writeJSONError(w, http.StatusConflict, "A payment for this fee is already being processed. Please check your payment history.")
		return nil, false

	case "pending", "ongoing", "processing", "queued":
		h.releaseVerifyClaim(ctx, existing)
		writeJSONError(w, http.StatusConflict, "A payment for this fee is currently being processed by Paystack. Please wait a moment and verify your payment status.")
		return nil, false

	case "abandoned":
		if existing.isReplayableFor(p, p.settlementMode()) {
			h.releaseVerifyClaim(ctx, existing)
			return &existing, false
		}
		if p.migration040Active {
			// Part C: Paystack cannot void an issued checkout URL; preserve uncertain/non-replayable
			// abandoned attempts as manual_review_required and block scope until terminal outcome.
			if !h.transitionVerifiedAttempt(ctx, p, existing, models.PaymentStatusAbandoned, models.PaymentInitManualReview, "abandoned_checkout_unvoidable") {
				writeJSONError(w, http.StatusConflict, "Payment state changed concurrently; please refresh and check your payment status.")
				return nil, false
			}
			writeJSONError(w, http.StatusConflict, "A previous payment attempt requires manual review before starting a new payment.")
			return nil, false
		}
		if !h.transitionVerifiedAttempt(ctx, p, existing, models.PaymentStatusAbandoned, models.PaymentInitSuperseded, "") {
			writeJSONError(w, http.StatusInternalServerError, "Failed to update superseded payment attempt")
			return nil, false
		}
		return nil, true

	case "failed", "reversed":
		if !h.transitionVerifiedAttempt(ctx, p, existing, models.PaymentStatusFailed, models.PaymentInitFailed, "") {
			writeJSONError(w, http.StatusConflict, "Payment state changed concurrently; please retry.")
			return nil, false
		}
		return nil, true

	default:
		h.releaseVerifyClaim(ctx, existing)
		writeJSONError(w, http.StatusBadGateway, "Could not verify your previous payment attempt with Paystack. Please try again in a moment.")
		return nil, false
	}
}

func (h *PaymentHandler) releaseVerifyClaim(ctx context.Context, existing existingInitAttempt) {
	if existing.leaseToken != "" || isMigration040Applied(h.DB) {
		res, err := h.DB.ExecContext(ctx, `
			UPDATE payments
			SET init_lease_expires_at = CASE
				WHEN init_state = 'initializing' THEN NOW() - interval '1 second'
				ELSE NULL
			END,
			    init_lease_token = NULL
			WHERE id = $1
			  AND payment_reference = $2
			  AND init_lease_token = $3
		`, existing.id, existing.reference, existing.leaseToken)
		if err != nil {
			log.Printf("failed to release fenced verification lease for payment %d (%s): %v", existing.id, existing.reference, err)
			return
		}
		if affected, affErr := res.RowsAffected(); affErr == nil && affected == 0 {
			log.Printf("stale verification lease release ignored for payment %d (%s)", existing.id, existing.reference)
		}
		return
	}

	if _, err := h.DB.ExecContext(ctx, `
		UPDATE payments
		SET init_lease_expires_at = CASE
			WHEN init_state = 'initializing' THEN NOW() - interval '1 second'
			ELSE NULL
		END
		WHERE id = $1
		  AND payment_reference = $2
	`, existing.id, existing.reference); err != nil {
		log.Printf("failed to release verification lease for payment %d (%s): %v", existing.id, existing.reference, err)
	}
}

func (h *PaymentHandler) releaseVerifyClaimAsFailed(ctx context.Context, existing existingInitAttempt) {
	if existing.leaseToken != "" || isMigration040Applied(h.DB) {
		res, err := h.DB.ExecContext(ctx, `
			UPDATE payments
			SET init_state = 'init_failed',
			    init_lease_expires_at = NULL,
			    init_lease_token = NULL
			WHERE id = $1
			  AND payment_reference = $2
			  AND payment_status = 'failed'
			  AND init_lease_token = $3
		`, existing.id, existing.reference, existing.leaseToken)
		if err != nil {
			log.Printf("failed to finalize fenced failed init_state for payment %d (%s): %v", existing.id, existing.reference, err)
			return
		}
		if affected, affErr := res.RowsAffected(); affErr == nil && affected == 0 {
			log.Printf("stale releaseVerifyClaimAsFailed ignored for payment %d (%s)", existing.id, existing.reference)
		}
		return
	}

	if _, err := h.DB.ExecContext(ctx, `
		UPDATE payments
		SET init_state = 'init_failed',
		    init_lease_expires_at = NULL
		WHERE id = $1 AND payment_reference = $2 AND payment_status = 'failed'
	`, existing.id, existing.reference); err != nil {
		log.Printf("failed to finalize failed init_state for payment %d (%s): %v", existing.id, existing.reference, err)
	}
}

func (h *PaymentHandler) transitionVerifiedAttempt(
	ctx context.Context,
	p paymentInitParams,
	existing existingInitAttempt,
	newPaymentStatus string,
	newInitState string,
	manualReviewReason string,
) bool {
	tx, err := h.DB.BeginTx(ctx, nil)
	if err != nil {
		log.Printf("failed to begin recovery transaction for payment %d: %v", existing.id, err)
		return false
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", p.scopeKey); err != nil {
		log.Printf("failed to acquire recovery lock for payment %d: %v", existing.id, err)
		return false
	}

	clearIdemKey := (existing.initState == models.PaymentInitInitializing || existing.initState == models.PaymentInitUncertain) &&
		p.idempotencyKey != "" &&
		existing.idempotencyKey == p.idempotencyKey &&
		newPaymentStatus == models.PaymentStatusFailed

	var res sql.Result
	if p.migration040Active || existing.leaseToken != "" {
		res, err = tx.ExecContext(ctx, `
			UPDATE payments
			SET payment_status = $1,
			    init_state = $2,
			    init_lease_expires_at = NULL,
			    init_lease_token = NULL,
			    manual_review_reason = CASE WHEN $6 <> '' THEN $6 ELSE manual_review_reason END,
			    idempotency_key = CASE WHEN $5 THEN NULL ELSE idempotency_key END
			WHERE id = $3
			  AND payment_reference = $4
			  AND payment_status IN ('pending', 'abandoned')
			  AND init_lease_token = $7
		`, newPaymentStatus, newInitState, existing.id, existing.reference, clearIdemKey, manualReviewReason, existing.leaseToken)
	} else {
		clearIdemKeyLegacy := (existing.initState == models.PaymentInitInitializing || existing.initState == models.PaymentInitUncertain) &&
			p.idempotencyKey != "" &&
			existing.idempotencyKey == p.idempotencyKey
		res, err = tx.ExecContext(ctx, `
			UPDATE payments
			SET payment_status = $1,
			    init_state = $2,
			    init_lease_expires_at = NULL,
			    idempotency_key = CASE WHEN $5 THEN NULL ELSE idempotency_key END
			WHERE id = $3
			  AND payment_reference = $4
			  AND payment_status IN ('pending', 'abandoned')
		`, newPaymentStatus, newInitState, existing.id, existing.reference, clearIdemKeyLegacy)
	}
	if err != nil {
		log.Printf("failed to transition verified attempt %d (%s): %v", existing.id, existing.reference, err)
		return false
	}
	affected, affErr := res.RowsAffected()
	if affErr != nil {
		log.Printf("failed checking affected rows transitioning attempt %d (%s): %v", existing.id, existing.reference, affErr)
		return false
	}
	if affected == 0 {
		log.Printf("stale transitionVerifiedAttempt ignored for payment %d (%s)", existing.id, existing.reference)
		return false
	}

	if p.migration038Active && (newPaymentStatus == models.PaymentStatusFailed || newInitState == models.PaymentInitSuperseded) {
		if _, err := tx.ExecContext(ctx, `
			UPDATE payment_settlements
			SET settlement_status = 'failed',
			    updated_at = NOW()
			WHERE payment_id = $1
			  AND settlement_status = 'pending'
		`, existing.id); err != nil {
			log.Printf("failed to retire settlement during recovery for payment %d (%s): %v", existing.id, existing.reference, err)
			return false
		}
	}

	if err := tx.Commit(); err != nil {
		log.Printf("failed to commit recovery transaction for payment %d (%s): %v", existing.id, existing.reference, err)
		return false
	}
	return true
}

func (h *PaymentHandler) persistReadyCheckout(
	ctx context.Context,
	w http.ResponseWriter,
	p paymentInitParams,
	paymentID int64,
	reference string,
	authorizationURL string,
	accessCode string,
) bool {
	var (
		res sql.Result
		err error
	)
	if p.migration040Active || p.leaseToken != "" {
		res, err = h.DB.ExecContext(ctx, `
			UPDATE payments
			SET init_state = 'ready',
			    authorization_url = $1,
			    access_code = $2,
			    init_lease_expires_at = NULL,
			    init_lease_token = NULL
			WHERE id = $3
			  AND payment_reference = $4
			  AND init_state = 'initializing'
			  AND payment_status = 'pending'
			  AND init_lease_token = $5
		`, authorizationURL, accessCode, paymentID, reference, p.leaseToken)
	} else {
		res, err = h.DB.ExecContext(ctx, `
			UPDATE payments
			SET init_state = 'ready',
			    authorization_url = $1,
			    access_code = $2,
			    init_lease_expires_at = NULL
			WHERE id = $3
			  AND payment_reference = $4
			  AND init_state = 'initializing'
			  AND payment_status = 'pending'
		`, authorizationURL, accessCode, paymentID, reference)
	}
	if err != nil {
		log.Printf("failed to persist ready Paystack checkout for student %d (%s): %v", p.studentDBID, reference, err)
		writeJSONError(w, http.StatusInternalServerError, "Payment checkout was initialized but could not be saved. Please retry shortly.")
		return false
	}

	affected, err := res.RowsAffected()
	if err != nil {
		log.Printf("failed to confirm checkout persistence rows for %s: %v", reference, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to finalize payment checkout")
		return false
	}
	if affected == 0 {
		// Stale initialization protection: another instance or reconciliation
		// already transitioned this attempt (or superseded it after lease expiry).
		log.Printf("stale initialization response blocked for payment %d (%s); row already transitioned", paymentID, reference)
		writeJSONError(w, http.StatusConflict, "A newer payment state already exists for this fee. Please refresh and check your payment status.")
		return false
	}
	return true
}

func (h *PaymentHandler) handlePaystackInitError(
	ctx context.Context,
	w http.ResponseWriter,
	p paymentInitParams,
	paymentID int64,
	reference string,
	initErr error,
) {
	log.Printf("Paystack initialize failed for reference %s: %v", reference, initErr)
	fenced := p.migration040Active || p.leaseToken != ""

	if services.IsConfirmedPaystackInitRejection(initErr) {
		if p.migration038Active {
			var (
				res sql.Result
				err error
			)
			if fenced {
				res, err = h.DB.ExecContext(ctx, `
					WITH retired AS (
						UPDATE payments
						SET payment_status = 'failed',
						    init_state = 'init_failed',
						    init_lease_expires_at = NULL,
						    init_lease_token = NULL
						WHERE id = $1
						  AND payment_reference = $2
						  AND init_state = 'initializing'
						  AND payment_status = 'pending'
						  AND init_lease_token = $3
						RETURNING id
					)
					UPDATE payment_settlements ps
					SET settlement_status = 'failed',
					    updated_at = NOW()
					FROM retired r
					WHERE ps.payment_id = r.id
					  AND ps.settlement_status = 'pending'
				`, paymentID, reference, p.leaseToken)
			} else {
				res, err = h.DB.ExecContext(ctx, `
					WITH retired AS (
						UPDATE payments
						SET payment_status = 'failed',
						    init_state = 'init_failed',
						    init_lease_expires_at = NULL
						WHERE id = $1
						  AND payment_reference = $2
						  AND init_state = 'initializing'
						  AND payment_status = 'pending'
						RETURNING id
					)
					UPDATE payment_settlements ps
					SET settlement_status = 'failed',
					    updated_at = NOW()
					FROM retired r
					WHERE ps.payment_id = r.id
					  AND ps.settlement_status = 'pending'
				`, paymentID, reference)
			}
			if err != nil {
				log.Printf("failed to mark rejected initialization failed for %s: %v", reference, err)
			} else if rows, rowsErr := res.RowsAffected(); rowsErr == nil && rows == 0 {
				log.Printf("stale rejected initialization %s ignored; row already transitioned", reference)
			}
		} else {
			if fenced {
				if res, err := h.DB.ExecContext(ctx, `
					UPDATE payments
					SET payment_status = 'failed',
					    init_state = 'init_failed',
					    init_lease_expires_at = NULL,
					    init_lease_token = NULL
					WHERE id = $1
					  AND payment_reference = $2
					  AND init_state = 'initializing'
					  AND payment_status = 'pending'
					  AND init_lease_token = $3
				`, paymentID, reference, p.leaseToken); err != nil {
					log.Printf("failed to mark rejected initialization failed for %s: %v", reference, err)
				} else if rows, rowsErr := res.RowsAffected(); rowsErr == nil && rows == 0 {
					log.Printf("stale rejected initialization %s ignored; row already transitioned", reference)
				}
			} else {
				if _, err := h.DB.ExecContext(ctx, `
					UPDATE payments
					SET payment_status = 'failed',
					    init_state = 'init_failed',
					    init_lease_expires_at = NULL
					WHERE id = $1
					  AND payment_reference = $2
					  AND init_state = 'initializing'
					  AND payment_status = 'pending'
				`, paymentID, reference); err != nil {
					log.Printf("failed to mark rejected initialization failed for %s: %v", reference, err)
				}
			}
		}
	} else {
		// Network timeout or gateway 5xx ambiguity: keep payment_status='abandoned'
		// (non-terminal for webhooks) and mark init_state='init_uncertain' so
		// future attempts must verify reference status with Paystack before retiring.
		var (
			res sql.Result
			err error
		)
		if fenced {
			res, err = h.DB.ExecContext(ctx, `
				UPDATE payments
				SET payment_status = 'abandoned',
				    init_state = 'init_uncertain',
				    init_lease_expires_at = NULL,
				    init_lease_token = NULL
				WHERE id = $1
				  AND payment_reference = $2
				  AND init_state = 'initializing'
				  AND payment_status = 'pending'
				  AND init_lease_token = $3
			`, paymentID, reference, p.leaseToken)
		} else {
			res, err = h.DB.ExecContext(ctx, `
				UPDATE payments
				SET payment_status = 'abandoned',
				    init_state = 'init_uncertain',
				    init_lease_expires_at = NULL
				WHERE id = $1
				  AND payment_reference = $2
				  AND init_state = 'initializing'
				  AND payment_status = 'pending'
			`, paymentID, reference)
		}
		if err != nil {
			log.Printf("failed to mark uncertain initialization for %s: %v", reference, err)
		} else if rows, rowsErr := res.RowsAffected(); rowsErr == nil && rows == 0 {
			log.Printf("stale uncertain initialization %s ignored; row already transitioned", reference)
		}
	}

	writeJSONError(w, http.StatusBadGateway,
		"Could not start the payment with Paystack. Please try again in a moment.")
}

func (h *PaymentHandler) writePaymentInitResponse(w http.ResponseWriter, reference, authorizationURL, accessCode string, p paymentInitParams) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"authorization_url":  authorizationURL,
		"access_code":        accessCode,
		"reference":          reference,
		"amount":             p.total,
		"amount_kobo":        p.amountKobo,
		"principal_amount":   p.calcRes.PrincipalNaira,
		"principal_kobo":     p.calcRes.PrincipalKobo,
		"total_charges":      p.calcRes.TotalChargesNaira,
		"total_charges_kobo": p.calcRes.TotalChargesKobo,
		"charges_breakdown":  p.calcRes.ChargesBreakdown,
		"split_enabled":      p.calcRes.SplitEnabled,
		"email":              p.studentEmail,
		"public_key":         strings.TrimSpace(os.Getenv("PAYSTACK_PUBLIC_KEY")),
	})
}

func isPgUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, "23505") ||
		strings.Contains(msg, "idx_payments_active_init_scope") ||
		strings.Contains(msg, "idx_payments_student_idempotency_key")
}

func (h *PaymentHandler) finalizeReconciledInitLifecycle(ctx context.Context, tx *sql.Tx, paymentID int, newStatus string) error {
	if newStatus != models.PaymentStatusSuccess && newStatus != models.PaymentStatusFailed {
		return nil
	}
	if isMigration040Applied(h.DB) {
		_, err := tx.ExecContext(ctx, `
			UPDATE payments
			SET init_lease_expires_at = NULL,
			    init_lease_token = NULL,
			    init_state = CASE
			        WHEN init_state = 'initializing' AND $2::varchar = 'success' THEN 'ready'
			        WHEN init_state = 'initializing' AND $2::varchar = 'failed' THEN 'init_failed'
			        ELSE init_state
			    END
			WHERE id = $1
		`, paymentID, newStatus)
		return err
	}
	_, err := tx.ExecContext(ctx, `
		UPDATE payments
		SET init_lease_expires_at = NULL,
		    init_state = CASE
		        WHEN init_state = 'initializing' AND $2::varchar = 'success' THEN 'ready'
		        WHEN init_state = 'initializing' AND $2::varchar = 'failed' THEN 'init_failed'
		        ELSE init_state
		    END
		WHERE id = $1
	`, paymentID, newStatus)
	return err
}

func (h *PaymentHandler) finalizeReconciledAllocation040(ctx context.Context, tx *sql.Tx, paymentID int) error {
	var (
		approvalStatus string
		configVersion  sql.NullString
		principalKobo  sql.NullInt64
		chargesKobo    sql.NullInt64
		grossKobo      sql.NullInt64
		paidKobo       int64
		snapshotRaw    sql.NullString
		settlementID   sql.NullInt64
		psMain         sql.NullInt64
		psSub          sql.NullInt64
	)
	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(p.approval_status, ''), p.config_version, p.principal_kobo, p.total_charges_kobo, p.gross_amount_kobo,
		       ROUND(p.amount_paid * 100)::BIGINT, p.calculation_snapshot::text,
		       ps.id, ps.main_account_share_kobo, ps.subaccount_share_kobo
		FROM payments p
		LEFT JOIN payment_settlements ps ON ps.payment_id = p.id
		WHERE p.id = $1
		FOR UPDATE OF p
	`, paymentID).Scan(
		&approvalStatus, &configVersion, &principalKobo, &chargesKobo, &grossKobo,
		&paidKobo, &snapshotRaw, &settlementID, &psMain, &psSub,
	); err != nil {
		return err
	}

	if approvalStatus == models.PaymentApprovalRejected {
		_, err := tx.ExecContext(ctx, `
			UPDATE payments
			SET allocated_principal_kobo = 0,
			    principal_allocation_status = 'rejected_no_allocation'
			WHERE id = $1
		`, paymentID)
		return err
	}

	if approvalStatus != models.PaymentApprovalPending && approvalStatus != models.PaymentApprovalApproved {
		_, err := tx.ExecContext(ctx, `
			UPDATE payments
			SET allocated_principal_kobo = 0,
			    principal_allocation_status = 'manual_reconciliation_required',
			    manual_review_reason = COALESCE(NULLIF(manual_review_reason, ''), 'inconsistent_approval_metadata')
			WHERE id = $1
		`, paymentID)
		return err
	}

	verified := configVersion.Valid && configVersion.String != "legacy" &&
		principalKobo.Valid && principalKobo.Int64 > 0 &&
		chargesKobo.Valid && chargesKobo.Int64 >= 0 &&
		grossKobo.Valid && grossKobo.Int64 == paidKobo
	if verified {
		sum, err := helpers.SafeAddInt64(principalKobo.Int64, chargesKobo.Int64)
		if err != nil || sum != grossKobo.Int64 {
			verified = false
		}
	}
	if verified && settlementID.Valid {
		if !psMain.Valid || !psSub.Valid || psMain.Int64 != principalKobo.Int64 || psSub.Int64 != chargesKobo.Int64 {
			verified = false
		}
	}
	if verified && snapshotRaw.Valid && strings.TrimSpace(snapshotRaw.String) != "" {
		var snap struct {
			PrincipalKobo    *int64 `json:"principal_kobo"`
			TotalChargesKobo *int64 `json:"total_charges_kobo"`
			GrossPayableKobo *int64 `json:"gross_payable_kobo"`
		}
		if err := json.Unmarshal([]byte(snapshotRaw.String), &snap); err != nil ||
			snap.PrincipalKobo == nil || snap.TotalChargesKobo == nil || snap.GrossPayableKobo == nil ||
			*snap.PrincipalKobo != principalKobo.Int64 ||
			*snap.TotalChargesKobo != chargesKobo.Int64 ||
			*snap.GrossPayableKobo != grossKobo.Int64 {
			verified = false
		}
	}

	if !verified {
		_, err := tx.ExecContext(ctx, `
			UPDATE payments
			SET allocated_principal_kobo = 0,
			    principal_allocation_status = 'manual_reconciliation_required',
			    manual_review_reason = COALESCE(NULLIF(manual_review_reason, ''), 'legacy_gross_without_principal_breakdown')
			WHERE id = $1
		`, paymentID)
		return err
	}

	allocStatus := models.PrincipalAllocVerifiedAwaitingApproval
	allocPrincipal := int64(0)
	if approvalStatus == models.PaymentApprovalApproved {
		allocStatus = models.PrincipalAllocAllocatedVerified
		allocPrincipal = principalKobo.Int64
	}
	_, err := tx.ExecContext(ctx, `
		UPDATE payments
		SET allocated_principal_kobo = $2,
		    principal_allocation_status = $3
		WHERE id = $1
	`, paymentID, allocPrincipal, allocStatus)
	return err
}

type lockedApprovalPayment struct {
	id                     int64
	studentID              int64
	sessionID              int64
	termID                 int64
	feeType                string
	reference              string
	paymentStatus          string
	approvalStatus         string
	paidKobo               int64
	principalKobo          int64
	chargesKobo            int64
	grossKobo              int64
	allocatedPrincipalKobo int64
	allocStatus            string
	configVersion          string
	snapshotRaw            sql.NullString
}

func isAllowedApprovalAllocStatus(status string) bool {
	switch status {
	case models.PrincipalAllocVerifiedAwaitingApproval,
		models.PrincipalAllocReconstructedAwaitingApp,
		models.PrincipalAllocAllocatedVerified,
		models.PrincipalAllocReconstructedVerified:
		return true
	default:
		return false
	}
}

func verifyCategoryABPaymentInTx(ctx context.Context, tx *sql.Tx, p *lockedApprovalPayment) (bool, error) {
	if p == nil || p.principalKobo <= 0 || p.chargesKobo < 0 || p.grossKobo <= 0 {
		return false, nil
	}
	sum, err := helpers.SafeAddInt64(p.principalKobo, p.chargesKobo)
	if err != nil || sum != p.grossKobo || p.grossKobo != p.paidKobo {
		return false, nil
	}
	if p.snapshotRaw.Valid && strings.TrimSpace(p.snapshotRaw.String) != "" {
		var snap struct {
			PrincipalKobo    *int64 `json:"principal_kobo"`
			TotalChargesKobo *int64 `json:"total_charges_kobo"`
			GrossPayableKobo *int64 `json:"gross_payable_kobo"`
		}
		dec := json.NewDecoder(strings.NewReader(p.snapshotRaw.String))
		dec.UseNumber()
		if err := dec.Decode(&snap); err != nil ||
			snap.PrincipalKobo == nil || snap.TotalChargesKobo == nil || snap.GrossPayableKobo == nil ||
			*snap.PrincipalKobo != p.principalKobo ||
			*snap.TotalChargesKobo != p.chargesKobo ||
			*snap.GrossPayableKobo != p.grossKobo {
			return false, nil
		}
	} else if p.configVersion == "" || p.configVersion == "legacy" {
		return false, nil
	}

	var psMain, psSub sql.NullInt64
	err = tx.QueryRowContext(ctx, `
		SELECT main_account_share_kobo, subaccount_share_kobo
		FROM payment_settlements
		WHERE payment_id = $1
	`, p.id).Scan(&psMain, &psSub)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	if err == nil {
		if !psMain.Valid || !psSub.Valid || psMain.Int64 != p.principalKobo || psSub.Int64 != p.chargesKobo {
			return false, nil
		}
	}

	var verifiedGross sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT fn_verified_refundable_gross_kobo($1)`, p.id).Scan(&verifiedGross); err != nil {
		return false, err
	}
	if !verifiedGross.Valid || verifiedGross.Int64 != p.grossKobo {
		return false, nil
	}
	return true, nil
}

type createdRefundCaseResult struct {
	CaseID           int64  `json:"refund_case_id"`
	CaseSequence     int    `json:"case_sequence"`
	CaseStatus       string `json:"case_status"`
	ReplayedExisting bool   `json:"replayed_existing"`
}

func callCreateRefundCaseInTx(
	ctx context.Context,
	tx *sql.Tx,
	paymentID int64,
	caseType string,
	initialStatus string,
	splitClassification string,
	refundAmountKobo int64,
	principalRefundKobo *int64,
	chargesRefundKobo *int64,
	unclassifiedRefundKobo *int64,
	reason string,
	actor string,
	actorRole string,
	metadata interface{},
) (createdRefundCaseResult, error) {
	metaBytes := []byte("{}")
	if metadata != nil {
		b, err := json.Marshal(metadata)
		if err != nil {
			return createdRefundCaseResult{}, fmt.Errorf("marshal refund case metadata: %w", err)
		}
		metaBytes = b
	}

	var out createdRefundCaseResult
	err := tx.QueryRowContext(ctx, `
		SELECT case_id, case_sequence, case_status, replayed_existing
		FROM fn_create_refund_case(
			$1, $2, $3, $4,
			$5, $6, $7, $8,
			NULL, NULL, NULL, NULL,
			$9, $10, $11, $12::jsonb
		)
	`,
		paymentID, caseType, initialStatus, splitClassification,
		refundAmountKobo, principalRefundKobo, chargesRefundKobo, unclassifiedRefundKobo,
		reason, actor, actorRole, string(metaBytes),
	).Scan(&out.CaseID, &out.CaseSequence, &out.CaseStatus, &out.ReplayedExisting)
	return out, err
}

func (h *PaymentHandler) updatePaymentStatus040(
	w http.ResponseWriter,
	r *http.Request,
	paymentIDRaw string,
	userID string,
	decision string,
	reason string,
) {
	ctx := r.Context()
	paymentID, err := strconv.ParseInt(strings.TrimSpace(paymentIDRaw), 10, 64)
	if err != nil || paymentID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "Invalid payment ID")
		return
	}

	// Lock-free discovery read for Tier 1 advisory lock scope.
	var (
		studentID int64
		sessionID sql.NullInt64
		termID    sql.NullInt64
		feeType   sql.NullString
	)
	if err := h.DB.QueryRowContext(ctx, `
		SELECT student_id, academic_session_id, term_id, fee_type
		FROM payments
		WHERE id = $1
	`, paymentID).Scan(&studentID, &sessionID, &termID, &feeType); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeJSONError(w, http.StatusNotFound, "Payment not found")
			return
		}
		log.Printf("failed discovery read for payment %d: %v", paymentID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to update the payment")
		return
	}

	if !sessionID.Valid || !termID.Valid || sessionID.Int64 <= 0 || termID.Int64 <= 0 {
		writeJSONError(w, http.StatusConflict, "This payment has no valid academic session or term and requires manual reconciliation.")
		return
	}
	if !feeType.Valid {
		writeJSONError(w, http.StatusConflict, "This payment has an invalid fee type and requires manual reconciliation.")
		return
	}
	normalizedFeeType, normErr := helpers.NormalizeFeeType(feeType.String)
	if normErr != nil {
		writeJSONError(w, http.StatusConflict, "This payment fee type requires manual reconciliation.")
		return
	}
	scopeFeeKey := helpers.FeeTypeScopeKey(normalizedFeeType)
	scopeKey := fmt.Sprintf("pay_init:%d:%d:%d:%s", studentID, sessionID.Int64, termID.Int64, scopeFeeKey)

	tx, err := h.DB.BeginTx(ctx, nil)
	if err != nil {
		log.Printf("failed to begin approval transaction for payment %d: %v", paymentID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to update the payment")
		return
	}
	defer tx.Rollback()

	// Tier 1: Advisory lock on scope.
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", scopeKey); err != nil {
		log.Printf("failed to acquire approval advisory lock for payment %d: %v", paymentID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to update the payment")
		return
	}

	// Tier 2: Lock student FOR SHARE.
	var studentClass string
	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(class, '')
		FROM students
		WHERE id = $1
		FOR SHARE
	`, studentID).Scan(&studentClass); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeJSONError(w, http.StatusNotFound, "Student not found")
			return
		}
		log.Printf("failed to lock student %d during approval: %v", studentID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to update the payment")
		return
	}

	// Tier 3: Lock fee_structure FOR SHARE OF fs (active preferred, archived allowed for historical approval).
	var (
		feeDueKobo   int64
		hasFeeStruct bool
	)
	fsErr := tx.QueryRowContext(ctx, `
		SELECT ROUND(fs.amount * 100)::BIGINT
		FROM fee_structures fs
		JOIN classes c ON c.id = fs.class_id
		WHERE c.name = $1
		  AND fs.session_id = $2
		  AND fs.term_id = $3
		  AND LOWER(BTRIM(fs.fee_type)) = $4
		ORDER BY fs.is_active DESC, fs.id DESC
		LIMIT 1
		FOR SHARE OF fs
	`, studentClass, sessionID.Int64, termID.Int64, scopeFeeKey).Scan(&feeDueKobo)
	if fsErr == nil {
		hasFeeStruct = true
	} else if !errors.Is(fsErr, sql.ErrNoRows) {
		log.Printf("failed to lock fee structure during approval of payment %d: %v", paymentID, fsErr)
		writeJSONError(w, http.StatusInternalServerError, "Failed to update the payment")
		return
	}

	// Tier 4: Lock all payments in the scope in ascending ID order.
	rows, err := tx.QueryContext(ctx, `
		SELECT id, student_id, COALESCE(academic_session_id, 0), COALESCE(term_id, 0),
		       fee_type, COALESCE(payment_reference, ''), payment_status, COALESCE(approval_status, ''),
		       ROUND(amount_paid * 100)::BIGINT,
		       COALESCE(principal_kobo, 0), COALESCE(total_charges_kobo, 0), COALESCE(gross_amount_kobo, 0),
		       COALESCE(allocated_principal_kobo, 0), COALESCE(principal_allocation_status, 'unallocated'),
		       COALESCE(config_version, ''), calculation_snapshot::text
		FROM payments
		WHERE student_id = $1
		  AND academic_session_id = $2
		  AND term_id = $3
		  AND LOWER(BTRIM(fee_type)) = $4
		ORDER BY id ASC
		FOR UPDATE
	`, studentID, sessionID.Int64, termID.Int64, scopeFeeKey)
	if err != nil {
		log.Printf("failed to lock scope payments for payment %d: %v", paymentID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to update the payment")
		return
	}

	var scopePayments []lockedApprovalPayment
	var target *lockedApprovalPayment
	for rows.Next() {
		var item lockedApprovalPayment
		if scanErr := rows.Scan(
			&item.id, &item.studentID, &item.sessionID, &item.termID,
			&item.feeType, &item.reference, &item.paymentStatus, &item.approvalStatus,
			&item.paidKobo, &item.principalKobo, &item.chargesKobo, &item.grossKobo,
			&item.allocatedPrincipalKobo, &item.allocStatus, &item.configVersion, &item.snapshotRaw,
		); scanErr != nil {
			rows.Close()
			log.Printf("failed scanning locked scope payment %d: %v", paymentID, scanErr)
			writeJSONError(w, http.StatusInternalServerError, "Failed to update the payment")
			return
		}
		scopePayments = append(scopePayments, item)
		if item.id == paymentID {
			target = &scopePayments[len(scopePayments)-1]
		}
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		rows.Close()
		log.Printf("failed iterating locked scope payments for %d: %v", paymentID, rowsErr)
		writeJSONError(w, http.StatusInternalServerError, "Failed to update the payment")
		return
	}
	rows.Close()

	// Revalidate target presence & scope parity after acquiring locks.
	if target == nil {
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM payments WHERE id = $1)`, paymentID).Scan(&exists); err == nil && !exists {
			writeJSONError(w, http.StatusNotFound, "Payment not found")
			return
		}
		writeJSONError(w, http.StatusConflict, "Payment scope changed concurrently; please refresh and retry.")
		return
	}
	if target.studentID != studentID || target.sessionID != sessionID.Int64 || target.termID != termID.Int64 ||
		helpers.FeeTypeScopeKey(target.feeType) != scopeFeeKey {
		writeJSONError(w, http.StatusConflict, "Payment scope changed concurrently; please refresh and retry.")
		return
	}
	if target.paymentStatus != models.PaymentStatusSuccess {
		writeJSONError(w, http.StatusConflict,
			"This payment has not been confirmed by Paystack, so it cannot be approved or rejected.")
		return
	}

	// Tier 5: read refund cases for target payment in ascending ID order.
	//
	// This is deliberately a plain SELECT, not SELECT ... FOR UPDATE. The parent
	// payment row was already locked at Tier 4 above, and every refund writer
	// (fn_create_refund_case, fn_transition_refund_case,
	// fn_record_refund_tranche_event, and the refund-event trigger) must acquire
	// that same parent payment lock before it touches refund cases. Holding T4
	// therefore serializes refund mutations, so a T5 UPDATE lock adds nothing
	// here except a requirement that the runtime role hold UPDATE on the refund
	// tables. The runtime is intended to have SELECT-only access to those tables;
	// do not grant it direct refund-table UPDATE privileges merely to support
	// this read.
	//
	// This read is safe only while the T4 -> T5 invariant is preserved. Any new
	// writer must lock the parent payment first.
	rcRows, err := tx.QueryContext(ctx, `
		SELECT id, status, cumulative_refunded_kobo
		FROM payment_refund_cases
		WHERE payment_id = $1
		ORDER BY id ASC
	`, target.id)
	if err != nil {
		log.Printf("failed to read refund cases for payment %d: %v", target.id, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to update the payment")
		return
	}
	hasUnsafeRefundState := false
	for rcRows.Next() {
		var rcID int64
		var rcStatus string
		var cumRefunded int64
		if scanErr := rcRows.Scan(&rcID, &rcStatus, &cumRefunded); scanErr != nil {
			rcRows.Close()
			log.Printf("failed scanning refund case for payment %d: %v", target.id, scanErr)
			writeJSONError(w, http.StatusInternalServerError, "Failed to update the payment")
			return
		}
		if rcStatus != "resolved_no_refund" || cumRefunded > 0 {
			hasUnsafeRefundState = true
		}
	}
	if rcErr := rcRows.Err(); rcErr != nil {
		rcRows.Close()
		writeJSONError(w, http.StatusInternalServerError, "Failed to update the payment")
		return
	}
	rcRows.Close()

	if !hasUnsafeRefundState {
		var hasTrancheActivity bool
		if err := tx.QueryRowContext(ctx, `
			SELECT EXISTS (
				SELECT 1
				FROM payment_refund_events e
				JOIN payment_refund_cases c ON c.id = e.refund_case_id
				WHERE c.payment_id = $1
				  AND e.event_type IN ('tranche_submitted', 'tranche_confirmed')
			)
		`, target.id).Scan(&hasTrancheActivity); err != nil {
			log.Printf("failed checking refund tranche history for payment %d: %v", target.id, err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to update the payment")
			return
		}
		if hasTrancheActivity {
			hasUnsafeRefundState = true
		}
	}

	// Helper to compute target-exclusive approved sum and detect Category C approved peers.
	computeOtherApproved := func() (int64, error) {
		var other int64
		for i := range scopePayments {
			peer := &scopePayments[i]
			if peer.id == target.id {
				continue
			}
			if peer.paymentStatus == models.PaymentStatusSuccess && peer.approvalStatus == models.PaymentApprovalApproved {
				if peer.allocStatus == models.PrincipalAllocManualReconciliationReq {
					return 0, errors.New("this fee scope has a historical approved payment requiring manual principal reconciliation")
				}
				var addErr error
				other, addErr = helpers.SafeAddInt64(other, peer.allocatedPrincipalKobo)
				if addErr != nil {
					return 0, errors.New("approved principal total overflow in this fee scope")
				}
			}
		}
		return other, nil
	}

	// Idempotent replay branch (target.approvalStatus == decision).
	if target.approvalStatus == decision {
		if decision == models.PaymentApprovalRejected {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(map[string]interface{}{
				"message":         "Payment already rejected; nothing changed",
				"approval_status": target.approvalStatus,
			})
			return
		}

		if !hasFeeStruct ||
			(target.allocStatus != models.PrincipalAllocAllocatedVerified && target.allocStatus != models.PrincipalAllocReconstructedVerified) ||
			target.allocatedPrincipalKobo <= 0 ||
			target.allocatedPrincipalKobo != target.principalKobo {
			writeJSONError(w, http.StatusConflict, "Approved payment allocation metadata is inconsistent and requires manual reconciliation.")
			return
		}
		okAB, verErr := verifyCategoryABPaymentInTx(ctx, tx, target)
		if verErr != nil {
			log.Printf("failed verifying Category A/B parity on replay for payment %d: %v", target.id, verErr)
			writeJSONError(w, http.StatusInternalServerError, "Failed to update the payment")
			return
		}
		if !okAB {
			writeJSONError(w, http.StatusConflict, "Approved payment snapshot/settlement parity failed and requires manual reconciliation.")
			return
		}
		otherApproved, otherErr := computeOtherApproved()
		if otherErr != nil {
			writeJSONError(w, http.StatusConflict, otherErr.Error())
			return
		}
		totalApproved, addErr := helpers.SafeAddInt64(otherApproved, target.allocatedPrincipalKobo)
		if addErr != nil || totalApproved > feeDueKobo {
			writeJSONError(w, http.StatusConflict, "Approved payment capacity consistency check failed and requires manual reconciliation.")
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"message":         "Payment already approved; nothing changed",
			"approval_status": target.approvalStatus,
		})
		return
	}

	// State transition branch requires pending OR a non-empty reason for overturn.
	if target.approvalStatus != models.PaymentApprovalPending && reason == "" {
		writeJSONError(w, http.StatusConflict,
			"This payment has already been decided. Give a reason to change that decision; it is kept on record.")
		return
	}

	if decision == models.PaymentApprovalRejected {
		if _, err := tx.ExecContext(ctx, `
			UPDATE payments
			SET approval_status = 'rejected',
			    approved_by = $2::varchar,
			    approved_at = NOW(),
			    allocated_principal_kobo = 0,
			    excess_amount_kobo = 0,
			    principal_allocation_status = 'rejected_no_allocation'
			WHERE id = $1
		`, target.id, userID); err != nil {
			log.Printf("failed rejecting payment %d: %v", target.id, err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to update the payment")
			return
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO payment_approval_events (payment_id, previous_status, new_status, decided_by, reason)
			VALUES ($1, $2, 'rejected', $3, $4)
		`, target.id, target.approvalStatus, userID, reason); err != nil {
			log.Printf("failed inserting rejection approval event for payment %d: %v", target.id, err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to update the payment")
			return
		}

		okAB, verErr := verifyCategoryABPaymentInTx(ctx, tx, target)
		if verErr != nil {
			log.Printf("failed verifying Category A/B for rejected payment %d: %v", target.id, verErr)
			writeJSONError(w, http.StatusInternalServerError, "Failed to update the payment")
			return
		}

		var (
			splitClass       string
			refundAmountKobo int64
			principalRefund  *int64
			chargesRefund    *int64
			unclassifiedRef  *int64
		)
		if okAB {
			splitClass = "verified_split"
			refundAmountKobo = target.grossKobo
			pVal := target.principalKobo
			cVal := target.chargesKobo
			principalRefund = &pVal
			chargesRefund = &cVal
		} else {
			// Category C: NEVER invent a principal/charges split.
			splitClass = "unclassified_legacy"
			refundAmountKobo = target.paidKobo
			uVal := target.paidKobo
			unclassifiedRef = &uVal
		}

		caseReason := reason
		if caseReason == "" {
			caseReason = "Settled payment rejected by Main Admin"
		}
		rc, rcErr := callCreateRefundCaseInTx(
			ctx, tx, target.id,
			"rejected_settled_payment", "manual_review_required", splitClass,
			refundAmountKobo, principalRefund, chargesRefund, unclassifiedRef,
			caseReason, userID, "admin",
			map[string]interface{}{
				"source":          "UpdatePaymentStatus",
				"previous_status": target.approvalStatus,
				"split_verified":  okAB,
			},
		)
		if rcErr != nil {
			log.Printf("failed creating rejected_settled_payment refund case for payment %d: %v", target.id, rcErr)
			writeJSONError(w, http.StatusConflict, "Failed to create refund case for rejected payment: "+rcErr.Error())
			return
		}

		if err := tx.Commit(); err != nil {
			log.Printf("failed committing rejection for payment %d: %v", target.id, err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to update the payment")
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"message":           "Payment rejected",
			"approval_status":   models.PaymentApprovalRejected,
			"refund_case_id":    rc.CaseID,
			"case_sequence":     rc.CaseSequence,
			"case_status":       rc.CaseStatus,
			"replayed_existing": rc.ReplayedExisting,
		})
		return
	}

	// decision == "approved"
	if hasUnsafeRefundState {
		writeJSONError(w, http.StatusConflict,
			"Cannot approve payment while an active refund/dispute case or confirmed refund history exists.")
		return
	}

	isSafeRejectedOverturn := target.approvalStatus == models.PaymentApprovalRejected &&
		target.allocStatus == models.PrincipalAllocRejectedNoAllocation &&
		reason != ""
	if !isAllowedApprovalAllocStatus(target.allocStatus) && !isSafeRejectedOverturn {
		writeJSONError(w, http.StatusConflict,
			"This payment requires manual principal reconciliation before it can be approved.")
		return
	}

	okAB, verErr := verifyCategoryABPaymentInTx(ctx, tx, target)
	if verErr != nil {
		log.Printf("failed verifying Category A/B for payment %d: %v", target.id, verErr)
		writeJSONError(w, http.StatusInternalServerError, "Failed to update the payment")
		return
	}
	if !okAB {
		writeJSONError(w, http.StatusConflict,
			"Payment principal and snapshot integrity could not be verified; manual reconciliation required.")
		return
	}

	if !hasFeeStruct {
		writeJSONError(w, http.StatusConflict,
			"No matching fee structure was found for this student's class, session, term, and fee type.")
		return
	}

	otherApprovedKobo, otherErr := computeOtherApproved()
	if otherErr != nil {
		writeJSONError(w, http.StatusConflict, otherErr.Error())
		return
	}

	remainingCapacityKobo := feeDueKobo - otherApprovedKobo
	if target.principalKobo > remainingCapacityKobo {
		// Strict excess-payment refusal: never partially allocate.
		effectiveRemaining := remainingCapacityKobo
		if effectiveRemaining < 0 {
			effectiveRemaining = 0
		}
		excessPrincipalKobo := target.principalKobo - effectiveRemaining
		caseType := "excess_overpayment"
		caseReason := fmt.Sprintf("Payment principal (%d kobo) exceeds remaining fee capacity (%d kobo) by %d kobo",
			target.principalKobo, remainingCapacityKobo, excessPrincipalKobo)
		if effectiveRemaining == 0 {
			caseType = "duplicate_payment"
			caseReason = fmt.Sprintf("Duplicate payment for already settled fee scope (principal %d kobo)", target.principalKobo)
		}

		if _, err := tx.ExecContext(ctx, `
			UPDATE payments
			SET excess_amount_kobo = $2
			WHERE id = $1
		`, target.id, excessPrincipalKobo); err != nil {
			log.Printf("failed recording excess_amount_kobo for payment %d: %v", target.id, err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to record excess payment")
			return
		}

		pVal := target.principalKobo
		cVal := target.chargesKobo
		rc, rcErr := callCreateRefundCaseInTx(
			ctx, tx, target.id,
			caseType, "excess_identified", "verified_split",
			target.grossKobo, &pVal, &cVal, nil,
			caseReason, userID, "admin",
			map[string]interface{}{
				"source":                  "UpdatePaymentStatus",
				"fee_due_kobo":            feeDueKobo,
				"other_approved_kobo":     otherApprovedKobo,
				"remaining_capacity_kobo": remainingCapacityKobo,
				"excess_principal_kobo":   excessPrincipalKobo,
			},
		)
		if rcErr != nil {
			log.Printf("failed creating %s refund case for payment %d: %v", caseType, target.id, rcErr)
			writeJSONError(w, http.StatusConflict, "Excess payment rejected, but refund case creation failed: "+rcErr.Error())
			return
		}

		if err := tx.Commit(); err != nil {
			log.Printf("failed committing excess payment refund case for payment %d: %v", target.id, err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to record excess payment refund case")
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"error":                   "Payment exceeds remaining fee capacity and cannot be partially allocated; a refund case has been recorded.",
			"code":                    "excess_payment_refused",
			"case_type":               caseType,
			"refund_case_id":          rc.CaseID,
			"case_sequence":           rc.CaseSequence,
			"case_status":             rc.CaseStatus,
			"replayed_existing":       rc.ReplayedExisting,
			"excess_principal_kobo":   excessPrincipalKobo,
			"remaining_capacity_kobo": remainingCapacityKobo,
		})
		return
	}

	var newAllocStatus string
	switch target.allocStatus {
	case models.PrincipalAllocVerifiedAwaitingApproval, models.PrincipalAllocAllocatedVerified:
		newAllocStatus = models.PrincipalAllocAllocatedVerified
	case models.PrincipalAllocReconstructedAwaitingApp, models.PrincipalAllocReconstructedVerified:
		newAllocStatus = models.PrincipalAllocReconstructedVerified
	case models.PrincipalAllocRejectedNoAllocation:
		if target.configVersion != "" && target.configVersion != "legacy" {
			newAllocStatus = models.PrincipalAllocAllocatedVerified
		} else {
			newAllocStatus = models.PrincipalAllocReconstructedVerified
		}
	default:
		writeJSONError(w, http.StatusConflict, "Invalid allocation status for approval.")
		return
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE payments
		SET approval_status = 'approved',
		    approved_by = $2::varchar,
		    approved_at = NOW(),
		    allocated_principal_kobo = $3,
		    excess_amount_kobo = 0,
		    principal_allocation_status = $4
		WHERE id = $1
	`, target.id, userID, target.principalKobo, newAllocStatus); err != nil {
		log.Printf("failed approving payment %d: %v", target.id, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to update the payment")
		return
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO payment_approval_events (payment_id, previous_status, new_status, decided_by, reason)
		VALUES ($1, $2, 'approved', $3, $4)
	`, target.id, target.approvalStatus, userID, reason); err != nil {
		log.Printf("failed recording approval event for payment %d: %v", target.id, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to update the payment")
		return
	}

	if err := tx.Commit(); err != nil {
		log.Printf("failed committing approval for payment %d: %v", target.id, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to update the payment")
		return
	}

	var receiptPayment models.Payment
	if err := h.DB.QueryRowContext(ctx,
		"SELECT id, student_id, paid_by, amount_paid, date_paid, payment_succeed, payment_method, fee_type, payment_reference FROM payments WHERE id = $1",
		target.id,
	).Scan(
		&receiptPayment.ID, &receiptPayment.StudentID, &receiptPayment.PaidBy, &receiptPayment.AmountPaid,
		&receiptPayment.DatePaid, &receiptPayment.PaymentSucceed, &receiptPayment.PaymentMethod,
		&receiptPayment.FeeType, &receiptPayment.PaymentReference,
	); err != nil {
		log.Printf("Warning: payment %d was approved but could not be read back to send a receipt: %v", target.id, err)
	} else {
		h.notifyPaymentApproved(receiptPayment)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":                     "Payment approved",
		"approval_status":             models.PaymentApprovalApproved,
		"allocated_principal_kobo":    target.principalKobo,
		"principal_allocation_status": newAllocStatus,
	})
}
